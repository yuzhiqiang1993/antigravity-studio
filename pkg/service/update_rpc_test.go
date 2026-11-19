package service

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestUpdateSnapshotReadOnlyAndIgnoreClearsCache(t *testing.T) {
	cfgStore, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}

	canceled := false
	svc := &StudioService{
		configStore: cfgStore,
		updateRelease: &model.ReleaseInfo{
			TagName: "v99.0.0",
			HTMLURL: "https://example.invalid/releases/v99.0.0",
		},
		updateDownloadState: model.UpdateDownloadState{
			Status:        "downloading",
			ProgressRatio: 0.42,
		},
		updateCancel: func() {
			canceled = true
		},
	}

	// OpenUpdateDialog 设置待开窗标志，但 GetUpdateSnapshot 必须 100% 纯只读不消费它
	svc.OpenUpdateDialog()
	snap := svc.GetUpdateSnapshot()
	if snap.Release == nil || !snap.Release.HasUpdate || snap.Release.LatestVersion != "99.0.0" {
		t.Fatalf("expected cached release 99.0.0, got %+v", snap.Release)
	}
	if snap.DownloadState.Status != "downloading" {
		t.Fatalf("expected downloading state, got %+v", snap.DownloadState)
	}
	if !svc.ConsumePendingUpdateDialog() {
		t.Fatal("expected pendingOpenUpdateDialog to survive read-only GetUpdateSnapshot")
	}
	if svc.ConsumePendingUpdateDialog() {
		t.Fatal("expected ConsumePendingUpdateDialog to clear pending flag after first read")
	}

	// IgnoreUpdateVersion 应持久化忽略版本、取消在途下载、清空内存缓存与复位下载状态
	if err := svc.IgnoreUpdateVersion("v99.0.0"); err != nil {
		t.Fatalf("IgnoreUpdateVersion failed: %v", err)
	}
	if !canceled {
		t.Fatal("expected IgnoreUpdateVersion to cancel active download")
	}
	afterIgnore := svc.GetUpdateSnapshot()
	if afterIgnore.Release != nil {
		t.Fatalf("expected nil release after ignore, got %+v", afterIgnore.Release)
	}
	if afterIgnore.DownloadState.Status != "idle" {
		t.Fatalf("expected idle download state after ignore, got %+v", afterIgnore.DownloadState)
	}
}
