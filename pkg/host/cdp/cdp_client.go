package cdp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// BridgeHandler 处理来自宿主页面 window.__studioBridge(payloadJSON) 的请求并返回响应 JSON。
type BridgeHandler func(ctx context.Context, hostType model.HostType, targetID string, payloadJSON string) (string, error)

// CDPManager 管理三大桌面宿主的 Browser-Level CDP 探测、目标穿透与 Composer HUD 热注入。
type CDPManager struct {
	argv          host.ArgvEditor
	injectionMu   sync.Mutex // 串行自动检查、手动启停，避免停用后被在途注入覆盖。
	autoEnabled   bool
	autoPaused    map[model.HostType]bool
	autoCancel    context.CancelFunc
	mu            sync.RWMutex
	rootCtx       context.Context
	rootCancel    context.CancelFunc
	closed        bool
	hostManager   *host.HostManager
	customPaths   map[string]string
	bridgeHandler BridgeHandler
	sessions      map[model.HostType]*cdpHostSession
	lastErrors    map[model.HostType]string
	httpClient    *http.Client
	hudScript     string
	hudLang       string
	hudFeatures   host.ComposerHUDFeatures

	// 可测试依赖钩子，生产环境使用默认跨平台实现
	ownsHUDPort     func(context.Context, model.HostType, int) bool
	probeRunning    func(ctx context.Context) (map[model.HostType]bool, error)
	resolveInstall  func(ctx context.Context, hostType model.HostType, custom string) (host.HostInstallation, error)
	readActivePort  func(hostType model.HostType) (*host.DevToolsActivePortInfo, error)
	inspectArgv     func(hostType model.HostType) (host.ArgvDebugStatus, error)
	enableArgvDebug func(hostType model.HostType) (bool, string, error)
}

// NewCDPManager 创建一个新的 Browser-Level CDP 管理器实例（由调用方注入嵌入的 HUD 脚本内容）。
func NewCDPManager(hudScript ...string) *CDPManager {
	script := host.ComposerHUDJS
	if len(hudScript) > 0 && hudScript[0] != "" {
		script = hudScript[0]
	}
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
		ownsHUDPort:    new(composerPortOwners).ownsHostComposerPort,
		hudScript:      script,
		hudFeatures:    host.AllComposerHUDFeatures(),
		resolveInstall: host.ResolveHostInstallation,
		readActivePort: host.ReadHostDevToolsActivePort,
		inspectArgv:    host.InspectHostArgvDebug,
	}
}

// SetBridgeHandler 注册页面 __studioBridge 调用的后端处理器。
func (m *CDPManager) SetBridgeHandler(handler BridgeHandler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bridgeHandler = handler
}

