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
// 标题准不准，取决于喂给模型的会话证据是否完整且保序：
// - 保留最初开启任务的用户诉求（首条/前两条），避免长会话滚窗丢掉主线；
// - 过滤纯过程确认/提交推送/孤立数字选择，避免收尾杂音挤占诉求预算；
// - 保留真实的修改文件频次、Git 提交记录、任务步骤与助手结论，为"按你建议修复"类代词诉求提供实体锚点。

const (
	titleContextOpeningBudget = 900
	titleContextRecentBudget  = 3000
	titleContextEarlierBudget = 800
	titleContextRefsBudget    = 1100
	titleContextTotalBudget   = 6000
	maxTitleInputs            = 256
	maxTitleSummaries         = 12
	maxTitleFiles             = 24
	maxTitleCommits           = 8
	maxTitleStepHighlights    = 10
	maxTitleFocusHighlights   = 6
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

type titleExtractedSignals struct {
	userInputs         []string
	assistantSummaries []string
	editedFiles        map[string]int
	readFiles          []string
	gitCommits         []string
	stepTitles         []string
	focusLabels        []string
	docTitle           string
}

var (
	titleCodeBlockRegex = regexp.MustCompile("(?s)```.*?```")
	titleHTMLTagRegex   = regexp.MustCompile(`<[^>]+>`)
	titleClauseRegex    = regexp.MustCompile(`[。！？!?；;\n]+`)
	titleIntentRegex    = regexp.MustCompile(`(?i)(实现|修复|排查|重构|优化|新增|支持|设计|接入|迁移|升级|分析|补全|替换|调整|删除|巡检|整理|fix|add|implement|refactor|optimi[sz]e|debug|investigate|design|migrate|audit)`)
	titleCodeFileRegex  = regexp.MustCompile(`([A-Za-z0-9_./-]+\.(?:kt|kts|java|go|ts|tsx|js|jsx|py|rs|swift|m|mm|c|cc|cpp|h|hpp|cs|rb|php|sql|json|yaml|yml|toml|gradle|xml|html|css|scss|sh))`)
	titleGitCommitRegex = regexp.MustCompile(`(?i)\bgit(?:\s+-C\s+\S+)?\s+commit(?:\s+[^;&|\n]{0,80})?\s+-m\s+(?:"([^"\n]{3,200})"|'([^'\n]{3,200})')`)
	titleWhitespaceRe   = regexp.MustCompile(`[ \t]+`)
	// 宿主会把环境信息、设置变更等注入用户消息，这些块必须整块剔除，
	// 否则会被误当成用户诉求（例如 "The current local time is: ..."）。
	titleMetadataBlockRe = regexp.MustCompile(`(?is)<(ADDITIONAL_METADATA|USER_SETTINGS_CHANGE|SYSTEM_MESSAGE|ADDITIONAL_CONTEXT|ENVIRONMENT|CONTEXT)[^>]*>[\s\S]*?</(?:ADDITIONAL_METADATA|USER_SETTINGS_CHANGE|SYSTEM_MESSAGE|ADDITIONAL_CONTEXT|ENVIRONMENT|CONTEXT)>`)
	titleUserRequestRe   = regexp.MustCompile(`(?is)<USER_REQUEST>([\s\S]*?)</USER_REQUEST>`)
	// 用户消息常以斜杠命令开头（/boost、/git-commit-helper），避免误删文件路径片段
	titleSlashCommandRe = regexp.MustCompile(`(?m)^\s*/[A-Za-z][A-Za-z0-9_-]*\s*`)
	titleStepIndexRe    = regexp.MustCompile(`"step_index"\s*:\s*(\d+)`)
	// 仅保留明显空泛、不含主题信息的纯过程回复（数字选择、提交/推送指令、按建议执行等）
	titleProceduralChatterRe = regexp.MustCompile(`(?i)^(?:[1-9]\d?|0|[a-d]|(?:嗯|恩|好|好的|很好|行|可以|收到|确认|没问题|同意|继续|开始|开始吧|全上|先|直接|麻烦|帮我|请)?[\s,，。！!]*?(?:提交(?:并|和|然后)?(?:推送|push)?|推送|push(?:\s*代码)?|commit|拉取(?:一下)?最新(?:的)?代码|git\s*(?:pull|push|commit)|回复(?:一下|吧)?|合并(?:并回复)?|看下发布进度|确认[，,]?开始发布|代码都提交(?:并|并且)?推送了对吧|先提交[，,]?然后回复(?:一下)?吧|按照(?:你的)?建议(?:来|开始)?(?:修复|执行|做|实现|改)(?:吧)?|提交这(?:部分|些)的?改动|提交当前代码更改|提交并\s*push|好多了[，,.。]?\s*提交吧|很好[，,.。]?\s*提交这(?:部分|些)的?改动)[\s,，。！!?？吧了呀啊~～]*)$`)
)

// ExtractTitleContext 收集用于生成标题的会话上下文；没有可用用户诉求时返回空串。
func ExtractTitleContext(opts TitleContextOptions) string {
	signals := newTitleExtractedSignals()
	collector := newTranscriptTitleCollector(signals)

	for _, path := range []string{opts.PlanPath, opts.WalkthroughPath, opts.TaskPath} {
		if signals.docTitle = firstMarkdownTitle(path); signals.docTitle != "" {
			break
		}
	}

	if opts.TranscriptPath != "" {
		readTranscriptForTitle(opts.Ctx, opts.TranscriptPath, collector)
	}
	if opts.Ctx != nil && opts.Ctx.Err() != nil {
		return ""
	}
	if !applyOrderedUserTurns(opts, collector.userTurns, signals.addUserInput) {
		return ""
	}
	if len(signals.userInputs) == 0 && opts.CLIHistoryPath != "" {
		readCLIHistoryForTitle(opts.Ctx, opts.CLIHistoryPath, opts.SessionID, signals.addUserInput)
	}
	if opts.Ctx != nil && opts.Ctx.Err() != nil {
		return ""
	}
	return formatTitleContext(opts, signals)
}

func newTitleExtractedSignals() *titleExtractedSignals {
	return &titleExtractedSignals{
		userInputs:         make([]string, 0, 16),
		assistantSummaries: make([]string, 0, maxTitleSummaries),
		editedFiles:        make(map[string]int),
		readFiles:          make([]string, 0, maxTitleFiles),
		gitCommits:         make([]string, 0, maxTitleCommits),
		stepTitles:         make([]string, 0, maxTitleStepHighlights),
		focusLabels:        make([]string, 0, maxTitleFocusHighlights),
	}
}

func (s *titleExtractedSignals) addUserInput(content string) {
	cleaned := normalizeUserInput(content)
	if utf8.RuneCountInString(cleaned) < 3 || isTrivialOrProceduralPrompt(cleaned) {
		return
	}
	// 仅合并连续重复（如定时巡检周期重复触发），保留历史首次任务出现位置避免时序倒错
	if len(s.userInputs) > 0 && s.userInputs[len(s.userInputs)-1] == cleaned {
		return
	}
	s.userInputs = append(s.userInputs, cleaned)
	if len(s.userInputs) > maxTitleInputs {
		// 保留首条开场诉求，淘汰第二条起的最旧中间项
		s.userInputs = append(s.userInputs[:1], s.userInputs[2:]...)
	}
}

func newTranscriptTitleCollector(signals *titleExtractedSignals) *transcriptTitleCollector {
	seenReadFiles := make(map[string]bool)
	seenCommits := make(map[string]bool)
	seenSteps := make(map[string]bool)
	seenFocus := make(map[string]bool)

	appendUniqueCapped := func(dst *[]string, seen map[string]bool, limit int, item string) {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			return
		}
		seen[item] = true
		if len(*dst) >= limit {
			*dst = (*dst)[1:]
		}
		*dst = append(*dst, item)
	}

	return &transcriptTitleCollector{
		assistantSummary: func(content string) {
			sanitized := sanitizeAssistantText(content)
			if sanitized == "" {
				return
			}
			if len(signals.assistantSummaries) >= maxTitleSummaries {
				signals.assistantSummaries = signals.assistantSummaries[1:]
			}
			signals.assistantSummaries = append(signals.assistantSummaries, sanitized)
		},
		editedFile: func(raw string) {
			if name := cleanTitleFileName(raw); name != "" {
				signals.editedFiles[name]++
			}
		},
		readFile: func(raw string) {
			name := cleanTitleFileName(raw)
			if name == "" || seenReadFiles[name] || len(signals.readFiles) >= maxTitleFiles {
				return
			}
			seenReadFiles[name] = true
			signals.readFiles = append(signals.readFiles, name)
		},
		gitCommit: func(commit string) {
			appendUniqueCapped(&signals.gitCommits, seenCommits, maxTitleCommits, commit)
		},
		stepTitle: func(title string) {
			appendUniqueCapped(&signals.stepTitles, seenSteps, maxTitleStepHighlights, title)
		},
		focusLabel: func(focus string) {
			appendUniqueCapped(&signals.focusLabels, seenFocus, maxTitleFocusHighlights, focus)
		},
	}
}

