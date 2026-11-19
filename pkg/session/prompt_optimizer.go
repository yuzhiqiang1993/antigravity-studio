package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	// PromptOptimizeStyleConcise 极简清晰风格。
	PromptOptimizeStyleConcise = model.PromptOptimizeStyleConcise

	promptOptimizeAttemptMaxWindow = 10 * time.Second
	promptOptimizeMaxAccountsTry   = 4
)

// PromptOptimizeAttempt 是一次真实生成请求的结果，不包含 loadCodeAssist。
// StatusCode 为实际收到的 HTTP 状态；未收到响应时为 0。ResponseBody 保留有界的原始响应，
// 包括失败或读取中断时的部分内容。LocalProxy 请求由网关记日志，调用方不得重复记录。
// Account 仅在官方直连时设置；调用方不得修改其内容或持久化其中的凭据。
type PromptOptimizeAttempt struct {
	StartedAt    time.Time
	DurationMs   int64
	ModelID      string
	Account      *model.AccountInfo
	RequestBody  []byte
	ResponseBody []byte
	StatusCode   int
	Err          error
	LocalProxy   bool
}

// PromptOptimizeRequest 提示词增强优化入参。
type PromptOptimizeRequest struct {
	Text              string                                `json:"text"`
	Style             string                                `json:"style,omitempty"`
	ModelID           string                                `json:"model_id"`
	ConversationID    string                                `json:"conversation_id,omitempty"`
	Language          string                                `json:"language,omitempty"`
	Account           *model.AccountInfo                    `json:"-"`
	Accounts          []model.AccountInfo                   `json:"-"`
	CandidateModels   []string                              `json:"-"` // Deprecated: 仅兼容旧调用方；执行只使用 ModelID。
	Quotas            map[string]model.AccountQuotaSnapshot `json:"-"`
	HTTPClient        *http.Client                          `json:"-"`
	ClientForAccount  func(*model.AccountInfo) *http.Client `json:"-"`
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

// OptimizePrompt 只使用指定模型优化提示词；官方模型失败时可在其他账号重试同一 ID。
func OptimizePrompt(ctx context.Context, req PromptOptimizeRequest) (*PromptOptimizeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, wrapOptimizeTimeoutError(req.Language, err)
	}
	ctx, cancel := context.WithTimeout(ctx, model.PromptOptimizeTimeout)
	defer cancel()
	rawText := strings.TrimSpace(req.Text)
	if rawText == "" {
		return nil, errors.New(optimizeText(req.Language, "待优化的提示词不能为空", "Prompt to optimize cannot be empty"))
	}

	modelID := strings.TrimSpace(req.ModelID)
	if modelID == "" {
		return nil, errors.New(optimizeText(req.Language, "请先选择提示词优化模型", "Select a prompt optimization model first"))
	}

	style := NormalizePromptOptimizeStyle(req.Style)
	isZh := resolveOptimizeLanguage(req.Language, rawText)
	systemPrompt := BuildPromptOptimizeSystemPrompt(style, isZh)
	userPayload := buildOptimizeUserPayload(rawText)

	client := network.WithTimeoutClient(req.HTTPClient, model.PromptOptimizeTimeout)

	start := time.Now()
	if req.ForceLocalProxy {
		localProxy := strings.TrimRight(strings.TrimSpace(req.LocalProxyBaseURL), "/")
		if localProxy == "" {
			return nil, fmt.Errorf(optimizeText(req.Language,
				"本地代理网关未运行，无法调用模型 %s，请开启网关或更换提示词优化模型配置后重试",
				"Local proxy gateway is not running, cannot call model %s; start the gateway or switch the optimization model"), modelID)
		}
		optimized, err := callChatCompletionsOptimize(ctx, localProxy, modelID, systemPrompt, userPayload, client, req)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, wrapOptimizeTimeoutError(req.Language, context.DeadlineExceeded)
			}
			return nil, fmt.Errorf(optimizeText(req.Language,
				"模型 %s 调用失败: %w，请更换提示词优化模型配置后重试",
				"Model %s call failed: %w; please switch the optimization model and retry"), modelID, err)
		}
		return &PromptOptimizeResult{OptimizedText: optimized, Style: style, ModelID: modelID, DurationMs: time.Since(start).Milliseconds()}, nil
	}

	return optimizeWithOfficialModel(ctx, req, modelID, style, systemPrompt, userPayload, client, start)
}

