package codec

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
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

// 同一套候选结构供流式帧和完整响应使用。text 需要区分未提供与显式空串。
type geminiPart struct {
	FunctionCall     *geminiFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *geminiFunctionResponse `json:"functionResponse,omitempty"`
	InlineData       *geminiInlineData       `json:"inlineData,omitempty"`
	Text             *string                 `json:"text,omitempty"`
	Thought          bool                    `json:"thought,omitempty"`
	Signature        string                  `json:"thoughtSignature,omitempty"`
}

type geminiFunctionCall struct {
	Args json.RawMessage `json:"args"`
	ID   string          `json:"id,omitempty"`
	Name string          `json:"name"`
}

type geminiInlineData struct {
	Data     string `json:"data"`
	MimeType string `json:"mimeType"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
	Role  string       `json:"role"`
}

type geminiCandidate struct {
	Content      geminiContent `json:"content"`
	FinishReason string        `json:"finishReason,omitempty"`
	Index        int           `json:"index"`
}

type geminiResponse struct {
	Candidates   []geminiCandidate `json:"candidates"`
	Error        *upstreamError    `json:"error,omitempty"`
	ModelVersion string            `json:"modelVersion,omitempty"`
	ResponseID   string            `json:"responseId,omitempty"`
	Usage        *geminiUsage      `json:"usageMetadata,omitempty"`
}

type geminiUsage struct {
	Cached     *int64 `json:"cachedContentTokenCount,omitempty"`
	Candidates int64  `json:"candidatesTokenCount"`
	Prompt     int64  `json:"promptTokenCount"`
	Thoughts   *int64 `json:"thoughtsTokenCount,omitempty"`
	Total      int64  `json:"totalTokenCount"`
}

func geminiTextPart(chunk NeutralChunk) geminiPart {
	part := geminiPart{Text: new(chunk.Text), Thought: chunk.Kind == NeutralChunkReasoning}
	if part.Thought && chunk.Signature != nil {
		part.Signature = *chunk.Signature
	}
	return part
}

func modelCandidate(index int, parts []geminiPart, finish string) geminiCandidate {
	return geminiCandidate{Index: index, Content: geminiContent{Parts: parts, Role: "model"}, FinishReason: finish}
}

func (p geminiResponse) marshal(cloudCode bool) ([]byte, error) {
	if !cloudCode {
		return json.Marshal(p)
	}
	return json.Marshal(struct {
		Metadata struct{}       `json:"metadata"`
		Response geminiResponse `json:"response"`
		TraceID  string         `json:"traceId"`
	}{Response: p})
}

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

	toolEmitted map[int]bool
	err         error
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

	case NeutralChunkText, NeutralChunkReasoning:
		if chunk.Text == "" {
			return nil
		}
		return e.partFrame(chunk.Index, geminiTextPart(chunk))
	case NeutralChunkInlineData:
		return e.partFrame(chunk.Index, geminiPart{InlineData: &geminiInlineData{MimeType: chunk.MimeType, Data: chunk.Data}})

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

	indexes := slices.Sorted(maps.Keys(e.finishReasons))
	if len(indexes) == 0 {
		indexes = []int{0}
	}
	candidates := make([]geminiCandidate, 0, len(indexes))
	for _, index := range indexes {
		candidates = append(candidates, modelCandidate(index, []geminiPart{{Text: new("")}}, e.finishReasonFor(index)))
	}
	frames = append(frames, e.sse(geminiResponse{Candidates: candidates, ModelVersion: e.modelVersion, ResponseID: e.responseID, Usage: geminiUsageMetadata(e.usage)}))
	if !e.cloudCode && !e.JSONOnly {
		frames = append(frames, doneFrame)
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

func (e *GeminiStreamEncoder) partFrame(index int, part geminiPart) []string {
	candidate := modelCandidate(index, []geminiPart{part}, "")
	return []string{e.sse(geminiResponse{Candidates: []geminiCandidate{candidate}, ModelVersion: e.modelVersion, ResponseID: e.responseID})}
}

// flushTools 把聚合完成的工具调用编码为 functionCall 帧。
//
// choiceIndex < 0 表示不限制候选；toolIndex < 0 表示刷新全部待发工具。
func (e *GeminiStreamEncoder) flushTools(choiceIndex, toolIndex int) []string {
	if len(e.pendingTools) == 0 {
		return nil
	}
	// 已发工具仍保留在表中，用于去重和累计限额。受限候选不能补发残缺参数。
	ready := func(key [2]int, tool *geminiPendingStreamTool) bool {
		return tool != nil && !tool.emitted && tool.name != "" && !IsRestrictedFinishReason(e.finishReasons[key[0]])
	}
	var indexes [][2]int
	if choiceIndex >= 0 && toolIndex >= 0 {
		key := [2]int{choiceIndex, toolIndex}
		if !ready(key, e.pendingTools[key]) {
			return nil
		}
		indexes = [][2]int{key}
	} else {
		for key, tool := range e.pendingTools {
			if (choiceIndex < 0 || key[0] == choiceIndex) && (toolIndex < 0 || key[1] == toolIndex) && ready(key, tool) {
				indexes = append(indexes, key)
			}
		}
		slices.SortFunc(indexes, func(a, b [2]int) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	}

	frames := make([]string, 0, len(indexes))
	for _, key := range indexes {
		pending := e.pendingTools[key]
		args, err := ParseToolArgumentsObject(pending.arguments.String())
		if err != nil {
			e.err = fmt.Errorf("工具 %s 参数无效: %w", pending.name, err)
			e.finished = true
			return append(frames, e.errorFrames(NeutralChunk{Kind: NeutralChunkError, ErrMessage: e.err.Error(), ErrStatus: 502})...)
		}
		// 工具帧沿用独立的候选，不携带 modelVersion 或 responseId。
		part := geminiPart{FunctionCall: &geminiFunctionCall{Name: pending.name, ID: pending.id, Args: args}}
		candidate := modelCandidate(key[0], []geminiPart{part}, "")
		frames = append(frames, e.sse(geminiResponse{Candidates: []geminiCandidate{candidate}}))
		pending.emitted = true
		e.toolEmitted[key[0]] = true
	}
	return frames
}

func (e *GeminiStreamEncoder) finishReasonFor(index int) string {
	reason := NeutralFinishReason(e.finishReasons[index])
	if e.toolEmitted[index] && (reason == "STOP" || reason == "TOOL_CALL") {
		return "TOOL_CALL"
	}
	return reason
}

func (e *GeminiStreamEncoder) errorFrames(chunk NeutralChunk) []string {
	failure := chunk.upstreamError()
	text := fmt.Sprintf("\n\n[上游返回错误 (%d)]: %s", failure.Code, failure.Message)
	candidate := modelCandidate(0, []geminiPart{{Text: &text}}, "OTHER")
	frames := []string{e.sse(geminiResponse{Candidates: []geminiCandidate{candidate}, Error: &failure, ModelVersion: e.modelVersion, ResponseID: e.responseID})}
	if !e.cloudCode {
		frames = append(frames, doneFrame)
	}
	return frames
}

func (e *GeminiStreamEncoder) sse(payload geminiResponse) string {
	raw, err := payload.marshal(e.cloudCode)
	if err != nil {
		return ""
	}
	return "data: " + string(raw) + "\n\n"
}

// geminiUsageMetadata 生成 Gemini usageMetadata。
func geminiUsageMetadata(usage *NeutralUsage) *geminiUsage {
	if usage == nil {
		return nil
	}
	var input, output, reasoning, total int64
	if usage.InputTokens != nil {
		input = *usage.InputTokens
	}
	if usage.OutputTokens != nil {
		output = *usage.OutputTokens
	}
	if usage.ReasoningTokens != nil {
		reasoning = *usage.ReasoningTokens
	}
	prompt := input
	if usage.InputExcludesCache {
		if usage.CacheReadTokens != nil {
			prompt += *usage.CacheReadTokens
		}
		if usage.CacheWriteTokens != nil {
			prompt += *usage.CacheWriteTokens
		}
	}
	if !usage.OutputExcludesReasoning && reasoning > 0 && output >= reasoning {
		output -= reasoning
	}
	if usage.TotalTokens != nil && *usage.TotalTokens > 0 {
		total = *usage.TotalTokens
	} else {
		total = prompt + output + reasoning
	}

	return &geminiUsage{Prompt: prompt, Candidates: output, Total: total, Thoughts: usage.ReasoningTokens, Cached: usage.CacheReadTokens}
}
