package host

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

var (
	csrfTokenRegex      = regexp.MustCompile(`--csrf_token(?:=|\s+)([A-Za-z0-9\-_]+)`)
	appDataDirRegex     = regexp.MustCompile(`--app_data_dir(?:=|\s+)([A-Za-z0-9\-_]+)`)
	listenPortRegex     = regexp.MustCompile(`:(\d+)\s+\(LISTEN\)`)
	htmlCsrfRegex       = regexp.MustCompile(`["']csrfToken["']\s*:\s*["']([A-Za-z0-9\-_]+)["']`)
	winNetstatPortRegex = regexp.MustCompile(`(?i)^\s*TCP\s+\S+:(\d+)\s+\S+\s+LISTENING\s+(\d+)\s*$`)
)

const (
	EndpointCacheTTL         = 30 * time.Second
	ReinjectThrottleInterval = 60 * time.Second
	DefaultCloudCodeEndpoint = "https://daily-cloudcode-pa.googleapis.com"
)

// ActiveLSEndpoint 活跃的语言服务端点
type ActiveLSEndpoint struct {
	PID        int
	Port       int
	Protocol   string
	CSRFToken  string
	AppDataDir string
	HostType   model.HostType
	Timestamp  time.Time
}

// LSCandidate 语言服务候选进程
type LSCandidate struct {
	PID         int
	CSRFToken   string
	AppDataDir  string
	IsGlobal    bool
	HostType    model.HostType
	CommandLine string
}

// ConnectRPCHotReloader 运行时热重载核心接口（对齐 Backend Spec 6.1.4 与 PROJECT.md 契约）
type ConnectRPCHotReloader interface {
	ReloadProxyURL(ctx context.Context, lspPort int, csrfToken string, proxyPort int) error
	BroadcastProxyURL(ctx context.Context, proxyPort int) (int, error)
	NotifyProxyPortChanged(newPort int) error
}

// ConnectRPCHandler ConnectRPC 热重载客户端
type ConnectRPCHandler struct {
	mu               sync.RWMutex
	endpointCache    map[int]ActiveLSEndpoint
	lastInjected     map[int]time.Time
	lastInjectedPort map[int]int
	httpClient       *http.Client
}

func NewConnectRPCHandler() *ConnectRPCHandler {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // 语言服务自签名证书容错
	}
	return &ConnectRPCHandler{
		endpointCache:    make(map[int]ActiveLSEndpoint),
		lastInjected:     make(map[int]time.Time),
		lastInjectedPort: make(map[int]int),
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   2 * time.Second,
		},
	}
}

// DiscoverLanguageServers 扫描运行中的语言服务进程
func (c *ConnectRPCHandler) DiscoverLanguageServers(ctx context.Context) ([]LSCandidate, error) {
	probe := NewProcessProbe()
	snapshots, err := probe.ScanProcesses(ctx)
	if err != nil {
		return nil, err
	}

	var candidates []LSCandidate
	for _, s := range snapshots {
		cmd := s.CommandLine
		isLs := (strings.Contains(cmd, "language_server") && strings.Contains(cmd, "--csrf_token")) ||
			(strings.Contains(cmd, "agy") && (strings.Contains(cmd, "--hub") || strings.Contains(cmd, "--app_data_dir")))

		if isLs && !strings.Contains(cmd, "LanguageServerRpcNotifier") {
			csrf := ""
			if m := csrfTokenRegex.FindStringSubmatch(cmd); len(m) > 1 {
				csrf = m[1]
			}
			appData := ""
			if m := appDataDirRegex.FindStringSubmatch(cmd); len(m) > 1 {
				appData = m[1]
			}
			isGlobal := !strings.Contains(cmd, "--workspace_id")
			hostType, _ := ClassifyHost(s)

			candidates = append(candidates, LSCandidate{
				PID:         s.PID,
				CSRFToken:   csrf,
				AppDataDir:  appData,
				IsGlobal:    isGlobal,
				HostType:    hostType,
				CommandLine: cmd,
			})
		}
	}
	return candidates, nil
}

// FindListeningPorts 查询指定 PID 监听的本地 TCP 端口
func (c *ConnectRPCHandler) FindListeningPorts(ctx context.Context, pid int) []int {
	var ports []int
	pidStr := strconv.Itoa(pid)

	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		cmd := exec.CommandContext(ctx, "lsof", "-nP", "-a", "-iTCP", "-sTCP:LISTEN", "-p", pidStr)
		out, err := cmd.Output()
		if err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(out))
			for scanner.Scan() {
				line := scanner.Text()
				if m := listenPortRegex.FindStringSubmatch(line); len(m) > 1 {
					if p, err := strconv.Atoi(m[1]); err == nil && p > 0 {
						ports = append(ports, p)
					}
				}
			}
		}
	} else if runtime.GOOS == "windows" {
		cmd := exec.CommandContext(ctx, "cmd.exe", "/c", fmt.Sprintf("netstat -ano -p tcp | findstr %s", pidStr))
		out, err := cmd.Output()
		if err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(out))
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if m := winNetstatPortRegex.FindStringSubmatch(line); len(m) > 2 && m[2] == pidStr {
					if p, err := strconv.Atoi(m[1]); err == nil && p > 0 {
						ports = append(ports, p)
					}
				}
			}
		}
	}
	return ports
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
	methods := []string{"Heartbeat", "GetHeartbeat"}
	for _, method := range methods {
		url := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/%s", protocol, port, method)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if csrfToken != "" {
			req.Header.Set("X-Codeium-Csrf-Token", csrfToken)
			req.Header.Set("X-CSRF-Token", csrfToken)
		}
		resp, err := c.httpClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return true
			}
		}
	}
	return false
}

