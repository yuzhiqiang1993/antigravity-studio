package store

import "fmt"

// ProtobufWireType 定义 Protobuf 线路类型。
const (
	wireVarint     = 0
	wireFixed64    = 1
	wireLengthDelim = 2
	wireFixed32    = 5
)

// ProtoField 代表从二进制 Protobuf blob 中解出的一个字段。
type ProtoField struct {
	Number   int
	WireType int
	Varint   uint64
	Bytes    []byte
}

func (f ProtoField) AsString() string {
	return string(f.Bytes)
}

// DecodeVarint 从 data[pos:end] 中解码一个无符号 varint。
func DecodeVarint(data []byte, pos, end int) (uint64, int, bool) {
	var res uint64
	var shift uint
	for pos < end {
		b := data[pos]
		pos++
		res |= uint64(b&0x7f) << shift
		if (b & 0x80) == 0 {
			return res, pos, true
		}
		shift += 7
		if shift >= 64 {
			return 0, pos, false
		}
	}
	return 0, pos, false
}

// ReadProtoFields 严格解析一段二进制 Protobuf 数据，提取所有顶层字段。
// 格式损坏或被截断时返回错误（1:1 对齐 CMP ProtobufLite.readFieldsStrict）。
func ReadProtoFields(data []byte) ([]ProtoField, error) {
	var fields []ProtoField
	pos := 0
	end := len(data)

	for pos < end {
		tag, nextPos, ok := DecodeVarint(data, pos, end)
		if !ok || tag == 0 {
			break
		}
		pos = nextPos
		fieldNum := int(tag >> 3)
		wireType := int(tag & 0x7)
		if fieldNum <= 0 {
			break
		}

		switch wireType {
		case wireVarint:
			val, nextPos, ok := DecodeVarint(data, pos, end)
			if !ok {
				return nil, fmt.Errorf("truncated varint at %d", pos)
			}
			pos = nextPos
			fields = append(fields, ProtoField{Number: fieldNum, WireType: wireType, Varint: val})

		case wireLengthDelim:
			length, nextPos, ok := DecodeVarint(data, pos, end)
			if !ok {
				return nil, fmt.Errorf("truncated length-delimited at %d", pos)
			}
			pos = nextPos
			l := int(length)
			if l < 0 || pos+l > end {
				return nil, fmt.Errorf("length out of bounds: %d", l)
			}
			body := data[pos : pos+l]
			pos += l
			fields = append(fields, ProtoField{Number: fieldNum, WireType: wireType, Bytes: body})

		case wireFixed64:
			if pos+8 > end {
				return nil, fmt.Errorf("truncated fixed64 at %d", pos)
			}
			pos += 8
			fields = append(fields, ProtoField{Number: fieldNum, WireType: wireType})

		case wireFixed32:
			if pos+4 > end {
				return nil, fmt.Errorf("truncated fixed32 at %d", pos)
			}
			pos += 4
			fields = append(fields, ProtoField{Number: fieldNum, WireType: wireType})

		default:
			// 未知 wireType，无法继续准确跳转，截断退出
			return fields, nil
		}
	}

	return fields, nil
}

// FindProtoField 在字段列表中查找指定编号与类型的字段。
func FindProtoField(fields []ProtoField, number int, wireType int) *ProtoField {
	for i := range fields {
		if fields[i].Number == number && fields[i].WireType == wireType {
			return &fields[i]
		}
	}
	return nil
}
