package host

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

//go:embed composer_hud.js
var composerHUDJS string

var cdpJetskiURLRegex = regexp.MustCompile(`^https?://127\.0\.0\.1:\d+/`)

// BridgeHandler 处理来自宿主页面 window.__studioBridge(payloadJSON) 的请求并返回响应 JSON。
type BridgeHandler func(ctx context.Context, hostType model.HostType, targetID string, payloadJSON string) (string, error)

// CDPManager 管理三大桌面宿主的 Browser-Level CDP 探测、目标穿透与 Composer HUD 热注入。
type CDPManager struct {
	mu            sync.RWMutex
	rootCtx       context.Context
	rootCancel    context.CancelFunc
	closed        bool
	hostManager   *HostManager
	customPaths   map[string]string
	bridgeHandler BridgeHandler
	sessions      map[model.HostType]*cdpHostSession
	lastErrors    map[model.HostType]string
	httpClient    *http.Client
	hudScript     string

	// 可测试依赖钩子，生产环境使用默认跨平台实现
	probeRunning    func(ctx context.Context) (map[model.HostType]bool, error)
	resolveInstall  func(ctx context.Context, hostType model.HostType, custom string) (hostInstallation, error)
	readActivePort  func(hostType model.HostType) (*DevToolsActivePortInfo, error)
	inspectArgv     func(hostType model.HostType) (ArgvDebugStatus, error)
	enableArgvDebug func(hostType model.HostType) (bool, string, error)
}

// DefaultCDPManager 提供全局默认 CDP 管理器单例，便于业务服务直接挂载。
var DefaultCDPManager = NewCDPManager()

// NewCDPManager 创建一个新的 Browser-Level CDP 管理器实例。
func NewCDPManager() *CDPManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &CDPManager{
		rootCtx:     ctx,
		rootCancel:  cancel,
		customPaths: make(map[string]string),
		sessions:    make(map[model.HostType]*cdpHostSession),
		lastErrors:  make(map[model.HostType]string),
		httpClient: &http.Client{
			Timeout: 800 * time.Millisecond,
			// 环回地址探测严格绕过环境变量代理，避免系统代理拦截 127.0.0.1
			Transport: &http.Transport{Proxy: nil},
		},
		hudScript:       composerHUDJS,
		resolveInstall:  resolveHostInstallation,
		readActivePort:  ReadHostDevToolsActivePort,
		inspectArgv:     InspectHostArgvDebug,
		enableArgvDebug: EnableHostArgvDebug,
	}
}

// SetBridgeHandler 注册页面 __studioBridge 调用的后端处理器。
func (m *CDPManager) SetBridgeHandler(handler BridgeHandler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bridgeHandler = handler
}

// SetHostManager 注入宿主管理器以共享自定义路径与进程扫描配置。
func (m *CDPManager) SetHostManager(hm *HostManager) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hostManager = hm
}

// SetCustomPaths 同步用户自定义的宿主安装路径。
func (m *CDPManager) SetCustomPaths(paths map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := maps.Clone(paths)
	if copied == nil {
		copied = make(map[string]string)
	}
	m.customPaths = copied
}

func (m *CDPManager) getCustomPath(hostType model.HostType) string {
	m.mu.RLock()
	hm := m.hostManager
	paths := m.customPaths
	m.mu.RUnlock()

	if hm != nil {
		if p := hm.customPath(string(hostType)); p != "" {
			return p
		}
		if hostType == model.HostTypeExtension {
			if p := hm.customPath(string(model.HostTypeVSCode)); p != "" {
				return p
			}
		}
	}
	if p := strings.TrimSpace(paths[string(hostType)]); p != "" {
		return p
	}
	if hostType == model.HostTypeExtension {
		return strings.TrimSpace(paths[string(model.HostTypeVSCode)])
	}
	return ""
}

func (m *CDPManager) detectRunningHosts(ctx context.Context) map[model.HostType]bool {
	m.mu.RLock()
	hook := m.probeRunning
	hm := m.hostManager
	m.mu.RUnlock()

	if hook != nil {
		if res, err := hook(ctx); err == nil {
			return res
		}
		return map[model.HostType]bool{}
	}

	running := make(map[model.HostType]bool, len(CDPSupportedHosts))
	var snapshots []ProcessSnapshot
	var scanErr error

	if hm != nil && hm.scanProcessesHook != nil {
		snapshots, scanErr = hm.scanProcessesHook(ctx)
	} else {
		probe := NewProcessProbe()
		snapshots, scanErr = probe.ScanProcesses(ctx)
	}
	if scanErr != nil {
		return running
	}

	for _, snap := range snapshots {
		if snap.PID <= 0 {
			continue
		}
		ht, ok := ClassifyHost(snap)
		if !ok {
			continue
		}
		if norm, supported := NormalizeCDPHostType(ht); supported {
			running[norm] = true
		}
	}
	return running
}

