// Package quota 实现账号实时配额抓取。
//
// 1:1 对齐 Kotlin 原版 `data/src/main/kotlin/com/yuzhiqiang/antigravity/data/quota/QuotaFetchService.kt`：
//  1. 通过 `loadCodeAssist` 精确解析项目 ID、订阅层级与 Google One AI 积分；
//  2. 通过 `retrieveUserQuotaSummary` 传入 `{"project": projectId}` 拉取双模型（Claude/Gemini）5 小时与周额度；
//  3. 通过 `fetchAvailableModels` 获取细分模型池列表；
//  4. 具备 Token 401 自动检测与续期重试容错。
package quota

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	// defaultProjectID 官方默认项目标识
	defaultProjectID = "cloudaicompanion-enterprise"

	// defaultCloudCodeHost 官方云端代码服务默认地址
	defaultCloudCodeHost = "https://daily-cloudcode-pa.googleapis.com"

	// envCloudCodeURL 覆盖官方地址的环境变量名
	envCloudCodeURL = "ANTIGRAVITY_CLOUD_CODE_URL"

	// fetchTimeout 单次上游请求超时
	fetchTimeout = 30 * time.Second

	maxQuotaResponseBytes = 8 << 20
)

// TokenRefreshFunc 令牌续期回调：沿用请求 context，返回新的 accessToken。
type TokenRefreshFunc func(ctx context.Context, refreshToken string) (string, error)

// Fetcher 账号配额抓取器。
type Fetcher struct {
	httpClient *http.Client
	// clientRegistry 账号级专属网络客户端注册表：
	// 账号配置了专属代理时按代理隔离连接池，否则回退全局单例。
	// 1:1 对齐 Kotlin `AccountHttpClientRegistry`。
	clientRegistry    *network.Registry
	tokenRefresh      TokenRefreshFunc
	userAgentProvider func() string
}

// NewFetcher 创建配额抓取器实例。
//
// `tokenRefresh` 可为 nil；为 nil 时 401 不会触发续期重试。
// `clientRegistry` 可为 nil，为 nil 时使用默认全局客户端（等价于未启用账号级代理）。
// `provider` 可选，每次 HTTP 请求动态读取宿主 UA；缺省不虚构版本。
func NewFetcher(tokenRefresh TokenRefreshFunc, clientRegistry *network.Registry, provider ...func() string) *Fetcher {
	f := &Fetcher{
		httpClient:     &http.Client{Timeout: fetchTimeout},
		clientRegistry: clientRegistry,
		tokenRefresh:   tokenRefresh,
	}
	if len(provider) > 0 {
		f.userAgentProvider = provider[0]
	}
	return f
}

func cloudCodeUserAgent(provider ...func() string) string {
	if len(provider) > 0 && provider[0] != nil {
		if ua := strings.TrimSpace(provider[0]()); ua != "" {
			return ua
		}
	}
	return network.FallbackCloudCodeUserAgent()
}

// clientFor 返回该账号生效的 HTTP 客户端。
//
// 1:1 对齐 Kotlin：配额拉取属于短请求链路，走 apiClient。
func (f *Fetcher) clientFor(account *model.AccountInfo) *http.Client {
	if f.clientRegistry == nil {
		return f.httpClient
	}
	return f.clientRegistry.GetAPIClient(account)
}

// cloudCodeHosts 返回待尝试的官方地址列表（环境变量优先，其后是默认地址）。
func cloudCodeHosts() []string {
	envURL := strings.TrimRight(strings.TrimSpace(os.Getenv(envCloudCodeURL)), "/")
	if envURL != "" {
		return []string{envURL}
	}
	return []string{defaultCloudCodeHost}
}

// FetchAccountQuota 拉取单个账号的实时配额快照。
//
// 1:1 对齐 Kotlin `fetchRemoteAccountQuota(account)`：
//   - 预检：token 为空或即将过期（60 秒内）时先续期；
//   - 执行一次完整抓取；
//   - 遇到 401 且未续期过时，续期后重试一次。
func (f *Fetcher) FetchAccountQuota(account model.AccountInfo) (*model.AccountQuotaSnapshot, error) {
	return f.FetchAccountQuotaContext(context.Background(), account)
}

