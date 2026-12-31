package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func switchStoreFixture(t *testing.T) (*AccountStore, model.AccountInfo) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(home, "shared"))
	s, err := NewAccountStore(NewAppDataPaths(filepath.Join(home, "studio")))
	if err != nil {
		t.Fatal(err)
	}
	idToken := "old-id-token"
	accounts := []model.AccountInfo{
		{ID: "first", IsActive: true, Profile: model.AccountProfile{Email: "first@example.com"}, Tokens: model.OAuthTokens{AccessToken: "first-token"}},
		{ID: "target", Status: model.AccountStatusExpired, Profile: model.AccountProfile{Email: "target@example.com", Name: "old-name", Tier: model.TierFree, AvatarURL: "old-avatar"}, Tokens: model.OAuthTokens{AccessToken: "old-token", RefreshToken: "old-refresh", IDToken: &idToken}, Tags: []string{"keep"}},
		{ID: "last", Profile: model.AccountProfile{Email: "last@example.com"}, Tokens: model.OAuthTokens{AccessToken: "last-token"}},
	}
	if err := s.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	target := accounts[1]
	target.Profile.Name, target.Profile.Tier, target.Profile.AvatarURL = "new-name", model.TierPro, "new-avatar"
	target.Tokens = model.OAuthTokens{AccessToken: "new-token", ExpiryTimestamp: 1234}
	return s, target
}

func TestCommitSwitchedAccountReorderAndMirror(t *testing.T) {
	s, target := switchStoreFixture(t)
	if err := s.CommitSwitchedAccount(target); err != nil {
		t.Fatal(err)
	}
	accounts := s.GetAccounts()
	if accounts[0].ID != target.ID || accounts[1].ID != "first" || accounts[2].ID != "last" || s.GetActiveAccountID() != target.ID {
		t.Fatal("reorder selected a stale slice element")
	}
	if accounts[0].Profile != target.Profile || accounts[0].Status != model.AccountStatusActive || accounts[0].Tokens.RefreshToken != "old-refresh" || accounts[0].Tokens.IDToken == nil {
		t.Fatal("committed target lost merged state")
	}
	for i, account := range accounts {
		if account.IsActive != (i == 0) {
			t.Fatal("active flags disagree with order")
		}
	}
	raw, err := os.ReadFile(filepath.Join(s.paths.SharedRuntimeDir(), "active-account.json"))
	if err != nil {
		t.Fatal(err)
	}
	var mirror model.ActiveAccountSnapshot
	if err := json.Unmarshal(raw, &mirror); err != nil {
		t.Fatal(err)
	}
	if mirror.AccountID != target.ID || mirror.Email != target.Profile.Email {
		t.Fatal("mirror points to the displaced account")
	}
}

func TestCommitSwitchedAccountRestoresCompleteState(t *testing.T) {
	for _, mode := range []string{"existing", "inserted", "absent account file"} {
		t.Run(mode, func(t *testing.T) {
			s, target := switchStoreFixture(t)
			if mode == "inserted" {
				target.ID, target.Profile.Email = "new", "new@example.com"
			}
			if mode == "absent account file" {
				if err := os.Remove(s.accountPath); err != nil {
					t.Fatal(err)
				}
			}
			beforeAccounts, beforeID := s.GetAccounts(), s.GetActiveAccountID()
			beforeBytes, beforeErr := os.ReadFile(s.accountPath)
			mirrorErr := errors.New("mirror denied")
			err := s.commitSwitchedAccount(target, func(model.AccountInfo) error { return mirrorErr })
			if !errors.Is(err, mirrorErr) {
				t.Fatalf("lost mirror failure: %v", err)
			}
			if !reflect.DeepEqual(s.GetAccounts(), beforeAccounts) || s.GetActiveAccountID() != beforeID {
				t.Fatal("status/profile/order/tokens/active state was not restored")
			}
			afterBytes, afterErr := os.ReadFile(s.accountPath)
			if errors.Is(beforeErr, os.ErrNotExist) {
				if !errors.Is(afterErr, os.ErrNotExist) {
					t.Fatal("compensation created a previously absent file")
				}
			} else if afterErr != nil || !bytes.Equal(beforeBytes, afterBytes) {
				t.Fatal("compensation did not restore original account bytes")
			}
		})
	}
}

