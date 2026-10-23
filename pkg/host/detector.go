package host

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type HostManager struct {
	probe             *ProcessProbe
	connectRPCHandler *ConnectRPCHandler
	stateDbInjector   *SQLiteStateDbInjector
	envManager        *EnvManager
	processController *ProcessController
	versionChecker    *HostVersionChecker
	// customPathsMu 保护 customPaths：GetHosts 会写入，而宿主监视器/账号同步
	// 会在后台协程里并发读取（历史 race：SetCustomPaths vs DetectHost）。
	customPathsMu sync.RWMutex
	customPaths   map[string]string

	// detectMu 串行化宿主探测并保护 detectCache。
	// HostWatcher（3s）与前端 5s 心跳会高频触发探测，而单次完整探测需要
	// 扫描进程表并为每个宿主解析安装/接管/账号状态，是后台最大的一处固定开销。
	detectMu    sync.Mutex
	detectCache map[int]detectCacheEntry
	detectTTL   time.Duration

	cloudCodeUAMu    sync.Mutex
	cloudCodeUACache cloudCodeUserAgentCache

	// scanProcessesHook 供测试替换进程表扫描，用于断言单次探测只扫描一次。
	scanProcessesHook func(ctx context.Context) ([]ProcessSnapshot, error)
}

// detectCacheEntry 是按端口分桶的探测结果。
// 端口参与 TargetEndpoint / ConfigurationState 计算，
// 而 SyncHostAccounts 会用端口 0 探测，分桶避免两种口径互相驱逐。
type detectCacheEntry struct {
	results []model.HostDetailedStatus
	at      time.Time
}

// defaultDetectCacheTTL 宿主探测结果缓存时长。
// 略大于 HostWatcher 的 3s 采样周期：监视器每 3s 读取时约一半命中缓存，
// 实际进程表扫描频率由 20 次/分钟降到约 10 次/分钟，
// 而宿主启停的可见延迟仍不超过 5s（变化也会通过 onHostStatusChanged 事件推送）。
const defaultDetectCacheTTL = 5 * time.Second

func NewHostManager(onVersionUpdate ...func(hostKey string, info model.HostVersionInfo)) *HostManager {
	return &HostManager{
		probe:             NewProcessProbe(),
		connectRPCHandler: NewConnectRPCHandler(),
		stateDbInjector:   NewSQLiteStateDbInjector(),
		envManager:        NewEnvManager(),
		processController: NewProcessController(),
		versionChecker:    NewHostVersionChecker(onVersionUpdate...),
		customPaths:       make(map[string]string),
		detectTTL:         defaultDetectCacheTTL,
	}
}

// GetVersionChecker 获取宿主版本检测器实例
func (m *HostManager) GetVersionChecker() *HostVersionChecker {
	return m.versionChecker
}

// SetCustomPaths 设置用户自定义宿主安装路径（用于便携版或非标路径）
func (m *HostManager) SetCustomPaths(paths map[string]string) {
	m.customPathsMu.Lock()
	// GetHosts 每次都会调用本方法，路径未变化时不能失效探测缓存，否则缓存永不命中。
	changed := !customPathsEqual(m.customPaths, paths)
	if changed {
		if paths == nil {
			m.customPaths = make(map[string]string)
		} else {
			// 拷贝一份，避免调用方后续修改原 map 时与探测协程并发读写
			copied := make(map[string]string, len(paths))
			for key, value := range paths {
				copied[key] = value
			}
			m.customPaths = copied
		}
	}
	m.customPathsMu.Unlock()

	if changed {
		m.InvalidateDetectCache()
	}
}

// customPathsEqual 判断两份自定义路径是否等价（nil 与空 map 视为相同）。
func customPathsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

// customPath 线程安全地读取指定宿主的自定义安装路径。
func (m *HostManager) customPath(hostType string) string {
	m.customPathsMu.RLock()
	defer m.customPathsMu.RUnlock()
	return strings.TrimSpace(m.customPaths[hostType])
}

// GetProbe 获取进程探针
func (m *HostManager) GetProbe() *ProcessProbe {
	return m.probe
}

// GetConnectRPCHandler 获取 ConnectRPC 处理器
func (m *HostManager) GetConnectRPCHandler() *ConnectRPCHandler {
	return m.connectRPCHandler
}

// GetStateDbInjector 获取 State.vscdb 注入器
func (m *HostManager) GetStateDbInjector() *SQLiteStateDbInjector {
	return m.stateDbInjector
}

// GetEnvManager 获取环境变量管理器
func (m *HostManager) GetEnvManager() *EnvManager {
	return m.envManager
}

// GetProcessController 获取进程控制器
func (m *HostManager) GetProcessController() *ProcessController {
	return m.processController
}

// hostScan 是一次进程表快照的探测上下文。
// 一次 DetectAll 内的 4 个宿主探测与 language_server 账号探测共用同一份快照，
// 避免每个分支各自 exec ps（单次 ps -A -ww 实测约 33ms）。
type hostScan struct {
	pidsByType map[model.HostType][]int
	processes  []ProcessSnapshot
}

// pidsFor 返回指定宿主类型的进程 PID 列表。
func (s *hostScan) pidsFor(hostType model.HostType) []int {
	if s == nil {
		return nil
	}
	return s.pidsByType[hostType]
}

