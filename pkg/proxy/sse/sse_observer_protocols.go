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

func (o *DefaultStreamObserver) observeOpenAIChatFrame(root, effectiveRoot jsonwire.Object, obs *sseFrameObservation) {
	choicesList := effectiveRoot.Array("choices")
	if choicesList == nil {
		choicesList = root.Array("choices")
	}
	if len(choicesList) == 0 {
		return
	}
	firstChoice, delta := make(jsonwire.Object), make(jsonwire.Object)
	if !firstChoice.ReadView(choicesList[0]) || !delta.ReadView(firstChoice["delta"]) {
		return
	}
	if content, ok := delta.String("content"); ok && len(content) > 0 {
		obs.chunkTokens += max(1, len(content)/3)
		obs.hasText = true
		obs.deliversText = true
		o.appendOutputText(content)
	}
	if refusal, ok := delta.String("refusal"); ok && len(refusal) > 0 {
		obs.chunkTokens += max(1, len(refusal)/3)
		obs.hasText = true
		obs.deliversText = true
		o.appendOutputText(refusal)
	}
	if reasoning, ok := delta.String("reasoning_content"); ok && len(reasoning) > 0 {
		obs.chunkTokens += max(1, len(reasoning)/3)
		obs.hasText = true
		obs.hasThinking = true
	} else if reasoning, ok := delta.String("reasoning"); ok && len(reasoning) > 0 {
		obs.chunkTokens += max(1, len(reasoning)/3)
		obs.hasText = true
		obs.hasThinking = true
	}
	toolCalls := delta.Array("tool_calls")
	if len(toolCalls) == 0 {
		toolCalls = delta.Array("toolCalls")
	}
	if len(toolCalls) == 0 {
		return
	}
	for _, item := range toolCalls {
		tc, ok := jsonwire.AsObject(item)
		if !ok {
			continue
		}
		fn, ok := tc.LookupObject("function")
		if !ok {
			continue
		}
		if name, ok := fn.String("name"); ok && name != "" {
			o.toolCallName = name
			obs.chunkTokens += max(1, len(name)/3)
			obs.hasText = true
			digest := ExtractToolDigest(name, jsonwire.ParseObject([]byte(fn.Text("arguments"))))
			if id, ok := tc.String("id"); ok {
				digest.ID = id
			}
			o.activeToolTarget = digest.Target
			obs.frameToolName = name
			obs.frameToolTarget = digest.Target
			o.recordToolCall(digest)
		}
		if args, ok := fn.String("arguments"); ok && len(args) > 0 {
			obs.chunkTokens += max(1, len(args)/3)
			obs.hasText = true
			if obs.frameToolName == "" && o.toolCallName != "" {
				obs.frameToolName = o.toolCallName
				obs.frameToolTarget = o.activeToolTarget
			}
		}
	}
}

func (o *DefaultStreamObserver) observeAnthropicFrame(effectiveRoot jsonwire.Object, obs *sseFrameObservation) {
	switch effectiveRoot.Text("type") {
	case "content_block_start":
		block, ok := effectiveRoot.LookupObject("content_block")
		if !ok {
			return
		}
		blockType := block.Text("type")
		switch blockType {
		case "tool_use":
			if name := block.Text("name"); name != "" {
				o.toolCallName = name
				o.activeToolTarget = ""
				obs.frameToolName = name
				obs.frameToolTarget = ""
				o.recordToolCall(model.ActivityToolCall{
					ID:   block.Text("id"),
					Name: name,
				})
			}
		case "thinking":
			obs.hasThinking = true
		case "text":
			obs.startsText = true
		}
		if text := block.Text("text"); text != "" {
			obs.chunkTokens += max(1, len(text)/3)
			obs.hasText = true
			obs.deliversText = true
			o.appendOutputText(text)
		}
	case "content_block_delta":
		delta, ok := effectiveRoot.LookupObject("delta")
		if !ok {
			return
		}
		if text, ok := delta.String("text"); ok && len(text) > 0 {
			obs.chunkTokens += max(1, len(text)/3)
			obs.hasText = true
			obs.deliversText = true
			o.appendOutputText(text)
		}
		if thinking, ok := delta.String("thinking"); ok && len(thinking) > 0 {
			obs.chunkTokens += max(1, len(thinking)/3)
			obs.hasText = true
			obs.hasThinking = true
		}
		if partialJSON, ok := delta.String("partial_json"); ok && len(partialJSON) > 0 {
			obs.chunkTokens += max(1, len(partialJSON)/3)
			obs.hasText = true
			if obs.frameToolName == "" && o.toolCallName != "" {
				obs.frameToolName = o.toolCallName
				obs.frameToolTarget = o.activeToolTarget
			}
		}
	}
}

