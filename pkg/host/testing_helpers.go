package host

import (
	"context"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 供跨包单元测试（pkg/host/account、pkg/service 等）使用的可控测试钩子与桩构造器。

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
func NewTestHostManager(receipts *ownership.HostOwnershipStore, ttl time.Duration, scanner func(context.Context) ([]ProcessSnapshot, error)) *HostManager {
	return &HostManager{
		ownershipStore:    receipts,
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

// LockDetectForTest 获取探测互斥锁并返回解锁回调，供并发单测阻塞验证使用。
func (m *HostManager) LockDetectForTest() func() {
	m.detectMu.Lock()
	return m.detectMu.Unlock
}
