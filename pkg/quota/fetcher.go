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
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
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
	if (strings.TrimSpace(token) == "" || isExpired) && account.Tokens.RefreshToken != "" && f.tokenRefresh != nil {
		attemptedRefresh = true
		if newToken, err := f.tokenRefresh(ctx, account.Tokens.RefreshToken); err == nil && newToken != "" {
			token = newToken
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	if strings.TrimSpace(token) == "" {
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
		}

		return nil, err
	}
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
					return snapshot, nil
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
				return snapshot, nil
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
	for _, host := range cloudCodeHosts() {
		reqBody := fmt.Sprintf(`{"project":%s}`, jsonString(projectID))
		body, status, err := f.postJSON(ctx, client, host+"/v1internal:fetchAvailableModels", token, reqBody)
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
			// 局部非核心端点 403 隔离：阶段 2 已成功时不把整个快照标记为 forbidden
			if len(quotaGroups) == 0 && isGoogleValidationChallenge(body) {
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
				return snapshot, nil
			}
			lastErr = fmt.Errorf("fetchAvailableModels HTTP 403 Forbidden: 非官方风控或局部模型限制")
			continue
		}
		if status < 200 || status >= 300 {
			lastErr = fmt.Errorf("fetchAvailableModels HTTP %d", status)
			continue
		}

		modelQuotas = parseModelQuotas(body, quotaGroups)
		break
	}

	if len(quotaGroups) == 0 && len(modelQuotas) == 0 && lastErr != nil {
		return nil, fmt.Errorf("拉取账号配额失败: %w", lastErr)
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

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", resp.StatusCode, err
	}
	return string(data), resp.StatusCode, nil
}

// =========================================================================
// 解析辅助
// =========================================================================

// ineligibleTier 上游给出的不可用层级及原因（如地区不支持免费层级）。
type ineligibleTier struct {
	TierID        string
	ReasonCode    string
	ReasonMessage string
}

// loadCodeAssistResult loadCodeAssist 的解析结果。
type loadCodeAssistResult struct {
	ProjectID string
	TierName  string
	// CurrentTierID 产品当前层级 id（free-tier / standard-tier）。
	CurrentTierID string
	// PaidTierID/PaidTierName 当前生效的付费计划（g1-pro-tier = Google AI Pro）。
	PaidTierID   string
	PaidTierName string
	// IneligibleTiers 无可用层级时的原因列表。
	IneligibleTiers []ineligibleTier
	Tier            model.AccountTier
	IsPro           bool
	AICredits       *float64
}

// parseLoadCodeAssist 解析 loadCodeAssist 响应，提取项目 ID、订阅层级与 AI 积分。
//
// 层级判据要点：
//   - currentTier.id 是产品层级（free-tier / standard-tier），付费用户也可能仍是 free-tier；
//   - paidTier.id 才是订阅判据（g1-pro-tier = Google AI Pro）；
//   - 上游所有层级的 name 都可能叫 "Antigravity"，不能用名称判断套餐；
//   - allowedTiers 只是可用层级集合，不能当作当前层级。
func parseLoadCodeAssist(body string) loadCodeAssistResult {
	out, _ := tryParseLoadCodeAssist(body)
	return out
}

