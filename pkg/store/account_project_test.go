package store_test

import (
	"os"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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