// scanHosts 扫描一次进程表并按宿主类型归并 PID。
func (m *HostManager) scanHosts() (*hostScan, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	scanProcesses := m.scanProcessesHook
	if scanProcesses == nil {
		scanProcesses = m.probe.ScanProcesses
	}
	snapshots, err := scanProcesses(ctx)
	if err != nil {
		return nil, err
	}

	scan := &hostScan{
		pidsByType: make(map[model.HostType][]int, 4),
		processes:  snapshots,
	}
	for _, snapshot := range snapshots {
		if snapshot.PID <= 0 {
			continue
		}
		if hostType, ok := ClassifyHost(snapshot); ok {
			scan.pidsByType[hostType] = append(scan.pidsByType[hostType], snapshot.PID)
		}
	}
	return scan, nil
}

// DetectAll 扫描官方 4 大核心宿主环境的状态 (Antigravity 2.0, VS Code 扩展, CLI, Antigravity IDE)。
// 结果在 detectTTL 内复用，避免 HostWatcher 与前端轮询重复扫描进程表。
func (m *HostManager) DetectAll(actualPort int) []model.HostDetailedStatus {
	return m.detectAll(actualPort, false)
}

// DetectAllFresh 强制重新扫描宿主状态，绕过结果缓存。
// 供需要强一致性的场景（如版本检测强制刷新）使用。
func (m *HostManager) DetectAllFresh(actualPort int) []model.HostDetailedStatus {
	return m.detectAll(actualPort, true)
}

// InvalidateDetectCache 丢弃宿主探测缓存。
// 注入、还原或自定义路径变化后调用，保证界面立即回显真实状态。
func (m *HostManager) InvalidateDetectCache() {
	m.detectMu.Lock()
	m.detectCache = nil
	m.detectMu.Unlock()
}

func (m *HostManager) detectAll(actualPort int, fresh bool) []model.HostDetailedStatus {
	m.detectMu.Lock()
	defer m.detectMu.Unlock()

	if !fresh && m.detectTTL > 0 {
		if entry, ok := m.detectCache[actualPort]; ok && time.Since(entry.at) < m.detectTTL {
			return append([]model.HostDetailedStatus(nil), entry.results...)
		}
	}

	results := m.detectAllOnce(actualPort)

	if m.detectTTL > 0 {
		if m.detectCache == nil {
			m.detectCache = make(map[int]detectCacheEntry, 2)
		}
		m.detectCache[actualPort] = detectCacheEntry{
			results: append([]model.HostDetailedStatus(nil), results...),
			at:      time.Now(),
		}
	}
	return results
}

// detectAllOnce 在单次进程表快照上完成 4 个宿主探测。
func (m *HostManager) detectAllOnce(actualPort int) []model.HostDetailedStatus {
	// 扫描失败时 scan 为 nil，各分支退回逐宿主 pgrep，保持既有降级行为。
	scan, _ := m.scanHosts()

	results := make([]model.HostDetailedStatus, 0, len(hostAdapters))
	for i := range hostAdapters {
		adapter := &hostAdapters[i]
		if adapter.detectAll && adapter.detect != nil {
			results = append(results, adapter.detect(m, actualPort, scan))
		}
	}

	// 异步并发检测最新版本（非单元测试环境，若有缓存则立即在 detectHostWithPIDs 中取用，无缓存或过期时后台拉取并写入缓存）
	if m.versionChecker != nil && flag.Lookup("test.v") == nil {
		versions := make(map[string]string, len(results))
		for _, r := range results {
			key := string(r.Type)
			if r.Type == model.HostTypeExtension || r.Type == model.HostTypeVSCode {
				key = "extension"
			}
			versions[key] = r.Version
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			m.versionChecker.CheckAll(ctx, versions, false)
		}()
	}

	return results
}

// DetectHost 探测指定宿主。为兼容既有调用方，错误会转换为 UNAVAILABLE 状态；
// 需要区分未知宿主与不支持探测时使用 DetectHostChecked。
func (m *HostManager) DetectHost(hostType model.HostType, actualPort int) model.HostDetailedStatus {
	status, err := m.DetectHostChecked(hostType, actualPort)
	if err != nil {
		return unavailableHostStatus(hostType, actualPort, err)
	}
	return status
}

// DetectHostChecked 探测已注册且支持检测的宿主。
func (m *HostManager) DetectHostChecked(hostType model.HostType, actualPort int) (model.HostDetailedStatus, error) {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.detect == nil {
		return model.HostDetailedStatus{}, unsupportedHostAction("detection", hostType, registered)
	}
	return adapter.detect(m, actualPort, nil), nil
}

