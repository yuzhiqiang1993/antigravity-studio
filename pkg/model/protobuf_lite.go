package model

import (
	"encoding/binary"
	"fmt"
)

// Protobuf wire types.
const (
	WireVarint      = 0
	WireFixed64     = 1
	WireLengthDelim = 2
	WireFixed32     = 5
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
	if pos < 0 || pos >= end || end > len(data) {
		return 0, pos, false
	}
	v, n := binary.Uvarint(data[pos:end])
	if n <= 0 {
		return 0, pos, false
	}
	return v, pos + n, true
}

// ReadProtoFields 严格解析一段二进制 Protobuf 数据，提取所有顶层字段。
// 格式损坏或被截断时返回错误。
func ReadProtoFields(data []byte) ([]ProtoField, error) {
	fields, err := readProtoFieldsInternal(data, false)
	if err != nil {
		return nil, err
	}
	return fields, nil
}

// ReadProtoFieldsWithStatus 解析二进制 Protobuf 数据，并返回格式是否完整有效。
// 遇到非法 tag、未知 wireType 或截断越界时，保留已成功解析的前缀字段切片并返回 false。
func ReadProtoFieldsWithStatus(data []byte) ([]ProtoField, bool) {
	fields, err := readProtoFieldsInternal(data, true)
	return fields, err == nil
}

func readProtoFieldsInternal(data []byte, strictStatus bool) ([]ProtoField, error) {
	var fields []ProtoField
	pos := 0
	end := len(data)

	for pos < end {
		tag, nextPos, ok := DecodeVarint(data, pos, end)
		if strictStatus {
			if !ok || tag>>3 == 0 || tag>>3 > (1<<29)-1 {
				return fields, fmt.Errorf("invalid protobuf tag at %d", pos)
			}
		} else {
			if !ok || tag == 0 {
				break
			}
		}
		pos = nextPos
		fieldNum := int(tag >> 3)
		wireType := int(tag & 0x7)
		if !strictStatus && fieldNum <= 0 {
			break
		}

		switch wireType {
		case WireVarint:
			val, nextPos, ok := DecodeVarint(data, pos, end)
			if !ok {
				return fields, fmt.Errorf("truncated varint at %d", pos)
			}
			pos = nextPos
			fields = append(fields, ProtoField{Number: fieldNum, WireType: wireType, Varint: val})

		case WireLengthDelim:
			length, nextPos, ok := DecodeVarint(data, pos, end)
			if !ok {
				return fields, fmt.Errorf("truncated length-delimited at %d", pos)
			}
			pos = nextPos
			if length > uint64(end-pos) {
				return fields, fmt.Errorf("length out of bounds: %d", length)
			}
			l := int(length)
			body := data[pos : pos+l]
			pos += l
			fields = append(fields, ProtoField{Number: fieldNum, WireType: wireType, Bytes: body})

		case WireFixed64:
			if pos+8 > end {
				return fields, fmt.Errorf("truncated fixed64 at %d", pos)
			}
			pos += 8
			fields = append(fields, ProtoField{Number: fieldNum, WireType: wireType})

		case WireFixed32:
			if pos+4 > end {
				return fields, fmt.Errorf("truncated fixed32 at %d", pos)
			}
			pos += 4
			fields = append(fields, ProtoField{Number: fieldNum, WireType: wireType})

		default:
			if strictStatus {
				return fields, fmt.Errorf("unknown wire type %d at %d", wireType, pos)
			}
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
