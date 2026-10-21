package model

import (
	"regexp"
	"strconv"
	"strings"
)

// 模型思考能力样式识别与 Gemini 思考参数换算。
//
// 1:1 对齐 Kotlin `core/model/.../domain/model/ModelThinkingCapabilityRegistry.kt`
// 的生产消费面（resolveThinkingStyle / clampBudget / 六个换算函数）。
//
// CMP 的 registerOverride / clearOverrides 只被单测调用、无生产消费者，
// 能力表本身也只有三个固定画像，因此这里不引入可变注册表（YAGNI）。

// ThinkingStyle 模型思考参数配置样式（1:1 对齐 Kotlin ThinkingStyle）。
type ThinkingStyle string

const (
	// ThinkingStyleBudget 数值预算型（如 Gemini 2.5 Flash 系列，使用 thinkingBudget）。
	ThinkingStyleBudget ThinkingStyle = "budget"
	// ThinkingStyleLevel 档位分类型（如 Gemini 3 系列，使用 thinkingLevel）。
	ThinkingStyleLevel ThinkingStyle = "level"
	// ThinkingStyleNone 不支持思考配置的模型。
	ThinkingStyleNone ThinkingStyle = "none"
)

// Gemini 2.5 Flash 系列的思考预算边界（1:1 对齐 GEMINI_25_FLASH_MIN/MAX_BUDGET）。
const (
	GeminiMinThinkingBudget = 0
	GeminiMaxThinkingBudget = 24576
)

// gemini3Pattern Gemini 3 系列判定正则（1:1 对齐 Kotlin isGemini3 的 Regex）。
var gemini3Pattern = regexp.MustCompile(`^(?:.*[/._-])?gemini[-_]?3(?:\D.*)?$`)

// ResolveThinkingStyle 判定模型使用的思考配置样式
// （1:1 对齐 Kotlin ModelThinkingCapabilityRegistry.resolveThinkingStyle）。
func ResolveThinkingStyle(modelID string) ThinkingStyle {
	switch {
	case IsGemini3(modelID):
		return ThinkingStyleLevel
	case IsGemini25Flash(modelID):
		return ThinkingStyleBudget
	default:
		return ThinkingStyleNone
	}
}

// IsGemini3 判定是否属于 Gemini 3 系列（1:1 对齐 Kotlin isGemini3）。
//
// 覆盖 gemini-3 / gemini-3-flash / gemini-3.7-flash / gemini-3-pro /
// models/gemini-3.7-flash / google/gemini-3.7-flash / gemini_3.7_flash 等形态。
func IsGemini3(modelID string) bool {
	return gemini3Pattern.MatchString(thinkingModelKey(modelID))
}

// IsGemini25Flash 判定是否属于 Gemini 2.5 Flash 系列（支持 thinkingBudget）
// （1:1 对齐 Kotlin isGemini25Flash）。
//
// 覆盖 gemini-2.5-flash / gemini-2.5-flash-lite / gemini_2.5_flash /
// gemini-2-5-flash / gemini_2_5_flash_lite 等形态。
func IsGemini25Flash(modelID string) bool {
	normalized := thinkingModelKey(modelID)
	return strings.Contains(normalized, "2.5-flash") || strings.Contains(normalized, "2-5-flash")
}

// ClampGeminiThinkingBudget 对预算型模型的思考预算做安全钳位
// （1:1 对齐 Kotlin clampBudget：越界时收敛回 [0, 24576]）。
func ClampGeminiThinkingBudget(budget int) int {
	if budget < GeminiMinThinkingBudget {
		return GeminiMinThinkingBudget
	}
	if budget > GeminiMaxThinkingBudget {
		return GeminiMaxThinkingBudget
	}
	return budget
}

