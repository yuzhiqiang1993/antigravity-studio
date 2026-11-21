package store

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

var (
	upperConstantRegex  = regexp.MustCompile(`^[A-Z0-9_]{6,}$`)
	versionTokenRegex   = regexp.MustCompile(`^\d+(?:\.\d+)*$`)
	paramSizeTokenRegex = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)([bkmg])$`)
	pureDigitsRegex     = regexp.MustCompile(`^\d+$`)

	dirtyDisplayKeywordSet = map[string]bool{
		"lite": true, "pro": true, "ultra": true, "nano": true, "mini": true,
		"image": true, "imagen": true, "flash": true,
		"opus": true, "sonnet": true, "haiku": true, "trial": true,
	}

	upperLexiconWords = map[string]string{
		"gpt": "GPT",
		"oss": "OSS",
		"tts": "TTS",
		"llm": "LLM",
		"api": "API",
		"ocr": "OCR",
	}

	displayTrailingBracketRegex = regexp.MustCompile(`(?i)\s*\((?:high|medium|low|minimal|thinking|tiered|adaptive|x-?high|max|auto|default|off|disabled)\)$`)
)

// FormatOfficialDisplayName 纯算法将规范官方模型 ID 格式化为人类可读展示名（零硬编码字典）。
func FormatOfficialDisplayName(canonicalID string) string {
	cleaned := strings.TrimSpace(stripModelWrapperPrefix(canonicalID))
	if cleaned == "" || strings.EqualFold(cleaned, "unknown") {
		return "未知模型"
	}
	if placeholderKeyRegex.MatchString(cleaned) {
		return cleaned
	}

	rawTokens := strings.FieldsFunc(cleaned, func(r rune) bool {
		return r == '-' || r == '_'
	})
	if len(rawTokens) == 0 {
		return cleaned
	}

	// 先合并相邻纯数字词元为点分版本号，如 ["claude","opus","5","5"] -> ["claude","opus","5.5"]
	merged := make([]string, 0, len(rawTokens))
	for i := 0; i < len(rawTokens); i++ {
		tok := rawTokens[i]
		if tok == "" {
			continue
		}
		if pureDigitsRegex.MatchString(tok) && i+1 < len(rawTokens) && pureDigitsRegex.MatchString(rawTokens[i+1]) {
			merged = append(merged, tok+"."+rawTokens[i+1])
			i++
			continue
		}
		merged = append(merged, tok)
	}

	formatted := make([]string, len(merged))
	for i, tok := range merged {
		formatted[i] = formatDisplayToken(tok)
	}

	if len(formatted) == 0 {
		return cleaned
	}
	var out strings.Builder
	out.WriteString(formatted[0])
	for i := 1; i < len(formatted); i++ {
		if i == 1 && formatted[0] == "GPT" && (startsWithDigit(merged[1]) || strings.EqualFold(merged[1], "oss")) {
			out.WriteByte('-')
		} else {
			out.WriteByte(' ')
		}
		out.WriteString(formatted[i])
	}
	return out.String()
}

func formatDisplayToken(tok string) string {
	lower := strings.ToLower(tok)
	if mapped, ok := upperLexiconWords[lower]; ok {
		return mapped
	}
	if m := paramSizeTokenRegex.FindStringSubmatch(lower); len(m) == 3 {
		return m[1] + strings.ToUpper(m[2])
	}
	if versionTokenRegex.MatchString(lower) {
		return lower
	}
	if startsWithDigit(lower) {
		// 如 "4o" 保留尾部字母小写形式
		return lower
	}
	runes := []rune(lower)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func startsWithDigit(s string) bool {
	return len(s) > 0 && s[0] >= '0' && s[0] <= '9'
}

// sanitizeLearnedDisplayName 校验上游展示名合法性：拦截占位符、全大写常量、未格式化 slug、内部词缀及版本/形态错标。
func sanitizeLearnedDisplayName(rawID, canonicalID, rawDisplayName string) (string, bool) {
	cleaned := model.StripDisplayLevelSuffix(strings.TrimSpace(rawDisplayName))
	// 兜底剥除大小写不敏感括号标记，如 "(Tiered)" / "(Minimal)" / "(Reasoning)"
	for {
		trimmed := strings.TrimSpace(displayTrailingBracketRegex.ReplaceAllString(cleaned, ""))
		if trimmed == cleaned {
			break
		}
		cleaned = trimmed
	}
	if cleaned == "" {
		return "", false
	}
	if placeholderKeyRegex.MatchString(cleaned) || upperConstantRegex.MatchString(cleaned) {
		return "", false
	}

	lowerCleaned := strings.ToLower(cleaned)
	lowerCanonical := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(canonicalID)))
	if lowerCleaned == lowerCanonical {
		return "", false
	}
	for _, rawPart := range strings.Split(rawID, ",") {
		part := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(rawPart)))
		if part != "" && lowerCleaned == part {
			return "", false
		}
	}

	// 包含 2 个以上连字符且无空格视为未格式化 slug（如 foo-bar-baz）
	if !strings.Contains(cleaned, " ") && strings.Count(cleaned, "-") >= 2 {
		return "", false
	}

	for _, forbidden := range []string{"byok-", "tab_", "chat_", "checkpointer", "summarizer", "internal_", "variant-", "binding-"} {
		if strings.Contains(lowerCleaned, forbidden) {
			return "", false
		}
	}

	// 版本数字序列一致性防线（防止例如 2.5 被上游误标为 "3.5" 或丢弃版本号变成泛称）
	canonVersions := extractComparisonVersions(lowerCanonical)
	dispVersions := extractComparisonVersions(lowerCleaned)
	if len(canonVersions) > 0 {
		if len(dispVersions) == 0 || !slices.Equal(canonVersions, dispVersions) {
			return "", false
		}
	}

	// 关键形态关键词一致性防线（防止无 lite/pro 的条目被错标为 Lite/Pro）
	canonWordSet := extractLowerWordSet(lowerCanonical)
	dispWordSet := extractLowerWordSet(lowerCleaned)
	for word := range dispWordSet {
		if dirtyDisplayKeywordSet[word] && !canonWordSet[word] {
			return "", false
		}
	}

	return cleaned, true
}

func extractComparisonVersions(s string) []string {
	stripped := contextWindowTagRegex.ReplaceAllString(s, " ")
	tokens := strings.FieldsFunc(stripped, func(r rune) bool {
		return r == '-' || r == '_' || r == ' ' || r == '(' || r == ')' || r == '/'
	})
	var out []string
	for i := 0; i < len(tokens); i++ {
		tok := strings.TrimSpace(tokens[i])
		if tok == "" || paramSizeTokenRegex.MatchString(tok) {
			continue
		}
		if pureDigitsRegex.MatchString(tok) && len(tok) >= 8 {
			// 忽略 YYYYMMDD 样式的日期后缀
			continue
		}
		if pureDigitsRegex.MatchString(tok) && i+1 < len(tokens) && pureDigitsRegex.MatchString(tokens[i+1]) && len(tokens[i+1]) < 8 {
			out = append(out, tok+"."+tokens[i+1])
			i++
			continue
		}
		if versionTokenRegex.MatchString(tok) {
			out = append(out, tok)
			continue
		}
		// 处理如 "4o" 提取主版本 "4"
		if startsWithDigit(tok) {
			num := ""
			for _, r := range tok {
				if (r >= '0' && r <= '9') || r == '.' {
					num += string(r)
				} else {
					break
				}
			}
			if versionTokenRegex.MatchString(num) {
				out = append(out, num)
			}
		}
	}
	return out
}

func extractLowerWordSet(s string) map[string]bool {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	set := make(map[string]bool, len(words))
	for _, w := range words {
		if w != "" {
			set[w] = true
		}
	}
	return set
}