// applyOrderedUserTurns 原地补全被截断的用户输入后再按原始时间顺序加入，防止旧截断消息跳到末尾。
func applyOrderedUserTurns(opts TitleContextOptions, turns []transcriptUserTurn, add func(string)) bool {
	if len(turns) == 0 {
		return true
	}
	wanted := make(map[string]bool)
	for _, turn := range turns {
		if turn.truncated && turn.stepIndex != "" {
			wanted[turn.stepIndex] = true
		}
	}
	var full map[string]string
	if len(wanted) > 0 {
		full = readFullUserInputs(opts.Ctx, opts.TranscriptFullPath, wanted)
		if opts.Ctx != nil && opts.Ctx.Err() != nil {
			return false
		}
	}
	for _, turn := range turns {
		content := turn.content
		if turn.truncated && turn.stepIndex != "" {
			if restored, ok := full[turn.stepIndex]; ok {
				content = restored
			}
		}
		add(content)
	}
	return true
}

func formatTitleContext(opts TitleContextOptions, signals *titleExtractedSignals) string {
	// 工程名、助手回复、文件都不能独立构成用户任务
	if len(signals.userInputs) == 0 && strings.TrimSpace(signals.docTitle) == "" && len(signals.gitCommits) == 0 {
		return ""
	}

	var builder strings.Builder
	if len(signals.userInputs) > 0 {
		writeUserRequestSections(&builder, signals.userInputs, opts.IsZh)
	}

	refs := formatTitleReferences(opts, signals)
	if refs != "" {
		if builder.Len() > 0 {
			builder.WriteString("\n\n")
		}
		if opts.IsZh {
			builder.WriteString("【辅助证据（仅用于明确实体、范围与已完成交付，不可覆盖用户诉求）】：\n")
		} else {
			builder.WriteString("[Supporting Evidence (clarifies entities/deliverables; never overrides user intent)]:\n")
		}
		builder.WriteString(TruncateRunes(refs, titleContextRefsBudget))
	}

	return TruncateRunes(builder.String(), titleContextTotalBudget)
}

