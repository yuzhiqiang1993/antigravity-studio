package session

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// 身份/规则/技能/MCP 等系统注入块整块剔除
	titleIdentityBlockRe       = regexp.MustCompile(`(?is)<(identity|customizations|user_rules|artifacts|skills|mcp_servers)\b[^>]*>[\s\S]*?</(?:identity|customizations|user_rules|artifacts|skills|mcp_servers)>`)
	titleConsecutiveNewlinesRe = regexp.MustCompile(`\n{3,}`)
	titleListMarkerRe          = regexp.MustCompile(`^\s*(?:[0-9]{1,2}\s*[.)、]\s*|[-*•·]\s+|\d+[、]\s*)`)
	titleSpaceRe               = regexp.MustCompile(`\s+`)
	titleCompareStripRe        = regexp.MustCompile(`[\s\p{P}]+`)
	titleWordsRe               = regexp.MustCompile(`\S+`)
	titleClauseTrimRe          = regexp.MustCompile(`[，,、；;：:]+$`)
)

func stripMarkdownNoise(text string) string {
	cleaned := strings.NewReplacer("**", "", "__", "", "`", "", "###", "", "##", "", "#", "").Replace(text)
	cleaned = strings.TrimSpace(cleaned)
	cleaned = strings.TrimPrefix(cleaned, ">")
	return strings.TrimSpace(cleaned)
}

// sanitizeTitleCandidates 校验并过滤模型输出的候选标题：
// 不截断（超限直接丢弃）、跳过重复与已拒绝项、中文必须含汉字，最多 4 条。
func sanitizeTitleCandidates(raw []string, isZh bool, currentTitle string, rejected []string) []string {
	seen := make(map[string]bool, len(rejected)+1)
	if key := normalizeTitleForComparison(currentTitle); key != "" {
		seen[key] = true
	}
	for _, item := range rejected {
		if key := normalizeTitleForComparison(item); key != "" {
			seen[key] = true
		}
	}

	out := make([]string, 0, targetTitleCandidates)
	for _, item := range raw {
		title := strings.TrimSpace(SanitizeUTF8(item))
		if title == "" || strings.ContainsAny(title, "\n\r") {
			continue
		}
		title = strings.TrimSpace(titleListMarkerRe.ReplaceAllString(title, ""))
		title = stripMarkdownNoise(title)
		title = strings.Trim(title, "\"'`“”‘’《》 ")
		title = strings.Trim(title, "。．.!！?？,，;；:： ")
		if title == "" || strings.HasPrefix(title, "<") || isTrivialPrompt(title) {
			continue
		}
		if !isWithinTitleLimit(title, isZh) {
			continue
		}
		if isZh && !containsHan(title) {
			continue
		}
		if !isZh && !containsLatinLetter(title) {
			continue
		}
		key := normalizeTitleForComparison(title)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, title)
		if len(out) >= targetTitleCandidates {
			break
		}
	}
	return out
}

// isWithinTitleLimit 中文按码点、英文按空白分词计数。
func isWithinTitleLimit(text string, isZh bool) bool {
	if isZh {
		return utf8.RuneCountInString(text) <= maxTitleRunesZh
	}
	return len(titleWordsRe.FindAllString(text, -1)) <= maxTitleWordsEn
}

func containsHan(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func containsLatinLetter(text string) bool {
	for _, r := range text {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

// formatTitleCandidate 清洗单条标题并按长度规则收敛。
func formatTitleCandidate(raw string, isZh bool) string {
	title := strings.TrimSpace(SanitizeUTF8(raw))
	if title == "" {
		return ""
	}
	title = titleListMarkerRe.ReplaceAllString(title, "")
	title = stripMarkdownNoise(title)
	title = strings.Trim(title, "\"'`“”‘’《》 ")
	title = titleSpaceRe.ReplaceAllString(title, " ")

	// 只保留第一句，避免模型附带解释
	if idx := strings.IndexAny(title, "。！？!?"); idx > 0 {
		title = strings.TrimSpace(title[:idx])
	}
	title = strings.Trim(title, "。．.!！?？,，;；:： ")
	title = titleClauseTrimRe.ReplaceAllString(title, "")
	if title == "" {
		return ""
	}

	if isZh {
		return trimTitleByRunes(title, maxTitleRunesZh)
	}
	return trimTitleByWords(title, maxTitleWordsEn)
}

// trimTitleByRunes 中文超长时优先在分句标点处收尾，保证语义完整。
func trimTitleByRunes(title string, maxRunes int) string {
	runes := []rune(title)
	if len(runes) <= maxRunes {
		return title
	}
	head := runes[:maxRunes+1]
	cut := -1
	for index, ch := range head {
		if ch == '，' || ch == ',' || ch == '；' || ch == ';' || ch == '：' || ch == ':' {
			cut = index
		}
	}
	if cut >= 8 {
		return strings.TrimSpace(string(runes[:cut]))
	}
	return strings.TrimSpace(string(runes[:maxRunes]))
}

// trimTitleByWords 英文按单词边界收尾。
func trimTitleByWords(title string, maxWords int) string {
	matches := titleWordsRe.FindAllStringIndex(title, -1)
	if len(matches) <= maxWords {
		return title
	}
	return strings.TrimSpace(title[:matches[maxWords-1][1]])
}

// normalizeTitleForComparison 忽略大小写、空白与标点差异后比较。
func normalizeTitleForComparison(text string) string {
	return titleCompareStripRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(text)), "")
}
