package accountmgr

import (
	"slices"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestMetadataTagsKeepConcurrentNote(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	db, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	before := model.AccountInfo{ID: "a", Profile: model.AccountProfile{Email: "test@example.invalid"}, Tokens: model.OAuthTokens{RefreshToken: "fixture"}, CustomNote: new("before")}
	if err := db.SaveAccount(before); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateAccountNote(before.ID, "after"); err != nil {
		t.Fatal(err)
	}
	s := &Service{Accounts: db}
	tags := []string{"added"}
	if err := s.UpdateMetadata(before, nil, nil, nil, &tags, nil, nil); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.GetAccounts()[0]
	if model.StringOrEmpty(got.CustomNote) != "after" || !slices.Equal(got.Tags, tags) {
		t.Fatal("仅更新标签覆盖了并发修改的备注")
	}
	before.Profile.Email = "other@example.invalid"
	if err := s.UpdateMetadata(before, nil, nil, nil, &[]string{}, new(""), nil); err == nil {
		t.Fatal("账号身份变更后不应继续修改标签和备注")
	}
}

func TestMetadataPinUsesRequestedState(t *testing.T) {
	db, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	before := model.AccountInfo{ID: "a", Profile: model.AccountProfile{Email: "pin@example.invalid"}, Tokens: model.OAuthTokens{RefreshToken: "fixture"}}
	if err := db.SaveAccount(before); err != nil {
		t.Fatal(err)
	}
	s := &Service{Accounts: db}
	if err := s.TogglePinAccount(before.ID); err != nil {
		t.Fatal(err)
	}
	// 入参仍是未置顶的快照。目标可能与磁盘值相同，也可能与旧快照相同。
	for _, want := range []bool{true, false, true, true} {
		if err := s.UpdateMetadata(before, nil, &want, nil, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if got := db.GetAccounts()[0].IsPinned; got != want {
			t.Fatalf("指定置顶 %v，实际 %v", want, got)
		}
	}
}
