package host

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const languageServerServicePathPrefix = "/exa.language_server_pb.LanguageServerService/"

// 语言服务只连接本机环回地址，连接池与处理器同生命周期，不使用出站代理。
func newLanguageServerClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:           nil,
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // 仅本地环回 127.0.0.1
			DialContext:     (&net.Dialer{Timeout: lsProbeTimeout}).DialContext,
			MaxIdleConns:    16, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second,
		},
	}
}

// NewLanguageServerRequest 在本地环回地址组装 JSON 与 Protobuf 共用的 Connect 请求。
func NewLanguageServerRequest(ctx context.Context, scheme string, port int, method, csrfToken, contentType string, body []byte) (*http.Request, error) {
	targetURL := scheme + "://" + model.LoopbackAddress(port) + languageServerServicePathPrefix + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(model.HeaderContentType, contentType)
	req.Header.Set("Connect-Protocol-Version", "1")
	if csrfToken != "" {
		req.Header.Set("X-Codeium-Csrf-Token", csrfToken)
		req.Header.Set("X-CSRF-Token", csrfToken)
		req.Header.Set("x-antigravity-csrf-token", csrfToken)
	}
	return req, nil
}

// ErrConnectRPCResponseTooLarge 表示 ConnectRPC 响应超出大小上限。
var ErrConnectRPCResponseTooLarge = errors.New("connect rpc response exceeds limit")

// DoLanguageServerConnectRPC 向本地 127.0.0.1 Language Server 发送统一的 Connect-Protocol JSON 请求。
// maxResponseBytes <= 0 时不读取响应体（仍排空关闭以复用连接）；> 0 时有界读取。
func DoLanguageServerConnectRPC(
	ctx context.Context, client *http.Client, scheme string, port int,
	method, csrfToken string, body []byte, maxResponseBytes int64,
) (int, []byte, error) {
	if client == nil {
		return 0, nil, errors.New("未配置语言服务环回客户端")
	}
	if scheme == "" {
		scheme = "http"
	}
	req, err := NewLanguageServerRequest(ctx, scheme, port, method, csrfToken, model.ContentTypeJSON, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set(model.HeaderAccept, model.ContentTypeJSON)
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	if maxResponseBytes <= 0 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, nil, nil
	}
	data, exceeded, readErr := limitio.Read(resp.Body, maxResponseBytes)
	if readErr != nil {
		return resp.StatusCode, nil, readErr
	}
	if exceeded {
		return resp.StatusCode, nil, ErrConnectRPCResponseTooLarge
	}
	return resp.StatusCode, data, nil
}

var (
	htmlCsrfRegex = regexp.MustCompile(`["']csrfToken["']\s*:\s*["']([A-Za-z0-9\-_]+)["']`)
)

