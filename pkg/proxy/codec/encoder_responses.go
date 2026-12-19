package codec

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// ---------------------------------------------------------------------------
// 下游编码
// ---------------------------------------------------------------------------

// 收尾事件需要完整 item；超过此上限时发送错误，而不是无界缓存或伪造完整输出。
const maxResponsesBufferedText = 1 << 20

type responsesEvent struct {
	Arguments    string            `json:"arguments,omitempty"`
	CallID       string            `json:"call_id,omitempty"`
	ContentIndex *int              `json:"content_index,omitempty"`
	Delta        string            `json:"delta,omitempty"`
	Error        *upstreamError    `json:"error,omitempty"`
	Item         *responseOutput   `json:"item,omitempty"`
	ItemID       string            `json:"item_id,omitempty"`
	OutputIndex  *int              `json:"output_index,omitempty"`
	Part         *responsePart     `json:"part,omitempty"`
	Response     *responsesPayload `json:"response,omitempty"`
	SummaryIndex *int              `json:"summary_index,omitempty"`
	Text         string            `json:"text,omitempty"`
	Type         string            `json:"type"`
}

func (e responsesEvent) frame() string { return formatSSEFrame(e.Type, e) }

type responsesPayload struct {
	Created    int64             `json:"created_at,omitempty"`
	ID         string            `json:"id"`
	Incomplete map[string]string `json:"incomplete_details,omitempty"`
	Model      string            `json:"model"`
	Object     string            `json:"object,omitempty"`
	Output     []responseOutput  `json:"output"`
	Status     string            `json:"status"`
	Usage      *responseTokens   `json:"usage,omitempty"`
}

type responseTokens struct {
	Input         *int64           `json:"input_tokens,omitempty"`
	InputDetails  map[string]int64 `json:"input_tokens_details,omitempty"`
	Output        *int64           `json:"output_tokens,omitempty"`
	OutputDetails map[string]int64 `json:"output_tokens_details,omitempty"`
	Total         *int64           `json:"total_tokens,omitempty"`
}

// added 事件中的空数组和工具的空参数必须保留。未出现的字段则完全省略。
type responseOutput struct {
	Arguments *string        `json:"arguments,omitempty"`
	CallID    string         `json:"call_id,omitempty"`
	Content   []responsePart `json:"content,omitzero"`
	ID        string         `json:"id"`
	Name      *string        `json:"name,omitempty"`
	Namespace string         `json:"namespace,omitempty"`
	Role      string         `json:"role,omitempty"`
	Status    string         `json:"status,omitempty"`
	Summary   []responsePart `json:"summary,omitzero"`
	Type      string         `json:"type"`
}

type responsePart struct {
	Text string `json:"text"`
	Type string `json:"type"`
}

func outputEvent(kind string, index int, item responseOutput) string {
	return responsesEvent{Type: kind, OutputIndex: &index, Item: &item}.frame()
}

// ResponsesStreamEncoder 把中立分片编码为 Responses 事件流。
type ResponsesStreamEncoder struct {
	id      string
	model   string
	created int64

	started         bool
	finished        bool
	text, reasoning responseTextStream
	nextIndex       int
	bufferedBytes   int
	failure         error
	toolItems       map[int]*responsesToolItem
	finishReason    *string
	usage           *NeutralUsage
}

type responsesToolItem struct {
	id          string
	callID      string
	name        string
	namespace   string
	arguments   strings.Builder
	outputIndex int
	done        bool
}

// NewResponsesStreamEncoder 创建 Responses 编码器。
func NewResponsesStreamEncoder(modelID string) *ResponsesStreamEncoder {
	return &ResponsesStreamEncoder{
		id:        fmt.Sprintf("resp_%d", time.Now().UnixNano()),
		model:     modelID,
		created:   time.Now().Unix(),
		text:      responseTextStream{id: fmt.Sprintf("msg_%d", time.Now().UnixNano())},
		reasoning: responseTextStream{id: fmt.Sprintf("rs_%d", time.Now().UnixNano()), summary: true},
		toolItems: make(map[int]*responsesToolItem),
	}
}

// Encode 编码单个中立分片。
func (e *ResponsesStreamEncoder) Encode(chunk NeutralChunk) []string {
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
		return e.encodeTextDelta(&e.text, chunk.Text)

	case NeutralChunkReasoning:
		return e.encodeTextDelta(&e.reasoning, chunk.Text)

	case NeutralChunkToolCall:
		return e.encodeToolCall(chunk)

	case NeutralChunkCompleted:
		e.usage = e.usage.Merge(chunk.Usage)
		if chunk.FinishReason != nil {
			e.finishReason = chunk.FinishReason
		}
		return nil

	case NeutralChunkError:
		e.finished = true
		failure := upstreamError{Message: chunk.errorMessage(), Code: chunk.ErrStatus}
		e.failure = fmt.Errorf("%s", failure.Message)
		return []string{responsesEvent{Type: "error", Error: &failure}.frame()}
	}
	return nil
}

