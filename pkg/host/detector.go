package host

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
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
	stateDbInjector   *SQLiteStateDbInjector
	envManager        *EnvManager
	processController *ProcessController
	versionChecker    *HostVersionChecker
	// customPathsMu 保护 customPaths：GetHosts 会写入，而宿主监视器/账号同步
	// 会在后台协程里并发读取（历史 race：SetCustomPaths vs DetectHost）。
	customPathsMu sync.RWMutex
	customPaths   map[string]string

	// integrationMu 串行化接管意图读取、配置修改与运行时下发，防止旧的后台对账重新接管已断开的宿主。
	integrationMu sync.Mutex

	// detectMu 串行化宿主探测并保护缓存；版本号让配置切换无需等慢探测即可失效缓存。
	// HostWatcher（3s）与前端 5s 心跳会高频触发探测，而单次完整探测需要
	// 扫描进程表并为每个宿主解析安装/接管/账号状态，是后台最大的一处固定开销。
	detectMu              sync.Mutex
	detectCache           map[int]detectCacheEntry
	detectCacheGeneration atomic.Uint64
	detectTTL             time.Duration

	// scanProcessesHook 供测试替换进程表扫描，用于断言单次探测只扫描一次。
	scanProcessesHook func(ctx context.Context) ([]ProcessSnapshot, error)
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
		stateDbInjector:   NewSQLiteStateDbInjector(),
		envManager:        NewEnvManager(),
		processController: NewProcessController(),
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

// scanHosts 扫描一次进程表并按宿主类型归并 PID。
func (m *HostManager) scanHosts() (*hostScan, error) {
	return m.scanHostsContext(context.Background())
}

