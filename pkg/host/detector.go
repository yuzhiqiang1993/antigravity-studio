package host

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/update"
)

type HostManager struct {
	probe             *ProcessProbe
	connectRPCHandler *ConnectRPCHandler
	versionChecker    *HostVersionChecker
	// customPathsMu 保护 customPaths：GetHosts 会写入，而宿主监视器/账号同步
	// 会在后台协程里并发读取（历史 race：SetCustomPaths vs DetectHost）。
	customPathsMu sync.RWMutex
	customPaths   map[string]string

	// integrationMu 串行化接管意图读取、配置修改与运行时下发，防止旧的后台对账重新接管已断开的宿主。
	integrationMu contextMutex

	// detectMu 串行化宿主探测并保护缓存；版本号让配置切换无需等慢探测即可失效缓存。
	// HostWatcher（3s）与前端 5s 心跳会高频触发探测，而单次完整探测需要
	// 扫描进程表并为每个宿主解析安装/接管/账号状态，是后台最大的一处固定开销。
	detectMu              contextMutex
	detectCache           map[int]detectCacheEntry
	detectCacheGeneration atomic.Uint64
	detectTTL             time.Duration

	// scanProcessesHook 供测试替换进程表扫描，用于断言单次探测只扫描一次。
	scanProcessesHook func(ctx context.Context) ([]ProcessSnapshot, error)
}

// contextMutex 使用容量为 1 的缓冲 channel 实现可响应 ctx.Done() 的互斥信号量，
// 避免 TryLock + time.After 自旋分配定时器。
type contextMutex struct {
	initOnce sync.Once
	ch       chan struct{}
}

func (m *contextMutex) sem() chan struct{} {
	m.initOnce.Do(func() {
		m.ch = make(chan struct{}, 1)
	})
	return m.ch
}

func (m *contextMutex) Lock() {
	m.sem() <- struct{}{}
}

func (m *contextMutex) Unlock() {
	<-m.sem()
}

