package catalog

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// maxCatalogResponseBytes 限制单个上游响应，避免异常响应撑爆内存。
const (
	maxCatalogResponseBytes = network.MaxCatalogResponseBytes
	catalogRetryBackoff     = 150 * time.Millisecond
)

func waitCatalogRetry(ctx context.Context, attempt int) error {
	if attempt > 0 {
		return nil
	}
	timer := time.NewTimer(catalogRetryBackoff)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// HTTPDoer 执行目录探针的上游 HTTP 请求。
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

func evictDoerIdleConnections(doer HTTPDoer) {
	if closer, ok := doer.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

// FetchOptions 拉取官方模型所需的运行时参数。
type FetchOptions struct {
	HTTPClient          HTTPDoer
	Source              Source
	ProjectID           string
	OnProjectIDResolved func(string) error
	// AccessToken 当前账号的访问令牌
	AccessToken string
	// RefreshToken 当前账号的刷新令牌（可选，用于 401 自动续期）
	RefreshToken string
	// ExpiryTimestamp 令牌过期时间（兼容 Unix 秒与毫秒）
	ExpiryTimestamp int64
	// TokenRefresh 令牌续期回调，沿用请求 context，返回新的 accessToken
	TokenRefresh func(ctx context.Context, refreshToken string) (string, error)
	// ExcludedModelIDs 需要剔除的模型 ID 集合
	ExcludedModelIDs []string
}

// FetchResult 一次官方模型拉取的结果。
type FetchResult struct {
	Models      []model.OfficialCatalogModel
	ProjectID   string
	UsedHost    string
	RefreshedIn bool
}

// Fetch 基于账号凭据拉取官方模型列表，并将 context 绑定到全部上游请求。
func (p *Probe) Fetch(ctx context.Context, opts FetchOptions) (*FetchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.AccessToken) == "" && strings.TrimSpace(opts.RefreshToken) == "" {
		return nil, network.AccountAuthError("当前账号暂无可用认证凭据")
	}

	// 项目查询与目录请求共用同一份编辑器构建，不能随全局来源切换或借用其他宿主。
	provider := p.userAgentProvider
	if host := model.NormalizeOfficialCatalogHostType(opts.Source.Host); host == model.HostTypeIDE || host == model.HostTypeExtension {
		build := opts.Source.EditorBuild
		if build.Version == "" {
			return nil, network.ErrCloudCodeUserAgentUnavailable
		}
		provider = func() string {
			return network.CloudCodeUserAgentWithBuild(build.Version, build.Subclient, build.BuildCL)
		}
	}
	token := opts.AccessToken
	attemptedRefresh := false
	refreshedIn := false

	// 预检：如果 token 为空、为宿主占位令牌或即将过期（60 秒内），优先尝试刷新
	tokens := model.OAuthTokens{
		AccessToken:     token,
		RefreshToken:    opts.RefreshToken,
		ExpiryTimestamp: opts.ExpiryTimestamp,
	}
	if tokens.IsExpiringSoon(model.TokenRefreshSkewSeconds) && opts.RefreshToken != "" && opts.TokenRefresh != nil {
		attemptedRefresh = true
		newToken, err := opts.TokenRefresh(ctx, opts.RefreshToken)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if err == nil && newToken != "" {
			token = newToken
			refreshedIn = true
		} else if err != nil && model.IsPermanentTokenRefreshError(err) {
			return nil, err
		}
	}

	if strings.TrimSpace(token) == "" {
		return nil, network.AccountAuthError("无法获取有效的 Access Token，请检查账号状态")
	}

	for {
		client := opts.HTTPClient
		if client == nil {
			client = p.httpClient
		}
		worker := NewProbeWithHTTPDoer(p.projects, client, provider)
		result, err := worker.executeFetch(ctx, token, opts.ProjectID, opts.OnProjectIDResolved, opts.ExcludedModelIDs)
		if err == nil {
			if err := p.commitWorkerCatalog(worker, opts.Source); err != nil {
				return nil, err
			}
			result.RefreshedIn = refreshedIn
			return result, nil
		}

		isUnauthorized := errors.Is(err, errUnauthorized)

		// 遇到 401 且未刷新过时，自动刷新一次重试
		if isUnauthorized && !attemptedRefresh && opts.TokenRefresh != nil && opts.RefreshToken != "" {
			attemptedRefresh = true
			newToken, refreshErr := opts.TokenRefresh(ctx, opts.RefreshToken)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if refreshErr == nil && newToken != "" {
				token = newToken
				refreshedIn = true
				continue
			}
			if refreshErr != nil && model.IsPermanentTokenRefreshError(refreshErr) {
				return nil, refreshErr
			}
		}

		return nil, err
	}
}

// executeFetch 执行一次完整的 loadCodeAssist + fetchAvailableModels 流程。
func (p *Probe) executeFetch(ctx context.Context, token, initialProjectID string, onProjectIDResolved func(string) error, excludedModelIDs []string) (*FetchResult, error) {
	host := network.EffectiveCloudCodeBaseURL()
	projectID, err := p.resolveProjectID(ctx, host, token, strings.TrimSpace(initialProjectID), onProjectIDResolved)
	if err != nil {
		return nil, err
	}
	return p.fetchCatalogModels(ctx, host, token, projectID, excludedModelIDs)
}

func (p *Probe) resolveProjectID(ctx context.Context, host, token, initialProjectID string, onProjectIDResolved func(string) error) (string, error) {
	if initialProjectID != "" {
		return initialProjectID, nil
	}
	url := host + network.CloudCodeLoadCodeAssistPath
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			if err := waitCatalogRetry(ctx, attempt-1); err != nil {
				return "", err
			}
		}
		body, status, err := p.postJSON(ctx, url, token, `{"metadata":{"ideType":"ANTIGRAVITY"}}`)
		if err != nil {
			if errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) {
				return "", err
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}
			evictDoerIdleConnections(p.httpClient)
			lastErr = err
			continue
		}
		if status == http.StatusUnauthorized {
			return "", errUnauthorized
		}
		if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
			if nodeErr := network.DescribeUpstreamHTTPFailure("loadCodeAssist", status, body); nodeErr != nil {
				lastErr = nodeErr
			} else {
				lastErr = &network.HTTPStatusError{StatusCode: status, Cause: fmt.Errorf("官方接口 loadCodeAssist 返回 HTTP %d", status)}
			}
			break
		}
		if status >= 200 && status < 300 {
			if !network.IsLikelyJSONObject(body) {
				lastErr = &network.UpstreamNodeError{
					Kind:       model.UpstreamHealthProxyIntercepted,
					StatusCode: status,
					Detail:     "官方接口 loadCodeAssist 响应不是有效 JSON，当前代理可能存在拦截",
				}
				continue
			}
			pid := network.ParseCloudCodeProjectID([]byte(body))
			if pid == "" {
				if reason, blocked := extractLoadCodeAssistIneligibleLocation(body); blocked {
					return "", &network.UpstreamNodeError{
						Kind:       model.UpstreamHealthLocationUnsupported,
						StatusCode: status,
						Detail:     fmt.Sprintf("当前代理节点所在地区不支持 Antigravity 服务（%s）", reason),
					}
				}
				onboarded, onboardErr := p.onboardMissingProject(ctx, host, token, body)
				if onboardErr != nil {
					return "", onboardErr
				}
				pid = onboarded
			}
			if onProjectIDResolved != nil {
				if err := onProjectIDResolved(pid); err != nil {
					return "", err
				}
			}
			return pid, nil
		}
		if nodeErr := network.DescribeUpstreamHTTPFailure("loadCodeAssist", status, body); nodeErr != nil {
			lastErr = nodeErr
		} else {
			lastErr = &network.HTTPStatusError{StatusCode: status, Cause: fmt.Errorf("官方接口 loadCodeAssist 返回 HTTP %d", status)}
		}
	}
	if lastErr != nil {
		return "", lastErr
	}
	return "", network.ErrMissingCloudCodeProjectID
}

