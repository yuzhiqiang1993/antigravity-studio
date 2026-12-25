package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/updatemgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/update"
)

func TestUpdateSnapshotReadOnlyAndIgnoreClearsCache(t *testing.T) {
	cfgStore, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}

	canceled := false
	svc := &StudioService{
		configStore: cfgStore,
		updater: updatemgr.NewTestManager(updatemgr.TestManagerOptions{
			Release: &model.ReleaseInfo{
				TagName: "v99.0.0",
				HTMLURL: "https://example.invalid/releases/v99.0.0",
			},
			DownloadState: model.UpdateDownloadState{
				Status:        "downloading",
				ProgressRatio: 0.42,
			},
			Cancel: func() {
				canceled = true
			},
		}),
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

	// 旧对话框提交的忽略操作不能取消后来发现的新版本下载。
	if err := svc.IgnoreUpdateVersion("v98.0.0"); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetUpdateSnapshot(); canceled || got.Release == nil || got.Release.LatestVersion != "99.0.0" || got.DownloadState != snap.DownloadState {
		t.Fatal("ignoring a previous version changed the active release or canceled its download")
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

func TestUpdateCheckRespectsIgnoreWhileFetching(t *testing.T) {
	cfg, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	svc := &StudioService{configStore: cfg}
	svc.updater = updatemgr.NewManager(serviceRoundTripFunc(func(*http.Request) (*http.Response, error) {
		if err := svc.IgnoreUpdateVersion("v99.0.0"); err != nil {
			t.Fatal(err)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v99.0.0"}`)),
		}, nil
	}))
	result, err := svc.CheckForUpdate()
	if err != nil || result == nil || result.HasUpdate {
		t.Fatalf("check re-advertised an ignored version: %+v err=%v", result, err)
	}
	if svc.updater.Snapshot(nil).Release != nil {
		t.Fatal("ignored version was restored to the update cache")
	}
}

func TestStartUpdateDownloadDoesNotDeadlock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	cfgStore, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}

	svc := &StudioService{
		configStore: cfgStore,
		updater: updatemgr.NewTestManager(updatemgr.TestManagerOptions{
			Downloader: update.NewDownloaderWithTransport(t.TempDir(), srv.Client().Transport),
			Release: &model.ReleaseInfo{
				TagName: "v99.0.1",
				HTMLURL: srv.URL + "/releases/v99.0.1",
			},
			Asset: &model.ReleaseAsset{
				Name:        "Antigravity-Studio-99.0.1.dmg",
				DownloadURL: srv.URL + "/download.dmg",
				SizeBytes:   128,
			},
		}),
	}
	svc.lifecycle.BeginStart()
	defer CloseStudioService(svc)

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
		getUpdater(svc).Wait()
		close(snapDone)
	}()

	select {
	case <-snapDone:
	case <-time.After(3 * time.Second):
		t.Fatal("GetUpdateSnapshot / updateWG.Wait timed out after StartUpdateDownload")
	}
}

func TestStartUpdateDownloadSetsConnectingStateImmediately(t *testing.T) {
	blockCh := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-blockCh:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(blockCh)
		srv.Close()
	}()

	cfgStore, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}
	svc := &StudioService{
		configStore: cfgStore,
		updater: updatemgr.NewTestManager(updatemgr.TestManagerOptions{
			Downloader: update.NewDownloaderWithTransport(t.TempDir(), srv.Client().Transport),
			Release:    &model.ReleaseInfo{TagName: "v99.0.2"},
			Asset:      &model.ReleaseAsset{Name: "Antigravity-Studio-99.0.2-macos-arm64.dmg", DownloadURL: srv.URL + "/pkg.dmg", SizeBytes: 4096},
		}),
	}
	svc.lifecycle.BeginStart()
	defer CloseStudioService(svc)

	if err := svc.StartUpdateDownload("v99.0.2"); err != nil {
		t.Fatalf("StartUpdateDownload failed: %v", err)
	}
	state := svc.GetUpdateDownloadState()
	if state.Status != "downloading" || state.TotalBytes != 4096 || state.ProgressRatio != -1 {
		t.Fatalf("expected immediate connecting downloading state, got %+v", state)
	}
	svc.CancelUpdateDownload()
	if after := svc.GetUpdateDownloadState(); after.Status != "idle" {
		t.Fatalf("expected idle after CancelUpdateDownload, got %+v", after)
	}
	getUpdater(svc).Wait()
}

