package store

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func newParityStore(t *testing.T) *AccountStore {
	t.Helper()
	as, err := NewAccountStore(NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	return as
}

func sampleAccount(id, email, refresh string) model.AccountInfo {
	return model.AccountInfo{
		ID:      id,
		Profile: model.AccountProfile{Email: email, Name: "N", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{AccessToken: "at", RefreshToken: refresh, ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
		Status:  model.AccountStatusActive,
	}
}

// KMP saveAccount 按邮箱匹配并保留已有 ID，重复导入同一邮箱不得产生第二个账号。
func TestSaveAccountMatchesByEmailAndPreservesID(t *testing.T) {
	as := newParityStore(t)

	first := sampleAccount("acc_legacy123", "user@example.com", "rt-1")
	if err := as.SaveAccount(first); err != nil {
		t.Fatalf("save first: %v", err)
	}

	// 同一邮箱、不同（新的确定性）ID 再次导入
	second := sampleAccount("acc_e16246addf9a5867", "USER@example.com", "rt-2")
	if err := as.SaveAccount(second); err != nil {
		t.Fatalf("save second: %v", err)
	}

	accounts := as.GetAccounts()
	if len(accounts) != 1 {
		t.Fatalf("expected 1 account after re-import, got %d", len(accounts))
	}
	if accounts[0].ID != "acc_legacy123" {
		t.Errorf("existing ID must be preserved, got %q", accounts[0].ID)
	}
	if accounts[0].Tokens.RefreshToken != "rt-2" {
		t.Errorf("tokens should be updated, got %q", accounts[0].Tokens.RefreshToken)
	}
}

// 认证导入必须保留用户维护的备注、标签与资料（KMP authenticationImport=true）。
func TestSaveAccountMergeKeepsUserFields(t *testing.T) {
	as := newParityStore(t)

	note := "工作号"
	first := sampleAccount("acc_x", "u@example.com", "rt-1")
	first.CustomNote = &note
	first.Tags = []string{"work", "prod"}
	first.Profile.Name = "Original Name"
	if err := as.SaveAccount(first); err != nil {
		t.Fatalf("save: %v", err)
	}

	second := sampleAccount("acc_x", "u@example.com", "rt-2")
	second.CustomNote = nil
	second.Tags = nil
	second.Profile.Name = ""
	if err := as.ImportAuthenticatedAccount(second); err != nil {
		t.Fatalf("re-save: %v", err)
	}

	got := as.GetAccounts()[0]
	if got.CustomNote == nil || *got.CustomNote != "工作号" {
		t.Errorf("custom note must be preserved, got %v", got.CustomNote)
	}
	if len(got.Tags) != 2 {
		t.Errorf("tags must be preserved, got %v", got.Tags)
	}
	if got.Profile.Name != "Original Name" {
		t.Errorf("name must be preserved when incoming is empty, got %q", got.Profile.Name)
	}
}

// 普通 SaveAccount（非认证导入）允许用户清空备注或更新代理配置。
func TestUpsertAccountAllowsClearingFields(t *testing.T) {
	as := newParityStore(t)
	note := "原始备注"
	acc := sampleAccount("acc_edit", "edit@example.com", "rt-edit")
	acc.CustomNote = &note
	acc.ProxyConfig = &model.AccountProxyConfig{Enabled: true, Host: "127.0.0.1", Port: 8080}
	if err := as.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}

	// 用户修改：清空备注与代理配置
	acc.CustomNote = nil
	acc.ProxyConfig = nil
	if err := as.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}

	got := as.GetAccounts()[0]
	if got.CustomNote != nil {
		t.Errorf("expected custom note cleared, got %v", got.CustomNote)
	}
	if got.ProxyConfig != nil {
		t.Errorf("expected proxy config cleared, got %+v", got.ProxyConfig)
	}
	if got.ID != "acc_edit" {
		t.Errorf("id should remain acc_edit, got %s", got.ID)
	}
}

func TestAccountStoreSpecificMutators(t *testing.T) {
	as := newParityStore(t)
	acc := sampleAccount("acc_m", "mutate@example.com", "rt-m")
	if err := as.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}

	// 1. UpdateAccountNote
	if err := as.UpdateAccountNote("mutate@example.com", "new-note"); err != nil {
		t.Fatal(err)
	}
	if got := as.GetAccounts()[0]; got.CustomNote == nil || *got.CustomNote != "new-note" {
		t.Errorf("note not updated: %v", got.CustomNote)
	}
	if err := as.UpdateAccountNote("acc_m", ""); err != nil {
		t.Fatal(err)
	}
	if got := as.GetAccounts()[0]; got.CustomNote != nil {
		t.Errorf("note not cleared: %v", got.CustomNote)
	}

	// 2. UpdateAccountTier
	if err := as.UpdateAccountTier("mutate@example.com", model.TierUltra); err != nil {
		t.Fatal(err)
	}
	if got := as.GetAccounts()[0]; got.Profile.Tier != model.TierUltra {
		t.Errorf("tier not updated: %s", got.Profile.Tier)
	}

	// 3. UpdateAccountProxyConfig
	cfg := &model.AccountProxyConfig{Enabled: true, Host: "127.0.0.1", Port: 9999}
	if err := as.UpdateAccountProxyConfig("acc_m", cfg); err != nil {
		t.Fatal(err)
	}
	if got := as.GetAccounts()[0]; got.ProxyConfig == nil || got.ProxyConfig.Port != 9999 {
		t.Errorf("proxy config not updated: %+v", got.ProxyConfig)
	}
	if err := as.UpdateAccountProxyConfig("mutate@example.com", nil); err != nil {
		t.Fatal(err)
	}
	if got := as.GetAccounts()[0]; got.ProxyConfig != nil {
		t.Errorf("proxy config not cleared: %+v", got.ProxyConfig)
	}
}