type responseTextStream struct {
	id      string
	index   int
	summary bool
	text    strings.Builder
}

func (r *responseTextStream) item(added bool) responseOutput {
	item := responseOutput{ID: r.id}
	if r.summary {
		item.Type = "reasoning"
		item.Summary = []responsePart{}
		if !added {
			item.Summary = append(item.Summary, responsePart{Type: "summary_text", Text: r.text.String()})
		}
	} else {
		item.Type, item.Role = "message", "assistant"
		item.Content = []responsePart{}
		if added {
			item.Status = "in_progress"
		} else {
			item.Content = append(item.Content, responsePart{Type: "output_text", Text: r.text.String()})
		}
	}
	return item
}

func (r *responseTextStream) partEvent(phase string) string {
	part := responsePart{Text: r.text.String(), Type: "output_text"}
	event := responsesEvent{ItemID: r.id, OutputIndex: &r.index, Part: &part}
	if r.summary {
		event.Type = "response.reasoning_summary_part." + phase
		event.SummaryIndex = new(0)
		part.Type = "summary_text"
	} else {
		event.Type = "response.content_part." + phase
		event.ContentIndex = new(0)
	}
	return event.frame()
}

func (r *responseTextStream) textEvent(delta string) string {
	event := responsesEvent{OutputIndex: &r.index}
	if r.summary {
		event.Type = "response.reasoning_summary_text."
		event.SummaryIndex = new(0)
		event.ItemID = r.id
	} else {
		event.Type = "response.output_text."
		event.ContentIndex = new(0)
	}
	if delta != "" {
		event.Type += "delta"
		event.Delta = delta
	} else {
		event.Type += "done"
		event.Text = r.text.String()
	}
	return event.frame()
}

func (e *ResponsesStreamEncoder) encodeTextDelta(stream *responseTextStream, text string) []string {
	if text == "" {
		return nil
	}
	if len(text) > maxResponsesBufferedText-e.bufferedBytes {
		message := "Responses 输出文本超过缓冲上限"
		if stream.summary {
			message = "Responses 思考文本超过缓冲上限"
		}
		return e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: message, ErrStatus: 502})
	}
	frames := e.ensureStart()
	if stream.text.Len() == 0 {
		stream.index = e.nextIndex
		e.nextIndex++
		frames = append(frames, outputEvent("response.output_item.added", stream.index, stream.item(true)), stream.partEvent("added"))
	}
	e.bufferedBytes += len(text)
	stream.text.WriteString(text)
	return append(frames, stream.textEvent(text))
}

func (e *ResponsesStreamEncoder) ensureStart() []string {
	if e.started {
		return nil
	}
	e.started = true
	response := responsesPayload{ID: e.id, Object: "response", Created: e.created, Model: e.model, Status: "in_progress", Output: []responseOutput{}}
	return []string{responsesEvent{Type: "response.created", Response: &response}.frame()}
}

// Finish 结束流：只发布已收到的完整 item 和真实用量。
func (e *ResponsesStreamEncoder) Finish() []string {
	if e.finished {
		return nil
	}
	frames := e.ensureStart()
	indexes := slices.Sorted(maps.Keys(e.toolItems))
	incomplete := e.finishReason != nil && !IsNormalNeutralFinishReason(e.finishReason)
	for _, index := range indexes {
		if !incomplete && !e.toolItems[index].done {
			frames = append(frames, e.Encode(NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: index, IsComplete: true})...)
			if e.finished {
				return frames
			}
		}
	}
	output := make([]responseOutput, e.nextIndex)
	for _, stream := range []*responseTextStream{&e.text, &e.reasoning} {
		if stream.text.Len() == 0 {
			continue
		}
		item := stream.item(false)
		output[stream.index] = item
		frames = append(frames, stream.textEvent(""), stream.partEvent("done"), outputEvent("response.output_item.done", stream.index, item))
	}
	for _, item := range e.toolItems {
		status := "in_progress"
		if item.done {
			status = "completed"
		}
		output[item.outputIndex] = item.payload(status)
	}
	response := finalResponse(e.id, e.model, output, e.finishReason, e.usage)
	frames = append(frames, responsesEvent{Type: "response." + response.Status, Response: &response}.frame())
	e.finished = true
	return frames
}

