// Package quota 实现账号实时配额抓取。
//
//  1. 通过 `loadCodeAssist` 精确解析项目 ID、订阅层级与 Google One AI 积分；
//  2. 通过 `retrieveUserQuotaSummary` 传入 `{"project": projectId}` 拉取双模型（Claude/Gemini）5 小时与周额度；
//  3. 通过 `fetchAvailableModels` 获取细分模型池列表；
//  4. 具备 Token 401 自动检测与续期重试容错。
package quota

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	// fetchTimeout 单次上游请求超时
	fetchTimeout = 30 * time.Second

	maxQuotaResponseBytes = 8 << 20

	// backgroundTierSyncTTL 后台自动轮询复用已缓存真实 projectID 与订阅层级元数据的窗口。
	backgroundTierSyncTTL = 6 * time.Hour
)

var errProjectWrite = errors.New("写回账号项目失败")

// TokenRefreshFunc 令牌续期回调：沿用请求 context，返回新的 accessToken。
type TokenRefreshFunc func(ctx context.Context, refreshToken string) (string, error)

// Fetcher 账号配额抓取器。
type Fetcher struct {
	httpClient *http.Client
	// clientRegistry 账号级专属网络客户端注册表：
	// 账号配置了专属代理时按代理隔离连接池，否则回退全局单例。
	clientRegistry      *network.Registry
	tokenRefresh        TokenRefreshFunc
	userAgentProvider   func() string
	onProjectIDResolved network.ProjectIDWriter
	tierSyncMu          sync.Mutex
	tierSyncedAt        map[string]time.Time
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

// SetProjectIDResolvedCallback 注册真实 cloudaicompanionProject 解析完成后的持久化回调。
func (f *Fetcher) SetProjectIDResolvedCallback(fn network.ProjectIDWriter) {
	if f != nil {
		f.onProjectIDResolved = fn
	}
}

// clientFor 返回该账号生效的 HTTP 客户端。
//
// 配额拉取属于短请求链路，走 apiClient。
func (f *Fetcher) clientFor(account *model.AccountInfo) *http.Client {
	if f.clientRegistry == nil {
		return f.httpClient
	}
	return f.clientRegistry.GetAPIClient(account)
}

// cloudCodeBaseURL 返回待请求的单一官方基地址（环境变量优先，回退默认 daily 地址）。
func cloudCodeBaseURL() string {
	return network.EffectiveCloudCodeBaseURL()
}

// FetchAccountQuota 拉取单个账号的实时配额快照。
//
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

	// 预检：如果 token 为空、为宿主占位令牌或即将过期（60 秒内），优先续期
	var preflightRefreshErr error
	if account.Tokens.IsExpiringSoon(60) && account.Tokens.RefreshToken != "" && f.tokenRefresh != nil {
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
			if !model.IsPermanentTokenRefreshError(preflightRefreshErr) {
				return nil, model.MarkTransientTokenRefreshError(fmt.Errorf("Access Token 续签暂不可用: %w", preflightRefreshErr))
			}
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

		if errors.Is(err, errProjectWrite) {
			return nil, err
		}
		isUnauthorized := strings.Contains(err.Error(), "401") ||
			strings.Contains(strings.ToUpper(err.Error()), "UNAUTHENTICATED")

		if !isUnauthorized {
			return nil, err
		}

		// 旧 token 被拒绝后，无论续签在抓取前还是抓取后失败，都保留续签原因。
		refreshErr := preflightRefreshErr
		if !attemptedRefresh && f.tokenRefresh != nil && account.Tokens.RefreshToken != "" {
			attemptedRefresh = true
			var newToken string
			newToken, refreshErr = f.tokenRefresh(ctx, account.Tokens.RefreshToken)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if refreshErr == nil && newToken != "" {
				token = newToken
				continue
			}
		}
		if refreshErr != nil {
			if !model.IsPermanentTokenRefreshError(refreshErr) {
				return nil, model.MarkTransientTokenRefreshError(fmt.Errorf("Access Token 续签暂不可用: %w", refreshErr))
			}
			return nil, fmt.Errorf("%w；续签失败: %w", err, refreshErr)
		}
		return nil, err
	}
}

func (f *Fetcher) recordTierSynced(accountID string, at time.Time) {
	if f == nil || strings.TrimSpace(accountID) == "" {
		return
	}
	f.tierSyncMu.Lock()
	if f.tierSyncedAt == nil {
		f.tierSyncedAt = make(map[string]time.Time)
	}
	f.tierSyncedAt[accountID] = at
	f.tierSyncMu.Unlock()
}

func (f *Fetcher) tierRecentlySynced(accountID string, existing *model.AccountQuotaSnapshot, now time.Time) bool {
	if f != nil && strings.TrimSpace(accountID) != "" {
		f.tierSyncMu.Lock()
		syncedAt := f.tierSyncedAt[accountID]
		f.tierSyncMu.Unlock()
		if !syncedAt.IsZero() {
			return now.Sub(syncedAt) < backgroundTierSyncTTL
		}
	}
	if existing != nil && existing.FetchedAt > 0 {
		return now.Sub(time.UnixMilli(existing.FetchedAt)) < backgroundTierSyncTTL
	}
	return false
}

// executeQuotaFetch 执行三阶段抓取：loadCodeAssist → retrieveUserQuotaSummary → fetchAvailableModels。
// 后台自动轮询命中有效缓存 projectID 与近期套餐元数据时可跳过阶段 1，遇项目失效(400/404)自动回退补查。
func (f *Fetcher) executeQuotaFetch(ctx context.Context, account model.AccountInfo, token string) (*model.AccountQuotaSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	client := f.clientFor(&account)
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("缺少有效的 Access Token")
	}

	q := quotaFetch{
		fetcher:   f,
		client:    client,
		account:   account,
		token:     token,
		projectID: strings.TrimSpace(account.CloudCodeProjectID),
		lead:      loadCodeAssistResult{Tier: model.TierFree},
	}
	existing := backgroundTierReuseSnapshot(ctx)
	if q.canSkipLoadTier(existing) {
		q.seedLeadFromSnapshot(existing)
		q.skippedLoadTier = true
		if snap, err := q.runQuotaStages(ctx); snap != nil || err != nil {
			if !q.shouldFallbackToLoadTier(ctx, snap, err) {
				return snap, err
			}
			// 跳过阶段 1 后下游提示项目无效，清空状态并自动回退执行完整三阶段。
			q.resetForFullLoadTier()
		} else {
			return q.finish(ctx)
		}
	}
	if snapshot, err := q.loadTier(ctx); snapshot != nil || err != nil {
		return snapshot, err
	}
	if snapshot, err := q.runQuotaStages(ctx); snapshot != nil || err != nil {
		return snapshot, err
	}
	return q.finish(ctx)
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
	ua, err := network.ResolveCloudCodeUserAgentStrict(f.userAgentProvider)
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBufferString(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", ua)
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

// hasValidationChallengeMarker 在排除明确的 scope 错误后判断是否需要安全验证。
func hasValidationChallengeMarker(body string) bool {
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