func (m *contextMutex) LockContext(ctx context.Context) error {
	if ctx == nil {
		m.Lock()
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case m.sem() <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// detectCacheEntry 是按端口分桶的探测结果。
// 端口参与 TargetEndpoint / ConfigurationState 计算，
// 而 SyncHostAccounts 会用端口 0 探测，分桶避免两种口径互相驱逐。
type detectCacheEntry struct {
	results    []model.HostDetailedStatus
	at         time.Time
	err        error
	generation uint64
}

// defaultDetectCacheTTL 宿主探测结果缓存时长。
// 略大于 HostWatcher 的 3s 采样周期：监视器每 3s 读取时约一半命中缓存，
// 实际进程表扫描频率由 20 次/分钟降到约 10 次/分钟，
// 而宿主启停的可见延迟仍不超过 5s（变化也会通过 onHostStatusChanged 事件推送）。
const defaultDetectCacheTTL = 5 * time.Second

func NewHostManager(onVersionUpdate ...func(hostKey string, info model.HostVersionInfo)) *HostManager {
	m := &HostManager{
		probe:             NewProcessProbe(),
		connectRPCHandler: NewConnectRPCHandler(),
		versionChecker:    NewHostVersionChecker(onVersionUpdate...),
		customPaths:       make(map[string]string),
		detectTTL:         defaultDetectCacheTTL,
	}
	m.connectRPCHandler.configuredEditors = m.configuredEditorExecutables
	return m
}

// GetVersionChecker 获取宿主版本检测器实例
func (m *HostManager) GetVersionChecker() *HostVersionChecker {
	return m.versionChecker
}

// SetCustomPaths 设置用户自定义宿主安装路径（用于便携版或非标路径）
func (m *HostManager) SetCustomPaths(paths map[string]string) {
	m.customPathsMu.Lock()
	// GetHosts 每次都会调用本方法，路径未变化时不能失效探测缓存，否则缓存永不命中。
	changed := !maps.Equal(m.customPaths, paths)
	if changed {
		if paths == nil {
			m.customPaths = make(map[string]string)
		} else {
			// 拷贝一份，避免调用方后续修改原 map 时与探测协程并发读写
			m.customPaths = maps.Clone(paths)
		}
	}
	m.customPathsMu.Unlock()

	if changed {
		m.InvalidateDetectCache()
	}

}

func (m *HostManager) configuredEditorExecutables() map[model.HostType]string {
	configured := make(map[model.HostType]string)
	for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeExtension} {
		custom := m.customPath(string(hostType))
		if custom == "" && hostType == model.HostTypeExtension {
			custom = m.customPath(string(model.HostTypeVSCode))
		}
		if custom != "" {
			if installation, err := normalizeHostInstallation(custom, runtime.GOOS, hostType); err == nil {
				if executable, err := filepath.EvalSymlinks(installation.Executable); err == nil {
					configured[hostType] = executable
				}
			}
		}
	}
	return configured
}

// customPath 线程安全地读取指定宿主的自定义安装路径。
func (m *HostManager) customPath(hostType string) string {
	m.customPathsMu.RLock()
	defer m.customPathsMu.RUnlock()
	return strings.TrimSpace(m.customPaths[hostType])
}

// GetConnectRPCHandler 获取 ConnectRPC 处理器
func (m *HostManager) GetConnectRPCHandler() *ConnectRPCHandler {
	return m.connectRPCHandler
}

// hostScan 是一次进程表快照的探测上下文。
// 一次 DetectAll 内的 4 个宿主探测与 language_server 账号探测共用同一份快照，
// 避免每个分支各自 exec ps（单次 ps -A -ww 实测约 33ms）。
type hostScan struct {
	ctx        context.Context
	err        error
	pidsByType map[model.HostType][]int
	processes  []ProcessSnapshot
	// pidsUnavailable 标记进程表不可用（扫描失败或被拒绝）。
	// 此时 PIDs / IsRunning 属于「未知」而非「未运行」，但安装态（磁盘事实）
	// 与配置态（settings / ownership 收据）仍可独立判定，不能因此短路成未安装。
	pidsUnavailable bool

	externalEnvRead bool
	externalUrl     string
	externalEnvErr  error

	envReceiptRead bool
	envReceipt     *model.EnvironmentReceipt
	envReceiptErr  error

	launchReceiptRead bool
	launchReceipt     *model.LaunchReceipt
	launchReceiptErr  error
}

func (s *hostScan) readExternalSystemUrl(ctx context.Context) (string, error) {
	if s == nil {
		url, _, err := GetDefaultOwnershipStore().ReadExternalSystemUrlCheckedContext(ctx)
		return url, err
	}
	if !s.externalEnvRead {
		s.externalUrl, _, s.externalEnvErr = GetDefaultOwnershipStore().ReadExternalSystemUrlCheckedContext(ctx)
		s.externalEnvRead = true
	}
	return s.externalUrl, s.externalEnvErr
}

func (s *hostScan) readEnvironmentReceipt(store *HostOwnershipStore) (*model.EnvironmentReceipt, error) {
	if s == nil {
		return store.ReadEnvironmentReceipt()
	}
	if !s.envReceiptRead {
		s.envReceipt, s.envReceiptErr = store.ReadEnvironmentReceipt()
		s.envReceiptRead = true
	}
	return s.envReceipt, s.envReceiptErr
}

func (s *hostScan) readLaunchReceipt(store *HostOwnershipStore) (*model.LaunchReceipt, error) {
	if s == nil {
		return store.ReadLaunchReceipt()
	}
	if !s.launchReceiptRead {
		s.launchReceipt, s.launchReceiptErr = store.ReadLaunchReceipt()
		s.launchReceiptRead = true
	}
	return s.launchReceipt, s.launchReceiptErr
}

// pidsFor 返回指定宿主类型的进程 PID 列表。
func (s *hostScan) pidsFor(hostType model.HostType) []int {
	if s == nil {
		return nil
	}
	return s.pidsByType[hostType]
}

func (m *HostManager) scanHostsContext(parent context.Context) (*hostScan, error) {
	// 进程表扫描本身由 ScanProcesses 用 hostProbeCommandTimeout 收紧；这里只留外层兜底。
	// 原先是 2s，正好卡在 Windows PowerShell 回落路径的实测耗时区间（0.85~2.2s）上，
	// 冷启动时频繁超时。超时后整次探测都是硬错误、结果不进缓存，于是每轮轮询
	// （监视器 3s + 前端 5s）都要重新付一次扫描开销，才是「探测一直转圈」的根源。
	ctx, cancel := context.WithTimeout(parent, hostProbeCommandTimeout+time.Second)
	defer cancel()

	m.customPathsMu.RLock()
	paths := maps.Clone(m.customPaths)
	m.customPathsMu.RUnlock()
	configured := make(map[model.HostType]string)
	var candidates []string
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeCLI} {
		custom := strings.TrimSpace(paths[string(hostType)])
		if custom == "" && hostType == model.HostTypeExtension {
			custom = strings.TrimSpace(paths[string(model.HostTypeVSCode)])
		}
		if custom == "" {
			continue
		}
		installation, err := normalizeHostInstallation(custom, runtime.GOOS, hostType)
		if err != nil {
			continue
		}
		executable, err := filepath.EvalSymlinks(installation.Executable)
		if err != nil {
			continue
		}
		configured[hostType] = executable
		candidates = append(candidates, custom, installation.Executable, executable)
	}
	scanProcesses := m.scanProcessesHook
	if scanProcesses == nil {
		probe := m.probe
		if runtime.GOOS == "darwin" && len(candidates) > 0 {
			copy := *probe
			copy.darwinCandidates = candidates
			probe = &copy
		}
		scanProcesses = probe.ScanProcesses
	}
	snapshots, err := scanProcesses(ctx)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if snapshots == nil {
		snapshots = []ProcessSnapshot{}
	}
	snapshots = resolveProcessAncestry(snapshots, configured)
	scan := &hostScan{
		ctx:        parent,
		pidsByType: make(map[model.HostType][]int, 4),
		processes:  snapshots,
	}
	for _, snapshot := range snapshots {
		if snapshot.PID <= 0 {
			continue
		}
		hostType, ok := ClassifyHost(snapshot)
		if !ok && snapshot.PID != os.Getpid() && !snapshot.executableUnverified && !snapshot.startTimeUnverified && snapshot.startTime != 0 &&
			!isStudioProcess(processExecutable(snapshot)) && !isLanguageServerProcess(snapshot) && !hasCommandFlag(snapshot.CommandLine, "--type") {
			for host, executable := range configured {
				if sameControlPath(snapshot.executablePath, executable) {
					if ok {
						ok = false
						break
					}
					hostType, ok = host, true
				}
			}
			if hostType == model.HostTypeExtension {
				hostType = model.HostTypeVSCode
			}
		}
		if ok {
			scan.pidsByType[hostType] = append(scan.pidsByType[hostType], snapshot.PID)
		}
	}
	return scan, nil
}

