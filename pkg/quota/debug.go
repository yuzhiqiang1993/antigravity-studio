package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	accountDebugTimeout   = 30 * time.Second
	accountDebugBodyLimit = 2 << 20
	debugReadErrorPrefix  = "读取响应失败: "
)

func IsAccountDebugEndpoint(endpoint string) bool {
	switch endpoint {
	case "loadCodeAssist", "retrieveUserQuotaSummary", "fetchAvailableModels", "streamGenerateContent":
		return true
	default:
		return false
	}
}

// DebugAccountAPI 使用账号专属网络配置，但不生成、保存配额或套餐信息。
// 可选的 targetModel 用于在 streamGenerateContent 时指定待测试的模型；若未指定则自动从账号可用模型中动态挑选。
func (f *Fetcher) DebugAccountAPI(ctx context.Context, account model.AccountInfo, endpoint string, targetModel ...string) *model.AccountAPIDebugResult {
	return f.debugAccountAPI(ctx, account, endpoint, accountDebugTimeout, targetModel...)
}

func (f *Fetcher) debugAccountAPI(ctx context.Context, account model.AccountInfo, endpoint string, timeout time.Duration, targetModel ...string) *model.AccountAPIDebugResult {
	var modelID string
	if len(targetModel) > 0 {
		modelID = strings.TrimSpace(targetModel[0])
	}
	result := &model.AccountAPIDebugResult{AccountID: account.ID, Endpoint: endpoint, Attempts: []model.AccountAPIDebugAttempt{}}
	if !IsAccountDebugEndpoint(endpoint) {
		result.Error = "不支持的调试端点"
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 不修改 Registry 的共享客户端。禁用自动重定向，既防止跨源鉴权泄漏，
	// 也确保每次实际 HTTP 请求都有独立记录。
	client := *f.clientFor(&account)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	token := account.Tokens.AccessToken
	refreshed := false
	refresh := func() error {
		refreshed = true
		if f.tokenRefresh == nil || strings.TrimSpace(account.Tokens.RefreshToken) == "" {
			return errors.New("账号无可用的 token 续期方式")
		}
		newToken, err := f.tokenRefresh(ctx, account.Tokens.RefreshToken)
		if err != nil {
			return fmt.Errorf("token 续期失败: %w", err)
		}
		if strings.TrimSpace(newToken) == "" {
			return errors.New("token 续期返回空 access token")
		}
		token = newToken
		return nil
	}
	if err := ctx.Err(); err != nil {
		result.Error = err.Error()
		return result
	}
	if strings.TrimSpace(token) == "" {
		if err := refresh(); err != nil {
			result.Error = err.Error()
			return result
		}
	}

	request := func(name, body string, fixedUA ...string) (string, error) {
		for {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			targetURL := cloudCodeHosts()[0] + "/v1internal:" + name
			if name == "streamGenerateContent" {
				targetURL += "?alt=sse"
			}
			uaProvider := f.userAgentProvider
			if len(fixedUA) > 0 && fixedUA[0] != "" {
				pinned := fixedUA[0]
				uaProvider = func() string { return pinned }
			}
			attempt := debugPostJSON(ctx, &client, targetURL, name, token, body, uaProvider)
			result.Attempts = append(result.Attempts, attempt)
			if attempt.StatusCode == http.StatusUnauthorized && !refreshed && ctx.Err() == nil {
				if err := refresh(); err != nil {
					return "", err
				}
				continue
			}
			if attempt.Error != "" {
				return "", errors.New(attempt.Error)
			}
			return attempt.Body, nil
		}
	}

	body, err := request("loadCodeAssist", `{"metadata":{"ideType":"ANTIGRAVITY"}}`)
	if err != nil {
		result.Error = "loadCodeAssist 失败: " + err.Error()
		return result
	}
	if endpoint == "loadCodeAssist" {
		return result
	}
	project, err := parseDebugProject(body)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	requestBody, resolvedUA, err := buildDebugRequestBody(endpoint, project, modelID, func(name, reqBody string) (string, error) {
		return request(name, reqBody)
	}, f.userAgentProvider)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if _, err := request(endpoint, string(requestBody), resolvedUA); err != nil {
		result.Error = endpoint + " 失败: " + err.Error()
	}
	return result
}

func buildDebugRequestBody(
	endpoint, project, modelID string,
	request func(string, string) (string, error),
	uaProvider func() string,
) ([]byte, string, error) {
	if endpoint == "fetchAvailableModels" {
		return []byte(network.BuildFetchAvailableModelsRequestBody(project)), "", nil
	}
	if endpoint != "streamGenerateContent" {
		raw, err := json.Marshal(map[string]string{"project": project})
		return raw, "", err
	}
	ua, uaErr := network.ResolveCloudCodeUserAgentStrict(uaProvider)
	if uaErr != nil {
		return nil, "", uaErr
	}
	probeModel := modelID
	if probeModel == "" {
		// 未指定目标模型时，前置调用 fetchAvailableModels 动态解析此账号实际可用模型
		modelsRespBody, err := request("fetchAvailableModels", network.BuildFetchAvailableModelsRequestBody(project))
		if err == nil {
			parsedModels := parseModelQuotas(modelsRespBody)
			probeModel = selectProbeModel(parsedModels)
		}
		if probeModel == "" {
			return nil, "", errors.New("未获取到可用于推理探测的活跃官方模型，请先同步模型目录或手动指定调试模型")
		}
	}
	payload, err := network.BuildOfficialProbePayload(project, probeModel, "hi", ua)
	return payload, ua, err
}

func parseDebugProject(body string) (string, error) {
	var root struct {
		Project json.RawMessage `json:"cloudaicompanionProject"`
	}
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return "", errors.New("loadCodeAssist 前置响应不是有效 JSON，无法解析 cloudaicompanionProject")
	}
	var project string
	if json.Unmarshal(root.Project, &project) != nil {
		var object struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(root.Project, &object) == nil {
			project = object.ID
		}
	}
	project = strings.TrimSpace(project)
	if project == "" {
		return "", errors.New("loadCodeAssist 前置响应缺少有效 cloudaicompanionProject，未请求目标端点")
	}
	return project, nil
}

