package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network/nodecheck"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/nodechecks"
)

// RunNodeCheckSupervisor 仅供桌面自启动的监护子进程使用，不注册为 RPC。
func RunNodeCheckSupervisor() bool { return nodecheck.RunSupervisor() }

func newNodeChecks(s *StudioService) nodechecks.Coordinator {
	return nodechecks.Coordinator{
		Tasks: &s.lifecycle, Paths: s.paths, Config: s.configStore, Clients: s.clientRegistry,
		Regions: &s.antigravityRegions, Window: s.window, GatewayPort: s.gatewayPort,
		Active: func() bool {
			return s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil && s.proxyServer.GetInFlightRegistry().ActiveCount() > 0
		},
		Emit: func(next model.NodeCheckSnapshot) {
			if s.eventBus != nil {
				emitToMainWindow(s.eventBus, MyGoEventNodeCheckProgress, next)
			}
		},
	}
}

// DiscoverNodeSources 只查找本机配置和内核，不执行内核或更新订阅。
func (s *StudioService) DiscoverNodeSources() model.NodeCheckSources {
	return s.nodeChecks.DiscoverNodeSources()
}

// SelectNodeConfig 通过系统选择器追加一个本地 YAML 配置。
func (s *StudioService) SelectNodeConfig() (*model.NodeCheckSource, error) {
	return s.nodeChecks.SelectNodeConfig()
}

// SelectNodeKernel 手选独立内核，直到用户开始体检才执行。
func (s *StudioService) SelectNodeKernel() (*model.NodeCheckKernel, error) {
	return s.nodeChecks.SelectNodeKernel()
}

// StartNodeCheck 从直连、本地配置或本机端口中选择一种检查，失败不切换出站方式。
func (s *StudioService) StartNodeCheck(req model.NodeCheckRequest) (model.NodeCheckSnapshot, error) {
	return s.nodeChecks.StartNodeCheck(req)
}

// CancelNodeCheck 只取消指定任务，待临时进程回收后发布终态。
func (s *StudioService) CancelNodeCheck(runID int64) model.NodeCheckSnapshot {
	return s.nodeChecks.CancelNodeCheck(runID)
}

// GetNodeCheckSnapshot 恢复当前任务或最近一次已完成并持久化的脱敏结果，不触发探测。
func (s *StudioService) GetNodeCheckSnapshot() model.NodeCheckSnapshot {
	return s.nodeChecks.GetNodeCheckSnapshot()
}
