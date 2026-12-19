package proxy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

const maxToolProbeResponseBytes = 1 << 20

const toolProbeTailWaitTimeout = 1500 * time.Millisecond

type toolProbeStream struct {
	protocol  string
	sample    string
	candidate *int
	finish    *string
	text      strings.Builder
	call      codec.NeutralChunk
	args      strings.Builder
	sawCall   bool
	history   toolProbeStreamHistory
}

// toolProbeStreamHistory 保留同一端点第 1 轮续接所需的原生字段，复用非流式探测的回放入口。
type toolProbeStreamHistory struct {
	chatReasoning        strings.Builder
	chatReasoningContent strings.Builder
	chatDetails          []json.RawMessage
	geminiParts          []json.RawMessage
	anthropic            map[int]*toolProbeAnthropicBlock
	responses            map[int]json.RawMessage
	responseFinal        []json.RawMessage
}

type toolProbeAnthropicBlock struct {
	fields map[string]json.RawMessage
	deltas map[string]*strings.Builder
}

func readToolProbeStream(ctx context.Context, cancelTurn func(), protocol string, body io.Reader, sample string) ([]byte, error) {
	adapter, _ := codec.LookupProtocolAdapter(protocol)
	decoder := adapter.NewDecoder()
	probe := toolProbeStream{protocol: protocol, sample: sample}
	limited := &io.LimitedReader{R: body, N: maxToolProbeResponseBytes + 1}
	reader := bufio.NewReaderSize(limited, 16*1024)
	completed := false
	var tailTimedOut atomic.Bool
	var tailTimer *time.Timer
	defer func() {
		if tailTimer != nil {
			tailTimer.Stop()
		}
	}()

	for {
		payload, event, done, boundary, err := sse.ReadSSEEventBounded(reader)
		switch {
		case ctx.Err() == context.Canceled:
			return nil, fmt.Errorf("工具测试已取消")
		case ctx.Err() == context.DeadlineExceeded:
			return nil, fmt.Errorf("上游流式响应超时")
		case err != nil && tailTimedOut.Load() && completed:
			return probe.finishTurn(true)
		case errors.Is(err, io.EOF):
			if limited.N == 0 && !completed {
				return nil, fmt.Errorf("上游流式响应超过 1 MiB 上限")
			}
			return probe.finishTurn(completed)
		case err != nil:
			var protocolErr *sse.SSEProtocolError
			if errors.As(err, &protocolErr) {
				return nil, protocolErr
			}
			var transportErr net.Error
			if errors.As(err, &transportErr) && transportErr.Timeout() {
				return nil, fmt.Errorf("上游流式响应超时")
			}
			return nil, fmt.Errorf("上游 SSE 响应读取中断")
		case event == "error":
			return nil, fmt.Errorf("上游返回 SSE 协议错误")
		case done:
			return probe.finishTurn(completed || adapter.StreamEnd(nil, nil, true) == codec.StreamEnded)
		case limited.N == 0 && reader.Buffered() == 0:
			return nil, fmt.Errorf("上游流式响应超过 1 MiB 上限")
		case payload == "":
			continue
		}

		typed := sse.NormalizeUpstreamEvent(protocol, event, []byte(payload))
		chunks, err := decoder.Decode(typed)
		if err != nil {
			return nil, fmt.Errorf("上游 SSE 事件格式错误或分片不一致")
		}
		end := adapter.StreamEnd(typed, chunks, false)
		if !boundary && end == codec.StreamContinues {
			return nil, fmt.Errorf("上游 SSE 在事件中断开")
		}
		if err := probe.observeFrame(typed, end == codec.StreamEnded); err != nil {
			return nil, err
		}
		for _, chunk := range chunks {
			if err := probe.observeChunk(chunk); err != nil {
				return nil, err
			}
		}
		if end == codec.StreamEnded {
			return probe.finishTurn(true)
		}
		if !completed && end == codec.StreamCandidateEnded {
			completed = true
			if tailTimer == nil && cancelTurn != nil {
				tailTimer = time.AfterFunc(toolProbeTailWaitTimeout, func() {
					tailTimedOut.Store(true)
					cancelTurn()
				})
			}
		}
		if !boundary {
			// 帧已在 EOF 截止，ReadSSEEventBounded 已返回完整的候选结束负载。
			return probe.finishTurn(completed)
		}
	}
}

