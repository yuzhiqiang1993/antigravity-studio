package auxiliary

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	// PromptOptimizeStyleConcise 极简清晰风格。
	PromptOptimizeStyleConcise = model.PromptOptimizeStyleConcise

	promptOptimizeAttemptMaxWindow = 10 * time.Second
	promptOptimizeMaxAccountsTry   = 1
)

// PromptOptimizeAttempt 是一次真实提示词优化请求的结果（复用共享辅助文本生成观测模型）。
type PromptOptimizeAttempt = AuxiliaryTextAttempt

// PromptOptimizeRequest 提示词增强优化入参。
type PromptOptimizeRequest struct {
	Text               string `json:"text"`
	Style              string `json:"style,omitempty"`
	ModelID            string `json:"model_id"`
	ConversationID     string `json:"conversation_id,omitempty"`
	Language           string `json:"language,omitempty"`
	CustomPrompt       string `json:"custom_prompt,omitempty"`
	ContextText        string `json:"context_text,omitempty"`
	AuxiliaryExecution `json:"-"`
	// OnAttempt 在每次生成尝试结束时同步调用，包含失败、取消、超时和内容解析错误。
	// 请求构造失败和输入校验失败不回调；回调应快速返回。
	OnAttempt func(PromptOptimizeAttempt) `json:"-"`
}

// PromptOptimizeResult 提示词增强优化输出。
type PromptOptimizeResult struct {
	OptimizedText string `json:"optimized_text"`
	Style         string `json:"style"`
	ModelID       string `json:"model_id"`
	DurationMs    int64  `json:"duration_ms"`
}

// ToModel 转换为共享领域模型结果。
func (r *PromptOptimizeResult) ToModel() *model.PromptOptimizeResult {
	if r == nil {
		return nil
	}
	return &model.PromptOptimizeResult{
		OptimizedText: r.OptimizedText,
		Style:         r.Style,
		ModelID:       r.ModelID,
		DurationMs:    r.DurationMs,
	}
}

// NormalizePromptOptimizeStyle 规范化风格参数，缺省或未知风格回落到 concise。
func NormalizePromptOptimizeStyle(style string) string {
	return model.NormalizeComposerHUDConfig(model.ComposerHUDConfig{OptimizeStyle: style}).OptimizeStyle
}

var promptOptimizeAuxiliarySpec = AuxiliaryTextSpec{
	Purpose:           "prompt_optimize",
	Temperature:       0.2,
	MaxOutputTokens:   promptOptimizeMaxOutputTokens,
	Timeout:           model.PromptOptimizeTimeout,
	ActionZh:          "提示词优化",
	ActionEn:          "Prompt optimization",
	MissingModelZh:    "请先选择提示词优化模型",
	MissingModelEn:    "Select a prompt optimization model first",
	SwitchModelHintZh: "请更换提示词优化模型配置后重试",
	SwitchModelHintEn: "please switch the optimization model and retry",
}

// OptimizePrompt 只使用指定模型优化提示词；官方模型失败时可在其他账号重试同一 ID。
func OptimizePrompt(ctx context.Context, req PromptOptimizeRequest) (*PromptOptimizeResult, error) {
	ctx, err := beginAuxiliaryCall(ctx, req.Language, promptOptimizeAuxiliarySpec)
	if err != nil {
		return nil, err
	}
	rawText := strings.TrimSpace(req.Text)
	if rawText == "" {
		return nil, errors.New(model.LocalizedText(req.Language, "待优化的提示词不能为空", "Prompt to optimize cannot be empty"))
	}
	if utf8.RuneCountInString(rawText) > model.PromptOptimizeMaxRunes || len(rawText) > model.PromptOptimizeMaxBytes {
		return nil, errors.New(model.LocalizedText(req.Language,
			"待优化的提示词过长（上限 24000 字符 / 32KB），请精简后重试",
			"Prompt is too long to optimize (limit: 24,000 chars / 32KB); shorten it and retry"))
	}

	modelID := strings.TrimSpace(req.ModelID)
	style := NormalizePromptOptimizeStyle(req.Style)
	isZh := resolveOptimizeLanguage(req.Language, rawText)
	hasChips := promptChipTokenRe.MatchString(rawText)
	customPrompt := strings.TrimSpace(req.CustomPrompt)
	contextText := strings.TrimSpace(req.ContextText)
	tags := selectOptimizePromptTags(rawText, contextText, customPrompt)

	auxReq := AuxiliaryTextRequest{
		ModelID:                 modelID,
		SystemPrompt:            buildPromptOptimizeSystemPrompt(isZh, hasChips, tags, contextText != "", customPrompt != ""),
		UserInput:               buildOptimizeUserPayload(rawText, contextText, customPrompt, tags),
		ConversationID:          req.ConversationID,
		Language:                req.Language,
		MaxOutputTokensOverride: computeOptimizeMaxOutputTokens(rawText),
		AuxiliaryExecution:      req.AuxiliaryExecution,
		OnAttempt:               req.OnAttempt,
	}

	finishOptimized := func(rawOutput string) string {
		cleaned := cleanOptimizedPromptForDraft(rawOutput, rawText, tags)
		if cleaned == "" || !hasChips {
			return cleaned
		}
		return reconcilePromptChipTokens(rawText, cleaned)
	}

	optimized, durationMs, err := executeAuxiliaryText(
		ctx,
		auxReq,
		promptOptimizeAuxiliarySpec,
		func(respBytes []byte) (string, error) {
			cleaned := finishOptimized(extractOptimizeResponseText(respBytes))
			if cleaned == "" {
				return "", fmt.Errorf("%s", model.LocalizedText(req.Language, "未能从模型响应中解析出有效优化提示词", "Failed to parse an optimized prompt from model response"))
			}
			return cleaned, nil
		},
		func(raw []byte) (string, error) {
			content := extractChatCompletionContent(raw)
			if content == "" {
				return "", fmt.Errorf("%s", model.LocalizedText(req.Language, "本地代理响应中没有可用优化内容", "Local proxy response has no usable optimization content"))
			}
			cleaned := finishOptimized(content)
			if cleaned == "" {
				return "", fmt.Errorf("%s", model.LocalizedText(req.Language, "未能从本地代理响应中解析出有效优化提示词", "Failed to parse an optimized prompt from local proxy response"))
			}
			return cleaned, nil
		},
	)
	if err != nil {
		return nil, err
	}
	return &PromptOptimizeResult{
		OptimizedText: optimized,
		Style:         style,
		ModelID:       modelID,
		DurationMs:    durationMs,
	}, nil
}

