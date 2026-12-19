package catalog

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func valOr[T bool | int | int64](v *T, fallback T) T {
	if v == nil {
		return fallback
	}
	return *v
}

func parseFlexibleInt(obj jsonwire.Object, keys ...string) *int {
	if v := parseFlexibleInt64(obj, keys...); v != nil {
		iv := int(*v)
		return &iv
	}
	return nil
}

func parseFlexibleInt64(obj jsonwire.Object, keys ...string) *int64 {
	if v := itemInt64(obj, keys...); v != nil {
		return v
	}
	for _, k := range keys {
		if s, ok := obj.String(k); ok {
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

func parseFlexibleString(obj jsonwire.Object, keys ...string) string {
	for _, k := range keys {
		if text := strings.TrimSpace(obj.Text(k)); text != "" {
			return text
		}
		if number, ok := obj.Float(k); ok {
			return strconv.FormatFloat(number, 'f', -1, 64)
		}
	}
	return ""
}

// itemReasoningLevel 从对象中解析推理等级（同时兼容字符串与官方目录 0/1/2/3 数字枚举）。
func itemReasoningLevel(obj jsonwire.Object, keys ...string) *string {
	for _, k := range keys {
		if text, ok := obj.String(k); ok {
			if level := parseReasoningLevel(text); level != nil {
				return level
			}
		} else if n, ok := obj.Float(k); ok {
			if level := parseNumericReasoningLevel(int(n)); level != nil {
				return level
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

func itemInt(obj jsonwire.Object, keys ...string) *int {
	if v := itemInt64(obj, keys...); v != nil {
		iv := int(*v)
		return &iv
	}
	return nil
}

func itemInt64(obj jsonwire.Object, keys ...string) *int64 {
	if n, ok := obj.Float(keys...); ok {
		return new(int64(n))
	}
	return nil
}

func itemFloat(obj jsonwire.Object, keys ...string) *float64 {
	if n, ok := obj.Float(keys...); ok {
		return &n
	}
	return nil
}

func parseStringValues(value json.RawMessage) []string {
	if text, ok := jsonwire.String(value); ok && strings.TrimSpace(text) != "" {
		return []string{strings.TrimSpace(text)}
	}
	items := jsonwire.Array(value)
	if items == nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := jsonwire.String(item); ok && strings.TrimSpace(text) != "" {
			out = append(out, strings.TrimSpace(text))
		}
	}
	return out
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

func catalogTokenLimits(item jsonwire.Object) (maxTokens, contextWindow, inputTokenLimit, outputTokenLimit *int64) {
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