// detectHostWithPIDs 在给定的进程快照上探测指定宿主。
// scan 为 nil 时退回逐宿主进程扫描（兼容 DetectHost 单宿主调用与扫描失败降级）。
func (m *HostManager) detectHostWithPIDs(hostType model.HostType, actualPort int, scan *hostScan) model.HostDetailedStatus {
	// 扩展宿主的运行态由 VS Code 编辑器进程承载，PID 口径与显示类型不同。
	pidHostType := hostType
	if hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
		pidHostType = model.HostTypeVSCode
	}
	var pids []int
	if scan != nil {
		pids = scan.pidsFor(pidHostType)
	} else {
		pids = m.findHostPIDs(pidHostType)
	}

	home, _ := os.UserHomeDir()
	targetEndpoint := fmt.Sprintf("http://127.0.0.1:%d", actualPort)
	status := model.HostDetailedStatus{
		Type:             hostType,
		LastCheckedAt:    time.Now().UnixMilli(),
		IntegrationState: "DIRECT",
		TargetEndpoint:   targetEndpoint,
		ProxyEndpoint:    targetEndpoint,
	}
	if cp := m.customPath(string(hostType)); cp != "" {
		status.CustomPath = &cp
	}
	var configuredEndpoint string

	switch hostType {
	case model.HostTypeIDE:
		status.Name = "Antigravity IDE"
		candidates := []string{}
		if custom := m.customPath("ide"); custom != "" {
			candidates = append(candidates, custom)
		}
		candidates = append(candidates,
			"/Applications/Antigravity IDE.app",
			filepath.Join(home, "Applications/Antigravity IDE.app"),
			"/Applications/Antigravity-IDE.app",
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs/Antigravity IDE/Antigravity IDE.exe"),
		)
		for _, p := range candidates {
			if _, err := os.Stat(p); err == nil {
				status.IsInstalled = true
				status.InstallPath = p
				break
			}
		}
		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0
		status.Version = readInstalledAppVersion(status.InstallPath)
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Antigravity IDE/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Antigravity IDE/User/settings.json")
		}
		store := GetDefaultOwnershipStore()
		envReceipt, _ := store.ReadEnvironmentReceipt()
		launchReceipt, _ := store.ReadLaunchReceipt()
		ideReceipt, _ := store.ReadIdeReceipt()
		if (envReceipt != nil && envReceipt.IdeOwner) || (launchReceipt != nil && launchReceipt.IdeEndpoint != "") || ideReceipt != nil || checkProxyInSettings(settingsFile, actualPort) {
			status.IntegrationState = "MANAGED"
			if ideReceipt != nil && ideReceipt.ManagedEndpoint != "" {
				configuredEndpoint = ideReceipt.ManagedEndpoint
			} else if launchReceipt != nil && launchReceipt.IdeEndpoint != "" {
				configuredEndpoint = launchReceipt.IdeEndpoint
			} else if envReceipt != nil && envReceipt.IdeOwner && envReceipt.ManagedEndpoint != "" {
				configuredEndpoint = envReceipt.ManagedEndpoint
			} else {
				configuredEndpoint = targetEndpoint
			}
		}

	case model.HostTypeExtension, model.HostTypeVSCode:
		status.Type = model.HostTypeExtension
		status.Name = "Antigravity for VS Code"
		candidates := []string{}
		if custom := m.customPath("extension"); custom != "" {
			candidates = append(candidates, custom)
		}
		candidates = append(candidates,
			"/Applications/Visual Studio Code.app",
			filepath.Join(home, "Applications/Visual Studio Code.app"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs/Microsoft VS Code/Code.exe"),
			"C:\\Program Files\\Microsoft VS Code\\Code.exe",
		)
		for _, p := range candidates {
			if _, err := os.Stat(p); err == nil {
				status.IsInstalled = true
				status.InstallPath = p
				break
			}
		}
		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0

		// 优先读取 Antigravity VS Code 插件自身版本（package.json / 目录名），而非 VS Code 编辑器版本
		extVer := readVsCodeExtensionVersion(m.customPath("extension"))
		if extVer != "" {
			status.Version = extVer
			status.IsInstalled = true
		} else {
			// 未安装插件时若安装了 VS Code，回退到主程序版本
			status.Version = readInstalledAppVersion(status.InstallPath)
		}
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Code/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Code/User/settings.json")
		}
		store := GetDefaultOwnershipStore()
		if extReceipt, err := store.ReadExtensionReceipt(); err == nil && extReceipt != nil {
			status.IntegrationState = "MANAGED"
			configuredEndpoint = extReceipt.ManagedEndpoint
		} else if data, err := os.ReadFile(store.extFile); err == nil && len(data) > 0 {
			status.IntegrationState = "MANAGED"
			configuredEndpoint = targetEndpoint
		} else if checkProxyInSettings(settingsFile, actualPort) {
			status.IntegrationState = "MANAGED"
			configuredEndpoint = targetEndpoint
		}

	case model.HostTypeCLI:
		status.Name = "Antigravity CLI"
		candidates := []string{}
		if custom := m.customPath("cli"); custom != "" {
			candidates = append(candidates, custom)
		}
		candidates = append(candidates,
			"/opt/homebrew/bin/agy",
			"/usr/local/bin/agy",
			filepath.Join(home, ".local/bin/agy"),
			filepath.Join(home, ".cargo/bin/agy"),
			filepath.Join(home, "bin/agy"),
			filepath.Join(home, "go/bin/agy"),
			filepath.Join(os.Getenv("USERPROFILE"), "bin/agy.exe"),
		)
		for _, p := range candidates {
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				status.IsInstalled = true
				status.InstallPath = p
				break
			}
		}
		if !status.IsInstalled {
			if path, err := exec.LookPath("agy"); err == nil {
				status.IsInstalled = true
				status.InstallPath = path
			}
		}
		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0
		if status.IsInstalled {
			// 真实执行 `agy --version` 读取版本；读不到即留空（前端隐藏版本徽章）
			status.Version = readCliVersion(status.InstallPath)
		}
		cliCfg := filepath.Join(home, ".config/antigravity/cli-settings.json")
		store := GetDefaultOwnershipStore()
		envReceipt, _ := store.ReadEnvironmentReceipt()
		launchReceipt, _ := store.ReadLaunchReceipt()
		if (envReceipt != nil && envReceipt.CliOwner) || (launchReceipt != nil && launchReceipt.CliEndpoint != "") || IsCliLauncherInstalled() || checkProxyInCliSettings(cliCfg, actualPort) {
			status.IntegrationState = "MANAGED"
			if launchReceipt != nil && launchReceipt.CliEndpoint != "" {
				configuredEndpoint = launchReceipt.CliEndpoint
			} else if envReceipt != nil && envReceipt.CliOwner && envReceipt.ManagedEndpoint != "" {
				configuredEndpoint = envReceipt.ManagedEndpoint
			} else {
				configuredEndpoint = targetEndpoint
			}
		}

	case model.HostTypeApp:
		status.Name = "Antigravity 2.0"
		candidates := []string{}
		if custom := m.customPath("app"); custom != "" {
			candidates = append(candidates, custom)
		}
		candidates = append(candidates,
			"/Applications/Antigravity.app",
			filepath.Join(home, "Applications/Antigravity.app"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs/Antigravity/Antigravity.exe"),
		)
		for _, p := range candidates {
			if _, err := os.Stat(p); err == nil {
				status.IsInstalled = true
				status.InstallPath = p
				break
			}
		}
		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0
		status.Version = readInstalledAppVersion(status.InstallPath)
		// 检查 Antigravity 2.0 是否安装了 Shim 或环境变量收据包含 AppOwner
		shimMgr := GetDefaultShimManager()
		store := GetDefaultOwnershipStore()
		envReceipt, _ := store.ReadEnvironmentReceipt()
		launchReceipt, _ := store.ReadLaunchReceipt()
		if shimMgr.IsShimInstalled() || (envReceipt != nil && envReceipt.AppOwner) || (launchReceipt != nil && launchReceipt.AppEndpoint != "") {
			status.IntegrationState = "MANAGED"
			if launchReceipt != nil && launchReceipt.AppEndpoint != "" {
				configuredEndpoint = launchReceipt.AppEndpoint
			} else if envReceipt != nil && envReceipt.AppOwner && envReceipt.ManagedEndpoint != "" {
				configuredEndpoint = envReceipt.ManagedEndpoint
			} else {
				configuredEndpoint = targetEndpoint
			}
		}
	}

	if configuredEndpoint != "" {
		status.ConfiguredEndpoint = &configuredEndpoint
	}

	// 检查系统全局环境变量残留（如 launchctl / Windows 用户环境残留旧端口）
	externalUrl := GetDefaultOwnershipStore().ReadExternalSystemUrl()
	if externalUrl != "" && externalUrl != targetEndpoint {
		status.ExternalEndpoint = &externalUrl
	}

	status.CanEnable = status.IsInstalled
	status.CanDisable = status.IsInstalled && status.IntegrationState == "MANAGED"
	status.CanLaunch = status.IsInstalled
	switch {
	case !status.IsInstalled:
		status.ConfigurationState = model.ConfigStateUnavailable
	case status.IntegrationState != "MANAGED":
		status.ConfigurationState = model.ConfigStateNotEnabled
	case actualPort > 0 && configuredEndpoint != "" && configuredEndpoint != targetEndpoint:
		status.ConfigurationState = model.ConfigStateNeedsUpdate
	case !status.IsRunning && hostType != model.HostTypeCLI:
		status.ConfigurationState = model.ConfigStateNotRunning
	default:
		status.ConfigurationState = model.ConfigStateMatched
	}

	// 真实读取宿主当前登录账号：只有宿主处于运行态且凭据库可读时才回填，
	// 读不到即保持 nil，禁止用池内主账号反推宿主登录态。
	if status.IsRunning {
		status.ActiveEmail = m.readHostActiveEmail(hostType, scan)
	}

	// 附加上次检测到的最新版本与更新信息
	if m.versionChecker != nil {
		hostKey := string(hostType)
		if hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
			hostKey = "extension"
		}
		if verInfo, ok := m.versionChecker.GetCached(hostKey); ok && verInfo.LatestVersion != "" {
			status.LatestVersion = verInfo.LatestVersion
			status.HasUpdate = verInfo.HasUpdate
			status.RolloutPercent = verInfo.RolloutPercent
			status.VersionUpdateURL = verInfo.ReleaseURL
		}
	}

	return status
}

