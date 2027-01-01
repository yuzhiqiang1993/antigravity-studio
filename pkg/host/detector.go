package host

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type HostManager struct {
	lsPorts          languageServerPorts
	cliVersionMu     sync.Mutex
	cliVersionCache  map[string]cliVersionEntry
	binaryBuildMu    sync.Mutex
	binaryBuildCache map[string]binaryBuildCacheEntry

	adminSettingsPath string
	autoCheckVersions bool
	gemini            localGeminiCredentials
	lsClient          *http.Client
	shimManager       AppHostShimManager
	probe             *ProcessProbe
	connectRPCHandler *ConnectRPCHandler
	versionChecker    *HostVersionChecker
	ownershipStore    *ownership.HostOwnershipStore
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
	detectFlightMu        sync.Mutex
	detectFlights         map[detectFlightKey]*detectAllFlight

	// observedEmailProvider 提供由本地网关或切号事务观测到的宿主运行态邮箱；
	// 仅在宿主运行中且 LS 无命令行 CSRF 令牌（如 Antigravity 2.34+）时作回退。
	observedEmailMu       sync.RWMutex
	observedEmailProvider func(model.HostType) string

	// scanProcessesHook 供测试替换进程表扫描，用于断言单次探测只扫描一次。
	scanProcessesHook func(ctx context.Context) ([]ProcessSnapshot, error)
}

// SetObservedHostEmailProvider 注入宿主运行态观测邮箱提供者，并刷新探测缓存。
func (m *HostManager) SetObservedHostEmailProvider(provider func(model.HostType) string) {
	if m == nil {
		return
	}
	m.observedEmailMu.Lock()
	m.observedEmailProvider = provider
	m.observedEmailMu.Unlock()
	m.InvalidateDetectCache()
}

func (m *HostManager) observedHostEmail(hostType model.HostType) string {
	if m == nil {
		return ""
	}
	m.observedEmailMu.RLock()
	provider := m.observedEmailProvider
	m.observedEmailMu.RUnlock()
	if provider == nil {
		return ""
	}
	email := strings.TrimSpace(provider(hostType))
	if !model.IsValidAccountEmail(email) {
		return ""
	}
	return email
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

func NewHostManager(receipts *ownership.HostOwnershipStore, onVersionUpdate ...func(hostKey string, info model.HostVersionInfo)) *HostManager {
	m := &HostManager{
		lsClient:          newLanguageServerClient(lsProbeTimeout),
		ownershipStore:    receipts,
		probe:             NewProcessProbe(),
		connectRPCHandler: NewConnectRPCHandler(),
		versionChecker:    NewHostVersionChecker(onVersionUpdate...),
		customPaths:       make(map[string]string),
		detectTTL:         defaultDetectCacheTTL,
	}
	m.connectRPCHandler.configuredEditors = m.configuredEditorExecutables
	return m
}

// EnableSystemProbes 由桌面装配显式开启系统策略读取和外网版本检查。
func (m *HostManager) EnableSystemProbes() {
	m.autoCheckVersions = true
	m.adminSettingsPath = antigravityAdminSettingsPath()
}

// SetProcessScanner 在启动后台任务前注入进程扫描器，供宿主探测、RPC 和 CDP 共用。
// 传入 nil 恢复默认的系统扫描。
func (m *HostManager) SetProcessScanner(scan func(context.Context) ([]ProcessSnapshot, error)) {
	m.scanProcessesHook = scan
	if m.connectRPCHandler != nil {
		m.connectRPCHandler.scanProcesses = scan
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

func resolveCustomHostExecutable(custom string, hostType model.HostType) (normalizedExe string, resolvedExe string, ok bool) {
	if custom == "" {
		return "", "", false
	}
	installation, err := normalizeHostInstallation(custom, runtime.GOOS, hostType)
	if err != nil {
		return "", "", false
	}
	executable, err := filepath.EvalSymlinks(installation.Executable)
	if err != nil {
		return "", "", false
	}
	return installation.Executable, executable, true
}

// 返回授权匹配用的真实可执行路径，以及供 Darwin 探针定位候选进程的路径线索。
func configuredHostExecutables(paths map[string]string) (map[model.HostType]string, []string) {
	if len(paths) == 0 {
		return nil, nil
	}
	configured := make(map[model.HostType]string)
	var candidates []string
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeCLI} {
		custom := strings.TrimSpace(paths[string(hostType)])
		if custom == "" && hostType == model.HostTypeExtension {
			custom = strings.TrimSpace(paths[string(model.HostTypeVSCode)])
		}
		if normalizedExe, executable, ok := resolveCustomHostExecutable(custom, hostType); ok {
			configured[hostType] = executable
			candidates = append(candidates, custom, normalizedExe, executable)
		}
	}
	return configured, candidates
}

// VersionKey 让 VS Code 与扩展共用版本缓存键。
func VersionKey(hostType model.HostType) string {
	if hostType == model.HostTypeVSCode {
		return model.HostTypeExtension
	}
	return string(hostType)
}

func (m *HostManager) configuredEditorExecutables() map[model.HostType]string {
	configured := make(map[model.HostType]string)
	for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeExtension} {
		custom := m.customPath(string(hostType))
		if custom == "" && hostType == model.HostTypeExtension {
			custom = m.customPath(string(model.HostTypeVSCode))
		}
		if _, executable, ok := resolveCustomHostExecutable(custom, hostType); ok {
			configured[hostType] = executable
		}
	}
	return configured
}

// CustomPath 线程安全地读取指定宿主的自定义安装路径。
func (m *HostManager) CustomPath(hostType string) string {
	return m.customPath(hostType)
}

// ScanProcessesContext 优先使用测试注入的进程扫描钩子，否则执行系统进程表扫描。
func (m *HostManager) ScanProcessesContext(ctx context.Context) ([]ProcessSnapshot, error) {
	if m != nil && m.scanProcessesHook != nil {
		return m.scanProcessesHook(ctx)
	}
	return NewProcessProbe().ScanProcesses(ctx)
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

// InvalidateDetectCache 丢弃宿主探测缓存。
// 注入、还原或自定义路径变化后调用，保证界面立即回显真实状态。
func (m *HostManager) InvalidateDetectCache() {
	m.detectCacheGeneration.Add(1)
	m.clearCliVersionCache()
	m.clearBinaryBuildCache()
}

func (m *HostManager) DetectAllContext(ctx context.Context, actualPort int) ([]model.HostDetailedStatus, error) {
	return m.detectAllContext(ctx, actualPort, false)
}

func (m *HostManager) DetectAllFreshContext(ctx context.Context, actualPort int) ([]model.HostDetailedStatus, error) {
	return m.detectAllContext(ctx, actualPort, true)
}

func (m *HostManager) detectAllContext(ctx context.Context, actualPort int, fresh bool) ([]model.HostDetailedStatus, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if fresh {
		return m.detectAllLockedContext(ctx, actualPort, true)
	}
	return m.detectAllSharedContext(ctx, actualPort)
}

func (m *HostManager) detectAllLockedContext(ctx context.Context, actualPort int, fresh bool) ([]model.HostDetailedStatus, error) {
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
		m.clearCliVersionCache()
		m.clearBinaryBuildCache()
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
	if onlyHostAccountProbeErrors(scan.err) && m.versionChecker != nil && m.autoCheckVersions {
		versions := make(map[string]string, len(results))
		for _, r := range results {
			versions[VersionKey(r.Type)] = r.Version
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
