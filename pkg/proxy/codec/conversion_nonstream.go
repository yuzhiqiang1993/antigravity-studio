package codec

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// NonStreamResult 保存中立非流式编解码结果与原始用量/回放信息，供上层组装 SSEMetrics。
type NonStreamResult struct {
	Payload            []byte
	Usage              *NeutralUsage
	OutputChars        int
	ResponseModelID    string
	ResponseError      bool
	HistoryReplay      *HistoryReplayReceipt
	ResponsesReasoning []ResponsesReasoningBundle
}

// ConvertNonStreamRaw 把上游非流式响应转换为下游协议响应体及元信息。
func ConvertNonStreamRaw(
	body []byte,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
) (*NonStreamResult, error) {
	adapter, ok := protocolAdapters[providerProtocol]
	if !ok {
		return nil, NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("暂不支持的 Provider 协议: %s", providerProtocol))
	}
	chunks, err := adapter.DecodeResponse(body)
	if err != nil {
		return nil, NewConversionFailure(model.ErrorSourceUpstreamProtocol, err)
	}
	replayObserver := NewHistoryReplayObserver()
	responsesObserver := NewResponsesReasoningObserver()
	// 分片由当前解码器独占，按原顺序原地筛选，不复制整段响应。
	portable := chunks[:0]
	var responseModelID string
	for _, chunk := range chunks {
		replayObserver.Observe(chunk)
		responsesObserver.Observe(chunk)
		if chunk.Kind == NeutralChunkError {
			return nil, NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("上游响应异常: %s", chunk.ErrMessage))
		}
		normalized, keep := NormalizeChunkForDownstream(chunk, providerProtocol, downstream)
		if !keep {
			continue
		}
		if responseModelID == "" && normalized.Kind == NeutralChunkMetadata {
			responseModelID = normalized.ModelID
		}
		portable = append(portable, normalized)
	}
	chunks = portable
	result, err := EncodeNeutralNonStreamRaw(chunks, downstream, cloudCode, modelID)
	if err != nil {
		var convErr *ConversionFailure
		if errors.As(err, &convErr) {
			return nil, err
		}
		return nil, NewConversionFailure(model.ErrorSourceStudioAdapter, err)
	}
	result.ResponseModelID = responseModelID
	result.HistoryReplay = replayObserver.Receipt()
	result.ResponsesReasoning = responsesObserver.Bundles()
	return result, nil
}

// EncodeNeutralNonStreamRaw 把中立分片聚合后编码为下游非流式响应体。
func EncodeNeutralNonStreamRaw(
	chunks []NeutralChunk,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
) (*NonStreamResult, error) {
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkError {
			return nil, fmt.Errorf("上游响应异常: %s", chunk.ErrMessage)
		}
	}
	agg := aggregateNeutralChunks(chunks, downstream)
	if agg.modelID == "" {
		agg.modelID = modelID
	}
	if err := validateAggregatedNeutral(agg); err != nil {
		return nil, err
	}

	var payload []byte
	var err error
	switch downstream {
	case DownstreamOpenAIChat:
		payload, err = encodeOpenAINonStream(agg)
	case DownstreamAnthropic:
		payload, err = encodeAnthropicNonStream(agg)
	case DownstreamOpenAIResponses:
		payload, err = encodeResponsesNonStream(agg)
	default:
		payload, err = encodeGeminiNonStream(agg, cloudCode)
	}
	if err != nil {
		return nil, err
	}

	return &NonStreamResult{
		Payload:       payload,
		Usage:         agg.usage,
		OutputChars:   agg.outputChars,
		ResponseError: false,
	}, nil
}

// ---------------------------------------------------------------------------
// 非流式聚合
// ---------------------------------------------------------------------------

type aggregatedTool struct {
	index     int
	id, name  string
	arguments strings.Builder
	input     json.RawMessage
}

func (t *aggregatedTool) argsText() string {
	if text := strings.TrimSpace(t.arguments.String()); text != "" {
		return text
	}
	return "{}"
}

