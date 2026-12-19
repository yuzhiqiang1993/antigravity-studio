package auxiliary

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const (
	cloudCodeStreamGenerateSuffix = network.CloudCodeStreamGeneratePath
	promptOptimizeMaxOutputTokens = 4096
	maxAuxiliaryResponseBytes     = 1 << 20
)

func resolveOptimizeEndpoint(rawEndpoint string) (endpoint string, baseURL string) {
	endpoint = strings.TrimSpace(rawEndpoint)
	if endpoint == "" {
		endpoint = network.EffectiveCloudCodeBaseURL() + cloudCodeStreamGenerateSuffix
	}
	return endpoint, resolveCloudCodeBaseURL(endpoint)
}

func resolveCloudCodeBaseURL(endpoint string) string {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return network.EffectiveCloudCodeBaseURL()
	}
	return u.Scheme + "://" + u.Host
}

func resolveOptimizeProjectID(
	ctx context.Context,
	projects *network.CloudCodeProjects,
	account *model.AccountInfo,
	baseURL string,
	client *http.Client,
	uaProvider func() string,
	writeProject network.ProjectIDWriter,
) (string, error) {
	if account == nil || strings.TrimSpace(account.Tokens.AccessToken) == "" {
		return "", fmt.Errorf("解析真实 cloudaicompanionProject 失败: 缺少可用账号或凭据")
	}
	return projects.ResolveCloudCodeProjectID(
		ctx,
		client,
		baseURL,
		*account,
		account.Tokens.AccessToken,
		uaProvider,
		writeProject,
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
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") &&
		!strings.HasPrefix(trimmed, "data:") && !strings.HasPrefix(trimmed, "event:") &&
		!strings.HasPrefix(trimmed, "<") {
		return trimmed
	}
	return ""
}

func readOptimizeBodyWithLimit(body io.Reader, overflowPrefix, lang string) ([]byte, error) {
	raw, exceeded, err := limitio.Read(body, maxAuxiliaryResponseBytes)
	if exceeded {
		return raw[:maxAuxiliaryResponseBytes], fmt.Errorf(model.LocalizedText(lang, "%s超过 %d 字节上限", "%s exceeded %d bytes limit"), overflowPrefix, maxAuxiliaryResponseBytes)
	}
	return raw, err
}
