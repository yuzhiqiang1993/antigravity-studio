package auth

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const oauthClientTimeout = 15 * time.Second

// SetClientRegistry 注入共享客户端注册表，使 OAuth 换票、续期与导入统一走系统/Studio 全局出站代理。
func (m *OAuthFlowManager) SetClientRegistry(reg *network.Registry) {
	m.mu.Lock()
	m.clientRegistry = reg
	m.mu.Unlock()
}

// SetUserAgentProvider 注入可选宿主 User-Agent 解析器。
func (m *OAuthFlowManager) SetUserAgentProvider(provider func() string) {
	m.mu.Lock()
	m.userAgentProvider = provider
	m.mu.Unlock()
}

func (m *OAuthFlowManager) resolveUserAgentProvider() func() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.userAgentProvider != nil {
		return m.userAgentProvider
	}
	return m.clientRegistry.Hosts().UserAgent
}

func (m *OAuthFlowManager) clients() *network.Registry {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.clientRegistry == nil {
		m.clientRegistry = network.NewRegistry()
	}
	return m.clientRegistry
}

func (m *OAuthFlowManager) resolveHTTPClient(acc *model.AccountInfo, reg *network.Registry) *http.Client {
	if reg == nil {
		reg = m.clients()
	}
	return reg.GetAPIClient(acc)
}

func (m *OAuthFlowManager) newBatchImportClient() (*http.Client, func()) {
	return m.clients().NewEphemeralAPIClient(oauthClientTimeout)
}

func (m *OAuthFlowManager) resolveTokenURL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tokenURL != "" {
		return m.tokenURL
	}
	return GoogleTokenURL
}

func (m *OAuthFlowManager) resolveUserInfoURL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.userInfoURL != "" {
		return m.userInfoURL
	}
	return GoogleUserInfoURL
}

func isTransientOAuthConnError(err error) bool {
	return network.TransportFailureOf(err) == network.TransportInterrupted
}

var oauthRetryBackoffs = []time.Duration{
	200 * time.Millisecond,
	500 * time.Millisecond,
}

func doOAuthRequestWithRetry(
	ctx context.Context,
	client *http.Client,
	method string,
	targetURL string,
	body string,
	headers map[string]string,
	userAgentProvider ...func() string,
) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		var bodyReader io.Reader
		if body != "" {
			bodyReader = strings.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
		if err != nil {
			return nil, err
		}
		if attempt > 0 {
			req.Close = true
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		if req.Header.Get(model.HeaderUserAgent) == "" {
			ua, uaErr := network.ResolveCloudCodeUserAgentStrict(userAgentProvider...)
			if uaErr != nil {
				return nil, uaErr
			}
			req.Header.Set(model.HeaderUserAgent, ua)
		}
		resp, err := client.Do(req)
		if err == nil {
			return resp, nil
		}
		if attempt >= len(oauthRetryBackoffs) || ctx.Err() != nil || !isTransientOAuthConnError(err) {
			return nil, err
		}
		client.CloseIdleConnections()
		if !network.SleepContext(ctx, oauthRetryBackoffs[attempt]) {
			return nil, ctx.Err()
		}
	}
}

func readGoogleOAuthResponse(body io.Reader) ([]byte, error) {
	const maxOAuthResponseBytes = 1 << 20
	data, exceeded, err := limitio.Read(body, maxOAuthResponseBytes)
	if err != nil {
		return nil, err
	}
	if exceeded {
		return nil, fmt.Errorf("Google OAuth 响应超过 %d 字节限制", maxOAuthResponseBytes)
	}
	return data, nil
}
