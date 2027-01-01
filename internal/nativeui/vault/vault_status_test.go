package vault

import (
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestVaultStatusAndCooling(t *testing.T) {
	tt, b := vaultFixture(t)
	cfg, accounts := b.Svc.GetConfig(), b.Svc.GetAccounts()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		vaultWait(t, tt, b)
	}
	apply := func() { click(b.T("commonSave")) }
	first := func() service.PasswordEntry { return b.rows.Peek()[0].PasswordEntry }
	click(b.T("vaultStatus") + " · " + vaultTestAccount)
	vaultFill(t, tt, b, "vaultStatusName", "Personal")
	apply()
	if first().Status != "Personal" || first().ID == "" {
		t.Fatal("status-only record not saved", b.issue.Peek())
	}
	click(b.T("vaultStatus") + " · two@example.test")
	click("Personal")
	apply()
	if b.rows.Peek()[1].Status != "Personal" || len(vaultStatuses(b.entries.Peek())) != 1 {
		t.Fatal("status was not reused")
	}
	click(b.T("vaultCooling") + " · " + vaultTestAccount)
	click(b.T("sessionsDaysAgo", "count", "3"))
	apply()
	period := first()
	if period.CoolingDays != 7 || period.Status != "Personal" || period.CoolingEnd() <= tt.Now().Unix() {
		t.Fatal("missing cooldown", b.issue.Peek())
	}
	var called atomic.Int32
	launch := func() error { called.Add(1); return nil }
	b.confirmLaunch(first(), launch)
	tt.Advance(time.Second)
	click(b.T("commonCancel"))
	if called.Load() != 0 || first() != period {
		t.Fatal("cancel restarted cooldown")
	}
	b.confirmLaunch(first(), func() error { return service.ErrBookProfile })
	tt.Advance(time.Second)
	click(b.T("commonConfirm"))
	if first() != period {
		t.Fatal("failed launch restarted cooldown")
	}
	b.confirmLaunch(first(), launch)
	tt.Advance(time.Second)
	click(b.T("commonConfirm"))
	if called.Load() != 1 || first().CoolingStart <= period.CoolingStart || first().Status != "Personal" {
		t.Fatal("confirmed launch did not reset the clock")
	}
	restarted := first()
	b.lock()
	b.openBook("")
	vaultWait(t, tt, b)
	if first() != restarted {
		t.Fatal("reopen lost changes")
	}
	click(b.T("vaultCooling") + " · " + vaultTestAccount)
	click(b.T("commonClear"))
	if first().CoolingEnd() != 0 || first().Status != "Personal" {
		t.Fatal("clearing cooldown changed status")
	}
	b.confirmLaunch(first(), launch)
	vaultWait(t, tt, b)
	if called.Load() != 2 || first().CoolingEnd() != 0 {
		t.Fatal("unexpected launch guard")
	}
	click(b.T("vaultStatus") + " · " + vaultTestAccount)
	click(b.T("commonClear"))
	if first().Status != "" || first().ID != "" || len(b.rows.Peek()) != 2 {
		t.Fatal("clearing last marker changed Studio membership")
	}
	if !reflect.DeepEqual(accounts, b.Svc.GetAccounts()) || !reflect.DeepEqual(cfg, b.Svc.GetConfig()) {
		t.Fatal("changed Studio accounts or configuration")
	}
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("untracked reads %v", got)
	}
}

func TestVaultProxyTarget(t *testing.T) {
	target := model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "one"}
	cfg := model.ExternalBrowserConfig{ManagedProfiles: []model.ManagedBrowserProfile{{ID: "one"}, {ID: "two"}}, AccountBindings: map[string]model.BrowserLaunchTarget{"a": target}}
	e := service.PasswordEntry{AccountID: "a"}
	if p := boundProfile(&cfg, e); p == nil || p.ID != "one" {
		t.Fatal("account target")
	}
	cfg.AccountBindings["b"] = target
	if boundProfile(&cfg, e) != nil {
		t.Fatal("shared target accepted")
	}
	e.Profile = model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "two"}
	if p := boundProfile(&cfg, e); p == nil || p.ID != "two" {
		t.Fatal("explicit target")
	}
	e.Profile.NeedsConfirmation = true
	if boundProfile(&cfg, e) != nil {
		t.Fatal("unconfirmed target")
	}
}

func TestVaultRunningBrowserCloseButton(t *testing.T) {
	tt, b := vaultFixture(t)
	b.browserStates.Set(&vaultBrowserSnapshot{
		managed: map[string]vaultRunningTarget{
			"p1": {
				name:      "secret-profile-name",
				profileID: "p1",
				target:    model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "p1"},
			},
		},
		bindings: map[string]model.BrowserLaunchTarget{
			"a": {Mode: model.BrowserTargetManagedProfile, ProfileID: "p1"},
		},
		running: 1,
	})
	tt.Advance(200 * time.Millisecond)
	closeLabel := b.T("browserActionCloseInstance") + " · " + vaultTestAccount
	if _, ok := tt.Find(closeLabel); !ok {
		t.Fatal("运行中浏览器未显示关闭按钮")
	}
	openLabel := b.T("vaultOpen") + " · two@example.test"
	if _, ok := tt.Find(openLabel); !ok {
		t.Fatal("未运行账号应保留打开按钮")
	}
	b.mask.Set(true)
	tt.Advance(200 * time.Millisecond)
	for _, node := range tt.AccessAll() {
		if node.Name == "secret-profile-name" || node.Description == "secret-profile-name" {
			t.Fatal("隐私模式泄露了运行中环境名称")
		}
	}
	if un, writes := tt.Untracked(), tt.OwnedWrites(); len(un)+len(writes) > 0 {
		t.Fatalf("signal reads %v writes %v", un, writes)
	}
}

func TestVaultLastStatusFilterRecovery(t *testing.T) {
	tt, b := vaultFixture(t)
	entries := []service.PasswordEntry{
		{Email: "one@example.test", Status: "A"}, {Email: "two@example.test", Status: "B"},
		{Email: "third@example.test", Status: "C"}, {Email: "fourth@example.test", Status: "Z"},
	}
	b.entries.Set(entries)
	tt.Advance(time.Second)
	for _, label := range []string{b.T("vaultStatus"), "Z"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second / 3)
	}
	if rows := b.rows.Peek(); len(rows) != 1 || rows[0].Email != entries[3].Email {
		t.Fatal("列表后面的状态无法筛选")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("third")
	tt.Frame()
	b.entries.Set(entries[:3])
	tt.Frame()
	if b.filter.Peek() != "" || b.query.Peek() != "third" || len(b.rows.Peek()) != 1 {
		t.Fatal("失效筛选应自动恢复并保留搜索词")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if b.query.Peek() != "" || len(b.rows.Peek()) != b.totalRows.Peek() {
		t.Fatal("Esc 未恢复全部记录")
	}
}
