package codec

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	maxResponsesStreamTools     = 1024
	maxResponsesStreamToolBytes = 4 << 20
)

type responsesToolKey struct {
	kind  string
	value string
}

// 完成后保留标识与参数，以便和 response.completed 的完整输出去重。
type responsesStreamTool struct {
	index         int
	keys          [3]responsesToolKey
	name          string
	args          strings.Builder
	unfinished    bool
	argumentsDone bool
	completed     bool
}

func (d *ResponsesStreamDecoder) findTool(itemID, callID, name string, outIdx int, terminal bool) (*responsesStreamTool, error) {
	keys := [3]responsesToolKey{{"item_id", itemID}, {"call_id", callID}, {"output_index", ""}}
	if outIdx >= 0 {
		keys[2].value = strconv.Itoa(outIdx)
	}
	if itemID == "" && callID == "" && outIdx < 0 {
		return nil, fmt.Errorf("Responses 工具调用缺少可关联的标识")
	}
	tool, err := d.lookupTool(&keys, itemID, callID, name, terminal)
	if err != nil {
		return nil, err
	}
	if tool == nil {
		if len(d.tools) >= maxResponsesStreamTools {
			return nil, fmt.Errorf("Responses 流中工具调用超过 %d 个", maxResponsesStreamTools)
		}
		tool = &responsesStreamTool{index: len(d.tools)}
		d.tools = append(d.tools, tool)
	}
	for i, key := range keys {
		if key.value == "" || tool.keys[i] == key {
			continue
		}
		if tool.keys[i].value != "" || (i == 1 && tool.completed) {
			return nil, fmt.Errorf("Responses 工具调用标识不一致")
		}
		if err := d.reserveToolBytes(len(key.value)); err != nil {
			return nil, err
		}
		tool.keys[i] = key
		d.toolItems[key] = tool
	}
	if name != "" && name != tool.name {
		if tool.name != "" {
			return nil, fmt.Errorf("Responses 工具调用名称不一致")
		}
		if err := d.reserveToolBytes(len(name)); err != nil {
			return nil, err
		}
		tool.name = name
	}
	return tool, nil
}

func (d *ResponsesStreamDecoder) lookupTool(keys *[3]responsesToolKey, itemID, callID, name string, terminal bool) (*responsesStreamTool, error) {
	var tool *responsesStreamTool
	limit := len(keys)
	if terminal {
		limit = 2
	}
	for _, key := range keys[:limit] {
		if key.value == "" {
			continue
		}
		if previous := d.toolItems[key]; previous != nil {
			if tool != nil && tool != previous {
				return nil, fmt.Errorf("Responses 工具调用标识不一致")
			}
			tool = previous
		}
	}
	if !terminal {
		return tool, nil
	}
	if tool != nil {
		// 已按 id/call_id 命中工具，忽略终帧因省略前置项可能偏移的 output_index。
		keys[2].value = ""
		return tool, nil
	}
	if keys[2].value == "" {
		return nil, nil
	}
	if itemID == "" && callID == "" {
		return d.toolItems[keys[2]], nil
	}
	if previous := d.toolItems[keys[2]]; previous != nil &&
		previous.keys[0].value == "" && previous.keys[1].value == "" &&
		(previous.name == "" || name == "" || previous.name == name) {
		return previous, nil
	}
	// 终帧新工具已有 id/call_id，不写入可能偏移的 output_index。
	keys[2].value = ""
	return nil, nil
}

func (d *ResponsesStreamDecoder) decodeToolEvent(root, item map[string]any, eventType string) ([]NeutralChunk, error) {
	outIdx := -1
	if raw, exists := root["output_index"]; exists && raw != nil {
		index, ok := raw.(float64)
		if !ok || index < 0 || index != float64(int(index)) {
			return nil, fmt.Errorf("Responses 工具调用 output_index 无效")
		}
		outIdx = int(index)
	}
	itemID := stringValue(item, "id")
	if item == nil {
		itemID = stringValue(root, "item_id")
	}
	callID := stringValue(item, "call_id")
	if callID == "" {
		callID = stringValue(root, "call_id")
	}
	tool, err := d.findTool(itemID, callID, stringValue(item, "name"), outIdx, false)
	if err != nil {
		return nil, err
	}
	switch eventType {
	case "response.function_call_arguments.delta":
		if delta := stringValue(root, "delta"); delta != "" {
			if tool.argumentsDone {
				return nil, fmt.Errorf("Responses 工具调用参数结束后仍收到增量")
			}
			if err := d.appendToolArgs(tool, delta); err != nil {
				return nil, err
			}
		}
	case "response.function_call_arguments.done":
		if err := d.completeToolArgs(tool, root, false); err != nil {
			return nil, err
		}
	case "response.output_item.done":
		if status := stringValue(item, "status"); status == "incomplete" || status == "in_progress" {
			tool.unfinished = true
			return nil, nil
		}
		return d.finishTool(tool, item)
	}
	return nil, nil
}

