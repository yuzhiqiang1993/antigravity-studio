package statedb

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ──────────────────────────────────────────────
// 1. 轻量级纯 Go Protobuf 编解码器 (ProtobufCodec)
// ──────────────────────────────────────────────

type ProtoField struct {
	FieldNumber int
	WireType    int
	VarintValue uint64
	BytesValue  []byte
}

type ProtobufCodec struct{}

// ExpiryToSeconds 将毫秒级时间戳归一化为秒；已是秒级的值原样返回。
func ExpiryToSeconds(ts int64) int64 {
	if ts > 100_000_000_000 {
		return ts / 1000
	}
	return ts
}

// expiryToMillis 将秒级时间戳归一化为毫秒；已是毫秒级的值原样返回。
func expiryToMillis(ts int64) int64 {
	if ts > 0 && ts < 100_000_000_000 {
		return ts * 1000
	}
	return ts
}

// EncodeVarint 将无符号整数编码为 Varint 字节
func (p *ProtobufCodec) EncodeVarint(value uint64) []byte {
	return binary.AppendUvarint(nil, value)
}

// DecodeVarint 解码 Varint
func (p *ProtobufCodec) DecodeVarint(buffer []byte, offset int) (uint64, int, error) {
	if offset < 0 || offset >= len(buffer) {
		return 0, offset, errors.New("unexpected EOF decoding varint")
	}
	v, n := binary.Uvarint(buffer[offset:])
	if n == 0 {
		return 0, len(buffer), errors.New("unexpected EOF decoding varint")
	}
	if n < 0 {
		return 0, offset - n, errors.New("varint overflow")
	}
	return v, offset + n, nil
}

// EncodeTag 编码字段 Tag (fieldNumber << 3 | wireType)
func (p *ProtobufCodec) EncodeTag(fieldNumber int, wireType int) []byte {
	tag := (uint64(fieldNumber) << 3) | (uint64(wireType) & 0x7)
	return p.EncodeVarint(tag)
}

// EncodeLengthDelimited 编码长度定界字段 (Wire Type 2)
func (p *ProtobufCodec) EncodeLengthDelimited(fieldNumber int, data []byte) []byte {
	tag := p.EncodeTag(fieldNumber, 2)
	lenBytes := p.EncodeVarint(uint64(len(data)))
	res := make([]byte, 0, len(tag)+len(lenBytes)+len(data))
	res = append(res, tag...)
	res = append(res, lenBytes...)
	res = append(res, data...)
	return res
}

// EncodeStringField 编码 UTF-8 字符串字段
func (p *ProtobufCodec) EncodeStringField(fieldNumber int, s string) []byte {
	return p.EncodeLengthDelimited(fieldNumber, []byte(s))
}

// EncodeVarintField 编码 Varint 字段 (Wire Type 0)
func (p *ProtobufCodec) EncodeVarintField(fieldNumber int, value uint64) []byte {
	tag := p.EncodeTag(fieldNumber, 0)
	val := p.EncodeVarint(value)
	res := make([]byte, 0, len(tag)+len(val))
	res = append(res, tag...)
	res = append(res, val...)
	return res
}

// ReadFields 解析 Protobuf 二进制字段
func (p *ProtobufCodec) ReadFields(buffer []byte) ([]ProtoField, error) {
	var fields []ProtoField
	offset := 0
	for offset < len(buffer) {
		tag, nextOffset, err := p.DecodeVarint(buffer, offset)
		if err != nil {
			break
		}
		offset = nextOffset
		fieldNum := int(tag >> 3)
		wireType := int(tag & 0x7)

		switch wireType {
		case 0: // Varint
			v, next, err := p.DecodeVarint(buffer, offset)
			if err != nil {
				return fields, err
			}
			offset = next
			fields = append(fields, ProtoField{
				FieldNumber: fieldNum,
				WireType:    wireType,
				VarintValue: v,
			})
		case 2: // Length-delimited
			lenVal, next, err := p.DecodeVarint(buffer, offset)
			if err != nil {
				return fields, err
			}
			if lenVal > uint64(len(buffer)-next) {
				return fields, fmt.Errorf("unexpected EOF in length-delimited field: length %d exceeds remaining %d", lenVal, len(buffer)-next)
			}
			end := next + int(lenVal)
			bytesVal := buffer[next:end]
			offset = end
			fields = append(fields, ProtoField{
				FieldNumber: fieldNum,
				WireType:    wireType,
				BytesValue:  bytesVal,
			})
		case 5: // 32-bit
			if offset+4 > len(buffer) {
				return fields, fmt.Errorf("unexpected EOF in 32-bit field")
			}
			offset += 4
		case 1: // 64-bit
			if offset+8 > len(buffer) {
				return fields, fmt.Errorf("unexpected EOF in 64-bit field")
			}
			offset += 8
		default:
			return fields, fmt.Errorf("unsupported wire type: %d", wireType)
		}
	}
	return fields, nil
}

// CreateMinimalUserStatus 构造最小 UserStatus 载荷 (Field 3 = name, Field 7 = email)
func (p *ProtobufCodec) CreateMinimalUserStatus(email, name string) []byte {
	effectiveName := name
	if effectiveName == "" {
		effectiveName = email
	}
	var buf []byte
	buf = append(buf, p.EncodeStringField(3, effectiveName)...)
	buf = append(buf, p.EncodeStringField(7, email)...)
	return buf
}

