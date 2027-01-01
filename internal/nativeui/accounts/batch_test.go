package accounts

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestBatchTagsDialogPreservesConcurrentEdits(t *testing.T) {
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", t.TempDir())
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewStudioService(cfg, db, nil, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })
	tt, v := isolatedView(t, false, "zh-CN")
	v.Svc = svc
	a := v.data.Peek().accounts[0].AccountInfo
	a.Tokens.RefreshToken = "fixture"
	if err := db.SaveAccount(a); err != nil {
		t.Fatal(err)
	}
	v.batch.Set(true)
	v.toggleBatchSelect(a.ID)
	v.batchTagsDialog()
	tt.Advance(400 * time.Millisecond)
	if err := tt.Click(v.T("accountsCurrentTagsLabel")); err != nil {
		t.Fatal(err)
	}
	tt.Type("vip")
	tt.Frame()
	if err := svc.UpdateAccountTags(a.ID, []string{"work", "jp"}, "new note"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.T("commonSave")); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(3 * time.Second); v.dialog.Peek() != nil; {
		tt.Frame()
		if time.Now().After(end) {
			t.Fatal("batch submit timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
	got := db.GetAccountByEmail(a.Profile.Email)
	if got == nil || !slices.Equal(got.Tags, []string{"work", "jp", "vip"}) || model.StringOrEmpty(got.CustomNote) != "new note" {
		t.Fatal("batch submission overwrote newer tags or note")
	}
}

func TestPoolForecastFormatting(t *testing.T) {
	if got := formatPoolUSD(148.6); got != "$149" {
		t.Fatalf("formatPoolUSD(148.6) = %q, want $149", got)
	}
	if got := formatPoolUSD(24.36); got != "$24.4" {
		t.Fatalf("formatPoolUSD(24.36) = %q, want $24.4", got)
	}
	if got := formatPoolUSD(3.45); got != "$3.45" {
		t.Fatalf("formatPoolUSD(3.45) = %q, want $3.45", got)
	}
	if got := formatPoolETA(2400); got != "~40m" {
		t.Fatalf("formatPoolETA(2400) = %q, want ~40m", got)
	}
	if got := formatPoolETA(7200 + 1800); got != "~2h 30m" {
		t.Fatalf("formatPoolETA(9000) = %q, want ~2h 30m", got)
	}
	if got := formatPoolETA(30 * 3600); got != "~1d 6h" {
		t.Fatalf("formatPoolETA(108000) = %q, want ~1d 6h", got)
	}
}

func TestBatchDisableUndoInteraction(t *testing.T) {
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", t.TempDir())
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewStudioService(cfg, db, nil, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })
	tt, v := isolatedView(t, false, "zh-CN")
	v.Svc = svc
	var accounts []model.AccountInfo
	v.batch.Set(true)
	for i, e := range v.data.Peek().accounts[:3] {
		a := e.AccountInfo
		a.Tokens.RefreshToken = "fixture"
		accounts = append(accounts, a)
		if i < 2 {
			v.toggleBatchSelect(a.ID)
		}
	}
	if err := db.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	click := func(key string) {
		t.Helper()
		tt.Advance(250 * time.Millisecond)
		if err := tt.Click(v.T(key)); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(ready func() bool) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); ; {
			tt.Frame()
			if ready() {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("timed out: %v", tt.Texts())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	click("accountsBatchDisableAction")
	click("commonConfirm")
	wait(func() bool { return tt.HasText(v.T("accountsNoteUndoAction")) })
	if !db.IsAccountDisabled("0") || !db.IsAccountDisabled("1") || db.IsAccountDisabled("2") {
		t.Fatal("disabled wrong accounts")
	}
	click("accountsNoteUndoAction")
	wait(func() bool { return !db.IsAccountDisabled("0") && !db.IsAccountDisabled("1") && !v.Busy("batch-undo") })
	if len(tt.OwnedWrites()) > 0 || len(tt.Untracked()) > 0 {
		t.Fatal(tt.OwnedWrites(), tt.Untracked())
	}
}

func TestBatchReviewHiddenSelection(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	tt.SetReduceMotion(true)
	rows := v.data.Peek().accounts
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click(v.T("accountsBatchModeBtn"))
	for _, e := range rows[:2] {
		check, ok := tt.AccessByRole(ui.RoleCheckBox, e.Profile.Email)
		if !ok {
			t.Fatal("批量模式缺少账号勾选框")
		}
		tt.ClickAt(check.Bounds.Center())
		tt.Frame()
	}
	if len(v.selected.Peek()) != 2 || tt.Clipboard() != "" {
		t.Fatal("批量模式点击邮箱应只改变勾选")
	}
	v.query.Set(rows[0].Profile.Email)
	tt.Frame()
	click(v.T("accountsBatchSelectedCount", "count", "2"))
	click(rows[1].Profile.Email)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if len(v.selected.Peek()) != 1 || !v.selected.Peek()[rows[0].ID] {
		t.Fatal("未移除筛选隐藏的账号")
	}
	click(v.T("accountsBatchPoolRemoveAction"))
	if !tt.Focused(v.T("commonCancel")) {
		t.Fatal("移出池应默认聚焦取消")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if v.dialog.Peek() != nil || len(v.selected.Peek()) != 1 {
		t.Fatal("取消确认应保留勾选")
	}
	click(v.T("accountsBatchPoolRemoveAction"))
	next := *v.data.Peek()
	next.accounts = rows[1:]
	v.data.Set(&next)
	tt.Frame()
	click(v.T("accountsBatchPoolRemoveAction"))
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText(v.T("accountsRelayConfigStale")) {
		t.Fatal("账号消失时应拒绝应用旧名单")
	}
}
