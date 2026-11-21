package session

import (
	"strings"
	"unicode/utf8"
)

// LocalSemanticRefine 本地启发式兜底（云端不可用时）。
//
// 始终返回 4 个语义自然、完整、高质量的候选标题：
// 1. 优先提取用户诉求，剥离助词并规范化谓词（如“仔细熟悉整体项目”规范为“熟悉整体项目”）；
// 2. 将长句按分句拆分挑取独立语义单元；
// 3. 针对核心主题进行工程语义派生（架构分析、功能实现、流程梳理、调试验证）；
// 4. 不足 4 个时由通用工程任务候选补足，确保候选数量恒为 4，绝不返回单一片段或干瘪词组。
func LocalSemanticRefine(contextText string) []string {
	requests := extractRequestLines(contextText)
	if len(requests) == 0 {
		return []string{
			"新工程开发会话",
			"代码架构设计与讨论",
			"业务功能实现",
			"工程调试与测试",
		}
	}

	seen := make(map[string]bool)
	candidates := make([]string, 0, targetTitleCandidates)
	appendCandidate := func(raw string) {
		if len(candidates) >= targetTitleCandidates {
			return
		}
		title := formatTitleCandidate(stripRequestFiller(raw), true)
		if title == "" {
			return
		}
		key := normalizeTitleForComparison(title)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		candidates = append(candidates, title)
	}

	// 1. 最近的几条诉求本身就可以作为候选
	for i := len(requests) - 1; i >= 0 && len(candidates) < targetTitleCandidates; i-- {
		appendCandidate(requests[i])
	}

	// 2. 不够时把最近一条按分句拆开，挑语义完整的子句
	if len(candidates) < targetTitleCandidates {
		latest := requests[len(requests)-1]
		for _, clause := range titleLocalClauseRe.Split(latest, -1) {
			if len(candidates) >= targetTitleCandidates {
				break
			}
			if utf8.RuneCountInString(strings.TrimSpace(clause)) >= 6 {
				appendCandidate(clause)
			}
		}
	}

	// 3. 不足 4 个时，基于提取出的主题短语进行语义衍生扩展
	if len(candidates) > 0 && len(candidates) < targetTitleCandidates {
		base := candidates[0]
		for _, variant := range deriveSemanticVariants(base) {
			appendCandidate(variant)
			if len(candidates) >= targetTitleCandidates {
				break
			}
		}
	}

	// 4. 若仍不足 4 个，使用通用高频工程任务候选补足
	fallbackDefaults := []string{
		"工程代码架构梳理",
		"业务功能开发与实现",
		"系统流程排查与测试",
		"新工程开发与设计",
	}
	for _, fb := range fallbackDefaults {
		if len(candidates) >= targetTitleCandidates {
			break
		}
		appendCandidate(fb)
	}

	return candidates
}

// extractRequestLines 从上下文里取出用户诉求行（跳过分节标题与分隔线）。
func extractRequestLines(contextText string) []string {
	cleaned := contextText
	// 【辅助参考】里是工程名、文件、提交与助手摘录，不能当成用户诉求
	for _, marker := range []string{"【辅助参考】", "[Supporting Context]"} {
		if idx := strings.Index(cleaned, marker); idx >= 0 {
			cleaned = cleaned[:idx]
		}
	}
	cleaned = titleHTMLTagRegex.ReplaceAllString(cleaned, " ")
	var lines []string
	for _, raw := range strings.Split(cleaned, "\n") {
		line := strings.TrimSpace(titleSpaceRe.ReplaceAllString(raw, " "))
		if line == "" || line == "---" {
			continue
		}
		if strings.HasPrefix(line, "【") || strings.HasPrefix(line, "[") {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// stripMarkdownNoise 去掉模型或用户输入里的 Markdown 装饰。
func stripMarkdownNoise(text string) string {
	cleaned := strings.NewReplacer("**", "", "__", "", "`", "", "###", "", "##", "", "#", "").Replace(text)
	cleaned = strings.TrimSpace(cleaned)
	cleaned = strings.TrimPrefix(cleaned, ">")
	return strings.TrimSpace(cleaned)
}

// stripRequestFiller 去掉口语化的开场白，同时规范化动词动作，避免将关键动作误当语气助词全部剥离。
func stripRequestFiller(text string) string {
	trimmed := strings.TrimSpace(text)

	// 1. 动词前缀规范化（保留动作本身，去除副词/修饰助词）
	normalizePrefixes := []struct {
		prefix string
		keep   string
	}{
		{"仔细分析一下", "分析"},
		{"仔细分析下", "分析"},
		{"仔细分析", "分析"},
		{"仔细熟悉一下", "熟悉"},
		{"仔细熟悉下", "熟悉"},
		{"仔细熟悉", "熟悉"},
		{"仔细排查一下", "排查"},
		{"仔细排查下", "排查"},
		{"仔细排查", "排查"},
		{"仔细检查一下", "检查"},
		{"仔细检查下", "检查"},
		{"仔细检查", "检查"},
		{"仔细看下", "查看"},
		{"仔细看一下", "查看"},
		{"帮我看下", "查看"},
		{"帮我看一下", "查看"},
		{"请帮我排查", "排查"},
		{"请帮我分析", "分析"},
		{"请帮我优化", "优化"},
		{"请帮我实现", "实现"},
		{"请帮我修复", "修复"},
		{"分析一下", "分析"},
		{"梳理一下", "梳理"},
		{"调研一下", "调研"},
		{"排查一下", "排查"},
	}
	for _, np := range normalizePrefixes {
		if rest, ok := strings.CutPrefix(trimmed, np.prefix); ok {
			return np.keep + strings.TrimSpace(rest)
		}
	}

	// 2. 纯礼貌/客套词前缀剥离
	purePrefixes := []string{
		"我们来讨论一个关于", "我们来讨论一下", "我们来看一下", "我们来看下",
		"帮我", "请帮我", "麻烦帮我", "麻烦", "请", "我想", "我需要",
		"希望能够", "希望能", "希望", "能够", "看看",
	}
	for _, prefix := range purePrefixes {
		if rest, ok := strings.CutPrefix(trimmed, prefix); ok {
			trimmed = strings.TrimSpace(rest)
			break
		}
	}
	return trimmed
}

var commonActionPrefixes = []string{
	"熟悉并梳理", "熟悉", "分析", "梳理", "排查", "优化", "重构",
	"实现", "设计", "调试", "接入", "迁移", "修复", "检查", "查看", "调研", "开发",
}

// extractCoreTopic 提取短语核心对象（剥离动词前缀，保留核心实体名词）。
func extractCoreTopic(text string) string {
	cleaned := strings.TrimSpace(text)
	for _, p := range commonActionPrefixes {
		if rest, ok := strings.CutPrefix(cleaned, p); ok {
			topic := strings.TrimSpace(rest)
			if utf8.RuneCountInString(topic) >= 2 {
				return topic
			}
		}
	}
	return cleaned
}

// deriveSemanticVariants 针对主题生成 4 个左右语义饱满的工程短句变体。
func deriveSemanticVariants(base string) []string {
	topic := extractCoreTopic(base)
	if topic == "" {
		return nil
	}
	if containsHan(topic) {
		return []string{
			"熟悉并梳理" + topic,
			topic + "代码架构分析",
			topic + "核心逻辑梳理",
			topic + "功能设计与实现",
			topic + "工程调试与测试",
			topic + "问题排查与优化",
		}
	}
	return []string{
		"Analyze " + topic + " architecture",
		"Review and refactor " + topic,
		"Implement " + topic + " features",
		"Debug and test " + topic,
	}
}