// 认证导入应使用新资料覆盖旧 name/tier，同时保留旧 ID、tokens 与用户字段。
func TestAuthenticationImportMergesProfileAndKeepsIdentity(t *testing.T) {
	as := newParityStore(t)
	note := "工作号"
	first := sampleAccount("acc_legacy", "u@example.com", "rt-old")
	first.Profile.Name = "Old"
	first.Profile.Tier = model.TierFree
	first.CustomNote = &note
	first.Tags = []string{"work"}
	first.IsPinned = true
	if err := as.SaveAccount(first); err != nil {
		t.Fatalf("save first: %v", err)
	}

	incoming := sampleAccount("acc_new", "U@example.com", "")
	incoming.Tokens.AccessToken = "at-new"
	incoming.Profile.Name = "New"
	incoming.Profile.Tier = model.TierPro
	if err := as.ImportAuthenticatedAccount(incoming); err != nil {
		t.Fatalf("save incoming: %v", err)
	}

	accounts := as.GetAccounts()
	if len(accounts) != 1 {
		t.Fatalf("expected one merged account, got %d", len(accounts))
	}
	got := accounts[0]
	if got.ID != "acc_legacy" {
		t.Errorf("id = %q, want acc_legacy", got.ID)
	}
	if got.Profile.Name != "New" || got.Profile.Tier != model.TierPro {
		t.Errorf("profile not updated: %+v", got.Profile)
	}
	if got.Tokens.RefreshToken != "rt-old" {
		t.Errorf("refresh token should be preserved, got %q", got.Tokens.RefreshToken)
	}
	if got.CustomNote == nil || *got.CustomNote != note || len(got.Tags) != 1 || !got.IsPinned {
		t.Errorf("user fields must be preserved: %+v", got)
	}
}

// 池为空时首个账号自动 active；已有池时非 active 导入不得抢占 active。
func TestSaveAccountNormalizesSingleActive(t *testing.T) {
	as := newParityStore(t)
	first := sampleAccount("a", "a@example.com", "rt-a")
	if err := as.SaveAccount(first); err != nil {
		t.Fatal(err)
	}
	second := sampleAccount("b", "b@example.com", "rt-b")
	second.IsActive = false
	if err := as.SaveAccount(second); err != nil {
		t.Fatal(err)
	}

	accounts := as.GetAccounts()
	activeCount := 0
	for _, acc := range accounts {
		if acc.IsActive {
			activeCount++
		}
	}
	if activeCount != 1 {
		t.Errorf("expected exactly one active account, got %d: %+v", activeCount, accounts)
	}
	if as.GetActiveAccountID() != "a" {
		t.Errorf("first account should remain active, got %q", as.GetActiveAccountID())
	}
}

