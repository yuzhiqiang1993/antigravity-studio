package session

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	cloudCodeDefaultBaseURL       = "https://daily-cloudcode-pa.googleapis.com"
	cloudCodeStreamGenerateSuffix = "/v1internal:streamGenerateContent?alt=sse"
	cloudCodeDefaultProjectID     = "cloudaicompanion-enterprise"
	promptOptimizeMaxOutputTokens = 4096
)

var optimizeProjectIDCache sync.Map

func resolveOptimizeEndpoint(rawEndpoint string) (endpoint string, baseURL string) {
	endpoint = strings.TrimSpace(rawEndpoint)
	if endpoint == "" {
		endpoint = cloudCodeDefaultBaseURL + cloudCodeStreamGenerateSuffix
	}
	return endpoint, resolveCloudCodeBaseURL(endpoint)
}

func resolveAccountOptimizeClient(req PromptOptimizeRequest, fallback *http.Client, acc *model.AccountInfo) *http.Client {
	if req.ClientForAccount != nil && acc != nil {
		if c := req.ClientForAccount(acc); c != nil {
			return c
		}
	}
	return fallback
}

func isOptimizeAccountLevelError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"http 401", "http 403", "http 429", "http 500", "http 502", "http 503",
		"resource_exhausted", "quota", "unauthorized", "permission_denied",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func resolveCloudCodeBaseURL(endpoint string) string {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return cloudCodeDefaultBaseURL
	}
	return u.Scheme + "://" + u.Host
}

func resolveOptimizeProjectID(
	ctx context.Context,
	account *model.AccountInfo,
	baseURL string,
	client *http.Client,
	lang string,
) string {
	if account == nil || strings.TrimSpace(account.Tokens.AccessToken) == "" {
		return ""
	}
	accKey := strings.TrimSpace(account.Profile.Email)
	if accKey == "" {
		accKey = strings.TrimSpace(account.ID)
	}
	cacheKey := strings.TrimRight(baseURL, "/") + "|" + accKey
	if accKey != "" {
		if cached, ok := optimizeProjectIDCache.Load(cacheKey); ok {
			if proj, ok := cached.(string); ok && proj != "" {
				return proj
			}
		}
	}
	loadCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	loadRaw, err := postCloudCodeJSON(
		loadCtx,
		client,
		strings.TrimRight(baseURL, "/")+"/v1internal:loadCodeAssist",
		account.Tokens.AccessToken,
		[]byte(`{"metadata":{"ideType":"ANTIGRAVITY"}}`),
		false,
		lang,
	)
	if err == nil {
		var loadResp struct {
			Project json.RawMessage `json:"cloudaicompanionProject"`
		}
		if json.Unmarshal(loadRaw, &loadResp) == nil && len(loadResp.Project) > 0 {
			var projectID string
			if json.Unmarshal(loadResp.Project, &projectID) != nil {
				var projObj struct {
					ID string `json:"id"`
				}
				if json.Unmarshal(loadResp.Project, &projObj) == nil {
					projectID = projObj.ID
				}
			}
			if projectID = strings.TrimSpace(projectID); projectID != "" {
				if accKey != "" {
					optimizeProjectIDCache.Store(cacheKey, projectID)
				}
				return projectID
			}
		}
	}
	return cloudCodeDefaultProjectID
}

func discoverAccountOptimizeModels(
	ctx context.Context,
	account *model.AccountInfo,
	baseURL string,
	client *http.Client,
	lang string,
) (string, []string, error) {
	if account == nil || strings.TrimSpace(account.Tokens.AccessToken) == "" {
		return "", nil, fmt.Errorf("%s", optimizeText(lang, "账号凭据无效", "Invalid account credentials"))
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = cloudCodeDefaultBaseURL
	}

	projectID := resolveOptimizeProjectID(ctx, account, baseURL, client, lang)
	fetchReq, _ := json.Marshal(map[string]string{"project": projectID})
	fetchCtx, cancelFetch := context.WithTimeout(ctx, 2500*time.Millisecond)
	modelsRaw, err := postCloudCodeJSON(fetchCtx, client, baseURL+"/v1internal:fetchAvailableModels", account.Tokens.AccessToken, fetchReq, false, lang)
	cancelFetch()
	if err != nil {
		return projectID, nil, err
	}

	var parsed struct {
		Models map[string]struct {
			DisplayName string `json:"displayName"`
			Disabled    bool   `json:"disabled"`
			IsInternal  bool   `json:"isInternal"`
			QuotaInfo   *struct {
				RemainingFraction *float64 `json:"remainingFraction"`
			} `json:"quotaInfo"`
		} `json:"models"`
	}
	if err := json.Unmarshal(modelsRaw, &parsed); err != nil {
		return projectID, nil, fmt.Errorf(optimizeText(lang, "无法解析可用模型列表: %w", "Failed to parse available models: %w"), err)
	}

	candidates := make([]string, 0, len(parsed.Models))
	for id, meta := range parsed.Models {
		if meta.Disabled || meta.IsInternal || model.HasNonTextTitleModality(id, meta.DisplayName) {
			continue
		}
		if meta.QuotaInfo != nil && meta.QuotaInfo.RemainingFraction != nil && *meta.QuotaInfo.RemainingFraction <= 0 {
			continue
		}
		candidates = append(candidates, id)
	}
	return projectID, SelectPromptOptimizeModels("", candidates, nil, account.ID), nil
}

