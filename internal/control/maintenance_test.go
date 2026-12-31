package control

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func maintenanceData(t *testing.T, env Envelope) maintenanceResponse {
	t.Helper()
	var data maintenanceResponse
	raw, err := json.Marshal(env)
	if !env.OK || err != nil || json.Unmarshal(env.Data, &data) != nil || strings.Contains(string(raw), "private") || strings.Contains(string(raw), "@example.invalid") {
		t.Fatalf("维护响应异常或包含隐私字段 %s", raw)
	}
	return data
}

func TestMaintenanceLocalAndPreview(t *testing.T) {
	h := fixtureControls(t)
	if env := h.cliResult(t, "maintenance", "--preview-sync"); env.OK || env.ErrorCode != "SYNC_TARGET_REQUIRED" {
		t.Fatalf("没有配置目标时不应预览 %+v", env)
	}
	if err := h.configStore.Update(func(cfg *model.AppConfig) error {
		path := "/private/credential.json"
		cfg.Providers = []model.Provider{{ID: "private-provider", CredentialsFile: &path}}
		cfg.ActivityRetentionDays = 30
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	status, err := h.svc.SaveSyncTargetConfig(model.SyncTargetSaveRequest{Config: model.SyncTargetConfig{
		Backend: model.SyncBackendLocal, Scope: model.DefaultSyncScopeConfig(), LocalPath: dir,
		DisplayName: "private-target", EncryptionMode: model.SyncEncryptionNone,
	}})
	if err != nil {
		t.Fatal(err)
	}
	local := maintenanceData(t, h.cliResult(t, "maintenance"))
	if local.Sync == nil || !local.Sync.Configured || local.Sync.Encrypted == nil || *local.Sync.Encrypted ||
		local.Sync.LocalAccountCount != 4 || local.Sync.CredentialsFileProviders != 1 || local.Sync.LocalProviderCount != 1 || local.Sync.LastSyncAt != 0 ||
		local.ActivityRetentionDays != 30 || local.Preview != nil || local.Sessions != nil || local.Update.Checked || local.Update.HasUpdate != nil {
		t.Fatalf("本地汇总错误 %+v", local)
	}
	for _, env := range []Envelope{h.cliResult(t, "maintenance", "--preview-sync"), h.mcpResult(t, "studio_maintenance", `{"preview_sync":true}`)} {
		p := maintenanceData(t, env).Preview
		if p == nil || p.RemoteInitialized || !p.HasChanges || p.AccountsPushedRemote != 4 || p.BYOKAction != model.SyncActionPushRemote || p.WarningCount == 0 || len(env.Warnings) == 0 {
			t.Fatalf("预览汇总错误 %+v", p)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("预览写入了目标目录")
	}
	after, err := h.svc.GetSyncStatus()
	if err != nil || after.LastSyncAt != 0 || after.LocalPendingChanges != status.LocalPendingChanges || after.LocalAccountCount != 4 {
		t.Fatal("预览修改了本机账号或同步基线")
	}
	// 损坏的目标头不影响本机检查，预览时也不应输出路径或原始解析错误。
	if err := os.MkdirAll(status.Config.LocalPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(status.Config.LocalPath, "vault.json"), []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	maintenanceData(t, h.cliResult(t, "maintenance"))
	if env := h.cliResult(t, "maintenance", "--preview-sync"); env.OK || env.ErrorCode != "SYNC_PREVIEW_FAILED" || strings.Contains(env.Error, dir) || strings.Contains(env.Error, "vault.json") {
		t.Fatalf("同步目标异常时响应错误 %+v", env)
	}
}

func TestMaintenancePreviewRedaction(t *testing.T) {
	env := Envelope{OK: true}
	p := summarizeMaintenancePreview(model.SyncPreviewResult{
		RemoteMachineName: "private-machine", TargetLabel: "private-target", Warnings: []string{"private-email"},
		Accounts:             []model.SyncAccountDiffItem{{Email: "private@example.invalid", Detail: "private"}},
		AccountsDeletedLocal: 2, AccountsDeletedRemote: 3, AccountsAddedLocal: 4, AccountsUpdatedLocal: 5,
		BYOK: model.SyncBYOKPreview{Action: model.SyncActionConflict, Conflict: true, Summary: "private-conflict"},
	}, &env)
	env.Data = responseData(maintenanceResponse{Preview: p})
	got := maintenanceData(t, env).Preview
	if got == nil || !got.BYOKConflict || got.AccountsDeletedLocal != 2 || got.AccountsDeletedRemote != 3 || got.AccountsAddedLocal != 4 || got.AccountsUpdatedLocal != 5 || len(env.Warnings) != 3 {
		t.Fatalf("冲突或删除汇总错误 %+v", got)
	}
}

func TestMaintenanceStorageAndInvalidActions(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	h := newTestControlHarness(t)
	dir := filepath.Join(h.paths.SharedRuntimeDir(), "conversations")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "private-session.pb"), []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, env := range []Envelope{h.cliResult(t, "maintenance", "--storage"), h.mcpResult(t, "studio_maintenance", `{"storage":true}`)} {
		storage := maintenanceData(t, env)
		if storage.Sessions == nil || storage.Sessions.Count != 1 || storage.Sessions.SizeBytes != 7 || storage.Sync == nil || storage.Sync.Encrypted != nil {
			t.Fatalf("会话占用或未配置目标状态异常 %+v", storage)
		}
	}
	for _, args := range [][]string{{"--preview-sync", "--check-update"}, {"--open-update", "--open-update=false"}, {"--execute-sync"}, {"--delete"}, {"--install"}, {"extra"}} {
		if env := h.cliResult(t, append([]string{"maintenance"}, args...)...); env.OK || env.ErrorCode != "INVALID_ARGUMENTS" {
			t.Fatalf("意外接受了参数 %v", args)
		}
	}
	for _, req := range []string{`{"preview_sync":true,"open_update":true}`, `{"execute_sync":true}`, `{"delete":true}`, `{"install":true}`, `{"storage":"yes"}`} {
		if env := h.mcpResult(t, "studio_maintenance", req); env.OK || env.ErrorCode != "INVALID_REQUEST" {
			t.Fatalf("意外接受了请求 %s", req)
		}
	}
}

type maintenanceFake struct {
	maintenanceService
	snapshot model.UpdateSnapshot
	checks   int
	opens    int
}

func (f *maintenanceFake) GetUpdateSnapshot() model.UpdateSnapshot { return f.snapshot }
func (f *maintenanceFake) OpenUpdateDialog()                       { f.opens++ }
func (f *maintenanceFake) CheckForUpdate() (*model.UpdateCheckResult, error) {
	f.checks++
	if f.snapshot.Release == nil {
		return nil, errors.New("private-error")
	}
	return f.snapshot.Release, nil
}

func TestMaintenanceUpdateRequiresExplicitAction(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := &maintenanceFake{maintenanceService: newTestControlHarness(t).svc}
	call := func(req wire.MaintenanceRequest) Envelope {
		t.Helper()
		w := httptest.NewRecorder()
		serveMaintenance(w, req, f)
		var env Envelope
		if json.Unmarshal(w.Body.Bytes(), &env) != nil || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("响应异常或包含私有数据 %s", w.Body)
		}
		return env
	}
	if env := call(wire.MaintenanceRequest{OpenUpdate: true}); env.OK || env.ErrorCode != "NO_CACHED_UPDATE" || f.opens != 0 || f.checks != 0 {
		t.Fatal("没有缓存时不应通过弹窗触发联网检查")
	}
	if env := call(wire.MaintenanceRequest{CheckUpdate: true}); env.OK || env.ErrorCode != "UPDATE_CHECK_FAILED" || f.checks != 1 {
		t.Fatal("检查失败时没有返回脱敏错误")
	}
	f.snapshot = model.UpdateSnapshot{
		Release:       &model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.3.4", ReleaseNotes: "private-notes", DownloadURL: "private-url"},
		DownloadState: model.UpdateDownloadState{Status: "completed", BytesDownloaded: 100, FilePath: "/private/path", Error: "private-error"},
	}
	cached := maintenanceData(t, call(wire.MaintenanceRequest{})).Update
	if cached.Checked || cached.LatestVersion != "2.3.4" || cached.BytesDownloaded != 100 || f.checks != 1 || f.opens != 0 {
		t.Fatalf("默认操作应只读缓存 %+v", cached)
	}
	checked := maintenanceData(t, call(wire.MaintenanceRequest{CheckUpdate: true})).Update
	if !checked.Checked || checked.HasUpdate == nil || !*checked.HasUpdate || f.checks != 2 || f.opens != 0 {
		t.Fatalf("显式检查结果错误 %+v", checked)
	}
	opened := maintenanceData(t, call(wire.MaintenanceRequest{OpenUpdate: true})).Update
	if !opened.DialogRequested || f.opens != 1 || f.checks != 2 {
		t.Fatal("显示更新详情不应再发起检查")
	}
}