// FetchAccountQuotaContext 拉取单个账号配额，并允许取消完整 HTTP 请求链路。
func (f *Fetcher) FetchAccountQuotaContext(ctx context.Context, account model.AccountInfo) (*model.AccountQuotaSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(account.Tokens.AccessToken) == "" && strings.TrimSpace(account.Tokens.RefreshToken) == "" {
		return nil, fmt.Errorf("账号暂无可用凭据")
	}

	token := account.Tokens.AccessToken
	attemptedRefresh := false

	// 预检：如果 token 为空或即将过期（60 秒内），优先续期
	nowSec := time.Now().Unix()
	expirySec := account.Tokens.ExpiryTimestamp
	if expirySec > 100000000000 { // 毫秒级时间戳归一化为秒
		expirySec = expirySec / 1000
	}
	isExpired := expirySec > 0 && expirySec <= nowSec+60
	var preflightRefreshErr error
	if (strings.TrimSpace(token) == "" || isExpired) && account.Tokens.RefreshToken != "" && f.tokenRefresh != nil {
		attemptedRefresh = true
		newToken, err := f.tokenRefresh(ctx, account.Tokens.RefreshToken)
		if err == nil && newToken != "" {
			token = newToken
		} else {
			preflightRefreshErr = err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	if strings.TrimSpace(token) == "" {
		if preflightRefreshErr != nil {
			// 保留续签失败的原始原因（如 invalid_grant），供上层判定凭据是否真的失效。
			return nil, fmt.Errorf("Access Token 续签失败: %w", preflightRefreshErr)
		}
		return nil, fmt.Errorf("无法获取有效的 Access Token")
	}

	for {
		snapshot, err := f.executeQuotaFetch(ctx, account, token)
		if err == nil {
			return snapshot, nil
		}

		isUnauthorized := strings.Contains(err.Error(), "401") ||
			strings.Contains(strings.ToUpper(err.Error()), "UNAUTHENTICATED")

		// 遇到 401 且尚未续期过时，续期后重试一次
		if isUnauthorized && !attemptedRefresh && f.tokenRefresh != nil && account.Tokens.RefreshToken != "" {
			attemptedRefresh = true
			newToken, refreshErr := f.tokenRefresh(ctx, account.Tokens.RefreshToken)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if refreshErr == nil && newToken != "" {
				token = newToken
				continue
			}
			if refreshErr != nil {
				// 401 叠加续签失败才是凭据失效的完整证据；两个原因都要留给上层。
				return nil, fmt.Errorf("%v；续签失败: %w", err, refreshErr)
			}
		}

		return nil, err
	}
}

// buildForbiddenQuotaSnapshot 构造 403 风控/无许可快照，携带已探明的层级证据供前端区分原因。
func buildForbiddenQuotaSnapshot(
	account model.AccountInfo,
	body string,
	tierName *string,
	detectedTier model.AccountTier,
	isPro bool,
	aiCredits *float64,
	lead loadCodeAssistResult,
) *model.AccountQuotaSnapshot {
	raw := formatRawErrorResponse(body)
	snapshot := &model.AccountQuotaSnapshot{
		AccountID:      account.ID,
		Email:          account.Profile.Email,
		FetchedAt:      time.Now().UnixMilli(),
		TierName:       tierName,
		Tier:           detectedTier,
		IsPro:          isPro,
		ProChannelTier: proChannelTierOf(isPro),
		AICredits:      aiCredits,
		Models:         []model.ModelQuotaInfo{},
		Groups:         []model.QuotaGroup{},
		IsForbidden:    true,
		IsError:        false,
		ErrorMessage:   &raw,
	}
	applyTierEvidence(snapshot, lead)
	return snapshot
}

// executeQuotaFetch 执行一次完整的三阶段抓取：loadCodeAssist → retrieveUserQuotaSummary → fetchAvailableModels。
func (f *Fetcher) executeQuotaFetch(ctx context.Context, account model.AccountInfo, token string) (*model.AccountQuotaSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	client := f.clientFor(&account)
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("缺少有效的 Access Token")
	}

	projectID := defaultProjectID
	var tierName *string
	detectedTier := model.TierFree
	isPro := false
	var aiCredits *float64
	var lastErr error
	// lead 保存 loadCodeAssist 的完整解析结果，供 403 快照携带层级证据。
	var lead loadCodeAssistResult
	loadCodeAssistOK := false

	// ===== 阶段 1：loadCodeAssist 获取项目 ID、订阅层级与 Google One AI 积分 =====
	for _, host := range cloudCodeHosts() {
		for attempt := 0; attempt < 2; attempt++ {
			body, status, err := f.postJSON(ctx, client, host+"/v1internal:loadCodeAssist", token, `{"metadata":{"ideType":"ANTIGRAVITY"}}`)
			if err != nil {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return nil, ctxErr
				}
				lastErr = err
				continue
			}
			if status == http.StatusUnauthorized {
				return nil, fmt.Errorf("HTTP 401 Unauthorized: Access Token 已失效")
			}
			if status == http.StatusForbidden {
				if isGoogleValidationChallenge(body) {
					return buildForbiddenQuotaSnapshot(account, body, tierName, detectedTier, isPro, aiCredits, lead), nil
				}
				lastErr = fmt.Errorf("loadCodeAssist HTTP 403 Forbidden: 非官方风控响应或代理网关拦截")
				break
			}
			if status < 200 || status >= 300 {
				lastErr = fmt.Errorf("loadCodeAssist HTTP %d", status)
				if status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
					continue
				}
				break
			}

			parsed, validJSON := tryParseLoadCodeAssist(body)
			if !validJSON {
				lastErr = fmt.Errorf("loadCodeAssist 响应不是有效 JSON")
				continue
			}
			lead = parsed
			loadCodeAssistOK = true
			if parsed.ProjectID != "" {
				projectID = parsed.ProjectID
			}
			if parsed.TierName != "" {
				name := parsed.TierName
				tierName = &name
			} else {
				tierName = nil
			}
			detectedTier = parsed.Tier
			isPro = parsed.IsPro
			aiCredits = parsed.AICredits
			// 消费级账号（含 Google AI Pro）的 currentTier.id 恒为 free-tier，
			// 真实套餐由 paidTier 决定（Pro 为 g1-pro-tier，Free 为 free-tier）。
			// 若上游瞬时漏返 paidTier，立即重试一次 loadCodeAssist，避免把 Pro 误判成 Free。
			if attempt == 0 && strings.EqualFold(parsed.CurrentTierID, "free-tier") &&
				parsed.PaidTierID == "" && parsed.PaidTierName == "" && len(parsed.IneligibleTiers) == 0 {
				continue
			}
			break
		}
		if loadCodeAssistOK {
			break
		}
	}
	if !loadCodeAssistOK {
		if lastErr == nil {
			lastErr = fmt.Errorf("loadCodeAssist 未返回有效响应")
		}
		return nil, fmt.Errorf("拉取账号配额失败: %w", lastErr)
	}

	// ===== 阶段 2：retrieveUserQuotaSummary 拉取模型族配额分组 =====
	var quotaGroups []model.QuotaGroup
	for _, host := range cloudCodeHosts() {
		reqBody := fmt.Sprintf(`{"project":%s}`, jsonString(projectID))
		body, status, err := f.postJSON(ctx, client, host+"/v1internal:retrieveUserQuotaSummary", token, reqBody)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			lastErr = err
			continue
		}
		if status == http.StatusUnauthorized {
			return nil, fmt.Errorf("HTTP 401 Unauthorized: Access Token 已失效")
		}
		if status == http.StatusForbidden {
			if isGoogleValidationChallenge(body) {
				// 403 权限不足/需安全验证：返回 forbidden 标记与原始错误响应体，
				// 同时保留层级证据，供前端区分「地区不支持/无许可」与真实验证挑战。
				return buildForbiddenQuotaSnapshot(account, body, tierName, detectedTier, isPro, aiCredits, lead), nil
			}
			lastErr = fmt.Errorf("retrieveUserQuotaSummary HTTP 403 Forbidden: 非官方风控响应或代理网关拦截")
			continue
		}
		if status < 200 || status >= 300 {
			lastErr = fmt.Errorf("retrieveUserQuotaSummary HTTP %d", status)
			continue
		}

		groups := parseQuotaSummaryGroups(body)
		quotaGroups = append(quotaGroups, groups...)
		break
	}

	// ===== 阶段 3：fetchAvailableModels 获取细分模型池列表 =====
	var modelQuotas []model.ModelQuotaInfo
	var stage3Err error
	stage3OK := false
	reqBody := network.BuildFetchAvailableModelsRequestBody(projectID)
	for _, host := range cloudCodeHosts() {
		body, status, err := f.postJSON(ctx, client, host+"/v1internal:fetchAvailableModels", token, reqBody)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			stage3Err = err
			lastErr = err
			log.Printf("[Quota] %s (%s) fetchAvailableModels 请求异常 (%s): %v",
				account.Profile.Email, account.ID, host, err)
			continue
		}
		if status == http.StatusUnauthorized {
			return nil, fmt.Errorf("HTTP 401 Unauthorized: Access Token 已失效")
		}
		if status == http.StatusForbidden {
			// 局部非核心端点 403 隔离：阶段 2 已成功时不把整个快照标记为 forbidden
			if len(quotaGroups) == 0 && isGoogleValidationChallenge(body) {
				return buildForbiddenQuotaSnapshot(account, body, tierName, detectedTier, isPro, aiCredits, lead), nil
			}
			stage3Err = fmt.Errorf("fetchAvailableModels HTTP 403 Forbidden: 非官方风控或局部模型限制")
			lastErr = stage3Err
			log.Printf("[Quota] %s (%s) fetchAvailableModels HTTP 403 (%s): %s",
				account.Profile.Email, account.ID, host, network.SummarizeCloudCodeErrorBody(body, 200))
			continue
		}
		if status < 200 || status >= 300 {
			stage3Err = fmt.Errorf("fetchAvailableModels HTTP %d", status)
			lastErr = stage3Err
			log.Printf("[Quota] %s (%s) fetchAvailableModels HTTP %d (%s): %s",
				account.Profile.Email, account.ID, status, host, network.SummarizeCloudCodeErrorBody(body, 200))
			continue
		}

		parsedModels := parseModelQuotas(body, quotaGroups)
		if parsedModels == nil {
			stage3Err = fmt.Errorf("fetchAvailableModels 响应格式异常，缺少有效的 models 字段")
			lastErr = stage3Err
			log.Printf("[Quota] %s (%s) fetchAvailableModels 响应缺少 models (%s): %s",
				account.Profile.Email, account.ID, host, network.SummarizeCloudCodeErrorBody(body, 200))
			continue
		}
		modelQuotas = parsedModels
		stage3OK = true
		break
	}

	if !stage3OK {
		if stage3Err == nil {
			stage3Err = lastErr
		}
		if stage3Err == nil {
			stage3Err = fmt.Errorf("fetchAvailableModels 未返回有效模型列表")
		}
		return nil, fmt.Errorf("拉取账号可用模型列表失败: %w", stage3Err)
	}

	if len(quotaGroups) == 0 && len(modelQuotas) == 0 && lastErr != nil {
		return nil, fmt.Errorf("拉取账号配额失败: %w", lastErr)
	}

	// ===== 阶段 4：探测底层 GCP 与推理服务可用性（识别 ToS 封禁与服务挂起） =====
	probeModel := selectProbeModel(modelQuotas)
	if probeModel != "" {
		for _, host := range cloudCodeHosts() {
			probeCtx, probeCancel := context.WithTimeout(ctx, 6*time.Second)
			body, status, err := f.probeAccountInference(probeCtx, client, host, token, projectID, probeModel)
			probeCancel()
			if err == nil && IsFatalAccountProbeError(body, status) {
				return buildForbiddenQuotaSnapshot(account, body, tierName, detectedTier, isPro, aiCredits, lead), nil
			}
			if status == http.StatusOK {
				break
			}
		}
	}

	if len(quotaGroups) == 0 {
		log.Printf("[Quota] retrieveUserQuotaSummary: no parsed summary buckets; retaining %d model quota slots without complete summary evidence", len(modelQuotas))
	}
	for _, group := range quotaGroups {
		hasWeekly, hasFiveHour := false, false
		for _, bucket := range group.Buckets {
			hasWeekly = hasWeekly || bucket.Window == model.QuotaWindowWeekly
			hasFiveHour = hasFiveHour || bucket.Window == model.QuotaWindowFiveHour
		}
		if !hasWeekly || (!hasFiveHour && group.ID != model.QuotaGroupGeminiArgon) {
			log.Printf("[Quota] retrieveUserQuotaSummary: incomplete %s summary (weekly=%t, fiveHour=%t); retaining available quota slots", group.ID, hasWeekly, hasFiveHour)
		}
	}

	// 归一化窗口顺序：5h 在前，weekly 在后
	sortQuotaBuckets(quotaGroups)
	sortModelQuotaWindows(modelQuotas)

	snapshot := &model.AccountQuotaSnapshot{
		AccountID:      account.ID,
		Email:          account.Profile.Email,
		FetchedAt:      time.Now().UnixMilli(),
		TierName:       tierName,
		Tier:           detectedTier,
		IsPro:          isPro,
		ProChannelTier: proChannelTierOf(isPro),
		AICredits:      aiCredits,
		Models:         modelQuotas,
		Groups:         quotaGroups,
	}
	applyTierEvidence(snapshot, lead)
	store.DefaultOfficialIdentityRegistry().LearnFromQuotaSnapshot(*snapshot)
	return snapshot, nil
}