func TestInstallInvalidatesMissingArtifactForRetry(t *testing.T) {
	cfgStore, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}
	missingPath := t.TempDir() + "/missing-installer.dmg"
	svc := &StudioService{
		configStore: cfgStore,
		updater: updatemgr.NewTestManager(updatemgr.TestManagerOptions{
			Release: &model.ReleaseInfo{TagName: "v99.0.3"},
			Asset:   &model.ReleaseAsset{Name: "Antigravity-Studio-99.0.3-macos-arm64.dmg"},
			Artifact: &model.DownloadedUpdateArtifact{
				FilePath: missingPath,
			},
			DownloadState: model.UpdateDownloadState{
				Status:   "completed",
				FilePath: missingPath,
			},
		}),
	}

	if err := svc.InstallUpdate(); err == nil {
		t.Fatal("expected InstallUpdate to fail when artifact file is missing")
	}
	state := svc.GetUpdateDownloadState()
	if state.Status != "failed" || state.Error == "" {
		t.Fatalf("expected missing artifact to reset downloadState to failed for retry, got %+v", state)
	}
	if _, err := getUpdater(svc).ArtifactPath(); err == nil {
		t.Fatal("expected corrupted/missing artifact cache to be cleared")
	}
}

func TestUpdateManagerRefreshesTransportWhenRegistryChanges(t *testing.T) {
	tr1 := &http.Transport{}
	tr2 := &http.Transport{}
	mgr := updatemgr.NewManager(tr1)
	c1 := mgr.EnsureChecker(tr1)
	if c1 == nil || mgr.CheckerTransport() != tr1 {
		t.Fatal("expected initial checker bound to tr1")
	}
	c2 := mgr.EnsureChecker(tr2)
	if c2 == c1 || mgr.CheckerTransport() != tr2 {
		t.Fatal("expected checker to refresh when transport changes")
	}
}

func TestAutoDownloadClaimCancelSuppressionAndNotifyDedup(t *testing.T) {
	mgr := updatemgr.NewTestManager(updatemgr.TestManagerOptions{
		Release: &model.ReleaseInfo{TagName: "v99.1.0"},
		Asset:   &model.ReleaseAsset{Name: "Antigravity-Studio-99.1.0-macos-arm64.dmg", SizeBytes: 1024},
	})

	// 关闭自动下载开关时，普通更新不应触发自动下载；强更仍允许自动拉取。
	if mgr.ClaimAutoDownload("99.1.0", model.UpdateEnforcementNone, false) {
		t.Fatal("auto-download must respect disabled user preference for optional updates")
	}
	if !mgr.ClaimAutoDownload("99.1.0", model.UpdateEnforcementRequired, false) {
		t.Fatal("required update should still claim auto-download once")
	}
	// 同版本不可重复占位自动下载。
	if mgr.ClaimAutoDownload("99.1.0", model.UpdateEnforcementRequired, true) {
		t.Fatal("same version must not claim auto-download twice")
	}

	// 用户手动取消后，抑制该版本再次自动下载。
	mgr2 := updatemgr.NewTestManager(updatemgr.TestManagerOptions{
		Release: &model.ReleaseInfo{TagName: "v99.2.0"},
		Asset:   &model.ReleaseAsset{Name: "Antigravity-Studio-99.2.0-macos-arm64.dmg", SizeBytes: 1024},
	})
	mgr2.CancelDownload(nil)
	if mgr2.ClaimAutoDownload("99.2.0", model.UpdateEnforcementRequired, true) {
		t.Fatal("user-canceled version must suppress subsequent auto-download")
	}

	// 每个版本的发现通知与就绪通知各自去重，最多触发一次。
	if !mgr2.ClaimNotification("99.2.0", false) || mgr2.ClaimNotification("99.2.0", false) {
		t.Fatal("available notification must fire once per version")
	}
	if !mgr2.ClaimNotification("99.2.0", true) || mgr2.ClaimNotification("99.2.0", true) {
		t.Fatal("ready notification must fire once per version")
	}
}
