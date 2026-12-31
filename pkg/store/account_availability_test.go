package store_test

import (
	"slices"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestOnlyUndoBatchChangesStillOwnedByAction(t *testing.T) {
	db, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	var accounts []model.AccountInfo
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		accounts = append(accounts, batchAccount(id, id+"@example.test", id, "fictional"))
	}
	if err := db.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAccountDisabled("c", true); err != nil {
		t.Fatal(err)
	}
	var targets []store.AccountTarget
	for _, a := range db.GetAccounts() {
		targets = append(targets, store.TargetForAccount(a))
	}
	targets[3].Email = "changed@example.test"
	_, _, before := db.PoolStateSnapshotReadOnly()
	receipt, err := db.SetConfirmedAccountsDisabled(targets, true)
	_, _, after := db.PoolStateSnapshotReadOnly()
	if err != nil || after != before+1 || !slices.Equal(receipt.IDs(), []string{"a", "b", "e"}) || db.IsAccountDisabled("d") {
		t.Fatalf("changed %v: %v", receipt.IDs(), err)
	}
	// b 在确认之后被单独开关过，e 已被移除，c 原本就停用。撤销只能改 a。
	for _, disabled := range []bool{false, true} {
		if err := db.SetAccountDisabled("b", disabled); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.DeleteAccount("e"); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateAccountTags("a", []string{"local"}, "edited"); err != nil {
		t.Fatal(err)
	}
	changed, err := db.UndoAccountDisable(receipt)
	if err != nil || !slices.Equal(changed.IDs(), []string{"a"}) || db.IsAccountDisabled("a") || !db.IsAccountDisabled("b") || !db.IsAccountDisabled("c") {
		t.Fatalf("undo %v: %v", changed.IDs(), err)
	}
	a := db.GetAccountByEmail("a@example.test")
	if a == nil || a.CustomNote == nil || *a.CustomNote != "edited" {
		t.Fatal("undo overwrote unrelated edit")
	}
	if again, err := db.UndoAccountDisable(receipt); err != nil || len(again.IDs()) != 0 {
		t.Fatal("replayed undo")
	}
}
