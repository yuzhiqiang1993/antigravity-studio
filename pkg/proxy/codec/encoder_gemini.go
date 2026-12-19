package codec

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Gemini / Cloud Code 下游 SSE 编码器。
//
//   - 文本 / 思考 / 内联图片即时成帧；
//   - 工具调用参数在本地聚合，候选正常结束时统一成帧；
//   - 候选完成与流终止解耦，最终帧统一携带 finishReason 与 usageMetadata。

// geminiPendingTool 非流式聚合中的工具调用。
type geminiPendingTool struct {
	id        string
	name      string
	arguments string
}

// 流式参数单独使用 Builder，保留非流式聚合共用的 geminiPendingTool。
type geminiPendingStreamTool struct {
	id        string
	name      string
	arguments strings.Builder
	emitted   bool
}

const (
	maxGeminiBufferedToolArgs = 4 << 20
	maxGeminiPendingTools     = 1024
	MaxResponseIDBytes        = 256
)

// SafeResponseID 校验上游响应 ID 的长度与字符安全性。
func SafeResponseID(id string) string {
	if id == "" || len(id) > MaxResponseIDBytes || !utf8.ValidString(id) ||
		strings.IndexFunc(id, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return ""
	}
	return id
}

// GeminiStreamEncoder 把中立分片编码为 Gemini 协议 SSE 帧。
type GeminiStreamEncoder struct {
	// JSONOnly 用于按 Gemini JSON 逐帧解码的宿主，额外的 [DONE] 会令已完成的调用报错。
	JSONOnly bool
	// cloudCode 为 true 时（/v1internal 路径）输出 {"response": {...}} 信封。
	cloudCode    bool
	modelVersion string
	responseID   string

	pendingTools      map[[2]int]*geminiPendingStreamTool // 候选序号、工具序号
	bufferedToolBytes int
	finishReasons     map[int]*string
	usage             *NeutralUsage
	finished          bool
	hasContent        bool
	toolEmitted       map[int]bool
	err               error
}

// NewGeminiStreamEncoder 创建 Gemini 编码器。
func NewGeminiStreamEncoder(cloudCode bool) *GeminiStreamEncoder {
	return &GeminiStreamEncoder{
		cloudCode:     cloudCode,
		pendingTools:  make(map[[2]int]*geminiPendingStreamTool),
		toolEmitted:   make(map[int]bool),
		finishReasons: make(map[int]*string),
	}
}

// Encode 编码单个中立分片，返回待下发的 SSE 帧。
func (e *GeminiStreamEncoder) Encode(chunk NeutralChunk) []string {
	if e.finished {
		return nil
	}

	switch chunk.Kind {
	case NeutralChunkMetadata:
		if chunk.ModelID != "" {
			e.modelVersion = chunk.ModelID
		}
		if id := SafeResponseID(chunk.ResponseID); id != "" {
			e.responseID = id
		}
		return nil

	case NeutralChunkText:
		if chunk.Text == "" {
			return nil
		}
		e.hasContent = true
		return []string{e.sse(e.candidatePayload(chunk.Index, []any{
			map[string]any{"text": chunk.Text},
		}, nil))}

	case NeutralChunkReasoning:
		if chunk.Text == "" {
			return nil
		}
		part := map[string]any{"thought": true, "text": chunk.Text}
		if chunk.Signature != nil && *chunk.Signature != "" {
			part["thoughtSignature"] = *chunk.Signature
		}
		return []string{e.sse(e.candidatePayload(chunk.Index, []any{part}, nil))}

	case NeutralChunkInlineData:
		return []string{e.sse(e.candidatePayload(chunk.Index, []any{
			map[string]any{"inlineData": map[string]any{
				"mimeType": chunk.MimeType,
				"data":     chunk.Data,
			}},
		}, nil))}

	case NeutralChunkToolCall:
		key := [2]int{chunk.Index, chunk.ToolIndex}
		pending, ok := e.pendingTools[key]
		if !ok {
			if len(e.pendingTools) >= maxGeminiPendingTools {
				e.err = fmt.Errorf("Gemini 流式工具调用条目数超过 %d 上限", maxGeminiPendingTools)
				e.finished = true
				return e.errorFrames(NeutralChunk{Kind: NeutralChunkError, ErrMessage: e.err.Error(), ErrStatus: 502})
			}
			pending = &geminiPendingStreamTool{}
			e.pendingTools[key] = pending
		}
		if chunk.ToolID != "" {
			pending.id = chunk.ToolID
		}
		if chunk.ToolName != "" {
			pending.name = chunk.ToolName
		}
		if len(chunk.ArgsText) > maxGeminiBufferedToolArgs-e.bufferedToolBytes {
			e.err = fmt.Errorf("Gemini 流式工具调用参数累计超过 %d 字节上限", maxGeminiBufferedToolArgs)
			e.finished = true
			return e.errorFrames(NeutralChunk{Kind: NeutralChunkError, ErrMessage: e.err.Error(), ErrStatus: 502})
		}
		e.bufferedToolBytes += len(chunk.ArgsText)
		pending.arguments.WriteString(chunk.ArgsText)
		if chunk.IsComplete {
			return e.flushTools(chunk.Index, chunk.ToolIndex)
		}
		return nil

	case NeutralChunkCompleted:
		e.usage = e.usage.Merge(chunk.Usage)
		if chunk.FinishReason != nil {
			e.finishReasons[chunk.Index] = chunk.FinishReason
		}
		if chunk.FinishReason != nil && IsNormalNeutralFinishReason(chunk.FinishReason) {
			return e.flushTools(chunk.Index, -1)
		}
		return nil

	case NeutralChunkError:
		e.finished = true
		return e.errorFrames(chunk)
	}

	return nil
}