func writeUserRequestSections(builder *strings.Builder, userInputs []string, isZh bool) {
	// 对多轮长会话：始终保底保留最初开场诉求（最多 2 条），再从末尾按预算回溯近期诉求，避免长会话丢失主线。
	openingEnd := 0
	var opening []string
	if len(userInputs) >= 4 {
		opening, openingEnd = selectOpeningRequests(userInputs, titleContextOpeningBudget)
	}
	tailPool := userInputs[openingEnd:]
	recent := selectRequests(tailPool, titleContextRecentBudget)
	middleEnd := len(tailPool) - len(recent)
	var earlier []string
	if middleEnd > 0 {
		earlier = selectRequests(tailPool[:middleEnd], titleContextEarlierBudget)
	}

	if isZh {
		builder.WriteString("【用户诉求脉络】：\n")
		if len(opening) > 0 {
			builder.WriteString("【初始核心诉求（会话开端）】：\n")
			builder.WriteString(strings.Join(opening, "\n---\n"))
			builder.WriteString("\n")
		}
		if len(earlier) > 0 {
			builder.WriteString("【中间推进背景】：\n")
			builder.WriteString(strings.Join(earlier, "\n---\n"))
			builder.WriteString("\n")
		}
		builder.WriteString("【近期用户请求（由早到晚，最后一条最新）】：\n")
	} else {
		builder.WriteString("[User Request Timeline]:\n")
		if len(opening) > 0 {
			builder.WriteString("[Initial Request (Session Start)]:\n")
			builder.WriteString(strings.Join(opening, "\n---\n"))
			builder.WriteString("\n")
		}
		if len(earlier) > 0 {
			builder.WriteString("[Intermediate Context]:\n")
			builder.WriteString(strings.Join(earlier, "\n---\n"))
			builder.WriteString("\n")
		}
		builder.WriteString("[Recent User Requests (oldest to newest)]:\n")
	}
	builder.WriteString(strings.Join(recent, "\n---\n"))
}

