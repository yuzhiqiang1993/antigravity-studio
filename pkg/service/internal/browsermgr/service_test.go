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
	coord.SetPendingOAuthBinding(target)
	got, ok := coord.ConsumePendingOAuthBinding()
	if !ok || got.ProfileID != "bp_1234" {
		t.Fatalf("unexpected consumed binding: ok=%v got=%+v", ok, got)
	}
	if _, again := coord.ConsumePendingOAuthBinding(); again {
		t.Fatal("expected pending binding to be consumed only once")
	}
}