// CreateOAuthInfo 构造 OAuthTokenInfo 载荷
func (p *ProtobufCodec) CreateOAuthInfo(accessToken, refreshToken string, expirySeconds int64, idToken string, isGcpTos bool) []byte {
	var bufs []byte
	bufs = append(bufs, p.EncodeStringField(1, accessToken)...)
	bufs = append(bufs, p.EncodeStringField(2, "Bearer")...)
	bufs = append(bufs, p.EncodeStringField(3, refreshToken)...)

	// Field 4: Length-delimited Timestamp (Field 1 = expirySeconds, Field 2 = 0)
	var timestampInner []byte
	timestampInner = append(timestampInner, p.EncodeVarintField(1, uint64(expirySeconds))...)
	timestampInner = append(timestampInner, p.EncodeVarintField(2, 0)...)
	bufs = append(bufs, p.EncodeLengthDelimited(4, timestampInner)...)

	if idToken != "" {
		bufs = append(bufs, p.EncodeStringField(5, idToken)...)
	}
	if isGcpTos {
		bufs = append(bufs, p.EncodeVarintField(6, 1)...)
	}
	return bufs
}

// CreateUnifiedStateEntry 构造统一状态封装体 (返回 Base64 编码的最终 Topic 字符串)
func (p *ProtobufCodec) CreateUnifiedStateEntry(sentinelKey string, payload []byte) string {
	topic := p.encodeUnifiedStateEntry(sentinelKey, base64.StdEncoding.EncodeToString(payload))
	return base64.StdEncoding.EncodeToString(topic)
}

func (p *ProtobufCodec) encodeUnifiedStateEntry(sentinelKey, base64Payload string) []byte {
	row := p.EncodeStringField(1, base64Payload)
	var dataEntry []byte
	dataEntry = append(dataEntry, p.EncodeStringField(1, sentinelKey)...)
	dataEntry = append(dataEntry, p.EncodeLengthDelimited(2, row)...)

	return p.EncodeLengthDelimited(1, dataEntry)
}

// forEachUnifiedEntryPayload 解码 UnifiedStateSync Base64 主题串并遍历匹配 sentinelKey 的内层载荷字段。
func (p *ProtobufCodec) forEachUnifiedEntryPayload(raw, sentinelKey string, visit func(l4Fields []ProtoField) bool) error {
	topBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("failed to base64 decode top level: %w", err)
	}

	l1Fields, err := p.ReadFields(topBytes)
	if err != nil {
		return err
	}

	for _, f1 := range l1Fields {
		if f1.FieldNumber != 1 || f1.BytesValue == nil {
			continue
		}
		l2Fields, _ := p.ReadFields(f1.BytesValue)
		if !hasUnifiedEntryKey(l2Fields, sentinelKey) {
			continue
		}
		for _, f2 := range l2Fields {
			if f2.FieldNumber != 2 || f2.BytesValue == nil {
				continue
			}
			l3Fields, _ := p.ReadFields(f2.BytesValue)
			for _, f3 := range l3Fields {
				if f3.BytesValue == nil {
					continue
				}
				innerBytes, err := base64.StdEncoding.DecodeString(string(f3.BytesValue))
				if err != nil || len(innerBytes) == 0 {
					continue
				}
				l4Fields, err := p.ReadFields(innerBytes)
				if err != nil {
					continue
				}
				if visit(l4Fields) {
					return nil
				}
			}
		}
	}
	return nil
}

// rewriteProtoBytes 只替换指定的 bytes 字段，其他字段按原始字节保留。
func rewriteProtoBytes(data []byte, number int, replace func([]byte) ([]byte, error)) ([]byte, error) {
	codec := &ProtobufCodec{}
	var out []byte
	for offset := 0; offset < len(data); {
		start := offset
		tag, next, err := codec.DecodeVarint(data, offset)
		if err != nil || tag>>3 == 0 {
			return nil, fmt.Errorf("invalid protobuf field")
		}
		offset = next
		switch tag & 7 {
		case 0:
			_, offset, err = codec.DecodeVarint(data, offset)
		case 1:
			offset += 8
		case 2:
			var size uint64
			size, offset, err = codec.DecodeVarint(data, offset)
			if err != nil || size > uint64(len(data)-offset) {
				return nil, fmt.Errorf("invalid protobuf length")
			}
			end := offset + int(size)
			if int(tag>>3) == number {
				value, replaceErr := replace(data[offset:end])
				if replaceErr != nil {
					return nil, replaceErr
				}
				out = append(out, codec.EncodeLengthDelimited(number, value)...)
				offset = end
				continue
			}
			offset = end
		case 5:
			offset += 4
		default:
			return nil, fmt.Errorf("unsupported protobuf wire type")
		}
		if err != nil || offset > len(data) {
			return nil, fmt.Errorf("truncated protobuf field")
		}
		out = append(out, data[start:offset]...)
	}
	return out, nil
}

func hasUnifiedEntryKey(fields []ProtoField, key string) bool {
	for _, field := range fields {
		if field.FieldNumber == 1 && field.WireType == 2 && string(field.BytesValue) == key {
			return true
		}
	}
	return false
}

// NormalizeAccountTier 将宿主原始档位文本归一化为 Studio 账号档位。
// IDE 的 state.vscdb 可能保存 G1-PRO-TIER 这类展示值，不能直接透传。
func NormalizeAccountTier(raw string, fallback model.AccountTier) model.AccountTier {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(lower, "ultra"):
		return model.TierUltra
	case strings.Contains(lower, "enterprise"):
		return model.TierEnterprise
	case strings.Contains(lower, "pro"):
		return model.TierPro
	case strings.Contains(lower, "free"):
		return model.TierFree
	default:
		return fallback
	}
}