func TestCommitSwitchedAccountSaveFailureDoesNotPublish(t *testing.T) {
	s, target := switchStoreFixture(t)
	beforeAccounts, beforeID := s.GetAccounts(), s.GetActiveAccountID()
	link := filepath.Join(filepath.Dir(s.accountPath), "blocked-symlink.json")
	if err := os.Symlink(s.accountPath, link); err != nil {
		t.Skipf("symlink fixture unavailable: %v", err)
	}
	s.accountPath = link
	err := s.commitSwitchedAccount(target, func(model.AccountInfo) error { t.Fatal("mirror written after failed account save"); return nil })
	if err == nil {
		t.Fatal("atomic writer accepted the symlink")
	}
	if s.GetActiveAccountID() != beforeID || !reflect.DeepEqual(s.GetAccounts(), beforeAccounts) {
		t.Fatal("failed save published a new active account")
	}
}

func TestCustomTagSaveFailureDoesNotPublish(t *testing.T) {
	for _, operation := range []string{"create", "rename", "delete", "batch"} {
		t.Run(operation, func(t *testing.T) {
			s, _ := switchStoreFixture(t)
			if err := s.SetCustomTags([]string{"keep"}); err != nil {
				t.Fatal(err)
			}
			beforeAccounts, beforeTags := s.GetAccounts(), s.GetCustomTags()
			accountPath := s.accountPath
			s.accountPath = t.TempDir() // 目录不能替换为账号文件。
			var err error
			switch operation {
			case "batch":
				var changed int
				changed, err = s.BatchUpdateAccountTags(map[string]string{"target": "target@example.com"}, []string{"keep"}, true)
				if changed != 0 {
					t.Fatal("failed batch reported changes")
				}
			case "create":
				err = s.CreateCustomTag("new")
			case "rename":
				err = s.RenameCustomTag("keep", "new")
			case "delete":
				err = s.DeleteCustomTag("keep")
			}
			if err == nil {
				t.Fatal("expected account write failure")
			}
			if !reflect.DeepEqual(s.GetCustomTags(), beforeTags) || !reflect.DeepEqual(s.GetAccounts(), beforeAccounts) {
				t.Fatal("failed tag operation changed in-memory state")
			}
			s.accountPath = accountPath
			if err := s.SaveAccounts(s.GetAccounts()); err != nil {
				t.Fatal(err)
			}
			reloaded, err := NewAccountStore(s.paths)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(reloaded.GetCustomTags(), beforeTags) || !reflect.DeepEqual(reloaded.GetAccounts(), beforeAccounts) {
				t.Fatal("later save persisted a failed tag operation")
			}
		})
	}
}

