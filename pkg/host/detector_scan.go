package host

import (
	"context"
	"maps"
	"os"
	"runtime"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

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

	ownershipStore *ownership.HostOwnershipStore
}

func (s *hostScan) readExternalSystemUrl(ctx context.Context) (string, error) {
	store := ownership.GetDefaultOwnershipStore()
	if s != nil && s.ownershipStore != nil {
		store = s.ownershipStore
	}
	if s == nil {
		url, _, err := store.ReadExternalSystemUrlCheckedContext(ctx)
		return url, err
	}
	if !s.externalEnvRead {
		s.externalUrl, _, s.externalEnvErr = store.ReadExternalSystemUrlCheckedContext(ctx)
		s.externalEnvRead = true
	}
	return s.externalUrl, s.externalEnvErr
}

func (s *hostScan) readEnvironmentReceipt(store *ownership.HostOwnershipStore) (*model.EnvironmentReceipt, error) {
	if s == nil {
		return store.ReadEnvironmentReceipt()
	}
	if !s.envReceiptRead {
		s.envReceipt, s.envReceiptErr = store.ReadEnvironmentReceipt()
		s.envReceiptRead = true
	}
	return s.envReceipt, s.envReceiptErr
}

func (s *hostScan) readLaunchReceipt(store *ownership.HostOwnershipStore) (*model.LaunchReceipt, error) {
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
	if hostType != model.HostTypeExtension {
		return s.pidsByType[hostType]
	}
	editor := s.pidsByType[model.HostTypeVSCode]
	extension := s.pidsByType[model.HostTypeExtension]
	if len(editor) == 0 {
		return extension
	}
	if len(extension) == 0 {
		return editor
	}
	merged := make([]int, 0, len(extension)+len(editor))
	merged = append(merged, extension...)
	return append(merged, editor...)
}

func hostScanTimeout() time.Duration {
	if runtime.GOOS == "windows" {
		return windowsPowerShellScanTimeout + time.Second
	}
	return hostProbeCommandTimeout + time.Second
}

func (m *HostManager) scanHostsContext(parent context.Context) (*hostScan, error) {
	// 进程表扫描本身由 ScanProcesses 按平台收紧超时（Windows PowerShell 回退路径预算更宽裕）；
	// 这里只留比内层高 1s 的外层兜底，避免高负载下未等回退完成就被外层提前掐断。
	ctx, cancel := context.WithTimeout(parent, hostScanTimeout())
	defer cancel()

	m.customPathsMu.RLock()
	paths := maps.Clone(m.customPaths)
	m.customPathsMu.RUnlock()
	configured, candidates := configuredHostExecutables(paths)
	scanProcesses := m.scanProcessesHook
	if scanProcesses == nil {
		probe := m.probe
		if probe == nil {
			return &hostScan{
				ctx:            parent,
				pidsByType:     make(map[model.HostType][]int, 4),
				ownershipStore: m.ownership(),
			}, nil
		}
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
		ctx:            parent,
		pidsByType:     make(map[model.HostType][]int, 4),
		processes:      snapshots,
		ownershipStore: m.ownership(),
	}
	for _, snapshot := range snapshots {
		if snapshot.PID <= 0 {
			continue
		}
		if hostType, ok := scannedHostType(snapshot, configured); ok {
			scan.pidsByType[hostType] = append(scan.pidsByType[hostType], snapshot.PID)
		}
	}
	return scan, nil
}

// 已识别的宿主优先。仅在进程身份可信且唯一命中自定义可执行文件时回退。
func scannedHostType(snapshot ProcessSnapshot, configured map[model.HostType]string) (model.HostType, bool) {
	if hostType, ok := ClassifyHost(snapshot); ok {
		return hostType, true
	}
	if len(configured) == 0 || snapshot.PID == os.Getpid() || snapshot.executableUnverified || snapshot.startTimeUnverified || snapshot.startTime == 0 ||
		isStudioProcess(processExecutable(snapshot)) || isLanguageServerProcess(snapshot) || hasCommandFlag(snapshot.CommandLine, "--type") {
		return "", false
	}
	var matched model.HostType
	for hostType, executable := range configured {
		if !sameControlPath(snapshot.executablePath, executable) {
			continue
		}
		if matched != "" {
			return "", false
		}
		matched = hostType
	}
	if matched == model.HostTypeExtension {
		matched = model.HostTypeVSCode
	}
	return matched, matched != ""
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
