package codec

import (
	"errors"
	"fmt"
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
	portable := make([]NeutralChunk, 0, len(chunks))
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
		portable = append(portable, normalized)
	}
	chunks = portable
	// 只发布解码得到的上游元数据，不能使用编码阶段的 requested-model 回退值。
	responseModelID := ""
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkMetadata && chunk.ModelID != "" {
			responseModelID = chunk.ModelID
			break
		}
	}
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
	agg := aggregateNeutralChunks(chunks)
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
		OutputChars:   agg.totalOutputChars(),
		ResponseError: false,
	}, nil
}

// ---------------------------------------------------------------------------
// 非流式聚合
// ---------------------------------------------------------------------------

type neutralImage struct {
	mimeType string
	data     string
}

type aggregatedCandidate struct {
	index        int
	text         strings.Builder
	reasoning    strings.Builder
	geminiParts  []any
	images       []neutralImage
	toolCalls    map[int]*geminiPendingTool
	finishReason *string
}

type aggregatedNeutral struct {
	modelID    string
	responseID string
	candidates map[int]*aggregatedCandidate
	usage      *NeutralUsage
}

func (a *aggregatedNeutral) candidate(index int) *aggregatedCandidate {
	cand, ok := a.candidates[index]
	if !ok {
		cand = &aggregatedCandidate{index: index, toolCalls: make(map[int]*geminiPendingTool)}
		a.candidates[index] = cand
	}
	return cand
}

func (a *aggregatedNeutral) sortedCandidates() []*aggregatedCandidate {
	if len(a.candidates) == 0 {
		return []*aggregatedCandidate{{index: 0, toolCalls: make(map[int]*geminiPendingTool)}}
	}
	indexes := make([]int, 0, len(a.candidates))
	for index := range a.candidates {
		indexes = append(indexes, index)
	}
	slices.Sort(indexes)
	out := make([]*aggregatedCandidate, 0, len(indexes))
	for _, index := range indexes {
		out = append(out, a.candidates[index])
	}
	return out
}

func (a *aggregatedNeutral) totalOutputChars() int {
	total := 0
	for _, cand := range a.candidates {
		total += utf8.RuneCountInString(cand.text.String())
	}
	return total
}

func aggregateNeutralChunks(chunks []NeutralChunk) *aggregatedNeutral {
	agg := &aggregatedNeutral{candidates: make(map[int]*aggregatedCandidate)}
	for _, chunk := range chunks {
		switch chunk.Kind {
		case NeutralChunkMetadata:
			if chunk.ModelID != "" {
				agg.modelID = chunk.ModelID
			}
			if id := SafeResponseID(chunk.ResponseID); id != "" {
				agg.responseID = id
			}
		case NeutralChunkText:
			cand := agg.candidate(chunk.Index)
			cand.text.WriteString(chunk.Text)
			cand.geminiParts = append(cand.geminiParts, map[string]any{"text": chunk.Text})
		case NeutralChunkReasoning:
			cand := agg.candidate(chunk.Index)
			cand.reasoning.WriteString(chunk.Text)
			part := map[string]any{"text": chunk.Text, "thought": true}
			if chunk.Signature != nil && *chunk.Signature != "" {
				part["thoughtSignature"] = *chunk.Signature
			}
			cand.geminiParts = append(cand.geminiParts, part)
		case NeutralChunkInlineData:
			if chunk.Data != "" {
				cand := agg.candidate(chunk.Index)
				cand.images = append(cand.images, neutralImage{mimeType: chunk.MimeType, data: chunk.Data})
			}
		case NeutralChunkToolCall:
			cand := agg.candidate(chunk.Index)
			tool, ok := cand.toolCalls[chunk.ToolIndex]
			if !ok {
				tool = &geminiPendingTool{}
				cand.toolCalls[chunk.ToolIndex] = tool
			}
			if chunk.ToolID != "" {
				tool.id = chunk.ToolID
			}
			if chunk.ToolName != "" {
				tool.name = chunk.ToolName
			}
			tool.arguments += chunk.ArgsText
		case NeutralChunkCompleted:
			agg.usage = agg.usage.Merge(chunk.Usage)
			if chunk.FinishReason != nil {
				agg.candidate(chunk.Index).finishReason = chunk.FinishReason
			}
		}
	}
	return agg
}

func validateAggregatedNeutral(agg *aggregatedNeutral) error {
	for _, cand := range agg.sortedCandidates() {
		restricted := IsRestrictedFinishReason(cand.finishReason)
		validTools := 0
		for _, index := range sortedToolIndexes(cand.toolCalls) {
			tool := cand.toolCalls[index]
			if strings.TrimSpace(tool.name) == "" {
				continue
			}
			if _, err := ParseToolArgumentsObject(tool.arguments); err != nil {
				return NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("工具 %s 参数无效: %w", tool.name, err))
			}
			validTools++
		}
		if !restricted && NeutralFinishReason(cand.finishReason) == "TOOL_CALL" && validTools == 0 {
			return NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("上游声称返回工具调用，但未提供有效工具"))
		}
	}
	return nil
}

func sortedToolIndexes(tools map[int]*geminiPendingTool) []int {
	indexes := make([]int, 0, len(tools))
	for index := range tools {
		indexes = append(indexes, index)
	}
	slices.Sort(indexes)
	return indexes
}