func callCloudCodeOptimize(
	ctx context.Context,
	endpoint string,
	account *model.AccountInfo,
	projectID string,
	modelID string,
	systemPrompt string,
	userInput string,
	client *http.Client,
	lang string,
) (string, error) {
	genConfig := map[string]any{
		"candidateCount":  1,
		"maxOutputTokens": promptOptimizeMaxOutputTokens,
		"temperature":     0.3,
	}
	lowerModel := strings.ToLower(strings.TrimSpace(modelID))
	if (strings.Contains(lowerModel, "gemini-3") || strings.Contains(lowerModel, "gemini-4")) && !strings.Contains(lowerModel, "lite") {
		genConfig["thinkingConfig"] = map[string]any{
			"thinkingLevel": "LOW",
		}
	} else if strings.Contains(lowerModel, "gemini-2.5") && strings.Contains(lowerModel, "flash") {
		genConfig["thinkingConfig"] = map[string]any{
			"thinkingBudget": 0,
		}
	}

	payload := map[string]any{
		"model": modelID,
		"request": map[string]any{
			"model": modelID,
			"systemInstruction": map[string]any{
				"parts": []map[string]string{{"text": systemPrompt}},
			},
			"contents": []map[string]any{
				{
					"role":  "user",
					"parts": []map[string]string{{"text": userInput}},
				},
			},
			"generationConfig": genConfig,
		},
	}
	if strings.TrimSpace(projectID) != "" {
		payload["project"] = strings.TrimSpace(projectID)
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	wantSSE := strings.Contains(strings.ToLower(endpoint), "streamgeneratecontent")
	respBytes, err := postCloudCodeJSON(ctx, client, endpoint, account.Tokens.AccessToken, bodyBytes, wantSSE, lang)
	if err != nil {
		return "", err
	}

	cleaned := CleanOptimizedPrompt(extractOptimizeResponseText(respBytes))
	if cleaned == "" {
		return "", fmt.Errorf("%s", optimizeText(lang, "未能从模型响应中解析出有效优化提示词", "Failed to parse an optimized prompt from model response"))
	}
	return cleaned, nil
}

func allowOptimizeFinishReason(reason string) bool {
	switch reason {
	case "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
		return false
	default:
		return true
	}
}

func extractOptimizeResponseText(respBytes []byte) string {
	trimmed := strings.TrimSpace(string(respBytes))
	if trimmed == "" {
		return ""
	}
	if text, ok := extractGeminiResponseText(trimmed, allowOptimizeFinishReason); ok {
		return text
	}
	if strings.HasPrefix(trimmed, "{") {
		if content := extractChatCompletionContent(respBytes); content != "" {
			return content
		}
	}
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") {
		return trimmed
	}
	return ""
}

func readOptimizeBodyWithLimit(body io.Reader, overflowPrefix, lang string) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(body, titleResponseMaxBytes+1))
	if len(raw) > titleResponseMaxBytes {
		return nil, fmt.Errorf(optimizeText(lang, "%s超过 %d 字节上限", "%s exceeded %d bytes limit"), overflowPrefix, titleResponseMaxBytes)
	}
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func postCloudCodeJSON(ctx context.Context, client *http.Client, endpoint, token string, bodyBytes []byte, sse bool, lang string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	if sse {
		req.Header.Set("Accept", "text/event-stream, application/json")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	ua := strings.TrimSpace(network.DefaultCloudCodeHostUserAgent())
	if ua == "" {
		ua = "antigravity/2.30.0"
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("X-Goog-Api-Client", "antigravity-cockpit")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf(optimizeText(lang, "提示词优化请求失败: %w", "Prompt optimization request failed: %w"), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		const maxErrorBytes = 1024
		rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
		return nil, fmt.Errorf(optimizeText(lang, "上游返回 HTTP %d: %s", "Upstream returned HTTP %d: %s"), resp.StatusCode, strings.TrimSpace(string(rawErr)))
	}

	return readOptimizeBodyWithLimit(resp.Body, optimizeText(lang, "提示词优化响应", "Prompt optimization response"), lang)
}

func callChatCompletionsOptimize(
	ctx context.Context,
	baseURL string,
	modelID string,
	systemPrompt string,
	userInput string,
	client *http.Client,
	lang string,
) (string, error) {
	body, err := json.Marshal(chatCompletionsRequest{
		Model: modelID,
		Messages: []chatCompletionsMsg{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userInput},
		},
		Temperature: 0.3,
		MaxTokens:   promptOptimizeMaxOutputTokens,
		Stream:      false,
	})
	if err != nil {
		return "", err
	}

	endpoint := strings.TrimRight(baseURL, "/") + "/v1/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf(optimizeText(lang, "本地代理提示词优化请求失败: %w", "Local proxy optimization request failed: %w"), err)
	}
	defer resp.Body.Close()

	raw, err := readOptimizeBodyWithLimit(resp.Body, optimizeText(lang, "本地代理提示词优化响应", "Local proxy optimization response"), lang)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf(optimizeText(lang, "本地代理返回 HTTP %d: %s", "Local proxy returned HTTP %d: %s"), resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	content := extractChatCompletionContent(raw)
	if content == "" {
		return "", fmt.Errorf("%s", optimizeText(lang, "本地代理响应中没有可用优化内容", "Local proxy response has no usable optimization content"))
	}
	cleaned := CleanOptimizedPrompt(content)
	if cleaned == "" {
		return "", fmt.Errorf("%s", optimizeText(lang, "未能从本地代理响应中解析出有效优化提示词", "Failed to parse an optimized prompt from local proxy response"))
	}
	return cleaned, nil
}