func TestUpdateTokensPreservesExistingBehavior(t *testing.T) {
	s, _ := switchStoreFixture(t)
	if err := s.UpdateTokens("TARGET@EXAMPLE.COM", model.OAuthTokens{AccessToken: "renewed", ExpiryTimestamp: 12345}, "new-name", "new-avatar"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewAccountStore(s.paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.GetAccounts()[1]
	if got.Tokens.AccessToken != "renewed" || got.Tokens.RefreshToken != "old-refresh" || got.Tokens.IDToken == nil || *got.Tokens.IDToken != "old-id-token" || got.Profile.Name != "new-name" || got.Profile.AvatarURL != "new-avatar" || got.Status != model.AccountStatusActive || reloaded.GetActiveAccountID() != "first" {
		t.Fatal("email lookup or credential merge changed")
	}
	if err := s.UpdateTokens("missing@example.com", model.OAuthTokens{AccessToken: "unused"}, "", ""); err == nil {
		t.Fatal("missing account was accepted")
	}
}

func TestUpdateTokensIfUnchangedSnapshotAndMerge(t *testing.T) {
	s, _ := switchStoreFixture(t)
	original := s.GetAccounts()[1]
	original.Tokens.TokenType = "Bearer"
	password := "proxy-password"
	original.ProxyConfig = &model.AccountProxyConfig{Host: "proxy.local", Password: &password}
	original.Tags = []string{"saved-tag"}
	if err := s.SaveAccount(original); err != nil {
		t.Fatal(err)
	}
	snapshot := s.GetAccounts()[1].Tokens
	*original.Tokens.IDToken = "changed outside store"
	password = "changed outside store"
	original.ProxyConfig.Host, original.Tags[0] = "changed", "changed"
	input := s.GetAccounts()
	if err := s.SaveAccounts(input); err != nil {
		t.Fatal(err)
	}
	input[1].ID = "changed outside store"
	*input[1].Tokens.IDToken = "changed list input"
	*input[1].ProxyConfig.Password = "changed list input"
	input[1].ProxyConfig.Host, input[1].Tags[0] = "changed", "changed"
	if got := s.GetAccounts()[1]; got.ProxyConfig.Host != "proxy.local" || *got.ProxyConfig.Password != "proxy-password" || got.Tags[0] != "saved-tag" {
		t.Fatal("account snapshot shares proxy configuration or tags")
	}
	other := s.GetAccounts()[1].Tokens
	*other.IDToken = "changed list snapshot"
	single, err := s.GetAccount(context.Background(), "target")
	if err != nil {
		t.Fatal(err)
	}
	*single.Tokens.IDToken = "changed single snapshot"
	loaded, err := s.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	*loaded.Accounts[1].Tokens.IDToken = "changed loaded snapshot"
	loaded.Accounts[1].Tokens.RefreshToken = "changed loaded refresh token"
	if got := s.GetAccounts()[1].Tokens; *got.IDToken != "old-id-token" || got.RefreshToken != "old-refresh" {
		t.Fatal("account input or snapshot shares stored credentials")
	}
	committed, err := s.UpdateTokensIfUnchanged("target", snapshot, model.OAuthTokens{AccessToken: "renewed", ExpiryTimestamp: 12345})
	if err != nil || !committed {
		t.Fatalf("conditional commit: committed=%v err=%v", committed, err)
	}
	reloaded, err := NewAccountStore(s.paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.GetAccounts()[1]
	if got.Tokens.AccessToken != "renewed" || got.Tokens.RefreshToken != "old-refresh" || got.Tokens.TokenType != "Bearer" || got.Tokens.ExpiryTimestamp != 12345 || got.Tokens.IDToken == nil || *got.Tokens.IDToken != "old-id-token" || got.Status != model.AccountStatusActive {
		t.Fatal("conditional commit failed to merge and persist credentials")
	}
}

func TestUpdateTokensIfUnchangedPreservesConcurrentMetadata(t *testing.T) {
	s, _ := switchStoreFixture(t)
	account := s.GetAccounts()[1]
	expected := account.Tokens
	account.Profile.Name = "updated name"
	account.Tags = []string{"updated tag"}
	if err := s.SaveAccount(account); err != nil {
		t.Fatal(err)
	}
	committed, err := s.UpdateTokensIfUnchanged(account.ID, expected, model.OAuthTokens{AccessToken: "renewed", ExpiryTimestamp: 12345})
	if err != nil || !committed {
		t.Fatalf("unchanged credentials rejected: committed=%v err=%v", committed, err)
	}
	got := s.GetAccounts()[1]
	if got.Profile.Name != "updated name" || !reflect.DeepEqual(got.Tags, []string{"updated tag"}) || got.Tokens.AccessToken != "renewed" || got.Tokens.RefreshToken != "old-refresh" {
		t.Fatal("conditional token update lost concurrent metadata")
	}
}

func TestUpdateTokensIfUnchangedRejectsStaleSnapshot(t *testing.T) {
	for _, change := range []string{"access", "refresh", "expiry", "token-type", "id-token", "deleted", "same-email-new-id"} {
		t.Run(change, func(t *testing.T) {
			s, _ := switchStoreFixture(t)
			original := s.GetAccounts()[1]
			expected := original.Tokens
			updated := original
			switch change {
			case "access":
				updated.Tokens.AccessToken = "new-access"
			case "refresh":
				updated.Tokens.RefreshToken = "new-refresh"
			case "expiry":
				updated.Tokens.ExpiryTimestamp = 123
			case "token-type":
				updated.Tokens.TokenType = "new-type"
			case "id-token":
				newID := "new-id"
				updated.Tokens.IDToken = &newID
			case "deleted", "same-email-new-id":
				if err := s.DeleteAccount(original.ID); err != nil {
					t.Fatal(err)
				}
				if change == "same-email-new-id" {
					updated.ID = "replacement"
					if err := s.SaveAccount(updated); err != nil {
						t.Fatal(err)
					}
				}
			default:
				t.Fatal("unknown test case")
			}
			if change != "deleted" && change != "same-email-new-id" {
				if err := s.SaveAccount(updated); err != nil {
					t.Fatal(err)
				}
			}
			wantAccounts := s.GetAccounts()
			wantBytes, err := os.ReadFile(s.accountPath)
			if err != nil {
				t.Fatal(err)
			}
			committed, err := s.UpdateTokensIfUnchanged(original.ID, expected, model.OAuthTokens{AccessToken: "stale-result"})
			if err != nil || committed {
				t.Fatalf("stale snapshot accepted: committed=%v err=%v", committed, err)
			}
			gotBytes, err := os.ReadFile(s.accountPath)
			if err != nil || !bytes.Equal(gotBytes, wantBytes) || !reflect.DeepEqual(s.GetAccounts(), wantAccounts) {
				t.Fatal("rejected token update changed persisted or in-memory accounts")
			}
		})
	}
}

func TestUpdateTokensIfUnchangedSaveFailureDoesNotPublish(t *testing.T) {
	s, _ := switchStoreFixture(t)
	original := s.GetAccounts()[1]
	beforeAccounts, beforeID := s.GetAccounts(), s.GetActiveAccountID()
	s.accountPath = t.TempDir()
	committed, err := s.UpdateTokensIfUnchanged(original.ID, original.Tokens, model.OAuthTokens{AccessToken: "renewed"})
	if err == nil || committed || s.GetActiveAccountID() != beforeID || !reflect.DeepEqual(s.GetAccounts(), beforeAccounts) {
		t.Fatalf("failed save published state: committed=%v err=%v", committed, err)
	}
}

func TestCommitSwitchedAccountReportsCompensationFailure(t *testing.T) {
	s, target := switchStoreFixture(t)
	beforeAccounts, beforeID := s.GetAccounts(), s.GetActiveAccountID()
	mirrorErr := errors.New("mirror failed")
	err := s.commitSwitchedAccount(target, func(model.AccountInfo) error {
		if err := os.Remove(s.accountPath); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(s.accountPath, 0700); err != nil {
			t.Fatal(err)
		}
		return mirrorErr
	})
	if !errors.Is(err, mirrorErr) || !strings.Contains(err.Error(), "补偿账号文件失败") {
		t.Fatalf("lost original or compensation error: %v", err)
	}
	if s.GetActiveAccountID() != beforeID || !reflect.DeepEqual(s.GetAccounts(), beforeAccounts) {
		t.Fatal("failed compensation left new in-memory state published")
	}
}

func TestSuspendedAccountPreservedAcrossSwitchHostSyncAndTokenRenewal(t *testing.T) {
	s, target := switchStoreFixture(t)
	if err := s.SaveQuotaSnapshot(target.ID, model.AccountQuotaSnapshot{
		AccountID:               target.ID,
		Email:                   target.Profile.Email,
		Tier:                    model.TierPro,
		IsPro:                   true,
		HasAdvancedModelsCohort: true,
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-argon-high"},
			{ID: "claude-opus-5-5-high"},
		},
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot: %v", err)
	}

	tosMsg := `[{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}]`
	if err := s.MarkAccountStatus(target.ID, model.AccountStatusError, &tosMsg); err != nil {
		t.Fatalf("MarkAccountStatus: %v", err)
	}

	snap, ok := s.GetQuotaSnapshot(target.ID)
	if !ok || !snap.IsForbidden || !snap.HasAdvancedModelsCohort || len(snap.Models) != 0 {
		t.Fatalf("MarkAccountStatus should close quota snapshot as forbidden while preserving cohort, got ok=%v snap=%+v", ok, snap)
	}

	assertStillSuspended := func(stage string) model.AccountInfo {
		t.Helper()
		got, err := s.GetAccount(context.Background(), target.ID)
		if err != nil {
			t.Fatalf("%s: GetAccount: %v", stage, err)
		}
		if got.Status != model.AccountStatusError || got.LastErrorMessage == nil || !strings.Contains(*got.LastErrorMessage, "TOS_VIOLATION") {
			t.Fatalf("%s: suspension lost, status=%q err=%v", stage, got.Status, got.LastErrorMessage)
		}
		return *got
	}

	// 1. 切号（CommitSwitchedAccount）不能把封禁账号洗白成 ACTIVE
	if err := s.commitSwitchedAccount(target, func(model.AccountInfo) error { return nil }); err != nil {
		t.Fatalf("commitSwitchedAccount: %v", err)
	}
	accAfterSwitch := assertStillSuspended("CommitSwitchedAccount")

	// 2. 宿主后台同步（ImportHostSyncedAccount）传入 Status=ACTIVE 不能覆盖封禁状态
	incomingActive := model.AccountInfo{
		ID:       target.ID,
		Profile:  target.Profile,
		Tokens:   target.Tokens,
		IsActive: true,
		Status:   model.AccountStatusActive,
	}
	if _, err := s.ImportHostSyncedAccount(incomingActive); err != nil {
		t.Fatalf("ImportHostSyncedAccount: %v", err)
	}
	accAfterHostSync := assertStillSuspended("ImportHostSyncedAccount")

	// 3. 后台 OAuth Token 续签（UpdateTokensIfUnchanged）不能覆盖封禁状态
	committed, err := s.UpdateTokensIfUnchanged(target.ID, accAfterHostSync.Tokens, model.OAuthTokens{
		AccessToken:     "renewed-access",
		RefreshToken:    accAfterHostSync.Tokens.RefreshToken,
		ExpiryTimestamp: 9999999999,
	})
	if err != nil || !committed {
		t.Fatalf("UpdateTokensIfUnchanged: committed=%v err=%v", committed, err)
	}
	_ = accAfterSwitch
	assertStillSuspended("UpdateTokensIfUnchanged")
}

func TestBatchTagsMergeLatestAccountState(t *testing.T) {
	s, _ := switchStoreFixture(t)
	selected := map[string]string{
		"first": "first@example.com", "target": "target@example.com",
		"last": "replaced@example.com", "removed": "removed@example.com",
	}
	if err := s.UpdateAccountTags("target", []string{"work", "jp"}, "new note"); err != nil {
		t.Fatal(err)
	}
	_, _, before := s.PoolStateSnapshotReadOnly()
	for _, tc := range []struct {
		remove  bool
		tags    []string
		changed int
	}{
		{false, []string{"jp", " vip ", "vip"}, 2},
		{false, []string{"vip"}, 0},
		{true, []string{"jp"}, 2},
	} {
		if got, err := s.BatchUpdateAccountTags(selected, tc.tags, tc.remove); err != nil || got != tc.changed {
			t.Fatalf("batch tags %+v: changed=%d err=%v", tc, got, err)
		}
	}
	if _, _, after := s.PoolStateSnapshotReadOnly(); after != before+2 {
		t.Fatal("expected one commit per non-empty batch")
	}
	reloaded, err := NewAccountStore(s.paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.GetAccountByEmail("target@example.com")
	if got == nil || !reflect.DeepEqual(got.Tags, []string{"work", "vip"}) || model.StringOrEmpty(got.CustomNote) != "new note" {
		t.Fatal("batch lost an independent note or tag")
	}
	if !slices.Contains(reloaded.GetCustomTags(), "vip") || !slices.Contains(reloaded.GetCustomTags(), "jp") {
		t.Fatal("global tag list was not updated or lost a retained tag")
	}
	if last := reloaded.GetAccountByEmail("last@example.com"); last == nil || len(last.Tags) != 0 {
		t.Fatal("batch changed an account whose identity no longer matched")
	}
}
