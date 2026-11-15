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
