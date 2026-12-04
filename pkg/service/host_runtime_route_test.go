package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func TestHostRuntimeRouteTrackerLifecycleAndPersistence(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), ".host_gateway_routes.json")
	tracker := &hostRuntimeRouteTracker{}
	tracker.Init(stateFile, nil)

	// 1. 外部直连启动的 App：点击接入但未观测走网关 -> 标记待重启生效。
	hosts := []model.HostDetailedStatus{{
		Type:             model.HostTypeApp,
		IsInstalled:      true,
		IsRunning:        true,
		PIDs:             []int{9101},
		IntegrationState: model.IntegrationManaged,
	}}
	tracker.MarkPendingRestart(model.HostTypeApp, []int{9101})
	tracker.EnrichAndSync(hosts, 8321)
	if !hosts[0].RestartRequired || hosts[0].RuntimeRouteState != model.HostRuntimeRouteRestartRequired {
		t.Fatalf("expected restart_required, got %+v", hosts[0])
	}

	// 2. 一旦网关收到来自该运行中宿主的真实流量，自动清除待重启并持久化路由。
	if cleared := tracker.ObserveGatewayTraffic(model.HostTypeApp, 8321); !cleared {
		t.Fatalf("expected ObserveGatewayTraffic to clear pending restart")
	}
	tracker.EnrichAndSync(hosts, 8321)
	if hosts[0].RestartRequired || hosts[0].RuntimeRouteState != model.HostRuntimeRouteManaged {
		t.Fatalf("expected managed after observed gateway traffic, got %+v", hosts[0])
	}

	// 3. 模拟 Studio 重启：从磁盘恢复持久化记录，若同 PID 仍运行应立即识别走网关。
	reloaded := &hostRuntimeRouteTracker{}
	reloaded.Init(stateFile, nil)
	if !reloaded.IsGatewayRouted(model.HostTypeApp, 8321, []int{9101}) {
		t.Fatalf("expected persisted gateway route to survive Studio restart for same PID")
	}

	// 4. 在 Studio 断开后，同 PID 进入透明直通态，网关放行透明直通，且下次接入可热恢复。
	reloaded.SetManaged(model.HostTypeApp, false)
	if !reloaded.IsHostDirectPassthrough(model.HostTypeApp) {
		t.Fatalf("expected IsHostDirectPassthrough=true after disconnect")
	}
	hosts[0].IntegrationState = model.IntegrationDirect
	reloaded.EnrichAndSync(hosts, 8321)
	if !hosts[0].PassthroughActive || hosts[0].RuntimeRouteState != model.HostRuntimeRouteDirectPassthrough {
		t.Fatalf("expected direct_passthrough state, got %+v", hosts[0])
	}

	// 5. 若进程被外部重启为新 PID（非 Studio 带接管启动），旧网关路由自动失效。
	hosts[0].PIDs = []int{9999}
	reloaded.EnrichAndSync(hosts, 8321)
	if hosts[0].PassthroughActive || hosts[0].RuntimeRouteState != model.HostRuntimeRouteDirect {
		t.Fatalf("expected replaced PID to clear passthrough state, got %+v", hosts[0])
	}
}

func TestGetHostsContextFallsBackToObservedSnapshotOnEmptyError(t *testing.T) {
	t.Cleanup(network.ResetCloudCodeHostProfilesForTest)

	hm := host.NewTestHostManager(time.Minute, func(context.Context) ([]host.ProcessSnapshot, error) {
		return nil, context.DeadlineExceeded
	})

	svc := &StudioService{
		hostManager: hm,
	}
	hm.SeedDetectCacheForTest(svc.gatewayPort(), nil, context.DeadlineExceeded)
	svc.hostRoutes.Init(filepath.Join(t.TempDir(), ".host_gateway_routes.json"), nil)
	svc.hostRoutes.SetManaged(model.HostTypeApp, false)
	cached := []model.HostDetailedStatus{{
		Type:             model.HostTypeApp,
		Name:             "Antigravity App",
		IsInstalled:      true,
		IntegrationState: model.IntegrationManaged,
	}}
	updateObservedHosts(svc, cached)

	got := getHostsContext(svc, context.Background(), false)
	if len(got) != 1 || got[0].Type != model.HostTypeApp || got[0].Name != "Antigravity App" {
		t.Fatalf("expected fallback to observed snapshot, got %+v", got)
	}
	if svc.hostRoutes.IsManaged(model.HostTypeApp) {
		t.Fatalf("fallback snapshot must not overwrite hostRoutes managed state")
	}

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if canceledGot := getHostsContext(svc, canceledCtx, false); len(canceledGot) != 0 {
		t.Fatalf("canceled context should not return fallback snapshot, got %+v", canceledGot)
	}
}