func optimizeAttemptContext(parent context.Context, hasMore bool) (context.Context, context.CancelFunc) {
	if !hasMore {
		return parent, func() {}
	}
	if deadline, ok := parent.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= promptOptimizeAttemptMaxWindow+500*time.Millisecond {
			return parent, func() {}
		}
	}
	return context.WithTimeout(parent, promptOptimizeAttemptMaxWindow)
}

var (
	promptChipTokenRe            = regexp.MustCompile(`\[\[CHIP_(\d+)(?::([^\]\r\n]*))?\]\]`)
	promptChipLooseRe            = regexp.MustCompile("`?\\[\\[\\s*CHIP_(\\d+)(?:\\s*[:：][^\\]`\\r\\n]*)?\\s*\\]\\]`?|\\[CHIP_(\\d+)(?:\\s*[:：][^\\]`\\r\\n]*)?\\]")
	optimizeChipBacktickRe       = regexp.MustCompile("`(\\[\\[CHIP_\\d+(?::[^\\]`\\r\\n]*)?\\]\\])`")
	optimizeThinkBlockRe         = regexp.MustCompile(`(?is)<(?:think|thought)\b[^>]*>.*?</(?:think|thought)>`)
	optimizeUnclosedThinkBlockRe = regexp.MustCompile(`(?is)^\s*<(?:think|thought)\b[^>]*>[\s\S]*$`)
	optimizeRefusalOnlyRe        = regexp.MustCompile(`(?i)^(?:i\s+(?:cannot|can't|am\s+unable)\s+.*|sorry,?\s+i\s+(?:cannot|can't)\b.*|抱歉[，,]?\s*我无法.*|作为\s*AI.*)$`)
)

// CleanOptimizedPrompt 清洗模型返回的优化结果（剥离 AI 开场白、思考块、外层围栏与多余包裹引号）。
func CleanOptimizedPrompt(raw string) string {
	return cleanOptimizedPromptForDraft(raw, "", optimizePromptTags{rawTag: "RAW_PROMPT"})
}

