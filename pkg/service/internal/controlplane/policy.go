package controlplane

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func updatePolicy(mode *string, id **string, nextMode, nextID *string) error {
	if nextMode == nil && nextID == nil {
		return fmt.Errorf("请指定策略模式或模型")
	}
	if nextMode != nil {
		*mode = strings.TrimSpace(*nextMode)
	}
	if nextID != nil {
		*id = new(strings.TrimSpace(*nextID))
		if nextMode == nil && **id != "" {
			*mode = model.SubagentModelModeCustom
		}
	}
	switch *mode {
	case model.SubagentModelModeCustom:
		if *id == nil || **id == "" {
			return fmt.Errorf("自定义策略需要提供模型")
		}
	case model.SubagentModelModeOfficialDefault, model.SubagentModelModeInherit:
		if nextID != nil && **id != "" {
			return fmt.Errorf("仅自定义策略可指定模型")
		}
		*id = nil
	default:
		return fmt.Errorf("模式仅支持 official_default、inherit 或 custom")
	}
	return nil
}

func updateRoleRule(policy *model.SubagentModelPolicy, in SubagentPolicyInput) error {
	raw := strings.TrimSpace(in.Role)
	match := model.NormalizeSubagentRuleMatch(raw)
	if match == "" || in.RoleRules != nil || (strings.HasPrefix(match, "type:") && !strings.HasPrefix(raw, "type:")) {
		return fmt.Errorf("请指定一个内置角色或 type:名称，不能同时替换整份规则")
	}
	if role, ok := strings.CutPrefix(match, "role:"); ok {
		switch role {
		case model.SubagentRoleResearch, model.SubagentRoleCoder, model.SubagentRoleAuditor, model.SubagentRoleBrowser, model.SubagentRoleImage, model.SubagentRoleSelf:
		default:
			return fmt.Errorf("未知角色，请指定内置角色或 type:名称")
		}
	}
	rules := policy.RoleRules
	index := -1
	for i, r := range rules {
		if model.NormalizeSubagentRuleMatch(r.Match) == match {
			if index != -1 {
				return fmt.Errorf("同一角色有多条规则，请先在 AI 策略中核对")
			}
			index = i
		}
	}
	if in.Remove {
		if in.Mode != nil || in.ModelID != nil {
			return fmt.Errorf("删除规则时不能同时设置模式或模型")
		}
		if index != -1 {
			policy.RoleRules = slices.Delete(rules, index, index+1)
		}
		return nil
	}
	rule := model.SubagentRoleRule{ID: match, Match: match}
	if index != -1 {
		rule = rules[index]
	}
	if err := updatePolicy(&rule.Mode, &rule.ModelID, in.Mode, in.ModelID); err != nil {
		return err
	}
	rule.Enabled = true
	if index == -1 {
		policy.RoleRules = append(rules, rule)
	} else {
		rules[index] = rule
	}
	return nil
}