func wrapOptimizeTimeoutError(lang string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf(optimizeText(lang,
			"提示词优化超时（总上限 %d 秒），请检查网络连接或更换更快的 Flash 模型: %w",
			"Prompt optimization timed out (%ds limit); check your network or try a faster Flash model: %w",
		), model.PromptOptimizeTimeout/time.Second, err)
	}
	return err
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

func optimizeWithOfficialModel(
	ctx context.Context,
	req PromptOptimizeRequest,
	modelID, style, systemPrompt, userPayload string,
	fallbackClient *http.Client,
	start time.Time,
) (*PromptOptimizeResult, error) {
	endpoint, baseURL := resolveOptimizeEndpoint(req.OfficialEndpoint)
	accounts := selectUsableOptimizeAccounts(req.Account, req.Accounts, req.Quotas, modelID)
	accounts = accounts[:min(len(accounts), promptOptimizeMaxAccountsTry)]
	var lastErr error
	for i := range accounts {
		if err := ctx.Err(); err != nil {
			if lastErr != nil && !errors.Is(lastErr, context.DeadlineExceeded) {
				return nil, fmt.Errorf(
					optimizeText(
						req.Language,
						"模型 %s 调用失败: %w，请更换提示词优化模型配置后重试",
						"Model %s call failed: %w; please switch the optimization model and retry",
					),
					modelID,
					lastErr,
				)
			}
			return nil, wrapOptimizeTimeoutError(req.Language, err)
		}
		acc := &accounts[i]
		accClient := resolveAccountOptimizeClient(req, fallbackClient, acc)
		projectID := resolveOptimizeProjectID(ctx, acc, baseURL, accClient, req.Language)
		attemptCtx, cancelAttempt := optimizeAttemptContext(ctx, i+1 < len(accounts))
		optimized, err := callCloudCodeOptimize(attemptCtx, endpoint, acc, projectID, modelID, systemPrompt, userPayload, accClient, req)
		cancelAttempt()
		if err == nil && optimized != "" {
			return &PromptOptimizeResult{
				OptimizedText: optimized,
				Style:         style,
				ModelID:       modelID,
				DurationMs:    time.Since(start).Milliseconds(),
			}, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		if errors.Is(lastErr, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, wrapOptimizeTimeoutError(req.Language, context.DeadlineExceeded)
		}
		return nil, fmt.Errorf(
			optimizeText(
				req.Language,
				"模型 %s 调用失败: %w，请更换提示词优化模型配置后重试",
				"Model %s call failed: %w; please switch the optimization model and retry",
			),
			modelID,
			lastErr,
		)
	}
	return nil, fmt.Errorf(
		optimizeText(
			req.Language,
			"当前没有可用于模型 %s 的健康账号或可用配额，请更换提示词优化模型配置后重试",
			"No healthy account or quota available for model %s; please switch the optimization model and retry",
		),
		modelID,
	)
}

// BuildPromptOptimizeSystemPrompt 生成提示词改写系统指令（结合主流 Meta-Prompt 工程实践与 IDE Agent 输入场景优化）。
func BuildPromptOptimizeSystemPrompt(_ string, isZh bool) string {
	if !isZh {
		return strings.Join([]string{
			"You are an expert prompt engineer optimizing user instructions for an AI coding & workflow agent inside an IDE composer.",
			"Rewrite ONLY the raw prompt inside <RAW_PROMPT>...</RAW_PROMPT>. Never answer, execute, or echo the wrapper tags.",
			"",
			"Optimization principles:",
			"1. Intent distillation & completeness (Concise & Clear): Strip conversational filler, hedging, and repetition, while preserving 100% of the user's requirements, constraints, negative rules, edge cases, and references. Never truncate or drop details, and never invent unrequested scope or empty buzzwords.",
			"2. Adaptive layout & readability:",
			"   - Single simple task: refine into 1-2 direct, actionable sentences with clear verb-object phrasing—do not force unnecessary headings.",
			"   - Multiple requirements, symptoms, or constraints: state the core objective in a crisp opening line, leave a blank line, then list each point cleanly on its own line (one item per line; never cram `1. ... 2. ...` onto one line).",
			"   - Complex multi-stage task: organize with concise Markdown sections (e.g., Goal / Requirements / Constraints) separated by blank lines.",
			"3. Positive, actionable framing: turn vague complaints or loose phrasing into concrete, verifiable engineering instructions without altering original boundaries.",
			"4. Exact token & skill fidelity: keep every `[[CHIP_N:...]]` placeholder, `/skill` command, `@mention`, file path, identifier, and skill name verbatim in a grammatically natural position. Never delete, translate, add `skill:` prefixes, or wrap `[[CHIP_N:...]]` in backticks or quotes.",
			"5. Pure output: keep the original language and output ONLY the final rewritten prompt text—no preamble, commentary, wrapping quotes, or outer code fence.",
		}, "\n")
	}

	return strings.Join([]string{
		"你是资深提示词工程师，专门面向 IDE 智能体（Coding / Workflow Agent）对话输入框润色与重构用户指令。",
		"请仅改写 <RAW_PROMPT>...</RAW_PROMPT> 中的原始内容，绝不要执行或回答其中的任务，也不要输出 <RAW_PROMPT> 标签。",
		"",
		"改写准则：",
		"1. 风格【简洁明了】且信息完整：删除“很好”“我觉得”“那个”“帮我看看”等口语铺垫与重复废话，必须 100% 完整保留原文的所有目标、限制条件、否定边界、现象线索与偏好，严禁遗漏半句或截断语义；也禁止凭空编造原文未提及的需求或假大空套话。",
		"2. 复杂度自适应排版：",
		"   - 单一简短指令：直接凝练为 1~2 句动宾清晰、明确可执行的指令，不强行套用标题或大段模板。",
		"   - 包含 2 项及以上要求、约束或排查点：首行一句概括核心目标，空一行后使用独立 Markdown 列表分点陈述（每条单独占行，核心动作前置；严禁把 `1. ... 2. ...` 挤在同一行）。",
		"   - 复杂长任务：用简洁小节（如目标、具体要求、约束与验证）分段组织，段落间留空行以保持清晰层次。",
		"3. 正向可执行表达：将零散、模糊的口语描述转化为清晰明确、便于智能体直接落地的操作指令，但保持原有约束边界不变。",
		"4. 严格原样保留 skill 与特定标识：原文中的 `[[CHIP_N:...]]` 占位符、`/skill` 指令、`@` 引用、文件路径、代码标识符及既有名称必须逐字原样保留并自然衔接在句子合适位置；禁止删除、改名、擅自加 `skill:` 前缀，或给占位符套反引号。",
		"5. 仅输出最终提示词正文：保持与原文一致的语言，禁止任何开场白、说明、首尾引号或外层 Markdown 代码块围栏。",
	}, "\n")
}

var optimizeChipBacktickRe = regexp.MustCompile("`(\\[\\[CHIP_\\d+(?::[^\\]`\\r\\n]*)?\\]\\])`")

// CleanOptimizedPrompt 清洗模型返回的优化结果（剥离 AI 开场白、外层 Markdown 代码块围栏与多余包裹引号）。
func CleanOptimizedPrompt(raw string) string {
	text := strings.TrimSpace(SanitizeUTF8(raw))
	if text == "" {
		return ""
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSpace(strings.NewReplacer("<RAW_PROMPT>", "", "</RAW_PROMPT>", "").Replace(text))
	text = optimizeChipBacktickRe.ReplaceAllString(text, "$1")

	for pass := 0; pass < 3; pass++ {
		prev := text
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

func resolveOptimizeLanguage(lang, text string) bool {
	if containsHan(text) {
		return true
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

func buildOptimizeUserPayload(rawText string) string {
	return "<RAW_PROMPT>\n" + rawText + "\n</RAW_PROMPT>"
}

type optimizeSupport uint8

const (
	optimizeUnknown optimizeSupport = iota
	optimizeSupported
	optimizeDenied
)

// 同一目录 ID 的额度身份可跨快照识别；是否支持该 ID 仍只看当前账号。
func optimizeIsArgon(modelID string, quotas map[string]model.AccountQuotaSnapshot) bool {
	if (model.ModelQuotaInfo{ID: modelID}).HasArgonIdentity() {
		return true
	}
	for _, snap := range quotas {
		if snap.IsForbidden || snap.IsError {
			continue
		}
		for _, m := range snap.Models {
			if strings.EqualFold(strings.TrimSpace(m.ID), modelID) && m.HasArgonIdentity() {
				return true
			}
		}
	}
	return false
}

func optimizeModelQuota(snap model.AccountQuotaSnapshot, modelID string, argon bool) (support optimizeSupport, remaining float64) {
	if snap.IsForbidden || snap.IsError {
		return optimizeDenied, 0
	}
	family := strings.ToLower(modelID)
	for _, m := range snap.Models {
		if argon && m.Disabled && strings.HasSuffix(strings.ToLower(strings.TrimSpace(m.ID)), "-disabled") && m.HasArgonIdentity() {
			return optimizeDenied, 0
		}
		if !strings.EqualFold(strings.TrimSpace(m.ID), modelID) {
			continue
		}
		if m.Disabled || m.IsExhausted || m.IsInternal || m.IsDeprecated {
			return optimizeDenied, 0
		}
		support = optimizeSupported
		if m.RemainingFraction > 0 && (remaining == 0 || m.RemainingFraction < remaining) {
			remaining = m.RemainingFraction
		}
		if m.Family != nil && strings.TrimSpace(*m.Family) != "" {
			family = strings.ToLower(strings.TrimSpace(*m.Family))
		}
	}

	// 第三方模型共用 Claude 汇总桶；无已知归属时只使用精确模型额度。
	var scope string
	switch {
	case argon:
		scope = "gemini"
		if snap.HasIndependentArgonQuota(model.ModelQuotaInfo.HasArgonIdentity) {
			scope = model.QuotaGroupGeminiArgon
		}
	case IsGeminiModel(family):
		scope = "gemini"
	case strings.Contains(family, "claude"), strings.Contains(family, "anthropic"), strings.Contains(family, "gpt"), strings.Contains(family, "openai"), strings.Contains(family, "3p"):
		scope = "claude"
	default:
		return support, remaining
	}
	for _, g := range snap.Groups {
		for _, b := range g.Buckets {
			if b.Disabled || !g.BucketMatchesScope(b, scope, model.ModelQuotaInfo.HasArgonIdentity) {
				continue
			}
			if b.IsExhausted || b.RemainingFraction <= 0 {
				return optimizeDenied, 0
			}
			if remaining <= 0 || b.RemainingFraction < remaining {
				remaining = b.RemainingFraction
			}
		}
	}
	return support, remaining
}

func selectUsableOptimizeAccounts(
	primary *model.AccountInfo,
	list []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	modelID string,
) []model.AccountInfo {
	type rankedAcc struct {
		acc          model.AccountInfo
		support      optimizeSupport
		tier         int
		activeScore  int
		quotaFrac    float64
		originalRank int
	}
	argon := optimizeIsArgon(modelID, quotas)
	seen := make(map[string]struct{}, len(list)+1)
	ranked := make([]rankedAcc, 0, len(list)+1)
	rank := 0
	add := func(acc *model.AccountInfo, isPrimary bool) {
		if !isUsableAccountToken(acc) || acc.Status == model.AccountStatusError {
			return
		}
		key := strings.TrimSpace(acc.ID)
		if key == "" {
			key = strings.TrimSpace(acc.Profile.Email) + "|" + strings.TrimSpace(acc.Tokens.AccessToken)
		}
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		rank++

		tier := 1
		frac := 0.5
		support := optimizeUnknown
		if snap, ok := quotas[acc.ID]; ok {
			var remaining float64
			support, remaining = optimizeModelQuota(snap, modelID, argon)
			if support == optimizeDenied {
				return
			}
			if remaining > 0 {
				tier = 0
				frac = remaining
			}
		}
		activeScore := 0
		if isPrimary {
			activeScore += 2
		}
		if acc.Status == model.AccountStatusActive || acc.IsActive {
			activeScore += 1
		}
		ranked = append(ranked, rankedAcc{
			acc:          *acc,
			support:      support,
			tier:         tier,
			activeScore:  activeScore,
			quotaFrac:    frac,
			originalRank: rank,
		})
	}

	if primary != nil {
		add(primary, true)
	}
	for i := range list {
		add(&list[i], false)
	}

	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].support != ranked[j].support {
			return ranked[i].support == optimizeSupported
		}
		if ranked[i].tier != ranked[j].tier {
			return ranked[i].tier < ranked[j].tier
		}
		if ranked[i].activeScore != ranked[j].activeScore {
			return ranked[i].activeScore > ranked[j].activeScore
		}
		if ranked[i].quotaFrac != ranked[j].quotaFrac {
			return ranked[i].quotaFrac > ranked[j].quotaFrac
		}
		return ranked[i].originalRank < ranked[j].originalRank
	})

	out := make([]model.AccountInfo, 0, len(ranked))
	for i := range ranked {
		out = append(out, ranked[i].acc)
	}
	return out
}

func isUsableAccountToken(account *model.AccountInfo) bool {
	if account == nil {
		return false
	}
	access := strings.TrimSpace(account.Tokens.AccessToken)
	if access == "" || strings.HasPrefix(access, "host:") || account.Tokens.ExpiryTimestamp < 0 {
		return false
	}
	expirySec := account.Tokens.ExpiryTimestamp
	if expirySec > 100_000_000_000 {
		expirySec /= 1000
	}
	if expirySec > 0 && expirySec <= time.Now().Unix() {
		return false
	}
	return true
}

// IsGeminiModel 判断模型是否属于 Gemini 系列。
func IsGeminiModel(modelID string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(modelID)), "gemini")
}

func isPlaceholderOptimizeID(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(id)))
	return lower == "" || strings.HasPrefix(lower, "model_placeholder_") || model.IsShortPlaceholderModelID(lower)
}