func tryParseLoadCodeAssist(body string) (loadCodeAssistResult, bool) {
	out := loadCodeAssistResult{Tier: model.TierFree}

	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return out, false
	}
	if nested, ok := root["response"].(map[string]any); ok {
		root = nested
	}

	if v, ok := root["cloudaicompanionProject"].(string); ok {
		out.ProjectID = strings.TrimSpace(v)
	}
	if id := projectIDOf(root["cloudaicompanionProject"]); out.ProjectID == "" && id != "" {
		out.ProjectID = id
	}

	if tierObj, ok := root["currentTier"].(map[string]any); ok {
		out.CurrentTierID = firstString(tierObj, "id", "tierId")
		out.TierName = firstString(tierObj, "name", "tierName", "displayName")
		if out.TierName == "" {
			out.TierName = out.CurrentTierID
		}
	}
	hasGoogleOneAICredits := false
	if tierObj, ok := root["paidTier"].(map[string]any); ok {
		out.PaidTierID = firstString(tierObj, "id", "tierId")
		out.PaidTierName = firstString(tierObj, "name", "tierName", "displayName")
		hasGoogleOneAICredits = hasPaidTierAICredits(tierObj)
	}
	if tiers, ok := root["ineligibleTiers"].([]any); ok {
		for _, raw := range tiers {
			tierObj, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			out.IneligibleTiers = append(out.IneligibleTiers, ineligibleTier{
				TierID:        firstString(tierObj, "tierId", "id"),
				ReasonCode:    jsonStringField(tierObj, "reasonCode"),
				ReasonMessage: jsonStringField(tierObj, "reasonMessage"),
			})
		}
	}

	out.Tier = classifyAccountTier(out)
	if out.Tier == model.TierFree && hasGoogleOneAICredits {
		if _, known := tierFromEvidence(out.PaidTierID, out.PaidTierName); !known {
			out.Tier = model.TierPro
		}
	}
	out.IsPro = out.Tier == model.TierPro || out.Tier == model.TierUltra || out.Tier == model.TierEnterprise

	// Google One AI 积分
	if credits, ok := root["g1Credits"].(map[string]any); ok {
		if v, ok := credits["remaining"].(float64); ok {
			out.AICredits = &v
		}
	} else if v, ok := root["aiCredits"].(float64); ok {
		out.AICredits = &v
	}

	return out, true
}

func hasPaidTierAICredits(tierObj map[string]any) bool {
	credits, ok := tierObj["availableCredits"].([]any)
	if !ok {
		return false
	}
	for _, raw := range credits {
		creditObj, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		creditType := strings.ToUpper(jsonStringField(creditObj, "creditType"))
		if creditType == "GOOGLE_ONE_AI" || strings.Contains(creditType, "GOOGLE_ONE") {
			return true
		}
	}
	return false
}

