package store_test

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestAccountStore_ExtendedFeatures(t *testing.T) {
	tempDir := t.TempDir()
	paths := store.NewAppDataPaths(tempDir)

	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("failed to init account store: %v", err)
	}

	// 1. 初始化账号
	acc1 := model.AccountInfo{
		ID: "acc_1",
		Profile: model.AccountProfile{
			Email: "demo018@lab.test",
			Name:  "Alice",
		},
		Tokens: model.OAuthTokens{
			AccessToken:  "at_1",
			RefreshToken: "rt_1",
		},
		IsActive: true,
		Status:   model.AccountStatusActive,
		Tags:     []string{"work", "vip"},
	}
	acc2 := model.AccountInfo{
		ID: "acc_2",
		Profile: model.AccountProfile{
			Email: "demo019@lab.test",
			Name:  "Bob",
		},
		Tokens: model.OAuthTokens{
			AccessToken:  "at_2",
			RefreshToken: "rt_2",
		},
		IsActive: false,
		Status:   model.AccountStatusError, // 失效账号
		Tags:     []string{"test", "vip"},
	}
	_ = accountStore.SaveAccount(acc1)
	_ = accountStore.SaveAccount(acc2)

	// 2. 测试置顶切换
	if err := accountStore.TogglePinAccount("acc_1"); err != nil {
		t.Fatalf("TogglePinAccount failed: %v", err)
	}
	accounts := accountStore.GetAccounts()
	if !accounts[0].IsPinned {
		t.Errorf("expected acc_1 to be pinned")
	}

	// 再次切换取消置顶
	_ = accountStore.TogglePinAccount("acc_1")
	accounts = accountStore.GetAccounts()
	if accounts[0].IsPinned {
		t.Errorf("expected acc_1 to be unpinned")
	}

	// 3. 测试全局标签管理
	if err := accountStore.CreateCustomTag("marketing"); err != nil {
		t.Fatalf("CreateCustomTag failed: %v", err)
	}
	tags := accountStore.GetCustomTags()
	found := false
	for _, tg := range tags {
		if tg == "marketing" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected marketing in custom tags")
	}

	// 重命名标签级联更新
	if err := accountStore.RenameCustomTag("vip", "vip_plus"); err != nil {
		t.Fatalf("RenameCustomTag failed: %v", err)
	}
	accounts = accountStore.GetAccounts()
	for _, a := range accounts {
		hasVipPlus := false
		for _, tg := range a.Tags {
			if tg == "vip_plus" {
				hasVipPlus = true
			}
			if tg == "vip" {
				t.Errorf("expected old tag 'vip' to be removed from account %s", a.ID)
			}
		}
		if !hasVipPlus {
			t.Errorf("expected account %s to have renamed tag 'vip_plus'", a.ID)
		}
	}

	// 删除标签级联移除
	if err := accountStore.DeleteCustomTag("test"); err != nil {
		t.Fatalf("DeleteCustomTag failed: %v", err)
	}
	accounts = accountStore.GetAccounts()
	for _, a := range accounts {
		for _, tg := range a.Tags {
			if tg == "test" {
				t.Errorf("expected tag 'test' to be deleted from account %s", a.ID)
			}
		}
	}

	// 4. 清理失效账号 (acc_2 状态为 ERROR，且非激活状态，应被清理)
	removed, err := accountStore.CleanInvalidAccounts()
	if err != nil {
		t.Fatalf("CleanInvalidAccounts failed: %v", err)
	}
	if removed != 1 {
		t.Errorf("expected 1 removed account, got %d", removed)
	}
	accounts = accountStore.GetAccounts()
	if len(accounts) != 1 || accounts[0].ID != "acc_1" {
		t.Errorf("expected only acc_1 to remain, got %v", accounts)
	}

	// 5. 测试 CommitSwitchedAccount
	newActiveAcc := model.AccountInfo{
		ID: "acc_3",
		Profile: model.AccountProfile{
			Email: "demo020@lab.test",
			Name:  "Carol",
		},
		Tokens: model.OAuthTokens{
			AccessToken:  "at_3",
			RefreshToken: "rt_3",
		},
	}
	if err := accountStore.CommitSwitchedAccount(newActiveAcc); err != nil {
		t.Fatalf("CommitSwitchedAccount failed: %v", err)
	}
	if accountStore.GetActiveAccountID() != "acc_3" {
		t.Errorf("expected active account ID to be acc_3, got %s", accountStore.GetActiveAccountID())
	}
}