func formatTitleReferences(opts TitleContextOptions, signals *titleExtractedSignals) string {
	var ref strings.Builder
	writeLine := func(zhLabel, enLabel, value string) {
		if strings.TrimSpace(value) == "" {
			return
		}
		if opts.IsZh {
			ref.WriteString("【" + zhLabel + "】：" + value + "\n")
		} else {
			ref.WriteString("[" + enLabel + "]: " + value + "\n")
		}
	}
	writeLine("所属工程/模块", "Project/Module", strings.TrimSpace(opts.WorkspaceName))
	if len(signals.gitCommits) > 0 {
		writeLine("会话内核心提交", "Git Commits", strings.Join(signals.gitCommits, "；"))
	}
	if files := rankTitleFiles(signals.editedFiles, signals.readFiles, 8); len(files) > 0 {
		writeLine("主要改动文件", "Key Modified Files", strings.Join(files, ", "))
	}
	if len(signals.stepTitles) > 0 {
		writeLine("关键任务阶段", "Task Milestones", strings.Join(signals.stepTitles, " → "))
	} else if len(signals.focusLabels) > 0 {
		writeLine("主要执行聚焦", "Execution Focus", strings.Join(signals.focusLabels, "；"))
	}
	writeLine("相关文档标题", "Related Document", signals.docTitle)

	if len(signals.assistantSummaries) > 0 {
		excerpts := selectAssistantExcerpts(signals.assistantSummaries)
		if len(excerpts) > 0 {
			if opts.IsZh {
				ref.WriteString("【助手关键结论摘录】：\n")
			} else {
				ref.WriteString("[Key Assistant Conclusions]:\n")
			}
			ref.WriteString(strings.Join(excerpts, "\n"))
		}
	}
	return strings.TrimSpace(ref.String())
}

func selectOpeningRequests(inputs []string, budget int) ([]string, int) {
	maxOpening := min(2, len(inputs)-2)
	if maxOpening <= 0 {
		return nil, 0
	}
	out := make([]string, 0, maxOpening)
	remaining := budget
	consumed := 0
	for i := 0; i < maxOpening && remaining >= 120; i++ {
		excerpt := summarizeRequest(inputs[i], remaining)
		out = append(out, excerpt)
		remaining -= utf8.RuneCountInString(excerpt) + 5
		consumed = i + 1
	}
	return out, consumed
}

func selectAssistantExcerpts(summaries []string) []string {
	if len(summaries) == 0 {
		return nil
	}
	indices := []int{0}
	if last := len(summaries) - 1; last > 0 {
		if last >= 2 {
			indices = append(indices, last-1)
		}
		indices = append(indices, last)
	}
	out := make([]string, 0, len(indices))
	seen := make(map[string]bool, len(indices))
	for _, idx := range indices {
		excerpt := TruncateRunes(summaries[idx], 140)
		if excerpt == "" || seen[excerpt] {
			continue
		}
		seen[excerpt] = true
		out = append(out, excerpt)
	}
	return out
}

func rankTitleFiles(edited map[string]int, read []string, limit int) []string {
	if len(edited) > 0 {
		type entry struct {
			name  string
			count int
		}
		ranked := make([]entry, 0, len(edited))
		for name, count := range edited {
			ranked = append(ranked, entry{name: name, count: count})
		}
		sort.Slice(ranked, func(i, j int) bool {
			if ranked[i].count != ranked[j].count {
				return ranked[i].count > ranked[j].count
			}
			return ranked[i].name < ranked[j].name
		})
		out := make([]string, 0, min(len(ranked), limit))
		for _, item := range ranked {
			out = append(out, item.name)
			if len(out) >= limit {
				break
			}
		}
		return out
	}
	if len(read) > limit {
		return read[:limit]
	}
	return read
}

func cleanTitleFileName(raw string) string {
	name := strings.Trim(strings.TrimSpace(raw), "\"'` ")
	if name == "" {
		return ""
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".log") || strings.HasSuffix(lower, ".jsonl") ||
		strings.HasSuffix(lower, "transcript.json") || strings.Contains(lower, ".system_generated") {
		return ""
	}
	return fileNameOf(name)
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

func isTrivialOrProceduralPrompt(text string) bool {
	if isTrivialPrompt(text) {
		return true
	}
	return titleProceduralChatterRe.MatchString(strings.TrimSpace(text))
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
