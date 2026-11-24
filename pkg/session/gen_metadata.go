package session

import (
	"math"
	"strings"
	"time"
)

// ParseProtoTimestamp 解析 google.protobuf.Timestamp 消息（field 1: seconds, field 2: nanos）。
func ParseProtoTimestamp(timestampBytes []byte) (int64, string) {
	if len(timestampBytes) == 0 {
		return 0, ""
	}
	fields, valid := readProtoFieldsWithStatus(timestampBytes)
	if !valid {
		return 0, ""
	}
	secField := findProtoField(fields, 1, 0)
	if secField == nil || secField.varint == 0 || secField.varint > math.MaxInt64 {
		return 0, ""
	}
	seconds := int64(secField.varint)
	if seconds <= 0 {
		return 0, ""
	}
	var nanos int64
	if nanoField := findProtoField(fields, 2, 0); nanoField != nil && nanoField.varint <= math.MaxInt64 {
		nanos = int64(nanoField.varint)
	}
	if nanos < 0 || nanos > 999_999_999 {
		nanos = 0
	}
	return seconds*1000 + nanos/1_000_000, time.Unix(seconds, nanos).UTC().Format(time.RFC3339Nano)
}

// GenMetadataFields 保留宿主 gen_metadata 的原始字段，不解释模型身份或计算用量。
// 字节切片引用输入，nil 表示字段缺失，空切片表示字段显式存在但为空。
type GenMetadataFields struct {
	StepID             string
	ModelID            string
	DisplayName        string
	ModelEnum          string
	Usage              []byte
	FirstTokenDuration []byte
	StreamingDuration  []byte
	CreatedAt          []byte
}

// DecodeGenMetadata 读取外层及 chat_model；返回值仅表示这两层格式是否完整。
// usage、Duration 和 Timestamp 保留原始字节，由各调用方按自己的统计口径解释。
func DecodeGenMetadata(blob []byte) (GenMetadataFields, bool) {
	var out GenMetadataFields
	topFields, topValid := readProtoFieldsWithStatus(blob)
	out.StepID = string(genMetadataBytes(topFields, 4))
	chatModel := genMetadataBytes(topFields, 1)
	if len(chatModel) == 0 {
		return out, false
	}
	chatFields, chatValid := readProtoFieldsWithStatus(chatModel)
	out.ModelID = string(genMetadataBytes(chatFields, 19))
	out.DisplayName = string(genMetadataBytes(chatFields, 21))
	out.Usage = genMetadataBytes(chatFields, 4)
	out.FirstTokenDuration = genMetadataBytes(chatFields, 11)
	out.StreamingDuration = genMetadataBytes(chatFields, 12)

	if timeFields, valid := readProtoFieldsWithStatus(genMetadataBytes(chatFields, 9)); valid {
		out.CreatedAt = genMetadataBytes(timeFields, 4)
	}
	for _, field := range chatFields {
		if field.number != 20 || field.wire != 2 {
			continue
		}
		pair, valid := readProtoFieldsWithStatus(field.bytes)
		if !valid || string(genMetadataBytes(pair, 1)) != "model_enum" {
			continue
		}
		if value := findProtoField(pair, 2, 2); value != nil {
			out.ModelEnum = strings.TrimSpace(string(value.bytes))
			break
		}
	}
	return out, topValid && chatValid
}

func genMetadataBytes(fields []protoField, number int) []byte {
	if field := findProtoField(fields, number, 2); field != nil {
		return field.bytes
	}
	return nil
}

const (
	minSessionDBStreamTPSMs  = 250
	maxSessionDBPlausibleTPS = 600.0
)

func extractGenMetadataRowStats(blob []byte) (totalTokens int64, contextTokens int64, modelID string) {
	row := extractGenMetadataRow(blob)
	return row.TotalTokens, row.ContextTokens, row.ModelID
}

func extractGenMetadataRow(blob []byte) SessionDBGenRow {
	metadata, _ := DecodeGenMetadata(blob)
	row := SessionDBGenRow{
		ModelID:             strings.TrimSpace(metadata.ModelID),
		FirstTokenMs:        parseProtoDurationMillis(metadata.FirstTokenDuration),
		StreamingDurationMs: parseProtoDurationMillis(metadata.StreamingDuration),
	}
	if metadata.ModelID == "" {
		row.ModelID = strings.TrimSpace(metadata.DisplayName)
	}
	if row.FirstTokenMs > 0 || row.StreamingDurationMs > 0 {
		row.DurationMs = row.FirstTokenMs + row.StreamingDurationMs
	}
	if len(metadata.Usage) == 0 {
		return row
	}
	uFields := readProtoFields(metadata.Usage)
	readCount := func(num int) int64 {
		f := findProtoField(uFields, num, 0)
		if f == nil || f.varint > math.MaxInt64 {
			return 0
		}
		return int64(f.varint)
	}
	row.InputTokens = readCount(2)
	row.CacheWrite = readCount(4)
	row.CacheRead = readCount(5)
	row.Reasoning = readCount(9)
	if findProtoField(uFields, 10, 0) != nil {
		row.OutputText = readCount(10)
		row.OutputTotal = row.OutputText + row.Reasoning
	} else {
		row.OutputTotal = readCount(3)
		if row.OutputTotal >= row.Reasoning {
			row.OutputText = row.OutputTotal - row.Reasoning
		} else {
			row.OutputTotal = row.Reasoning
		}
	}
	for _, v := range []int64{row.InputTokens, row.CacheWrite, row.CacheRead, row.OutputTotal} {
		if v > 0 && v <= math.MaxInt64-row.TotalTokens {
			row.TotalTokens += v
		}
	}
	for _, v := range []int64{row.InputTokens, row.CacheWrite, row.CacheRead, row.OutputText} {
		if v > 0 && v <= math.MaxInt64-row.ContextTokens {
			row.ContextTokens += v
		}
	}
	if row.StreamingDurationMs >= minSessionDBStreamTPSMs && row.OutputTotal > 0 {
		tps := float64(row.OutputTotal) / (float64(row.StreamingDurationMs) / 1000.0)
		if !math.IsNaN(tps) && !math.IsInf(tps, 0) && tps > 0 && tps <= maxSessionDBPlausibleTPS {
			row.TokensPerSecond = math.Round(tps*10) / 10
		}
	}
	return row
}
