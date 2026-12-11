package proxy

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// toolProbeStreamHistory 保留同一端点续接所需的原生字段，复用非流式探测的回放入口。
type toolProbeStreamHistory struct {
	chatReasoning map[string]*strings.Builder
	chatDetails   []json.RawMessage
	geminiParts   []json.RawMessage
	anthropic     map[int]*toolProbeAnthropicBlock
	responses     map[int]json.RawMessage
	responseFinal []json.RawMessage
}

type toolProbeAnthropicBlock struct {
	fields map[string]json.RawMessage
	deltas map[string]*strings.Builder
	closed bool
}

func (p *toolProbeStream) observeCandidate(candidate map[string]json.RawMessage) error {
	if p.protocol == model.ProtocolGeminiGenerateContent {
		var content struct {
			Parts []json.RawMessage `json:"parts"`
		}
		if raw := candidate["content"]; raw != nil && json.Unmarshal(raw, &content) != nil {
			return fmt.Errorf("Gemini 内容分片格式错误")
		}
		for _, part := range content.Parts {
			var fields map[string]json.RawMessage
			if json.Unmarshal(part, &fields) != nil || fields == nil {
				return fmt.Errorf("Gemini 内容分片格式错误")
			}
			for _, key := range []string{"executableCode", "executable_code", "codeExecutionResult", "code_execution_result"} {
				if fields[key] != nil {
					return fmt.Errorf("Gemini 返回了未提供的工具输出")
				}
			}
		}
		if p.sample == "" {
			p.history.geminiParts = append(p.history.geminiParts, content.Parts...)
		}
		return nil
	}

	var delta map[string]json.RawMessage
	if raw := candidate["delta"]; raw != nil && json.Unmarshal(raw, &delta) != nil {
		return fmt.Errorf("Chat 助手分片格式错误")
	}
	if raw := delta["function_call"]; len(raw) > 0 && string(raw) != "null" {
		return fmt.Errorf("Chat 返回了未提供的旧式工具调用")
	}
	var toolCount int
	for _, key := range []string{"tool_calls", "toolCalls"} {
		if raw := delta[key]; raw != nil {
			var calls []struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal(raw, &calls); err != nil {
				return fmt.Errorf("Chat 工具调用分片格式错误")
			}
			toolCount += len(calls)
			if toolCount > 1 {
				return fmt.Errorf("模型未返回唯一的测试工具调用")
			}
			for _, call := range calls {
				if call.Type != "" && call.Type != "function" {
					return fmt.Errorf("Chat 返回了未提供的工具类型")
				}
			}
		}
	}
	if p.sample == "" {
		for _, key := range []string{"reasoning_content", "reasoning"} {
			if text := toolProbeRawString(delta[key]); text != "" {
				if p.history.chatReasoning == nil {
					p.history.chatReasoning = make(map[string]*strings.Builder)
				}
				appendToolProbeDelta(p.history.chatReasoning, key, text)
			}
		}
		var details []json.RawMessage
		if json.Unmarshal(delta["reasoning_details"], &details) == nil {
			p.history.chatDetails = append(p.history.chatDetails, details...)
		}
	}
	return nil
}

