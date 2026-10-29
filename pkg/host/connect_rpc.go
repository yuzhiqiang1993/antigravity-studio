package host

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

var (
	htmlCsrfRegex = regexp.MustCompile(`["']csrfToken["']\s*:\s*["']([A-Za-z0-9\-_]+)["']`)
)

const (
	EndpointCacheTTL         = 30 * time.Second
	ReinjectThrottleInterval = 60 * time.Second
	DefaultCloudCodeEndpoint = "https://daily-cloudcode-pa.googleapis.com"
)

// ActiveLSEndpoint 活跃的语言服务端点
type ActiveLSEndpoint struct {
	executablePath string
	ancestryKey    string
	startTime      uint64
	PID            int
	Port           int
	Protocol       string
	CSRFToken      string
	AppDataDir     string
	HostType       model.HostType
	CommandLine    string
	Timestamp      time.Time
}

// LSCandidate 语言服务候选进程
type LSCandidate struct {
	executablePath string
	ancestryOwner  model.HostType
	ancestryKey    string
	startTime      uint64
	cacheUnsafe    bool
	PID            int
	CSRFToken      string
	AppDataDir     string
	IsGlobal       bool
	HostType       model.HostType
	CommandLine    string
}

// ConnectRPCHotReloader 运行时热重载核心接口（对齐 Backend Spec 6.1.4 与 PROJECT.md 契约）
type ConnectRPCHotReloader interface {
	ReloadProxyURL(ctx context.Context, lspPort int, csrfToken string, proxyPort int) error
	BroadcastProxyURL(ctx context.Context, proxyPort int) (int, error)
	NotifyProxyPortChanged(newPort int) error
}

// ConnectRPCHandler ConnectRPC 热重载客户端
type ConnectRPCHandler struct {
	mu                    sync.RWMutex
	endpointCache         map[int]ActiveLSEndpoint
	lastInjected          map[int]time.Time
	lastInjectedPort      map[int]int
	httpClient            *http.Client
	lastInjectedCandidate map[int]LSCandidate
	scanProcesses         func(context.Context) ([]ProcessSnapshot, error)
	findListeningPorts    func(context.Context, int) ([]int, error)
	configuredEditors     func() map[model.HostType]string
}

func NewConnectRPCHandler() *ConnectRPCHandler {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // 语言服务自签名证书容错
	}
	return &ConnectRPCHandler{
		endpointCache:         make(map[int]ActiveLSEndpoint),
		lastInjected:          make(map[int]time.Time),
		lastInjectedPort:      make(map[int]int),
		lastInjectedCandidate: make(map[int]LSCandidate),
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   2 * time.Second,
		},
	}
}

// DiscoverLanguageServers 扫描运行中的语言服务进程
func (c *ConnectRPCHandler) DiscoverLanguageServers(ctx context.Context) ([]LSCandidate, error) {
	return c.discoverLanguageServers(ctx, "")
}

func (c *ConnectRPCHandler) discoverLanguageServers(ctx context.Context, targetHost model.HostType) ([]LSCandidate, error) {
	scan := c.scanProcesses
	if scan == nil {
		scan = NewProcessProbe().ScanProcesses
	}
	snapshots, err := scan(ctx)
	if err != nil {
		return nil, err
	}

	var configured map[model.HostType]string
	if c.configuredEditors != nil {
		configured = c.configuredEditors()
	}
	var candidates []LSCandidate
	for _, s := range resolveProcessAncestry(snapshots, configured) {
		if targetHost != "" && uncertainLanguageServerTarget(s, targetHost) {
			return nil, fmt.Errorf("无法确认语言服务进程 PID %d 的宿主归属，无法安全下发到 %s", s.PID, hostTypeLabel(targetHost))
		}
		cmd := s.CommandLine
		hostType, known := languageServerHost(s)
		if known && s.PID > 0 {
			csrf := extractCommandFlag(cmd, "--csrf_token")
			appData := extractCommandFlag(cmd, "--app_data_dir")
			isGlobal := !hasCommandFlag(cmd, "--workspace_id")

			candidates = append(candidates, LSCandidate{
				PID:            s.PID,
				CSRFToken:      csrf,
				AppDataDir:     appData,
				IsGlobal:       isGlobal,
				HostType:       hostType,
				CommandLine:    cmd,
				executablePath: s.executablePath,
				ancestryOwner:  s.ancestryOwner,
				ancestryKey:    s.ancestryKey,
				startTime:      s.startTime,
				cacheUnsafe:    s.startTimeUnverified || (s.ancestryOwner != "" && s.ancestryKey == ""),
			})
		}
	}
	// 已退出或变更身份的 PID 不能保留节流记录，否则新宿主可能跳过注入。
	live := make(map[int]LSCandidate, len(candidates))
	for _, cand := range candidates {
		live[cand.PID] = cand
	}
	c.mu.Lock()
	for pid, previous := range c.lastInjectedCandidate {
		if current, ok := live[pid]; !ok || current != previous {
			delete(c.lastInjectedCandidate, pid)
			delete(c.lastInjected, pid)
			delete(c.lastInjectedPort, pid)
		}
	}
	for pid, endpoint := range c.endpointCache {
		if cand, ok := live[pid]; !ok || !endpointMatchesCandidate(endpoint, cand, time.Now()) {
			delete(c.endpointCache, pid)
		}
	}
	c.mu.Unlock()
	return candidates, nil
}

