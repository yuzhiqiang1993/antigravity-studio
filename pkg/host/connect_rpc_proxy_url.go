package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// lsAuthRequiredError 表示目标语言服务要求 CSRF 鉴权但未在进程参数或页面暴露令牌（如 Antigravity 2.34+）。
// 该错误无法通过短时重试自愈，不纳入 retryableLSError。
type lsAuthRequiredError struct{ error }

func (e *lsAuthRequiredError) Unwrap() error { return e.error }

// IsLSAuthRequiredError 判断错误链中是否包含无可用 CSRF 令牌导致的本地 RPC 401/403 错误。
func IsLSAuthRequiredError(err error) bool {
	var authErr *lsAuthRequiredError
	return errors.As(err, &authErr)
}

func (c *ConnectRPCHandler) isAuthUnsupported(cand LSCandidate) bool {
	if cand.cacheUnsafe {
		return false
	}
	c.mu.RLock()
	previous, ok := c.authUnsupported[cand.PID]
	c.mu.RUnlock()
	return ok && previous == cand
}

func (c *ConnectRPCHandler) markAuthUnsupported(cand LSCandidate) {
	if cand.cacheUnsafe {
		return
	}
	c.mu.Lock()
	if c.authUnsupported == nil {
		c.authUnsupported = make(map[int]LSCandidate)
	}
	c.authUnsupported[cand.PID] = cand
	c.mu.Unlock()
}

