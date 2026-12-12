package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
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
	return m.userAgentProvider
}

func (m *OAuthFlowManager) resolveHTTPClient(acc *model.AccountInfo, reg *network.Registry) *http.Client {
	if reg == nil {
		m.mu.Lock()
		reg = m.clientRegistry
		m.mu.Unlock()
	}
	if reg != nil {
		if acc != nil {
			return reg.GetAPIClient(acc)
		}
		return reg.GlobalAPIClient()
	}
	return &http.Client{Timeout: oauthClientTimeout}
}

func (m *OAuthFlowManager) newBatchImportClient() (*http.Client, func()) {
	m.mu.Lock()
	reg := m.clientRegistry
	m.mu.Unlock()
	if reg != nil {
		return reg.NewEphemeralAPIClient(oauthClientTimeout)
	}
	return m.resolveHTTPClient(nil, nil), func() {}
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
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, ": eof") ||
		strings.HasSuffix(lower, "eof") ||
		strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "broken pipe") ||
		strings.Contains(lower, "server closed idle connection")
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
		if req.Header.Get("User-Agent") == "" {
			ua, uaErr := network.ResolveCloudCodeUserAgentStrict(userAgentProvider...)
			if uaErr != nil {
				return nil, uaErr
			}
			req.Header.Set("User-Agent", ua)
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
	data, err := io.ReadAll(io.LimitReader(body, maxOAuthResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxOAuthResponseBytes {
		return nil, fmt.Errorf("Google OAuth 响应超过 %d 字节限制", maxOAuthResponseBytes)
	}
	return data, nil
}
