package store_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestProjectImportIdentityAndRollback(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	s, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	a := batchAccount("b@example.com", "a@example.com", "A", "fixture-a")
	b := batchAccount("id-b", "b@example.com", "B", "fixture-b")
	a.CloudCodeProjectID = "untrusted"
	if _, err := s.SaveAccountsBatch([]model.AccountInfo{a, b}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetCloudCodeProjectID(a); err != nil || got != "" {
		t.Fatalf("accepted backup project %q: %v", got, err)
	}
	a = *s.GetAccountByEmail(a.Profile.Email)
	if err := s.UpdateCloudCodeProjectID(a, "verified"); err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{"from-backup", ""} {
		a.CloudCodeProjectID = project
		if err := s.SaveAccount(a); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SaveAccountsBatch([]model.AccountInfo{a}); err != nil {
			t.Fatal(err)
		}
		if got, err := s.ImportAuthenticatedAccountsBatch([]model.AccountInfo{a}); err != nil || got[0].CloudCodeProjectID != "verified" {
			t.Fatalf("import lost local project: %v", err)
		}
	}
	before, err := os.ReadFile(paths.AccountsFile())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAccount(a.ID); err == nil {
		t.Fatal("ambiguous identifier deleted both accounts")
	}
	// 即便先按邮箱匹配到了 A，也不能接受实际属于 B 的 ID。
	a.ID = b.ID
	if err := s.ImportAuthenticatedAccount(a); err == nil {
		t.Fatal("accepted conflicting ID")
	}
	if err := s.CommitSwitchedAccount(a); err == nil {
		t.Fatal("switched using conflicting identities")
	}
	fresh := batchAccount("new", "new@example.com", "New", "fixture")
	if count, err := s.SaveAccountsBatch([]model.AccountInfo{fresh, a}); err == nil || count != 0 {
		t.Fatal("partial batch accepted")
	}
	a.ID = fresh.ID // 映射成本机 ID 后，原导入 ID 也不能在同一备份中分给另一个邮箱。
	if _, err := s.ImportAuthenticatedAccountsBatch([]model.AccountInfo{a, fresh}); err == nil {
		t.Fatal("accepted conflicting input IDs")
	}
	after, err := os.ReadFile(paths.AccountsFile())
	if err != nil || string(after) != string(before) || len(s.GetAccounts()) != 2 {
		t.Fatal("conflict changed accounts")
	}

	// 历史备份中的空邮箱残缺项应被跳过而不毁掉合法条目；全残缺才报错。
	incomplete := batchAccount("incomplete-id", "", "NoEmail", "")
	if count, err := s.SaveAccountsBatch([]model.AccountInfo{incomplete}); err == nil || count != 0 {
		t.Fatalf("all-incomplete batch should fail, got count=%d err=%v", count, err)
	}
	if count, err := s.SaveAccountsBatch([]model.AccountInfo{incomplete, fresh}); err != nil || count != 1 {
		t.Fatalf("batch with 1 incomplete + 1 valid failed: count=%d err=%v", count, err)
	}
	// ImportAuthenticatedAccountsPartial：冲突项单条记入 itemErrors，同批合法项仍原子落盘。
	conflict := *s.GetAccountByEmail("a@example.com")
	conflict.ID = b.ID
	fresh2 := batchAccount("fresh2-id", "fresh2@example.com", "Fresh2", "fixture2")
	imported, itemErrors, err := s.ImportAuthenticatedAccountsPartial([]model.AccountInfo{conflict, fresh2})
	if err != nil || len(imported) != 1 || imported[0].Profile.Email != "fresh2@example.com" || len(itemErrors) != 1 {
		t.Fatalf("partial auth import failed: imported=%+v itemErrors=%v err=%v", imported, itemErrors, err)
	}
}

func TestProjectLateWriteAfterIdentityReplacement(t *testing.T) {
	for _, mode := range []string{"delete", "clean", "replace"} {
		t.Run(mode, func(t *testing.T) {
			paths := store.NewAppDataPaths(t.TempDir())
			s, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			a := batchAccount("reused", "old@example.com", "Old", "fixture-old")
			a.Status = model.AccountStatusError
			keep := batchAccount("keep", "keep@example.com", "Keep", "fixture-keep")
			if _, err := s.SaveAccountsBatch([]model.AccountInfo{keep, a}); err != nil {
				t.Fatal(err)
			}
			b := batchAccount(a.ID, "new@example.com", "New", "fixture-new")
			switch mode {
			case "delete":
				err = s.DeleteAccount(a.Profile.Email)
			case "clean":
				_, err = s.CleanInvalidAccounts()
			case "replace":
				b.CloudCodeProjectID = "from-old-snapshot"
				err = s.SaveAccounts([]model.AccountInfo{keep, b})
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := s.SaveAccount(b); err != nil {
				t.Fatal(err)
			}
			if err := s.UpdateCloudCodeProjectID(a, "stale"); err == nil {
				t.Fatal("old identity overwrote new account")
			}
			b = *s.GetAccountByEmail(b.Profile.Email)
			if err := s.UpdateCloudCodeProjectID(b, "current"); err != nil {
				t.Fatal(err)
			}
			if err := s.UpdateCloudCodeProjectID(b, "late"); err == nil {
				t.Fatal("overwrote verified project")
			}
			if got, err := s.GetCloudCodeProjectID(a); err == nil || got != "" {
				t.Fatal("old identity could read new project")
			}
			b.CloudCodeProjectID = "current"
			b.Profile.Email = " NEW@EXAMPLE.COM "
			if err := s.UpdateCloudCodeProjectID(b, "rotated"); err != nil {
				t.Fatal(err)
			}
			if err := s.UpdateCloudCodeProjectID(b, "late"); err == nil {
				t.Fatal("stale observation overwrote rotated project")
			}
			if err := s.UpdateCloudCodeProjectID(b, "rotated"); err != nil {
				t.Fatalf("idempotent commit: %v", err)
			}
			reloaded, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := reloaded.GetCloudCodeProjectID(b); err != nil || got != "rotated" {
				t.Fatalf("persisted project = %q, %v", got, err)
			}
		})
	}
}

func TestAccountStoreClearsLegacySyntheticProjectIDsOnLoad(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	synth := batchAccount("acc-synth", "synth@example.com", "Synth", "tok-s")
	synth.CloudCodeProjectID = "calm-harbor-k7m2p"
	real := batchAccount("acc-real", "real@example.com", "Real", "tok-r")
	real.CloudCodeProjectID = "my-real-gcp-project"
	custom := batchAccount("acc-custom", "custom@example.com", "Custom", "tok-c")
	custom.CloudCodeProjectID = "amber-custom-12345"

	raw, err := json.Marshal(model.AccountStoreFile{
		Version:         1,
		Accounts:        []model.AccountInfo{synth, real, custom},
		ActiveAccountID: synth.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.AccountsFile(), raw, 0600); err != nil {
		t.Fatal(err)
	}

	s, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetCloudCodeProjectID(synth); err != nil || got != "" {
		t.Fatalf("legacy synthetic project should be cleared, got %q err=%v", got, err)
	}
	if got, err := s.GetCloudCodeProjectID(real); err != nil || got != "my-real-gcp-project" {
		t.Fatalf("real project must be preserved, got %q err=%v", got, err)
	}
	if got, err := s.GetCloudCodeProjectID(custom); err != nil || got != "amber-custom-12345" {
		t.Fatalf("non-synthetic 3-segment project must be preserved, got %q err=%v", got, err)
	}

	// 验证清理结果已原子写回磁盘
	reloaded, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := reloaded.GetCloudCodeProjectID(synth); err != nil || got != "" {
		t.Fatalf("cleared synthetic project reappeared after reload: %q err=%v", got, err)
	}
}

func TestConfirmedAccountNoteUndoPreservesNewerEdits(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	s, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	a := batchAccount("one", "one@example.test", "One", "fixture-one")
	a.CustomNote = new("first")
	if err := s.SaveAccount(a); err != nil {
		t.Fatal(err)
	}
	edit := func(before, after string, tags []string) error {
		return s.UpdateConfirmedAccountNote(a.ID, a.Profile.Email, before, after, tags)
	}
	if err := edit("first", "", []string{"work"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateConfirmedAccountNote(a.ID, "other@example.test", "", "first", nil); err == nil {
		t.Fatal("账号身份不匹配时恢复了备注")
	}
	if err := edit("", "first", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateAccountNote(a.ID, "new"); err != nil {
		t.Fatal(err)
	}
	if edit("first", "", []string{}) == nil || edit("", "first", nil) == nil {
		t.Fatal("旧删除或撤销覆盖了新备注")
	}
	reloaded, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.GetAccountByEmail(a.Profile.Email)
	if got == nil || model.StringOrEmpty(got.CustomNote) != "new" || len(got.Tags) != 1 || got.Tags[0] != "work" {
		t.Fatal("撤销应保留最新备注和已保存标签")
	}
}

func TestCleanConfirmedAccountsRechecksIdentityAndEligibility(t *testing.T) {
	s, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	var items []model.AccountInfo
	for _, id := range []string{"active", "confirmed", "new", "reused", "recovered"} {
		a := batchAccount(id, id+"@example.test", id, "fixture-"+id)
		if id != "recovered" {
			a.Status = model.AccountStatusError
		}
		a.IsActive = id == "active"
		items = append(items, a)
	}
	if err := s.SaveAccounts(items); err != nil {
		t.Fatal(err)
	}
	confirmed := map[string]string{"active": "active@example.test", "confirmed": "confirmed@example.test", "reused": "prior@example.test", "recovered": "recovered@example.test"}
	count, err := s.CleanInvalidAccountsIn(confirmed)
	if err != nil || count != 1 || s.GetAccountByEmail("confirmed@example.test") != nil || len(s.AccountsSnapshotReadOnly()) != 4 {
		t.Fatalf("超出用户确认范围或未复核已有账号：%d %v", count, err)
	}
	if count, err = s.CleanInvalidAccountsIn(map[string]string{}); err != nil || count != 0 {
		t.Fatalf("空集合误删 %d %v", count, err)
	}
}

func TestConfirmedDeletionRejectsChangedAccount(t *testing.T) {
	s, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	a := batchAccount("a", "a@example.test", "First", "fictional-a")
	b := batchAccount("b", "b@example.test", "Second", "fictional-b")
	if _, err := s.SaveAccountsBatch([]model.AccountInfo{a, b}); err != nil {
		t.Fatal(err)
	}
	target := store.TargetForAccount(*s.GetAccountByEmail(b.Profile.Email))
	for _, change := range []func(*store.AccountTarget){
		func(x *store.AccountTarget) { x.Email = a.Profile.Email },
		func(x *store.AccountTarget) { x.AddedAt++ },
		func(x *store.AccountTarget) { x.Active = !x.Active },
	} {
		other := target
		change(&other)
		if got, err := s.DeleteAccountIfCurrent(b.ID, &other); err != store.ErrAccountTargetChanged || got != nil {
			t.Fatal("deleted changed identity")
		}
	}
	if len(s.GetAccounts()) != 2 || s.IsHostSyncSuppressed(target.Email) {
		t.Fatal("stale confirmation had side effects")
	}
	got, err := s.DeleteAccountIfCurrent(target.Email, &target)
	if err != nil || got == nil || *got != target || !s.IsHostSyncSuppressed(target.Email) {
		t.Fatalf("wrong removal %v", err)
	}
	if _, err := s.DeleteAccountIfCurrent(b.ID, &target); err != store.ErrAccountTargetChanged {
		t.Fatal("missing target accepted")
	}
}