func (m *CDPManager) isHostInstalled(ctx context.Context, hostType model.HostType) bool {
	custom := m.getCustomPath(hostType)
	m.mu.RLock()
	resolveFn := m.resolveInstall
	m.mu.RUnlock()
	if resolveFn == nil {
		resolveFn = resolveHostInstallation
	}
	if _, err := resolveFn(ctx, hostType, custom); err == nil {
		return true
	}
	if hostType == model.HostTypeExtension {
		if readVsCodeExtensionVersion(custom) != "" {
			return true
		}
	}
	return false
}

// ProbeAllHosts 探测 Antigravity App / Antigravity IDE / VS Code 三端宿主的 CDP 与注入状态。
func (m *CDPManager) ProbeAllHosts(ctx context.Context) ([]model.HostCDPStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	runningMap := m.detectRunningHosts(ctx)
	results := make([]model.HostCDPStatus, 0, len(CDPSupportedHosts))

	for _, hostType := range CDPSupportedHosts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		st := m.probeSingleHost(ctx, hostType, runningMap[hostType])
		results = append(results, st)
	}
	return results, nil
}

func (m *CDPManager) probeSingleHost(ctx context.Context, hostType model.HostType, isRunning bool) model.HostCDPStatus {
	status := model.HostCDPStatus{
		HostType:    hostType,
		Name:        CDPHostDisplayName(hostType),
		IsInstalled: m.isHostInstalled(ctx, hostType),
		IsRunning:   isRunning,
	}

	m.mu.RLock()
	inspectFn := m.inspectArgv
	readPortFn := m.readActivePort
	sess := m.sessions[hostType]
	lastErr := m.lastErrors[hostType]
	m.mu.RUnlock()

	if inspectFn != nil {
		if argvStatus, err := inspectFn(hostType); err == nil {
			status.ArgvConfigured = argvStatus.Configured
			status.ArgvPath = argvStatus.FilePath
		}
	}

	if sess != nil && sess.isAlive() {
		matched, injected := sess.counts()
		status.IsRunning = true
		status.DebugEnabled = true
		status.DebugPort = sess.port
		status.TargetCount = matched
		status.InjectedCount = injected
		status.IsInjected = true
		status.State = model.HostCDPStateInjected
		return status
	}

	if status.IsRunning && readPortFn != nil {
		if portInfo, err := readPortFn(hostType); err == nil && portInfo != nil {
			if m.verifyCDPAlive(ctx, portInfo) {
				status.DebugEnabled = true
				status.DebugPort = portInfo.Port
				status.TargetCount = m.countHTTPTotals(ctx, portInfo.Port)
			}
		}
	}

	status.NeedsRestart = status.IsInstalled && status.IsRunning && !status.DebugEnabled && SupportsArgvDebug(hostType) && status.ArgvConfigured
	status.LastError = lastErr

	switch {
	case !status.IsInstalled:
		status.State = model.HostCDPStateNotInstalled
	case !status.IsRunning:
		status.State = model.HostCDPStateNotRunning
	case status.IsInjected:
		status.State = model.HostCDPStateInjected
	case status.DebugEnabled:
		status.State = model.HostCDPStateReady
	default:
		status.State = model.HostCDPStateDebugDisabled
	}

	return status
}

func (m *CDPManager) verifyCDPAlive(ctx context.Context, info *DevToolsActivePortInfo) bool {
	if info == nil || info.Port < 1 || info.Port > 65535 {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
	defer cancel()

	endpoint := fmt.Sprintf("http://127.0.0.1:%d/json/version", info.Port)
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return false
	}
	var versionInfo struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.Unmarshal(body, &versionInfo); err != nil {
		return false
	}
	if strings.TrimSpace(versionInfo.WebSocketDebuggerURL) == "" {
		return true
	}
	parsedWS, err := url.Parse(versionInfo.WebSocketDebuggerURL)
	if err != nil {
		return false
	}
	// 核对 BrowserPath 一致性，防止命中端口复用的无关进程
	return parsedWS.Path == info.BrowserPath
}

func (m *CDPManager) countHTTPTotals(ctx context.Context, port int) int {
	probeCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	endpoint := fmt.Sprintf("http://127.0.0.1:%d/json/list", port)
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0
	}
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return 0
	}
	var targets []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	if err := json.Unmarshal(body, &targets); err != nil {
		return 0
	}
	count := 0
	for _, t := range targets {
		if isCDPDocumentTarget(t.Type, t.URL) && cdpJetskiURLRegex.MatchString(t.URL) {
			count++
		}
	}
	return count
}

// EnableHostDebug 为指定宿主写入 argv.json 中的 "remote-debugging-port": "0"。
func (m *CDPManager) EnableHostDebug(hostType model.HostType) error {
	norm, ok := NormalizeCDPHostType(hostType)
	if !ok {
		return fmt.Errorf("不支持 CDP 的宿主类型: %q", hostType)
	}
	m.mu.RLock()
	enableFn := m.enableArgvDebug
	m.mu.RUnlock()
	if enableFn == nil {
		enableFn = EnableHostArgvDebug
	}
	changed, backupPath, err := enableFn(norm)
	if err != nil {
		return err
	}
	if changed {
		log.Printf("[CDP] 已为 %s 写入调试配置（备份=%s）", CDPHostDisplayName(norm), backupPath)
	}
	return nil
}