// 删除当前 active 后自动提升剩余首个账号；按邮箱删除同样生效。
func TestDeleteAccountByEmailPromotesNextActive(t *testing.T) {
	as := newParityStore(t)
	first := sampleAccount("a", "a@example.com", "rt-a")
	first.IsActive = true
	second := sampleAccount("b", "b@example.com", "rt-b")
	if err := as.SaveAccount(first); err != nil {
		t.Fatal(err)
	}
	if err := as.SaveAccount(second); err != nil {
		t.Fatal(err)
	}

	if err := as.DeleteAccount("A@example.com"); err != nil {
		t.Fatal(err)
	}
	accounts := as.GetAccounts()
	if len(accounts) != 1 || accounts[0].ID != "b" {
		t.Fatalf("unexpected accounts after delete: %+v", accounts)
	}
	if as.GetActiveAccountID() != "b" || !accounts[0].IsActive {
		t.Errorf("next account should be active, activeId=%q accounts=%+v", as.GetActiveAccountID(), accounts)
	}
}

func TestUpdateAccountTagsTrimsDedupesAndClearsNote(t *testing.T) {
	as := newParityStore(t)
	note := "old note"
	account := sampleAccount("a", "a@example.com", "rt")
	account.CustomNote = &note
	if err := as.SaveAccount(account); err != nil {
		t.Fatal(err)
	}
	if err := as.UpdateAccountTags("a", []string{" work ", "work", "", "prod"}, ""); err != nil {
		t.Fatal(err)
	}

	got := as.GetAccounts()[0]
	if len(got.Tags) != 2 || got.Tags[0] != "work" || got.Tags[1] != "prod" {
		t.Errorf("tags = %v", got.Tags)
	}
	if got.CustomNote != nil {
		t.Errorf("empty note should clear old note, got %v", got.CustomNote)
	}
	tags := as.GetCustomTags()
	if len(tags) != 2 || tags[0] != "work" || tags[1] != "prod" {
		t.Errorf("global tags = %v", tags)
	}
}

// 无效账号（邮箱非法或无凭据）必须被拒绝入库。
func TestSaveAccountRejectsInvalid(t *testing.T) {
	as := newParityStore(t)

	bad := sampleAccount("acc_bad", "not-an-email", "rt")
	if err := as.SaveAccount(bad); err == nil {
		t.Error("expected rejection for invalid email")
	}

	noTokens := model.AccountInfo{
		ID:      "acc_none",
		Profile: model.AccountProfile{Email: "a@example.com"},
	}
	if err := as.SaveAccount(noTokens); err == nil {
		t.Error("expected rejection when no access/refresh token")
	}

	if got := len(as.GetAccounts()); got != 0 {
		t.Errorf("invalid accounts must not be persisted, got %d", got)
	}
}

// UpdateTokens 刷新后应回到 ACTIVE 并清除错误信息。
func TestUpdateTokensClearsErrorState(t *testing.T) {
	as := newParityStore(t)
	acc := sampleAccount("acc_t", "t@example.com", "rt-old")
	msg := "expired"
	acc.Status = model.AccountStatusError
	acc.LastErrorMessage = &msg
	if err := as.SaveAccount(acc); err != nil {
		t.Fatalf("save: %v", err)
	}

	newTokens := model.OAuthTokens{
		AccessToken:     "at-new",
		RefreshToken:    "", // OAuth 刷新可能不返回 refresh_token，必须保留旧值
		ExpiryTimestamp: time.Now().Add(2 * time.Hour).Unix(),
	}
	if err := as.UpdateTokens("T@example.com", newTokens, "", ""); err != nil {
		t.Fatalf("UpdateTokens: %v", err)
	}

	got := as.GetAccounts()[0]
	if got.Tokens.AccessToken != "at-new" {
		t.Errorf("access token not updated: %q", got.Tokens.AccessToken)
	}
	if got.Tokens.RefreshToken != "rt-old" {
		t.Errorf("refresh token must be preserved, got %q", got.Tokens.RefreshToken)
	}
	if got.Status != model.AccountStatusActive {
		t.Errorf("status should become ACTIVE, got %q", got.Status)
	}
	if got.LastErrorMessage != nil {
		t.Errorf("last error should be cleared, got %v", got.LastErrorMessage)
	}
}

func TestMarkAccountError(t *testing.T) {
	as := newParityStore(t)
	if err := as.SaveAccount(sampleAccount("acc_e", "e@example.com", "rt")); err != nil {
		t.Fatalf("save: %v", err)
	}

	if err := as.MarkAccountError("E@example.com", "boom"); err != nil {
		t.Fatalf("MarkAccountError: %v", err)
	}
	got := as.GetAccounts()[0]
	if got.Status != model.AccountStatusError {
		t.Errorf("status = %q, want ERROR", got.Status)
	}
	if got.LastErrorMessage == nil || *got.LastErrorMessage != "boom" {
		t.Errorf("last error = %v", got.LastErrorMessage)
	}
}