// SetHostManager 注入宿主管理器以共享自定义路径与进程扫描配置。
func (m *CDPManager) SetHostManager(hm *host.HostManager) {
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

// SetHUDLanguage 同步注入端 HUD 使用的界面语言，并向所有已注入宿主实时补发目标语种词典包。
func (m *CDPManager) SetHUDLanguage(lang string) {
	norm := model.NormalizeStudioLanguage(lang)
	m.mu.Lock()
	changed := m.hudLang != norm
	m.hudLang = norm
	closed := m.closed
	var sessions []*cdpHostSession
	if changed && !closed && len(m.sessions) > 0 {
		sessions = make([]*cdpHostSession, 0, len(m.sessions))
		for _, s := range m.sessions {
			if s != nil && s.isAlive() {
				sessions = append(sessions, s)
			}
		}
	}
	m.mu.Unlock()
	if len(sessions) > 0 {
		if localeJS := host.ComposerHUDLocaleBootstrapJS(norm); localeJS != "" {
			for _, s := range sessions {
				s.broadcastEval(localeJS)
			}
		}
	}
}

// SyncHUDConfig 从应用配置同步 HUD 可选模块开关，热开启缺失模块时自动安全重注对应宿主。
func (m *CDPManager) SyncHUDConfig(cfg *model.AppConfig) {
	m.SetHUDFeatures(host.ComposerHUDFeaturesFromConfig(cfg))
}

// SetHUDFeatures 更新按需拼装的 HUD 可选模块开关；当已注入窗口需要新增原本未加载的模块时自动触发安全热重注。
func (m *CDPManager) SetHUDFeatures(features host.ComposerHUDFeatures) {
	m.mu.Lock()
	changed := m.hudFeatures != features
	m.hudFeatures = features
	closed := m.closed
	var sessions []*cdpHostSession
	if changed && !closed && len(m.sessions) > 0 {
		sessions = make([]*cdpHostSession, 0, len(m.sessions))
		for _, s := range m.sessions {
			if s != nil && s.isAlive() {
				sessions = append(sessions, s)
			}
		}
	}
	m.mu.Unlock()
	for _, s := range sessions {
		s.ensureFeaturesLoaded(host.ComposerHUDFeaturesForHost(s.hostType, features))
	}
}

func (m *CDPManager) hudInjectionScript() string {
	script, _ := m.hudInjectionScriptForHost(model.HostTypeApp)
	return script
}

func (m *CDPManager) hudInjectionScriptForHost(hostType model.HostType) (string, host.ComposerHUDFeatures) {
	m.mu.RLock()
	script := m.hudScript
	lang := m.hudLang
	features := host.ComposerHUDFeaturesForHost(hostType, m.hudFeatures)
	m.mu.RUnlock()
	if script == host.ComposerHUDJS {
		return host.ComposerHUDJSForTarget(lang, features), features
	}
	if strings.TrimSpace(lang) == "" {
		return script, features
	}
	lit, err := json.Marshal(lang)
	if err != nil {
		return script, features
	}
	return fmt.Sprintf("window.__studioHudLang=%s;\n%s", lit, script), features
}

func (m *CDPManager) getCustomPath(hostType model.HostType) string {
	m.mu.RLock()
	hm := m.hostManager
	paths := m.customPaths
	m.mu.RUnlock()

	if hm != nil {
		if p := hm.CustomPath(string(hostType)); p != "" {
			return p
		}
		if hostType == model.HostTypeExtension {
			if p := hm.CustomPath(string(model.HostTypeVSCode)); p != "" {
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

// EnableHostDebug 为指定宿主写入 argv.json 中的 "remote-debugging-port": "0"。
func (m *CDPManager) EnableHostDebug(hostType model.HostType) error {
	norm, ok := host.NormalizeCDPHostType(hostType)
	if !ok {
		return fmt.Errorf("不支持 CDP 的宿主类型: %q", hostType)
	}
	m.mu.RLock()
	enableFn := m.enableArgvDebug
	m.mu.RUnlock()
	if enableFn == nil {
		enableFn = m.argv.EnableHostDebug
	}
	changed, backupPath, err := enableFn(norm)
	if err != nil {
		return err
	}
	if changed {
		log.Printf("[CDP] 已为 %s 写入调试配置（备份=%s）", host.CDPHostDisplayName(norm), backupPath)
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
		norm, ok := host.NormalizeCDPHostType(hostType)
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
			errs = append(errs, fmt.Errorf("%s: %w", host.CDPHostDisplayName(ht), err))
			continue
		}
		m.mu.RLock()
		s := m.sessions[ht]
		m.mu.RUnlock()
		if s == nil || !s.isAlive() {
			errs = append(errs, fmt.Errorf("%s: CDP 会话已断开", host.CDPHostDisplayName(ht)))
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
		readPortFn = host.ReadHostDevToolsActivePort
	}
	portInfo, err := readPortFn(hostType)
	if err != nil {
		msg := fmt.Sprintf("未能读取 %s 的 DevToolsActivePort（请确认宿主已运行并启用调试端口）: %v", host.CDPHostDisplayName(hostType), err)
		m.setHostError(hostType, msg)
		return errors.New(msg)
	}

	if resolveInstall == nil {
		resolveInstall = host.ResolveHostInstallation
	}
	// 先校验 /json/version 匹配 DevToolsActivePort 的 BrowserPath，避免直接将 UUID 发往未知监听者。
	if !m.verifyCDPAlive(ctx, portInfo) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := fmt.Sprintf("%s CDP 调试端口校验未通过（端口 %d）", host.CDPHostDisplayName(hostType), portInfo.Port)
		m.setHostError(hostType, msg)
		return errors.New(msg)
	}
	// 安装目录仅用于识别打包页面；目录缺失不影响回环 Composer。
	install, _ := resolveInstall(ctx, hostType, m.getCustomPath(hostType))
	wsConn, err := dialCDPWebSocket(ctx, portInfo.WebSocketURL)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := fmt.Sprintf("连接 %s CDP 服务失败（端口 %d）: %v", host.CDPHostDisplayName(hostType), portInfo.Port, err)
		m.setHostError(hostType, msg)
		return errors.New(msg)
	}
	if ctx.Err() != nil {
		_ = wsConn.Close()
		return ctx.Err()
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
		if ctx.Err() == nil {
			m.setHostError(hostType, err.Error())
		}
		m.removeSessionIfSame(hostType, sess)
		sess.stop(false)
		return err
	}

	log.Printf("[CDP] 已连接 %s，开始发现可验证的 Composer 文档（端口=%d）", host.CDPHostDisplayName(hostType), portInfo.Port)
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
		for _, ht := range host.CDPSupportedHosts() {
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

	norm, ok := host.NormalizeCDPHostType(hostType)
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
		log.Printf("[CDP] 已停止 %s 的 HUD 注入会话", host.CDPHostDisplayName(norm))
	}
	return nil
}

// HasActiveTargets 判断当前是否存在至少一个活跃且已完成 HUD 注入的宿主 Target。
func (m *CDPManager) HasActiveTargets() bool {
	if m == nil {
		return false
	}
	m.mu.RLock()
	if m.closed || len(m.sessions) == 0 {
		m.mu.RUnlock()
		return false
	}
	sessions := make([]*cdpHostSession, 0, len(m.sessions))
	for _, s := range m.sessions {
		if s != nil && s.isAlive() {
			sessions = append(sessions, s)
		}
	}
	m.mu.RUnlock()

	for _, s := range sessions {
		if s.hasActiveInjectedTargets() {
			return true
		}
	}
	return false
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
