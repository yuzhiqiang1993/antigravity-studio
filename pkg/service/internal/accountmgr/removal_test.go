package accountmgr

import (
	"slices"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestRemovalUsesCommittedIDsOnly(t *testing.T) {
	db, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	accounts := []model.AccountInfo{
		{ID: "a", Profile: model.AccountProfile{Email: "primary@example.org"}, IsActive: true},
		{ID: "b", Profile: model.AccountProfile{Email: "expired@example.org"}, Status: model.AccountStatusExpired},
		{ID: "c", Profile: model.AccountProfile{Email: "keep@example.org"}, Status: model.AccountStatusError},
	}
	if err := db.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	var unbound []string
	events := 0
	s := Service{Accounts: db, EnforceRelay: func() { events++ }, UnbindAccountBrowser: func(ids ...string) { unbound = append(unbound, ids...) }}
	count, err := s.CleanInvalidAccountsIn(map[string]string{"a": "primary@example.org", "b": "expired@example.org", "c": "old@example.org"})
	if err != nil || count != 1 || !slices.Equal(unbound, []string{"b"}) || events != 1 {
		t.Fatalf("cleanup %v %v", unbound, err)
	}
	if err := s.DeleteAccount("keep@example.org"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAccount("keep@example.org"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(unbound, []string{"b", "c"}) || events != 2 {
		t.Fatal("email selector or missing account affected wrong binding")
	}
}