func (p *toolProbeStream) observeChunk(chunk codec.NeutralChunk) error {
	if p.finish != nil && (chunk.Kind == codec.NeutralChunkToolCall || chunk.Kind == codec.NeutralChunkText) {
		return fmt.Errorf("上游 SSE 在生成结束后仍返回内容")
	}
	switch chunk.Kind {
	case codec.NeutralChunkError:
		return fmt.Errorf("上游返回 SSE 协议错误")
	case codec.NeutralChunkCompleted:
		if chunk.FinishReason == nil {
			return nil
		}
		if p.finish != nil && *p.finish != *chunk.FinishReason {
			return fmt.Errorf("上游 SSE 返回冲突的结束原因")
		}
		p.finish = chunk.FinishReason
	case codec.NeutralChunkText:
		p.text.WriteString(chunk.Text)
	case codec.NeutralChunkToolCall:
		if p.sample != "" {
			return fmt.Errorf("模型收到结果后再次调用了工具")
		}
		if p.call.IsComplete || (p.sawCall && p.call.ToolIndex != chunk.ToolIndex) ||
			(chunk.ToolID != "" && p.call.ToolID != "" && p.call.ToolID != chunk.ToolID) {
			return fmt.Errorf("模型未返回唯一的测试工具调用")
		}
		if chunk.ToolName != "" && chunk.ToolName != p.call.ToolName {
			name := chunk.ToolName
			if p.protocol == model.ProtocolOpenAIChatCompletions {
				name = p.call.ToolName + name
			}
			if !strings.HasPrefix(toolProbeName, name) {
				return fmt.Errorf("模型调用了未提供的工具")
			}
			p.call.ToolName = name
		}
		if chunk.ToolID != "" {
			p.call.ToolID = chunk.ToolID
		}
		p.call.ToolIndex = chunk.ToolIndex
		p.call.IsComplete = chunk.IsComplete
		p.sawCall = true
		p.args.WriteString(chunk.ArgsText)
	}
	return nil
}

func (p *toolProbeStream) finishTurn(completed bool) ([]byte, error) {
	if !completed {
		return nil, fmt.Errorf("上游 SSE 在收到协议终止事件前结束")
	}
	if p.finish == nil || !codec.IsNormalNeutralFinishReason(p.finish) {
		return nil, fmt.Errorf("上游 SSE 未返回正常的生成结束原因")
	}
	if p.sample != "" {
		if codec.NeutralFinishReason(p.finish) != "STOP" || !strings.Contains(p.text.String(), p.sample) {
			return nil, fmt.Errorf("模型未完整复述测试工具返回的文本")
		}
		if len(p.history.responseFinal) > 0 {
			snapshot, err := p.replayResponse()
			if err != nil {
				return nil, err
			}
			adapter, _ := codec.LookupProtocolAdapter(p.protocol)
			if err := checkToolProbeAnswer(adapter, p.protocol, snapshot, p.sample); err != nil {
				return nil, fmt.Errorf("Responses 终帧与工具结果不一致: %w", err)
			}
		}
		return nil, nil
	}
	if !p.sawCall || p.call.ToolName != toolProbeName || (!p.call.IsComplete && p.protocol != model.ProtocolOpenAIChatCompletions) {
		return nil, fmt.Errorf("缺少已完成的测试工具调用")
	}
	if p.args.Len() != 0 && !validToolProbeArguments(p.args.String()) {
		return nil, fmt.Errorf("测试工具的参数必须是 {\"mode\":%q}", toolProbeMode)
	}
	snapshot, err := p.replayResponse()
	if err != nil {
		return nil, err
	}
	adapter, _ := codec.LookupProtocolAdapter(p.protocol)
	call, err := decodeToolProbeCall(adapter, p.protocol, snapshot)
	if err != nil {
		return nil, err
	}
	// Anthropic 的工具参数可直接位于 content_block_start.input，只有分片形式才有 args 增量。
	if call.ToolID != p.call.ToolID || (p.args.Len() != 0 && codec.CanonicalJSONString(call.ArgsText) != codec.CanonicalJSONString(p.args.String())) {
		return nil, fmt.Errorf("工具调用的续接历史与流式分片不一致")
	}
	return snapshot, nil
}