func (p *Probe) onboardMissingProject(ctx context.Context, host, token, loadBody string) (string, error) {
	ua, uaErr := network.ResolveCloudCodeUserAgentStrict(p.userAgentProvider)
	if uaErr != nil {
		return "", uaErr
	}
	pid, err := p.projects.TryAutoOnboardFromLoadCodeAssist(ctx, p.httpClient, host, token, ua, []byte(loadBody))
	if err == nil {
		return pid, nil
	}
	if httpErr, ok := network.IsCloudCodeProjectHTTPError(err); ok {
		if httpErr.StatusCode == http.StatusUnauthorized {
			return "", errUnauthorized
		}
		if nodeErr := network.DescribeUpstreamHTTPFailure("onboardUser", httpErr.StatusCode, httpErr.Body); nodeErr != nil {
			return "", nodeErr
		}
	}
	return "", err
}

func (p *Probe) fetchCatalogModels(ctx context.Context, host, token, projectID string, excludedModelIDs []string) (*FetchResult, error) {
	// 请求 fetchAvailableModels 获取官方模型列表（与宿主一致仅传 project，避免 CCPA 返回 400 INVALID_ARGUMENT）
	url := host + network.CloudCodeFetchAvailableModelsPath
	reqBody := network.BuildFetchAvailableModelsRequestBody(projectID)
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			if err := waitCatalogRetry(ctx, attempt-1); err != nil {
				return nil, err
			}
		}
		body, status, err := p.postJSON(ctx, url, token, reqBody)
		if err != nil {
			if errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) {
				return nil, err
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			evictDoerIdleConnections(p.httpClient)
			lastErr = err
			continue
		}
		if status == http.StatusUnauthorized {
			return nil, errUnauthorized
		}
		if status < 200 || status >= 300 {
			log.Printf("[CatalogProbe] fetchAvailableModels 失败 (%s HTTP %d, attempt=%d): %s",
				host, status, attempt+1, network.SummarizeCloudCodeErrorBody(body, 200))
			if nodeErr := network.DescribeUpstreamHTTPFailure("fetchAvailableModels", status, body); nodeErr != nil {
				lastErr = nodeErr
			} else {
				lastErr = &network.HTTPStatusError{StatusCode: status, Cause: fmt.Errorf("官方接口返回 HTTP %d", status)}
			}
			if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
				break
			}
			continue
		}
		if !network.IsLikelyJSONObject(body) {
			lastErr = &network.UpstreamNodeError{
				Kind:       model.UpstreamHealthProxyIntercepted,
				StatusCode: status,
				Detail:     "官方接口 fetchAvailableModels 返回非 JSON 响应，当前代理可能存在拦截",
			}
			continue
		}

		applied, applyErr := p.applyRawCatalog(body, excludedModelIDs, false)
		if applyErr != nil {
			lastErr = applyErr
			continue
		}
		if !applied {
			lastErr = &network.UpstreamNodeError{
				Kind:   model.UpstreamHealthCatalogIncomplete,
				Detail: "官方接口未返回任何可用模型",
			}
			continue
		}

		return &FetchResult{
			Models:    p.Models(),
			ProjectID: projectID,
			UsedHost:  host,
		}, nil
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("拉取官方模型失败")
	}
	return nil, lastErr
}

var errUnauthorized = errors.New("HTTP 401 Unauthorized: Access Token 已失效")

// postJSON 向上游发送一次 JSON POST 请求，返回响应体、状态码与错误。
func (p *Probe) postJSON(ctx context.Context, url, token, body string) (string, int, error) {
	ua, uaErr := network.ResolveCloudCodeUserAgentStrict(p.userAgentProvider)
	if uaErr != nil {
		return "", 0, uaErr
	}
	return network.PostLimitedBearerJSON(ctx, p.httpClient, url, token, ua, body, maxCatalogResponseBytes, "官方接口响应超过 %d 字节限制")
}