// jsonStringField 读取字符串字段（去空白）。
func jsonStringField(obj map[string]any, key string) string {
	value, ok := obj[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

// projectIDOf 兼容 project 的字符串与 {id} 两种形态。
func projectIDOf(raw any) string {
	switch value := raw.(type) {
	case string:
		return strings.TrimSpace(value)
	case map[string]any:
		return jsonStringField(value, "id")
	default:
		return ""
	}
}

// classifyAccountTier 先看付费计划，再看产品当前层级；两者都没有有效证据时为 FREE。
func classifyAccountTier(result loadCodeAssistResult) model.AccountTier {
	if tier, known := tierFromEvidence(result.PaidTierID, result.PaidTierName); known {
		return tier
	}
	if tier, known := tierFromEvidence(result.CurrentTierID, result.TierName); known {
		return tier
	}
	return model.TierFree
}

// tierFromEvidence 根据层级 id / name 判定套餐；known=false 表示无法识别。
func tierFromEvidence(id, name string) (model.AccountTier, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	name = strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.Contains(id, "ultra"), strings.Contains(name, "ultra"):
		return model.TierUltra, true
	case strings.Contains(id, "enterprise"), strings.Contains(name, "enterprise"):
		return model.TierEnterprise, true
	case id == "g1-pro-tier", strings.Contains(id, "pro"), strings.Contains(id, "premium"), strings.Contains(name, "google ai pro"), strings.Contains(name, "ai premium"):
		return model.TierPro, true
	case id == "free-tier", strings.Contains(name, "starter"), strings.Contains(name, "free"):
		return model.TierFree, true
	case strings.Contains(id, "standard"), strings.Contains(id, "basic"):
		// 需要付费许可的 standard/basic 层级。
		return model.TierPro, true
	default:
		return model.TierFree, false
	}
}

// applyTierEvidence 把层级证据写入快照（含 403 快照，便于前端解释无可用层级的原因）。
func applyTierEvidence(snapshot *model.AccountQuotaSnapshot, parsed loadCodeAssistResult) {
	snapshot.CurrentTierID = parsed.CurrentTierID
	snapshot.PaidTierID = parsed.PaidTierID
	snapshot.PaidTierName = parsed.PaidTierName
	if len(parsed.IneligibleTiers) == 0 {
		return
	}
	tier := parsed.IneligibleTiers[0]
	snapshot.IneligibleTierID = tier.TierID
	snapshot.IneligibleReason = tier.ReasonCode
	snapshot.IneligibleMessage = tier.ReasonMessage
}

// parseQuotaSummaryGroups 解析 retrieveUserQuotaSummary 响应为配额分组。
//
// 1:1 对齐 Kotlin `parseQuotaSummaryGroups(responseText)`：
//   - 汇总中的 Claude / Anthropic / GPT / 3P 共享 claude 模型族，不改变模型目录分类；
//   - 每个分组内按 5h / weekly 窗口归一化。
func parseQuotaSummaryGroups(body string) []model.QuotaGroup {
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return nil
	}

	// 兼容 `{response:{...}}` 包装
	if nested, ok := root["response"].(map[string]any); ok {
		root = nested
	}

	container := root
	if nested, ok := container["quotaSummary"].(map[string]any); ok {
		container = nested
	}
	if nested, ok := container["groups"].(map[string]any); ok {
		container = nested
	}

	byID := map[string]*model.QuotaGroup{}
	order := []string{}
	bucketIDs := make(map[string]bool)

	addBucket := func(groupID, family, displayName string, bucket model.ModelQuotaInfo) {
		group, exists := byID[groupID]
		if !exists {
			label := familyLabel(family)
			if groupID == model.QuotaGroupGeminiArgon {
				label = "Gemini Argon"
				if displayName == familyLabel(family) {
					displayName = label
				}
			}
			group = &model.QuotaGroup{
				ID:          groupID,
				Family:      family,
				Label:       label,
				DisplayName: displayName,
				Buckets:     []model.ModelQuotaInfo{},
			}
			byID[groupID] = group
			order = append(order, groupID)
		}
		if bucket.ID == "" {
			bucket.ID = fmt.Sprintf("%s-%s-%d", groupID, bucket.Window, len(group.Buckets))
		}
		baseID := bucket.ID
		for suffix := 2; bucketIDs[groupID+":"+bucket.ID]; suffix++ {
			bucket.ID = fmt.Sprintf("%s#%d", baseID, suffix)
		}
		bucketIDs[groupID+":"+bucket.ID] = true
		group.Buckets = append(group.Buckets, bucket)
	}

	parseBucket := func(groupID, family, displayName string, obj map[string]any, fallbackWindow model.QuotaWindow) {
		window := quotaSummaryWindow(obj)
		if window == model.QuotaWindowUnknown {
			window = fallbackWindow
		}
		fraction := rawFractionOf(obj)
		addBucket(groupID, family, displayName, model.ModelQuotaInfo{
			ID:                    firstString(obj, "id", "bucketId", "bucket_id"),
			DisplayName:           displayName,
			Family:                strPtr(family),
			Window:                window,
			RemainingFraction:     fraction,
			Percentage:            percentOf(obj),
			ResetTimeIso:          resetTimeIsoOf(obj),
			ResetTimeEpochSeconds: resetEpochOf(obj),
			IsExhausted:           fraction <= 0,
		})
	}

	// 官方形态：groups[] 的族信息可能只出现在展示元数据或 bucket ID 中。
	if groups, ok := container["groups"].([]any); ok {
		for _, entry := range groups {
			obj, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			buckets, ok := obj["buckets"].([]any)
			if !ok {
				continue
			}
			groupMetadata := firstString(obj, "displayName", "label", "title") + " " + firstString(obj, "description") + " " + firstString(obj, "id", "name")
			metadata := groupMetadata
			for _, entry := range buckets {
				if bucket, ok := entry.(map[string]any); ok {
					metadata += " " + firstString(bucket, "bucketId", "bucket_id", "id")
				}
			}
			family := quotaSummaryFamily(metadata)
			if family == "other" || family == "" {
				continue
			}
			displayName := firstString(obj, "displayName", "label", "title")
			if displayName == "" {
				displayName = familyLabel(family)
			}
			for _, entry := range buckets {
				if bucket, ok := entry.(map[string]any); ok {
					// A sibling Argon bucket must not reclassify ordinary Gemini quota.
					bucketMetadata := groupMetadata + " " + firstString(bucket, "bucketId", "bucket_id", "id")
					parseBucket(quotaSummaryGroupID(family, bucketMetadata), family, displayName, bucket, model.QuotaWindowUnknown)
				}
			}
		}
	}

	// 形态 A：`{ "claude": { "fiveHour": {...}, "weekly": {...} }, "gemini": {...} }`
	for key, value := range container {
		obj, ok := value.(map[string]any)
		if !ok {
			continue
		}
		family := quotaSummaryFamily(key)
		if family == "" {
			continue
		}
		groupID := quotaSummaryGroupID(family, key)
		for windowKey, windowValue := range obj {
			windowObj, ok := windowValue.(map[string]any)
			if !ok {
				continue
			}
			window := normalizeWindow(windowKey)
			if window == "" {
				continue
			}
			addBucket(groupID, family, familyLabel(family), model.ModelQuotaInfo{
				ID:                    groupID + "-" + window,
				DisplayName:           familyLabel(family),
				Family:                strPtr(family),
				Window:                window,
				RemainingFraction:     rawFractionOf(windowObj),
				Percentage:            percentOf(windowObj),
				ResetTimeIso:          resetTimeIsoOf(windowObj),
				ResetTimeEpochSeconds: resetEpochOf(windowObj),
				IsExhausted:           rawFractionOf(windowObj) <= 0,
			})
		}
	}

	// 形态 B：`{ "buckets": [ {family, window, remainingFraction, ...}, ... ] }`
	if buckets, ok := container["buckets"].([]any); ok {
		for _, entry := range buckets {
			obj, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			rawFamily := firstString(obj, "family", "modelFamily", "group", "id", "name", "bucketId", "bucket_id")
			family := quotaSummaryFamily(rawFamily)
			if family == "" {
				family = "other"
			}

			displayName := firstString(obj, "displayName", "label", "title")
			if displayName == "" {
				displayName = familyLabel(family)
			}
			// 保留旧 flat buckets 格式未声明窗口时的 5h 默认值。
			metadata := rawFamily + " " + displayName + " " + firstString(obj, "bucketId", "bucket_id", "id", "name")
			parseBucket(quotaSummaryGroupID(family, metadata), family, displayName, obj, model.QuotaWindowFiveHour)
		}
	}

	groups := make([]model.QuotaGroup, 0, len(order))
	for _, groupID := range order {
		groups = append(groups, *byID[groupID])
	}
	return groups
}

