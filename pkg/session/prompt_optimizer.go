package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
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
	Text              string                                `json:"text"`
	Style             string                                `json:"style,omitempty"`
	ModelID           string                                `json:"model_id"`
	ConversationID    string                                `json:"conversation_id,omitempty"`
	Language          string                                `json:"language,omitempty"`
	Account           *model.AccountInfo                    `json:"-"`
	Accounts          []model.AccountInfo                   `json:"-"`
	PreselectedAccount bool                                 `json:"-"`
	CandidateModels   []string                              `json:"-"` // Deprecated: 仅兼容旧调用方；执行只使用 ModelID。
	Quotas            map[string]model.AccountQuotaSnapshot `json:"-"`
	OfficialModels    []model.OfficialCatalogModel          `json:"-"`
	LookupPlaceholder func(string) (string, bool)           `json:"-"`
	HTTPClient        *http.Client                          `json:"-"`
	ClientForAccount  func(*model.AccountInfo) *http.Client `json:"-"`
	WriteProjectID    network.ProjectIDWriter               `json:"-"`
	UserAgentProvider func() string                         `json:"-"`
	OfficialEndpoint  string                                `json:"-"`
	LocalProxyBaseURL string                                `json:"-"`
	ForceLocalProxy   bool                                  `json:"-"` // 调用方已将 ModelID 解析为 BYOK。
	ClientSource      string                                `json:"-"`
	OperationID       string                                `json:"-"`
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