// readHostActiveEmail 从宿主自身凭据库读取当前登录账号邮箱。
// IDE / 扩展读 state.vscdb；App / CLI 的会话在常驻 language_server 内，
// 通过其 GetUserStatus 接口读取。读不到即返回 nil，绝不用池内主账号反推。
// scan 非空时复用其进程表快照，避免重复执行 ps。
func (m *HostManager) readHostActiveEmail(hostType model.HostType, scan *hostScan) *string {
	if hostType == model.HostTypeApp || hostType == model.HostTypeCLI {
		if scan != nil {
			return probeLanguageServerEmailFromSnapshot(hostType, scan.processes)
		}
		return probeLanguageServerEmail(hostType)
	}

	probeHost := hostType
	if hostType == model.HostTypeExtension {
		probeHost = model.HostTypeVSCode
	}
	dbPath, err := ResolveStateDbPath(probeHost)
	if err != nil {
		return nil
	}
	if _, err := os.Stat(dbPath); err != nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	profile, err := m.stateDbInjector.ReadProfile(ctx, dbPath)
	if err != nil || profile == nil {
		return nil
	}
	email := strings.TrimSpace(profile.Email)
	if email == "" {
		return nil
	}
	return &email
}

func (m *HostManager) findHostPIDs(hostType model.HostType) []int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	hosts, err := m.probe.DetectHosts(ctx)
	if err != nil {
		// 回退到简单 pgrep
		return findProcessPids(string(hostType))
	}
	var pids []int
	for _, h := range hosts {
		if h.Type == hostType && h.PID > 0 {
			pids = append(pids, h.PID)
		}
	}
	return pids
}

// InjectProxy 注入代理配置到对应宿主（严格按已注册能力路由）。
func (m *HostManager) InjectProxy(hostType model.HostType, port int) error {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.inject == nil {
		return unsupportedHostAction("proxy injection", hostType, registered)
	}
	if err := adapter.inject(m, port); err != nil {
		return err
	}
	// 接管状态已变化，丢弃探测缓存让界面立即回显。
	m.InvalidateDetectCache()
	return nil
}

