package session

import (
	"context"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 会话标题上下文提取。
//
// 标题准不准，决定于喂给模型的上下文。
// 只取"第一句用户输入"是不够的——用户常常先熟悉项目、后调整目标，
// 所以这里按时间收集诉求，近期的给更大预算，工程/文件/提交只作为辅助参考。

const (
	titleContextRecentBudget  = 4000
	titleContextEarlierBudget = 1500
	titleContextRefsBudget    = 350
	titleContextTotalBudget   = 6000
	maxTitleInputs            = 256
	maxTitleSummaries         = 10
	maxTitleFiles             = 20
)

// TitleContextOptions 上下文提取入参（路径均为绝对路径，缺省即跳过）。
type TitleContextOptions struct {
	Ctx                context.Context
	TranscriptPath     string
	TranscriptFullPath string
	TaskPath           string
	PlanPath           string
	WalkthroughPath    string
	CLIHistoryPath     string
	SessionID          string
	WorkspaceName      string
	CurrentTitle       string
	IsZh               bool
}

var (
	titleCodeBlockRegex = regexp.MustCompile("(?s)```.*?```")
	titleHTMLTagRegex   = regexp.MustCompile(`<[^>]+>`)
	titleClauseRegex    = regexp.MustCompile(`[。！？!?；;\n]+`)
	titleIntentRegex    = regexp.MustCompile(`(?i)(实现|修复|排查|重构|优化|新增|支持|设计|接入|迁移|升级|分析|补全|替换|调整|删除|fix|add|implement|refactor|optimi[sz]e|debug|investigate|design|migrate)`)
	titleCodeFileRegex  = regexp.MustCompile(`([A-Za-z0-9_./-]+\.(?:kt|kts|java|go|ts|tsx|js|jsx|py|rs|swift|m|mm|c|cc|cpp|h|hpp|cs|rb|php|sql|json|yaml|yml|toml|gradle|xml|html|css|scss|sh))`)
	titleGitCommitRegex = regexp.MustCompile(`(?i)git\s+commit\s+-m\s+["']([^"']{3,200})["']`)
	titleWhitespaceRe   = regexp.MustCompile(`[ \t]+`)
	// 宿主会把环境信息、设置变更等注入用户消息，这些块必须整块剔除，
	// 否则会被误当成用户诉求（例如 "The current local time is: ..."）。
	titleMetadataBlockRe = regexp.MustCompile(`(?is)<(ADDITIONAL_METADATA|USER_SETTINGS_CHANGE|SYSTEM_MESSAGE|ADDITIONAL_CONTEXT|ENVIRONMENT|CONTEXT)[^>]*>[\s\S]*?</(?:ADDITIONAL_METADATA|USER_SETTINGS_CHANGE|SYSTEM_MESSAGE|ADDITIONAL_CONTEXT|ENVIRONMENT|CONTEXT)>`)
	titleUserRequestRe   = regexp.MustCompile(`(?is)<USER_REQUEST>([\s\S]*?)</USER_REQUEST>`)
	// 用户消息常以斜杠命令开头（/boost、/teamwork-preview），对标题无信息量
	titleSlashCommandRe = regexp.MustCompile(`^\s*/[A-Za-z][A-Za-z0-9_-]*\s*`)
	titleStepIndexRe    = regexp.MustCompile(`"step_index"\s*:\s*(\d+)`)
)

// ExtractTitleContext 收集用于生成标题的会话上下文；没有可用用户诉求时返回空串。
func ExtractTitleContext(opts TitleContextOptions) string {
	userInputs := make([]string, 0, 16)
	assistantSummaries := make([]string, 0, maxTitleSummaries)
	touchedFiles := make([]string, 0, maxTitleFiles)
	seenFiles := make(map[string]bool)
	var latestGitCommit string

	addUserInput := func(content string) {
		cleaned := normalizeUserInput(content)
		if utf8.RuneCountInString(cleaned) < 3 || isTrivialPrompt(cleaned) {
			return
		}
		// 重复请求只保留最后一次出现的位置，保持最新时序
		for i, existing := range userInputs {
			if existing == cleaned {
				userInputs = append(userInputs[:i], userInputs[i+1:]...)
				break
			}
		}
		userInputs = append(userInputs, cleaned)
		if len(userInputs) > maxTitleInputs {
			userInputs = userInputs[1:]
		}
	}

	addAssistantSummary := func(content string) {
		sanitized := sanitizeAssistantText(content)
		if sanitized == "" {
			return
		}
		if len(assistantSummaries) >= maxTitleSummaries {
			assistantSummaries = assistantSummaries[1:]
		}
		assistantSummaries = append(assistantSummaries, sanitized)
	}

	addTouchedFile := func(raw string) {
		name := strings.Trim(strings.TrimSpace(raw), "\"'` ")
		if name == "" || seenFiles[name] || len(touchedFiles) >= maxTitleFiles {
			return
		}
		if strings.HasSuffix(name, ".log") || strings.HasSuffix(name, ".jsonl") || name == "transcript.json" {
			return
		}
		seenFiles[name] = true
		touchedFiles = append(touchedFiles, fileNameOf(name))
	}

	// 0. 规划 / 成果 / 任务文档的标题只作为辅助资料
	var docTitle string
	for _, path := range []string{opts.PlanPath, opts.WalkthroughPath, opts.TaskPath} {
		if docTitle = firstMarkdownTitle(path); docTitle != "" {
			break
		}
	}

	// 1. 遍历 transcript，同时收集诉求、助手结论、涉及文件与提交信息
	var truncatedSteps []truncatedStep
	if opts.TranscriptPath != "" {
		readTranscriptForTitle(opts.Ctx, opts.TranscriptPath, addUserInput, addAssistantSummary, addTouchedFile, func(commit string) {
			if commit != "" {
				latestGitCommit = commit
				addAssistantSummary("Git提交: " + commit)
			}
		}, &truncatedSteps)
	}
	if opts.Ctx != nil && opts.Ctx.Err() != nil {
		return ""
	}

	if !restoreTruncatedInputs(opts, truncatedSteps, addUserInput) {
		return ""
	}

	// 2. CLI 历史同样是用户来源
	if len(userInputs) == 0 && opts.CLIHistoryPath != "" {
		readCLIHistoryForTitle(opts.Ctx, opts.CLIHistoryPath, opts.SessionID, addUserInput)
	}
	if opts.Ctx != nil && opts.Ctx.Err() != nil {
		return ""
	}

	return formatTitleContext(opts, userInputs, assistantSummaries, touchedFiles, latestGitCommit, docTitle)
}

// restoreTruncatedInputs 用 transcript_full 补全被截断的输入，缺失的步骤沿用原文。
func restoreTruncatedInputs(opts TitleContextOptions, steps []truncatedStep, add func(string)) bool {
	if len(steps) == 0 {
		return true
	}
	wanted := make(map[string]bool, len(steps))
	for _, step := range steps {
		wanted[step.Index] = true
	}
	full := readFullUserInputs(opts.Ctx, opts.TranscriptFullPath, wanted)
	if opts.Ctx != nil && opts.Ctx.Err() != nil {
		return false
	}
	for _, step := range steps {
		content, ok := full[step.Index]
		if !ok {
			content = step.Content
		}
		add(content)
	}
	return true
}

func formatTitleContext(opts TitleContextOptions, userInputs, assistantSummaries, touchedFiles []string, latestGitCommit, docTitle string) string {
	// 工程名、助手回复、文件都不能独立构成用户任务
	if len(userInputs) == 0 && strings.TrimSpace(docTitle) == "" {
		return ""
	}

	var builder strings.Builder
	if len(userInputs) > 0 {
		recent := selectRequests(userInputs, titleContextRecentBudget)
		earlier := selectRequests(userInputs[:len(userInputs)-len(recent)], titleContextEarlierBudget)
		if opts.IsZh {
			builder.WriteString("【用户诉求脉络】：\n")
			if len(earlier) > 0 {
				builder.WriteString("【较早背景】：\n")
				builder.WriteString(strings.Join(earlier, "\n---\n"))
				builder.WriteString("\n")
			}
			builder.WriteString("【近期用户请求（由早到晚，最后一条最新）】：\n")
		} else {
			builder.WriteString("[User Request Context]:\n")
			if len(earlier) > 0 {
				builder.WriteString("[Earlier Background]:\n")
				builder.WriteString(strings.Join(earlier, "\n---\n"))
				builder.WriteString("\n")
			}
			builder.WriteString("[Recent User Requests (oldest to newest)]:\n")
		}
		builder.WriteString(strings.Join(recent, "\n---\n"))
	}

	var references strings.Builder
	if strings.TrimSpace(opts.WorkspaceName) != "" {
		if opts.IsZh {
			references.WriteString("【所属工程/模块】：" + opts.WorkspaceName + "\n\n")
		} else {
			references.WriteString("[Project/Module]: " + opts.WorkspaceName + "\n\n")
		}
	}
	if len(touchedFiles) > 0 {
		list := strings.Join(touchedFiles[:min(len(touchedFiles), 5)], ", ")
		if opts.IsZh {
			references.WriteString("【涉及核心文件】：" + list + "\n\n")
		} else {
			references.WriteString("[Key Files Involved]: " + list + "\n\n")
		}
	}
	if latestGitCommit != "" {
		if opts.IsZh {
			references.WriteString("【核心代码提交】：" + latestGitCommit + "\n\n")
		} else {
			references.WriteString("[Core Git Commit]: " + latestGitCommit + "\n\n")
		}
	}
	if docTitle != "" {
		if opts.IsZh {
			references.WriteString("【相关文档标题】：" + docTitle + "\n\n")
		} else {
			references.WriteString("[Related Document Title]: " + docTitle + "\n\n")
		}
	}

	if references.Len() > 0 || len(assistantSummaries) > 0 {
		if opts.IsZh {
			builder.WriteString("\n\n【辅助参考】：\n")
		} else {
			builder.WriteString("\n\n[Supporting Context]:\n")
		}
		start := max(len(assistantSummaries)-2, 0)
		var excerpts []string
		for _, summary := range assistantSummaries[start:] {
			excerpts = append(excerpts, TruncateRunes(summary, 120))
		}
		if len(excerpts) > 0 {
			if opts.IsZh {
				references.WriteString("【助手回复摘录】：\n")
			} else {
				references.WriteString("[Assistant Excerpts]:\n")
			}
			references.WriteString(strings.Join(excerpts, "\n"))
		}
		builder.WriteString(TruncateRunes(references.String(), titleContextRefsBudget))
	}

	return TruncateRunes(builder.String(), titleContextTotalBudget)
}

// normalizeUserInput 只保留用户真正说的话：优先取 <USER_REQUEST> 块，
// 再剔除宿主注入的元数据块，最后去掉代码块与噪声行。
func normalizeUserInput(content string) string {
	cleaned := content
	if matches := titleUserRequestRe.FindAllStringSubmatch(cleaned, -1); len(matches) > 0 {
		var parts []string
		for _, match := range matches {
			if len(match) > 1 {
				parts = append(parts, match[1])
			}
		}
		cleaned = strings.Join(parts, "\n")
	}
	cleaned = titleMetadataBlockRe.ReplaceAllString(cleaned, " ")
	cleaned = titleSlashCommandRe.ReplaceAllString(cleaned, "")
	cleaned = titleCodeBlockRegex.ReplaceAllString(cleaned, "\n")
	cleaned = titleHTMLTagRegex.ReplaceAllString(cleaned, " ")
	var lines []string
	for _, raw := range strings.Split(cleaned, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "The following is"),
			strings.HasPrefix(line, "Created At:"),
			strings.HasPrefix(line, "Completed At:"),
			strings.HasPrefix(line, "The current local time is:"),
			strings.HasPrefix(line, "The user changed setting"),
			strings.HasPrefix(line, "The user has added"),
			strings.HasPrefix(line, "The user has removed"):
			continue
		}
		lines = append(lines, line)
	}
	return titleWhitespaceRe.ReplaceAllString(strings.Join(lines, "\n"), " ")
}