// StartInjection 启动指定宿主的 Browser-Level CDP 连接并自动附着、穿透注入 Composer HUD。
// 当 hostType 为空或 "all" 时，自动注入所有当前已运行且开启 CDP 的就绪宿主。
func (m *CDPManager) StartInjection(ctx context.Context, hostType model.HostType) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.RLock()
	closed := m.closed
	m.mu.RUnlock()
	if closed {
		return errors.New("CDP 管理器已关闭")
	}

	trimmed := strings.TrimSpace(string(hostType))
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		statuses, err := m.ProbeAllHosts(ctx)
		if err != nil {
			return err
		}
		var readyHosts []model.HostType
		for _, st := range statuses {
			if st.IsRunning && (st.DebugEnabled || st.IsInjected) {
				readyHosts = append(readyHosts, st.HostType)
			}
		}
		if len(readyHosts) == 0 {
			return errors.New("未检测到已运行且开启 CDP 调试端口的宿主")
		}
		var errs []error
		success := 0
		for _, ht := range readyHosts {
			if err := m.startSingleInjection(ctx, ht); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", CDPHostDisplayName(ht), err))
			} else {
				success++
			}
		}
		if success == 0 {
			return errors.Join(errs...)
		}
		return nil
	}

	norm, ok := NormalizeCDPHostType(hostType)
	if !ok {
		return fmt.Errorf("不支持 CDP 的宿主类型: %q", hostType)
	}
	return m.startSingleInjection(ctx, norm)
}

func (m *CDPManager) startSingleInjection(ctx context.Context, hostType model.HostType) error {
	m.mu.RLock()
	readPortFn := m.readActivePort
	existing := m.sessions[hostType]
	m.mu.RUnlock()

	if existing != nil && existing.isAlive() {
		// 幂等刷新：已连上的宿主触发一次重新发现以确保新打开的窗口/标签页被注入
		_ = existing.discoverAndAttachExisting(ctx)
		return nil
	}

	if readPortFn == nil {
		readPortFn = ReadHostDevToolsActivePort
	}
	portInfo, err := readPortFn(hostType)
	if err != nil {
		msg := fmt.Sprintf("未能读取 %s 的 DevToolsActivePort（请确认宿主已运行并启用调试端口）: %v", CDPHostDisplayName(hostType), err)
		m.setHostError(hostType, msg)
		return errors.New(msg)
	}

	wsConn, err := dialCDPWebSocket(ctx, portInfo.WebSocketURL)
	if err != nil {
		msg := fmt.Sprintf("连接 %s CDP 服务失败（端口 %d）: %v", CDPHostDisplayName(hostType), portInfo.Port, err)
		m.setHostError(hostType, msg)
		return errors.New(msg)
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		_ = wsConn.Close()
		return errors.New("CDP 管理器已关闭")
	}
	oldSess := m.sessions[hostType]
	sess := newCDPHostSession(m, m.rootCtx, hostType, portInfo.Port, wsConn)
	m.sessions[hostType] = sess
	delete(m.lastErrors, hostType)
	m.mu.Unlock()

	if oldSess != nil {
		oldSess.stop(false)
	}

	sess.startReadLoop()

	if err := sess.bootstrap(ctx); err != nil {
		m.setHostError(hostType, err.Error())
		m.removeSessionIfSame(hostType, sess)
		sess.stop(false)
		return err
	}

	log.Printf("[CDP] 已连接并启动 %s Composer HUD 注入（端口=%d）", CDPHostDisplayName(hostType), portInfo.Port)
	return nil
}

// StopInjection 停止指定宿主（或全部宿主）的 CDP 注入并卸载已注入的 HUD DOM。
func (m *CDPManager) StopInjection(hostType model.HostType) error {
	trimmed := strings.TrimSpace(string(hostType))
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		m.mu.Lock()
		toStop := make([]*cdpHostSession, 0, len(m.sessions))
		for k, s := range m.sessions {
			toStop = append(toStop, s)
			delete(m.sessions, k)
		}
		clear(m.lastErrors)
		m.mu.Unlock()

		for _, s := range toStop {
			s.stop(true)
		}
		return nil
	}

	norm, ok := NormalizeCDPHostType(hostType)
	if !ok {
		return fmt.Errorf("不支持 CDP 的宿主类型: %q", hostType)
	}

	m.mu.Lock()
	sess := m.sessions[norm]
	delete(m.sessions, norm)
	delete(m.lastErrors, norm)
	m.mu.Unlock()

	if sess != nil {
		sess.stop(true)
		log.Printf("[CDP] 已停止 %s 的 HUD 注入会话", CDPHostDisplayName(norm))
	}
	return nil
}