// DetectAll 扫描官方 4 大核心宿主环境的状态 (Antigravity App, VS Code 扩展, CLI, Antigravity IDE)。
// 结果在 detectTTL 内复用，避免 HostWatcher 与前端轮询重复扫描进程表。
func (m *HostManager) DetectAll(actualPort int) []model.HostDetailedStatus {
	return m.detectAll(actualPort, false)
}

// InvalidateDetectCache 丢弃宿主探测缓存。
// 注入、还原或自定义路径变化后调用，保证界面立即回显真实状态。
func (m *HostManager) InvalidateDetectCache() {
	m.detectCacheGeneration.Add(1)
	clearCliVersionCache()
}

func (m *HostManager) detectAll(actualPort int, fresh bool) []model.HostDetailedStatus {
	results, err := m.detectAllContext(context.Background(), actualPort, fresh)
	logProbeError("detect hosts", err)
	return results
}

func (m *HostManager) DetectAllContext(ctx context.Context, actualPort int) ([]model.HostDetailedStatus, error) {
	return m.detectAllContext(ctx, actualPort, false)
}

func (m *HostManager) DetectAllFreshContext(ctx context.Context, actualPort int) ([]model.HostDetailedStatus, error) {
	return m.detectAllContext(ctx, actualPort, true)
}

