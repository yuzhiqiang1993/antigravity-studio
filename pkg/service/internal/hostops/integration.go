package hostops

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
)

func (s *Service) currentHostRunningPIDs(ctx context.Context, ht model.HostType) (bool, []int) {
	norm := model.NormalizeCoreHostType(ht)
	if norm == "" || norm == model.HostTypeCLI {
		return false, nil
	}
	if s.Manager != nil {
		pidHost := ht
		if norm == model.HostTypeExtension {
			pidHost = model.HostTypeExtension
		}
		if pids, err := s.Manager.FindHostPIDsContext(ctx, pidHost); err == nil {
			pids = hostroute.CloneSortedPIDs(pids)
			return len(pids) > 0, pids
		}
	}
	for _, h := range s.Supervisor.ReadOnlyObserved() {
		if model.NormalizeCoreHostType(h.Type) == norm {
			pids := hostroute.CloneSortedPIDs(h.PIDs)
			return h.IsRunning || len(pids) > 0, pids
		}
	}
	return false, nil
}

// HUD 保留请求传入的宿主标识，事件使用归一化后的标识。
func (s *Service) publishRoute(requested model.HostType, res *model.HostProxyToggleResult, running bool, port int) {
	s.HUD.MarkHostIntegrationState(requested, res.IntegrationState, s.Proxy, s.CDP)
	if s.Emit != nil {
		s.Emit(model.HostStatusEvent{
			HostType: res.HostType, IsRunning: running, IntegrationState: string(res.IntegrationState),
			RuntimeRouteState: string(res.RuntimeRouteState), RestartRequired: res.RestartRequired,
			PassthroughActive: res.PassthroughActive, Port: port,
		})
	}
}

// InjectHostProxy 注入宿主代理配置，并返回本次对运行中宿主的实际生效方式（热切换或待重启生效）。
func (s *Service) InjectHostProxy(hostType string) (*model.HostProxyToggleResult, error) {
	start := time.Now()
	port := s.GatewayPort()
	ctx := s.Tasks.OperationContext()
	log.Printf("[Host] inject started host=%s port=%d", hostType, port)
	s.syncPaths()
	hotRPC, err := s.Manager.InjectProxyWithDeliveryContext(ctx, model.HostType(hostType), port)
	if err != nil {
		log.Printf("[Host] inject host=%s port=%d elapsed=%s err=%v", hostType, port, time.Since(start).Round(time.Millisecond), err)
		return nil, err
	}

	norm := model.NormalizeCoreHostType(hostType)
	s.Routes.SetManaged(norm, true)
	running, pids := s.currentHostRunningPIDs(ctx, model.HostType(hostType))

	res := &model.HostProxyToggleResult{
		HostType:           norm,
		IntegrationState:   model.IntegrationManaged,
		RuntimeRouteState:  model.HostRuntimeRouteManaged,
		CanOneClickRestart: norm != "" && norm != model.HostTypeCLI,
	}
	switch {
	case norm == model.HostTypeCLI || !running:
		s.Routes.ClearPendingRestart(norm)
		res.Effect = model.HostToggleEffectConfiguredOffline
	case hotRPC:
		s.Routes.RecordHotRPC(norm, true, port, pids)
		res.Effect = model.HostToggleEffectHotRPC
	case s.Routes.IsGatewayRouted(norm, port, pids):
		s.Routes.ClearPendingRestart(norm)
		res.Effect = model.HostToggleEffectHotManaged
	default:
		s.Routes.MarkPendingRestart(norm)
		res.RuntimeRouteState = model.HostRuntimeRouteRestartRequired
		res.Effect = model.HostToggleEffectRestartRequired
		res.RestartRequired = true
	}

	s.publishRoute(model.HostType(hostType), res, running, port)
	log.Printf("[Host] inject host=%s port=%d effect=%s restart=%v elapsed=%s", hostType, port, res.Effect, res.RestartRequired, time.Since(start).Round(time.Millisecond))
	return res, nil
}