// proChannelTierOf 根据是否存在付费计划选择渠道层级。
func proChannelTierOf(isPro bool) model.ProChannelTier {
	if isPro {
		return model.ProChannelCommercialPaid
	}
	return model.ProChannelFree
}

// postJSON 向上游发送一次 JSON POST 请求，返回响应体与状态码。
//
// `client` 由 clientFor(account) 提供，使账号级专属代理真实生效。
func (f *Fetcher) postJSON(ctx context.Context, client *http.Client, url, token, body string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBufferString(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", cloudCodeUserAgent(f.userAgentProvider))
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxQuotaResponseBytes+1))
	if err != nil {
		return "", resp.StatusCode, err
	}
	if len(data) > maxQuotaResponseBytes {
		return "", resp.StatusCode, fmt.Errorf("额度接口响应超过 %d 字节限制", maxQuotaResponseBytes)
	}
	return string(data), resp.StatusCode, nil
}

// isGoogleValidationChallenge 判断 403 响应体是否为 Google 官方风控/安全验证挑战。
//
// 1:1 对齐 Kotlin `isGoogleValidationChallenge(responseText)`。
func isGoogleValidationChallenge(body string) bool {
	lower := strings.ToLower(body)
	markers := []string{
		"validation",
		"verify",
		"challenge",
		"captcha",
		"security",
		"unauthorized_client",
		"permission_denied",
		"google.com/accounts",
	}
	for _, m := range markers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}