func cleanOptimizedPromptForDraft(raw, originalDraft string, tags optimizePromptTags) string {
	text := strings.TrimSpace(strings.ToValidUTF8(raw, ""))
	if text == "" {
		return ""
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	wrappers := defaultOptimizeWrappers
	if tags.rawTag != "" && tags.rawTag != "RAW_PROMPT" ||
		(tags.contextTag != "" && tags.contextTag != "OPTIMIZE_CONTEXT") ||
		(tags.prefTag != "" && tags.prefTag != "USER_STYLE_PREFERENCES") {
		wrappers = newOptimizeWrappers(tags)
	}
	draftWasFenced := isSingleFencedBlock(strings.TrimSpace(strings.ReplaceAll(originalDraft, "\r\n", "\n")))
	text = stripOptimizeWrapperTags(text, wrappers)
	text = optimizeChipBacktickRe.ReplaceAllString(text, "$1")

	for pass := 0; pass < 3; pass++ {
		prev := text
		text = stripOptimizeWrapperTags(text, wrappers)
		text = stripOptimizePreamble(text)
		if !draftWasFenced {
			text = unwrapOuterMarkdownFence(text)
		}
		text = unwrapMatchingQuotes(text)
		text = strings.TrimSpace(text)
		if text == prev {
			break
		}
	}
	if text == "" || (!strings.Contains(text, "\n") && optimizeRefusalOnlyRe.MatchString(text)) {
		return ""
	}
	return text
}

func isSingleFencedBlock(text string) bool {
	if text == "" {
		return false
	}
	return unwrapOuterMarkdownFence(text) != text
}

var defaultOptimizeWrappers = newOptimizeWrappers(optimizePromptTags{
	rawTag:     "RAW_PROMPT",
	contextTag: "OPTIMIZE_CONTEXT",
	prefTag:    "USER_STYLE_PREFERENCES",
})

func newOptimizeWrappers(tags optimizePromptTags) *strings.Replacer {
	rawTag := firstNonEmptyTag(tags.rawTag, "RAW_PROMPT")
	ctxTag := firstNonEmptyTag(tags.contextTag, "OPTIMIZE_CONTEXT")
	prefTag := firstNonEmptyTag(tags.prefTag, "USER_STYLE_PREFERENCES")
	return strings.NewReplacer(
		"<"+rawTag+">", "", "</"+rawTag+">", "",
		"<"+ctxTag+">", "", "</"+ctxTag+">", "",
		"<"+prefTag+">", "", "</"+prefTag+">", "",
		"<OPTIMIZED_PROMPT>", "", "</OPTIMIZED_PROMPT>", "",
		"<optimized_prompt>", "", "</optimized_prompt>", "",
	)
}

func stripOptimizeWrapperTags(text string, wrappers *strings.Replacer) string {
	if !strings.Contains(text, "<") {
		return strings.TrimSpace(text)
	}
	cleaned := optimizeThinkBlockRe.ReplaceAllString(text, "")
	cleaned = optimizeUnclosedThinkBlockRe.ReplaceAllString(cleaned, "")
	return strings.TrimSpace(wrappers.Replace(cleaned))
}

func resolveOptimizeLanguage(lang, text string) bool {
	plain := strings.TrimSpace(promptChipTokenRe.ReplaceAllString(text, " "))
	if containsHan(plain) {
		return true
	}
	if containsLatinLetter(plain) {
		return false
	}
	trimmed := strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(trimmed, "en") {
		return false
	}
	if strings.HasPrefix(trimmed, "zh") {
		return true
	}
	return false
}

func computeOptimizeMaxOutputTokens(rawText string) int {
	budget := utf8.RuneCountInString(rawText)*3 + 512
	if budget < 1024 {
		return 1024
	}
	return min(budget, promptOptimizeMaxOutputTokens)
}

var optimizePreambleRe = regexp.MustCompile(`(?i)^\s*(?:好的[，,。！!\s]*)?(?:以下|下面)?(?:是|为)?(?:您)?(?:优化|润色|改写)(?:后|完成)的?(?:纯)?(?:提示词|结果|内容)?(?:如下|正文)?\s*[:：]\s*|^\s*(?:好的[，,。！!\s]*)?(?:以下|下面)?(?:是|为)?(?:您)?(?:优化|润色|改写)(?:后|完成)?的?(?:纯)?(?:提示词|结果|内容)(?:如下|正文)?\s*[:：]\s*|^\s*(?:sure[,.!\s]+|certainly[,.!\s]+)?(?:here\s+is\s+(?:the\s+)?|here's\s+(?:the\s+)?)?(?:optimized|improved|rewritten|polished|enhanced)(?:\s+(?:prompt|version|result))?\s*[:：]\s*|^\s*prompt\s*[:：]\s*`)

func stripOptimizePreamble(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		return text
	}
	first := strings.TrimSpace(lines[0])
	if loc := optimizePreambleRe.FindStringIndex(first); loc != nil && loc[0] == 0 {
		restFirst := strings.TrimSpace(first[loc[1]:])
		if restFirst != "" {
			lines[0] = restFirst
			return strings.TrimSpace(strings.Join(lines, "\n"))
		}
		if len(lines) > 1 {
			return strings.TrimSpace(strings.Join(lines[1:], "\n"))
		}
	}
	return text
}

func unwrapOuterMarkdownFence(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) < 2 {
		return text
	}
	first := strings.TrimSpace(lines[0])
	last := strings.TrimSpace(lines[len(lines)-1])

	openTicks := countLeadingBackticks(first)
	if openTicks < 3 || !isClosingBacktickFence(last, openTicks) {
		return text
	}
	// 仅当整个回复由单一外层围栏包裹时才解包，防止误删正文中间合法的代码示例
	for i := 1; i < len(lines)-1; i++ {
		if isClosingBacktickFence(strings.TrimSpace(lines[i]), openTicks) {
			return text
		}
	}
	return strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n"))
}