func quotaSummaryGroupID(family, metadata string) string {
	if family == "gemini" && strings.Contains(strings.ToLower(metadata), "argon") {
		return model.QuotaGroupGeminiArgon
	}
	return family
}

func quotaSummaryFamily(raw string) string {
	// 与 CMP 一致，Gemini 元数据优先；第三方共享配额只在汇总边界归入 Claude。
	if strings.Contains(strings.ToLower(raw), "gemini") {
		return "gemini"
	}
	family := classifyFamily(raw)
	if family == "gpt" || family == "3p" {
		return "claude"
	}
	return family
}

func quotaSummaryWindow(obj map[string]any) model.QuotaWindow {
	if window := normalizeWindow(firstString(obj, "window", "period", "interval")); window != "" {
		return window
	}
	// 不对 ID 使用数字子串推断，避免模型版本号被误认成配额窗口。
	id := strings.ToLower(firstString(obj, "bucketId", "bucket_id", "id"))
	switch {
	case strings.Contains(id, "weekly"):
		return model.QuotaWindowWeekly
	case strings.Contains(id, "5h"), strings.Contains(id, "fivehour"), strings.Contains(id, "five_hour"):
		return model.QuotaWindowFiveHour
	case strings.Contains(id, "daily"):
		return model.QuotaWindowDaily
	default:
		return model.QuotaWindowUnknown
	}
}