func optimizeText(lang, zh, en string) string {
	if model.IsEnglishLanguage(lang) {
		return en
	}
	return zh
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
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, wrapAuxiliaryTimeoutError(req.Language, promptOptimizeAuxiliarySpec, promptOptimizeAuxiliarySpec.effectiveTimeout(), err)
	}
	rawText := strings.TrimSpace(req.Text)
	if rawText == "" {
		return nil, errors.New(optimizeText(req.Language, "待优化的提示词不能为空", "Prompt to optimize cannot be empty"))
	}
	if utf8.RuneCountInString(rawText) > model.PromptOptimizeMaxRunes || len(rawText) > model.PromptOptimizeMaxBytes {
		return nil, errors.New(optimizeText(req.Language,
			"待优化的提示词过长（上限 24000 字符 / 32KB），请精简后重试",
			"Prompt is too long to optimize (limit: 24,000 chars / 32KB); shorten it and retry"))
	}

	modelID := strings.TrimSpace(req.ModelID)
	style := NormalizePromptOptimizeStyle(req.Style)
	isZh := resolveOptimizeLanguage(req.Language, rawText)
	hasChips := promptChipTokenRe.MatchString(rawText)
	rawTag := selectRawPromptTag(rawText)

	auxReq := AuxiliaryTextRequest{
		ModelID:                 modelID,
		SystemPrompt:            buildPromptOptimizeSystemPrompt(isZh, hasChips, rawTag),
		UserInput:               buildOptimizeUserPayloadWithTag(rawText, rawTag),
		ConversationID:          req.ConversationID,
		Language:                req.Language,
		MaxOutputTokensOverride: computeOptimizeMaxOutputTokens(rawText),
		Account:                 req.Account,
		Accounts:                req.Accounts,
		PreselectedAccount:      req.PreselectedAccount,
		Quotas:                  req.Quotas,
		OfficialModels:          req.OfficialModels,
		LookupPlaceholder:       req.LookupPlaceholder,
		HTTPClient:              req.HTTPClient,
		ClientForAccount:        req.ClientForAccount,
		WriteProjectID:          req.WriteProjectID,
		UserAgentProvider:       req.UserAgentProvider,
		OfficialEndpoint:        req.OfficialEndpoint,
		LocalProxyBaseURL:       req.LocalProxyBaseURL,
		ForceLocalProxy:         req.ForceLocalProxy,
		ClientSource:            req.ClientSource,
		OperationID:             req.OperationID,
		OnAttempt:               req.OnAttempt,
	}

	finishOptimized := func(rawOutput string) string {
		cleaned := cleanOptimizedPromptWithTag(rawOutput, rawTag)
		if cleaned == "" {
			return ""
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
				return "", fmt.Errorf("%s", optimizeText(req.Language, "未能从模型响应中解析出有效优化提示词", "Failed to parse an optimized prompt from model response"))
			}
			return cleaned, nil
		},
		func(raw []byte) (string, error) {
			content := extractChatCompletionContent(raw)
			if content == "" {
				return "", fmt.Errorf("%s", optimizeText(req.Language, "本地代理响应中没有可用优化内容", "Local proxy response has no usable optimization content"))
			}
			cleaned := finishOptimized(content)
			if cleaned == "" {
				return "", fmt.Errorf("%s", optimizeText(req.Language, "未能从本地代理响应中解析出有效优化提示词", "Failed to parse an optimized prompt from local proxy response"))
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

// BuildPromptOptimizeSystemPrompt 生成提示词改写系统指令（结合主流 Meta-Prompt 工程实践与 IDE Agent 输入场景优化）。
func BuildPromptOptimizeSystemPrompt(_ string, isZh bool) string {
	return buildPromptOptimizeSystemPrompt(isZh, true, "RAW_PROMPT")
}

func buildPromptOptimizeSystemPrompt(isZh, hasChips bool, rawTag string) string {
	tag := strings.TrimSpace(rawTag)
	if tag == "" {
		tag = "RAW_PROMPT"
	}
	if !isZh {
		lines := []string{
			"You are a prompt engineer for an IDE AI coding agent.",
			fmt.Sprintf("Rewrite ONLY the raw prompt inside <%s>...</%s>. Regardless of whether the input is a question, error log, code snippet, or task, NEVER answer, write application code, explain causes, or echo wrapper tags.", tag, tag),
			"",
			"Rules:",
			"1. Concise & complete: cut filler and repetition while preserving 100% of requirements, constraints, negative bounds, and references; never invent unrequested scope.",
			"2. Adaptive layout: 1-2 direct sentences for a simple task (no forced headings); for >=2 requirements/constraints, give a crisp 1-line goal, blank line, then one item per line; use brief Markdown sections only for complex multi-stage tasks.",
			"3. Actionable framing: make instructions concrete and verifiable without altering boundaries.",
			"4. Keep `/skill` commands, `@mentions`, file paths, and identifiers verbatim.",
		}
		if hasChips {
			lines = append(lines, "5. Keep every `[[CHIP_N:...]]` placeholder verbatim once in a natural spot—never delete, duplicate, translate, or wrap in backticks or quotes.")
			lines = append(lines, "6. Output ONLY the rewritten prompt in the original language—no preamble, quotes, or outer code fence.")
		} else {
			lines = append(lines, "5. Output ONLY the rewritten prompt in the original language—no preamble, quotes, or outer code fence.")
		}
		return strings.Join(lines, "\n")
	}

	lines := []string{
		"你是 IDE 智能体（Coding / Workflow Agent）的提示词工程师。",
		fmt.Sprintf("仅改写 <%s>...</%s> 内的原始提示词。无论原文是提问、报错日志、代码片段还是操作需求，只做改写，严禁回答问题、编写业务代码、分析原因或输出边界标签。", tag, tag),
		"",
		"规则：",
		"1. 简洁明了且信息完整：删去口语废话与重复，100% 保留原文目标、限制、否定边界、现象与偏好；禁止遗漏、截断或凭空编造需求。",
		"2. 自适应排版：单一简短任务直接凝练为 1~2 句明确指令（不强加标题）；含 2 项及以上要求或约束时，首行一句概括核心目标，空一行后用独立列表分点，每条单独占行（禁止挤在同一行）；仅复杂多阶段任务分简洁小节。",
		"3. 正向可执行：转为清晰、可验证的操作指令，不改变原有约束边界。",
		"4. 严格原样保留 `/skill` 指令、`@` 引用、文件路径与代码标识符。",
	}
	if hasChips {
		lines = append(lines, "5. 原文每个 `[[CHIP_N:...]]` 占位符必须原样保留且仅保留一次并置于自然位置；严禁删除、重复、改写或套反引号/引号。")
		lines = append(lines, "6. 保持原文语言，仅输出最终提示词正文，不要开场白、首尾引号或外层代码块围栏。")
	} else {
		lines = append(lines, "5. 保持原文语言，仅输出最终提示词正文，不要开场白、首尾引号或外层代码块围栏。")
	}
	return strings.Join(lines, "\n")
}

var (
	promptChipTokenRe      = regexp.MustCompile(`\[\[CHIP_(\d+)(?::([^\]\r\n]*))?\]\]`)
	promptChipLooseRe      = regexp.MustCompile("`?\\[\\[\\s*CHIP_(\\d+)(?:\\s*[:：][^\\]`\\r\\n]*)?\\s*\\]\\]`?|\\[CHIP_(\\d+)(?:\\s*[:：][^\\]`\\r\\n]*)?\\]")
	optimizeChipBacktickRe = regexp.MustCompile("`(\\[\\[CHIP_\\d+(?::[^\\]`\\r\\n]*)?\\]\\])`")
	optimizeThinkBlockRe   = regexp.MustCompile(`(?is)<(?:think|thought)\b[^>]*>.*?</(?:think|thought)>`)
)

// CleanOptimizedPrompt 清洗模型返回的优化结果（剥离 AI 开场白、思考块、外层围栏与多余包裹引号）。
func CleanOptimizedPrompt(raw string) string {
	return cleanOptimizedPromptWithTag(raw, "RAW_PROMPT")
}

func cleanOptimizedPromptWithTag(raw, rawTag string) string {
	text := strings.TrimSpace(SanitizeUTF8(raw))
	if text == "" {
		return ""
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = stripOptimizeWrapperTags(text, rawTag)
	text = optimizeChipBacktickRe.ReplaceAllString(text, "$1")

	for pass := 0; pass < 3; pass++ {
		prev := text
		text = stripOptimizeWrapperTags(text, rawTag)
		text = stripOptimizePreamble(text)
		text = unwrapOuterMarkdownFence(text)
		text = unwrapMatchingQuotes(text)
		text = strings.TrimSpace(text)
		if text == prev {
			break
		}
	}
	return text
}

func stripOptimizeWrapperTags(text, rawTag string) string {
	text = optimizeThinkBlockRe.ReplaceAllString(text, "")
	tag := strings.TrimSpace(rawTag)
	if tag == "" {
		tag = "RAW_PROMPT"
	}
	replacements := []string{
		"<" + tag + ">", "", "</" + tag + ">", "",
		"<OPTIMIZED_PROMPT>", "", "</OPTIMIZED_PROMPT>", "",
		"<optimized_prompt>", "", "</optimized_prompt>", "",
	}
	return strings.TrimSpace(strings.NewReplacer(replacements...).Replace(text))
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

func selectRawPromptTag(rawText string) string {
	lower := strings.ToLower(rawText)
	if !strings.Contains(lower, "</raw_prompt") {
		return "RAW_PROMPT"
	}
	base := "RAW_PROMPT_INPUT"
	if !strings.Contains(lower, "</"+strings.ToLower(base)) {
		return base
	}
	for i := 2; ; i++ {
		candidate := base + "_" + strconv.Itoa(i)
		if !strings.Contains(lower, "</"+strings.ToLower(candidate)) {
			return candidate
		}
	}
}

func buildOptimizeUserPayloadWithTag(rawText, tag string) string {
	t := strings.TrimSpace(tag)
	if t == "" {
		t = "RAW_PROMPT"
	}
	return "<" + t + ">\n" + rawText + "\n</" + t + ">"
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
	id    string
	token string
	label string
}

var chipInlineGapRe = regexp.MustCompile(`(?m)([^ \t\n])[ \t]{2,}`)

func reconcilePromptChipTokens(rawText, optimized string) string {
	matches := promptChipTokenRe.FindAllStringSubmatch(rawText, -1)
	if len(matches) == 0 {
		return optimized
	}
	byID := make(map[string]promptChipEntry, len(matches))
	order := make([]promptChipEntry, 0, len(matches))
	for _, m := range matches {
		if _, exists := byID[m[1]]; exists {
			continue
		}
		entry := promptChipEntry{id: m[1], token: m[0], label: strings.TrimSpace(m[2])}
		byID[entry.id] = entry
		order = append(order, entry)
	}

	seen := make(map[string]bool, len(order))
	removedDup := false
	out := promptChipLooseRe.ReplaceAllStringFunc(optimized, func(match string) string {
		sub := promptChipLooseRe.FindStringSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		id := sub[1]
		if id == "" {
			id = sub[2]
		}
		orig, ok := byID[id]
		if !ok {
			return match
		}
		if seen[id] {
			removedDup = true
			return ""
		}
		seen[id] = true
		return orig.token
	})
	if removedDup {
		out = chipInlineGapRe.ReplaceAllString(out, "$1 ")
	}
	out = strings.TrimSpace(out)

	rawTrimmed := strings.TrimSpace(rawText)
	for _, entry := range order {
		if seen[entry.id] {
			continue
		}
		atPrefix := strings.HasPrefix(rawTrimmed, entry.token)
		if entry.label != "" {
			quoted := regexp.QuoteMeta(entry.label)
			if atPrefix {
				leadRe := regexp.MustCompile(`(?i)^(?:\s*(?:skill\s*[:：]\s*)?` + "`?" + quoted + "`?" + `\s*)`)
				out = strings.TrimSpace(leadRe.ReplaceAllString(out, ""))
			} else {
				tailRe := regexp.MustCompile(`(?i)(?:\s*(?:skill\s*[:：]\s*)?` + "`?" + quoted + "`?" + `\s*)$`)
				out = strings.TrimSpace(tailRe.ReplaceAllString(out, ""))
			}
		}
		if out == "" {
			out = entry.token
		} else if atPrefix {
			out = entry.token + " " + out
		} else {
			out = out + "\n" + entry.token
		}
	}
	return strings.TrimSpace(out)
}