func (p *toolProbeStream) observeFrame(payload []byte, terminal bool) error {
	var root map[string]json.RawMessage
	if json.Unmarshal(payload, &root) != nil || root == nil {
		return fmt.Errorf("上游 SSE 事件不是 JSON 对象")
	}
	switch p.protocol {
	case model.ProtocolOpenAIChatCompletions, model.ProtocolGeminiGenerateContent:
		field := "choices"
		if p.protocol == model.ProtocolGeminiGenerateContent {
			field = "candidates"
		}
		var candidates []map[string]json.RawMessage
		if raw := root[field]; raw != nil && json.Unmarshal(raw, &candidates) != nil {
			return fmt.Errorf("上游生成候选格式错误")
		}
		if len(candidates) == 0 {
			return nil
		}
		if len(candidates) != 1 || candidates[0] == nil {
			return fmt.Errorf("上游未返回唯一的生成候选")
		}
		candidate := candidates[0]
		var index int
		if raw := candidate["index"]; raw != nil && (json.Unmarshal(raw, &index) != nil || index < 0) {
			return fmt.Errorf("上游生成候选序号无效")
		}
		if p.candidate != nil && *p.candidate != index {
			return fmt.Errorf("上游未返回唯一的生成候选")
		}
		p.candidate = &index
		p.observeCandidate(candidate)
	case model.ProtocolAnthropicMessages:
		p.observeAnthropic(root)
	case model.ProtocolOpenAIResponses:
		p.observeResponses(root, terminal)
	}
	return nil
}

func (p *toolProbeStream) observeCandidate(candidate map[string]json.RawMessage) {
	if p.sample != "" {
		return
	}
	if p.protocol == model.ProtocolGeminiGenerateContent {
		var content struct {
			Parts []json.RawMessage `json:"parts"`
		}
		if raw := candidate["content"]; raw != nil && json.Unmarshal(raw, &content) == nil {
			p.history.geminiParts = append(p.history.geminiParts, content.Parts...)
		}
		return
	}
	var delta map[string]json.RawMessage
	if raw := candidate["delta"]; raw == nil || json.Unmarshal(raw, &delta) != nil {
		return
	}
	p.history.chatReasoning.WriteString(toolProbeRawString(delta["reasoning"]))
	p.history.chatReasoningContent.WriteString(toolProbeRawString(delta["reasoning_content"]))
	var details []json.RawMessage
	if json.Unmarshal(delta["reasoning_details"], &details) == nil {
		p.history.chatDetails = append(p.history.chatDetails, details...)
	}
}

func (p *toolProbeStream) observeAnthropic(root map[string]json.RawMessage) {
	if p.sample != "" {
		return
	}
	eventType := toolProbeRawString(root["type"])
	if eventType != "content_block_start" && eventType != "content_block_delta" {
		return
	}
	var index int
	if json.Unmarshal(root["index"], &index) != nil || index < 0 {
		return
	}
	if eventType == "content_block_start" {
		var fields map[string]json.RawMessage
		if json.Unmarshal(root["content_block"], &fields) != nil || fields == nil {
			return
		}
		if p.history.anthropic == nil {
			p.history.anthropic = make(map[int]*toolProbeAnthropicBlock)
		}
		p.history.anthropic[index] = &toolProbeAnthropicBlock{fields: fields, deltas: make(map[string]*strings.Builder)}
		return
	}
	block := p.history.anthropic[index]
	if block == nil {
		return
	}
	var delta map[string]json.RawMessage
	if json.Unmarshal(root["delta"], &delta) != nil {
		return
	}
	for _, key := range []string{"text", "thinking", "signature", "partial_json"} {
		if value := toolProbeRawString(delta[key]); value != "" {
			appendToolProbeDelta(block.deltas, key, value)
		}
	}
}

func (p *toolProbeStream) observeResponses(root map[string]json.RawMessage, terminal bool) {
	if p.sample == "" && toolProbeRawString(root["type"]) == "response.output_item.done" && len(root["item"]) > 0 {
		index := len(p.history.responses)
		if raw := root["output_index"]; raw != nil {
			var parsed int
			if json.Unmarshal(raw, &parsed) == nil && parsed >= 0 {
				index = parsed
			}
		}
		if p.history.responses == nil {
			p.history.responses = make(map[int]json.RawMessage)
		}
		p.history.responses[index] = root["item"]
	}
	if terminal {
		var response struct {
			Output []json.RawMessage `json:"output"`
		}
		if raw := root["response"]; raw != nil && json.Unmarshal(raw, &response) == nil && len(response.Output) > 0 {
			p.history.responseFinal = response.Output
		}
	}
}

