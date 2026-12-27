package store

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestAccountStore_ApplySyncedAccounts_PreservesLocalInvariants(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	as, err := NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}

	localProxy := &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7890}
	primaryAcc := model.AccountInfo{
		ID:          "acc_local_primary",
		Profile:     model.AccountProfile{Email: "main@example.com", Name: "Old Name", Tier: model.TierPro},
		Tokens:      model.OAuthTokens{AccessToken: "live-at", RefreshToken: "1//same-rt"},
		IsActive:    true,
		ProxyConfig: localProxy,
		Status:      model.AccountStatusActive,
	}
	err = as.SaveAccount(primaryAcc)
	if err != nil {
		t.Fatalf("SaveAccount primary: %v", err)
	}
	if err := as.SetAccountDisabled(primaryAcc.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := as.UpdateCloudCodeProjectID(primaryAcc, "verified-local-project"); err != nil {
		t.Fatalf("UpdateCloudCodeProjectID: %v", err)
	}
	err = as.SaveAccount(model.AccountInfo{
		ID:      "acc_to_delete",
		Profile: model.AccountProfile{Email: "remove@example.com", Tier: model.TierFree},
		Tokens:  model.OAuthTokens{RefreshToken: "1//del-rt"},
		Status:  model.AccountStatusActive,
	})
	if err != nil {
		t.Fatalf("SaveAccount delete target: %v", err)
	}

	newNote := "来自新机器"
	res, err := as.ApplySyncedAccounts(AccountSyncMergeBatch{
		Upserts: []model.AccountInfo{
			{
				ID:                 "acc_remote_different_id",
				Profile:            model.AccountProfile{Email: "main@example.com", Name: "New Name", Tier: model.TierUltra},
				Tokens:             model.OAuthTokens{RefreshToken: "1//same-rt"},
				CustomNote:         &newNote,
				Tags:               []string{"主力"},
				UltraTier:          model.UltraTier20x,
				CloudCodeProjectID: "untrusted-remote-project",
				ProxyConfig:        nil,
			},
			{
				ID:                 "acc_added_remote",
				Disabled:           true,
				Profile:            model.AccountProfile{Email: "added@example.com", Name: "Added", Tier: model.TierPro},
				Tokens:             model.OAuthTokens{RefreshToken: "1//added-rt"},
				CloudCodeProjectID: "should-be-cleared",
				ProxyConfig:        &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "10.0.0.1", Port: 8080},
			},
		},
		DeleteEmails:    []string{"remove@example.com"},
		IncludeProxy:    false,
		MergeCustomTags: []string{"主力", "备用"},
	})
	if err != nil {
		t.Fatalf("ApplySyncedAccounts failed: %v", err)
	}
	if res.Added != 1 || res.Updated != 1 || res.Deleted != 1 {
		t.Fatalf("unexpected merge counts: %+v", res)
	}

	// 验证本机主号、原始 ID、CloudCodeProjectID、AccessToken、单账号代理全部受保护
	mainAcc := as.GetAccountByEmail("main@example.com")
	if mainAcc == nil {
		t.Fatal("main account missing")
	}
	if mainAcc.ID != "acc_local_primary" || !mainAcc.IsActive {
		t.Fatalf("expected local ID & active state preserved, got id=%s active=%v", mainAcc.ID, mainAcc.IsActive)
	}
	if !mainAcc.Disabled {
		t.Fatal("remote metadata cleared local disabled flag")
	}
	if mainAcc.CloudCodeProjectID != "verified-local-project" {
		t.Fatalf("expected local CloudCodeProjectID preserved, got %q", mainAcc.CloudCodeProjectID)
	}
	if mainAcc.Tokens.AccessToken != "live-at" {
		t.Fatalf("expected existing AccessToken preserved when RT unchanged, got %q", mainAcc.Tokens.AccessToken)
	}
	if mainAcc.ProxyConfig == nil || mainAcc.ProxyConfig.Port != 7890 {
		t.Fatalf("expected local proxy preserved when IncludeProxy=false, got %+v", mainAcc.ProxyConfig)
	}
	if mainAcc.CustomNote == nil || *mainAcc.CustomNote != newNote || mainAcc.UltraTier != model.UltraTier20x {
		t.Fatalf("expected synced metadata applied, got note=%v ultra=%s", mainAcc.CustomNote, mainAcc.UltraTier)
	}

	// 验证新增账号清除了外来 project ID 与代理
	addedAcc := as.GetAccountByEmail("added@example.com")
	if addedAcc == nil || addedAcc.Disabled || addedAcc.CloudCodeProjectID != "" || addedAcc.ProxyConfig != nil || addedAcc.IsActive {
		t.Fatalf("added account did not strip untrusted fields: %+v", addedAcc)
	}

	// 验证删除账号已移除且进入宿主抑制名单（防复活）
	if as.GetAccountByEmail("remove@example.com") != nil {
		t.Fatal("deleted account still exists")
	}
	if !as.IsHostSyncSuppressed("remove@example.com") {
		t.Fatal("deleted account must be added to suppressedHostSyncEmails")
	}
}
