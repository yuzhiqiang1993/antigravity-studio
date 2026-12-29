package codec

import (
	"fmt"
	"strings"
)

// ValidateToolChoice 在稳定化前将白名单收窄为本轮可调用的函数，保留原始工具声明。
// 空交集时 auto 归一为 none，强制调用返回错误。
func ValidateToolChoice(req *NeutralRequest) error {
	if req == nil {
		return nil
	}
	_, choice, err := resolveToolChoice(req)
	if err == nil && choice != req.ToolChoice {
		req.ToolChoice = choice
	}
	return err
}

// ResolveToolChoice 只把可编码的函数计为合法选择。nil 白名单不限制名称，空切片禁止全部。
// 禁用时保留原声明，由协议显式发送 none，避免破坏历史工具上下文。
func ResolveToolChoice(req *NeutralRequest) ([]NeutralToolDefinition, *NeutralToolChoice, error) {
	return resolveToolChoice(req)
}

// ResolveAllowedToolNames 返回当前轮次被允许调用的唯一函数名列表与集合。
func ResolveAllowedToolNames(tools []NeutralToolDefinition, choice *NeutralToolChoice) ([]string, map[string]struct{}) {
	if choice != nil && choice.Mode == NeutralToolChoiceNone {
		return nil, map[string]struct{}{}
	}
	var allowedFilter map[string]struct{}
	if choice != nil && choice.AllowedNames != nil {
		allowedFilter = make(map[string]struct{}, len(choice.AllowedNames))
		for _, name := range choice.AllowedNames {
			allowedFilter[name] = struct{}{}
		}
	}
	var names []string
	set := make(map[string]struct{}, len(tools))
	for _, tool := range tools {
		if choice != nil && choice.Mode == NeutralToolChoiceTool && tool.Name != choice.ToolName {
			continue
		}
		if allowedFilter != nil {
			if _, ok := allowedFilter[tool.Name]; !ok {
				continue
			}
		}
		if _, dup := set[tool.Name]; dup {
			continue
		}
		set[tool.Name] = struct{}{}
		names = append(names, tool.Name)
	}
	return names, set
}

// resolveToolChoice 只把可编码的函数计为合法选择。nil 白名单不限制名称，空切片禁止全部。
// 禁用时保留原声明，由协议显式发送 none，避免破坏历史工具上下文。
func resolveToolChoice(req *NeutralRequest) ([]NeutralToolDefinition, *NeutralToolChoice, error) {
	tools, choice := req.Tools, req.ToolChoice
	if choice == nil || choice.Mode == NeutralToolChoiceNone ||
		(choice.AllowedNames == nil && choice.Mode != NeutralToolChoiceTool && choice.Mode != NeutralToolChoiceRequired) {
		return tools, choice, nil
	}
	var allowed map[string]struct{}
	if choice.AllowedNames != nil {
		allowed = make(map[string]struct{}, len(choice.AllowedNames))
		for _, name := range choice.AllowedNames {
			allowed[name] = struct{}{}
		}
	}
	var selected []NeutralToolDefinition
	for _, tool := range tools {
		if (tool.Kind != "" && tool.Kind != NeutralToolFunction) || strings.TrimSpace(tool.Name) == "" {
			continue
		}
		if choice.Mode == NeutralToolChoiceTool && tool.Name != choice.ToolName {
			continue
		}
		if allowed != nil {
			if _, ok := allowed[tool.Name]; !ok {
				continue
			}
			delete(allowed, tool.Name)
		} else if choice.Mode == NeutralToolChoiceRequired {
			return tools, choice, nil
		}
		selected = append(selected, tool)
		if choice.Mode == NeutralToolChoiceTool {
			break
		}
	}
	if len(selected) > 0 {
		effective := *choice
		effective.AllowedNames = make([]string, len(selected))
		for i, tool := range selected {
			effective.AllowedNames[i] = tool.Name
		}
		return selected, &effective, nil
	}
	switch choice.Mode {
	case NeutralToolChoiceTool:
		return nil, nil, fmt.Errorf("tool_choice 指定的函数 %q 未声明或不在允许列表中", choice.ToolName)
	case NeutralToolChoiceRequired:
		return nil, nil, fmt.Errorf("tool_choice=required 没有可调用的函数")
	default:
		return tools, &NeutralToolChoice{Mode: NeutralToolChoiceNone}, nil
	}
}
