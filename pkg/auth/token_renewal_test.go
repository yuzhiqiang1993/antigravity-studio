package auth

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newRenewalFixture(t *testing.T, refresh TokenRefresher, external ExternalAccountReader) (*TokenRenewalManager, *store.AccountStore) {
	t.Helper()
	as, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	return NewTokenRenewalManager(as, refresh, external), as
}

func seedAccount(t *testing.T, as *store.AccountStore, email, refresh string, expiry time.Time) {
	t.Helper()
	acc := model.AccountInfo{
		ID:      NewAccountID(email),
		Profile: model.AccountProfile{Email: email},
		Tokens: model.OAuthTokens{
			AccessToken:     "old-at",
			RefreshToken:    refresh,
			ExpiryTimestamp: expiry.Unix(),
			TokenType:       "Bearer",
		},
		Status: model.AccountStatusActive,
	}
	if err := as.SaveAccount(acc); err != nil {
		t.Fatalf("seed account: %v", err)
	}
}

// 续期成功：写入新 access_token 并保持 ACTIVE。
func TestTokenRenewalRefreshesExpiringAccount(t *testing.T) {
	var calls int32
	m, as := newRenewalFixture(t, func(refresh string) (string, int64, error) {
		atomic.AddInt32(&calls, 1)
		return "new-at", time.Now().Add(2 * time.Hour).Unix(), nil
	}, nil)

	seedAccount(t, as, "a@example.com", "rt-a", time.Now().Add(1*time.Minute))

	if err := m.RefreshAccount("a@example.com"); err != nil {
		t.Fatalf("RefreshAccount: %v", err)
	}
	if calls != 1 {
		t.Errorf("refresh called %d times, want 1", calls)
	}

	got := as.GetAccounts()[0]
	if got.Tokens.AccessToken != "new-at" {
		t.Errorf("access token = %q, want new-at", got.Tokens.AccessToken)
	}
	if got.Status != model.AccountStatusActive {
		t.Errorf("status = %q, want ACTIVE", got.Status)
	}
}

// 续期失败且无外部凭据：账号标记 ERROR，错误信息落库。
func TestTokenRenewalMarksErrorOnFailure(t *testing.T) {
	m, as := newRenewalFixture(t, func(string) (string, int64, error) {
		return "", 0, errors.New("invalid_grant")
	}, nil)

	seedAccount(t, as, "b@example.com", "rt-b", time.Now().Add(1*time.Minute))

	if err := m.RefreshAccount("b@example.com"); err == nil {
		t.Fatal("expected error from failed refresh")
	}

	got := as.GetAccounts()[0]
	if got.Status != model.AccountStatusError {
		t.Errorf("status = %q, want ERROR", got.Status)
	}
	if got.LastErrorMessage == nil || *got.LastErrorMessage == "" {
		t.Error("expected last error message recorded")
	}
}

// 续期失败但外部宿主持有更新的 refresh_token：自愈成功，不标记 ERROR。
func TestTokenRenewalRecoversFromExternalCredentials(t *testing.T) {
	external := &model.AccountInfo{
		Profile: model.AccountProfile{Email: "c@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "ext-at", RefreshToken: "rt-external", ExpiryTimestamp: time.Now().Add(2 * time.Hour).Unix()},
	}
	m, as := newRenewalFixture(t, func(string) (string, int64, error) {
		return "", 0, errors.New("invalid_grant")
	}, func() *model.AccountInfo { return external })

	seedAccount(t, as, "c@example.com", "rt-stale", time.Now().Add(1*time.Minute))

	if err := m.RefreshAccount("c@example.com"); err != nil {
		t.Fatalf("expected self-heal success, got %v", err)
	}

	got := as.GetAccounts()[0]
	if got.Tokens.RefreshToken != "rt-external" {
		t.Errorf("refresh token = %q, want external value", got.Tokens.RefreshToken)
	}
	if got.Status == model.AccountStatusError {
		t.Error("account should not be marked ERROR after successful self-heal")
	}
}

// 外部凭据邮箱不匹配时不得串号自愈。
func TestTokenRenewalDoesNotCrossRecoverDifferentEmail(t *testing.T) {
	external := &model.AccountInfo{
		Profile: model.AccountProfile{Email: "other@example.com"},
		Tokens:  model.OAuthTokens{RefreshToken: "rt-other"},
	}
	m, as := newRenewalFixture(t, func(string) (string, int64, error) {
		return "", 0, errors.New("invalid_grant")
	}, func() *model.AccountInfo { return external })

	seedAccount(t, as, "d@example.com", "rt-d", time.Now().Add(1*time.Minute))

	_ = m.RefreshAccount("d@example.com")

	got := as.GetAccounts()[0]
	if got.Tokens.RefreshToken != "rt-d" {
		t.Errorf("must not adopt another account's token, got %q", got.Tokens.RefreshToken)
	}
	if got.Status != model.AccountStatusError {
		t.Errorf("status = %q, want ERROR", got.Status)
	}
}

// 无 refresh_token 的账号应被拒绝。
func TestTokenRenewalRejectsMissingRefreshToken(t *testing.T) {
	m, as := newRenewalFixture(t, func(string) (string, int64, error) {
		return "x", 0, nil
	}, nil)
	acc := model.AccountInfo{
		ID:      "acc_nort",
		Profile: model.AccountProfile{Email: "e@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "at"},
		Status:  model.AccountStatusActive,
	}
	if err := as.SaveAccount(acc); err != nil {
		t.Fatalf("save: %v", err)
	}

	if err := m.RefreshAccount("e@example.com"); err == nil {
		t.Error("expected error for missing refresh token")
	}
}

// Start/Stop 生命周期：可重复调用且能干净退出。
func TestTokenRenewalStartStop(t *testing.T) {
	m, _ := newRenewalFixture(t, func(string) (string, int64, error) {
		return "x", time.Now().Add(time.Hour).Unix(), nil
	}, nil)

	m.Start()
	if !m.IsRunning() {
		t.Fatal("expected running after Start")
	}
	m.Start() // 幂等
	m.Stop()
	if m.IsRunning() {
		t.Fatal("expected stopped after Stop")
	}
	m.Stop() // 幂等
}
