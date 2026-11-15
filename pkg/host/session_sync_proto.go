package host

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ──────────────────────────────────────────────────────────────────────────────
// Protobuf 无损改写与 Base64 容错编解码
// ──────────────────────────────────────────────────────────────────────────────

type sessionProtoField struct {
	number   int
	wireType int
	raw      []byte
	bytes    []byte
	varint   uint64
}

type entryAction int

const (
	entryActionKeep entryAction = iota
	entryActionDelete
	entryActionReplace
)

type entryRewrite struct {
	action entryAction
	bytes  []byte
}

func readSessionProtoFields(buffer []byte) ([]sessionProtoField, error) {
	readVarint := func(offset int) (uint64, int, error) {
		value, n := binary.Uvarint(buffer[offset:])
		if n <= 0 {
			return 0, offset, fmt.Errorf("invalid protobuf varint at offset %d", offset)
		}
		return value, offset + n, nil
	}
	fields := make([]sessionProtoField, 0, 8)
	offset := 0
	for offset < len(buffer) {
		start := offset
		tag, next, err := readVarint(offset)
		if err != nil {
			return nil, err
		}
		offset = next
		number := int(tag >> 3)
		wireType := int(tag & 0x7)
		if tag>>3 == 0 || tag>>3 > (1<<29)-1 {
			return nil, fmt.Errorf("invalid protobuf field number: %d", tag>>3)
		}

		switch wireType {
		case 0:
			value, next, err := readVarint(offset)
			if err != nil {
				return nil, err
			}
			offset = next
			fields = append(fields, sessionProtoField{
				number:   number,
				wireType: wireType,
				raw:      buffer[start:offset],
				varint:   value,
			})
		case 2:
			length, next, err := readVarint(offset)
			if err != nil {
				return nil, err
			}
			if length > uint64(len(buffer)-next) {
				return nil, fmt.Errorf("length-delimited field %d exceeds remaining buffer", number)
			}
			end := next + int(length)
			fields = append(fields, sessionProtoField{
				number:   number,
				wireType: wireType,
				raw:      buffer[start:end],
				bytes:    buffer[next:end],
			})
			offset = end
		case 5:
			if offset+4 > len(buffer) {
				return nil, fmt.Errorf("unexpected EOF in 32-bit field %d", number)
			}
			offset += 4
			fields = append(fields, sessionProtoField{
				number:   number,
				wireType: wireType,
				raw:      buffer[start:offset],
			})
		case 1:
			if offset+8 > len(buffer) {
				return nil, fmt.Errorf("unexpected EOF in 64-bit field %d", number)
			}
			offset += 8
			fields = append(fields, sessionProtoField{
				number:   number,
				wireType: wireType,
				raw:      buffer[start:offset],
			})
		default:
			return nil, fmt.Errorf("unsupported protobuf wire type: %d", wireType)
		}
	}
	return fields, nil
}

func findSessionField(fields []sessionProtoField, number int, wireType int) *sessionProtoField {
	for index := range fields {
		field := &fields[index]
		if field.number == number && field.wireType == wireType {
			return field
		}
	}
	return nil
}

func rewriteTopEntries(
	raw []byte,
	targetSessionID string,
	transform func(entryFields []sessionProtoField) entryRewrite,
) ([]byte, bool, error) {
	topFields, err := readSessionProtoFields(raw)
	if err != nil {
		return nil, false, err
	}

	changed := false
	result := make([]byte, 0, len(raw))
	for _, field := range topFields {
		if field.number != 1 || field.wireType != 2 {
			result = append(result, field.raw...)
			continue
		}
		entryFields, err := readSessionProtoFields(field.bytes)
		if err != nil {
			result = append(result, field.raw...)
			continue
		}
		idField := findSessionField(entryFields, 1, 2)
		if idField == nil || string(idField.bytes) != targetSessionID {
			result = append(result, field.raw...)
			continue
		}

		rewrite := transform(entryFields)
		switch rewrite.action {
		case entryActionDelete:
			changed = true
		case entryActionReplace:
			codec := &ProtobufCodec{}
			result = append(result, codec.EncodeLengthDelimited(1, rewrite.bytes)...)
			changed = true
		default:
			result = append(result, field.raw...)
		}
	}
	if !changed {
		return raw, false, nil
	}
	return result, true, nil
}

func replaceField2(entryFields []sessionProtoField, newField2 []byte) []byte {
	codec := &ProtobufCodec{}
	result := make([]byte, 0, len(newField2)+32)
	replaced := false
	for _, field := range entryFields {
		if field.number == 2 && field.wireType == 2 {
			if !replaced {
				result = append(result, codec.EncodeLengthDelimited(2, newField2)...)
				replaced = true
			}
			continue
		}
		result = append(result, field.raw...)
	}
	return result
}