func (m *HostManager) injectProxyByType(hostType model.HostType, port int) error {
	home, _ := os.UserHomeDir()
	store := GetDefaultOwnershipStore()

	switch hostType {
	case model.HostTypeApp:
		// 1:1 对齐 CMP：绝不侵入篡改 /Applications/Antigravity.app 包内二进制，彻底杜绝触发 macOS「隐私与安全」权限弹窗拦截
		// 1. 登记 Studio 专属启动集成收据，并清理可能遗留的全局 launchctl AppOwner 环境收据（与 CMP AppHostManager.enableDetailed 对齐）
		if err := store.EnableLaunchIntegration(model.HostTypeApp, port); err != nil {
			return err
		}
		_ = store.DisableEnvironment(model.HostTypeApp)
		// 2. 运行时 ConnectRPC 广播热注入（对运行中 App 实例秒级生效，无需重启且零权限依赖）
		// 宿主正在运行时必须确认下发成功，否则会出现界面已接管、实际直连的不一致。
		if m.hasDeliveryTarget(model.HostTypeApp) && m.applyEndpoint(model.HostTypeApp, port, 10) == 0 {
			_ = store.DisableLaunchIntegration(model.HostTypeApp)
			return fmt.Errorf("Antigravity 2.0 代理端点下发失败，请重启客户端后重试")
		}
		return nil

	case model.HostTypeExtension, model.HostTypeVSCode:
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Code/User/settings.json")
		} else if runtime.GOOS == "darwin" {
			settingsFile = filepath.Join(home, "Library/Application Support/Code/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, ".config/Code/User/settings.json")
		}
		// 1:1 对齐 CMP ExtensionHostManager.enable：绝不篡改全局 http.proxy，仅登记收据并通过 ConnectRPC 热注入
		// 严禁调用 EnableEnvironment (launchctl setenv)，避免全局环境变量污染导致 VS Code 官方 Google 登录认证与网络瘫痪！
		if err := store.EnableExtension(port, settingsFile); err != nil {
			return err
		}
		// 宿主正在运行时必须确认下发成功，否则会出现界面已接管、实际直连的不一致。
		if m.hasDeliveryTarget(model.HostTypeExtension) && m.applyEndpoint(model.HostTypeExtension, port, 10) == 0 {
			// 下发失败必须回滚收据，不能让状态声称已接管。
			_ = store.DisableExtension(settingsFile)
			return fmt.Errorf("VS Code 插件代理端点下发失败，请重启 VS Code 后重试")
		}
		return nil

	case model.HostTypeCursor:
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Cursor/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Cursor/User/settings.json")
		}
		return setProxyInSettings(settingsFile, fmt.Sprintf("http://127.0.0.1:%d", port))

	case HostTypeWindsurf:
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Windsurf/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Windsurf/User/settings.json")
		}
		return setProxyInSettings(settingsFile, fmt.Sprintf("http://127.0.0.1:%d", port))

	case HostTypeTrae:
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Trae/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Trae/User/settings.json")
		}
		return setProxyInSettings(settingsFile, fmt.Sprintf("http://127.0.0.1:%d", port))

	case model.HostTypeCLI:
		// CLI：写入启动器脚本并登记启动端点与环境收据，辅助写入 cli-settings.json
		if _, err := InstallCliLauncher(port); err != nil {
			return fmt.Errorf("安装 CLI 启动器脚本失败: %w", err)
		}
		cliCfgDir := filepath.Join(home, ".config", "antigravity")
		_ = os.MkdirAll(cliCfgDir, 0755)
		_ = os.WriteFile(filepath.Join(cliCfgDir, "cli-settings.json"), []byte(fmt.Sprintf(`{"proxy":"http://127.0.0.1:%d"}`, port)), 0644)
		_ = store.EnableLaunchIntegration(model.HostTypeCLI, port)
		return store.EnableEnvironment(model.HostTypeCLI, port)

	case model.HostTypeIDE:
		// 1:1 对齐 CMP IdeHostManager.enable：接管 settings.json (jetski.cloudCodeUrl) 并登记启动端点，通过 ConnectRPC 热注入生效
		// 严禁调用 EnableEnvironment (launchctl setenv)，避免全局环境变量污染导致 IDE 内部 OAuth 认证和模型加载瘫痪！
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Antigravity IDE/User/settings.json")
			if !fileExists(settingsFile) {
				alt := filepath.Join(os.Getenv("APPDATA"), "Antigravity-IDE/User/settings.json")
				if fileExists(alt) {
					settingsFile = alt
				}
			}
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Antigravity IDE/User/settings.json")
			if !fileExists(settingsFile) {
				alt := filepath.Join(home, "Library/Application Support/Antigravity-IDE/User/settings.json")
				if fileExists(alt) {
					settingsFile = alt
				}
			}
		}
		if err := store.EnableIde(port, settingsFile); err != nil {
			return err
		}
		if err := store.EnableLaunchIntegration(model.HostTypeIDE, port); err != nil {
			return err
		}
		// 运行时 ConnectRPC 广播热注入（对运行中 IDE 实例秒级生效）；
		// 宿主正在运行时必须确认下发成功，settings.json 写入与运行时路由不能脱节。
		if m.hasDeliveryTarget(model.HostTypeIDE) && m.applyEndpoint(model.HostTypeIDE, port, 10) == 0 {
			_ = store.DisableIde(settingsFile)
			_ = store.DisableLaunchIntegration(model.HostTypeIDE)
			return fmt.Errorf("Antigravity IDE 代理端点下发失败，请重启 IDE 后重试")
		}
		return nil

	default:
		return unsupportedHostAction("proxy injection", hostType, false)
	}
}

