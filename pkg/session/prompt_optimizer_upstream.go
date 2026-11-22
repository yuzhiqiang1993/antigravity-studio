package session

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	cloudCodeDefaultBaseURL       = network.DefaultCloudCodeBaseURL
	cloudCodeStreamGenerateSuffix = "/v1internal:streamGenerateContent?alt=sse"
	promptOptimizeMaxOutputTokens = 4096
)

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
	writeProject network.ProjectIDWriter,
) (string, error) {
	if account == nil || strings.TrimSpace(account.Tokens.AccessToken) == "" {
		return "", fmt.Errorf("解析真实 cloudaicompanionProject 失败: 缺少可用账号或凭据")
	}
	return network.ResolveCloudCodeProjectID(
		ctx,
		client,
		baseURL,
		*account,
		account.Tokens.AccessToken,
		nil,
		writeProject,
	)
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