const (
	EndpointCacheTTL         = 30 * time.Second
	ReinjectThrottleInterval = 60 * time.Second
	DefaultCloudCodeEndpoint = network.DefaultCloudCodeBaseURL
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

// ConnectRPCHandler ConnectRPC 热重载客户端
type ConnectRPCHandler struct {
	mu                    sync.RWMutex
	endpointCache         map[int]ActiveLSEndpoint
	lastInjected          map[int]time.Time
	lastInjectedPort      map[int]int
	httpClient            *http.Client
	lastInjectedCandidate map[int]LSCandidate
	authUnsupported       map[int]LSCandidate
	scanProcesses         func(context.Context) ([]ProcessSnapshot, error)
	findListeningPorts    func(context.Context, int) ([]int, error)
	configuredEditors     func() map[model.HostType]string
	daemonDirForCandidate func(LSCandidate) string
}

func NewConnectRPCHandler() *ConnectRPCHandler {
	return &ConnectRPCHandler{
		endpointCache:         make(map[int]ActiveLSEndpoint),
		lastInjected:          make(map[int]time.Time),
		lastInjectedPort:      make(map[int]int),
		lastInjectedCandidate: make(map[int]LSCandidate),
		authUnsupported:       make(map[int]LSCandidate),
		httpClient:            newLanguageServerClient(2 * time.Second),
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
	for _, s := range ResolveProcessAncestry(snapshots, configured) {
		if targetHost != "" && uncertainLanguageServerTarget(s, targetHost) {
			return nil, fmt.Errorf("无法确认语言服务进程 PID %d 的宿主归属，无法安全下发到 %s", s.PID, HostTypeLabel(targetHost))
		}
		cmd := s.CommandLine
		hostType, known := languageServerHost(s)
		if known && s.PID > 0 {
			csrf := csrfFlag.extract(cmd)
			appData := dataDirFlag.extract(cmd)
			isGlobal := !workspaceFlag.present(cmd)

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
	for pid, previous := range c.authUnsupported {
		if current, ok := live[pid]; !ok || current != previous {
			delete(c.authUnsupported, pid)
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

// FindListeningPortsContext 查询指定 PID 监听的本地 TCP 端口并保留可诊断错误。
func (c *ConnectRPCHandler) FindListeningPortsContext(ctx context.Context, pid int) ([]int, error) {
	if c.findListeningPorts != nil {
		return c.findListeningPorts(ctx, pid)
	}
	return DiscoverListeningPorts(ctx, pid)
}

// ScrapeCsrfTokenFromHTML 当命令行中未携带 token 时，从 Hub 页面提取 csrfToken
func (c *ConnectRPCHandler) ScrapeCsrfTokenFromHTML(ctx context.Context, protocol string, port int) string {
	url := protocol + "://" + model.LoopbackAddress(port) + "/"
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
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
		if m := htmlCsrfRegex.FindStringSubmatch(string(body)); len(m) > 1 {
			return m[1]
		}
	}
	return ""
}

func (c *ConnectRPCHandler) probePortEndpoint(ctx context.Context, protocol string, port int, csrfToken string) error {
	var failures []error
	methods := []string{"Heartbeat", "GetHeartbeat"}
	for _, method := range methods {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		start := time.Now()
		statusCode, _, err := DoLanguageServerConnectRPC(ctx, c.httpClient, protocol, port, method, csrfToken, []byte("{}"), 0)
		elapsed := time.Since(start).Round(time.Millisecond)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s port=%d %s after %s: %w", protocol, port, method, elapsed, err))
			continue
		}
		if statusCode >= 200 && statusCode < 300 {
			return nil
		}
		if csrfToken == "" && (statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden) {
			failures = append(failures, &lsAuthRequiredError{fmt.Errorf("%s port=%d %s after %s: HTTP %d", protocol, port, method, elapsed, statusCode)})
			continue
		}
		failures = append(failures, fmt.Errorf("%s port=%d %s after %s: HTTP %d", protocol, port, method, elapsed, statusCode))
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

	daemonToken := ""
	if cand.CSRFToken == "" {
		daemonDir := ""
		if c.daemonDirForCandidate != nil {
			daemonDir = c.daemonDirForCandidate(cand)
		} else {
			daemonDir = defaultDaemonMetadataDir(cand.HostType, cand.AppDataDir)
		}
		if tok, prefPort, ok := lookupDaemonMetadata(daemonDir, cand.PID, ports); ok {
			daemonToken = tok
			ports = prioritizePort(ports, prefPort)
		}
	}

	var failures []error
	for _, port := range ports {
		if err := ctx.Err(); err != nil {
			return nil, errors.Join(append(failures, err)...)
		}
		token := cand.CSRFToken
		if token == "" {
			token = daemonToken
		}
		if token == "" {
			token = c.ScrapeCsrfTokenFromHTML(ctx, "https", port)
			if token == "" {
				token = c.ScrapeCsrfTokenFromHTML(ctx, "http", port)
			}
		}

		// 优先探测 https，随后 http（避免将仅支持 TLS 的端口误识别为 HTTP 400 失败）
		for _, protocol := range []string{"https", "http"} {
			if err := c.probePortEndpoint(ctx, protocol, port, token); err != nil {
				failures = append(failures, err)
				continue
			}
			return &ActiveLSEndpoint{
				PID:            cand.PID,
				Port:           port,
				Protocol:       protocol,
				CSRFToken:      token,
				AppDataDir:     cand.AppDataDir,
				HostType:       cand.HostType,
				CommandLine:    cand.CommandLine,
				executablePath: cand.executablePath,
				ancestryKey:    cand.ancestryKey,
				startTime:      cand.startTime,
				Timestamp:      time.Now(),
			}, nil
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, errors.Join(append(failures, err)...)
	}
	joined := errors.Join(failures...)
	if cand.CSRFToken == "" && IsLSAuthRequiredError(joined) {
		return nil, &lsAuthRequiredError{fmt.Errorf("language server pid %d requires csrf token: %w", cand.PID, joined)}
	}
	return nil, &lsEndpointNotReadyError{fmt.Errorf("failed to probe active RPC port for pid %d: %w", cand.PID, joined)}
}

// CascadeRequest 两类宿主写入共用 cascade_id。更新标题时必须保留显式 false 的合并标志。
type CascadeRequest struct {
	Annotations      map[string]string `json:"annotations,omitempty"`
	CascadeID        string            `json:"cascade_id"`
	MergeAnnotations *bool             `json:"merge_annotations,omitempty"`
}

func ConversationTitle(id, title string, merge bool) CascadeRequest {
	return CascadeRequest{CascadeID: id, Annotations: map[string]string{"title": title}, MergeAnnotations: &merge}
}

// SendConnectRPC 向指定语言服务端点发送会话写入请求。
func (c *ConnectRPCHandler) SendConnectRPC(ctx context.Context, endpoint *ActiveLSEndpoint, method string, payload CascadeRequest) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return c.sendConnectRPC(ctx, endpoint, method, body)
}

func (c *ConnectRPCHandler) sendConnectRPC(ctx context.Context, endpoint *ActiveLSEndpoint, method string, body []byte) error {
	statusCode, _, err := DoLanguageServerConnectRPC(ctx, c.httpClient, endpoint.Protocol, endpoint.Port, method, endpoint.CSRFToken, body, 0)
	if err != nil {
		return err
	}
	if statusCode != http.StatusOK {
		return fmt.Errorf("status code: %d", statusCode)
	}
	return nil
}

// BroadcastSessionRPC 在分发给各端点之前只编码一次请求。
func (c *ConnectRPCHandler) BroadcastSessionRPC(
	ctx context.Context,
	candidates []LSCandidate,
	method string,
	payload CascadeRequest,
) (int, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	c.pruneEndpointCache(now)

	var wg sync.WaitGroup
	var successCount int
	var countMu sync.Mutex
	for _, cand := range candidates {
		wg.Add(1)
		go func(cand LSCandidate) {
			defer wg.Done()
			endpoint := c.resolveSessionEndpoint(ctx, cand, now)
			if endpoint == nil {
				return
			}
			if err := c.sendConnectRPC(ctx, endpoint, method, body); err == nil {
				countMu.Lock()
				successCount++
				countMu.Unlock()
			}
		}(cand)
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
	if ContainsPort(ports, cached.Port) {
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
		LogProbeError("host session RPC listener validation failed", err)
		return nil
	}
	if cached != nil {
		return cached
	}

	resolved, err := c.ResolveActiveEndpoint(ctx, cand)
	if err != nil {
		LogProbeError("host session RPC discovery failed", err)
		return nil
	}
	c.mu.Lock()
	c.endpointCache[cand.PID] = *resolved
	c.mu.Unlock()
	return resolved
}