// parseModelQuotas 保留所有对象型模型条目；无 quotaInfo 时不推断额度耗尽。
// 未传 summary 时可按 Argon ID 识别周额度；传入 summary 时仅独立 Argon 组
// 证明独立周池，避免 Ultra 沿用普通 Gemini 池时臆断窗口。
func parseModelQuotas(body string, summaries ...[]model.QuotaGroup) []model.ModelQuotaInfo {
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return nil
	}
	if nested, ok := root["response"].(map[string]any); ok {
		root = nested
	}

	modelsObj, ok := root["models"].(map[string]any)
	if !ok {
		return nil
	}

	argonWeekly := len(summaries) == 0
	if len(summaries) > 0 {
		for _, group := range summaries[0] {
			if group.ID == model.QuotaGroupGeminiArgon {
				argonWeekly = true
				break
			}
		}
	}
	out := make([]model.ModelQuotaInfo, 0, len(modelsObj))
	for modelID, value := range modelsObj {
		obj, ok := value.(map[string]any)
		if !ok {
			continue
		}
		disabled, _ := obj["disabled"].(bool)
		quotaObj, hasQuota := obj["quotaInfo"].(map[string]any)

		modelID = model.NormalizeModelID(modelID)
		displayName := firstString(obj, "displayName", "label")
		if displayName == "" {
			displayName = modelID
		}
		family := classifyFamily(modelID)
		window := model.QuotaWindowFiveHour
		if family == "gemini" && strings.Contains(strings.ToLower(modelID), "argon") && argonWeekly {
			window = model.QuotaWindowWeekly
		}
		if !hasQuota {
			window = model.QuotaWindowUnknown
		}

		out = append(out, model.ModelQuotaInfo{
			ID:                    modelID,
			RuntimeModelID:        model.NormalizeModelID(firstString(obj, "model")),
			DisplayName:           displayName,
			Family:                strPtr(family),
			Window:                window,
			RemainingFraction:     fractionOf(quotaObj),
			Percentage:            percentOf(quotaObj),
			ResetTimeIso:          resetTimeIsoOf(quotaObj),
			ResetTimeEpochSeconds: resetEpochOf(quotaObj),
			IsExhausted:           hasQuota && fractionOf(quotaObj) <= 0,
			Disabled:              disabled,
		})
	}
	return out
}

// classifyFamily 按模型 ID 归类到模型族。
//
// 1:1 对齐 Kotlin 的模型族鲁棒分类（Claude / Gemini / 3P / Anthropic / GPT）。
func classifyFamily(raw string) string {
	lower := strings.ToLower(raw)
	switch {
	case strings.Contains(lower, "claude"), strings.Contains(lower, "anthropic"):
		return "claude"
	case strings.Contains(lower, "gemini"):
		return "gemini"
	case strings.Contains(lower, "gpt"), strings.Contains(lower, "openai"):
		return "gpt"
	case strings.Contains(lower, "3p"), strings.Contains(lower, "third"):
		return "3p"
	case strings.TrimSpace(raw) == "":
		return ""
	default:
		return "other"
	}
}

// familyLabel 返回模型族的展示标签。
func familyLabel(family string) string {
	switch family {
	case "claude":
		return "Claude"
	case "gemini":
		return "Gemini"
	case "gpt":
		return "GPT"
	case "3p":
		return "3P"
	case "other":
		return "Other"
	default:
		return family
	}
}

// normalizeWindow 把多种窗口表示归一化为标准窗口常量。
func normalizeWindow(raw string) model.QuotaWindow {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case lower == "":
		return ""
	case strings.Contains(lower, "5"), strings.Contains(lower, "five"), strings.Contains(lower, "hour"):
		return model.QuotaWindowFiveHour
	case strings.Contains(lower, "week"), strings.Contains(lower, "7"):
		return model.QuotaWindowWeekly
	case strings.Contains(lower, "day"), strings.Contains(lower, "24"):
		return model.QuotaWindowDaily
	default:
		return ""
	}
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