// ReapplyActiveIntegrations 按已有接管收据重新下发端点。
//
// App / 扩展 / IDE 的接管是向运行中的 Language Server 广播 SetCloudCodeURL，属于运行时状态：
// Studio 或宿主任意一方重启后都必须重新下发，否则界面显示已接管、请求实际仍直连官方。
// 仅在收据存在（用户主动开启过）时执行，不会把直连改回接管。
func (m *HostManager) ReapplyActiveIntegrations(port int) {
	store := GetDefaultOwnershipStore()
	launch, _ := store.ReadLaunchReceipt()
	ext, _ := store.ReadExtensionReceipt()
	ide, _ := store.ReadIdeReceipt()

	if launch != nil && launch.AppEndpoint != "" {
		_ = m.InjectProxy(model.HostTypeApp, port)
	}
	if ext != nil && ext.ManagedEndpoint != "" {
		_ = m.InjectProxy(model.HostTypeExtension, port)
	}
	if ide != nil && ide.ManagedEndpoint != "" {
		_ = m.InjectProxy(model.HostTypeIDE, port)
	}
	if launch != nil && launch.CliEndpoint != "" {
		_ = m.InjectProxy(model.HostTypeCLI, port)
	}
}

// isHostRunning 判断宿主进程当前是否在运行。
func (m *HostManager) isHostRunning(hostType model.HostType) bool {
	return len(m.findHostPIDs(hostType)) > 0
}

// hasDeliveryTarget 判断指定宿主当前是否存在可下发的 Language Server。
//
// 宿主进程存在不等于接管能生效：VS Code 开着但插件未激活、客户端正在启动，都会导致下发失败。
// 只有“进程在跑且确实有可下发目标”才要求注入必成功，否则会把正常场景误判为失败。
func (m *HostManager) hasDeliveryTarget(hostType model.HostType) bool {
	if !m.isHostRunning(hostType) {
		return false
	}
	candidates, err := m.connectRPCHandler.DiscoverLanguageServers(context.Background())
	if err != nil {
		return false
	}
	for _, c := range candidates {
		if matchesCandidateHost(hostType, c.CommandLine) {
			return true
		}
	}
	return false
}

// applyEndpoint 向指定宿主下发端点，并在其后台重试。
//
// 接管靠向运行中的 Language Server 广播 SetCloudCodeURL，服务启动有先后：
// 宿主刚启动时可能暂时连不上，必须重试，否则会出现「界面显示已接管、实际仍直连」或反向的不一致。
func (m *HostManager) applyEndpoint(hostType model.HostType, port int, attempts int) int {
	for i := 0; i < attempts; i++ {
		count, _ := m.connectRPCHandler.BroadcastProxyURLForHost(context.Background(), port, hostType)
		if count > 0 {
			return count
		}
		if i < attempts-1 {
			time.Sleep(300 * time.Millisecond)
		}
	}
	return 0
}

// RebroadcastActiveIntegrations 只重新广播已有接管端点，不改写配置与收据。
// 供宿主或运行中的 Language Server 重启后多次重试，返回成功下发的宿主数量。
func (m *HostManager) RebroadcastActiveIntegrations(port int) int {
	store := GetDefaultOwnershipStore()
	launch, _ := store.ReadLaunchReceipt()
	ext, _ := store.ReadExtensionReceipt()
	ide, _ := store.ReadIdeReceipt()

	total := 0
	broadcast := func(hostType model.HostType) {
		total += m.applyEndpoint(hostType, port, 1)
	}
	if launch != nil && launch.AppEndpoint != "" {
		broadcast(model.HostTypeApp)
	}
	if ext != nil && ext.ManagedEndpoint != "" {
		broadcast(model.HostTypeExtension)
	}
	if ide != nil && ide.ManagedEndpoint != "" {
		broadcast(model.HostTypeIDE)
	}
	if launch != nil && launch.CliEndpoint != "" {
		broadcast(model.HostTypeCLI)
	}
	return total
}

// RestoreProxy 恢复宿主为直接连接（原子回滚收据与还原原始环境）
func (m *HostManager) RestoreProxy(hostType model.HostType) error {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.restore == nil {
		return unsupportedHostAction("proxy restore", hostType, registered)
	}
	if err := adapter.restore(m); err != nil {
		return err
	}
	// 接管状态已变化，丢弃探测缓存让界面立即回显。
	m.InvalidateDetectCache()
	return nil
}