// formatRawErrorResponse 格式化原始错误响应体（尽可能美化 JSON）。
func formatRawErrorResponse(body string) string {
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(body), "", "  "); err != nil {
		return body
	}
	return buf.String()
}

// jsonString 把字符串编码为 JSON 字符串字面量。
func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

// probeAccountInference 执行一次 1-token 极简推理探测。
//
// 只要上游返回 HTTP 200，说明 GCP 与推理服务可用，立即关闭连接提前返回；
// 若上游返回 403/400 等错误，则读取完整错误报文以供判定是否为 ToS 封禁。
func (f *Fetcher) probeAccountInference(ctx context.Context, client *http.Client, host, token, projectID, modelID string) (string, int, error) {
	payload := fmt.Sprintf(`{"project":%s,"model":%s,"request":{"model":%s,"contents":[{"role":"user","parts":[{"text":"ping"}]}],"generationConfig":{"maxOutputTokens":1}}}`,
		jsonString(projectID), jsonString(modelID), jsonString(modelID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+"/v1internal:streamGenerateContent", bytes.NewBufferString(payload))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", cloudCodeUserAgent(f.userAgentProvider))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusOK {
		return "", resp.StatusCode, nil
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxQuotaResponseBytes+1))
	if err != nil {
		return "", resp.StatusCode, err
	}
	return string(data), resp.StatusCode, nil
}