// ResolveActiveEndpoint 解析候选语言服务的健康端点
func (c *ConnectRPCHandler) ResolveActiveEndpoint(ctx context.Context, cand LSCandidate) (*ActiveLSEndpoint, error) {
	ports := c.FindListeningPorts(ctx, cand.PID)
	if len(ports) == 0 {
		return nil, fmt.Errorf("no listening ports for pid %d", cand.PID)
	}

	for _, port := range ports {
		token := cand.CSRFToken
		if token == "" {
			token = c.ScrapeCsrfTokenFromHTML(ctx, "https", port)
			if token == "" {
				token = c.ScrapeCsrfTokenFromHTML(ctx, "http", port)
			}
		}

		// 优先探测 https，随后 http（避免将仅支持 TLS 的端口误识别为 HTTP 400 失败）
		if c.ProbePortEndpoint(ctx, "https", port, token) {
			return &ActiveLSEndpoint{
				PID:        cand.PID,
				Port:       port,
				Protocol:   "https",
				CSRFToken:  token,
				AppDataDir: cand.AppDataDir,
				HostType:   cand.HostType,
				Timestamp:  time.Now(),
			}, nil
		}
		if c.ProbePortEndpoint(ctx, "http", port, token) {
			return &ActiveLSEndpoint{
				PID:        cand.PID,
				Port:       port,
				Protocol:   "http",
				CSRFToken:  token,
				AppDataDir: cand.AppDataDir,
				HostType:   cand.HostType,
				Timestamp:  time.Now(),
			}, nil
		}
	}

	return nil, fmt.Errorf("failed to probe active RPC port for pid %d", cand.PID)
}

// ReloadProxyURL 实现 ConnectRPCHotReloader 契约：向指定 LSP 发送 SetCloudCodeURL
func (c *ConnectRPCHandler) ReloadProxyURL(ctx context.Context, lspPort int, csrfToken string, proxyPort int) error {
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

	// 尝试向 http 和 https 端点发送
	protocols := []string{"http", "https"}
	var lastErr error
	for _, proto := range protocols {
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
		defer resp.Body.Close()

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
	candidates, err := c.DiscoverLanguageServers(ctx)
	if err != nil {
		return 0, err
	}
	if len(candidates) == 0 {
		return 0, nil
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
	var successCount int
	var countMu sync.Mutex

	for _, cand := range candidates {
		cand := cand
		if targetHost != "" && !matchesCandidateHost(targetHost, cand.CommandLine) {
			continue
		}
		if c.shouldSkipInjection(cand.PID, proxyPort, now) {
			continue
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			var ep *ActiveLSEndpoint
			c.mu.RLock()
			cached, ok := c.endpointCache[cand.PID]
			c.mu.RUnlock()

			if ok && now.Sub(cached.Timestamp) < EndpointCacheTTL {
				ep = &cached
			} else {
				resolved, err := c.ResolveActiveEndpoint(ctx, cand)
				if err == nil {
					ep = resolved
					c.mu.Lock()
					c.endpointCache[cand.PID] = *resolved
					c.mu.Unlock()
				}
			}

			if ep != nil {
				if err := c.ReloadProxyURL(ctx, ep.Port, ep.CSRFToken, proxyPort); err == nil {
					countMu.Lock()
					successCount++
					countMu.Unlock()

					c.mu.Lock()
					c.lastInjected[cand.PID] = now
					c.lastInjectedPort[cand.PID] = proxyPort
					c.mu.Unlock()
				}
			}
		}()
	}

	wg.Wait()
	return successCount, nil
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
	lower := strings.ToLower(command)
	if strings.Contains(lower, "antigravity-studio") {
		return false
	}
	isIDE := strings.Contains(lower, "antigravity ide") ||
		strings.Contains(lower, "antigravity-ide") ||
		strings.Contains(lower, "antigravity_ide") ||
		extractCommandFlag(command, "--app_data_dir") == "antigravity-ide" ||
		extractCommandFlag(command, "--subclient_type") == "ide"
	// CLI 的 agy 同样是 Language Server 形态，必须单独排除，
	// 否则会被当成 VS Code 扩展候选，接管打到错误的宿主上。
	isCLI := strings.Contains(lower, "agy") &&
		(strings.Contains(lower, "--hub") || strings.Contains(lower, "--app_data_dir=antigravity"))
	isVSCode := !isCLI && (strings.Contains(lower, ".vscode") || strings.Contains(lower, "visual studio code"))

	switch targetHost {
	case model.HostTypeIDE:
		return isIDE
	case model.HostTypeExtension, model.HostTypeVSCode:
		return isVSCode || (!isIDE && !isCLI && !strings.Contains(lower, "antigravity.app"))
	case model.HostTypeCLI:
		return isCLI
	case model.HostTypeApp:
		return !isIDE && !isVSCode && !isCLI
	default:
		return true
	}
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

func (c *ConnectRPCHandler) resolveSessionEndpoint(ctx context.Context, cand LSCandidate, now time.Time) *ActiveLSEndpoint {
	c.mu.RLock()
	cached, ok := c.endpointCache[cand.PID]
	c.mu.RUnlock()
	if ok && now.Sub(cached.Timestamp) < EndpointCacheTTL {
		return &cached
	}

	resolved, err := c.ResolveActiveEndpoint(ctx, cand)
	if err != nil {
		return nil
	}
	c.mu.Lock()
	c.endpointCache[cand.PID] = *resolved
	c.mu.Unlock()
	return resolved
}