// RewriteSessionRawSummaryTitle 改写 raw_summary 的原生标题；空 blob 保持为空。
// 损坏的 protobuf 或 annotations 返回错误，不提供可写入的替代数据。
func RewriteSessionRawSummaryTitle(rawSummary []byte, title string) ([]byte, error) {
	if len(rawSummary) == 0 {
		return nil, nil
	}
	fields, err := readSessionProtoFields(rawSummary)
	if err != nil {
		return nil, fmt.Errorf("invalid raw summary protobuf: %w", err)
	}
	return replaceTitleInFieldsStrict(fields, title)
}

func replaceTitleInFieldsStrict(fields []sessionProtoField, newTitle string) ([]byte, error) {
	if !utf8.ValidString(newTitle) {
		return nil, fmt.Errorf("invalid UTF-8 title")
	}
	codec := &ProtobufCodec{}
	annotations := codec.EncodeStringField(1, newTitle)
	for _, field := range fields {
		if field.number == 1 && (field.wireType != 2 || !utf8.Valid(field.bytes)) {
			return nil, fmt.Errorf("invalid summary field 1")
		}
		if field.number != 15 {
			continue
		}
		if field.wireType != 2 {
			return nil, fmt.Errorf("invalid annotations wire type: %d", field.wireType)
		}
		nested, err := readSessionProtoFields(field.bytes)
		if err != nil {
			return nil, fmt.Errorf("invalid annotations protobuf: %w", err)
		}
		for _, annotation := range nested {
			if annotation.number == 1 {
				if annotation.wireType != 2 || !utf8.Valid(annotation.bytes) {
					return nil, fmt.Errorf("invalid annotations title")
				}
				continue
			}
			annotations = append(annotations, annotation.raw...)
		}
	}

	result := make([]byte, 0, len(newTitle)+len(annotations)+32)
	titleReplaced, annotationsReplaced := false, false
	for _, field := range fields {
		switch field.number {
		case 1:
			if !titleReplaced {
				result = append(result, codec.EncodeStringField(1, newTitle)...)
				titleReplaced = true
			}
		case 15:
			if !annotationsReplaced {
				result = append(result, codec.EncodeLengthDelimited(15, annotations)...)
				annotationsReplaced = true
			}
		default:
			result = append(result, field.raw...)
		}
	}
	if !titleReplaced {
		result = append(codec.EncodeStringField(1, newTitle), result...)
	}
	if !annotationsReplaced {
		result = append(result, codec.EncodeLengthDelimited(15, annotations)...)
	}
	return result, nil
}

func updateIdeSummaryEntry(
	entryFields []sessionProtoField,
	transform func(innerFields []sessionProtoField) ([]byte, error),
) ([]byte, bool) {
	rowField := findSessionField(entryFields, 2, 2)
	if rowField == nil {
		return nil, false
	}
	rowFields, err := readSessionProtoFields(rowField.bytes)
	if err != nil {
		return nil, false
	}
	base64Field := findSessionField(rowFields, 1, 2)
	if base64Field == nil {
		return nil, false
	}
	innerBytes, err := decodeSessionBase64Lenient(string(base64Field.bytes))
	if err != nil {
		return nil, false
	}
	innerFields, err := readSessionProtoFields(innerBytes)
	if err != nil {
		return nil, false
	}

	newInner, err := transform(innerFields)
	if err != nil {
		return nil, false
	}
	codec := &ProtobufCodec{}
	newRow := codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(newInner))
	return replaceField2(entryFields, newRow), true
}

func rewriteTrajectorySummariesBase64(
	rawBase64 string,
	sessionID string,
	transform func(entryFields []sessionProtoField) entryRewrite,
) (string, bool) {
	raw, err := decodeSessionBase64Lenient(rawBase64)
	if err != nil {
		return "", false
	}
	rewritten, changed, err := rewriteTopEntries(raw, sessionID, transform)
	if err != nil || !changed {
		return "", false
	}
	return base64.StdEncoding.EncodeToString(rewritten), true
}

func updateTrajectorySummariesBase64(rawBase64 string, sessionID string, newTitle string) (string, bool) {
	return rewriteTrajectorySummariesBase64(rawBase64, sessionID, func(entryFields []sessionProtoField) entryRewrite {
		updated, ok := updateIdeSummaryEntry(entryFields, func(innerFields []sessionProtoField) ([]byte, error) {
			return replaceTitleInFieldsStrict(innerFields, newTitle)
		})
		if !ok {
			return entryRewrite{action: entryActionKeep}
		}
		return entryRewrite{action: entryActionReplace, bytes: updated}
	})
}

func deleteTrajectorySummaryFromBase64(rawBase64 string, sessionID string) (string, bool) {
	return rewriteTrajectorySummariesBase64(rawBase64, sessionID, func([]sessionProtoField) entryRewrite {
		return entryRewrite{action: entryActionDelete}
	})
}

func decodeSessionBase64Lenient(raw string) ([]byte, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.Trim(cleaned, "\"")
	cleaned = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, cleaned)
	if cleaned == "" {
		return nil, fmt.Errorf("empty base64 payload")
	}

	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	var lastErr error
	for _, encoding := range encodings {
		if decoded, err := encoding.DecodeString(cleaned); err == nil {
			return decoded, nil
		} else {
			lastErr = err
		}
	}
	return nil, lastErr
}