// sanitizeAssistantText 清洗助手回复，过滤日志噪音，只保留有信息量的段落。
func sanitizeAssistantText(content string) string {
	cleaned := titleCodeBlockRegex.ReplaceAllString(content, "")
	cleaned = titleHTMLTagRegex.ReplaceAllString(cleaned, "")
	var lines []string
	for _, raw := range strings.Split(cleaned, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "Created At:"),
			strings.HasPrefix(line, "Completed At:"),
			strings.HasPrefix(line, "Task:"),
			strings.HasPrefix(line, "Log:"),
			strings.HasPrefix(line, "The command exited with code"):
			continue
		}
		lines = append(lines, line)
	}
	joined := strings.TrimSpace(strings.Join(lines, "\n"))
	length := utf8.RuneCountInString(joined)
	if length < 30 {
		return ""
	}
	if length > 800 {
		return TruncateRunes(joined, 500)
	}
	return joined
}

// selectRequests 按预算从最新往回挑选诉求。
func selectRequests(inputs []string, budget int) []string {
	selected := make([]string, 0, 4)
	remaining := budget
	for i := len(inputs) - 1; i >= 0; i-- {
		if remaining < 100 && len(selected) > 0 {
			break
		}
		excerpt := summarizeRequest(inputs[i], remaining)
		selected = append(selected, excerpt)
		remaining -= utf8.RuneCountInString(excerpt) + 5
		if remaining <= 0 {
			break
		}
	}
	// 反转为由早到晚
	for i, j := 0, len(selected)-1; i < j; i, j = i+1, j-1 {
		selected[i], selected[j] = selected[j], selected[i]
	}
	return selected
}

