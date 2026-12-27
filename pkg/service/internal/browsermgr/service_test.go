package browsermgr

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newTestBrowserService(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	paths := store.NewAppDataPaths(root)
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{
		Config:   cfgStore,
		Accounts: accStore,
		Paths:    paths,
		Coord:    &Coordinator{},
	}
	fakeExe := filepath.Join(root, "fake-chromium")
	if err := os.WriteFile(fakeExe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return svc, fakeExe
}

func TestManagedProfileCRUDAndBindingsLifecycle(t *testing.T) {
	svc, fakeExe := newTestBrowserService(t)

	custom, err := svc.AddCustomBrowser(model.AddCustomBrowserRequest{
		Name:           "Portable Chromium",
		Engine:         model.BrowserEngineChromium,
		ExecutablePath: fakeExe,
	})
	if err != nil {
		t.Fatalf("AddCustomBrowser failed: %v", err)
	}

	created, err := svc.CreateManagedProfile(model.CreateManagedBrowserProfileRequest{
		Name:          "Work Main",
		BrowserID:     custom.ID,
		ProxyMode:     model.BrowserProxyModeAccount,
		Note:          "primary work",
		BindAccountID: "acc_work",
	})
	if err != nil {
		t.Fatalf("CreateManagedProfile failed: %v", err)
	}

	// 设为全局默认并验证快照。
	target := model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: created.ID}
	if err := svc.SetDefaultTarget(target); err != nil {
		t.Fatalf("SetDefaultTarget failed: %v", err)
	}
	snap := svc.ListEnvironment()
	if snap.DefaultTarget.ProfileID != created.ID || len(snap.ManagedProfiles) != 1 {
		t.Fatalf("unexpected snapshot: default=%+v managed=%d", snap.DefaultTarget, len(snap.ManagedProfiles))
	}
	if got := snap.AccountBindings["acc_work"]; got.ProfileID != created.ID {
		t.Fatalf("expected acc_work bound to %s, got %+v", created.ID, got)
	}

	choices, err := svc.Environment(t.Context(), false)
	if err != nil || choices.DefaultTarget != snap.DefaultTarget || choices.AccountBindings["acc_work"] != target || len(choices.ManagedProfiles) != 1 {
		t.Fatalf("原生选择器没有保留默认目标或绑定：%v", err)
	}
	pick, full := choices.ManagedProfiles[0], snap.ManagedProfiles[0]
	if pick.Name != full.Name || pick.BrowserName != full.BrowserName || pick.IsRunning != full.IsRunning ||
		pick.NeedsBrowser != full.NeedsBrowser || pick.BrowserAvailable != full.BrowserAvailable || pick.DetectedEmail != full.DetectedEmail ||
		pick.DiskBytes != 0 || pick.DirectoryPath != "" || pick.CustomProxy != nil || len(choices.LocalProxyHints) != 0 {
		t.Fatal("原生选择器字段缺失或读取了多余的环境详情")
	}

	card := svc.AccountEnvironment()
	if card.DefaultTarget.ProfileID != created.ID || card.AccountBindings["acc_work"].ProfileID != created.ID || len(card.ManagedProfiles) != 1 {
		t.Fatal("账号卡片未保留浏览器绑定")
	}
	item := card.ManagedProfiles[0]
	if item.Name != created.Name || item.BrowserName != snap.ManagedProfiles[0].BrowserName || item.IsRunning != snap.ManagedProfiles[0].IsRunning || item.DiskBytes != 0 || len(card.LocalProxyHints)+len(card.SystemProfiles) != 0 {
		t.Fatal("账号卡片的名称、运行状态或轻量读取范围不符")
	}

	// 编辑名称、代理策略并更换绑定账号。
	updated, err := svc.UpdateManagedProfile(model.UpdateManagedBrowserProfileRequest{
		ID:            created.ID,
		Name:          "Work Renamed",
		ProxyMode:     model.BrowserProxyModeGlobal,
		Note:          "updated",
		UpdateBinding: true,
		BindAccountID: "acc_second",
	})
	if err != nil || updated.Name != "Work Renamed" || updated.ProxyMode != model.BrowserProxyModeGlobal {
		t.Fatalf("UpdateManagedProfile failed: updated=%+v err=%v", updated, err)
	}
	cfg := svc.Config.Get().ExternalBrowser
	if _, stillOld := cfg.AccountBindings["acc_work"]; stillOld {
		t.Fatalf("expected old binding acc_work cleared")
	}
	if cfg.AccountBindings["acc_second"].ProfileID != created.ID {
		t.Fatalf("expected acc_second bound to %s", created.ID)
	}

	// 删号时仅解绑，不删除托管目录。
	svc.UnbindAccount("acc_second")
	if _, stillBound := svc.Config.Get().ExternalBrowser.AccountBindings["acc_second"]; stillBound {
		t.Fatalf("expected acc_second unbound")
	}
	if _, err := os.Stat(filepath.Join(svc.Paths.BrowserProfilesDir(), created.ID)); err != nil {
		t.Fatalf("managed profile dir should remain after account unbind: %v", err)
	}

	// 删除托管 Profile 应同步移除目录并恢复默认目标为系统默认。
	if err := svc.DeleteManagedProfile(created.ID); err != nil {
		t.Fatalf("DeleteManagedProfile failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(svc.Paths.BrowserProfilesDir(), created.ID)); !os.IsNotExist(err) {
		t.Fatalf("managed profile dir should be deleted")
	}
	if got := svc.Config.Get().ExternalBrowser.EffectiveDefaultTarget().Mode; got != model.BrowserTargetSystemDefault {
		t.Fatalf("expected default target reset to system_default, got %q", got)
	}
}

func TestCoordinatorPendingOAuthBindingConsumeOnce(t *testing.T) {
	var coord Coordinator
	target := model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "bp_1234"}
	coord.SetPendingOAuthBinding("current", target)
	if _, ok := coord.ConsumePendingOAuthBinding("previous"); ok {
		t.Fatal("旧授权不应消费当前浏览器绑定")
	}
	got, ok := coord.ConsumePendingOAuthBinding("current")
	if !ok || got.ProfileID != "bp_1234" {
		t.Fatalf("unexpected consumed binding: ok=%v got=%+v", ok, got)
	}
	if _, again := coord.ConsumePendingOAuthBinding("current"); again {
		t.Fatal("expected pending binding to be consumed only once")
	}
}