func (c *ConnectRPCHandler) reloadProxyURL(ctx context.Context, lspPort int, csrfToken string, proxyPort int, protocols []string) error {
	effectiveURL := DefaultCloudCodeEndpoint
	if proxyPort > 0 {
		effectiveURL = fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	}

	payload := map[string]string{
		"url":            effectiveURL,
		"cloud_code_url": effectiveURL,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	var lastErr error
	for _, proto := range protocols {
		if err := ctx.Err(); err != nil {
			return err
		}
		statusCode, _, err := DoLanguageServerConnectRPC(ctx, c.httpClient, proto, lspPort, "SetCloudCodeURL", csrfToken, body, 0)
		if err != nil {
			lastErr = err
			continue
		}
		if statusCode == http.StatusOK {
			return nil
		}
		lastErr = fmt.Errorf("unexpected status code: %d", statusCode)
	}

	return fmt.Errorf("failed to send SetCloudCodeURL: %w", lastErr)
}

// BroadcastProxyURL 向全部运行中的 Language Server 发送 SetCloudCodeURL
func (c *ConnectRPCHandler) BroadcastProxyURL(ctx context.Context, proxyPort int) (int, error) {
	return c.BroadcastProxyURLForHost(ctx, proxyPort, "")
}

// BroadcastProxyURLForHost 按目标宿主类型定向广播 SetCloudCodeURL（targetHost 为空时广播全部）
func (c *ConnectRPCHandler) BroadcastProxyURLForHost(ctx context.Context, proxyPort int, targetHost model.HostType) (int, error) {
	delivered, _, _, err := c.broadcastProxyURLForHost(ctx, proxyPort, targetHost)
	return delivered, err
}

// confirmed includes same-target deliveries already acknowledged within the throttle window.
// authSkipped counts matching candidates skipped because they are already known to require an unavailable CSRF token.
func (c *ConnectRPCHandler) broadcastProxyURLForHost(ctx context.Context, proxyPort int, targetHost model.HostType) (delivered, confirmed, authSkipped int, err error) {
	switch targetHost {
	case "", model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeVSCode, model.HostTypeCLI:
	default:
		return 0, 0, 0, fmt.Errorf("unsupported RPC target host %q", targetHost)
	}
	// Proxy changes only touch confirmed targets; unrelated or unknown hubs must not veto delivery.
	candidates, err := c.DiscoverLanguageServers(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	if len(candidates) == 0 {
		return 0, 0, 0, nil
	}

	c.mu.Lock()
	now := time.Now()
	// 清理过期缓存
	for pid, ep := range c.endpointCache {
		if now.Sub(ep.Timestamp) > EndpointCacheTTL {
			delete(c.endpointCache, pid)
		}
	}
	c.mu.Unlock()

	var wg sync.WaitGroup
	var successCount, confirmedCount int
	var countMu sync.Mutex
	var failures []error
	recordFailure := func(err error) {
		countMu.Lock()
		failures = append(failures, err)
		countMu.Unlock()
	}

	for _, cand := range candidates {
		cand := cand
		if targetHost != "" && !matchesLanguageServerHost(targetHost, ProcessSnapshot{CommandLine: cand.CommandLine, executablePath: cand.executablePath, ancestryOwner: cand.ancestryOwner}) {
			continue
		}
		if c.isAuthUnsupported(cand) {
			authSkipped++
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ep, err := c.verifiedCachedEndpoint(ctx, cand, now)
			if err != nil {
				recordFailure(err)
				return
			}
			if ep != nil {
				c.mu.RLock()
				previous, injected := c.lastInjectedCandidate[cand.PID]
				c.mu.RUnlock()
				if injected && previous == cand && c.shouldSkipInjection(cand.PID, proxyPort, now) {
					countMu.Lock()
					confirmedCount++
					countMu.Unlock()
					return
				}
			} else {
				resolved, err := c.ResolveActiveEndpoint(ctx, cand)
				if err == nil {
					ep = resolved
					c.mu.Lock()
					c.endpointCache[cand.PID] = *resolved
					c.mu.Unlock()
				} else {
					if IsLSAuthRequiredError(err) {
						c.markAuthUnsupported(cand)
					}
					recordFailure(err)
				}
			}

			if ep != nil {
				if err := c.reloadProxyURL(ctx, ep.Port, ep.CSRFToken, proxyPort, []string{ep.Protocol}); err == nil {
					countMu.Lock()
					successCount++
					confirmedCount++
					countMu.Unlock()

					c.mu.Lock()
					c.lastInjected[cand.PID] = now
					c.lastInjectedPort[cand.PID] = proxyPort
					c.lastInjectedCandidate[cand.PID] = cand
					c.mu.Unlock()
				} else {
					recordFailure(err)
				}
			}
		}()
	}

	wg.Wait()
	return successCount, confirmedCount, authSkipped, errors.Join(append(failures, ctx.Err())...)
}

// shouldSkipInjection 判定是否可以跳过本次广播。
// 相同目标端点在节流窗口内才跳过；端口一旦变更必须重新注入，
// 否则用户切换/关闭代理时运行中的宿主会停留在旧端口。
func (c *ConnectRPCHandler) shouldSkipInjection(pid int, proxyPort int, now time.Time) bool {
	c.mu.RLock()
	lastInj, exists := c.lastInjected[pid]
	lastPort, portExists := c.lastInjectedPort[pid]
	c.mu.RUnlock()
	if !exists || !portExists {
		return false
	}
	if lastPort != proxyPort {
		return false
	}
	return now.Sub(lastInj) < ReinjectThrottleInterval
}

// matchesCandidateHost 判断 language_server 命令行是否归属于指定宿主类型。
func matchesCandidateHost(targetHost model.HostType, command string) bool {
	return matchesLanguageServerHost(targetHost, ProcessSnapshot{CommandLine: command})
}

func matchesLanguageServerHost(targetHost model.HostType, snapshot ProcessSnapshot) bool {
	if targetHost == model.HostTypeVSCode {
		targetHost = model.HostTypeExtension
	}
	owner, known := languageServerHost(snapshot)
	return known && owner == targetHost
}

// NotifyProxyPortChanged 代理端口顺延变更后的事件广播
func (c *ConnectRPCHandler) NotifyProxyPortChanged(newPort int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := c.BroadcastProxyURL(ctx, newPort)
	return err
}

// DiscoverLanguageServersForHost 按目标宿主过滤并扫描运行中的语言服务进程。
func (c *ConnectRPCHandler) DiscoverLanguageServersForHost(ctx context.Context, targetHost model.HostType) ([]LSCandidate, error) {
	return c.discoverLanguageServers(ctx, targetHost)
}

// ResolveOrCachedEndpoint 优先验证并复用缓存的语言服务端点，失效时重新探活并回填缓存。
func (c *ConnectRPCHandler) ResolveOrCachedEndpoint(ctx context.Context, cand LSCandidate) (*ActiveLSEndpoint, error) {
	endpoint, err := c.verifiedCachedEndpoint(ctx, cand, time.Now())
	if err != nil {
		return nil, err
	}
	if endpoint != nil {
		return endpoint, nil
	}
	resolved, err := c.ResolveActiveEndpoint(ctx, cand)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.endpointCache[cand.PID] = *resolved
	c.mu.Unlock()
	return resolved, nil
}

// BroadcastSessionRPC 向指定候选语言服务端点切片并发广播会话 RPC。
func (c *ConnectRPCHandler) BroadcastSessionRPC(ctx context.Context, candidates []LSCandidate, method string, payload any) (int, error) {
	return c.broadcastSessionRPC(ctx, candidates, method, payload)
}

// SendConnectRPC 向指定语言服务端点发送 ConnectRPC JSON 请求。
func (c *ConnectRPCHandler) SendConnectRPC(ctx context.Context, protocol string, lspPort int, csrfToken, method string, payload any) error {
	return c.sendConnectRPC(ctx, protocol, lspPort, csrfToken, method, payload)
}

// HTTPClient 返回用于与本地语言服务通信的 HTTP 客户端。
func (c *ConnectRPCHandler) HTTPClient() *http.Client {
	return c.httpClient
}

// SetTestTransportHooks 允许跨包单元测试替换进程扫描、端口查询与 HTTP 客户端。
func (c *ConnectRPCHandler) SetTestTransportHooks(
	scan func(context.Context) ([]ProcessSnapshot, error),
	findPorts func(context.Context, int) ([]int, error),
	client *http.Client,
) {
	c.scanProcesses = scan
	c.findListeningPorts = findPorts
	if client != nil {
		c.httpClient = client
	}
}