func (d *ResponsesStreamDecoder) finishTool(tool *responsesStreamTool, item map[string]any) ([]NeutralChunk, error) {
	if status := item["status"]; status != nil && status != "" && status != "completed" {
		return nil, fmt.Errorf("Responses 工具调用状态未完成")
	}
	if err := d.completeToolArgs(tool, item, true); err != nil {
		return nil, err
	}
	if tool.completed {
		return nil, nil
	}
	chunk := tool.chunk(NeutralChunkToolCall)
	if chunk.ToolID == "" || strings.TrimSpace(tool.name) == "" {
		return nil, fmt.Errorf("Responses 工具调用缺少 ID 或名称")
	}
	tool.completed = true
	return []NeutralChunk{chunk}, nil
}

func (tool *responsesStreamTool) chunk(kind NeutralChunkKind) NeutralChunk {
	callID := tool.keys[1].value
	if callID == "" {
		callID = tool.keys[0].value
	}
	args := tool.args.String()
	if args == "" {
		args = "{}"
	}
	return NeutralChunk{Kind: kind, ToolIndex: tool.index, ToolID: callID, ToolName: tool.name, ArgsText: args, IsComplete: true}
}

func responsesJSONArgsEquivalent(a, b string) bool {
	return json.Valid([]byte(a)) && json.Valid([]byte(b)) && CanonicalJSONString(a) == CanonicalJSONString(b)
}

func decodeNonStreamResponsesToolCall(item map[string]any, toolIndex int, normal bool) (NeutralChunk, bool, error) {
	if !normal {
		if stringValue(item, "status") != "completed" {
			return NeutralChunk{}, false, nil
		}
	} else if status := item["status"]; status != nil && status != "" && status != "completed" {
		return NeutralChunk{}, false, fmt.Errorf("Responses 工具调用状态未完成")
	}
	callID := firstStringValue([]string{"call_id", "id"}, item)
	name := stringValue(item, "name")
	if callID == "" || strings.TrimSpace(name) == "" {
		return NeutralChunk{}, false, fmt.Errorf("Responses 工具调用缺少 ID 或名称")
	}
	args := ""
	if raw, present := item["arguments"]; present {
		var ok bool
		args, ok = raw.(string)
		if !ok {
			return NeutralChunk{}, false, fmt.Errorf("Responses 工具调用参数不是字符串")
		}
	}
	if len(args) > maxResponsesStreamToolBytes {
		return NeutralChunk{}, false, fmt.Errorf("Responses 工具调用参数超过 %d 字节", maxResponsesStreamToolBytes)
	}
	if args == "" {
		args = "{}"
	} else if !strings.HasPrefix(strings.TrimSpace(args), "{") || !json.Valid([]byte(args)) {
		return NeutralChunk{}, false, fmt.Errorf("Responses 工具调用参数不是完整 JSON 对象")
	}
	return NeutralChunk{
		Kind:       NeutralChunkToolCall,
		ToolIndex:  toolIndex,
		ToolID:     callID,
		ToolName:   name,
		ArgsText:   args,
		IsComplete: true,
	}, true, nil
}

