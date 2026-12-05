package host

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 根包向子包及外部服务暴露的宿主与进程操作契约类型及门面方法。

type (
	HostInstallation = hostInstallation
	HostScan         = hostScan
	ContextMutex     = contextMutex
	ProcessIdentity  = processIdentity
)

var (
	ResolveHostInstallation      = resolveHostInstallation
	ReadVsCodeExtensionVersion   = readVsCodeExtensionVersion
	ResolveProcessAncestry       = resolveProcessAncestry
	ContainsPort                 = containsPort
	HostTypeLabel                = hostTypeLabel
	LogProbeError                = logProbeError
	ClearLanguageServerPortCache = clearLanguageServerPortCache
	OnlyHostAccountProbeErrors   = onlyHostAccountProbeErrors
)

// ExecutablePath 返回已验证的进程可执行路径。
func (p ProcessSnapshot) ExecutablePath() string {
	return p.executablePath
}

// NewProcessManager 创建独立的进程生命周期管理器，并可选注入宿主接管仓储。
func NewProcessManager(ownershipStores ...*ownership.HostOwnershipStore) *ProcessManager {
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
func (m *ProcessManager) SetOwnershipStore(store *ownership.HostOwnershipStore) {
	if m == nil {
		return
	}
	m.ownershipStore = store
}

func (m *ProcessManager) ownership() *ownership.HostOwnershipStore {
	if m != nil && m.ownershipStore != nil {
		return m.ownershipStore
	}
	return ownership.GetDefaultOwnershipStore()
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

// PidsFor 返回本次扫描中匹配指定宿主的进程 PID 列表。
func (s *HostScan) PidsFor(hostType model.HostType) []int {
	return s.pidsFor(hostType)
}