// BroadcastMetrics 将最新会话性能指标与上下文快照推送到所有已注入的宿主 Target。
func (m *CDPManager) BroadcastMetrics(payloadJSON string) {
	if strings.TrimSpace(payloadJSON) == "" {
		return
	}
	lit, err := json.Marshal(payloadJSON)
	if err != nil {
		return
	}
	expr := fmt.Sprintf("typeof window.__studioOnMetricsUpdate === 'function' && window.__studioOnMetricsUpdate(%s)", lit)

	m.mu.RLock()
	if m.closed {
		m.mu.RUnlock()
		return
	}
	sessions := make([]*cdpHostSession, 0, len(m.sessions))
	for _, s := range m.sessions {
		if s != nil && s.isAlive() {
			sessions = append(sessions, s)
		}
	}
	m.mu.RUnlock()

	for _, s := range sessions {
		s.broadcastEval(expr)
	}
}

// Close 关闭整个 CDP 管理器，停止所有宿主会话并等待后台协程彻底退出。
func (m *CDPManager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	toStop := make([]*cdpHostSession, 0, len(m.sessions))
	for k, s := range m.sessions {
		toStop = append(toStop, s)
		delete(m.sessions, k)
	}
	cancel := m.rootCancel
	m.mu.Unlock()

	for _, s := range toStop {
		s.stop(true)
	}
	if cancel != nil {
		cancel()
	}
}

func (m *CDPManager) setHostError(hostType model.HostType, msg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if msg == "" {
		delete(m.lastErrors, hostType)
	} else {
		m.lastErrors[hostType] = msg
	}
}

func (m *CDPManager) removeSessionIfSame(hostType model.HostType, sess *cdpHostSession) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sessions[hostType] == sess {
		delete(m.sessions, hostType)
	}
}

// -----------------------------------------------------------------------------
// Browser-Level CDP 会话与 Target 附着控制
// -----------------------------------------------------------------------------

type cdpHostSession struct {
	manager  *CDPManager
	hostType model.HostType
	port     int
	ws       *cdpWSConn

	ctx      context.Context
	cancel   context.CancelFunc
	stopOnce sync.Once
	alive    atomic.Bool
	wgMu     sync.Mutex // 保护活跃状态切换与 wg.Add 的并发互斥，避免 WaitGroup.Add 与 Wait 竞态
	wg       sync.WaitGroup

	nextID    atomic.Int64
	pendingMu sync.Mutex
	pending   map[int64]chan cdpRPCResult

	targetsMu       sync.Mutex
	targetsBySess   map[string]*cdpAttachedTarget
	attachedTargets map[string]bool // targetID -> 是否已发出 attach
}

type cdpAttachedTarget struct {
	sessionID     string
	targetID      string
	targetType    string
	url           string
	matched       atomic.Bool
	injected      atomic.Bool
	runtimeOn     bool
	lastContextID int64

	ctx       context.Context
	cancel    context.CancelFunc
	injectMu  sync.Mutex
	autoAtSet bool
}

type cdpRPCRequest struct {
	ID        int64  `json:"id"`
	Method    string `json:"method"`
	Params    any    `json:"params,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}

type cdpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *cdpRPCError) Error() string {
	return fmt.Sprintf("CDP 错误 (%d): %s", e.Code, e.Message)
}

type cdpRPCResult struct {
	Result json.RawMessage
	Err    error
}

type cdpWireMessage struct {
	ID        int64           `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *cdpRPCError    `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type cdpTargetInfo struct {
	TargetID string `json:"targetId"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Attached bool   `json:"attached"`
}

func newCDPHostSession(manager *CDPManager, parentCtx context.Context, hostType model.HostType, port int, ws *cdpWSConn) *cdpHostSession {
	ctx, cancel := context.WithCancel(parentCtx)
	s := &cdpHostSession{
		manager:         manager,
		hostType:        hostType,
		port:            port,
		ws:              ws,
		ctx:             ctx,
		cancel:          cancel,
		pending:         make(map[int64]chan cdpRPCResult),
		targetsBySess:   make(map[string]*cdpAttachedTarget),
		attachedTargets: make(map[string]bool),
	}
	s.alive.Store(true)
	return s
}

func (s *cdpHostSession) isAlive() bool {
	return s.alive.Load() && s.ctx.Err() == nil
}

func (s *cdpHostSession) tryEnterWG() bool {
	s.wgMu.Lock()
	defer s.wgMu.Unlock()
	if !s.alive.Load() || s.ctx.Err() != nil {
		return false
	}
	s.wg.Add(1)
	return true
}

func (s *cdpHostSession) deactivate() {
	s.wgMu.Lock()
	s.alive.Store(false)
	s.cancel()
	s.wgMu.Unlock()
}

func (s *cdpHostSession) counts() (matched int, injected int) {
	s.targetsMu.Lock()
	defer s.targetsMu.Unlock()
	for _, t := range s.targetsBySess {
		if t.matched.Load() {
			matched++
		}
		if t.injected.Load() {
			injected++
		}
	}
	return matched, injected
}

func (s *cdpHostSession) startReadLoop() {
	if !s.tryEnterWG() {
		return
	}
	go func() {
		defer s.wg.Done()
		defer s.handleDisconnect()

		for {
			raw, err := s.ws.ReadText()
			if err != nil {
				return
			}
			var msg cdpWireMessage
			if err := json.Unmarshal(raw, &msg); err != nil {
				continue
			}

			if msg.ID != 0 {
				s.resolvePending(msg.ID, msg.Result, msg.Error)
				continue
			}

			if msg.Method != "" {
				s.dispatchEvent(msg)
			}
		}
	}()
}

