package model

import "strings"

// DefaultPromptOptimizeInstructionZh/En 是用户未指定自定义指令与场景预设时生效的通用默认改写偏好。
const (
	DefaultPromptOptimizeInstructionZh = "保留原意，删掉废话，把意思说清楚。简单需求直接改写成一两句，要求多就分点列出来，不要自己加戏扩需求。"
	DefaultPromptOptimizeInstructionEn = "General clarity: preserve the original intent and key requirements, trim filler, and tighten structure; keep short drafts to 1-2 direct sentences, list multiple requirements cleanly, and avoid inventing extra scope."
)

// DefaultPromptOptimizeInstruction 返回对应语言的通用默认改写偏好。
func DefaultPromptOptimizeInstruction(isZh bool) string {
	if isZh {
		return DefaultPromptOptimizeInstructionZh
	}
	return DefaultPromptOptimizeInstructionEn
}

// PromptOptimizePreset 定义一组经白名单校验的提示词优化场景预设。
type PromptOptimizePreset struct {
	ID            string
	InstructionZh string
	InstructionEn string
}

var promptOptimizePresets = []PromptOptimizePreset{
	{
		ID:            "minimal",
		InstructionZh: "越短越好，一两句话能说清就别分点。去掉背景铺垫，只留要做什么和做成什么样。",
		InstructionEn: "Keep it brief: use 1-3 direct sentences instead of bullets whenever possible; skip background and keep only goal, scope, and expected result.",
	},
	{
		ID:            "engineering",
		InstructionZh: "改代码前先定好边界，优先复用现有实现，别顺手改无关代码，改完记得验证。",
		InstructionEn: "When code changes are requested, state the goal and boundaries clearly; prefer reusing existing code without unrelated refactors and verify changes afterward.",
	},
	{
		ID:            "bugfix",
		InstructionZh: "查报错或修 Bug 时，先找真正原因再做最小改动，别靠兜底把错吞掉，最后写清楚怎么复现和验证。",
		InstructionEn: "For errors or bug fixes, require identifying the root cause before applying a minimal fix; forbid silent fallbacks that mask failures, and ask for verification.",
	},
	{
		ID:            "review",
		InstructionZh: "明确写清楚只看代码不动手。重点挑逻辑错误、边界坑和性能问题，标出具体文件位置并给改法，别说客套话。",
		InstructionEn: "Explicitly keep the task read-only (no code edits); focus on correctness, edge-case risks, and performance issues with exact file references and actionable suggestions.",
	},
	{
		ID:            "ui",
		InstructionZh: "改界面时把重点放在排版层级、对齐和交互反馈上，提醒兼顾深浅色主题和不同屏幕宽度，优先沿用现有组件和样式。",
		InstructionEn: "For UI changes, focus on visual hierarchy, alignment, and interactive states; require light/dark theme parity, responsive widths, and existing components/tokens.",
	},
	{
		ID:            "writing",
		InstructionZh: "写文档或文案时直接说结论，语气平实点，少用空词和客服腔，拿具体事实说话。",
		InstructionEn: "For docs or copy, lead with conclusions in plain, restrained language; avoid fluff or customer-support tone and ground points in concrete facts.",
	},
}

var promptOptimizePresetByID = func() map[string]PromptOptimizePreset {
	m := make(map[string]PromptOptimizePreset, len(promptOptimizePresets))
	for _, p := range promptOptimizePresets {
		m[p.ID] = p
	}
	return m
}()

// NormalizePromptOptimizePresetIDs 只保留白名单内的场景预设 ID（去重并保持传入顺序）。
func NormalizePromptOptimizePresetIDs(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, min(len(raw), len(promptOptimizePresets)))
	for _, item := range raw {
		id := strings.ToLower(strings.TrimSpace(item))
		if id == "" || seen[id] {
			continue
		}
		if _, ok := promptOptimizePresetByID[id]; !ok {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// MergePromptOptimizeInstructions 合并全局自定义指令与本次请求勾选的白名单预设指令，避免重复行；
// 当用户既未填写自定义指令也未勾选任何场景预设时，自动回落到通用默认改写偏好。
func MergePromptOptimizeInstructions(customPrompt string, presetIDs []string, isZh bool) string {
	base := normalizeOptimizeCustomPrompt(customPrompt)
	ids := NormalizePromptOptimizePresetIDs(presetIDs)
	if len(ids) == 0 {
		if base == "" {
			return DefaultPromptOptimizeInstruction(isZh)
		}
		return base
	}
	lines := make([]string, 0, len(ids)+2)
	seen := make(map[string]bool)
	if base != "" {
		lines = append(lines, base)
		for _, ln := range strings.Split(base, "\n") {
			if trimmed := strings.TrimSpace(ln); trimmed != "" {
				seen[trimmed] = true
			}
		}
	}
	for _, id := range ids {
		p := promptOptimizePresetByID[id]
		text := p.InstructionZh
		if !isZh {
			text = p.InstructionEn
		}
		if seen[text] || seen[p.InstructionZh] || seen[p.InstructionEn] {
			continue
		}
		seen[text] = true
		lines = append(lines, text)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
