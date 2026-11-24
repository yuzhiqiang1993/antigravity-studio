package statedb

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

// SessionProtoField 表示无损 Protobuf 解析出的单条原始字段。
type SessionProtoField struct {
	Number   int
	WireType int
	Raw      []byte
	Bytes    []byte
	Varint   uint64
}

// EntryAction 描述条目的改写动作。
type EntryAction int

const (
	EntryActionKeep EntryAction = iota
	EntryActionDelete
	EntryActionReplace
)

// EntryRewrite 表示单个条目的改写结果。
type EntryRewrite struct {
	Action EntryAction
	Bytes  []byte
}

// ReadSessionProtoFields 解析会话原始 Protobuf 字段并保留每条字段的原始字节切片。
func ReadSessionProtoFields(buffer []byte) ([]SessionProtoField, error) {
	readVarint := func(offset int) (uint64, int, error) {
		value, n := binary.Uvarint(buffer[offset:])
		if n <= 0 {
			return 0, offset, fmt.Errorf("invalid protobuf varint at offset %d", offset)
		}
		return value, offset + n, nil
	}
	fields := make([]SessionProtoField, 0, 8)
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
			fields = append(fields, SessionProtoField{
				Number:   number,
				WireType: wireType,
				Raw:      buffer[start:offset],
				Varint:   value,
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
			fields = append(fields, SessionProtoField{
				Number:   number,
				WireType: wireType,
				Raw:      buffer[start:end],
				Bytes:    buffer[next:end],
			})
			offset = end
		case 5:
			if offset+4 > len(buffer) {
				return nil, fmt.Errorf("unexpected EOF in 32-bit field %d", number)
			}
			offset += 4
			fields = append(fields, SessionProtoField{
				Number:   number,
				WireType: wireType,
				Raw:      buffer[start:offset],
			})
		case 1:
			if offset+8 > len(buffer) {
				return nil, fmt.Errorf("unexpected EOF in 64-bit field %d", number)
			}
			offset += 8
			fields = append(fields, SessionProtoField{
				Number:   number,
				WireType: wireType,
				Raw:      buffer[start:offset],
			})
		default:
			return nil, fmt.Errorf("unsupported protobuf wire type: %d", wireType)
		}
	}
	return fields, nil
}

// FindSessionField 在解析后的字段列表中查找首个匹配的字段。
func FindSessionField(fields []SessionProtoField, number int, wireType int) *SessionProtoField {
	for index := range fields {
		field := &fields[index]
		if field.Number == number && field.WireType == wireType {
			return field
		}
	}
	return nil
}

// RewriteTopEntries 无损改写顶层 repeated entry 中匹配目标会话的记录。
func RewriteTopEntries(
	raw []byte,
	targetSessionID string,
	transform func(entryFields []SessionProtoField) EntryRewrite,
) ([]byte, bool, error) {
	topFields, err := ReadSessionProtoFields(raw)
	if err != nil {
		return nil, false, err
	}

	changed := false
	result := make([]byte, 0, len(raw))
	for _, field := range topFields {
		if field.Number != 1 || field.WireType != 2 {
			result = append(result, field.Raw...)
			continue
		}
		entryFields, err := ReadSessionProtoFields(field.Bytes)
		if err != nil {
			result = append(result, field.Raw...)
			continue
		}
		idField := FindSessionField(entryFields, 1, 2)
		if idField == nil || string(idField.Bytes) != targetSessionID {
			result = append(result, field.Raw...)
			continue
		}

		rewrite := transform(entryFields)
		switch rewrite.Action {
		case EntryActionDelete:
			changed = true
		case EntryActionReplace:
			codec := &ProtobufCodec{}
			result = append(result, codec.EncodeLengthDelimited(1, rewrite.Bytes)...)
			changed = true
		default:
			result = append(result, field.Raw...)
		}
	}
	if !changed {
		return raw, false, nil
	}
	return result, true, nil
}

// ReplaceField2 无损替换 entry 中的 field 2 载荷。
func ReplaceField2(entryFields []SessionProtoField, newField2 []byte) []byte {
	codec := &ProtobufCodec{}
	result := make([]byte, 0, len(newField2)+32)
	replaced := false
	for _, field := range entryFields {
		if field.Number == 2 && field.WireType == 2 {
			if !replaced {
				result = append(result, codec.EncodeLengthDelimited(2, newField2)...)
				replaced = true
			}
			continue
		}
		result = append(result, field.Raw...)
	}
	return result
}

// RewriteSessionRawSummaryTitle 改写 raw_summary 的原生标题；空 blob 保持为空。
// 损坏的 protobuf 或 annotations 返回错误，不提供可写入的替代数据。
func RewriteSessionRawSummaryTitle(rawSummary []byte, title string) ([]byte, error) {
	if len(rawSummary) == 0 {
		return nil, nil
	}
	fields, err := ReadSessionProtoFields(rawSummary)
	if err != nil {
		return nil, fmt.Errorf("invalid raw summary protobuf: %w", err)
	}
	return ReplaceTitleInFieldsStrict(fields, title)
}

// ReplaceTitleInFieldsStrict 严格校验并改写摘要字段中的标题与 annotations。
func ReplaceTitleInFieldsStrict(fields []SessionProtoField, newTitle string) ([]byte, error) {
	if !utf8.ValidString(newTitle) {
		return nil, fmt.Errorf("invalid UTF-8 title")
	}
	codec := &ProtobufCodec{}
	annotations := codec.EncodeStringField(1, newTitle)
	for _, field := range fields {
		if field.Number == 1 && (field.WireType != 2 || !utf8.Valid(field.Bytes)) {
			return nil, fmt.Errorf("invalid summary field 1")
		}
		if field.Number != 15 {
			continue
		}
		if field.WireType != 2 {
			return nil, fmt.Errorf("invalid annotations wire type: %d", field.WireType)
		}
		nested, err := ReadSessionProtoFields(field.Bytes)
		if err != nil {
			return nil, fmt.Errorf("invalid annotations protobuf: %w", err)
		}
		for _, annotation := range nested {
			if annotation.Number == 1 {
				if annotation.WireType != 2 || !utf8.Valid(annotation.Bytes) {
					return nil, fmt.Errorf("invalid annotations title")
				}
				continue
			}
			annotations = append(annotations, annotation.Raw...)
		}
	}

	result := make([]byte, 0, len(newTitle)+len(annotations)+32)
	titleReplaced, annotationsReplaced := false, false
	for _, field := range fields {
		switch field.Number {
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
			result = append(result, field.Raw...)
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

// DecodeSessionBase64Lenient 容错解码会话状态中的 Base64 字符串。
func DecodeSessionBase64Lenient(raw string) ([]byte, error) {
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
