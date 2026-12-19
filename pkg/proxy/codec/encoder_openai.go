package codec

import (
	"encoding/json"
	"fmt"
	"time"
)

// OpenAI Chat Completions 下游 SSE 编码器。
//
// 供直接使用 OpenAI 协议调用本地代理的客户端（/v1/chat/completions）使用。

// finish_reason 与 content 在协议中允许显式 null，不能使用 omitempty。
type chatResponse struct {
	Choices []chatChoice `json:"choices"`
	Created int64        `json:"created"`
	ID      string       `json:"id"`
	Model   string       `json:"model"`
	Object  string       `json:"object"`
	Usage   *chatUsage   `json:"usage,omitempty"`
}

type chatChoice struct {
	Delta        *chatDelta   `json:"delta,omitempty"`
	FinishReason *string      `json:"finish_reason"`
	Index        int          `json:"index"`
	Message      *chatMessage `json:"message,omitempty"`
}

type chatDelta struct {
	Content   string          `json:"content,omitempty"`
	Reasoning string          `json:"reasoning_content,omitempty"`
	ToolCalls []chatToolDelta `json:"tool_calls,omitempty"`
}

type chatToolDelta struct {
	Function chatFunctionDelta `json:"function"`
	ID       string            `json:"id,omitempty"`
	Index    int               `json:"index"`
	Type     string            `json:"type"`
}

type chatFunctionDelta struct {
	Arguments string `json:"arguments"`
	Name      string `json:"name,omitempty"`
}

type chatMessage struct {
	Content   *string        `json:"content"`
	Reasoning string         `json:"reasoning_content,omitempty"`
	Role      string         `json:"role"`
	ToolCalls []chatToolCall `json:"tool_calls,omitempty"`
}

type chatToolCall struct {
	Function chatFunction `json:"function"`
	ID       string       `json:"id"`
	Type     string       `json:"type"`
}

type chatFunction struct {
	Arguments string `json:"arguments"`
	Name      string `json:"name"`
}

type chatUsage struct {
	Completion        int64            `json:"completion_tokens"`
	CompletionDetails map[string]int64 `json:"completion_tokens_details,omitempty"`
	Prompt            int64            `json:"prompt_tokens"`
	PromptDetails     map[string]int64 `json:"prompt_tokens_details,omitempty"`
	Total             int64            `json:"total_tokens"`
}

// OpenAIStreamEncoder 把中立分片编码为 OpenAI chat.completion.chunk 帧。
type OpenAIStreamEncoder struct {
	id      string
	model   string
	created int64

	finished  bool
	usage     *NeutralUsage
	hasFinish bool
}

// NewOpenAIStreamEncoder 创建 OpenAI 编码器。
func NewOpenAIStreamEncoder(model string) *OpenAIStreamEncoder {
	return &OpenAIStreamEncoder{
		id:      fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
		model:   model,
		created: time.Now().Unix(),
	}
}

// Encode 编码单个中立分片。
func (e *OpenAIStreamEncoder) Encode(chunk NeutralChunk) []string {
	if e.finished {
		return nil
	}

	switch chunk.Kind {
	case NeutralChunkMetadata:
		if chunk.ModelID != "" {
			e.model = chunk.ModelID
		}
		return nil

	case NeutralChunkText:
		if chunk.Text == "" {
			return nil
		}
		delta := chatDelta{Content: chunk.Text}
		return []string{e.chunkFrame(chunk.Index, delta, nil, nil)}

	case NeutralChunkReasoning:
		if chunk.Text == "" {
			return nil
		}
		return []string{e.chunkFrame(chunk.Index, chatDelta{Reasoning: chunk.Text}, nil, nil)}

	case NeutralChunkToolCall:
		call := chatToolDelta{Index: chunk.ToolIndex, Type: "function", ID: chunk.ToolID, Function: chatFunctionDelta{Name: chunk.ToolName, Arguments: chunk.ArgsText}}
		return []string{e.chunkFrame(chunk.Index, chatDelta{ToolCalls: []chatToolDelta{call}}, nil, nil)}

	case NeutralChunkCompleted:
		e.usage = e.usage.Merge(chunk.Usage)
		if chunk.FinishReason == nil {
			return nil
		}
		e.hasFinish = true
		reason := openAIFinishReason(chunk.FinishReason)
		// 终止帧内嵌 usage，随后 Finish 再补独立 usage 帧
		return []string{e.chunkFrame(chunk.Index, chatDelta{}, &reason, openAIUsagePayload(e.usage))}
	case NeutralChunkError:
		e.finished = true
		failure := chunk.upstreamError()
		failure.Type = "upstream_error"
		raw, _ := json.Marshal(struct {
			Error upstreamError `json:"error"`
		}{Error: failure})
		return []string{"data: " + string(raw) + "\n\n", doneFrame}

	}

	return nil
}

// Finish 结束流：补发 usage 帧与 [DONE]。
func (e *OpenAIStreamEncoder) Finish() []string {
	if e.finished {
		return nil
	}
	frames := make([]string, 0, 2)

	// 未收到 finish_reason 时补一个 stop，避免客户端悬挂
	if !e.hasFinish {
		reason := "stop"
		frames = append(frames, e.chunkFrame(0, chatDelta{}, &reason, nil))
	}

	if e.usage != nil {
		frames = append(frames, e.frame([]chatChoice{}, openAIUsagePayload(e.usage)))
	}
	frames = append(frames, doneFrame)
	e.finished = true
	return frames
}

// Usage 返回聚合后的用量。
func (e *OpenAIStreamEncoder) Usage() *NeutralUsage {
	return e.usage
}

func (e *OpenAIStreamEncoder) chunkFrame(index int, delta chatDelta, finishReason *string, usage *chatUsage) string {
	return e.frame([]chatChoice{{Index: index, Delta: &delta, FinishReason: finishReason}}, usage)
}

func (e *OpenAIStreamEncoder) frame(choices []chatChoice, usage *chatUsage) string {
	payload := chatResponse{ID: e.id, Object: "chat.completion.chunk", Created: e.created, Model: e.model, Choices: choices, Usage: usage}
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return "data: " + string(raw) + "\n\n"
}

// openAIFinishReason 把中立终止原因映射为 OpenAI finish_reason。
func openAIFinishReason(reason *string) string {
	switch NeutralFinishReason(reason) {
	case "MAX_TOKENS":
		return "length"
	case "TOOL_CALL":
		return "tool_calls"
	case "SAFETY":
		return "content_filter"
	default:
		return "stop"
	}
}

// openAIUsagePayload 生成 OpenAI usage 对象。
func openAIUsagePayload(usage *NeutralUsage) *chatUsage {
	if usage == nil {
		return nil
	}
	input, output := inclusiveInputTokens(usage), inclusiveOutputTokens(usage)
	result := &chatUsage{Prompt: input, Completion: output, Total: input + output}
	if usage.TotalTokens != nil && *usage.TotalTokens != 0 {
		result.Total = *usage.TotalTokens
	}
	if usage.CacheReadTokens != nil && *usage.CacheReadTokens > 0 {
		result.PromptDetails = map[string]int64{"cached_tokens": *usage.CacheReadTokens}
	}
	if usage.ReasoningTokens != nil && *usage.ReasoningTokens > 0 {
		result.CompletionDetails = map[string]int64{"reasoning_tokens": *usage.ReasoningTokens}
	}
	return result
}