// IsFatalAccountProbeError 判定探针返回的响应是否属于账号级封号/禁用（如 ToS Violation / Project Suspended）。
func IsFatalAccountProbeError(body string, statusCode int) bool {
	if statusCode != http.StatusForbidden && statusCode != http.StatusBadRequest {
		return false
	}
	lower := strings.ToLower(body)
	fatalMarkers := []string{
		"tos_violation",
		"terms of service",
		"service has been disabled",
		"project_suspended",
		"consumer_suspended",
		"service_disabled",
		"billing_disabled",
		"account has been suspended",
		"account_disabled",
		"account_banned",
	}
	for _, marker := range fatalMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

var probeVersionRegex = regexp.MustCompile(`(?i)(\d+)(?:[._-](\d+))?([bkm])?`)

// selectProbeModel 从抓取到的模型列表中动态挑选最优轻量活跃文本模型作为探针：
// 剔除 Disabled、内部专用模型、非纯文本媒体模型，并避开稀缺 Argon 周配额池；无可用模型时返回 ""。
func selectProbeModel(modelQuotas []model.ModelQuotaInfo) string {
	reg := store.DefaultOfficialIdentityRegistry()
	hasAgentSortOrder := false
	for _, m := range modelQuotas {
		if m.AgentSortOrder != nil {
			hasAgentSortOrder = true
			break
		}
	}
	bestModel := ""
	bestScore := -1 << 30
	for _, m := range modelQuotas {
		rawID := strings.TrimSpace(m.ID)
		if m.Disabled || m.IsInternal || m.IsDeprecated || rawID == "" {
			continue
		}
		if m.IsRecommended != nil && !*m.IsRecommended {
			continue
		}
		if hasAgentSortOrder && m.AgentSortOrder == nil {
			continue
		}
		lowerRaw := strings.ToLower(rawID)
		if strings.HasSuffix(lowerRaw, "-disabled") {
			continue
		}
		scoreTarget := rawID
		isUnresolvedPlaceholder := false
		if strings.HasPrefix(lowerRaw, "model_placeholder_") {
			if canon, ok := reg.LookupPlaceholder(rawID); ok {
				scoreTarget = canon
			} else {
				isUnresolvedPlaceholder = true
			}
		}
		if reg.IsArgonIdentifier(rawID) || reg.IsArgonIdentifier(scoreTarget) ||
			(m.RuntimeModelID != "" && reg.IsArgonIdentifier(m.RuntimeModelID)) ||
			(m.Family != nil && strings.EqualFold(*m.Family, model.QuotaGroupGeminiArgon)) ||
			strings.Contains(strings.ToLower(m.DisplayName), "argon") {
			continue
		}
		if isProbeExcludedModel(lowerRaw) || isProbeExcludedModel(strings.ToLower(scoreTarget)) {
			continue
		}
		score := probeModelScore(scoreTarget)
		if !m.IsExhausted {
			score += 10
		}
		if isUnresolvedPlaceholder {
			score -= 500
		} else if scoreTarget != rawID {
			score -= 50
		}
		if score > bestScore || (score == bestScore && (bestModel == "" || rawID < bestModel)) {
			bestScore = score
			bestModel = rawID
		}
	}
	return bestModel
}

func isProbeExcludedModel(lower string) bool {
	for _, prefix := range []string{"tab_", "chat_", "internal_", "checkpointer", "summarizer"} {
		if strings.HasPrefix(lower, prefix) || strings.Contains(lower, "checkpointer") || strings.Contains(lower, "summarizer") {
			return true
		}
	}
	for _, media := range []string{"image", "imagen", "audio", "tts", "embedding", "veo", "live"} {
		if strings.Contains(lower, media) {
			return true
		}
	}
	return false
}

func probeModelScore(id string) int {
	lower := strings.ToLower(strings.TrimSpace(id))
	score := 0
	if strings.Contains(lower, "flash") {
		score += 1000
	} else if strings.Contains(lower, "pro") {
		score += 400
	}
	if strings.Contains(lower, "lite") {
		score += 20
	}
	if strings.Contains(lower, "gemini") {
		score += 200
	}
	if strings.Contains(lower, "thinking") || strings.Contains(lower, "max") || strings.Contains(lower, "ultra") {
		score -= 100
	}
	if !strings.HasPrefix(lower, "model_placeholder_") {
		score += probeVersionBonus(lower)
	}
	return score
}

func probeVersionBonus(lower string) int {
	for _, match := range probeVersionRegex.FindAllStringSubmatch(lower, -1) {
		if len(match) < 4 || match[3] != "" || len(match[1]) >= 8 {
			continue
		}
		major, err := strconv.Atoi(match[1])
		if err != nil || major <= 0 || major >= 20 {
			continue
		}
		minor := 0
		if match[2] != "" && len(match[2]) < 8 {
			if parsedMinor, err := strconv.Atoi(match[2]); err == nil && parsedMinor >= 0 && parsedMinor < 100 {
				minor = parsedMinor
			}
		}
		return major*100 + minor*10
	}
	return 0
}
