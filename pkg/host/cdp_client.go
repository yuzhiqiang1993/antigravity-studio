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
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

//go:embed composer_hud.js
var composerHUDJS string

// BridgeHandler 处理来自宿主页面 window.__studioBridge(payloadJSON) 的请求并返回响应 JSON。
type BridgeHandler func(ctx context.Context, hostType model.HostType, targetID string, payloadJSON string) (string, error)

// CDPManager 管理三大桌面宿主的 Browser-Level CDP 探测、目标穿透与 Composer HUD 热注入。
type CDPManager struct {
	injectionMu   sync.Mutex // 串行自动检查、手动启停，避免停用后被在途注入覆盖。
	autoEnabled   bool
	autoPaused    map[model.HostType]bool
	autoCancel    context.CancelFunc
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
	hudLang       string

	// 可测试依赖钩子，生产环境使用默认跨平台实现
	ownsHUDPort     func(context.Context, model.HostType, int) bool
	probeRunning    func(ctx context.Context) (map[model.HostType]bool, error)
	resolveInstall  func(ctx context.Context, hostType model.HostType, custom string) (hostInstallation, error)
	readActivePort  func(hostType model.HostType) (*DevToolsActivePortInfo, error)
	inspectArgv     func(hostType model.HostType) (ArgvDebugStatus, error)
	enableArgvDebug func(hostType model.HostType) (bool, string, error)
}

// NewCDPManager 创建一个新的 Browser-Level CDP 管理器实例。
func NewCDPManager() *CDPManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &CDPManager{
		rootCtx:     ctx,
		rootCancel:  cancel,
		customPaths: make(map[string]string),
		sessions:    make(map[model.HostType]*cdpHostSession),
		autoPaused:  make(map[model.HostType]bool),
		lastErrors:  make(map[model.HostType]string),
		httpClient: &http.Client{
			Timeout: 800 * time.Millisecond,
			// 环回地址探测严格绕过环境变量代理，避免系统代理拦截 127.0.0.1
			Transport: &http.Transport{Proxy: nil},
			// 只探测 DevToolsActivePort 指定的端口，不跟随重定向到其他服务。
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		ownsHUDPort:     ownsHostComposerPort,
		hudScript:       composerHUDJS,
		resolveInstall:  resolveHostInstallation,
		readActivePort:  ReadHostDevToolsActivePort,
		inspectArgv:     InspectHostArgvDebug,
		enableArgvDebug: EnableHostArgvDebug,
	}
}

// ownsHostComposerPort 校验给定本地端口是否确由目标宿主的受信任语言服务或 App 主进程监听。
// Composer 端口由宿主动态分配，不能拿调试端口或任意本地预览端口代替。
func ownsHostComposerPort(ctx context.Context, hostType model.HostType, port int) bool {
	return ownsHostComposerPortWith(ctx, hostType, port, nil, nil)
}