// RestoreHostProxy 恢复宿主为直连；若进程仍经由本网关路由则立即切入透明直通实现热生效。
func (s *Service) RestoreHostProxy(hostType string) (*model.HostProxyToggleResult, error) {
	start := time.Now()
	port := s.GatewayPort()
	ctx := s.Tasks.OperationContext()
	log.Printf("[Host] restore started host=%s port=%d", hostType, port)
	s.syncPaths()
	hotRPC, err := s.Manager.RestoreProxyWithDeliveryContext(ctx, model.HostType(hostType), port)
	if err != nil {
		log.Printf("[Host] restore host=%s port=%d elapsed=%s err=%v", hostType, port, time.Since(start).Round(time.Millisecond), err)
		return nil, err
	}

	norm := model.NormalizeCoreHostType(hostType)
	s.Routes.SetManaged(norm, false)
	running, pids := s.currentHostRunningPIDs(ctx, model.HostType(hostType))

	res := &model.HostProxyToggleResult{
		HostType:           norm,
		IntegrationState:   model.IntegrationDirect,
		RuntimeRouteState:  model.HostRuntimeRouteDirect,
		CanOneClickRestart: norm != "" && norm != model.HostTypeCLI,
	}
	switch {
	case !running:
		res.Effect = model.HostToggleEffectDirect
	case hotRPC:
		s.Routes.RecordHotRPC(norm, false, port, pids)
		res.Effect = model.HostToggleEffectHotRPC
	case s.Routes.IsGatewayRouted(norm, port, pids):
		res.RuntimeRouteState = model.HostRuntimeRouteDirectPassthrough
		res.Effect = model.HostToggleEffectHotPassthrough
		res.PassthroughActive = true
	default:
		res.RuntimeRouteState = model.HostRuntimeRouteRestartRequired
		res.Effect = model.HostToggleEffectRestartRequired
		res.RestartRequired = true
	}

	s.publishRoute(model.HostType(hostType), res, running, port)
	log.Printf("[Host] restore host=%s port=%d effect=%s passthrough=%v elapsed=%s", hostType, port, res.Effect, res.PassthroughActive, time.Since(start).Round(time.Millisecond))
	return res, nil
}

// ControlHostProcess 真实启动、终止或重启宿主进程
func (s *Service) ControlHostProcess(hostType string, action string) (*model.HostControlResult, error) {
	start := time.Now()
	pm := s.Processes
	hostroute.SyncLaunchConfig(pm, s.Config)
	res, err := pm.ControlHostProcessContext(s.Tasks.OperationContext(), model.HostType(hostType), action)
	var observedRunning bool
	var observedPIDs []int
	if err == nil {
		norm := model.NormalizeCoreHostType(hostType)
		port := s.GatewayPort()
		switch action {
		case "start", "launch", "restart":
			s.Routes.RecordLaunched(norm, s.Routes.IsManaged(norm), port)
		case "stop", "terminate":
			s.Routes.RecordStopped(norm)
		}
		if s.Manager != nil {
			s.Manager.InvalidateDetectCache()
			status := s.Manager.DetectHost(model.HostType(hostType), port)
			observedRunning = status.IsRunning
			observedPIDs = status.PIDs
			s.Routes.EnrichSingle(&status, port)
			s.HUD.RecordObservedHostStatuses([]model.HostDetailedStatus{status}, s.Proxy, s.CDP)
			if s.Emit != nil {
				s.Emit(StatusEvent(status, port))
			}
		}
	}
	log.Printf("[Host] control host=%s action=%s running=%v pids=%v elapsed=%s err=%v", hostType, action, observedRunning, observedPIDs, time.Since(start).Round(time.Millisecond), err)
	return res, err
}

// ClearHostLocalGeminiApiKey 显式清除宿主（当前支持 Antigravity App）的本地 Gemini API Key（运行中 LS + 系统凭据），并刷新宿主状态。
func (s *Service) ClearHostLocalGeminiApiKey(hostType string) error {
	if s.Manager == nil {
		return errors.New("宿主管理器不可用")
	}
	s.syncPaths()
	ctx := s.Tasks.OperationContext()
	if err := s.Manager.ClearLocalGeminiAPIKeyContext(ctx, model.HostType(hostType)); err != nil {
		return err
	}
	port := s.GatewayPort()
	status, err := s.Manager.DetectHostContext(ctx, model.HostType(hostType), port)
	if err != nil && !host.IsOnlyHostAccountProbeError(err) {
		return err
	}
	s.Routes.EnrichSingle(&status, port)
	s.Merge([]model.HostDetailedStatus{status})
	s.HUD.RecordObservedHostStatuses([]model.HostDetailedStatus{status}, s.Proxy, s.CDP)
	if s.Emit != nil {
		s.Emit(StatusEvent(status, port))
	}
	if status.LocalGeminiApiKeyActive {
		return errors.New("仍检测到本地 Gemini API Key，请在宿主的 Manage API Key 中检查")
	}
	return nil
}

// MigrateSharedHostEnvironment 仅按已有 ownership 收据安全恢复本应用托管的环境变量。
func (s *Service) MigrateSharedHostEnvironment() error {
	store := s.Ownership
	err := store.MigrateLegacyEnvironment()
	if err == nil && s.Emit != nil {
		s.Emit(model.HostStatusEvent{
			HostType:         "env",
			IntegrationState: "MIGRATED",
			Port:             s.GatewayPort(),
		})
	}
	return err
}

// ObserveTraffic 使用网关看到的真实请求确认热接管，无变化时不重复广播。
func (s *Service) ObserveTraffic(hostType model.HostType) {
	port := s.GatewayPort()
	if !s.Routes.ObserveGatewayTraffic(hostType, port) {
		return
	}
	if s.Manager != nil {
		s.Manager.InvalidateDetectCache()
	}
	if s.Emit != nil {
		s.Emit(model.HostStatusEvent{
			HostType: hostType, IsRunning: true, IntegrationState: model.IntegrationManaged,
			RuntimeRouteState: model.HostRuntimeRouteManaged, Port: port,
		})
	}
}