// FindListeningPorts 查询指定 PID 监听的本地 TCP 端口
func (c *ConnectRPCHandler) FindListeningPorts(ctx context.Context, pid int) []int {
	ports, err := c.FindListeningPortsContext(ctx, pid)
	logProbeError("host TCP port discovery failed", err)
	return ports
}

// FindListeningPortsContext 保留可诊断错误；旧入口仍兼容并记录失败。
func (c *ConnectRPCHandler) FindListeningPortsContext(ctx context.Context, pid int) ([]int, error) {
	if c.findListeningPorts != nil {
		return c.findListeningPorts(ctx, pid)
	}
	return discoverListeningPorts(ctx, runtime.GOOS, pid, runProbeCommand)
}

// ScrapeCsrfTokenFromHTML 当命令行中未携带 token 时，从 Hub 页面提取 csrfToken
func (c *ConnectRPCHandler) ScrapeCsrfTokenFromHTML(ctx context.Context, protocol string, port int) string {
	url := fmt.Sprintf("%s://127.0.0.1:%d/", protocol, port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		if m := htmlCsrfRegex.FindStringSubmatch(string(body)); len(m) > 1 {
			return m[1]
		}
	}
	return ""
}

// ProbePortEndpoint 测试端口健康状态
func (c *ConnectRPCHandler) ProbePortEndpoint(ctx context.Context, protocol string, port int, csrfToken string) bool {
	return c.probePortEndpoint(ctx, protocol, port, csrfToken) == nil
}

func (c *ConnectRPCHandler) probePortEndpoint(ctx context.Context, protocol string, port int, csrfToken string) error {
	var failures []error
	methods := []string{"Heartbeat", "GetHeartbeat"}
	for _, method := range methods {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		start := time.Now()
		url := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/%s", protocol, port, method)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if csrfToken != "" {
			req.Header.Set("X-Codeium-Csrf-Token", csrfToken)
			req.Header.Set("X-CSRF-Token", csrfToken)
		}
		resp, err := c.httpClient.Do(req)
		elapsed := time.Since(start).Round(time.Millisecond)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s port=%d %s after %s: %w", protocol, port, method, elapsed, err))
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		failures = append(failures, fmt.Errorf("%s port=%d %s after %s: HTTP %d", protocol, port, method, elapsed, resp.StatusCode))
	}
	return errors.Join(failures...)
}

// Only endpoint readiness failures are retried; discovery/permission failures are not.
type lsEndpointNotReadyError struct{ error }

func (e *lsEndpointNotReadyError) Unwrap() error { return e.error }

func retryableLSError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	switch e := err.(type) {
	case *lsEndpointNotReadyError:
		return true
	case interface{ Unwrap() []error }:
		children := e.Unwrap()
		for _, child := range children {
			if !retryableLSError(child) {
				return false
			}
		}
		return len(children) > 0
	case interface{ Unwrap() error }:
		return retryableLSError(e.Unwrap())
	default:
		return false
	}
}