func ownsHostComposerPortWith(
	ctx context.Context,
	hostType model.HostType,
	port int,
	scan func(context.Context) ([]ProcessSnapshot, error),
	findPorts func(context.Context, int) ([]int, error),
) bool {
	if scan == nil {
		scan = NewProcessProbe().ScanProcesses
	}
	if findPorts == nil {
		findPorts = func(ctx context.Context, pid int) ([]int, error) {
			return discoverListeningPorts(ctx, runtime.GOOS, pid, runProbeCommand)
		}
	}
	processes, err := scan(ctx)
	if err != nil {
		return false
	}
	for _, p := range resolveProcessAncestry(processes) {
		if p.executablePath == "" || p.executableUnverified {
			continue
		}
		if !matchesLanguageServerHost(hostType, p) && !(hostType == model.HostTypeApp && trustedAppMain(p)) {
			continue
		}
		if ports, err := findPorts(ctx, p.PID); err == nil && containsPort(ports, port) {
			return true
		}
	}
	return false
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

// SetHUDLanguage 同步注入端 HUD 使用的初始界面语言（en-US / zh-CN）。
func (m *CDPManager) SetHUDLanguage(lang string) {
	norm := model.NormalizeHUDLanguage(lang)
	m.mu.Lock()
	m.hudLang = norm
	m.mu.Unlock()
}

func (m *CDPManager) hudLanguage() string {
	m.mu.RLock()
	lang := m.hudLang
	m.mu.RUnlock()
	if strings.TrimSpace(lang) == "" {
		return "zh-CN"
	}
	return lang
}

func (m *CDPManager) hudInjectionScript() string {
	m.mu.RLock()
	script := m.hudScript
	lang := m.hudLang
	m.mu.RUnlock()
	if strings.TrimSpace(lang) == "" {
		return script
	}
	lit, err := json.Marshal(lang)
	if err != nil {
		return script
	}
	return fmt.Sprintf("window.__studioHudLang=%s;\n%s", lit, script)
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
		matched, injected, detail := sess.injectionStatus()
		status.IsRunning = true
		status.DebugEnabled = true
		status.DebugPort = sess.port
		status.TargetCount = matched
		status.InjectedCount = injected
		status.LastError = detail
		status.IsInjected = injected > 0
		status.State = model.HostCDPStateReady
		if status.IsInjected {
			status.State = model.HostCDPStateInjected
		}
		return status
	}

	if status.IsRunning && readPortFn != nil {
		if portInfo, err := readPortFn(hostType); err == nil && portInfo != nil {
			if m.verifyCDPAlive(ctx, portInfo) {
				status.DebugEnabled = true
				status.DebugPort = portInfo.Port
				// /json/list 只提供候选 URL，不是已确认的 Composer 数量。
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
	ws, err := url.Parse(versionInfo.WebSocketDebuggerURL)
	if err != nil || ws.Scheme != "ws" || ws.User != nil || ws.RawQuery != "" || ws.ForceQuery || ws.Fragment != "" {
		return false
	}
	// 这是 CDP 就绪检查，不是文档授权。仅返回 JSON 或相同路径不足以匹配端点。
	return (ws.Host == req.URL.Host || ws.Host == "localhost:"+req.URL.Port()) && ws.EscapedPath() == info.BrowserPath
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

// StartInjection 建立 CDP 连接并启动目标发现，不等待 Composer 输入框渲染。
// 当 hostType 为空或 "all" 时，自动注入所有当前已运行且开启 CDP 的就绪宿主。
func (m *CDPManager) StartInjection(ctx context.Context, hostType model.HostType) error {
	if ctx == nil {
		ctx = context.Background()
	}

	m.injectionMu.Lock()
	defer m.injectionMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.RLock()
	closed := m.closed
	m.mu.RUnlock()
	if closed {
		return errors.New("CDP 管理器已关闭")
	}

	var readyHosts []model.HostType
	trimmed := strings.TrimSpace(string(hostType))
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		m.mu.Lock()
		clear(m.autoPaused)
		m.mu.Unlock()
		statuses, err := m.ProbeAllHosts(ctx)
		if err != nil {
			return err
		}
		for _, st := range statuses {
			if st.IsRunning && (st.DebugEnabled || st.IsInjected) {
				readyHosts = append(readyHosts, st.HostType)
			}
		}
		if len(readyHosts) == 0 {
			return errors.New("未检测到已运行且开启 CDP 调试端口的宿主")
		}
	} else {
		norm, ok := NormalizeCDPHostType(hostType)
		if !ok {
			return fmt.Errorf("不支持 CDP 的宿主类型: %q", hostType)
		}
		m.mu.Lock()
		delete(m.autoPaused, norm)
		m.mu.Unlock()
		readyHosts = append(readyHosts, norm)
	}

	var errs []error
	for _, ht := range readyHosts {
		if err := m.startSingleInjection(ctx, ht); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", CDPHostDisplayName(ht), err))
			continue
		}
		m.mu.RLock()
		s := m.sessions[ht]
		m.mu.RUnlock()
		if s == nil || !s.isAlive() {
			errs = append(errs, fmt.Errorf("%s: CDP 会话已断开", CDPHostDisplayName(ht)))
			continue
		}
		s.startManualRetry()
		if detail := s.discoveryError.Load(); detail != nil {
			errs = append(errs, errors.New(*detail))
		}
	}
	return errors.Join(append(errs, ctx.Err())...)
}

func (m *CDPManager) startSingleInjection(ctx context.Context, hostType model.HostType) error {
	m.mu.RLock()
	readPortFn := m.readActivePort
	resolveInstall := m.resolveInstall
	existing := m.sessions[hostType]
	m.mu.RUnlock()

	if existing != nil && existing.isAlive() {
		// 幂等刷新：已连上的宿主补充发现新增窗口，并重试先前未完成/失败的目标
		err := existing.discoverAndAttachExisting(ctx)
		if ctx.Err() == nil {
			existing.retryPendingTargets(ctx)
		}
		return err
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

	if resolveInstall == nil {
		resolveInstall = resolveHostInstallation
	}
	// 安装目录仅用于识别打包页面；目录缺失不影响回环 Composer。
	install, _ := resolveInstall(ctx, hostType, m.getCustomPath(hostType))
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
	sess.installRoot = install.Root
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

	log.Printf("[CDP] 已连接 %s，开始发现可验证的 Composer 文档（端口=%d）", CDPHostDisplayName(hostType), portInfo.Port)
	return nil
}

// StopInjection 停止指定宿主（或全部宿主）的 CDP 注入并卸载已注入的 HUD DOM。
func (m *CDPManager) StopInjection(hostType model.HostType) error {
	m.injectionMu.Lock()
	defer m.injectionMu.Unlock()
	trimmed := strings.TrimSpace(string(hostType))
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		m.mu.Lock()
		toStop := make([]*cdpHostSession, 0, len(m.sessions))
		for _, ht := range CDPSupportedHosts {
			m.autoPaused[ht] = true
		}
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
	m.autoPaused[norm] = true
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

// SetAutoInjectionEnabled 只更新自动策略；关闭不卸载已有 HUD，重新开启清除本次运行的手动暂停。
// 返回偏好是否变化，供服务在持久化成功后唤醒后台检查。
func (m *CDPManager) SetAutoInjectionEnabled(enabled bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.autoEnabled == enabled {
		return false
	}
	m.autoEnabled = enabled
	if enabled {
		clear(m.autoPaused)
	} else if m.autoCancel != nil {
		m.autoCancel()
	}
	return true
}

// ReconcileAutoInjection 补齐缺失连接；已有 session 负责 Target 发现，不能每轮重新注入。
// 未运行的已安装 IDE / VS Code 仅预配置 argv.json，不启动或重启宿主。
func (m *CDPManager) ReconcileAutoInjection(ctx context.Context) (bool, error) {
	started, _, err := m.reconcileAutoInjection(ctx, false)
	return started, err
}

// ReconcileAutoInjectionWithStatus 补齐缺失连接并在未超时时复用同轮运行态返回最新状态，避免重复扫描进程。
func (m *CDPManager) ReconcileAutoInjectionWithStatus(ctx context.Context) (bool, []model.HostCDPStatus, error) {
	return m.reconcileAutoInjection(ctx, true)
}

func (m *CDPManager) reconcileAutoInjection(ctx context.Context, withStatus bool) (bool, []model.HostCDPStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	m.injectionMu.Lock()
	defer m.injectionMu.Unlock()
	m.mu.Lock()
	if m.closed || !m.autoEnabled {
		m.mu.Unlock()
		return false, nil, nil
	}
	ctx, cancel := context.WithCancel(ctx)
	m.autoCancel = cancel
	m.mu.Unlock()
	defer func() {
		cancel()
		m.mu.Lock()
		m.autoCancel = nil
		m.mu.Unlock()
	}()

	statuses, err := m.ProbeAllHosts(ctx)
	if err != nil {
		return false, nil, err
	}
	started := false
	var errs []error
	for i, st := range statuses {
		if err := ctx.Err(); err != nil {
			return started, nil, err
		}
		m.mu.RLock()
		paused := m.autoPaused[st.HostType]
		sess := m.sessions[st.HostType]
		m.mu.RUnlock()
		if paused {
			continue
		}
		changed := false
		if sess != nil && sess.isAlive() {
			// 附着失败的 target 尚未注册，需重新发现；attachedTargets 会跳过已附着页面。
			if err := sess.discoverAndAttachExisting(ctx); err != nil {
				errs = append(errs, err)
			}
			sess.retryPendingTargets(ctx)
			changed = true
		} else {
			argvError := false
			if st.IsInstalled && SupportsArgvDebug(st.HostType) && !st.ArgvConfigured {
				if err := m.EnableHostDebug(st.HostType); err != nil {
					m.setHostError(st.HostType, err.Error())
					errs = append(errs, err)
					argvError = true
				} else {
					m.setHostError(st.HostType, "")
				}
				changed = true
			}
			if !st.IsRunning || !st.DebugEnabled {
				if !argvError && st.LastError != "" {
					m.setHostError(st.HostType, "")
					changed = true
				}
				if withStatus && changed {
					statuses[i] = m.probeSingleHost(ctx, st.HostType, st.IsRunning)
				}
				continue
			}
			if err := ctx.Err(); err != nil {
				return started, nil, err
			}
			if err := m.startSingleInjection(ctx, st.HostType); err != nil {
				errs = append(errs, err)
			} else {
				started = true
			}
			changed = true
		}
		if withStatus && changed {
			statuses[i] = m.probeSingleHost(ctx, st.HostType, st.IsRunning)
		}
	}
	if !withStatus {
		return started, nil, errors.Join(errs...)
	}
	return started, statuses, errors.Join(errs...)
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
	if m.autoCancel != nil {
		m.autoCancel()
	}
	m.mu.Unlock()
	m.injectionMu.Lock()
	defer m.injectionMu.Unlock()
	m.mu.Lock()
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