func (d *ResponsesStreamDecoder) completeToolArgs(tool *responsesStreamTool, payload map[string]any, final bool) error {
	previous := tool.args.String()
	args := previous
	if raw, present := payload["arguments"]; present {
		var ok bool
		args, ok = raw.(string)
		if !ok {
			return fmt.Errorf("Responses 工具调用参数不是字符串")
		}
	}
	if len(args) > maxResponsesStreamToolBytes {
		return fmt.Errorf("Responses 工具调用参数超过 %d 字节", maxResponsesStreamToolBytes)
	}
	if tool.completed {
		if args == previous {
			return nil
		}
		effPrev, effArgs := previous, args
		if effPrev == "" {
			effPrev = "{}"
		}
		if effArgs == "" {
			effArgs = "{}"
		}
		if responsesJSONArgsEquivalent(effArgs, effPrev) {
			return nil
		}
		return fmt.Errorf("Responses 工具调用参数与已收到的增量不一致")
	}
	if args == "" && previous == "" {
		tool.argumentsDone = true
		return nil
	}
	sameOrEquivalent := args == previous ||
		(previous != "" && args != "" && responsesJSONArgsEquivalent(args, previous)) ||
		(tool.argumentsDone && ((previous == "" && responsesJSONArgsEquivalent(args, "{}")) || (args == "" && responsesJSONArgsEquivalent(previous, "{}"))))
	if tool.argumentsDone {
		if !sameOrEquivalent {
			return fmt.Errorf("Responses 工具调用参数与已收到的增量不一致")
		}
	} else if !sameOrEquivalent && !strings.HasPrefix(args, previous) {
		return fmt.Errorf("Responses 工具调用参数与已收到的增量不一致")
	}
	if final && args != "" && (!strings.HasPrefix(strings.TrimSpace(args), "{") || !json.Valid([]byte(args))) {
		return fmt.Errorf("Responses 工具调用参数不是完整 JSON 对象")
	}
	if !tool.argumentsDone {
		if !sameOrEquivalent {
			if err := d.appendToolArgs(tool, args[len(previous):]); err != nil {
				return err
			}
		}
		tool.argumentsDone = true
	}
	return nil
}

func (d *ResponsesStreamDecoder) appendToolArgs(tool *responsesStreamTool, text string) error {
	if err := d.reserveToolBytes(len(text)); err != nil {
		return err
	}
	tool.args.WriteString(text)
	return nil
}

func (d *ResponsesStreamDecoder) reserveToolBytes(size int) error {
	if size > maxResponsesStreamToolBytes-d.toolBytes {
		return fmt.Errorf("Responses 流中工具调用累计超过 %d 字节", maxResponsesStreamToolBytes)
	}
	d.toolBytes += size
	return nil
}

func (d *ResponsesStreamDecoder) finishRemainingTools(chunks []NeutralChunk, hasOutput bool) ([]NeutralChunk, error) {
	for _, tool := range d.tools {
		if tool.completed {
			continue
		}
		// 兼容省略 output 的终帧，但仍需验证此前收到的完整参数或已显式结束的无参调用。
		if hasOutput || tool.unfinished || (!tool.argumentsDone && tool.args.Len() == 0) {
			return nil, fmt.Errorf("Responses 终帧缺少未完成的工具调用")
		}
		completed, err := d.finishTool(tool, nil)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, completed...)
	}
	return chunks, nil
}

func (d *ResponsesStreamDecoder) appendReasoningText(chunks []NeutralChunk, itemID string, outIdx int, kind string, partIdx int, text string, delta, terminal bool) []NeutralChunk {
	if text == "" {
		return chunks
	}
	keys := responsesReasoningKeys(itemID, outIdx, kind, partIdx)
	partKey := kind + ":" + strconv.Itoa(partIdx)
	if !delta && d.hasSeenReasoning(keys) {
		d.markSeenReasoning(keys)
		return chunks
	}
	var part *responsesTextPart
	for _, cand := range d.reasoningParts {
		if cand.partKey != partKey {
			continue
		}
		if (itemID != "" && cand.itemID == itemID) || (outIdx >= 0 && cand.outIdx == outIdx && (!terminal || itemID == "")) {
			part = cand
			break
		}
	}
	if part == nil && !delta {
		part = matchUnboundPart(d.reasoningParts, partKey, itemID, outIdx, text, terminal)
	}
	if part == nil {
		part = &responsesTextPart{partKey: partKey, outIdx: -1, hash: sha256.New()}
		d.reasoningParts = append(d.reasoningParts, part)
	} else if !delta {
		if part.matchesPrefix(text) {
			text = text[part.bytes:]
		} else {
			text = ""
		}
	}
	if itemID != "" {
		part.itemID = itemID
	}
	if outIdx >= 0 && (!terminal || part.outIdx < 0) {
		part.outIdx = outIdx
	}
	if !terminal && part.itemID != "" && part.outIdx >= 0 {
		d.linkItemIndex(part.itemID, part.outIdx)
	}
	d.markSeenReasoning(keys)
	d.markSeenReasoning(responsesReasoningKeys(part.itemID, part.outIdx, kind, partIdx))
	if text == "" {
		return chunks
	}
	_, _ = part.hash.Write([]byte(text))
	part.bytes += len(text)
	return append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text})
}