func finalResponse(id, model string, output []responseOutput, finish *string, usage *NeutralUsage) responsesPayload {
	response := responsesPayload{ID: id, Status: "completed", Model: model, Output: output, Usage: responseUsagePayload(usage)}
	if finish != nil && !IsNormalNeutralFinishReason(finish) {
		response.Status = "incomplete"
		reason := "unknown"
		switch NeutralFinishReason(finish) {
		case "MAX_TOKENS":
			reason = "max_output_tokens"
		case "SAFETY":
			reason = "content_filter"
		}
		response.Incomplete = map[string]string{"reason": reason}
	}
	return response
}

func responseUsagePayload(usage *NeutralUsage) *responseTokens {
	if usage == nil {
		return nil
	}
	result := responseTokens{Total: usage.TotalTokens}
	if usage.InputTokens != nil {
		result.Input = new(inclusiveInputTokens(usage))
	}
	if usage.OutputTokens != nil {
		result.Output = new(inclusiveOutputTokens(usage))
	}
	if usage.CacheReadTokens != nil {
		result.InputDetails = map[string]int64{"cached_tokens": *usage.CacheReadTokens}
	}
	if usage.ReasoningTokens != nil {
		result.OutputDetails = map[string]int64{"reasoning_tokens": *usage.ReasoningTokens}
	}
	if result.Input == nil && result.Output == nil && result.Total == nil && result.InputDetails == nil && result.OutputDetails == nil {
		return nil
	}
	return &result
}

// Failure 返回编码过程中不能以成功事件收尾的错误。
func (e *ResponsesStreamEncoder) Failure() error { return e.failure }

// Usage 返回聚合后的用量。
func (e *ResponsesStreamEncoder) Usage() *NeutralUsage {
	return e.usage
}

// splitNamespacedTool 把 "ns__name" 扁平名拆回名称与命名空间。
func splitNamespacedTool(name, namespace string) (string, string) {
	if namespace != "" {
		return name, namespace
	}
	if idx := strings.Index(name, "__"); idx > 0 {
		return name[idx+2:], name[:idx]
	}
	return name, ""
}

func (e *ResponsesStreamEncoder) encodeToolCall(chunk NeutralChunk) []string {
	frames := e.ensureStart()
	item, ok := e.toolItems[chunk.ToolIndex]
	if !ok {
		if len(e.toolItems) >= maxResponseItems || len(chunk.ToolID)+len(chunk.ToolName)+len(chunk.ToolNamespace) > maxResponsesBufferedText-e.bufferedBytes {
			return e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 工具调用超过缓冲上限", ErrStatus: 502})
		}
		e.bufferedBytes += len(chunk.ToolID) + len(chunk.ToolName) + len(chunk.ToolNamespace)
		name, namespace := splitNamespacedTool(chunk.ToolName, chunk.ToolNamespace)
		callID := chunk.ToolID
		if callID == "" {
			callID = fmt.Sprintf("call_%d_%d", time.Now().UnixNano(), chunk.ToolIndex)
		}
		item = &responsesToolItem{
			id:     fmt.Sprintf("fc_%d_%d", time.Now().UnixNano(), chunk.ToolIndex),
			callID: callID, name: name, namespace: namespace, outputIndex: e.nextIndex,
		}
		e.nextIndex++
		e.toolItems[chunk.ToolIndex] = item
		frames = append(frames, outputEvent("response.output_item.added", item.outputIndex, item.payload("in_progress")))
	}
	if item.done {
		return frames
	}
	if len(chunk.ArgsText) > maxResponsesBufferedText-e.bufferedBytes {
		return append(frames, e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 工具参数超过缓冲上限", ErrStatus: 502})...)
	}
	if chunk.ArgsText != "" {
		e.bufferedBytes += len(chunk.ArgsText)
		item.arguments.WriteString(chunk.ArgsText)
		frames = append(frames, responsesEvent{Type: "response.function_call_arguments.delta", OutputIndex: &item.outputIndex, ItemID: item.id, Delta: chunk.ArgsText}.frame())
	}
	if chunk.IsComplete {
		if item.arguments.Len() == 0 {
			item.arguments.WriteString("{}")
		}
		args := []byte(item.arguments.String())
		if !json.Valid(args) || args[jsonwire.SkipSpaces(args, 0)] != '{' || jsonwire.CheckFloatRange(args) != nil {
			return append(frames, e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 工具调用参数不是完整 JSON 对象", ErrStatus: 502})...)
		}
		item.done = true
		done := responsesEvent{Type: "response.function_call_arguments.done", OutputIndex: &item.outputIndex, ItemID: item.id, CallID: item.callID, Arguments: item.arguments.String()}
		frames = append(frames, done.frame(), outputEvent("response.output_item.done", item.outputIndex, item.payload("completed")))
	}
	return frames
}

func (item *responsesToolItem) payload(status string) responseOutput {
	return responseOutput{ID: item.id, CallID: item.callID, Type: "function_call", Name: &item.name, Namespace: item.namespace, Arguments: new(item.arguments.String()), Status: status}
}