func (m *HostManager) detectAllContext(ctx context.Context, actualPort int, fresh bool) ([]model.HostDetailedStatus, error) {
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := m.detectMu.LockContext(ctx); err != nil {
		return nil, err
	}
	defer m.detectMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	generation := m.detectCacheGeneration.Load()
	if fresh {
		clearCliVersionCache()
	} else if m.detectTTL > 0 {
		if entry, ok := m.detectCache[actualPort]; ok && entry.generation == generation && time.Since(entry.at) < m.detectTTL {
			return append([]model.HostDetailedStatus(nil), entry.results...), entry.err
		}
		if actualPort == 0 {
			for _, entry := range m.detectCache {
				if entry.generation == generation && time.Since(entry.at) < m.detectTTL {
					return append([]model.HostDetailedStatus(nil), entry.results...), entry.err
				}
			}
		}
	}

	results, err := m.detectAllOnceContext(ctx, actualPort, parent)

	// 账号探测失败不否定已确认的安装/接管状态，短暂复用并保留原始错误，
	// 避免轮询反复执行慢账号探测、占满 detectMu 后使其它查询超时。
	// 进程、配置或整体取消等硬错误仍不缓存，以免掩盖恢复。
	if generation == m.detectCacheGeneration.Load() && ctx.Err() == nil && onlyHostAccountProbeErrors(err) && m.detectTTL > 0 {
		if m.detectCache == nil {
			m.detectCache = make(map[int]detectCacheEntry, 2)
		}
		m.detectCache[actualPort] = detectCacheEntry{
			results:    append([]model.HostDetailedStatus(nil), results...),
			at:         time.Now(),
			err:        err,
			generation: generation,
		}
	}
	return results, err
}

// degradedHostScan 构造「进程表不可用」时的降级快照：没有 PID 与进程记录，
// 只标记 pidsUnavailable，让探测函数跳过运行态判定、继续用磁盘与配置收据判定安装态。
func degradedHostScan(ctx context.Context) *hostScan {
	return &hostScan{
		ctx:             ctx,
		pidsByType:      make(map[model.HostType][]int, 4),
		pidsUnavailable: true,
	}
}

func (m *HostManager) detectAllOnceContext(ctx context.Context, actualPort int, versionParents ...context.Context) ([]model.HostDetailedStatus, error) {
	scan, scanErr := m.scanHostsContext(ctx)
	if scanErr != nil {
		// 进程表不可用不代表宿主未安装：安装态是磁盘事实（os.Stat / 版本文件），
		// 与 ps 无关。这里降级为「运行态未知」而不是把四个宿主整体短路成
		// UNAVAILABLE，否则已安装的宿主会被误报成未安装。
		scan = degradedHostScan(ctx)
	}

	results := make([]model.HostDetailedStatus, 0, len(hostAdapters))
	for i := range hostAdapters {
		adapter := &hostAdapters[i]
		if adapter.detectAll && adapter.detect != nil {
			results = append(results, adapter.detect(m, actualPort, scan))
		}
	}

	// 异步并发检测最新版本（非单元测试环境，若有缓存则立即在 detectHostWithPIDs 中取用，无缓存或过期时后台拉取并写入缓存）。
	// 单个宿主运行态账号邮箱读取失败（hostAccountProbeError）不应阻断版本检测与进程级 UA 同步。
	if onlyHostAccountProbeErrors(scan.err) && m.versionChecker != nil && flag.Lookup("test.v") == nil {
		versions := make(map[string]string, len(results))
		for _, r := range results {
			key := string(r.Type)
			if r.Type == model.HostTypeExtension || r.Type == model.HostTypeVSCode {
				key = "extension"
			}
			versions[key] = r.Version
		}
		versionParent := ctx
		if len(versionParents) > 0 {
			versionParent = versionParents[0]
		}
		go func() {
			ctx, cancel := context.WithTimeout(versionParent, 10*time.Second)
			defer cancel()
			m.versionChecker.CheckAll(ctx, versions, false)
		}()
	}

	if scanErr != nil {
		return results, scanErr
	}
	return results, errors.Join(scan.err, ctx.Err())
}