func (p *toolProbeStream) observeAnthropic(root map[string]json.RawMessage, terminal bool) error {
	if terminal {
		for _, block := range p.history.anthropic {
			if !block.closed {
				return fmt.Errorf("Anthropic 结束前未关闭内容块")
			}
		}
		return nil
	}
	eventType := toolProbeRawString(root["type"])
	if eventType != "content_block_start" && eventType != "content_block_delta" && eventType != "content_block_stop" {
		return nil
	}
	if p.finish != nil {
		return fmt.Errorf("Anthropic 在生成结束后仍返回内容块")
	}
	var index int
	if json.Unmarshal(root["index"], &index) != nil || index < 0 {
		return fmt.Errorf("Anthropic 内容块序号无效")
	}
	block := p.history.anthropic[index]
	if eventType == "content_block_start" {
		var fields map[string]json.RawMessage
		if block != nil || json.Unmarshal(root["content_block"], &fields) != nil || fields == nil {
			return fmt.Errorf("Anthropic 内容块开始事件无效")
		}
		switch toolProbeRawString(fields["type"]) {
		case "text":
			if p.sample != "" {
				p.text.WriteString(toolProbeRawString(fields["text"]))
			}
		case "thinking", "redacted_thinking":
		case "tool_use":
			if toolProbeRawString(fields["id"]) == "" {
				return fmt.Errorf("Anthropic 工具调用缺少原生 ID")
			}
		default:
			return fmt.Errorf("Anthropic 返回了未提供的内容块或工具调用")
		}
		if p.history.anthropic == nil {
			p.history.anthropic = make(map[int]*toolProbeAnthropicBlock)
		}
		p.history.anthropic[index] = &toolProbeAnthropicBlock{fields: fields, deltas: make(map[string]*strings.Builder)}
		return nil
	}
	if block == nil || block.closed {
		return fmt.Errorf("Anthropic 内容块未开始或已关闭")
	}
	if eventType == "content_block_stop" {
		block.closed = true
		return nil
	}
	if p.sample != "" {
		return nil
	}
	var delta map[string]json.RawMessage
	if json.Unmarshal(root["delta"], &delta) != nil {
		return fmt.Errorf("Anthropic 内容增量格式错误")
	}
	for _, key := range []string{"text", "thinking", "signature", "partial_json"} {
		if value := toolProbeRawString(delta[key]); value != "" {
			appendToolProbeDelta(block.deltas, key, value)
		}
	}
	return nil
}

func (p *toolProbeStream) observeResponses(root map[string]json.RawMessage, terminal bool) error {
	eventType := toolProbeRawString(root["type"])
	if eventType == "response.output_item.added" || eventType == "response.output_item.done" {
		if err := checkToolProbeResponsesItem(root["item"]); err != nil {
			return err
		}
		if p.sample == "" && eventType == "response.output_item.done" {
			index := len(p.history.responses)
			if raw := root["output_index"]; raw != nil && (json.Unmarshal(raw, &index) != nil || index < 0) {
				return fmt.Errorf("Responses 输出项序号无效")
			}
			if p.history.responses == nil {
				p.history.responses = make(map[int]json.RawMessage)
			}
			p.history.responses[index] = root["item"]
		}
	}
	if terminal {
		var response struct {
			Output []json.RawMessage `json:"output"`
		}
		if raw := root["response"]; raw != nil && json.Unmarshal(raw, &response) != nil {
			return fmt.Errorf("Responses 终帧格式错误")
		}
		for _, item := range response.Output {
			if err := checkToolProbeResponsesItem(item); err != nil {
				return err
			}
		}
		p.history.responseFinal = response.Output
	}
	return nil
}

func checkToolProbeResponsesItem(raw json.RawMessage) error {
	var item struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &item) != nil {
		return fmt.Errorf("Responses 输出项格式错误")
	}
	switch item.Type {
	case "message", "reasoning", "function_call":
		return nil
	default:
		return fmt.Errorf("Responses 返回了未提供的输出项或工具调用")
	}
}

func (p *toolProbeStream) replayResponse() ([]byte, error) {
	switch p.protocol {
	case model.ProtocolOpenAIChatCompletions:
		assistant := map[string]any{"content": nil, "tool_calls": []any{map[string]any{
			"type": "function", "id": p.call.ToolID,
			"function": map[string]string{"name": p.call.ToolName, "arguments": p.args.String()},
		}}}
		if p.text.Len() != 0 {
			assistant["content"] = p.text.String()
		}
		for key, value := range p.history.chatReasoning {
			assistant[key] = value.String()
		}
		if len(p.history.chatDetails) != 0 {
			assistant["reasoning_details"] = p.history.chatDetails
		}
		return json.Marshal(map[string]any{"choices": []any{map[string]any{"message": assistant, "finish_reason": *p.finish}}})
	case model.ProtocolGeminiGenerateContent:
		content := map[string]any{"role": "model", "parts": p.history.geminiParts}
		return json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": content, "finishReason": *p.finish}}})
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
		return json.Marshal(map[string]any{"content": blocks, "stop_reason": *p.finish})
	case model.ProtocolOpenAIResponses:
		output := p.history.responseFinal
		if output == nil {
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
		return json.Marshal(map[string]any{"status": "completed", "output": output})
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
