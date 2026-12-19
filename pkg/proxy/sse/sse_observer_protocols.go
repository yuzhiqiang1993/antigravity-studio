package sse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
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
		valStart := jsonwire.SkipSpaces(payload, pos+len(dataKey))
		if valStart >= len(payload) || payload[valStart] != ':' {
			out.Write(payload[cursor : pos+len(dataKey)])
			cursor = pos + len(dataKey)
			continue
		}
		strStart := jsonwire.SkipSpaces(payload, valStart+1)
		if strStart < len(payload) && payload[strStart] == '"' {
			if strEnd := jsonwire.SkipString(payload, strStart); strEnd > 0 && strEnd-strStart > 4096 {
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
	if refusal, ok := delta["refusal"].(string); ok && len(refusal) > 0 {
		obs.chunkTokens += max(1, len(refusal)/3)
		obs.hasText = true
		obs.deliversText = true
		o.appendOutputText(refusal)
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
	switch codec.StringValue(effectiveRoot, "type") {
	case "content_block_start":
		block, ok := effectiveRoot["content_block"].(map[string]any)
		if !ok {
			return
		}
		blockType := codec.StringValue(block, "type")
		if blockType == "tool_use" {
			if name := codec.StringValue(block, "name"); name != "" {
				o.toolCallName = name
				obs.frameToolName = name
				obs.frameToolTarget = ""
				o.recordToolCall(model.ActivityToolCall{
					ID:   codec.StringValue(block, "id"),
					Name: name,
				})
			}
		} else if blockType == "thinking" {
			obs.hasThinking = true
		}
		if text := codec.StringValue(block, "text"); text != "" {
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
	o.observeGeminiGeneratedImages(candidatesList)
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
		if sig := codec.FirstStringValue([]string{"thoughtSignature", "thought_signature"}, partMap); sig != "" {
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
			obs.hasBatchedTool = true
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

func (o *DefaultStreamObserver) observeGeminiGeneratedImages(candidatesList []any) {
	for _, candRaw := range candidatesList {
		cand, ok := candRaw.(map[string]any)
		if !ok {
			continue
		}
		content, ok := cand["content"].(map[string]any)
		if !ok {
			continue
		}
		parts, ok := content["parts"].([]any)
		if !ok {
			continue
		}
		for _, p := range parts {
			partMap, ok := p.(map[string]any)
			if !ok {
				continue
			}
			inline, ok := codec.MapValue(partMap, "inlineData", "inline_data")
			if !ok {
				continue
			}
			mimeType := strings.ToLower(strings.TrimSpace(codec.FirstStringValue([]string{"mimeType", "mime_type"}, inline)))
			_, hasData := inline["data"]
			if strings.HasPrefix(mimeType, "image/") || (mimeType == "" && hasData) {
				o.generatedImageCount++
				if o.generatedImageMimeType == "" && mimeType != "" {
					o.generatedImageMimeType = mimeType
				}
			}
		}
	}
}

func (o *DefaultStreamObserver) observeResponsesFrame(root map[string]any, obs *sseFrameObservation) {
	switch codec.StringValue(root, "type") {
	case "response.output_text.delta", "response.output_text.done", "response.refusal.delta", "response.refusal.done",
		"response.content_part.done",
		"response.output_item.added", "response.output_item.done", "response.completed", "response.done", "response.incomplete":
		for _, chunk := range o.responsesText.ObserveText(root) {
			obs.chunkTokens += max(1, len(chunk.Text)/3)
			obs.hasText = true
			obs.deliversText = true
			o.appendOutputText(chunk.Text)
		}
		if root["type"] == "response.output_item.done" {
			o.observeResponsesDoneItem(root, obs)
		} else if root["type"] == "response.output_item.added" {
			if item, ok := codec.MapValue(root, "item"); ok && codec.StringValue(item, "type") == "function_call" {
				if name := codec.StringValue(item, "name"); name != "" {
					o.toolCallName = name
					obs.frameToolName = name
					obs.frameToolTarget = ""
				}
			}
		}
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		if delta := codec.StringValue(root, "delta"); delta != "" {
			obs.chunkTokens += max(1, len(delta)/3)
			obs.hasText = true
			obs.hasThinking = true
		}
	case "response.function_call_arguments.delta":
		if delta := codec.StringValue(root, "delta"); delta != "" {
			obs.chunkTokens += max(1, len(delta)/3)
			obs.hasText = true
		}
	}
}

func (o *DefaultStreamObserver) observeResponsesDoneItem(root map[string]any, obs *sseFrameObservation) {
	item, ok := codec.MapValue(root, "item")
	if !ok {
		return
	}
	switch codec.StringValue(item, "type") {
	case "function_call":
		if status := codec.StringValue(item, "status"); status == "incomplete" || status == "in_progress" {
			return
		}
		// 工具调用的可读身份只在 item 收尾事件上完整；增量事件只有参数片段。
		if name := codec.StringValue(item, "name"); name != "" {
			o.toolCallName = name
			digest := model.ActivityToolCall{ID: codec.FirstStringValue([]string{"call_id", "id"}, item), Name: name}
			if args := codec.StringValue(item, "arguments"); args != "" {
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

// ExtractToolDigest 从工具名与参数字典中提取语义特征
func ExtractToolDigest(toolName string, args map[string]any) model.ActivityToolCall {
	cleanName := strings.TrimSpace(strings.ToLower(toolName))
	tc := model.ActivityToolCall{Name: toolName}
	if len(args) == 0 {
		return tc
	}

	var target string
	switch cleanName {
	case "replace_file_content", "write_to_file", "edit_file", "write_file":
		filePath := firstNonEmptyString(args, "TargetFile", "target_file", "file_path", "path", "file", "Path")
		if filePath != "" {
			target = extractFileName(filePath)
		}

	case "view_file", "read_resource", "read_file":
		filePath := firstNonEmptyString(args, "AbsolutePath", "absolute_path", "path", "Uri", "uri", "file", "Path")
		base := extractFileName(filePath)
		start := firstNonEmptyString(args, "StartLine", "start_line")
		end := firstNonEmptyString(args, "EndLine", "end_line")
		if base != "" {
			target = base
			if first, err := strconv.Atoi(start); err == nil && first > 0 {
				if last, err := strconv.Atoi(end); err == nil && last >= first {
					target = fmt.Sprintf("%s (L%d-%d)", base, first, last)
				}
			}
		}
	}

	tc.Target = target
	return tc
}

func extractFileName(path string) string {
	trimmed := strings.TrimSpace(strings.ReplaceAll(path, "\\", "/"))
	if trimmed == "" || strings.Contains(trimmed, "://") || strings.ContainsAny(trimmed, "?#") {
		return ""
	}
	return filepath.Base(trimmed)
}

func firstNonEmptyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if val, ok := m[k]; ok && val != nil {
			switch v := val.(type) {
			case string:
				if strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			case fmt.Stringer:
				s := strings.TrimSpace(v.String())
				if s != "" {
					return s
				}
			}
		}
	}
	return ""
}
