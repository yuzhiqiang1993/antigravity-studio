package proxy

import (
	"bytes"
	"encoding/json"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// stripLargeInlineDataFields 在观测超大生图 SSE 帧前将 inlineData.data 置空，避免在观测分支重复分配数 MB Base64 字符串。
func stripLargeInlineDataFields(payload []byte) []byte {
	const dataKey = `"data"`
	idx := bytes.Index(payload, []byte(dataKey))
	if idx < 0 || !json.Valid(payload) {
		return nil
	}
	var out bytes.Buffer
	out.Grow(min(len(payload), 16*1024))
	cursor := 0
	for cursor < len(payload) {
		rel := bytes.Index(payload[cursor:], []byte(dataKey))
		if rel < 0 {
			out.Write(payload[cursor:])
			break
		}
		pos := cursor + rel
		valStart := skipJSONSpaces(payload, pos+len(dataKey))
		if valStart >= len(payload) || payload[valStart] != ':' {
			out.Write(payload[cursor : pos+len(dataKey)])
			cursor = pos + len(dataKey)
			continue
		}
		strStart := skipJSONSpaces(payload, valStart+1)
		if strStart < len(payload) && payload[strStart] == '"' {
			if strEnd := skipJSONString(payload, strStart); strEnd > 0 && strEnd-strStart > 4096 {
				out.Write(payload[cursor:strStart])
				out.WriteString(`""`)
				cursor = strEnd
				continue
			}
		}
		out.Write(payload[cursor : pos+len(dataKey)])
		cursor = pos + len(dataKey)
	}
	if !json.Valid(out.Bytes()) {
		return nil
	}
	return out.Bytes()
}

func (o *DefaultStreamObserver) observeOpenAIChatFrame(root, effectiveRoot map[string]any, obs *sseFrameObservation) {
	choicesList, okChoices := effectiveRoot["choices"].([]any)
	if !okChoices {
		choicesList, okChoices = root["choices"].([]any)
	}
	if !okChoices || len(choicesList) == 0 {
		return
	}
	firstChoice, ok := choicesList[0].(map[string]any)
	if !ok {
		return
	}
	delta, ok := firstChoice["delta"].(map[string]any)
	if !ok {
		return
	}
	if content, ok := delta["content"].(string); ok && len(content) > 0 {
		obs.chunkTokens += max(1, len(content)/3)
		obs.hasText = true
		obs.deliversText = true
		o.appendOutputText(content)
	}
	if reasoning, ok := delta["reasoning_content"].(string); ok && len(reasoning) > 0 {
		obs.chunkTokens += max(1, len(reasoning)/3)
		obs.hasText = true
		obs.hasThinking = true
	}
	toolCalls, ok := delta["tool_calls"].([]any)
	if !ok || len(toolCalls) == 0 {
		return
	}
	for _, item := range toolCalls {
		tc, ok := item.(map[string]any)
		if !ok {
			continue
		}
		fn, ok := tc["function"].(map[string]any)
		if !ok {
			continue
		}
		if name, ok := fn["name"].(string); ok && name != "" {
			o.toolCallName = name
			obs.chunkTokens += max(1, len(name)/3)
			obs.hasText = true
			var callArgs map[string]any
			if argsStr, ok := fn["arguments"].(string); ok && argsStr != "" {
				_ = json.Unmarshal([]byte(argsStr), &callArgs)
			}
			digest := ExtractToolDigest(name, callArgs)
			if id, ok := tc["id"].(string); ok {
				digest.ID = id
			}
			obs.frameToolName = name
			obs.frameToolTarget = digest.Target
			o.recordToolCall(digest)
		}
		if args, ok := fn["arguments"].(string); ok && len(args) > 0 {
			obs.chunkTokens += max(1, len(args)/3)
			obs.hasText = true
		}
	}
}

func (o *DefaultStreamObserver) observeAnthropicFrame(effectiveRoot map[string]any, obs *sseFrameObservation) {
	switch stringValue(effectiveRoot, "type") {
	case "content_block_start":
		block, ok := effectiveRoot["content_block"].(map[string]any)
		if !ok {
			return
		}
		blockType := stringValue(block, "type")
		if blockType == "tool_use" {
			if name := stringValue(block, "name"); name != "" {
				o.toolCallName = name
				obs.frameToolName = name
				obs.frameToolTarget = ""
				o.recordToolCall(model.ActivityToolCall{
					ID:   stringValue(block, "id"),
					Name: name,
				})
			}
		} else if blockType == "thinking" {
			obs.hasThinking = true
		}
		if text := stringValue(block, "text"); text != "" {
			obs.chunkTokens += max(1, len(text)/3)
			obs.hasText = true
			obs.deliversText = true
			o.appendOutputText(text)
		}
	case "content_block_delta":
		delta, ok := effectiveRoot["delta"].(map[string]any)
		if !ok {
			return
		}
		if text, ok := delta["text"].(string); ok && len(text) > 0 {
			obs.chunkTokens += max(1, len(text)/3)
			obs.hasText = true
			obs.deliversText = true
			o.appendOutputText(text)
		}
		if thinking, ok := delta["thinking"].(string); ok && len(thinking) > 0 {
			obs.chunkTokens += max(1, len(thinking)/3)
			obs.hasText = true
			obs.hasThinking = true
		}
		if partialJSON, ok := delta["partial_json"].(string); ok && len(partialJSON) > 0 {
			obs.chunkTokens += max(1, len(partialJSON)/3)
			obs.hasText = true
		}
	}
}

func (o *DefaultStreamObserver) observeGeminiFrame(root, effectiveRoot map[string]any, obs *sseFrameObservation) {
	candidatesList, okCandidates := effectiveRoot["candidates"].([]any)
	if !okCandidates {
		candidatesList, okCandidates = root["candidates"].([]any)
	}
	if !okCandidates || len(candidatesList) == 0 {
		return
	}
	firstCand, ok := candidatesList[0].(map[string]any)
	if !ok {
		return
	}
	content, ok := firstCand["content"].(map[string]any)
	if !ok {
		return
	}
	parts, ok := content["parts"].([]any)
	if !ok {
		return
	}
	chars := 0
	for _, p := range parts {
		partMap, ok := p.(map[string]any)
		if !ok {
			continue
		}
		if sig := firstStringValue([]string{"thoughtSignature", "thought_signature"}, partMap); sig != "" {
			o.recordThoughtSignature(sig)
		}
		thoughtBool, _ := partMap["thought"].(bool)
		if text, ok := partMap["text"].(string); ok && text != "" {
			chars += len(text)
			if thoughtBool {
				obs.hasThinking = true
			} else {
				obs.deliversText = true
				o.appendOutputText(text)
			}
		}
		if thoughtStr, ok := partMap["thought"].(string); ok && thoughtStr != "" {
			chars += len(thoughtStr)
			obs.hasThinking = true
		}
		if fc, ok := partMap["functionCall"].(map[string]any); ok {
			if name, ok := fc["name"].(string); ok && name != "" {
				o.toolCallName = name
				chars += len(name)
				var callArgs map[string]any
				if args, ok := fc["args"].(map[string]any); ok {
					callArgs = args
				}
				digest := ExtractToolDigest(name, callArgs)
				if id, ok := fc["id"].(string); ok {
					digest.ID = id
				}
				obs.frameToolName = name
				obs.frameToolTarget = digest.Target
				o.recordToolCall(digest)
			}
			if args, ok := fc["args"]; ok && args != nil {
				if argsBytes, err := json.Marshal(args); err == nil {
					chars += len(argsBytes)
				}
			}
		}
	}
	if chars > 0 {
		obs.chunkTokens += max(1, chars/3)
		obs.hasText = true
	}
}

func (o *DefaultStreamObserver) observeResponsesFrame(root map[string]any, obs *sseFrameObservation) {
	switch stringValue(root, "type") {
	case "response.output_text.delta":
		if delta := stringValue(root, "delta"); delta != "" {
			obs.chunkTokens += max(1, len(delta)/3)
			obs.hasText = true
			obs.deliversText = true
			o.appendOutputText(delta)
		}
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		if delta := stringValue(root, "delta"); delta != "" {
			obs.chunkTokens += max(1, len(delta)/3)
			obs.hasText = true
			obs.hasThinking = true
		}
	case "response.function_call_arguments.delta":
		if delta := stringValue(root, "delta"); delta != "" {
			obs.chunkTokens += max(1, len(delta)/3)
			obs.hasText = true
		}
	case "response.output_item.added":
		if item, ok := mapValue(root, "item"); ok && stringValue(item, "type") == "function_call" {
			if name := stringValue(item, "name"); name != "" {
				o.toolCallName = name
				obs.frameToolName = name
				obs.frameToolTarget = ""
			}
		}
	case "response.output_item.done":
		// 工具调用的可读身份只在 item 收尾事件上完整；增量事件只有参数片段。
		if item, ok := mapValue(root, "item"); ok && stringValue(item, "type") == "function_call" {
			if name := stringValue(item, "name"); name != "" {
				o.toolCallName = name
				digest := model.ActivityToolCall{ID: firstStringValue([]string{"call_id", "id"}, item), Name: name}
				if args := stringValue(item, "arguments"); args != "" {
					var callArgs map[string]any
					_ = json.Unmarshal([]byte(args), &callArgs)
					parsed := ExtractToolDigest(name, callArgs)
					if parsed.ID == "" {
						parsed.ID = digest.ID
					}
					digest = parsed
				}
				obs.frameToolName = name
				obs.frameToolTarget = digest.Target
				o.recordToolCall(digest)
			}
		}
	}
}