// sortQuotaBuckets 归一化各分组内的窗口顺序：5h 在前，weekly 居中，daily 在后。
func sortQuotaBuckets(groups []model.QuotaGroup) {
	rank := func(w model.QuotaWindow) int {
		switch w {
		case model.QuotaWindowFiveHour:
			return 0
		case model.QuotaWindowWeekly:
			return 1
		case model.QuotaWindowDaily:
			return 2
		default:
			return 3
		}
	}
	for i := range groups {
		buckets := groups[i].Buckets
		sort.SliceStable(buckets, func(a, b int) bool {
			return rank(buckets[a].Window) < rank(buckets[b].Window)
		})
		groups[i].Buckets = buckets
	}
}

// sortModelQuotaWindows 归一化模型池配额列表的窗口顺序。
func sortModelQuotaWindows(list []model.ModelQuotaInfo) {
	rank := func(w model.QuotaWindow) int {
		switch w {
		case model.QuotaWindowFiveHour:
			return 0
		case model.QuotaWindowWeekly:
			return 1
		case model.QuotaWindowDaily:
			return 2
		default:
			return 3
		}
	}
	sort.SliceStable(list, func(a, b int) bool {
		if rank(list[a].Window) != rank(list[b].Window) {
			return rank(list[a].Window) < rank(list[b].Window)
		}
		return list[a].ID < list[b].ID
	})
}

// =========================================================================
// 通用取值辅助
// =========================================================================

func firstString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// fractionOf 从配额对象中提取剩余比例（0.0 ~ 1.0）。
func fractionOf(obj map[string]any) float64 {
	return clamp01(rawFractionOf(obj))
}

// 汇总保留越界比例，交由严格准入拒绝；缺失值按零处理，不能补成健康额度。
func rawFractionOf(obj map[string]any) float64 {
	for _, key := range []string{"remainingFraction", "remaining_fraction", "remaining", "fraction"} {
		if v, ok := obj[key].(float64); ok {
			return v
		}
	}
	for _, key := range []string{"percentage", "percent", "remainingPercent"} {
		if v, ok := obj[key].(float64); ok {
			return v / 100.0
		}
	}
	return 0
}

// percentOf 从配额对象中提取剩余百分比（0 ~ 100）。
func percentOf(obj map[string]any) int {
	for _, key := range []string{"percentage", "percent", "remainingPercent"} {
		if v, ok := obj[key].(float64); ok {
			return clampPercent(int(v))
		}
	}
	return clampPercent(int(fractionOf(obj)*100 + 0.5))
}

// resetTimeIsoOf 提取重置时间的 ISO 字符串。
func resetTimeIsoOf(obj map[string]any) *string {
	for _, key := range []string{"resetTime", "reset_time", "resetsAt", "resetAt"} {
		if v, ok := obj[key].(string); ok && strings.TrimSpace(v) != "" {
			s := strings.TrimSpace(v)
			return &s
		}
	}
	return nil
}

// resetEpochOf 提取重置时间的 Unix 秒。
func resetEpochOf(obj map[string]any) *int64 {
	for _, key := range []string{"resetTimeEpochSeconds", "resetTimeEpoch", "resetTimestamp"} {
		switch v := obj[key].(type) {
		case float64:
			i := int64(v)
			return &i
		case int64:
			return &v
		}
	}
	// 从 ISO 字符串解析
	if iso := resetTimeIsoOf(obj); iso != nil {
		if ts, err := time.Parse(time.RFC3339, *iso); err == nil {
			i := ts.Unix()
			return &i
		}
	}
	return nil
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampPercent(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func strPtr(s string) *string {
	return &s
}

// jsonString 把字符串编码为 JSON 字符串字面量。
func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}
