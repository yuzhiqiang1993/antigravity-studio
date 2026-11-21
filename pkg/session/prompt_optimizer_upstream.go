package session

import (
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
	cloudCodeDefaultBaseURL       = network.DefaultCloudCodeBaseURL
	cloudCodeStreamGenerateSuffix = "/v1internal:streamGenerateContent?alt=sse"
	cloudCodeDefaultProjectID     = network.DefaultCloudCodeProjectID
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

func callCloudCodeOptimize(
	ctx context.Context,
	endpoint string,
	account *model.AccountInfo,
	projectID string,
	modelID string,
	systemPrompt string,
	userInput string,
	client *http.Client,
	optReq PromptOptimizeRequest,
) (string, error) {
	return callCloudCodeAuxiliaryText(
		ctx,
		endpoint,
		account,
		projectID,
		modelID,
		client,
		AuxiliaryTextRequest{
			ModelID:      modelID,
			SystemPrompt: systemPrompt,
			UserInput:    userInput,
			Language:     optReq.Language,
			OnAttempt:    optReq.OnAttempt,
		},
		promptOptimizeAuxiliarySpec,
		func(respBytes []byte) (string, error) {
			cleaned := CleanOptimizedPrompt(extractOptimizeResponseText(respBytes))
			if cleaned == "" {
				return "", fmt.Errorf("%s", optimizeText(optReq.Language, "未能从模型响应中解析出有效优化提示词", "Failed to parse an optimized prompt from model response"))
			}
			return cleaned, nil
		},
	)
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
		return raw[:titleResponseMaxBytes], fmt.Errorf(optimizeText(lang, "%s超过 %d 字节上限", "%s exceeded %d bytes limit"), overflowPrefix, titleResponseMaxBytes)
	}
	return raw, err
}

func postCloudCodeJSON(ctx context.Context, client *http.Client, endpoint, token string, bodyBytes []byte, sse bool, lang string) ([]byte, error) {
	return postCloudCodeJSONAttemptWithAction(ctx, client, endpoint, token, bodyBytes, sse, lang, "提示词优化", "Prompt optimization", nil)
}