func (s *cdpHostSession) handleDisconnect() {
	s.deactivate()
	s.failAllPending(errors.New("CDP 连接已断开"))
	s.clearAllTargets()
	_ = s.ws.Close()
	s.manager.removeSessionIfSame(s.hostType, s)
}

func (s *cdpHostSession) resolvePending(id int64, result json.RawMessage, rpcErr *cdpRPCError) {
	s.pendingMu.Lock()
	ch := s.pending[id]
	if ch != nil {
		delete(s.pending, id)
	}
	s.pendingMu.Unlock()

	if ch == nil {
		return
	}
	res := cdpRPCResult{Result: result}
	if rpcErr != nil {
		res.Err = rpcErr
	}
	ch <- res
}

func (s *cdpHostSession) failAllPending(err error) {
	s.pendingMu.Lock()
	pending := s.pending
	s.pending = make(map[int64]chan cdpRPCResult)
	s.pendingMu.Unlock()

	for _, ch := range pending {
		ch <- cdpRPCResult{Err: err}
	}
}

func (s *cdpHostSession) clearAllTargets() {
	s.targetsMu.Lock()
	targets := s.targetsBySess
	s.targetsBySess = make(map[string]*cdpAttachedTarget)
	s.attachedTargets = make(map[string]bool)
	s.targetsMu.Unlock()

	for _, t := range targets {
		t.cancel()
	}
}

func (s *cdpHostSession) call(ctx context.Context, sessionID, method string, params any, out any) error {
	if !s.isAlive() {
		return errors.New("CDP 会话未连接或已关闭")
	}
	if ctx == nil {
		ctx = s.ctx
	}
	id := s.nextID.Add(1)
	ch := make(chan cdpRPCResult, 1)

	s.pendingMu.Lock()
	if !s.isAlive() {
		s.pendingMu.Unlock()
		return errors.New("CDP 会话已关闭")
	}
	s.pending[id] = ch
	s.pendingMu.Unlock()

	payload, err := json.Marshal(cdpRPCRequest{
		ID:        id,
		Method:    method,
		Params:    params,
		SessionID: sessionID,
	})
	if err != nil {
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return err
	}

	if err := s.ws.WriteText(payload); err != nil {
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return err
	}

	select {
	case res := <-ch:
		if res.Err != nil {
			return res.Err
		}
		if out != nil && len(res.Result) > 0 {
			if err := json.Unmarshal(res.Result, out); err != nil {
				return err
			}
		}
		return nil
	case <-ctx.Done():
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return ctx.Err()
	case <-s.ctx.Done():
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return errors.New("CDP 连接已终止")
	}
}

func (s *cdpHostSession) bootstrap(ctx context.Context) error {
	bootCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	// 1. 开启全局 Target 发现与自动平坦附着（支持穿透 vscode-webview:// 及 OOPIF iframe）
	if err := s.call(bootCtx, "", "Target.setDiscoverTargets", map[string]any{"discover": true}, nil); err != nil {
		return fmt.Errorf("开启 Target.setDiscoverTargets 失败: %w", err)
	}
	if err := s.call(bootCtx, "", "Target.setAutoAttach", map[string]any{
		"autoAttach":             true,
		"waitForDebuggerOnStart": false,
		"flatten":                true,
	}, nil); err != nil {
		return fmt.Errorf("开启 Target.setAutoAttach 失败: %w", err)
	}

	// 2. 主动扫描存量 Target 并补齐附着，防止遗漏打开较早的页面或 webview
	return s.discoverAndAttachExisting(bootCtx)
}

func (s *cdpHostSession) discoverAndAttachExisting(ctx context.Context) error {
	var resp struct {
		TargetInfos []cdpTargetInfo `json:"targetInfos"`
	}
	if err := s.call(ctx, "", "Target.getTargets", map[string]any{}, &resp); err != nil {
		return fmt.Errorf("获取现有 CDP Targets 失败: %w", err)
	}
	for _, info := range resp.TargetInfos {
		if !isCDPDocumentTarget(info.Type, info.URL) {
			continue
		}
		s.ensureTargetAttached(ctx, info)
	}
	return nil
}

func (s *cdpHostSession) ensureTargetAttached(ctx context.Context, info cdpTargetInfo) {
	if info.TargetID == "" || !isCDPDocumentTarget(info.Type, info.URL) {
		return
	}

	s.targetsMu.Lock()
	already := s.attachedTargets[info.TargetID]
	if !already {
		s.attachedTargets[info.TargetID] = true
	}
	s.targetsMu.Unlock()
	if already {
		return
	}

	var attachResp struct {
		SessionID string `json:"sessionId"`
	}
	callCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	err := s.call(callCtx, "", "Target.attachToTarget", map[string]any{
		"targetId": info.TargetID,
		"flatten":  true,
	}, &attachResp)
	if err != nil {
		s.targetsMu.Lock()
		delete(s.attachedTargets, info.TargetID)
		s.targetsMu.Unlock()
		return
	}
	if attachResp.SessionID != "" {
		s.registerAndProcessTarget(attachResp.SessionID, info)
	}
}