func (m *HostManager) restoreProxyByType(hostType model.HostType) error {
	home, _ := os.UserHomeDir()
	store := GetDefaultOwnershipStore()

	switch hostType {
	case model.HostTypeApp:
		_ = store.DisableLaunchIntegration(model.HostTypeApp)
		_ = store.DisableEnvironment(model.HostTypeApp)
		// 运行时 ConnectRPC 热重置为空以恢复直连；运行中的客户端必须确认接收，
		// 否则会出现界面已还原、实际仍在走本地代理的不一致。
		if m.hasDeliveryTarget(model.HostTypeApp) && m.applyEndpoint(model.HostTypeApp, 0, 10) == 0 {
			return fmt.Errorf("Antigravity 2.0 恢复直连未生效，请重启客户端后重试")
		}
		return nil

	case model.HostTypeExtension, model.HostTypeVSCode:
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Code/User/settings.json")
		} else if runtime.GOOS == "darwin" {
			settingsFile = filepath.Join(home, "Library/Application Support/Code/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, ".config/Code/User/settings.json")
		}
		_ = store.DisableExtension(settingsFile)
		_ = store.DisableEnvironment(model.HostTypeExtension)
		if m.hasDeliveryTarget(model.HostTypeExtension) && m.applyEndpoint(model.HostTypeExtension, 0, 10) == 0 {
			return fmt.Errorf("VS Code 插件恢复直连未生效，请重启 VS Code 后重试")
		}
		return nil

	case model.HostTypeCursor:
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Cursor/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Cursor/User/settings.json")
		}
		return removeProxyFromSettings(settingsFile)

	case HostTypeWindsurf:
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Windsurf/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Windsurf/User/settings.json")
		}
		return removeProxyFromSettings(settingsFile)

	case HostTypeTrae:
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Trae/User/settings.json")
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Trae/User/settings.json")
		}
		return removeProxyFromSettings(settingsFile)

	case model.HostTypeCLI:
		_ = UninstallCliLauncher()
		_ = os.Remove(filepath.Join(home, ".config", "antigravity", "cli-settings.json"))
		_ = store.DisableLaunchIntegration(model.HostTypeCLI)
		return store.DisableEnvironment(model.HostTypeCLI)

	case model.HostTypeIDE:
		var settingsFile string
		if runtime.GOOS == "windows" {
			settingsFile = filepath.Join(os.Getenv("APPDATA"), "Antigravity IDE/User/settings.json")
			if !fileExists(settingsFile) {
				alt := filepath.Join(os.Getenv("APPDATA"), "Antigravity-IDE/User/settings.json")
				if fileExists(alt) {
					settingsFile = alt
				}
			}
		} else {
			settingsFile = filepath.Join(home, "Library/Application Support/Antigravity IDE/User/settings.json")
			if !fileExists(settingsFile) {
				alt := filepath.Join(home, "Library/Application Support/Antigravity-IDE/User/settings.json")
				if fileExists(alt) {
					settingsFile = alt
				}
			}
		}
		_ = store.DisableIde(settingsFile)
		_ = store.DisableLaunchIntegration(model.HostTypeIDE)
		_ = store.DisableEnvironment(model.HostTypeIDE)
		// 运行时 ConnectRPC 广播热重置（对运行中 IDE 实例秒级恢复直连）
		if m.hasDeliveryTarget(model.HostTypeIDE) && m.applyEndpoint(model.HostTypeIDE, 0, 10) == 0 {
			return fmt.Errorf("Antigravity IDE 恢复直连未生效，请重启 IDE 后重试")
		}
		return nil

	default:
		return unsupportedHostAction("proxy restore", hostType, false)
	}
}

// NotifyProxyPortChanged 代理端口顺延变更时的通知方法（对齐 PROJECT.md 契约）
func (m *HostManager) NotifyProxyPortChanged(newPort int) error {
	return m.connectRPCHandler.NotifyProxyPortChanged(newPort)
}

// findProcessPids 查找进程 PID（兼容保底）
func findProcessPids(name string) []int {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil
	}
	out, err := exec.Command("pgrep", "-f", name).Output()
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var pids []int
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if pid, err := strconv.Atoi(l); err == nil && pid > 0 && pid != os.Getpid() {
			pids = append(pids, pid)
		}
	}
	return pids
}

// cliVersionCacheTTL CLI 版本探测结果缓存时长。
//
// 宿主监视器每 3s 采样一次，若每次都 fork `agy --version` 会持续产生子进程；
// 版本号在运行期不会变化，缓存 10 分钟足以覆盖升级场景。
const cliVersionCacheTTL = 10 * time.Minute

type cliVersionEntry struct {
	version string
	at      time.Time
}

var (
	cliVersionMu    sync.Mutex
	cliVersionCache = make(map[string]cliVersionEntry)
)

// readCliVersion 读取 CLI 可执行文件的真实版本号。
//
// 解析失败或命令超时返回空串，由前端隐藏版本徽章；
// 严禁回退硬编码版本（历史上曾固定为 1.3.3）。
func readCliVersion(cliPath string) string {
	cliPath = strings.TrimSpace(cliPath)
	if cliPath == "" {
		return ""
	}

	cliVersionMu.Lock()
	if entry, ok := cliVersionCache[cliPath]; ok && time.Since(entry.at) < cliVersionCacheTTL {
		version := entry.version
		cliVersionMu.Unlock()
		return version
	}
	cliVersionMu.Unlock()

	version := probeCliVersion(cliPath)

	cliVersionMu.Lock()
	cliVersionCache[cliPath] = cliVersionEntry{version: version, at: time.Now()}
	cliVersionMu.Unlock()
	return version
}

// probeCliVersion 执行 `<cli> --version` 并提取首个语义化版本号。
func probeCliVersion(cliPath string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	out, err := exec.CommandContext(ctx, cliPath, "--version").CombinedOutput()
	if err != nil {
		return ""
	}
	return extractSemver(string(out))
}