func (o *DefaultStreamObserver) observeGeminiFrame(root, effectiveRoot jsonwire.Object, obs *sseFrameObservation) {
	candidatesList := effectiveRoot.Array("candidates")
	if candidatesList == nil {
		candidatesList = root.Array("candidates")
	}
	if len(candidatesList) == 0 {
		return
	}
	cand, content, part := make(jsonwire.Object), make(jsonwire.Object), make(jsonwire.Object)
	chars := 0
	for index, raw := range candidatesList {
		if !cand.ReadView(raw) || !content.ReadView(cand["content"]) {
			continue
		}
		for _, item := range content.Array("parts") {
			if !part.ReadView(item) {
				continue
			}
			// 各候选都统计图片，仅首个候选用于正文、工具和速度观测。
			o.observeGeminiImage(part)
			if index == 0 {
				chars += o.observeGeminiPart(part, obs)
			}
		}
	}
	if chars > 0 {
		obs.chunkTokens += max(1, chars/3)
		obs.hasText = true
	}
}

func (o *DefaultStreamObserver) observeGeminiPart(partMap jsonwire.Object, obs *sseFrameObservation) int {
	chars := 0
	if sig := partMap.SelectedString("thoughtSignature", "thought_signature"); sig != "" {
		o.recordThoughtSignature(sig)
	}
	thoughtBool, _ := partMap.Bool("thought")
	if text, ok := partMap.String("text"); ok && text != "" {
		if thoughtBool {
			if strings.TrimSpace(text) != "" {
				chars += len(text)
				obs.hasThinking = true
			}
		} else {
			chars += len(text)
			obs.deliversText = true
			o.appendOutputText(text)
		}
	}
	if thoughtStr, ok := partMap.String("thought"); ok && strings.TrimSpace(thoughtStr) != "" {
		chars += len(thoughtStr)
		obs.hasThinking = true
	}
	if fc, ok := partMap.LookupObject("functionCall"); ok {
		obs.hasBatchedTool = true
		if name, ok := fc.String("name"); ok && name != "" {
			o.toolCallName = name
			chars += len(name)
			digest := ExtractToolDigest(name, fc.Object("args"))
			if id, ok := fc.String("id"); ok {
				digest.ID = id
			}
			o.activeToolTarget = digest.Target
			obs.frameToolName = name
			obs.frameToolTarget = digest.Target
			o.recordToolCall(digest)
		}
		if fc.Present("args") {
			chars += len(jsonwire.CompactValue(fc["args"]))
		}
	}
	return chars
}

func (o *DefaultStreamObserver) observeGeminiImage(partMap jsonwire.Object) {
	inline, ok := partMap.LookupObject("inlineData", "inline_data")
	if !ok {
		return
	}
	mimeType := strings.ToLower(inline.SelectedString("mimeType", "mime_type"))
	_, hasData := inline["data"]
	if strings.HasPrefix(mimeType, "image/") || (mimeType == "" && hasData) {
		o.generatedImageCount++
		if o.generatedImageMimeType == "" && mimeType != "" {
			o.generatedImageMimeType = mimeType
		}
	}
}