func TestSharedDirectoryAutoDiscoveryExternalMountAndCustomRoot(t *testing.T) {
	svc, fakeExe := newTestBrowserService(t)
	if err := svc.Accounts.ImportAuthenticatedAccount(model.AccountInfo{
		ID:      "acc_alice",
		Profile: model.AccountProfile{Email: "alice@gmail.com"},
		Tokens:  model.OAuthTokens{RefreshToken: "test-refresh-token"},
	}); err != nil {
		t.Fatal(err)
	}
	custom, err := svc.AddCustomBrowser(model.AddCustomBrowserRequest{
		Name: "Chromium", Engine: model.BrowserEngineChromium, ExecutablePath: fakeExe,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 模拟 AccountDock 迁入的邮箱目录
	sharedRoot := svc.Paths.BrowserProfilesDir()
	aliceDir := filepath.Join(sharedRoot, "alice@gmail.com")
	if err := os.MkdirAll(filepath.Join(aliceDir, "Default"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(aliceDir, "Local State"), []byte(`{"profile":{"info_cache":{"Default":{"user_name":"alice@gmail.com"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	snap := svc.ListEnvironment()
	if len(snap.ManagedProfiles) != 1 || snap.ManagedProfiles[0].ID != "alice@gmail.com" || snap.ManagedProfiles[0].DetectedEmail != "alice@gmail.com" {
		t.Fatalf("expected auto-discovered alice profile, got %+v", snap.ManagedProfiles)
	}
	if got := snap.AccountBindings["acc_alice"]; got.ProfileID != "alice@gmail.com" {
		t.Fatalf("expected acc_alice auto-bound on first discovery, got %+v", got)
	}

	// 用户手动解绑后，再次扫描不应擅自重新绑回。
	if err := svc.BindAccountTarget("acc_alice", model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault}); err != nil {
		t.Fatal(err)
	}
	snap2 := svc.ListEnvironment()
	if _, rebound := snap2.AccountBindings["acc_alice"]; rebound {
		t.Fatalf("expected manual unbind respected across scans")
	}

	// 外部挂载目录删除配置时绝不删除磁盘目录。
	externalDir := filepath.Join(t.TempDir(), "external-chrome-dir")
	if err := os.MkdirAll(externalDir, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(externalDir, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	extProfile, err := svc.CreateManagedProfile(model.CreateManagedBrowserProfileRequest{
		Name:          "External Dir",
		BrowserID:     custom.ID,
		ProxyMode:     model.BrowserProxyModeCustom,
		CustomProxy:   &model.BrowserCustomProxy{Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7890},
		DirectoryPath: externalDir,
	})
	if err != nil {
		t.Fatalf("CreateManagedProfile external failed: %v", err)
	}
	if err := svc.DeleteManagedProfile(extProfile.ID); err != nil {
		t.Fatalf("DeleteManagedProfile external failed: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("external directory must not be deleted on profile removal: %v", err)
	}

	// 自定义共享根目录切换与恢复默认。
	customRoot := filepath.Join(t.TempDir(), "custom-profiles")
	if err := svc.SetProfilesRootDir(customRoot); err != nil {
		t.Fatalf("SetProfilesRootDir failed: %v", err)
	}
	if got := svc.ListEnvironment().ProfilesRootDir; got != customRoot {
		t.Fatalf("expected custom root %q, got %q", customRoot, got)
	}
	if err := svc.SetProfilesRootDir(""); err != nil {
		t.Fatalf("reset SetProfilesRootDir failed: %v", err)
	}
	if got := svc.ListEnvironment().ProfilesRootDir; got != sharedRoot {
		t.Fatalf("expected default root %q, got %q", sharedRoot, got)
	}
}