// semverPattern 匹配 1.3 / 1.3.3 形态的版本号。
var semverPattern = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?`)

// extractSemver 从命令输出中提取首个版本号（如 "agy version 1.3.3" -> "1.3.3"）。
func extractSemver(text string) string {
	return semverPattern.FindString(text)
}

func readInstalledAppVersion(appPath string) string {
	if appPath == "" {
		return ""
	}

	// 1. macOS Contents/Info.plist 优先
	if ver := readMacAppVersion(appPath); ver != "" {
		return ver
	}

	// 2. 解包 Electron 应用：resources/app/package.json
	packageJsonCandidates := []string{
		filepath.Join(appPath, "resources/app/package.json"),
		filepath.Join(appPath, "Contents/Resources/app/package.json"),
	}
	for _, p := range packageJsonCandidates {
		if data, err := os.ReadFile(p); err == nil {
			var pkg struct {
				Version string `json:"version"`
			}
			if err := json.Unmarshal(data, &pkg); err == nil && pkg.Version != "" {
				return strings.TrimSpace(pkg.Version)
			}
		}
	}
	return ""
}

// readVsCodeExtensionVersion 探测官方 Antigravity VS Code 扩展插件的版本号。
//
// 1:1 对齐 CMP ExtensionHostManager.kt：遍历 VS Code 扩展目录（.vscode/extensions、
// .vscode-insiders/extensions、.vscode-oss/extensions 等），匹配 google.google-antigravity*
// 目录并读取其 package.json 的 version 字段；缺失时从目录名中提取版本号。
func readVsCodeExtensionVersion(customPath string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}

	var candidateDirs []string
	if customPath != "" {
		candidateDirs = append(candidateDirs, customPath)
	}

	if home != "" {
		candidateDirs = append(candidateDirs,
			filepath.Join(home, ".vscode/extensions"),
			filepath.Join(home, ".vscode-insiders/extensions"),
			filepath.Join(home, ".vscode-oss/extensions"),
			filepath.Join(home, ".cursor/extensions"),
		)
	}
	if userProfile := os.Getenv("USERPROFILE"); userProfile != "" && userProfile != home {
		candidateDirs = append(candidateDirs,
			filepath.Join(userProfile, ".vscode/extensions"),
			filepath.Join(userProfile, ".vscode-insiders/extensions"),
			filepath.Join(userProfile, ".vscode-oss/extensions"),
		)
	}

	for _, baseDir := range candidateDirs {
		// 若 customPath 直接指向了插件目录本身
		if fi, err := os.Stat(baseDir); err == nil && fi.IsDir() {
			pkgPath := filepath.Join(baseDir, "package.json")
			if data, err := os.ReadFile(pkgPath); err == nil {
				var pkg struct {
					Name    string `json:"name"`
					Version string `json:"version"`
				}
				if err := json.Unmarshal(data, &pkg); err == nil && pkg.Version != "" {
					if strings.Contains(pkg.Name, "antigravity") || strings.Contains(baseDir, "antigravity") {
						return strings.TrimSpace(pkg.Version)
					}
				}
			}
		}

		entries, err := os.ReadDir(baseDir)
		if err != nil {
			continue
		}
		var matched []string
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if name == "google.google-antigravity" || strings.HasPrefix(name, "google.google-antigravity-") {
				matched = append(matched, filepath.Join(baseDir, name))
			}
		}
		if len(matched) == 0 {
			continue
		}
		// 倒序排列以优先读取最新版本
		sort.Slice(matched, func(i, j int) bool {
			return matched[i] > matched[j]
		})

		for _, extDir := range matched {
			pkgPath := filepath.Join(extDir, "package.json")
			if data, err := os.ReadFile(pkgPath); err == nil {
				var pkg struct {
					Version string `json:"version"`
				}
				if err := json.Unmarshal(data, &pkg); err == nil && pkg.Version != "" {
					return strings.TrimSpace(pkg.Version)
				}
			}
			// 回退：从目录名提取 (e.g. google.google-antigravity-1.8.0)
			base := filepath.Base(extDir)
			if strings.HasPrefix(base, "google.google-antigravity-") {
				v := strings.TrimPrefix(base, "google.google-antigravity-")
				if v != "" {
					return v
				}
			}
		}
	}
	return ""
}

func readMacAppVersion(appPath string) string {
	if appPath == "" {
		return ""
	}
	infoPlist := filepath.Join(appPath, "Contents/Info.plist")
	data, err := os.ReadFile(infoPlist)
	if err != nil {
		return ""
	}
	str := string(data)
	if idx := strings.Index(str, "<key>CFBundleShortVersionString</key>"); idx != -1 {
		sub := str[idx:]
		if valStart := strings.Index(sub, "<string>"); valStart != -1 {
			if valEnd := strings.Index(sub[valStart:], "</string>"); valEnd != -1 {
				return sub[valStart+8 : valStart+valEnd]
			}
		}
	}
	return ""
}

func checkProxyInSettings(file string, port int) bool {
	data, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	expected := fmt.Sprintf("127.0.0.1:%d", port)
	return strings.Contains(string(data), expected)
}

func checkProxyInCliSettings(file string, port int) bool {
	data, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	expected := fmt.Sprintf("127.0.0.1:%d", port)
	return strings.Contains(string(data), expected)
}

func setProxyInSettings(file string, proxyURL string) error {
	_ = os.MkdirAll(filepath.Dir(file), 0755)
	cfg := make(map[string]any)
	if data, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	cfg["http.proxy"] = proxyURL
	cfg["antigravity.proxyEndpoint"] = proxyURL
	newData, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, newData, 0644)
}

func removeProxyFromSettings(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	cfg := make(map[string]any)
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil
	}
	delete(cfg, "http.proxy")
	delete(cfg, "antigravity.proxyEndpoint")
	newData, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, newData, 0644)
}

func setProxyInCliSettings(file string, proxyURL string) error {
	_ = os.MkdirAll(filepath.Dir(file), 0755)
	cfg := make(map[string]any)
	if data, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	cfg["proxy"] = proxyURL
	newData, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, newData, 0644)
}

func removeProxyFromCliSettings(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	cfg := make(map[string]any)
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil
	}
	delete(cfg, "proxy")
	newData, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, newData, 0644)
}