func countLeadingBackticks(line string) int {
	count := 0
	for count < len(line) && line[count] == '`' {
		count++
	}
	return count
}

func isClosingBacktickFence(line string, minTicks int) bool {
	if len(line) < minTicks {
		return false
	}
	for i := 0; i < len(line); i++ {
		if line[i] != '`' {
			return false
		}
	}
	return true
}

func unwrapMatchingQuotes(text string) string {
	trimmed := strings.TrimSpace(text)
	pairs := [][2]string{
		{`"`, `"`},
		{`'`, `'`},
		{`“`, `”`},
	}
	for _, p := range pairs {
		if len(trimmed) > len(p[0])+len(p[1]) &&
			strings.HasPrefix(trimmed, p[0]) &&
			strings.HasSuffix(trimmed, p[1]) {
			inner := trimmed[len(p[0]) : len(trimmed)-len(p[1])]
			if !strings.Contains(inner, p[0]) && !strings.Contains(inner, p[1]) {
				return strings.TrimSpace(inner)
			}
		}
	}
	return trimmed
}

type promptChipEntry struct {
	token string
	label string
	seen  bool
}

var chipInlineGapRe = regexp.MustCompile(`(?m)([^ \t\n])[ \t]{2,}`)

func reconcilePromptChipTokens(rawText, optimized string) string {
	matches := promptChipTokenRe.FindAllStringSubmatch(rawText, -1)
	if len(matches) == 0 {
		return optimized
	}
	byID := make(map[string]int, len(matches))
	order := make([]promptChipEntry, 0, len(matches))
	for _, m := range matches {
		if _, exists := byID[m[1]]; exists {
			continue
		}
		byID[m[1]] = len(order)
		order = append(order, promptChipEntry{token: m[0], label: strings.TrimSpace(m[2])})
	}

	out := restorePromptChipTokens(optimized, byID, order)
	return appendMissingPromptChips(rawText, out, order)
}

// 同一次匹配中恢复原占位符并标记已见 ID，未识别的编号原样保留。
func restorePromptChipTokens(optimized string, byID map[string]int, order []promptChipEntry) string {
	var restored strings.Builder
	last := 0
	removedDup := false
	for _, match := range promptChipLooseRe.FindAllStringSubmatchIndex(optimized, -1) {
		start, end := match[2], match[3]
		if start < 0 {
			start, end = match[4], match[5]
		}
		idx, ok := byID[optimized[start:end]]
		if !ok {
			continue
		}
		entry := &order[idx]
		replacement := entry.token
		if entry.seen {
			removedDup = true
			replacement = ""
		}
		entry.seen = true
		if optimized[match[0]:match[1]] == replacement {
			continue
		}
		restored.WriteString(optimized[last:match[0]])
		restored.WriteString(replacement)
		last = match[1]
	}
	out := optimized
	if last > 0 {
		restored.WriteString(optimized[last:])
		out = restored.String()
	}
	if removedDup {
		out = chipInlineGapRe.ReplaceAllString(out, "$1 ")
	}
	return strings.TrimSpace(out)
}

func appendMissingPromptChips(rawText, out string, order []promptChipEntry) string {
	first := &order[0]
	if !first.seen && strings.HasPrefix(strings.TrimSpace(rawText), first.token) {
		out = trimPromptChipLabel(out, first.label, true)
		out = strings.TrimSpace(first.token + " " + out)
		first.seen = true
	}
	var lines []string
	for _, entry := range order {
		if entry.seen {
			continue
		}
		// 标签不能包含 ]，首次补尾后文本以 ]] 结尾，后续标签不可能再匹配尾部。
		if len(lines) == 0 {
			out = trimPromptChipLabel(out, entry.label, false)
			if out != "" {
				lines = append(lines, out)
			}
		}
		lines = append(lines, entry.token)
	}
	if len(lines) == 0 {
		return out
	}
	return strings.Join(lines, "\n")
}

// 标签来自本次输入，只对缺失的首、尾各匹配一次，不跨请求缓存。
func trimPromptChipLabel(text, label string, atPrefix bool) string {
	if text == "" || label == "" || (!atPrefix && strings.HasSuffix(text, "]")) {
		return text
	}
	pattern := `(?i)\s*(?:skill\s*[:：]\s*)?` + "`?" + regexp.QuoteMeta(label) + "`?" + `\s*`
	if atPrefix {
		pattern = "^" + pattern
	} else {
		pattern += "$"
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return text
	}
	return strings.TrimSpace(re.ReplaceAllString(text, ""))
}
