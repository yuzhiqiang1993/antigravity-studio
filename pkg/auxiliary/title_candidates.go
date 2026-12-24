package auxiliary

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const titleContextTotalBudget = 6000

var (
	// 身份/规则/技能/MCP 等系统注入块整块剔除
	titleIdentityBlockRe       = regexp.MustCompile(`(?is)<(identity|customizations|user_rules|artifacts|skills|mcp_servers)\b[^>]*>[\s\S]*?</(?:identity|customizations|user_rules|artifacts|skills|mcp_servers)>`)
	titleCodeBlockRegex        = regexp.MustCompile("(?s)```.*?```")
	titleConsecutiveNewlinesRe = regexp.MustCompile(`\n{3,}`)
	titleListMarkerRe          = regexp.MustCompile(`^\s*(?:[0-9]{1,2}\s*[.)、]\s*|[-*•·]\s+|\d+[、]\s*)`)
	titleCompareStripRe        = regexp.MustCompile(`[\s\p{P}]+`)
	titleWordsRe               = regexp.MustCompile(`\S+`)
	titleGenericShallowRe      = regexp.MustCompile(`(?i)^(?:(?:优化|重构|修复|调整|更新|改进|完善|升级|查看|分析|处理|解决)(?:一下)?(?:项目|代码|页面|界面|样式|布局|功能|问题|bug|issue|仓库\s*issue|体验|细节|逻辑)|(?:project|code|ui|page|codebase)\s+(?:optimization|refactor|update|improvements?|fixes?)|(?:check|view|review)\s+(?:repo\s+)?issues?)$`)
	markdownNoiseStripper      = strings.NewReplacer("**", "", "__", "", "`", "", "###", "", "##", "", "#", "")
)

func isTrivialPrompt(text string) bool {
	return model.IsTrivialPrompt(text)
}

func stripMarkdownNoise(text string) string {
	cleaned := markdownNoiseStripper.Replace(text)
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
	fallbackShallow := make([]string, 0, targetTitleCandidates)
	for _, item := range raw {
		title := strings.TrimSpace(strings.ToValidUTF8(item, ""))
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
		if titleGenericShallowRe.MatchString(title) {
			fallbackShallow = append(fallbackShallow, title)
			continue
		}
		out = append(out, title)
		if len(out) >= targetTitleCandidates {
			break
		}
	}
	if len(out) == 0 && len(fallbackShallow) > 0 {
		return fallbackShallow[:min(len(fallbackShallow), targetTitleCandidates)]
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

// normalizeTitleForComparison 忽略大小写、空白与标点差异后比较。
func normalizeTitleForComparison(text string) string {
	return titleCompareStripRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(text)), "")
}