// Finish 结束流：刷新工具调用、输出最终候选与 [DONE]。
func (e *GeminiStreamEncoder) Finish() []string {
	if e.finished {
		return nil
	}
	frames := e.flushTools(-1, -1)
	if e.err != nil {
		return frames
	}

	candidates := make([]any, 0, len(e.finishReasons)+1)
	indexes := e.candidateIndexes()
	for _, index := range indexes {
		reason := e.finishReasonFor(index)
		candidates = append(candidates, map[string]any{
			"index": index,
			"content": map[string]any{
				"role":  "model",
				"parts": []any{map[string]any{"text": ""}},
			},
			"finishReason": reason,
		})
	}

	payload := map[string]any{"candidates": candidates}
	if e.modelVersion != "" {
		payload["modelVersion"] = e.modelVersion
	}
	if e.responseID != "" {
		payload["responseId"] = e.responseID
	}
	if e.usage != nil {
		payload["usageMetadata"] = geminiUsageMetadata(e.usage)
	}
	frames = append(frames, e.sse(payload))
	if !e.cloudCode && !e.JSONOnly {
		frames = append(frames, "data: [DONE]\n\n")
	}
	e.finished = true
	return frames
}

// Usage 返回聚合后的用量。
func (e *GeminiStreamEncoder) Usage() *NeutralUsage {
	return e.usage
}

// Failure 返回流式编码期间遇到的有界缓冲溢出错误。
func (e *GeminiStreamEncoder) Failure() error {
	return e.err
}

// ---------------------------------------------------------------------------
// 内部实现
// ---------------------------------------------------------------------------

func (e *GeminiStreamEncoder) candidatePayload(index int, parts []any, extra map[string]any) map[string]any {
	payload := map[string]any{
		"candidates": []any{
			map[string]any{
				"index": index,
				"content": map[string]any{
					"role":  "model",
					"parts": parts,
				},
			},
		},
	}
	if e.modelVersion != "" {
		payload["modelVersion"] = e.modelVersion
	}
	if e.responseID != "" {
		payload["responseId"] = e.responseID
	}
	for key, value := range extra {
		payload[key] = value
	}
	return payload
}

// flushTools 把聚合完成的工具调用编码为 functionCall 帧。
//
// choiceIndex < 0 表示不限制候选；toolIndex < 0 表示刷新全部待发工具。
func (e *GeminiStreamEncoder) flushTools(choiceIndex, toolIndex int) []string {
	if len(e.pendingTools) == 0 {
		return nil
	}
	indexes := make([][2]int, 0, len(e.pendingTools))
	for key := range e.pendingTools {
		if (choiceIndex >= 0 && key[0] != choiceIndex) || (toolIndex >= 0 && key[1] != toolIndex) {
			continue
		}
		// 已完成的工具在 IsComplete 时已经发出，受限候选不能在 Finish 时补发残缺参数。
		if !IsRestrictedFinishReason(e.finishReasons[key[0]]) {
			indexes = append(indexes, key)
		}
	}
	slices.SortFunc(indexes, func(a, b [2]int) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })

	frames := make([]string, 0, len(indexes))
	for _, key := range indexes {
		pending := e.pendingTools[key]
		if pending.emitted || pending.name == "" {
			continue
		}
		args, err := ParseToolArgumentsObject(pending.arguments.String())
		if err != nil {
			e.err = fmt.Errorf("工具 %s 参数无效: %w", pending.name, err)
			e.finished = true
			return append(frames, e.errorFrames(NeutralChunk{Kind: NeutralChunkError, ErrMessage: e.err.Error(), ErrStatus: 502})...)
		}
		functionCall := map[string]any{"name": pending.name, "args": args}
		if pending.id != "" {
			functionCall["id"] = pending.id
		}
		// 工具帧不携带 modelVersion
		payload := map[string]any{
			"candidates": []any{
				map[string]any{
					"index": key[0],
					"content": map[string]any{
						"role":  "model",
						"parts": []any{map[string]any{"functionCall": functionCall}},
					},
				},
			},
		}
		frames = append(frames, e.sse(payload))
		pending.emitted = true
		e.toolEmitted[key[0]] = true
	}
	return frames
}