// DetectHost 探测指定宿主；硬错误转换为 UNAVAILABLE，账号探测失败保留已确认的接管状态。
// 需要取得原始错误时使用 DetectHostChecked。
func (m *HostManager) DetectHost(hostType model.HostType, actualPort int) model.HostDetailedStatus {
	status, err := m.DetectHostChecked(hostType, actualPort)
	if err != nil && status.Type == "" {
		return unavailableHostStatus(hostType, actualPort, err)
	}
	return status
}

// DetectHostChecked 探测已注册且支持检测的宿主。
func (m *HostManager) DetectHostChecked(hostType model.HostType, actualPort int) (model.HostDetailedStatus, error) {
	return m.DetectHostContext(context.Background(), hostType, actualPort)
}

func (m *HostManager) DetectHostContext(ctx context.Context, hostType model.HostType, actualPort int) (model.HostDetailedStatus, error) {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.detect == nil {
		return model.HostDetailedStatus{}, unsupportedHostAction("detection", hostType, registered)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if err := m.detectMu.LockContext(ctx); err != nil {
		return model.HostDetailedStatus{}, err
	}
	defer m.detectMu.Unlock()
	if err := ctx.Err(); err != nil {
		return model.HostDetailedStatus{}, err
	}

	scan, scanErr := m.scanHostsContext(ctx)
	if scanErr != nil {
		// 与 DetectAll 口径一致：进程表不可用只降级运行态，仍返回安装态结论。
		scan = degradedHostScan(ctx)
	}
	status := adapter.detect(m, actualPort, scan)
	return status, errors.Join(scanErr, scan.err, ctx.Err())
}

type hostAccountProbeError struct{ error }

func (e *hostAccountProbeError) Unwrap() error { return e.error }

func onlyHostAccountProbeErrors(err error) bool {
	if err == nil {
		return true
	}
	if _, ok := err.(*hostAccountProbeError); ok {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, cause := range joined.Unwrap() {
			if !onlyHostAccountProbeErrors(cause) {
				return false
			}
		}
		return true
	}
	return false
}

// detectHostWithPIDs 在给定的进程快照上探测指定宿主。
// scan 为 nil 时执行一次 checked 扫描；扫描失败不降级为未运行。
func (m *HostManager) detectHostWithPIDs(hostType model.HostType, actualPort int, scan *hostScan) model.HostDetailedStatus {
	ctx := context.Background()
	if scan != nil && scan.ctx != nil {
		ctx = scan.ctx
	}
	status, err := m.detectHostWithPIDsContext(ctx, hostType, actualPort, scan)
	if err != nil {
		var accountErr *hostAccountProbeError
		if !errors.As(err, &accountErr) {
			status.ConfigurationState = model.ConfigStateUnavailable
			status.IntegrationState = model.IntegrationUnavailable
			status.CanEnable, status.CanDisable, status.CanLaunch = false, false, false
		}
		status.Name += ": " + err.Error()
		if scan != nil {
			scan.err = errors.Join(scan.err, err)
		} else {
			logProbeError("detect host", err)
		}
	}
	return status
}

func (m *HostManager) detectHostWithPIDsContext(ctx context.Context, hostType model.HostType, actualPort int, scan *hostScan) (model.HostDetailedStatus, error) {
	if scan == nil {
		var err error
		scan, err = m.scanHostsContext(ctx)
		if err != nil {
			return unavailableHostStatus(hostType, actualPort, err), err
		}
	}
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
	installation, installErr := resolveHostInstallation(ctx, hostType, m.customPath(string(hostType)))
	if installErr == nil {
		status.IsInstalled = true
		status.InstallPath = installation.Executable
		if runtime.GOOS == "darwin" && hostType != model.HostTypeCLI {
			status.InstallPath = installation.Root
		}
	} else if m.customPath(string(hostType)) != "" || !errors.Is(installErr, os.ErrNotExist) {
		return status, installErr
	}

	switch hostType {
	case model.HostTypeIDE:
		status.Name = "Antigravity IDE"

		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0
		status.Version = readInstalledAppVersion(status.InstallPath)
		settingsFile, _ := hostSettingsPath(model.HostTypeIDE)
		store := GetDefaultOwnershipStore()
		envReceipt, _ := scan.readEnvironmentReceipt(store)
		launchReceipt, _ := scan.readLaunchReceipt(store)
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
		settingsFile, _ := hostSettingsPath(model.HostTypeExtension)
		store := GetDefaultOwnershipStore()
		extReceipt, _ := store.ReadExtensionReceipt()
		if extReceipt != nil {
			status.IntegrationState = "MANAGED"
			configuredEndpoint = extReceipt.ManagedEndpoint
		} else if checkProxyInSettings(settingsFile, actualPort) {
			status.IntegrationState = "MANAGED"
			configuredEndpoint = targetEndpoint
		}

	case model.HostTypeCLI:
		status.Name = "Antigravity CLI"

		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0
		if status.IsInstalled {
			// 真实执行 `agy --version` 读取版本；读不到即留空（前端隐藏版本徽章）
			status.Version = readCliVersionContext(ctx, status.InstallPath)
		}

		store := GetDefaultOwnershipStore()
		envReceipt, _ := scan.readEnvironmentReceipt(store)
		launchReceipt, _ := scan.readLaunchReceipt(store)
		if (envReceipt != nil && envReceipt.CliOwner) || (launchReceipt != nil && launchReceipt.CliEndpoint != "") {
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
		status.Name = "Antigravity App"

		status.PIDs = pids
		status.IsRunning = len(status.PIDs) > 0
		status.Version = readInstalledAppVersion(status.InstallPath)
		if status.Version != "" && m.versionChecker != nil {
			m.versionChecker.NotifyResolvedVersion("app", status.Version)
		}
		// 检查 Antigravity App 是否安装了 Shim 或环境变量收据包含 AppOwner
		shimInstalled := false
		if installation.Root != "" {
			bin, _ := appLanguageServerPaths(appLanguageServerRoot(installation), runtime.GOOS)
			isShim := isLegacyWindowsShim
			if runtime.GOOS == "darwin" {
				isShim = isLegacyMacShim
			}
			marked, _ := isShim(bin)
			shimInstalled = marked
		}
		store := GetDefaultOwnershipStore()
		envReceipt, _ := scan.readEnvironmentReceipt(store)
		launchReceipt, _ := scan.readLaunchReceipt(store)
		if shimInstalled || (envReceipt != nil && envReceipt.AppOwner) || (launchReceipt != nil && launchReceipt.AppEndpoint != "") {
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
	externalUrl, envErr := scan.readExternalSystemUrl(ctx)
	if envErr != nil && ctx.Err() != nil {
		return status, envErr
	}
	// 检查 Antigravity 2.0 外部企业网关覆盖（admin_settings.json / AGY_LLM_GATEWAY_URL / ~/.antigravity/settings.json）
	if hostType == model.HostTypeApp || hostType == model.HostTypeCLI {
		if enterpriseUrl := detectExternalEnterpriseGateway(hostType, targetEndpoint); enterpriseUrl != "" {
			if externalUrl == "" {
				externalUrl = enterpriseUrl
			}
			if status.IntegrationState == "MANAGED" {
				configuredEndpoint = enterpriseUrl
				status.ConfiguredEndpoint = &configuredEndpoint
			}
		}
	}
	if externalUrl != "" && externalUrl != targetEndpoint {
		status.ExternalEndpoint = &externalUrl
	}

	status.CanEnable = status.IsInstalled
	status.CanDisable = status.IsInstalled && status.IntegrationState == "MANAGED"
	status.CanLaunch = status.IsInstalled && status.InstallPath != "" && hostType != model.HostTypeCLI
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

	if scan.pidsUnavailable {
		// 进程表不可用：运行态属于未知，既不能断言「未运行」，也不能断言配置已匹配。
		// 安装态、版本、接管状态与可开启能力仍按磁盘与收据结论保留。
		status.PIDs = nil
		status.IsRunning = false
		status.ConfigurationState = model.ConfigStateUnavailable
	}

	// 真实读取宿主当前登录账号：只有宿主处于运行态且凭据库可读时才回填，
	// 读不到即保持 nil，禁止用池内主账号反推宿主登录态。
	if status.IsRunning {
		var err error
		status.ActiveEmail, err = m.readHostActiveEmailContext(ctx, hostType, scan)
		if err != nil {
			status.ActiveEmail = nil
			return status, &hostAccountProbeError{fmt.Errorf("账号状态读取失败: %w", err)}
		}
	}

	// 附加上次检测到的最新版本与更新信息
	if m.versionChecker != nil {
		hostKey := string(hostType)
		if hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
			hostKey = "extension"
		}
		if verInfo, ok := m.versionChecker.GetCached(hostKey); ok && verInfo.LatestVersion != "" {
			status.LatestVersion = verInfo.LatestVersion
			status.HasUpdate = status.Version != "" && update.IsNewer(verInfo.LatestVersion, status.Version)
			status.RolloutPercent = verInfo.RolloutPercent
			status.VersionUpdateURL = verInfo.ReleaseURL
		}
	}

	return status, ctx.Err()
}

// readHostActiveEmailContext 读取宿主运行态账号；静态凭据不作为运行态证据。
// App / CLI 通过常驻 language_server 的 GetUserStatus 读取。
// scan 非空时复用其进程表快照，避免重复执行 ps。
func (m *HostManager) readHostActiveEmailContext(parent context.Context, hostType model.HostType, scan *hostScan) (*string, error) {
	if hostType == model.HostTypeApp || hostType == model.HostTypeCLI {
		var snapshots []ProcessSnapshot
		if scan != nil {
			snapshots = scan.processes
		}
		return probeLanguageServerEmailFromSnapshotContext(parent, hostType, snapshots)
	}

	if hostType == model.HostTypeIDE || hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
		dbPath, err := ResolveStateDbPath(hostType)
		if err != nil {
			return nil, err
		}
		profile, err := NewSQLiteStateDbInjector().ReadProfile(parent, dbPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if profile != nil && model.IsValidAccountEmail(profile.Email) {
			email := strings.TrimSpace(profile.Email)
			return &email, nil
		}
		if hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
			var snapshots []ProcessSnapshot
			if scan != nil {
				snapshots = scan.processes
			}
			if email, lsErr := probeLanguageServerEmailFromSnapshotContext(parent, string(model.HostTypeExtension), snapshots); lsErr == nil && email != nil && model.IsValidAccountEmail(*email) {
				trimmed := strings.TrimSpace(*email)
				return &trimmed, nil
			}
			extEmail, extErr := NewSQLiteStateDbInjector().ReadVsCodeExtensionEmail(parent, dbPath)
			if extErr != nil && !errors.Is(extErr, os.ErrNotExist) {
				return nil, extErr
			}
			if model.IsValidAccountEmail(extEmail) {
				trimmed := strings.TrimSpace(extEmail)
				return &trimmed, nil
			}
		}
	}

	return nil, parent.Err()
}

func (m *HostManager) findHostPIDs(hostType model.HostType) []int {
	pids, err := m.FindHostPIDsContext(context.Background(), hostType)
	logProbeError("find host processes", err)
	return pids
}

func isProcessScanPermissionError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "operation not permitted") ||
		strings.Contains(msg, "permission denied") ||
		strings.Contains(msg, "access is denied")
}

func (m *HostManager) FindHostPIDsContext(ctx context.Context, hostType model.HostType) ([]int, error) {
	scan, err := m.scanHostsContext(ctx)
	if err != nil {
		if isProcessScanPermissionError(err) {
			return nil, fmt.Errorf("无法读取本机进程列表，请检查安全软件或系统权限后重试: %w", err)
		}
		return nil, err
	}
	if hostType == model.HostTypeExtension {
		hostType = model.HostTypeVSCode
	}
	return scan.pidsFor(hostType), nil
}
