package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/update"
)

func TestUpdateSnapshotReadOnlyAndIgnoreClearsCache(t *testing.T) {
	cfgStore, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}

	canceled := false
	svc := &StudioService{
		configStore: cfgStore,
		updater: &updateManager{
			release: &model.ReleaseInfo{
				TagName: "v99.0.0",
				HTMLURL: "https://example.invalid/releases/v99.0.0",
			},
			downloadState: model.UpdateDownloadState{
				Status:        "downloading",
				ProgressRatio: 0.42,
			},
			cancel: func() {
				canceled = true
			},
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

func TestStartUpdateDownloadDoesNotDeadlock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfgStore, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}

	svc := &StudioService{
		configStore:     cfgStore,
		lifecycle:   serviceLifecycle{ctx: ctx, cancel: cancel},
		updater: &updateManager{
			downloader: update.NewDownloaderWithTransport(t.TempDir(), update.SignatureRequired, srv.Client().Transport),
			release: &model.ReleaseInfo{
				TagName: "v99.0.1",
				HTMLURL: srv.URL + "/releases/v99.0.1",
			},
			asset: &model.ReleaseAsset{
				Name:        "Antigravity-Studio-99.0.1.dmg",
				DownloadURL: srv.URL + "/download.dmg",
				SizeBytes:   128,
			},
		},
	}

	done := make(chan error, 1)
	go func() {
		done <- svc.StartUpdateDownload("v99.0.1")
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("StartUpdateDownload returned unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StartUpdateDownload deadlocked (likely re-entrant lifecycleMu lock)")
	}

	// 验证锁已正确释放且后台协程可在超时内正常退出。
	snapDone := make(chan struct{})
	go func() {
		_ = svc.GetUpdateSnapshot()
		svc.getUpdater().wg.Wait()
		close(snapDone)
	}()

	select {
	case <-snapDone:
	case <-time.After(3 * time.Second):
		t.Fatal("GetUpdateSnapshot / updateWG.Wait timed out after StartUpdateDownload")
	}
}
