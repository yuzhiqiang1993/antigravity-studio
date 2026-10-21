package model

import "testing"

// Gemini 3 系列必须识别为 LEVEL 样式（覆盖 models/ 前缀、vendor 路径、下划线变体）。
func TestIsGemini3Series(t *testing.T) {
	gemini3 := []string{
		"gemini-3", "gemini-3-flash", "gemini-3.7-flash", "gemini-3.7-flash-high",
		"gemini-3.8-flash", "gemini-3.8-flash-tiered", "gemini-3-pro", "gemini-3.0-pro",
		"models/gemini-3.7-flash", "google/gemini-3.7-flash", "google-gemini-3.7-flash",
		"gemini_3.7_flash", "models/gemini-3-pro",
	}
	for _, id := range gemini3 {
		if !IsGemini3(id) {
			t.Errorf("应识别为 Gemini 3: %s", id)
		}
		if got := ResolveThinkingStyle(id); got != ThinkingStyleLevel {
			t.Errorf("%s 样式 = %v, want LEVEL", id, got)
		}
	}
}

// Gemini 2.5 Flash 系列必须识别为 BUDGET 样式，且不得被误判为 Gemini 3。
func TestIsGemini25FlashSeries(t *testing.T) {
	flash := []string{
		"gemini-2.5-flash", "gemini-2.5-flash-lite", "gemini-2.5-flash-preview",
		"gemini-2.5-flash-latest", "models/gemini-2.5-flash", "google/gemini-2.5-flash",
		"google/gemini-2.5-flash-lite", "gemini-2.5-flash-thinking", "gemini_2.5_flash",
		"gemini-2-5-flash", "gemini_2_5_flash_lite",
	}
	for _, id := range flash {
		if !IsGemini25Flash(id) {
			t.Errorf("应识别为 2.5 Flash: %s", id)
		}
		if IsGemini3(id) {
			t.Errorf("不应同时被判为 Gemini 3: %s", id)
		}
		if got := ResolveThinkingStyle(id); got != ThinkingStyleBudget {
			t.Errorf("%s 样式 = %v, want BUDGET", id, got)
		}
	}
}

// 其它模型必须落到 NONE 样式。
func TestResolveThinkingStyleOtherModels(t *testing.T) {
	others := []string{
		"gemini-1.5-pro", "gemini-1.5-flash", "claude-3-7-sonnet",
		"gpt-4o", "deepseek-reasoner", "unknown-model",
	}
	for _, id := range others {
		if IsGemini3(id) {
			t.Errorf("不应识别为 Gemini 3: %s", id)
		}
		if IsGemini25Flash(id) {
			t.Errorf("不应识别为 2.5 Flash: %s", id)
		}
		if got := ResolveThinkingStyle(id); got != ThinkingStyleNone {
			t.Errorf("%s 样式 = %v, want NONE", id, got)
		}
	}
}

// 预算梯度的四段分界必须与 CMP 完全一致。
func TestBudgetToThinkingLevelGradient(t *testing.T) {
	off := []int{0, -1, -1000}
	low := []int{1, 512, 1024, 2047}
	medium := []int{2048, 4096, 8191}
	high := []int{8192, 16384, 32768}

	for _, b := range off {
		if got := BudgetToThinkingLevel(b); got != "OFF" {
			t.Errorf("budget %d -> %s, want OFF", b, got)
		}
	}
	for _, b := range low {
		if got := BudgetToThinkingLevel(b); got != "LOW" {
			t.Errorf("budget %d -> %s, want LOW", b, got)
		}
	}
	for _, b := range medium {
		if got := BudgetToThinkingLevel(b); got != "MEDIUM" {
			t.Errorf("budget %d -> %s, want MEDIUM", b, got)
		}
	}
	for _, b := range high {
		if got := BudgetToThinkingLevel(b); got != "HIGH" {
			t.Errorf("budget %d -> %s, want HIGH", b, got)
		}
	}
}

// 推理档位归一化必须与 CMP 的合并规则一致（X_HIGH/MAX 归 HIGH，AUTO/ADAPTIVE 归 MEDIUM）。
func TestNormalizeThinkingLevel(t *testing.T) {
	cases := map[ReasoningLevel]string{
		ReasoningLevelOff:      "OFF",
		ReasoningLevelLow:      "LOW",
		ReasoningLevelMedium:   "MEDIUM",
		ReasoningLevelHigh:     "HIGH",
		ReasoningLevelXHigh:    "HIGH",
		ReasoningLevelMax:      "HIGH",
		ReasoningLevelAuto:     "MEDIUM",
		ReasoningLevelAdaptive: "MEDIUM",
	}
	for level, want := range cases {
		if got := NormalizeThinkingLevel(level); got != want {
			t.Errorf("%s -> %s, want %s", level, got, want)
		}
	}
}

// 档位字符串归一化必须覆盖同义词、数字串与未知值兜底。
func TestNormalizeThinkingLevelString(t *testing.T) {
	named := map[string]string{
		"off": "OFF", "none": "OFF", "disabled": "OFF",
		"low": "LOW", "minimal": "LOW",
		"medium": "MEDIUM", "auto": "MEDIUM", "adaptive": "MEDIUM",
		"high": "HIGH", "x_high": "HIGH", "xhigh": "HIGH", "max": "HIGH",
		// 数字串按预算梯度换算
		"0": "OFF", "-1": "OFF", "1024": "LOW", "4096": "MEDIUM", "16384": "HIGH",
		// 未知值兜底
		"unknown_tier": "MEDIUM",
	}
	for raw, want := range named {
		if got := NormalizeThinkingLevelString(raw); got != want {
			t.Errorf("%q -> %s, want %s", raw, got, want)
		}
	}
}

// 预算钳位边界必须是闭区间 [0, 24576]。
func TestClampGeminiThinkingBudget(t *testing.T) {
	cases := []struct{ in, want int }{
		{-50, 0}, {0, 0}, {1024, 1024}, {4096, 4096},
		{24576, 24576}, {30000, 24576}, {65536, 24576},
	}
	for _, c := range cases {
		if got := ClampGeminiThinkingBudget(c.in); got != c.want {
			t.Errorf("clamp(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

// 档位与预算的双向换算必须一致。
func TestLevelBudgetConversions(t *testing.T) {
	levelToBudget := map[ReasoningLevel]int{
		ReasoningLevelOff: 0, ReasoningLevelLow: 1024, ReasoningLevelMedium: 4096,
		ReasoningLevelHigh: 24576, ReasoningLevelMax: 24576,
	}
	for level, want := range levelToBudget {
		if got := ReasoningLevelToBudget(level); got != want {
			t.Errorf("levelToBudget(%s) = %d, want %d", level, got, want)
		}
	}

	stringToBudget := map[string]int{
		"off": 0, "low": 1024, "medium": 4096, "high": 24576,
		"none": 0, "minimal": 1024, "max": 24576,
	}
	for raw, want := range stringToBudget {
		if got := LevelStringToBudget(raw); got != want {
			t.Errorf("levelStringToBudget(%q) = %d, want %d", raw, got, want)
		}
	}
}