func (o *DefaultStreamObserver) observeResponsesFrame(root jsonwire.Object, obs *sseFrameObservation) {
	switch root.Text("type") {
	case "response.output_text.delta", "response.output_text.done", "response.refusal.delta", "response.refusal.done",
		"response.content_part.done",
		"response.output_item.added", "response.output_item.done", "response.completed", "response.done", "response.incomplete":
		for _, chunk := range o.responsesText.ObserveText(root) {
			obs.chunkTokens += max(1, len(chunk.Text)/3)
			obs.hasText = true
			obs.deliversText = true
			o.appendOutputText(chunk.Text)
		}
		if root.Text("type") == "response.output_item.done" {
			o.observeResponsesDoneItem(root, obs)
		} else if root.Text("type") == "response.output_item.added" {
			o.observeResponsesAddedItem(root, obs)
		}
	case "response.reasoning_summary_part.added":
		obs.hasThinking = true
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		if delta := root.Text("delta"); delta != "" {
			obs.chunkTokens += max(1, len(delta)/3)
			obs.hasText = true
			obs.hasThinking = true
		}
	case "response.function_call_arguments.delta", "response.custom_tool_call_input.delta":
		if delta := root.Text("delta"); delta != "" {
			obs.chunkTokens += max(1, len(delta)/3)
			obs.hasText = true
			if obs.frameToolName == "" && o.toolCallName != "" {
				obs.frameToolName = o.toolCallName
				obs.frameToolTarget = o.activeToolTarget
			}
		}
	}
}

func (o *DefaultStreamObserver) observeResponsesAddedItem(root jsonwire.Object, obs *sseFrameObservation) {
	item, ok := root.LookupObject("item")
	if !ok {
		return
	}
	switch item.Text("type") {
	case "reasoning":
		obs.hasThinking = true
	case "function_call", "custom_tool_call":
		if name := item.Text("name"); name != "" {
			o.toolCallName = name
			o.activeToolTarget = ""
			obs.frameToolName = name
			obs.frameToolTarget = ""
		}
	}
}

func (o *DefaultStreamObserver) observeResponsesDoneItem(root jsonwire.Object, obs *sseFrameObservation) {
	item, ok := root.LookupObject("item")
	if !ok {
		return
	}
	switch item.Text("type") {
	case "function_call", "custom_tool_call":
		if status := item.Text("status"); status == "incomplete" || status == "in_progress" {
			return
		}
		// 工具调用的可读身份只在 item 收尾事件上完整；增量事件只有参数片段。
		if name := item.Text("name"); name != "" {
			o.toolCallName = name
			digest := model.ActivityToolCall{ID: item.SelectedString("call_id", "id"), Name: name}
			if args := item.SelectedString("arguments", "input"); args != "" {
				parsed := ExtractToolDigest(name, jsonwire.ParseObject([]byte(args)))
				if parsed.ID == "" {
					parsed.ID = digest.ID
				}
				digest = parsed
			}
			o.activeToolTarget = digest.Target
			obs.frameToolName = name
			obs.frameToolTarget = digest.Target
			o.recordToolCall(digest)
		}
	}
}

// ExtractToolDigest 从工具名与参数字典中提取语义特征
func ExtractToolDigest(toolName string, args jsonwire.Object) model.ActivityToolCall {
	cleanName := strings.TrimSpace(strings.ToLower(toolName))
	tc := model.ActivityToolCall{Name: toolName}
	if len(args) == 0 {
		return tc
	}

	var target string
	switch cleanName {
	case "replace_file_content", "multi_replace_file_content", "write_to_file", "edit_file", "write_file",
		"create_file", "modify_file", "delete_file", "remove_file":
		filePath := args.FirstString("TargetFile", "target_file", "file_path", "path", "file", "Path")
		if filePath != "" {
			target = extractFileName(filePath)
		}

	case "view_file", "view_file_outline", "view_code_item", "read_resource", "read_file":
		filePath := args.FirstString("AbsolutePath", "absolute_path", "path", "Uri", "uri", "file", "Path")
		base := extractFileName(filePath)
		start := args.FirstString("StartLine", "start_line")
		end := args.FirstString("EndLine", "end_line")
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