// ResolveActiveEndpoint 解析候选语言服务的健康端点
func (c *ConnectRPCHandler) ResolveActiveEndpoint(ctx context.Context, cand LSCandidate) (*ActiveLSEndpoint, error) {
	owner, known := languageServerHost(ProcessSnapshot{CommandLine: cand.CommandLine, executablePath: cand.executablePath, ancestryOwner: cand.ancestryOwner})
	if !known || owner != cand.HostType {
		return nil, fmt.Errorf("unconfirmed language server ownership for PID %d", cand.PID)
	}
	ports, err := c.FindListeningPortsContext(ctx, cand.PID)
	if err != nil {
		return nil, err
	}
	if len(ports) == 0 {
		return nil, &lsEndpointNotReadyError{fmt.Errorf("no listening ports for pid %d", cand.PID)}
	}

	var failures []error
	for _, port := range ports {
		if err := ctx.Err(); err != nil {
			return nil, errors.Join(append(failures, err)...)
		}
		token := cand.CSRFToken
		if token == "" {
			token = c.ScrapeCsrfTokenFromHTML(ctx, "https", port)
			if token == "" {
				token = c.ScrapeCsrfTokenFromHTML(ctx, "http", port)
			}
		}

		// 优先探测 https，随后 http（避免将仅支持 TLS 的端口误识别为 HTTP 400 失败）
		if err := c.probePortEndpoint(ctx, "https", port, token); err == nil {
			return &ActiveLSEndpoint{
				PID:            cand.PID,
				Port:           port,
				Protocol:       "https",
				CSRFToken:      token,
				AppDataDir:     cand.AppDataDir,
				HostType:       cand.HostType,
				CommandLine:    cand.CommandLine,
				executablePath: cand.executablePath,
				ancestryKey:    cand.ancestryKey,
				startTime:      cand.startTime,
				Timestamp:      time.Now(),
			}, nil
		} else {
			failures = append(failures, err)
		}
		if err := c.probePortEndpoint(ctx, "http", port, token); err == nil {
			return &ActiveLSEndpoint{
				PID:            cand.PID,
				Port:           port,
				Protocol:       "http",
				CSRFToken:      token,
				AppDataDir:     cand.AppDataDir,
				HostType:       cand.HostType,
				CommandLine:    cand.CommandLine,
				executablePath: cand.executablePath,
				ancestryKey:    cand.ancestryKey,
				startTime:      cand.startTime,
				Timestamp:      time.Now(),
			}, nil
		} else {
			failures = append(failures, err)
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, errors.Join(append(failures, err)...)
	}
	return nil, &lsEndpointNotReadyError{fmt.Errorf("failed to probe active RPC port for pid %d: %w", cand.PID, errors.Join(failures...))}
}

// ReloadProxyURL 实现 ConnectRPCHotReloader 契约：向指定 LSP 发送 SetCloudCodeURL
func (c *ConnectRPCHandler) ReloadProxyURL(ctx context.Context, lspPort int, csrfToken string, proxyPort int) error {
	return c.reloadProxyURL(ctx, lspPort, csrfToken, proxyPort, []string{"http", "https"})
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
		targetURL := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/SetCloudCodeURL", proto, lspPort)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
		if err != nil {
			lastErr = err
			continue
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if csrfToken != "" {
			req.Header.Set("X-Codeium-Csrf-Token", csrfToken)
			req.Header.Set("X-CSRF-Token", csrfToken)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			return nil
		}
		lastErr = fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	return fmt.Errorf("failed to send SetCloudCodeURL: %w", lastErr)
}

// BroadcastProxyURL 向全部运行中的 Language Server 发送 SetCloudCodeURL
func (c *ConnectRPCHandler) BroadcastProxyURL(ctx context.Context, proxyPort int) (int, error) {
	return c.BroadcastProxyURLForHost(ctx, proxyPort, "")
}

// BroadcastProxyURLForHost 按目标宿主类型定向广播 SetCloudCodeURL（targetHost 为空时广播全部）
func (c *ConnectRPCHandler) BroadcastProxyURLForHost(ctx context.Context, proxyPort int, targetHost model.HostType) (int, error) {
	delivered, _, err := c.broadcastProxyURLForHost(ctx, proxyPort, targetHost)
	return delivered, err
}

// confirmed includes same-target deliveries already acknowledged within the throttle window.
func (c *ConnectRPCHandler) broadcastProxyURLForHost(ctx context.Context, proxyPort int, targetHost model.HostType) (delivered, confirmed int, err error) {
	switch targetHost {
	case "", model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeVSCode, model.HostTypeCLI:
	default:
		return 0, 0, fmt.Errorf("unsupported RPC target host %q", targetHost)
	}
	// Proxy changes only touch confirmed targets; unrelated or unknown hubs must not veto delivery.
	candidates, err := c.DiscoverLanguageServers(ctx)
	if err != nil {
		return 0, 0, err
	}
	if len(candidates) == 0 {
		return 0, 0, nil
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
	return successCount, confirmedCount, errors.Join(append(failures, ctx.Err())...)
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

// UpdateConversationAnnotations 触发宿主 UI 实时重绘会话标题
func (c *ConnectRPCHandler) UpdateConversationAnnotations(ctx context.Context, lspPort int, csrfToken, sessionID, newTitle string) error {
	payload := map[string]any{
		"cascade_id": sessionID,
		"annotations": map[string]string{
			"title": newTitle,
		},
		"merge_annotations": true,
	}
	return c.sendConnectRPC(ctx, "http", lspPort, csrfToken, "UpdateConversationAnnotations", payload)
}

// sendConnectRPC 向指定语言服务端点发送 ConnectRPC JSON 请求。
func (c *ConnectRPCHandler) sendConnectRPC(
	ctx context.Context,
	protocol string,
	lspPort int,
	csrfToken string,
	method string,
	payload any,
) error {
	if protocol == "" {
		protocol = "http"
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	targetURL := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/%s", protocol, lspPort, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if csrfToken != "" {
		req.Header.Set("X-Codeium-Csrf-Token", csrfToken)
		req.Header.Set("X-CSRF-Token", csrfToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status code: %d", resp.StatusCode)
	}
	return nil
}

// BroadcastConversationAnnotations 向所有运行中的 Language Server 推送会话标题热刷新。
//
// 对齐 CMP LanguageServerRpcNotifier.broadcastHotReload：优先使用 30s 内的端点缓存，
// 未命中时并发探活；单个端点失败不影响其他宿主。
func (c *ConnectRPCHandler) BroadcastConversationAnnotations(ctx context.Context, sessionID, newTitle string) (int, error) {
	candidates, err := c.DiscoverLanguageServers(ctx)
	if err != nil {
		return 0, err
	}
	if len(candidates) == 0 {
		return 0, nil
	}

	payload := map[string]any{
		"cascade_id": sessionID,
		"annotations": map[string]string{
			"title": newTitle,
		},
		"merge_annotations": true,
	}
	return c.broadcastSessionRPC(ctx, candidates, "UpdateConversationAnnotations", payload)
}

// BroadcastDeleteCascade 向所有运行中的 Language Server 推送会话删除事件。
//
// 先尝试 DeleteCascadeTrajectory；失败时退回清空 annotations 的
// UpdateConversationAnnotations，促使宿主释放内存会话。
func (c *ConnectRPCHandler) BroadcastDeleteCascade(ctx context.Context, sessionID string) (int, error) {
	candidates, err := c.DiscoverLanguageServers(ctx)
	if err != nil {
		return 0, err
	}
	if len(candidates) == 0 {
		return 0, nil
	}

	deletePayload := map[string]any{"cascade_id": sessionID}
	updatePayload := map[string]any{
		"cascade_id": sessionID,
		"annotations": map[string]string{
			"title": "",
		},
		"merge_annotations": false,
	}

	now := time.Now()
	c.pruneEndpointCache(now)

	var wg sync.WaitGroup
	var successCount int
	var countMu sync.Mutex
	for _, cand := range candidates {
		cand := cand
		wg.Add(1)
		go func() {
			defer wg.Done()
			endpoint := c.resolveSessionEndpoint(ctx, cand, now)
			if endpoint == nil {
				return
			}
			err := c.sendConnectRPC(ctx, endpoint.Protocol, endpoint.Port, endpoint.CSRFToken, "DeleteCascadeTrajectory", deletePayload)
			if err != nil {
				err = c.sendConnectRPC(ctx, endpoint.Protocol, endpoint.Port, endpoint.CSRFToken, "UpdateConversationAnnotations", updatePayload)
			}
			if err == nil {
				countMu.Lock()
				successCount++
				countMu.Unlock()
			}
		}()
	}
	wg.Wait()
	return successCount, nil
}

func (c *ConnectRPCHandler) broadcastSessionRPC(
	ctx context.Context,
	candidates []LSCandidate,
	method string,
	payload any,
) (int, error) {
	now := time.Now()
	c.pruneEndpointCache(now)

	var wg sync.WaitGroup
	var successCount int
	var countMu sync.Mutex
	for _, cand := range candidates {
		cand := cand
		wg.Add(1)
		go func() {
			defer wg.Done()
			endpoint := c.resolveSessionEndpoint(ctx, cand, now)
			if endpoint == nil {
				return
			}
			if err := c.sendConnectRPC(ctx, endpoint.Protocol, endpoint.Port, endpoint.CSRFToken, method, payload); err == nil {
				countMu.Lock()
				successCount++
				countMu.Unlock()
			}
		}()
	}
	wg.Wait()
	return successCount, nil
}

func (c *ConnectRPCHandler) pruneEndpointCache(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for pid, endpoint := range c.endpointCache {
		if now.Sub(endpoint.Timestamp) > EndpointCacheTTL {
			delete(c.endpointCache, pid)
		}
	}
}

func endpointMatchesCandidate(endpoint ActiveLSEndpoint, cand LSCandidate, now time.Time) bool {
	owner, known := languageServerHost(ProcessSnapshot{CommandLine: cand.CommandLine, executablePath: cand.executablePath, ancestryOwner: cand.ancestryOwner})
	return !cand.cacheUnsafe && known && owner == cand.HostType && endpoint.HostType == cand.HostType &&
		endpoint.ancestryKey == cand.ancestryKey && endpoint.startTime == cand.startTime &&
		endpoint.PID == cand.PID && endpoint.AppDataDir == cand.AppDataDir &&
		endpoint.CommandLine == cand.CommandLine && endpoint.executablePath == cand.executablePath &&
		(cand.CSRFToken == "" || endpoint.CSRFToken == cand.CSRFToken) &&
		now.Sub(endpoint.Timestamp) < EndpointCacheTTL
}

// Cached ports may be reassigned without changing the process identity.
func (c *ConnectRPCHandler) verifiedCachedEndpoint(ctx context.Context, cand LSCandidate, now time.Time) (*ActiveLSEndpoint, error) {
	c.mu.RLock()
	cached, ok := c.endpointCache[cand.PID]
	c.mu.RUnlock()
	if !ok || !endpointMatchesCandidate(cached, cand, now) {
		return nil, nil
	}
	ports, err := c.FindListeningPortsContext(ctx, cand.PID)
	if err != nil {
		return nil, err
	}
	if containsPort(ports, cached.Port) {
		return &cached, nil
	}
	c.mu.Lock()
	if current, ok := c.endpointCache[cand.PID]; ok && current == cached {
		delete(c.endpointCache, cand.PID)
		delete(c.lastInjected, cand.PID)
		delete(c.lastInjectedPort, cand.PID)
		delete(c.lastInjectedCandidate, cand.PID)
	}
	c.mu.Unlock()
	return nil, nil
}

func (c *ConnectRPCHandler) resolveSessionEndpoint(ctx context.Context, cand LSCandidate, now time.Time) *ActiveLSEndpoint {
	cached, err := c.verifiedCachedEndpoint(ctx, cand, now)
	if err != nil {
		logProbeError("host session RPC listener validation failed", err)
		return nil
	}
	if cached != nil {
		return cached
	}

	resolved, err := c.ResolveActiveEndpoint(ctx, cand)
	if err != nil {
		logProbeError("host session RPC discovery failed", err)
		return nil
	}
	c.mu.Lock()
	c.endpointCache[cand.PID] = *resolved
	c.mu.Unlock()
	return resolved
}