// IsExcludedOptimizeModel 判断模型 ID 是否应从提示词优化默认列表中排除（如内部/禁用/层级别名）。
func IsExcludedOptimizeModel(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(id)))
	if lower == "" || isPlaceholderOptimizeID(lower) || strings.Contains(lower, "argon") {
		return true
	}
	for _, prefix := range []string{"tab_", "chat_", "internal_", "byok-"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	for _, suffix := range []string{"-trial", "-disabled", "-tiered"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	for _, kw := range []string{"checkpointer", "summarizer", "live", "-tiered-", "-disabled-"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return model.HasNonTextTitleModality(lower)
}

// ScoreOptimizeModelCandidate 对候选优化模型按极速响应优先级打分（Gemini Flash 极速档优先于 High/Pro）。
func ScoreOptimizeModelCandidate(id string) int {
	lower := strings.ToLower(strings.TrimSpace(id))
	score := ExtractModelVersionScore(lower)
	tokens := strings.FieldsFunc(lower, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.')
	})
	var hasFlash, hasLite, hasPro, hasMinimal, hasLow, hasMedium, hasHigh, hasHeavy bool
	for _, tok := range tokens {
		switch tok {
		case "flash":
			hasFlash = true
		case "lite":
			hasLite = true
		case "pro":
			hasPro = true
		case "minimal":
			hasMinimal = true
		case "low":
			hasLow = true
		case "medium", "med":
			hasMedium = true
		case "high":
			hasHigh = true
		case "thinking", "max", "ultra":
			hasHeavy = true
		}
	}
	if hasFlash {
		score += 2000
	} else if hasLite {
		score += 1500
	} else if hasPro {
		score += 400
	}
	if hasFlash && hasLite {
		score += 45
	}
	if strings.Contains(lower, "gemini") {
		score += 300
	}
	// 提示词改写优先低思考/极速档位，减少高思考推理延迟。
	switch {
	case hasHeavy:
		score -= 120
	case hasHigh:
		score -= 80
	case hasMedium:
		score -= 20
	case hasMinimal:
		score += 60
	case hasLow:
		score += 40
	case !hasLite:
		score += 20
	}
	return score
}

var optimizeCandidateVersionRegex = regexp.MustCompile(`(\d+)(?:[._-](\d+))?`)

// ExtractModelVersionScore 从小写模型 ID 中提取主次版本号得分。
func ExtractModelVersionScore(lowerID string) int {
	matches := optimizeCandidateVersionRegex.FindAllStringSubmatch(lowerID, -1)
	best := 0
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		major, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		minor := 0
		if len(m) >= 3 && m[2] != "" {
			if parsedMinor, err := strconv.Atoi(m[2]); err == nil {
				minor = parsedMinor
			}
		}
		if val := major*100 + minor*10; val > best {
			best = val
		}
	}
	return best
}

var optimizePreambleRe = regexp.MustCompile(`(?i)^\s*(?:好的[，,。！!\s]*)?(?:以下|下面)?(?:是|为)?(?:您)?(?:优化|润色|改写)(?:后|完成)?的?(?:纯)?(?:提示词|结果|内容)(?:如下|正文)?\s*[:：]\s*|^\s*(?:here\s+is\s+(?:the\s+)?|here's\s+(?:the\s+)?)?(?:optimized|improved|rewritten|enhanced)\s+(?:prompt|result)\s*[:：]\s*|^\s*prompt\s*[:：]\s*`)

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