func (e *GeminiStreamEncoder) candidateIndexes() []int {
	set := make(map[int]struct{}, len(e.finishReasons)+1)
	for index := range e.finishReasons {
		set[index] = struct{}{}
	}
	if len(set) == 0 {
		set[0] = struct{}{}
	}
	indexes := make([]int, 0, len(set))
	for index := range set {
		indexes = append(indexes, index)
	}
	slices.Sort(indexes)
	return indexes
}

func (e *GeminiStreamEncoder) finishReasonFor(index int) string {
	reason := NeutralFinishReason(e.finishReasons[index])
	if e.toolEmitted[index] && (reason == "STOP" || reason == "TOOL_CALL") {
		return "TOOL_CALL"
	}
	return reason
}

func (e *GeminiStreamEncoder) errorFrames(chunk NeutralChunk) []string {
	message := chunk.ErrMessage
	if message == "" {
		message = "上游响应异常"
	}
	status := chunk.ErrStatus
	if status == 0 {
		status = 502
	}
	payload := map[string]any{
		"candidates": []any{
			map[string]any{
				"index": 0,
				"content": map[string]any{
					"role":  "model",
					"parts": []any{map[string]any{"text": fmt.Sprintf("\n\n[上游返回错误 (%d)]: %s", status, message)}},
				},
				"finishReason": "OTHER",
			},
		},
		"error": map[string]any{
			"code":    status,
			"message": message,
		},
	}
	if e.modelVersion != "" {
		payload["modelVersion"] = e.modelVersion
	}
	if e.responseID != "" {
		payload["responseId"] = e.responseID
	}
	frames := []string{e.sse(payload)}
	if !e.cloudCode {
		frames = append(frames, "data: [DONE]\n\n")
	}
	return frames
}

func (e *GeminiStreamEncoder) sse(payload map[string]any) string {
	target := payload
	if e.cloudCode {
		target = map[string]any{
			"response": payload,
			"traceId":  "",
			"metadata": map[string]any{},
		}
	}
	raw, err := json.Marshal(target)
	if err != nil {
		return ""
	}
	return "data: " + string(raw) + "\n\n"
}

// geminiUsageMetadata 生成 Gemini usageMetadata。
func geminiUsageMetadata(usage *NeutralUsage) map[string]any {
	var input, cacheRead, cacheWrite, output, reasoning, total int64
	if usage.InputTokens != nil {
		input = *usage.InputTokens
	}
	if usage.CacheReadTokens != nil {
		cacheRead = *usage.CacheReadTokens
	}
	if usage.CacheWriteTokens != nil {
		cacheWrite = *usage.CacheWriteTokens
	}
	if usage.OutputTokens != nil {
		output = *usage.OutputTokens
	}
	if usage.ReasoningTokens != nil {
		reasoning = *usage.ReasoningTokens
	}
	prompt := input
	if usage.InputExcludesCache {
		prompt += cacheRead + cacheWrite
	}
	if !usage.OutputExcludesReasoning && reasoning > 0 && output >= reasoning {
		output -= reasoning
	}
	if usage.TotalTokens != nil && *usage.TotalTokens > 0 {
		total = *usage.TotalTokens
	} else {
		total = prompt + output + reasoning
	}

	metadata := map[string]any{
		"promptTokenCount":     prompt,
		"candidatesTokenCount": output,
		"totalTokenCount":      total,
	}
	if usage.ReasoningTokens != nil {
		metadata["thoughtsTokenCount"] = reasoning
	}
	if usage.CacheReadTokens != nil {
		metadata["cachedContentTokenCount"] = cacheRead
	}
	return metadata
}
