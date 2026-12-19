package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestGetHostsContextFallsBackToObservedSnapshotOnEmptyError(t *testing.T) {
	t.Cleanup(network.ResetCloudCodeHostProfilesForTest)

	hm := host.NewTestHostManager(ownership.NewHostOwnershipStore(t.TempDir()), time.Minute, func(context.Context) ([]host.ProcessSnapshot, error) {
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