type chatProbeCall struct {
	Function map[string]string `json:"function"`
	ID       string            `json:"id"`
	Type     string            `json:"type"`
}

type chatProbeMessage struct {
	Content          *string           `json:"content"`
	Reasoning        string            `json:"reasoning,omitempty"`
	ReasoningContent string            `json:"reasoning_content,omitempty"`
	Details          []json.RawMessage `json:"reasoning_details,omitempty"`
	Calls            []chatProbeCall   `json:"tool_calls"`
}

func (p *toolProbeStream) replayChatResponse() ([]byte, error) {
	assistant := chatProbeMessage{
		Reasoning: p.history.chatReasoning.String(), ReasoningContent: p.history.chatReasoningContent.String(),
		Details: p.history.chatDetails,
		Calls: []chatProbeCall{{
			Type: "function", ID: p.call.ToolID,
			Function: map[string]string{"name": p.call.ToolName, "arguments": p.args.String()},
		}},
	}
	if p.text.Len() != 0 {
		assistant.Content = new(p.text.String())
	}
	type choice struct {
		Finish  string           `json:"finish_reason"`
		Message chatProbeMessage `json:"message"`
	}
	return json.Marshal(map[string][]choice{"choices": {{Finish: *p.finish, Message: assistant}}})
}

func (p *toolProbeStream) replayResponse() ([]byte, error) {
	switch p.protocol {
	case model.ProtocolOpenAIChatCompletions:
		return p.replayChatResponse()
	case model.ProtocolGeminiGenerateContent:
		type content struct {
			Parts []json.RawMessage `json:"parts"`
			Role  string            `json:"role"`
		}
		type candidate struct {
			Content content `json:"content"`
			Finish  string  `json:"finishReason"`
		}
		return json.Marshal(map[string][]candidate{"candidates": {{Content: content{Role: "model", Parts: p.history.geminiParts}, Finish: *p.finish}}})
	case model.ProtocolAnthropicMessages:
		blocks := make([]map[string]json.RawMessage, 0, len(p.history.anthropic))
		for _, index := range slices.Sorted(maps.Keys(p.history.anthropic)) {
			block := p.history.anthropic[index]
			for key, delta := range block.deltas {
				if key == "partial_json" {
					if !json.Valid([]byte(delta.String())) {
						return nil, fmt.Errorf("Anthropic 工具参数分片不是完整 JSON")
					}
					block.fields["input"] = json.RawMessage(delta.String())
					continue
				}
				block.fields[key], _ = json.Marshal(toolProbeRawString(block.fields[key]) + delta.String())
			}
			blocks = append(blocks, block.fields)
		}
		return json.Marshal(struct {
			Content []map[string]json.RawMessage `json:"content"`
			Stop    string                       `json:"stop_reason"`
		}{Content: blocks, Stop: *p.finish})
	case model.ProtocolOpenAIResponses:
		output := p.history.responseFinal
		if len(output) == 0 {
			var hasCall bool
			for _, index := range slices.Sorted(maps.Keys(p.history.responses)) {
				item := p.history.responses[index]
				output = append(output, item)
				var fields map[string]json.RawMessage
				_ = json.Unmarshal(item, &fields)
				hasCall = hasCall || toolProbeRawString(fields["type"]) == "function_call"
			}
			if !hasCall {
				item, _ := json.Marshal(map[string]string{"type": "function_call", "call_id": p.call.ToolID, "name": p.call.ToolName, "arguments": p.args.String()})
				output = append(output, item)
			}
		}
		return json.Marshal(struct {
			Output []json.RawMessage `json:"output"`
			Status string            `json:"status"`
		}{Output: output, Status: "completed"})
	}
	return nil, fmt.Errorf("工具探测缺少可回放的助手轮次")
}

func appendToolProbeDelta(fields map[string]*strings.Builder, key, text string) {
	if fields[key] == nil {
		fields[key] = new(strings.Builder)
	}
	fields[key].WriteString(text)
}

func toolProbeRawString(raw json.RawMessage) string {
	var text string
	_ = json.Unmarshal(raw, &text)
	return text
}