// BudgetToThinkingLevel 把数值预算梯度换算为合法的思考档位字符串
// （1:1 对齐 Kotlin budgetToThinkingLevel）。
//
// budget <= 0 -> OFF；< 2048 -> LOW；< 8192 -> MEDIUM；其余 -> HIGH。
func BudgetToThinkingLevel(budget int) string {
	switch {
	case budget <= 0:
		return "OFF"
	case budget < 2048:
		return "LOW"
	case budget < 8192:
		return "MEDIUM"
	default:
		return "HIGH"
	}
}

// NormalizeThinkingLevel 把推理档位规整为合法的思考档位字符串
// （1:1 对齐 Kotlin normalizeThinkingLevel）。
func NormalizeThinkingLevel(level ReasoningLevel) string {
	switch level {
	case ReasoningLevelOff:
		return "OFF"
	case ReasoningLevelLow:
		return "LOW"
	case ReasoningLevelMedium:
		return "MEDIUM"
	case ReasoningLevelHigh, ReasoningLevelXHigh, ReasoningLevelMax:
		return "HIGH"
	case ReasoningLevelAuto, ReasoningLevelAdaptive:
		return "MEDIUM"
	}
	return "MEDIUM"
}

// NormalizeThinkingLevelString 把原始字符串规整为合法的思考档位字符串
// （1:1 对齐 Kotlin normalizeThinkingLevelString）。
//
// 数字串按预算梯度换算；未知值按关键词包含关系兜底，最终回落 MEDIUM。
func NormalizeThinkingLevelString(rawLevel string) string {
	trimmed := strings.TrimSpace(rawLevel)
	if budget, err := strconv.Atoi(trimmed); err == nil {
		return BudgetToThinkingLevel(budget)
	}
	normalized := strings.ReplaceAll(strings.ToLower(trimmed), "-", "_")
	switch normalized {
	case "off", "none", "disabled":
		return "OFF"
	case "low", "minimal":
		return "LOW"
	case "medium", "auto", "adaptive":
		return "MEDIUM"
	case "high", "x_high", "xhigh", "max":
		return "HIGH"
	}
	switch {
	case strings.Contains(normalized, "low"):
		return "LOW"
	case strings.Contains(normalized, "off"):
		return "OFF"
	case strings.Contains(normalized, "high"):
		return "HIGH"
	default:
		return "MEDIUM"
	}
}

// ReasoningLevelToBudget 把推理档位换算为思考预算
// （1:1 对齐 Kotlin levelToBudget）。
func ReasoningLevelToBudget(level ReasoningLevel) int {
	switch level {
	case ReasoningLevelOff:
		return 0
	case ReasoningLevelLow:
		return 1024
	case ReasoningLevelMedium:
		return 4096
	case ReasoningLevelHigh, ReasoningLevelXHigh, ReasoningLevelMax:
		return GeminiMaxThinkingBudget
	case ReasoningLevelAuto, ReasoningLevelAdaptive:
		return 4096
	}
	return 4096
}

// LevelStringToBudget 把档位字符串换算为思考预算
// （1:1 对齐 Kotlin levelStringToBudget）。
func LevelStringToBudget(rawLevel string) int {
	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(rawLevel)), "-", "_")
	switch normalized {
	case "off", "none", "disabled":
		return 0
	case "low", "minimal":
		return 1024
	case "medium":
		return 4096
	case "high", "x_high", "xhigh", "max":
		return GeminiMaxThinkingBudget
	}
	if budget, err := strconv.Atoi(strings.TrimSpace(rawLevel)); err == nil {
		return ClampGeminiThinkingBudget(budget)
	}
	return 4096
}

// thinkingModelKey 归一化模型键（1:1 对齐 Kotlin normalizeKey + normalizeModelId）：
// 去空白、转小写、剥离 models/ 前缀，取最后一段路径，最后统一下划线为横杠。
func thinkingModelKey(modelID string) string {
	normalized := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(modelID)), "models/")
	if idx := strings.LastIndex(normalized, "/"); idx >= 0 {
		normalized = normalized[idx+1:]
	}
	return strings.ReplaceAll(normalized, "_", "-")
}