// summarizeRequest 超长诉求按句子挑选，优先保留带明确动作意图的分句。
func summarizeRequest(input string, budget int) string {
	if utf8.RuneCountInString(input) <= budget {
		return input
	}
	clauses := titleClauseRegex.Split(input, -1)
	type clause struct {
		index int
		text  string
	}
	var candidates []clause
	for index, raw := range clauses {
		text := strings.TrimSpace(raw)
		if text != "" {
			candidates = append(candidates, clause{index: index, text: text})
		}
	}
	// 带意图动词的分句优先
	sort.SliceStable(candidates, func(i, j int) bool {
		leftIntent := titleIntentRegex.MatchString(candidates[i].text)
		rightIntent := titleIntentRegex.MatchString(candidates[j].text)
		if leftIntent != rightIntent {
			return leftIntent
		}
		return candidates[i].index < candidates[j].index
	})

	remaining := budget
	chosen := make(map[int]string)
	for _, candidate := range candidates {
		length := utf8.RuneCountInString(candidate.text)
		if length <= remaining {
			chosen[candidate.index] = candidate.text
			remaining -= length + 1
		}
	}
	if len(chosen) == 0 {
		return TruncateRunes(input, budget)
	}
	indices := make([]int, 0, len(chosen))
	for index := range chosen {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	parts := make([]string, 0, len(indices))
	for _, index := range indices {
		parts = append(parts, chosen[index])
	}
	return strings.Join(parts, "\n")
}

func isTrivialPrompt(text string) bool {
	return model.IsTrivialPrompt(text)
}

func fileNameOf(path string) string {
	cleaned := strings.Trim(path, "\"'` ")
	if base := filepath.Base(cleaned); base != "" && base != "." {
		return base
	}
	return cleaned
}