func debugPostJSON(ctx context.Context, client *http.Client, target, endpoint, token, body string, provider ...func() string) (attempt model.AccountAPIDebugAttempt) {
	attempt = model.AccountAPIDebugAttempt{Endpoint: endpoint, URL: target, Method: http.MethodPost, RequestBody: body}
	start := time.Now()
	defer func() { attempt.DurationMs = time.Since(start).Milliseconds() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		attempt.Error = err.Error()
		return
	}
	if req.URL.User != nil {
		attempt.Error = "上游 host 配置不允许 URL 用户凭据"
		req.URL.User = nil
		attempt.URL = req.URL.String()
		return
	}
	ua, uaErr := network.ResolveCloudCodeUserAgentStrict(provider...)
	if uaErr != nil {
		attempt.Error = uaErr.Error()
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Content-Type", "application/json")
	if endpoint == "streamGenerateContent" {
		req.Header.Set("Accept", "text/event-stream")
	}
	if dump, dumpErr := httputil.DumpRequestOut(req, false); dumpErr == nil {
		if _, headers, ok := strings.Cut(string(dump), "\r\n"); ok {
			attempt.RequestHeaders = strings.TrimSuffix(headers, "\r\n\r\n")
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		attempt.Error = err.Error()
		return
	}
	defer resp.Body.Close()
	attempt.StatusCode = resp.StatusCode
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, accountDebugBodyLimit+1))
	if len(data) > accountDebugBodyLimit {
		attempt.Truncated = true
		data = data[:accountDebugBodyLimit]
	}
	attempt.Body = string(data)
	switch {
	case readErr != nil:
		attempt.Error = debugReadErrorPrefix + readErr.Error()
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		attempt.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			attempt.Error += "（调试请求禁止自动重定向）"
		}
	case attempt.Truncated:
		attempt.Error = "响应超过 2 MiB，已截断"
	}
	return
}