func (m *HostManager) scanHostsContext(parent context.Context) (*hostScan, error) {
	// 进程表扫描本身由 ScanProcesses 用 hostProbeCommandTimeout 收紧；这里只留外层兜底。
	// 原先是 2s，正好卡在 Windows PowerShell 回落路径的实测耗时区间（0.85~2.2s）上，
	// 冷启动时频繁超时。超时后整次探测都是硬错误、结果不进缓存，于是每轮轮询
	// （监视器 3s + 前端 5s）都要重新付一次扫描开销，才是「探测一直转圈」的根源。
	ctx, cancel := context.WithTimeout(parent, hostProbeCommandTimeout+time.Second)
	defer cancel()

	m.customPathsMu.RLock()
	paths := make(map[string]string, len(m.customPaths))
	for key, value := range m.customPaths {
		paths[key] = value
	}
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

// DetectAllFresh 强制重新扫描宿主状态，绕过结果缓存。
// 供需要强一致性的场景（如版本检测强制刷新）使用。
func (m *HostManager) DetectAllFresh(actualPort int) []model.HostDetailedStatus {
	return m.detectAll(actualPort, true)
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
	for !m.detectMu.TryLock() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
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

// detectAllOnce 在单次进程表快照上完成 4 个宿主探测。
func (m *HostManager) detectAllOnce(actualPort int) []model.HostDetailedStatus {
	results, err := m.detectAllOnceContext(context.Background(), actualPort)
	logProbeError("detect hosts", err)
	return results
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

	// 异步并发检测最新版本（非单元测试环境，若有缓存则立即在 detectHostWithPIDs 中取用，无缓存或过期时后台拉取并写入缓存）
	if scan.err == nil && m.versionChecker != nil && flag.Lookup("test.v") == nil {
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
		envReceipt, envErr := scan.readEnvironmentReceipt(store)
		launchReceipt, launchErr := scan.readLaunchReceipt(store)
		ideReceipt, ideErr := store.ReadIdeReceipt()
		if err := errors.Join(envErr, launchErr, ideErr); err != nil {
			return status, err
		}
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
		extReceipt, err := store.ReadExtensionReceipt()
		if err != nil {
			return status, err
		}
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
		envReceipt, envErr := scan.readEnvironmentReceipt(store)
		launchReceipt, launchErr := scan.readLaunchReceipt(store)
		if err := errors.Join(envErr, launchErr); err != nil {
			return status, err
		}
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
		// 检查 Antigravity App 是否安装了 Shim 或环境变量收据包含 AppOwner
		shimInstalled := false
		if installation.Root != "" {
			bin, _ := appLanguageServerPaths(appLanguageServerRoot(installation), runtime.GOOS)
			isShim := isLegacyWindowsShim
			if runtime.GOOS == "darwin" {
				isShim = isLegacyMacShim
			}
			marked, err := isShim(bin)
			if err != nil && !os.IsNotExist(err) {
				return status, err
			}
			shimInstalled = marked
		}
		store := GetDefaultOwnershipStore()
		envReceipt, envErr := scan.readEnvironmentReceipt(store)
		launchReceipt, launchErr := scan.readLaunchReceipt(store)
		if err := errors.Join(envErr, launchErr); err != nil {
			return status, err
		}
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
	if envErr != nil {
		return status, envErr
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

// readHostActiveEmail 读取宿主运行态账号；静态凭据不作为运行态证据。
// App / CLI 通过常驻 language_server 的 GetUserStatus 读取。
// scan 非空时复用其进程表快照，避免重复执行 ps。
func (m *HostManager) readHostActiveEmail(hostType model.HostType, scan *hostScan) *string {
	email, err := m.readHostActiveEmailContext(context.Background(), hostType, scan)
	logProbeError("read host account", err)
	return email
}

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
		if err == nil && fileExists(dbPath) {
			profile, err := NewSQLiteStateDbInjector().ReadProfile(parent, dbPath)
			if err == nil && profile != nil && model.IsValidAccountEmail(profile.Email) {
				email := strings.TrimSpace(profile.Email)
				return &email, nil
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

// InjectProxy 注入代理配置到对应宿主（严格按已注册能力路由）。
func (m *HostManager) InjectProxy(hostType model.HostType, port int) error {
	return m.InjectProxyContext(context.Background(), hostType, port)
}

func (m *HostManager) lockIntegrationContext(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if m.integrationMu.TryLock() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (m *HostManager) InjectProxyContext(ctx context.Context, hostType model.HostType, port int) error {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.inject == nil {
		return unsupportedHostAction("proxy injection", hostType, registered)
	}
	if err := m.lockIntegrationContext(ctx); err != nil {
		return err
	}
	defer m.integrationMu.Unlock()
	if adapter.hostType == model.HostTypeApp {
		if err := GetDefaultShimManager().RestoreLegacyShimContext(ctx, m.customPath("app")); err != nil {
			return err
		}
	}
	// Failed delivery may still have changed receipts or some running instances.
	defer m.InvalidateDetectCache()
	return m.injectProxyByTypeContext(ctx, adapter.hostType, port)
}

func (m *HostManager) injectProxyByType(hostType model.HostType, port int) error {
	return m.injectProxyByTypeContext(context.Background(), hostType, port)
}

func (m *HostManager) injectProxyByTypeContext(ctx context.Context, hostType model.HostType, port int) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid proxy port %d", port)
	}
	var hasTarget bool
	if hostType == model.HostTypeApp || hostType == model.HostTypeExtension || hostType == model.HostTypeIDE {
		var err error
		hasTarget, err = m.hasDeliveryTargetContext(ctx, hostType)
		if err != nil {
			return err
		}
	}
	store := GetDefaultOwnershipStore()

	switch hostType {
	case model.HostTypeApp:
		// 正常接管只使用启动收据与 RPC，不安装新的 shim。
		// 1. 登记 Studio 专属启动集成收据，并清理可能遗留的全局 launchctl AppOwner 环境收据（与 CMP AppHostManager.enableDetailed 对齐）
		if err := store.EnableLaunchIntegration(model.HostTypeApp, port); err != nil {
			return err
		}
		if err := store.DisableEnvironment(model.HostTypeApp); err != nil {
			return err
		}
		// 2. 运行时 ConnectRPC 广播热注入（对运行中 App 实例秒级生效，无需重启且零权限依赖）
		// 宿主正在运行时必须确认下发成功，否则会出现界面已接管、实际直连的不一致。
		if err := m.applyEndpointIfTarget(ctx, hostType, port, hasTarget); err != nil {
			// Keep recovery evidence: an RPC error does not prove that no instance changed.
			return err
		}
		return nil

	case model.HostTypeExtension, model.HostTypeVSCode:
		settingsFile, err := hostSettingsPath(model.HostTypeExtension)
		if err != nil {
			return err
		}
		// 1:1 对齐 CMP ExtensionHostManager.enable：绝不篡改全局 http.proxy，仅登记收据并通过 ConnectRPC 热注入
		// 严禁调用 EnableEnvironment (launchctl setenv)，避免全局环境变量污染导致 VS Code 官方 Google 登录认证与网络瘫痪！
		if err := store.EnableExtension(port, settingsFile); err != nil {
			return err
		}
		// 宿主正在运行时必须确认下发成功，否则会出现界面已接管、实际直连的不一致。
		if err := m.applyEndpointIfTarget(ctx, hostType, port, hasTarget); err != nil {
			return err
		}
		return nil

	case model.HostTypeCLI:
		// CMP uses only the launch receipt and launcher. cli-settings.json has no
		// consumer in this integration; leave any existing user file untouched.
		return enableCliLauncher(store, port, m.customPath("cli"))

	case model.HostTypeIDE:
		// Settings, detection and account snapshots use the same canonical path.
		settingsFile, err := hostSettingsPath(model.HostTypeIDE)
		if err != nil {
			return err
		}
		if err := store.EnableIde(port, settingsFile); err != nil {
			return err
		}
		if err := store.EnableLaunchIntegration(model.HostTypeIDE, port); err != nil {
			return err
		}
		// 运行时 ConnectRPC 广播热注入（对运行中 IDE 实例秒级生效）；
		// 宿主正在运行时必须确认下发成功，settings.json 写入与运行时路由不能脱节。
		if err := m.applyEndpointIfTarget(ctx, hostType, port, hasTarget); err != nil {
			return err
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
	logProbeError("reapply host integrations", m.ReapplyActiveIntegrationsContext(context.Background(), port))
}

func activeIntegrationHosts() ([]model.HostType, error) {
	store := GetDefaultOwnershipStore()
	launch, launchErr := store.ReadLaunchReceipt()
	ext, extErr := store.ReadExtensionReceipt()
	ide, ideErr := store.ReadIdeReceipt()
	if err := errors.Join(launchErr, extErr, ideErr); err != nil {
		return nil, err
	}
	var hosts []model.HostType
	if launch != nil && launch.AppEndpoint != "" {
		hosts = append(hosts, model.HostTypeApp)
	}
	if ext != nil && ext.ManagedEndpoint != "" {
		hosts = append(hosts, model.HostTypeExtension)
	}
	if ide != nil && ide.ManagedEndpoint != "" {
		hosts = append(hosts, model.HostTypeIDE)
	}
	if launch != nil && launch.CliEndpoint != "" {
		hosts = append(hosts, model.HostTypeCLI)
	}
	return hosts, nil
}

func (m *HostManager) ReapplyActiveIntegrationsContext(ctx context.Context, port int) error {
	if err := m.lockIntegrationContext(ctx); err != nil {
		return err
	}
	defer m.integrationMu.Unlock()
	hosts, err := activeIntegrationHosts()
	if err != nil {
		return err
	}
	var failures []error
	for _, hostType := range hosts {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		// Background reconciliation never migrates installation binaries.
		if err := m.injectProxyByTypeContext(ctx, hostType, port); err != nil {
			failures = append(failures, err)
		}
	}
	m.InvalidateDetectCache()
	return errors.Join(failures...)
}

// isHostRunning 判断宿主进程当前是否在运行。
func (m *HostManager) isHostRunning(hostType model.HostType) bool {
	return len(m.findHostPIDs(hostType)) > 0
}

// hasDeliveryTarget 判断指定宿主当前是否存在可下发的 Language Server。
//
// 未知归属的进程不参与下发，也不阻止已确认目标。
// 宿主未运行时允许预配置；宿主正在运行却没有可确认的语言服务时不能报告接管成功。
func (m *HostManager) hasDeliveryTarget(hostType model.HostType) bool {
	found, err := m.hasDeliveryTargetContext(context.Background(), hostType)
	logProbeError("find endpoint delivery target", err)
	return found
}

func (m *HostManager) hasDeliveryTargetContext(ctx context.Context, hostType model.HostType) (bool, error) {
	return m.checkDeliveryTargetContext(ctx, hostType, true)
}

// 恢复时没有语言服务也可撤销接管；扫描失败或相关候选归属不明仍须保留恢复证据。
func (m *HostManager) checkDeliveryTargetContext(ctx context.Context, hostType model.HostType, requireReady bool) (bool, error) {
	scan, err := m.scanHostsContext(ctx)
	if err != nil {
		if isProcessScanPermissionError(err) {
			return false, fmt.Errorf("无法读取本机进程列表，请检查安全软件或系统权限后重试: %w", err)
		}
		return false, err
	}
	if hostType == model.HostTypeVSCode {
		hostType = model.HostTypeExtension
	}
	var customExecutable string
	var customLSTargetDirs []string
	if hostType == model.HostTypeApp || hostType == model.HostTypeIDE {
		if custom := m.customPath(string(hostType)); custom != "" {
			installation, err := normalizeHostInstallation(custom, runtime.GOOS, hostType)
			if err != nil {
				return false, fmt.Errorf("无法确认 %s 自定义安装路径: %w", hostTypeLabel(hostType), err)
			}
			customExecutable, err = filepath.EvalSymlinks(installation.Executable)
			if err != nil {
				return false, fmt.Errorf("无法确认 %s 自定义可执行文件: %w", hostTypeLabel(hostType), err)
			}
			root := installation.Root
			if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(root), ".app") {
				customLSTargetDirs = append(customLSTargetDirs, filepath.Join(root, "Contents", "Resources", "bin"))
			} else {
				customLSTargetDirs = append(customLSTargetDirs, filepath.Join(root, "resources", "bin"))
				if runtime.GOOS == "windows" {
					customLSTargetDirs = append(customLSTargetDirs, filepath.Join(root, "_", "resources", "bin"))
				}
			}
		}
	}
	var targetErr error
	for _, process := range scan.processes {
		if process.PID <= 0 {
			continue
		}
		if customExecutable != "" && process.executableUnverified && process.executablePath == "" && strings.TrimSpace(process.CommandLine) == "" &&
			sameControlPath(process.Executable, filepath.Base(customExecutable)) {
			targetErr = fmt.Errorf("无法确认 %s 候选进程 PID %d 的可执行文件", hostTypeLabel(hostType), process.PID)
		}
		if !isLanguageServerProcess(process) {
			continue
		}
		owner, known := languageServerHost(process)
		if !known && process.ancestryPossible&ancestryHostBit(hostType) != 0 {
			targetErr = fmt.Errorf("无法确认 %s 的语言服务进程 PID %d 的归属", hostTypeLabel(hostType), process.PID)
		}
		if languageServerNamePattern.MatchString(path.Base(processExecutable(process))) && (!known || owner != hostType) {
			executable := process.executablePath
			if executable == "" {
				executable = commandExecutable(process.CommandLine)
			}
			for _, dir := range customLSTargetDirs {
				if sameControlPath(filepath.Dir(executable), dir) {
					targetErr = fmt.Errorf("无法确认自定义 %s 安装中的语言服务 PID %d 的归属", hostTypeLabel(hostType), process.PID)
				}
			}
		}
		if known && owner == hostType {
			return true, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if targetErr != nil {
		return false, targetErr
	}
	pidHostType := hostType
	if pidHostType == model.HostTypeExtension {
		pidHostType = model.HostTypeVSCode
	}
	if requireReady && len(scan.pidsFor(pidHostType)) > 0 {
		return false, fmt.Errorf("%s 正在运行，但未找到可确认归属的语言服务；请等待宿主初始化完成或激活插件后重试", hostTypeLabel(hostType))
	}
	return false, nil
}

func (m *HostManager) applyEndpointIfTarget(ctx context.Context, hostType model.HostType, port int, hasTarget bool) error {
	if !hasTarget {
		// A language server may have appeared while integration state was written.
		var err error
		hasTarget, err = m.checkDeliveryTargetContext(ctx, hostType, port != 0)
		if err != nil {
			return err
		}
		if !hasTarget {
			return ctx.Err()
		}
	}
	count, err := m.applyEndpointContext(ctx, hostType, port, 10)
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("未能向 %s 下发代理端点，请重启该宿主后重试", hostTypeLabel(hostType))
	}
	return nil
}

// applyEndpoint 向指定宿主下发端点，并在其后台重试。
//
// 接管靠向运行中的 Language Server 广播 SetCloudCodeURL，服务启动有先后：
// 宿主刚启动时可能暂时连不上，必须重试，否则会出现「界面显示已接管、实际仍直连」或反向的不一致。
func (m *HostManager) applyEndpoint(hostType model.HostType, port int, attempts int) int {
	count, err := m.applyEndpointContext(context.Background(), hostType, port, attempts)
	logProbeError("apply host endpoint", err)
	return count
}

func (m *HostManager) applyEndpointContext(ctx context.Context, hostType model.HostType, port int, attempts int) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if (hostType == model.HostTypeApp || hostType == model.HostTypeIDE) && m.customPath(string(hostType)) != "" {
		if _, err := m.checkDeliveryTargetContext(ctx, hostType, port != 0); err != nil {
			return 0, err
		}
	}
	total := 0
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		count, confirmed, err := m.connectRPCHandler.broadcastProxyURLForHost(ctx, port, hostType)
		total += count
		lastErr = err
		if err == nil && confirmed > 0 {
			if total == 0 {
				total = confirmed
			}
			return total, nil
		}
		if err != nil && !retryableLSError(err) {
			return total, err
		}
		if i < attempts-1 {
			select {
			case <-ctx.Done():
				return total, ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
	return total, lastErr
}

// RebroadcastActiveIntegrations 只重新广播已有接管端点，不改写配置与收据。
// 供宿主或运行中的 Language Server 重启后多次重试，返回成功下发的宿主数量。
func (m *HostManager) RebroadcastActiveIntegrations(port int) int {
	count, err := m.RebroadcastActiveIntegrationsContext(context.Background(), port)
	logProbeError("rebroadcast host integrations", err)
	return count
}

func (m *HostManager) RebroadcastActiveIntegrationsContext(ctx context.Context, port int) (int, error) {
	if err := m.lockIntegrationContext(ctx); err != nil {
		return 0, err
	}
	defer m.integrationMu.Unlock()
	hosts, err := activeIntegrationHosts()
	if err != nil {
		return 0, err
	}
	total := 0
	var failures []error
	for _, hostType := range hosts {
		if err := ctx.Err(); err != nil {
			return total, errors.Join(append(failures, err)...)
		}
		count, err := m.applyEndpointContext(ctx, hostType, port, 1)
		total += count
		if err != nil {
			failures = append(failures, err)
		}
	}
	return total, errors.Join(failures...)
}

// RestoreProxy 恢复宿主为直接连接（原子回滚收据与还原原始环境）
func (m *HostManager) RestoreProxy(hostType model.HostType) error {
	return m.RestoreProxyContext(context.Background(), hostType, 0)
}

func (m *HostManager) RestoreProxyContext(ctx context.Context, hostType model.HostType, proxyPort int) error {
	adapter, registered := registeredHostAdapter(hostType)
	if !registered || adapter.restore == nil {
		return unsupportedHostAction("proxy restore", hostType, registered)
	}
	if err := m.lockIntegrationContext(ctx); err != nil {
		return err
	}
	defer m.integrationMu.Unlock()
	if err := m.restoreProxyByTypeContext(ctx, adapter.hostType, proxyPort); err != nil {
		return err
	}
	// 接管状态已变化，丢弃探测缓存让界面立即回显。
	m.InvalidateDetectCache()
	return nil
}

func (m *HostManager) restoreProxyByType(hostType model.HostType) error {
	return m.restoreProxyByTypeContext(context.Background(), hostType, 0)
}

func (m *HostManager) restoreProxyByTypeContext(ctx context.Context, hostType model.HostType, proxyPort int) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	// Keep recovery receipts intact when discovery or live endpoint reset fails.
	if hostType == model.HostTypeApp || hostType == model.HostTypeExtension || hostType == model.HostTypeIDE {
		hasTarget, err := m.checkDeliveryTargetContext(ctx, hostType, false)
		if err != nil {
			return err
		}
		if hostType == model.HostTypeApp {
			if err := GetDefaultShimManager().RestoreLegacyShimContext(ctx, m.customPath("app")); err != nil {
				return err
			}
		}
		if err := m.applyEndpointIfTarget(ctx, hostType, 0, hasTarget); err != nil {
			return err
		}
	}
	store := GetDefaultOwnershipStore()

	switch hostType {
	case model.HostTypeApp:
		if err := store.DisableEnvironment(model.HostTypeApp); err != nil {
			return err
		}
		return store.DisableLaunchIntegration(model.HostTypeApp)

	case model.HostTypeExtension, model.HostTypeVSCode:
		settingsFile, err := hostSettingsPath(model.HostTypeExtension)
		if err != nil {
			return err
		}
		if err := store.DisableExtension(settingsFile); err != nil {
			return err
		}
		if err := store.DisableEnvironment(model.HostTypeExtension); err != nil {
			return err
		}

		return nil

	case model.HostTypeCLI:
		if err := UninstallCliLauncher(); err != nil {
			return err
		}
		if err := store.DisableEnvironment(model.HostTypeCLI); err != nil {
			return err
		}
		return store.DisableLaunchIntegration(model.HostTypeCLI)

	case model.HostTypeIDE:
		settingsFile, err := hostSettingsPath(model.HostTypeIDE)
		if err != nil {
			return err
		}
		var restoreErr error
		if proxyPort > 0 {
			restoreErr = store.DisconnectIde(settingsFile, proxyPort)
		} else {
			restoreErr = store.DisableIde(settingsFile)
		}
		if restoreErr != nil {
			return restoreErr
		}
		if err := store.DisableLaunchIntegration(model.HostTypeIDE); err != nil {
			return err
		}
		if err := store.DisableEnvironment(model.HostTypeIDE); err != nil {
			return err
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
	out, err := runProbeCommand(context.Background(), "pgrep", "-f", name)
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
	fileSig string
	at      time.Time
}

var (
	cliVersionMu    sync.Mutex
	cliVersionCache = make(map[string]cliVersionEntry)
)

func clearCliVersionCache() {
	cliVersionMu.Lock()
	clear(cliVersionCache)
	cliVersionMu.Unlock()
}

func statCliSignature(cliPath string) (string, bool) {
	linfo, err := os.Lstat(cliPath)
	if err != nil {
		return "", false
	}
	sig := fmt.Sprintf("%d:%d", linfo.ModTime().UnixNano(), linfo.Size())
	if linfo.Mode()&os.ModeSymlink != 0 {
		if resolved, err := filepath.EvalSymlinks(cliPath); err == nil {
			if tinfo, err := os.Stat(resolved); err == nil {
				sig += fmt.Sprintf("|%s:%d:%d", resolved, tinfo.ModTime().UnixNano(), tinfo.Size())
			}
		}
	}
	return sig, true
}

// readCliVersion 读取 CLI 可执行文件的真实版本号。
//
// 解析失败或命令超时返回空串，由前端隐藏版本徽章；
// 严禁回退硬编码版本（历史上曾固定为 1.3.3）。
func readCliVersion(cliPath string) string {
	return readCliVersionContext(context.Background(), cliPath)
}

func readCliVersionContext(ctx context.Context, cliPath string) string {
	cliPath = strings.TrimSpace(cliPath)
	if cliPath == "" {
		return ""
	}

	sig, sigOK := statCliSignature(cliPath)
	cliVersionMu.Lock()
	if entry, ok := cliVersionCache[cliPath]; ok && sigOK && entry.fileSig == sig && time.Since(entry.at) < cliVersionCacheTTL {
		version := entry.version
		cliVersionMu.Unlock()
		return version
	}
	cliVersionMu.Unlock()

	version := probeCliVersionContext(ctx, cliPath)
	if ctx.Err() != nil {
		return ""
	}

	if version != "" && sigOK {
		cliVersionMu.Lock()
		cliVersionCache[cliPath] = cliVersionEntry{version: version, fileSig: sig, at: time.Now()}
		cliVersionMu.Unlock()
	}
	return version
}

// probeCliVersion 执行 `<cli> --version` 并提取首个语义化版本号。
func probeCliVersion(cliPath string) string {
	return probeCliVersionContext(context.Background(), cliPath)
}

func probeCliVersionContext(parent context.Context, cliPath string) string {
	// Batch entries require a shell; detection never executes their source through CMD.
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(cliPath), ".cmd") {
		return ""
	}
	ctx, cancel := context.WithTimeout(parent, 1500*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, cliPath, "--version")
	hideWindow(cmd)
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.CombinedOutput()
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

	if fi, err := os.Stat(appPath); err == nil && !fi.IsDir() {
		appPath = filepath.Dir(appPath)
		for dir := appPath; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if strings.HasSuffix(strings.ToLower(dir), ".app") {
				appPath = dir
				break
			}
		}
	}
	// 1. macOS Contents/Info.plist 优先
	if ver := readMacAppVersion(appPath); ver != "" {
		return ver
	}

	// 2. 解包 Electron 应用：resources/app/package.json
	packageJsonCandidates := []string{
		filepath.Join(appPath, "resources/app/package.json"),
		filepath.Join(appPath, "_/resources/app/package.json"),
		filepath.Join(appPath, "Contents/Resources/app/package.json"),
	}
	if filepath.Base(appPath) == "_" {
		packageJsonCandidates = append(packageJsonCandidates, filepath.Join(filepath.Dir(appPath), "resources/app/package.json"))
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

	// Windows 的 Electron 安装把 App 清单打在 app.asar 里，没有解包的
	// resources/app/package.json。这里的版本号是界面版本栏与更新检查
	// （HostVersionChecker 的当前版本）的唯一来源，取不到就只剩空串。
	asarCandidates := []string{
		filepath.Join(appPath, "resources/app.asar"),
		filepath.Join(appPath, "_/resources/app.asar"),
		filepath.Join(appPath, "Contents/Resources/app.asar"),
	}
	for _, p := range asarCandidates {
		if version := readASARPackageVersion(p); version != "" {
			return version
		}
	}
	return ""
}

func readASARPackageVersion(asarPath string) string {
	file, err := os.Open(asarPath)
	if err != nil {
		return ""
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.Size() < 16 {
		return ""
	}
	var prefix [16]byte
	if _, err := file.ReadAt(prefix[:], 0); err != nil {
		return ""
	}
	// 头部是 Chromium Pickle 嵌套结构：
	//
	//	[0:4]   外层 pickle 载荷长度（恒为 4）
	//	[4:8]   头部 pickle 总长度，含自身 4 字节长度字段、字符串长度字段与 4 字节对齐填充
	//	[8:12]  头部 pickle 载荷长度
	//	[12:16] JSON 长度
	//	[16:..] JSON
	//
	// JSON 长度不是 4 的倍数时尾部会补 NUL 对齐，因此数据段起点必须由
	// “8 + 头部 pickle 总长度”推算，不能用 16 + JSON 长度。Windows 版
	// Antigravity 的头部 JSON 长度为 285058（%4 == 2，补 2 字节），用后者会让
	// dataOffset 提前 2 字节，JSON 解析失败并静默返回空版本号。
	headerSize := int64(binary.LittleEndian.Uint32(prefix[12:16]))
	pickleSize := int64(binary.LittleEndian.Uint32(prefix[4:8]))
	const maxASARHeaderSize = 32 << 20
	if headerSize <= 0 || headerSize > maxASARHeaderSize {
		return ""
	}
	dataStart := 8 + pickleSize
	if dataStart < 16+headerSize || dataStart > info.Size() {
		return ""
	}

	headerData := make([]byte, headerSize)
	if _, err := file.ReadAt(headerData, 16); err != nil {
		return ""
	}
	var header struct {
		Files map[string]struct {
			Size   int64  `json:"size"`
			Offset string `json:"offset"`
		} `json:"files"`
	}
	if err := json.Unmarshal(headerData, &header); err != nil {
		return ""
	}
	entry, ok := header.Files["package.json"]
	if !ok || entry.Size <= 0 || entry.Size > 1<<20 {
		return ""
	}
	offset, err := strconv.ParseInt(entry.Offset, 10, 64)
	if err != nil || offset < 0 {
		return ""
	}
	dataOffset := dataStart + offset
	if offset > info.Size()-dataStart || entry.Size > info.Size()-dataOffset {
		return ""
	}
	packageData := make([]byte, entry.Size)
	if _, err := file.ReadAt(packageData, dataOffset); err != nil {
		return ""
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(packageData, &pkg); err != nil {
		return ""
	}
	return strings.TrimSpace(pkg.Version)
}

// readVsCodeExtensionVersion 探测官方 Antigravity VS Code 扩展插件的版本号。
//
// 遍历 VS Code Stable / Insiders 扩展目录及显式自定义路径，匹配 google.google-antigravity*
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
		)
	}
	if userProfile := os.Getenv("USERPROFILE"); userProfile != "" && userProfile != home {
		candidateDirs = append(candidateDirs,
			filepath.Join(userProfile, ".vscode/extensions"),
			filepath.Join(userProfile, ".vscode-insiders/extensions"),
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

		bestVersion := ""
		for _, extDir := range matched {
			ver := ""
			pkgPath := filepath.Join(extDir, "package.json")
			if data, err := os.ReadFile(pkgPath); err == nil {
				var pkg struct {
					Version string `json:"version"`
				}
				if err := json.Unmarshal(data, &pkg); err == nil && pkg.Version != "" {
					ver = strings.TrimSpace(pkg.Version)
				}
			}
			// 回退：从目录名提取 (e.g. google.google-antigravity-1.8.0)
			if ver == "" {
				base := filepath.Base(extDir)
				if strings.HasPrefix(base, "google.google-antigravity-") {
					ver = strings.TrimSpace(strings.TrimPrefix(base, "google.google-antigravity-"))
				}
			}
			if ver != "" && (bestVersion == "" || update.IsNewer(ver, bestVersion)) {
				bestVersion = ver
			}
		}
		if bestVersion != "" {
			return bestVersion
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
	endpoint, ok := extractJetskiEndpoint(string(data))
	return ok && port > 0 && port <= 65535 && endpoint == fmt.Sprintf("http://127.0.0.1:%d", port)
}

func checkProxyInCliSettings(file string, port int) bool {
	data, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	expected := fmt.Sprintf("127.0.0.1:%d", port)
	return strings.Contains(string(data), expected)
}
