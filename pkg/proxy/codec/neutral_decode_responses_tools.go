package codec

import (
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
	sentArgs      int
	headerSent    bool
	argumentsDone bool
	completed     bool
}

func (d *ResponsesStreamDecoder) findTool(itemID, callID, name string, outIdx int) (*responsesStreamTool, error) {
	keys := [3]responsesToolKey{{"item_id", itemID}, {"call_id", callID}, {"output_index", ""}}
	if outIdx >= 0 {
		keys[2].value = strconv.Itoa(outIdx)
	}
	if itemID == "" && callID == "" && outIdx < 0 {
		return nil, fmt.Errorf("Responses 工具调用缺少可关联的标识")
	}
	var tool *responsesStreamTool
	for _, key := range keys {
		if previous := d.toolItems[key]; previous != nil {
			if tool != nil && tool != previous {
				return nil, fmt.Errorf("Responses 工具调用标识不一致")
			}
			tool = previous
		}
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
		if tool.keys[i].value != "" || (i == 1 && tool.headerSent) {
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
	tool, err := d.findTool(itemID, callID, stringValue(item, "name"), outIdx)
	if err != nil {
		return nil, err
	}
	switch eventType {
	case "response.output_item.added":
		if !tool.completed {
			return tool.emit(false), nil
		}
	case "response.function_call_arguments.delta":
		if delta := stringValue(root, "delta"); delta != "" {
			if tool.argumentsDone {
				return nil, fmt.Errorf("Responses 工具调用参数结束后仍收到增量")
			}
			if err := d.appendToolArgs(tool, delta); err != nil {
				return nil, err
			}
			return tool.emit(false), nil
		}
	case "response.function_call_arguments.done":
		if err := d.completeToolArgs(tool, root, false); err != nil {
			return nil, err
		}
		if !tool.completed {
			return tool.emit(false), nil
		}
	case "response.output_item.done":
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
	if strings.TrimSpace(tool.name) == "" || (tool.keys[0].value == "" && tool.keys[1].value == "") {
		return nil, fmt.Errorf("Responses 工具调用缺少 ID 或名称")
	}
	tool.completed = true
	return tool.emit(true), nil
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
	if args == "" && previous == "" {
		tool.argumentsDone = tool.argumentsDone || final
		return nil
	}
	if tool.completed && args != previous && args != "" && CanonicalJSONString(args) == CanonicalJSONString(previous) {
		return nil
	}
	if (tool.argumentsDone && args != previous) || !strings.HasPrefix(args, previous) {
		return fmt.Errorf("Responses 工具调用参数与已收到的增量不一致")
	}
	if !tool.argumentsDone {
		if !strings.HasPrefix(strings.TrimSpace(args), "{") || !json.Valid([]byte(args)) {
			return fmt.Errorf("Responses 工具调用参数不是完整 JSON 对象")
		}
		if err := d.appendToolArgs(tool, args[len(previous):]); err != nil {
			return err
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

func (tool *responsesStreamTool) emit(complete bool) []NeutralChunk {
	callID := tool.keys[1].value
	if complete && callID == "" {
		callID = tool.keys[0].value
	}
	if callID == "" || strings.TrimSpace(tool.name) == "" {
		return nil
	}
	args := tool.args.String()[tool.sentArgs:]
	if complete && tool.args.Len() == 0 {
		args = "{}"
	}
	if tool.headerSent && args == "" && !complete {
		return nil
	}
	chunk := NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: tool.index, ArgsText: args, IsComplete: complete}
	if !tool.headerSent {
		chunk.ToolID, chunk.ToolName = callID, tool.name
		tool.headerSent = true
	}
	tool.sentArgs = tool.args.Len()
	return []NeutralChunk{chunk}
}