// dispatchEvent 在读循环内非阻塞分派 CDP 事件，绝不在 readLoop 中同步发送 CDP 命令以避免死锁。
func (s *cdpHostSession) dispatchEvent(msg cdpWireMessage) {
	switch msg.Method {
	case "Target.attachedToTarget":
		var params struct {
			SessionID  string        `json:"sessionId"`
			TargetInfo cdpTargetInfo `json:"targetInfo"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.SessionID != "" {
			s.registerAndProcessTarget(params.SessionID, params.TargetInfo)
		}

	case "Target.detachedFromTarget":
		var params struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.SessionID != "" {
			s.removeTargetBySession(params.SessionID)
		}

	case "Target.targetDestroyed":
		var params struct {
			TargetID string `json:"targetId"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.TargetID != "" {
			s.removeTargetByID(params.TargetID)
		}

	case "Target.targetCreated":
		var params struct {
			TargetInfo cdpTargetInfo `json:"targetInfo"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && isCDPDocumentTarget(params.TargetInfo.Type, params.TargetInfo.URL) {
			info := params.TargetInfo
			s.spawnWorker(func() {
				callCtx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
				defer cancel()
				s.ensureTargetAttached(callCtx, info)
			})
		}

	case "Target.targetInfoChanged":
		var params struct {
			TargetInfo cdpTargetInfo `json:"targetInfo"`
		}
		if json.Unmarshal(msg.Params, &params) == nil {
			s.handleTargetInfoChanged(params.TargetInfo)
		}

	case "Runtime.executionContextCreated":
		if msg.SessionID == "" {
			return
		}
		var params struct {
			Context struct {
				ID      int64 `json:"id"`
				AuxData *struct {
					IsDefault bool `json:"isDefault"`
				} `json:"auxData"`
			} `json:"context"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.Context.ID != 0 {
			isDefault := params.Context.AuxData == nil || params.Context.AuxData.IsDefault
			if isDefault {
				s.handleExecutionContextCreated(msg.SessionID, params.Context.ID)
			}
		}

	case "Runtime.bindingCalled":
		if msg.SessionID == "" {
			return
		}
		var params struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.Name == "__studioBridge" {
			s.handleBridgeCall(msg.SessionID, params.Payload)
		}
	}
}

func (s *cdpHostSession) spawnWorker(fn func()) {
	if !s.tryEnterWG() {
		return
	}
	go func() {
		defer s.wg.Done()
		if s.ctx.Err() != nil {
			return
		}
		fn()
	}()
}

func (s *cdpHostSession) registerAndProcessTarget(sessionID string, info cdpTargetInfo) {
	if !isCDPDocumentTarget(info.Type, info.URL) {
		return
	}

	s.targetsMu.Lock()
	if _, exists := s.targetsBySess[sessionID]; exists {
		s.targetsMu.Unlock()
		return
	}
	tCtx, tCancel := context.WithCancel(s.ctx)
	target := &cdpAttachedTarget{
		sessionID:  sessionID,
		targetID:   info.TargetID,
		targetType: info.Type,
		url:        info.URL,
		ctx:        tCtx,
		cancel:     tCancel,
	}
	s.targetsBySess[sessionID] = target
	if info.TargetID != "" {
		s.attachedTargets[info.TargetID] = true
	}
	s.targetsMu.Unlock()

	s.spawnWorker(func() {
		s.processTarget(target)
	})
}

func (s *cdpHostSession) processTarget(target *cdpAttachedTarget) {
	target.injectMu.Lock()
	defer target.injectMu.Unlock()

	if target.ctx.Err() != nil {
		return
	}

	// 1. 穿透嵌套容器（例如 VS Code Workbench -> vscode-webview:// -> jetski-frame iframe）
	if !target.autoAtSet {
		target.autoAtSet = true
		autoCtx, cancel := context.WithTimeout(target.ctx, 2*time.Second)
		_ = s.call(autoCtx, target.sessionID, "Target.setAutoAttach", map[string]any{
			"autoAttach":             true,
			"waitForDebuggerOnStart": false,
			"flatten":                true,
		}, nil)
		cancel()
	}

	if target.ctx.Err() != nil {
		return
	}

	// 2. 判断是否匹配注入规则：URL 匹配 ^https?://127\.0\.0\.1:\d+/ 或 DOM 包含三端兼容的 Composer Footer
	if !target.matched.Load() {
		s.targetsMu.Lock()
		currentURL := target.url
		s.targetsMu.Unlock()
		if cdpJetskiURLRegex.MatchString(currentURL) {
			target.matched.Store(true)
		} else if !isIgnorableProbeURL(currentURL) && s.probeTargetHasComposerFooter(target) {
			target.matched.Store(true)
		}
	}

	if !target.matched.Load() || target.injected.Load() {
		return
	}

	s.injectHUDLocked(target)
}

func (s *cdpHostSession) probeTargetHasComposerFooter(target *cdpAttachedTarget) bool {
	probeCtx, cancel := context.WithTimeout(target.ctx, 2*time.Second)
	defer cancel()

	var evalResp struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
	}
	err := s.call(probeCtx, target.sessionID, "Runtime.evaluate", map[string]any{
		"expression":    "typeof document !== 'undefined' && Boolean(document.querySelector('.agy-composer-footer') || document.querySelector('[class~=\"@container/input-footer\"]') || document.querySelector('[data-testid=\"agent-input-box\"]'))",
		"returnByValue": true,
	}, &evalResp)
	if err != nil {
		return false
	}
	matched, _ := evalResp.Result.Value.(bool)
	return matched
}

func (s *cdpHostSession) injectHUDLocked(target *cdpAttachedTarget) {
	if target.ctx.Err() != nil {
		return
	}

	if !target.runtimeOn {
		rtCtx, cancel := context.WithTimeout(target.ctx, 3*time.Second)
		err := s.call(rtCtx, target.sessionID, "Runtime.enable", map[string]any{}, nil)
		cancel()
		if err == nil {
			target.runtimeOn = true
		}
	}

	bindCtx, cancelBind := context.WithTimeout(target.ctx, 3*time.Second)
	err := s.call(bindCtx, target.sessionID, "Runtime.addBinding", map[string]any{
		"name": "__studioBridge",
	}, nil)
	cancelBind()
	if err != nil {
		log.Printf("[CDP] 注册 __studioBridge 失败 (%s/%s): %v", s.hostType, target.targetID, err)
		return
	}

	evalCtx, cancelEval := context.WithTimeout(target.ctx, 4*time.Second)
	var evalResp struct {
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	err = s.call(evalCtx, target.sessionID, "Runtime.evaluate", map[string]any{
		"expression":    s.manager.hudScript,
		"returnByValue": true,
		"awaitPromise":  false,
	}, &evalResp)
	cancelEval()
	if err != nil {
		log.Printf("[CDP] 注入 Composer HUD 脚本失败 (%s/%s): %v", s.hostType, target.targetID, err)
		return
	}
	if evalResp.ExceptionDetails != nil {
		log.Printf("[CDP] 执行 Composer HUD 脚本异常 (%s/%s): %s", s.hostType, target.targetID, evalResp.ExceptionDetails.Text)
		return
	}

	target.injected.Store(true)
}

func (s *cdpHostSession) handleTargetInfoChanged(info cdpTargetInfo) {
	if !isCDPDocumentTarget(info.Type, info.URL) {
		return
	}
	s.targetsMu.Lock()
	var target *cdpAttachedTarget
	for _, t := range s.targetsBySess {
		if t.targetID == info.TargetID {
			t.url = info.URL
			target = t
			break
		}
	}
	s.targetsMu.Unlock()

	if target == nil {
		s.spawnWorker(func() {
			callCtx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
			defer cancel()
			s.ensureTargetAttached(callCtx, info)
		})
		return
	}

	s.spawnWorker(func() {
		s.processTarget(target)
	})
}

func (s *cdpHostSession) handleExecutionContextCreated(sessionID string, contextID int64) {
	s.targetsMu.Lock()
	target := s.targetsBySess[sessionID]
	s.targetsMu.Unlock()
	if target == nil {
		return
	}

	s.spawnWorker(func() {
		target.injectMu.Lock()
		defer target.injectMu.Unlock()

		if !target.matched.Load() || target.ctx.Err() != nil {
			return
		}
		// 首次启用 Runtime.enable 后，宿主会立即上报初始主上下文 ID；此时若已完成首次注入，只记录 ID 而不重复注入。
		if target.lastContextID == 0 && target.injected.Load() {
			target.lastContextID = contextID
			return
		}
		if target.lastContextID == contextID && target.injected.Load() {
			return
		}
		target.lastContextID = contextID
		target.injected.Store(false)
		s.injectHUDLocked(target)
	})
}

func (s *cdpHostSession) handleBridgeCall(sessionID, payloadJSON string) {
	s.targetsMu.Lock()
	target := s.targetsBySess[sessionID]
	s.targetsMu.Unlock()
	if target == nil {
		return
	}

	var envelope struct {
		ReqID string `json:"reqId"`
	}
	_ = json.Unmarshal([]byte(payloadJSON), &envelope)

	s.spawnWorker(func() {
		if target.ctx.Err() != nil {
			return
		}
		s.manager.mu.RLock()
		handler := s.manager.bridgeHandler
		s.manager.mu.RUnlock()

		var resJSON string
		if handler == nil {
			resJSON = encodeBridgeErrorJSON(errors.New("Studio Bridge 处理器未就绪"))
		} else {
			callCtx, cancel := context.WithTimeout(target.ctx, 60*time.Second)
			res, err := handler(callCtx, s.hostType, target.targetID, payloadJSON)
			cancel()
			if err != nil {
				resJSON = encodeBridgeErrorJSON(err)
			} else if strings.TrimSpace(res) == "" {
				resJSON = "{}"
			} else {
				resJSON = res
			}
		}

		if target.ctx.Err() != nil || envelope.ReqID == "" {
			return
		}

		reqLit, err1 := json.Marshal(envelope.ReqID)
		resLit, err2 := json.Marshal(resJSON)
		if err1 != nil || err2 != nil {
			return
		}
		expr := fmt.Sprintf("typeof window.__studioOnBridgeReply === 'function' && window.__studioOnBridgeReply(%s, %s)", reqLit, resLit)

		replyCtx, cancelReply := context.WithTimeout(target.ctx, 3*time.Second)
		defer cancelReply()
		if err := s.call(replyCtx, target.sessionID, "Runtime.evaluate", map[string]any{
			"expression":    expr,
			"returnByValue": true,
		}, nil); err != nil && target.ctx.Err() == nil {
			log.Printf("[CDP] 回传 __studioOnBridgeReply 失败 (%s/%s): %v", s.hostType, target.targetID, err)
		}
	})
}

func (s *cdpHostSession) removeTargetBySession(sessionID string) {
	s.targetsMu.Lock()
	t := s.targetsBySess[sessionID]
	if t != nil {
		delete(s.targetsBySess, sessionID)
		if t.targetID != "" {
			stillExists := false
			for _, other := range s.targetsBySess {
				if other.targetID == t.targetID {
					stillExists = true
					break
				}
			}
			if !stillExists {
				delete(s.attachedTargets, t.targetID)
			}
		}
	}
	s.targetsMu.Unlock()

	if t != nil {
		t.cancel()
	}
}

func (s *cdpHostSession) removeTargetByID(targetID string) {
	s.targetsMu.Lock()
	var removed []*cdpAttachedTarget
	for sessID, t := range s.targetsBySess {
		if t.targetID == targetID {
			removed = append(removed, t)
			delete(s.targetsBySess, sessID)
		}
	}
	delete(s.attachedTargets, targetID)
	s.targetsMu.Unlock()

	for _, t := range removed {
		t.cancel()
	}
}

func (s *cdpHostSession) broadcastEval(expr string) {
	s.targetsMu.Lock()
	targets := make([]*cdpAttachedTarget, 0, len(s.targetsBySess))
	for _, t := range s.targetsBySess {
		if t.injected.Load() && t.ctx.Err() == nil {
			targets = append(targets, t)
		}
	}
	s.targetsMu.Unlock()

	for _, target := range targets {
		t := target
		s.spawnWorker(func() {
			evalCtx, cancel := context.WithTimeout(t.ctx, 2*time.Second)
			defer cancel()
			_ = s.call(evalCtx, t.sessionID, "Runtime.evaluate", map[string]any{
				"expression":    expr,
				"returnByValue": true,
			}, nil)
		})
	}
}

func (s *cdpHostSession) stop(unmountDOM bool) {
	s.stopOnce.Do(func() {
		if unmountDOM && s.isAlive() {
			s.unmountAllInjected()
		}
		s.deactivate()
		s.failAllPending(errors.New("CDP 注入已停止"))
		s.clearAllTargets()
		_ = s.ws.Close()
		s.wg.Wait()
	})
}

func (s *cdpHostSession) unmountAllInjected() {
	s.targetsMu.Lock()
	targets := make([]*cdpAttachedTarget, 0, len(s.targetsBySess))
	for _, t := range s.targetsBySess {
		if t.injected.Load() && t.ctx.Err() == nil {
			targets = append(targets, t)
		}
	}
	s.targetsMu.Unlock()

	if len(targets) == 0 {
		return
	}

	var unmountWG sync.WaitGroup
	for _, target := range targets {
		t := target
		unmountWG.Add(1)
		go func() {
			defer unmountWG.Done()
			ctx, cancel := context.WithTimeout(s.ctx, 1200*time.Millisecond)
			defer cancel()
			_ = s.call(ctx, t.sessionID, "Runtime.evaluate", map[string]any{
				"expression":    "typeof window.__studioHudUnmount === 'function' && window.__studioHudUnmount()",
				"returnByValue": true,
			}, nil)
		}()
	}
	unmountWG.Wait()
}

func isCDPDocumentTarget(targetType, rawURL string) bool {
	lowerType := strings.ToLower(strings.TrimSpace(targetType))
	switch lowerType {
	case "", "page", "iframe", "webview":
	default:
		return false
	}
	lowerURL := strings.ToLower(strings.TrimSpace(rawURL))
	if strings.HasPrefix(lowerURL, "devtools://") ||
		strings.HasPrefix(lowerURL, "chrome-devtools://") ||
		strings.HasPrefix(lowerURL, "chrome://") {
		return false
	}
	return true
}

func isIgnorableProbeURL(rawURL string) bool {
	lower := strings.ToLower(strings.TrimSpace(rawURL))
	return lower == "" || lower == "about:blank" || strings.HasPrefix(lower, "data:")
}

func encodeBridgeErrorJSON(err error) string {
	b, _ := json.Marshal(map[string]any{
		"ok":    false,
		"error": err.Error(),
	})
	return string(b)
}
