package catalog

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func valOr[T any](v *T, fallback T) T {
	if v == nil {
		return fallback
	}
	return *v
}

func parseFlexibleInt(obj map[string]any, keys ...string) *int {
	if v := parseFlexibleInt64(obj, keys...); v != nil {
		iv := int(*v)
		return &iv
	}
	return nil
}

func parseFlexibleInt64(obj map[string]any, keys ...string) *int64 {
	if v := itemInt64(obj, keys...); v != nil {
		return v
	}
	for _, k := range keys {
		if s, ok := obj[k].(string); ok {
			trimmed := strings.TrimSpace(s)
			if trimmed == "" {
				continue
			}
			if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
				return &parsed
			}
		}
	}
	return nil
}

func parseFlexibleString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		switch v := obj[k].(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		case int64:
			return strconv.FormatInt(v, 10)
		case int:
			return strconv.Itoa(v)
		case json.Number:
			if s := strings.TrimSpace(v.String()); s != "" {
				return s
			}
		}
	}
	return ""
}

func rawStringField(obj map[string]any, key string) string {
	if s, ok := obj[key].(string); ok {
		return s
	}
	return ""
}

// itemReasoningLevel 从对象中解析推理等级（同时兼容字符串与官方目录 0/1/2/3 数字枚举）。
func itemReasoningLevel(obj map[string]any, keys ...string) *string {
	for _, k := range keys {
		raw, exists := obj[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			if parsed := parseReasoningLevel(v); parsed != nil {
				return parsed
			}
		case float64:
			if parsed := parseNumericReasoningLevel(int(v)); parsed != nil {
				return parsed
			}
		case int:
			if parsed := parseNumericReasoningLevel(v); parsed != nil {
				return parsed
			}
		case json.Number:
			if i, err := v.Int64(); err == nil {
				if parsed := parseNumericReasoningLevel(int(i)); parsed != nil {
					return parsed
				}
			}
		}
	}
	return nil
}

func parseNumericReasoningLevel(code int) *string {
	switch code {
	case 0:
		v := "Off"
		return &v
	case 1:
		v := "Low"
		return &v
	case 2:
		v := "Medium"
		return &v
	case 3:
		v := "High"
		return &v
	case 100:
		v := "XHigh"
		return &v
	default:
		return nil
	}
}

// parseReasoningLevel 解析思考推理等级字符串。
func parseReasoningLevel(raw string) *string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "none", "disabled", "0":
		v := "Off"
		return &v
	case "low", "1":
		v := "Low"
		return &v
	case "medium", "mid", "2":
		v := "Medium"
		return &v
	case "high", "3":
		v := "High"
		return &v
	case "xhigh", "x_high", "x-high", "extra_high", "extra-high", "100":
		v := "XHigh"
		return &v
	case "thinking", "dynamic", "adaptive":
		v := "Adaptive"
		return &v
	default:
		return nil
	}
}

// =========================================================================
// 通用 JSON 取值辅助函数（容错优先，类型不符时返回零值）
// =========================================================================

func itemInt(obj map[string]any, keys ...string) *int {
	if v := itemInt64(obj, keys...); v != nil {
		iv := int(*v)
		return &iv
	}
	return nil
}

func itemInt64(obj map[string]any, keys ...string) *int64 {
	for _, k := range keys {
		switch v := obj[k].(type) {
		case float64:
			i := int64(v)
			return &i
		case int64:
			return &v
		case int:
			i := int64(v)
			return &i
		case json.Number:
			if i, err := v.Int64(); err == nil {
				return &i
			}
		}
	}
	return nil
}

func itemFloat(obj map[string]any, keys ...string) *float64 {
	for _, k := range keys {
		switch v := obj[k].(type) {
		case float64:
			return &v
		case json.Number:
			if f, err := v.Float64(); err == nil {
				return &f
			}
		}
	}
	return nil
}

func itemBool(obj map[string]any, keys ...string) *bool {
	if value, ok := model.FirstMapBool(obj, keys...); ok {
		return &value
	}
	return nil
}

// parseStringValues 把任意 JSON 值解析为字符串列表（支持数组与单值）。
func parseStringValues(value any) []string {
	switch v := value.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, e := range v {
			if s, ok := e.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	case []string:
		return v
	case string:
		if strings.TrimSpace(v) != "" {
			return []string{strings.TrimSpace(v)}
		}
	}
	return nil
}

func normalizeOptional(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return model.NormalizeModelID(s)
}

func maxOf(values ...*int64) *int64 {
	var best *int64
	for _, v := range values {
		if v == nil {
			continue
		}
		if best == nil || *v > *best {
			best = v
		}
	}
	return best
}

func catalogTokenLimits(item map[string]any) (maxTokens, contextWindow, inputTokenLimit, outputTokenLimit *int64) {
	maxTokens = itemInt64(item, "maxTokens")
	contextWindow = maxOf(
		itemInt64(item, "maxContextWindow", "max_context_window", "contextWindow", "context_window"),
		maxTokens,
	)
	inputTokenLimit = maxOf(
		itemInt64(item, "maxInputTokens", "max_input_tokens", "inputTokenLimit", "input_token_limit"),
		contextWindow,
		maxTokens,
	)
	outputTokenLimit = itemInt64(item, "outputTokenLimit", "output_token_limit", "maxOutputTokens")
	return maxTokens, contextWindow, inputTokenLimit, outputTokenLimit
}

func distinctStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