type aggregatedCandidate struct {
	index           int
	text, reasoning strings.Builder
	geminiParts     []geminiPart
	images          []geminiInlineData
	toolCalls       map[int]*aggregatedTool
	tools           []*aggregatedTool
	finishReason    *string
}

type aggregatedNeutral struct {
	modelID, responseID string
	candidates          []*aggregatedCandidate
	usage               *NeutralUsage
	outputChars         int
}

func aggregateNeutralChunks(chunks []NeutralChunk, downstream DownstreamProtocol) *aggregatedNeutral {
	agg := &aggregatedNeutral{}
	byIndex := make(map[int]*aggregatedCandidate)
	candidate := func(index int) *aggregatedCandidate {
		if found := byIndex[index]; found != nil {
			return found
		}
		cand := &aggregatedCandidate{index: index}
		byIndex[index] = cand
		agg.candidates = append(agg.candidates, cand)
		return cand
	}
	gemini := downstream != DownstreamOpenAIChat && downstream != DownstreamOpenAIResponses && downstream != DownstreamAnthropic
	for _, chunk := range chunks {
		switch chunk.Kind {
		case NeutralChunkMetadata:
			if chunk.ModelID != "" {
				agg.modelID = chunk.ModelID
			}
			if id := SafeResponseID(chunk.ResponseID); id != "" {
				agg.responseID = id
			}
		case NeutralChunkText, NeutralChunkReasoning:
			cand := candidate(chunk.Index)
			if chunk.Kind == NeutralChunkText {
				agg.outputChars += utf8.RuneCountInString(chunk.Text)
			}
			if gemini {
				cand.geminiParts = append(cand.geminiParts, geminiTextPart(chunk))
			} else if chunk.Kind == NeutralChunkText {
				cand.text.WriteString(chunk.Text)
			} else {
				cand.reasoning.WriteString(chunk.Text)
			}
		case NeutralChunkInlineData:
			if chunk.Data != "" {
				cand := candidate(chunk.Index)
				if gemini {
					cand.images = append(cand.images, geminiInlineData{MimeType: chunk.MimeType, Data: chunk.Data})
				}
			}
		case NeutralChunkToolCall:
			cand := candidate(chunk.Index)
			if cand.toolCalls == nil {
				cand.toolCalls = make(map[int]*aggregatedTool)
			}
			tool, ok := cand.toolCalls[chunk.ToolIndex]
			if !ok {
				tool = &aggregatedTool{index: chunk.ToolIndex}
				cand.toolCalls[chunk.ToolIndex] = tool
			}
			if chunk.ToolID != "" {
				tool.id = chunk.ToolID
			}
			if chunk.ToolName != "" {
				tool.name = chunk.ToolName
			}
			tool.arguments.WriteString(chunk.ArgsText)
		case NeutralChunkCompleted:
			agg.usage = agg.usage.Merge(chunk.Usage)
			if chunk.FinishReason != nil {
				candidate(chunk.Index).finishReason = chunk.FinishReason
			}
		}
	}
	if len(agg.candidates) == 0 {
		candidate(0)
	}
	slices.SortFunc(agg.candidates, func(a, b *aggregatedCandidate) int { return cmp.Compare(a.index, b.index) })
	return agg
}

// 各编码器复用已按序校验的工具调用，避免二次排序或重复解码 JSON 对象。
func validateAggregatedNeutral(agg *aggregatedNeutral) error {
	for _, cand := range agg.candidates {
		for _, index := range slices.Sorted(maps.Keys(cand.toolCalls)) {
			tool := cand.toolCalls[index]
			if strings.TrimSpace(tool.name) == "" {
				continue
			}
			input, err := ParseToolArgumentsObject(tool.arguments.String())
			if err != nil {
				return NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("工具 %s 参数无效: %w", tool.name, err))
			}
			tool.input = input
			cand.tools = append(cand.tools, tool)
		}
		if NeutralFinishReason(cand.finishReason) == "TOOL_CALL" && len(cand.tools) == 0 {
			return NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("上游声称返回工具调用，但未提供有效工具"))
		}
	}
	return nil
}
