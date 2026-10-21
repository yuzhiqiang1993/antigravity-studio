package store

import (
	"regexp"
	"strings"
)

var (
	internalResponseSuffixRegex = regexp.MustCompile(`(?i)-(?:control|safety(?:-[a-z0-9]+)*|exp(?:-[a-z0-9]+)*|n)$`)
	reasoningSuffixRegex2       = regexp.MustCompile(`(?i)-(?:extra-low|adaptive|x-high|x_high|xhigh|medium|standard|minimal|thinking|direct|default|auto|high|max|low|off)$`)
	displayLevelSuffixRegex     = regexp.MustCompile(`(?i)\s*(?:\(\s*(?:thinking(?:\s+(?:adaptive|x-high|x_high|medium|auto|custom|default|high|max|low|off))?|adaptive|x-high|x_high|medium|auto|custom|default|high|max|low|off)\s*\)|\s+(?:thinking|adaptive|x-high|x_high|medium|auto|custom|default|high|max|low|off))$`)
	digitVersionPatternRegex    = regexp.MustCompile(`^(?:v)?\d+(?:\.\d+)*$`)
)

// ResolveModelIdentity 将原始模型观测值（ID 与 DisplayName）解析为标准 Canonical ID 与人类友好的正式展示名称。
// 1:1 对齐 CMP ModelIdentityRegistry.kt 与 canonicalDisplayName 规则：
// 1. 消除 MODEL_PLACEHOLDER_M... 内部代号并映射至真实旗舰模型；
// 2. 剥离 provider 命名空间前缀（如 workbuddy-ai/）与内部路由后缀（-n, -exp-a, -thinking, -tiered 等）；
// 3. 将同一模型家族的不同代号变体归一化并聚合并发，生成标题级展示名（如 "Gemini 3.8 Flash", "Claude Opus 4.6"）。
func ResolveModelIdentity(rawModelID, rawDisplayName string) (canonicalID, displayName string) {
	cleanID := strings.TrimSpace(rawModelID)
	cleanID = strings.TrimPrefix(cleanID, "models/")

	// 1. 解析 MODEL_PLACEHOLDER_M 代号
	if strings.HasPrefix(strings.ToUpper(cleanID), "MODEL_PLACEHOLDER_M") || strings.HasPrefix(strings.ToUpper(rawDisplayName), "MODEL_PLACEHOLDER_M") {
		upper := strings.ToUpper(cleanID)
		if strings.Contains(upper, "M50") {
			return "gemini-1.5-flash", "Gemini 1.5 Flash"
		}
		if strings.Contains(upper, "M298") || strings.Contains(upper, "M300") {
			return "gemini-3.7-flash", "Gemini 3.7 Flash"
		}
		if strings.Contains(upper, "M26") || strings.Contains(upper, "M77") {
			return "claude-opus-4-6", "Claude Opus 4.6"
		}
		// Antigravity 2.0 旗舰主力代理模型（M322 等）统一映射至 Gemini 3.8 Flash
		return "gemini-3.8-flash", "Gemini 3.8 Flash"
	}

	// 2. 剥离 provider 命名空间前缀（例如 workbuddy-ai/deepseek-v4.1-flash -> deepseek-v4.1-flash）
	leafID := cleanID
	if slashIdx := strings.LastIndex(cleanID, "/"); slashIdx != -1 {
		leafID = cleanID[slashIdx+1:]
	}

	// 3. 剥离变体后缀得到 canonicalFamilyID
	familyID := leafID
	familyID = strings.TrimSuffix(familyID, "-tiered")
	familyID = internalResponseSuffixRegex.ReplaceAllString(familyID, "")
	familyID = reasoningSuffixRegex2.ReplaceAllString(familyID, "")
	familyID = strings.TrimSuffix(familyID, "-tiered")

	if familyID == "" {
		familyID = leafID
	}

	// 4. 计算标准人类展示名（Canonical Display Name）
	displayName = canonicalDisplayName(familyID, rawDisplayName)
	canonicalID = familyID
	return canonicalID, displayName
}

func canonicalDisplayName(familyID, rawDisplayName string) string {
	rawDisp := strings.TrimSpace(rawDisplayName)
	if rawDisp != "" && !strings.HasPrefix(strings.ToUpper(rawDisp), "MODEL_PLACEHOLDER") {
		// 若不是纯小写横杠 ID 风格（包含空格或大写字母），清理括号后缀
		if strings.Contains(rawDisp, " ") || regexp.MustCompile(`[A-Z]`).MatchString(rawDisp) {
			cleaned := displayLevelSuffixRegex.ReplaceAllString(rawDisp, "")
			cleaned = strings.TrimSpace(cleaned)
			if cleaned != "" {
				return cleaned
			}
		}
	}

	// 从 familyID 生成标准品牌名展示
	cleaned := displayLevelSuffixRegex.ReplaceAllString(familyID, "")
	cleaned = internalResponseSuffixRegex.ReplaceAllString(cleaned, "")
	cleaned = reasoningSuffixRegex2.ReplaceAllString(cleaned, "")

	// 替换数字间的连字符为小数点（例如 4-6 -> 4.6, 3-7 -> 3.7，1:1 对齐 CMP VERSION_HYPHEN_PATTERN）
	cleaned = regexp.MustCompile(`(\d)-(\d)`).ReplaceAllString(cleaned, "$1.$2")

	parts := regexp.MustCompile(`[-_\s]+`).Split(cleaned, -1)
	var formatted []string
	for _, part := range parts {
		if part == "" {
			continue
		}
		lower := strings.ToLower(part)
		switch lower {
		case "gpt":
			formatted = append(formatted, "GPT")
		case "claude":
			formatted = append(formatted, "Claude")
		case "gemini":
			formatted = append(formatted, "Gemini")
		case "grok":
			formatted = append(formatted, "Grok")
		case "deepseek":
			formatted = append(formatted, "DeepSeek")
		case "glm":
			formatted = append(formatted, "GLM")
		case "qwen":
			formatted = append(formatted, "Qwen")
		case "llama":
			formatted = append(formatted, "Llama")
		case "mistral":
			formatted = append(formatted, "Mistral")
		case "sonnet":
			formatted = append(formatted, "Sonnet")
		case "opus":
			formatted = append(formatted, "Opus")
		case "haiku":
			formatted = append(formatted, "Haiku")
		case "flash":
			formatted = append(formatted, "Flash")
		case "pro":
			formatted = append(formatted, "Pro")
		case "argon":
			formatted = append(formatted, "Argon")
		default:
			if digitVersionPatternRegex.MatchString(lower) {
				if strings.HasPrefix(lower, "v") {
					formatted = append(formatted, "V"+lower[1:])
				} else {
					formatted = append(formatted, lower)
				}
			} else {
				formatted = append(formatted, strings.ToUpper(part[:1])+strings.ToLower(part[1:]))
			}
		}
	}

	if len(formatted) == 0 {
		return familyID
	}
	return strings.Join(formatted, " ")
}
