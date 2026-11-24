package host

import (
	"context"
	_ "embed"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ComposerHUDJS 保存编译期嵌入的 Composer HUD 注入脚本源码，供 pkg/host/cdp 使用。
//
//go:embed composer_hud.js
var ComposerHUDJS string

// 根包向外部包（main / pkg/service）及子包维持的最小稳定导出契约。

type (
	HostOwnershipStore          = ownership.HostOwnershipStore
	SQLiteStateDbInjector       = statedb.SQLiteStateDbInjector
	ProtobufCodec               = statedb.ProtobufCodec
	ProtoField                  = statedb.ProtoField
	StateRefCache               = statedb.StateRefCache
	StateRefCacheEntry          = statedb.StateRefCacheEntry
	HostSessionReferencesResult = statedb.HostSessionReferencesResult
	HostInstallation            = hostInstallation
	HostScan                    = hostScan
	ContextMutex                = contextMutex
	ProcessIdentity             = processIdentity
)

const (
	ReceiptSchemaVersion = ownership.ReceiptSchemaVersion
	EnvironmentKey       = ownership.EnvironmentKey
	IdeSettingKey        = ownership.IdeSettingKey
	ExtensionStudioKey   = ownership.ExtensionStudioKey

	MaxSessionStateBytes = statedb.MaxSessionStateBytes
	MaxSessionStateTotal = statedb.MaxSessionStateTotal
	MaxSessionWorkspaces = statedb.MaxSessionWorkspaces
	LayoutKeyPrefix      = statedb.LayoutKeyPrefix
)

var (
	NewHostOwnershipStore            = ownership.NewHostOwnershipStore
	GetDefaultOwnershipStore         = ownership.GetDefaultOwnershipStore
	SetDefaultOwnershipStoreForTest  = ownership.SetDefaultOwnershipStoreForTest
	SetSystemEnvHooksForTest         = ownership.SetSystemEnvHooksForTest
	SetSystemEnvironmentHooksForTest = ownership.SetSystemEnvironmentHooksForTest

	NewSQLiteStateDbInjector      = statedb.NewSQLiteStateDbInjector
	ResolveStateDbPath            = statedb.ResolveStateDbPath
	CollectHostStateReferences    = statedb.CollectHostStateReferences
	RewriteSessionRawSummaryTitle = statedb.RewriteSessionRawSummaryTitle

	ResolveHostInstallation      = resolveHostInstallation
	ReadVsCodeExtensionVersion   = readVsCodeExtensionVersion
	ResolveProcessAncestry       = resolveProcessAncestry
	ContainsPort                 = containsPort
	HostTypeLabel                = hostTypeLabel
	LogProbeError                = logProbeError
	ClearLanguageServerPortCache = clearLanguageServerPortCache
	OnlyHostAccountProbeErrors   = onlyHostAccountProbeErrors
)

// NewTestProcessIdentity 构造供跨包单元测试使用的进程标识。
func NewTestProcessIdentity(path string, start uint64) ProcessIdentity {
	return processIdentity{path: path, start: start}
}

// NewTestProcessSnapshotFull 构造包含启动时间戳的进程快照供测试使用。
func NewTestProcessSnapshotFull(pid int, commandLine, executablePath string, startTime uint64, ppid ...int) ProcessSnapshot {
	snap := ProcessSnapshot{
		PID:            pid,
		Executable:     executablePath,
		CommandLine:    commandLine,
		executablePath: executablePath,
		startTime:      startTime,
	}
	if len(ppid) > 0 {
		snap.PPID = ppid[0]
	}
	return snap
}

// ProcessIdentityForSnapshot 返回进程快照对应的身份标识供测试二次校验使用。
func ProcessIdentityForSnapshot(p ProcessSnapshot) ProcessIdentity {
	return processIdentity{path: p.executablePath, start: p.startTime}
}

// ExecutablePath 返回已验证的进程可执行路径。
func (p ProcessSnapshot) ExecutablePath() string {
	return p.executablePath
}

// BumpStartForTest 返回启动时间加 1 的进程标识副本，用于模拟 PID 复用。
func (i ProcessIdentity) BumpStartForTest() ProcessIdentity {
	i.start++
	return i
}

// SetControllerAndScannerForTest 替换测试使用的进程控制器或扫描函数（传 nil 表示不改动对应项）。
func (m *ProcessManager) SetControllerAndScannerForTest(controller HostProcessController, scan func(context.Context) ([]ProcessSnapshot, error)) {
	if controller != nil {
		m.controller = controller
	}
	if scan != nil {
		m.scanProcesses = scan
	}
}

// NewHostAccountProbeError 构造账号探测异常供跨包测试使用。
func NewHostAccountProbeError(err error) error {
	return &hostAccountProbeError{err}
}

// NewTestHostManager 构造带自定义扫描函数和 TTL 的宿主管理器供跨包测试使用。
func NewTestHostManager(ttl time.Duration, scanner func(context.Context) ([]ProcessSnapshot, error)) *HostManager {
	return &HostManager{
		detectTTL:         ttl,
		scanProcessesHook: scanner,
	}
}

// SeedDetectCacheForTest 向探测缓存注入快照与可选错误供测试使用。
func (m *HostManager) SeedDetectCacheForTest(port int, results []model.HostDetailedStatus, err error) {
	m.detectMu.Lock()
	defer m.detectMu.Unlock()
	if m.detectCache == nil {
		m.detectCache = make(map[int]detectCacheEntry)
	}
	m.detectCache[port] = detectCacheEntry{
		at:         time.Now(),
		results:    results,
		err:        err,
		generation: m.detectCacheGeneration.Load(),
	}
}

// NewProcessManager 创建独立的进程生命周期管理器，并可选注入宿主接管仓储。
func NewProcessManager(ownershipStores ...*HostOwnershipStore) *ProcessManager {
	pm := &ProcessManager{
		probe:       NewProcessProbe(),
		controller:  NewProcessController(),
		customPaths: make(map[string]string),
	}
	if len(ownershipStores) > 0 && ownershipStores[0] != nil {
		pm.ownershipStore = ownershipStores[0]
	}
	return pm
}

// SetOwnershipStore 显式注入宿主接管仓储。
func (m *ProcessManager) SetOwnershipStore(store *HostOwnershipStore) {
	if m == nil {
		return
	}
	m.ownershipStore = store
}

func (m *ProcessManager) ownership() *HostOwnershipStore {
	if m != nil && m.ownershipStore != nil {
		return m.ownershipStore
	}
	return GetDefaultOwnershipStore()
}

// CustomPathsCopy 返回自定义安装路径映射的安全副本。
func (m *ProcessManager) CustomPathsCopy() map[string]string {
	m.customPathsMu.RLock()
	defer m.customPathsMu.RUnlock()
	copied := make(map[string]string, len(m.customPaths))
	for k, v := range m.customPaths {
		copied[k] = v
	}
	return copied
}

// NewTestProcessManager 构造注入测试钩子的 ProcessManager。
func NewTestProcessManager(
	controller HostProcessController,
	scan func(context.Context) ([]ProcessSnapshot, error),
	verify func(int) (ProcessIdentity, error),
	launch ...func(context.Context, model.HostType) error,
) *ProcessManager {
	pm := &ProcessManager{
		controller:    controller,
		scanProcesses: scan,
		verifyProcess: verify,
	}
	if len(launch) > 0 {
		pm.launchHostHook = launch[0]
	}
	return pm
}

// SetVerifyProcessForTest 替换进程的二次校验钩子供测试使用。
func (m *ProcessManager) SetVerifyProcessForTest(fn func(int) (ProcessIdentity, error)) {
	m.verifyProcess = fn
}

// VerifyProcessFuncForTest 返回当前进程的二次校验钩子供测试保存和恢复。
func (m *ProcessManager) VerifyProcessFuncForTest() func(int) (ProcessIdentity, error) {
	return m.verifyProcess
}

// SetLaunchHostHookForTest 替换宿主启动钩子供测试使用。
func (m *ProcessManager) SetLaunchHostHookForTest(fn func(context.Context, model.HostType) error) {
	m.launchHostHook = fn
}

// FindSwitchHostProcessesContext 返回可安全控制的切号目标进程快照。
func (m *ProcessManager) FindSwitchHostProcessesContext(parent context.Context, hostType model.HostType) ([]ProcessSnapshot, error) {
	return m.findSwitchHostProcessesContext(parent, hostType)
}

// FindHostProcessesContext 返回匹配宿主的进程快照。
func (m *ProcessManager) FindHostProcessesContext(parent context.Context, hostType model.HostType) ([]ProcessSnapshot, error) {
	return m.findHostProcessesContext(parent, hostType)
}

// TerminateSwitchHostContext 优雅结束切号目标宿主进程并在需要时强杀。
func (m *ProcessManager) TerminateSwitchHostContext(ctx context.Context, hostType model.HostType) (bool, error) {
	return m.terminateSwitchHostContext(ctx, hostType)
}

// LaunchHostContext 启动指定宿主。
func (m *ProcessManager) LaunchHostContext(ctx context.Context, hostType model.HostType) error {
	return m.launchHostContext(ctx, hostType)
}

// ScanHostsContext 扫描所有已知宿主及其语言服务进程。
func (m *HostManager) ScanHostsContext(parent context.Context) (*HostScan, error) {
	return m.scanHostsContext(parent)
}

// ReadHostActiveEmailContext 从运行态语言服务读取当前登录邮箱。
func (m *HostManager) ReadHostActiveEmailContext(parent context.Context, hostType model.HostType, scan *HostScan) (*string, error) {
	return m.readHostActiveEmailContext(parent, hostType, scan)
}

// LockDetectForTest 获取探测互斥锁并返回解锁回调，供并发单测阻塞验证使用。
func (m *HostManager) LockDetectForTest() func() {
	m.detectMu.Lock()
	return m.detectMu.Unlock
}

// PidsFor 返回本次扫描中匹配指定宿主的进程 PID 列表。
func (s *HostScan) PidsFor(hostType model.HostType) []int {
	return s.pidsFor(hostType)
}
