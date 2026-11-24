package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const renewalTestEmail = "account@example.com"

func newRenewalTest(t *testing.T, refresh TokenRefresher, external ExternalAccountReader) (*TokenRenewalManager, *store.AccountStore) {
	t.Helper()

	accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	if err := accounts.SaveAccount(model.AccountInfo{
		ID:      "account-1",
		Profile: model.AccountProfile{Email: renewalTestEmail},
		Tokens: model.OAuthTokens{
			AccessToken:     "old-access",
			RefreshToken:    "stored-refresh",
			ExpiryTimestamp: time.Now().Add(time.Minute).Unix(),
			TokenType:       "Bearer",
		},
		Status: model.AccountStatusActive,
	}); err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}
	return NewTokenRenewalManager(accounts, refresh, external), accounts
}

func onlyRenewalAccount(t *testing.T, accounts *store.AccountStore) model.AccountInfo {
	t.Helper()
	got := accounts.GetAccounts()
	if len(got) != 1 {
		t.Fatalf("accounts = %d, want 1", len(got))
	}
	return got[0]
}

func TestTokenRenewalRefreshesAccount(t *testing.T) {
	var receivedRefresh string
	wantExpiry := time.Now().Add(2 * time.Hour).Unix()
	manager, accounts := newRenewalTest(t, func(refresh string) (string, int64, error) {
		receivedRefresh = refresh
		return "new-access", wantExpiry, nil
	}, nil)

	if err := manager.RefreshAccount(renewalTestEmail); err != nil {
		t.Fatalf("RefreshAccount: %v", err)
	}
	got := onlyRenewalAccount(t, accounts)
	if receivedRefresh != "stored-refresh" {
		t.Fatalf("refresh token passed to provider = %q", receivedRefresh)
	}
	if got.Tokens.AccessToken != "new-access" || got.Tokens.RefreshToken != "stored-refresh" || got.Tokens.ExpiryTimestamp != wantExpiry {
		t.Fatalf("tokens after refresh = %+v", got.Tokens)
	}
	if got.Status != model.AccountStatusActive || got.LastErrorMessage != nil {
		t.Fatalf("account state after refresh = %q, error %v", got.Status, got.LastErrorMessage)
	}
}

func TestTokenRenewalRecoversMatchingExternalCredentials(t *testing.T) {
	external := &model.AccountInfo{
		Profile: model.AccountProfile{Email: "ACCOUNT@example.com"},
		Tokens: model.OAuthTokens{
			AccessToken:     "external-access",
			RefreshToken:    "external-refresh",
			ExpiryTimestamp: time.Now().Add(2 * time.Hour).Unix(),
		},
	}
	manager, accounts := newRenewalTest(t, func(string) (string, int64, error) {
		return "", 0, errors.New("invalid_grant")
	}, func() *model.AccountInfo { return external })

	if err := manager.RefreshAccount(renewalTestEmail); err != nil {
		t.Fatalf("RefreshAccount should recover matching credentials: %v", err)
	}
	got := onlyRenewalAccount(t, accounts)
	if got.Tokens.AccessToken != "external-access" || got.Tokens.RefreshToken != "external-refresh" {
		t.Fatalf("tokens after recovery = %+v", got.Tokens)
	}
	if got.Status != model.AccountStatusActive || got.LastErrorMessage != nil {
		t.Fatalf("account state after recovery = %q, error %v", got.Status, got.LastErrorMessage)
	}
}

func TestTokenRenewalKeepsNewerCredentials(t *testing.T) {
	for _, name := range []string{"refresh", "external recovery"} {
		t.Run(name, func(t *testing.T) {
			manager, accounts := newRenewalTest(t, nil, nil)
			manager.refresh = func(string) (string, int64, error) {
				current := onlyRenewalAccount(t, accounts)
				current.Tokens.AccessToken, current.Tokens.RefreshToken = "newer-access", "newer-refresh"
				if err := accounts.SaveAccount(current); err != nil {
					t.Fatal(err)
				}
				if name == "external recovery" {
					return "", 0, errors.New("invalid_grant")
				}
				return "stale-access", time.Now().Add(time.Hour).Unix(), nil
			}
			manager.readExternal = func() *model.AccountInfo {
				return &model.AccountInfo{Profile: model.AccountProfile{Email: renewalTestEmail}, Tokens: model.OAuthTokens{RefreshToken: "external-refresh"}}
			}
			if err := manager.RefreshAccount(renewalTestEmail); err == nil {
				t.Fatal("stale renewal unexpectedly succeeded")
			}
			got := onlyRenewalAccount(t, accounts)
			if got.Tokens.AccessToken != "newer-access" || got.Tokens.RefreshToken != "newer-refresh" || got.Status != model.AccountStatusActive {
				t.Fatal("stale renewal changed the newer account state")
			}
		})
	}
}

func TestTokenRenewalFailureDoesNotCrossAccounts(t *testing.T) {
	refreshErr := errors.New("invalid_grant")
	external := &model.AccountInfo{
		Profile: model.AccountProfile{Email: "other@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "other-access", RefreshToken: "other-refresh"},
	}
	manager, accounts := newRenewalTest(t, func(string) (string, int64, error) {
		return "", 0, refreshErr
	}, func() *model.AccountInfo { return external })

	if err := manager.RefreshAccount(renewalTestEmail); !errors.Is(err, refreshErr) {
		t.Fatalf("RefreshAccount error = %v, want %v", err, refreshErr)
	}
	got := onlyRenewalAccount(t, accounts)
	if got.Tokens.AccessToken != "old-access" || got.Tokens.RefreshToken != "stored-refresh" {
		t.Fatalf("failed refresh adopted another account's credentials: %+v", got.Tokens)
	}
	if got.Status != model.AccountStatusError || got.LastErrorMessage == nil || *got.LastErrorMessage != refreshErr.Error() {
		t.Fatalf("account failure state = %q, error %v", got.Status, got.LastErrorMessage)
	}
}

func TestTokenRenewalSkipsMarkErrorOnTransientFailureAndPreservesSuspension(t *testing.T) {
	for _, transientErr := range []error{
		errors.New("Post \"https://oauth2.googleapis.com/token\": EOF"),
		errors.New("Token 续期错误 (HTTP 502): Bad Gateway"),
		tokenRefreshError(407, []byte("Proxy Authentication Required")),
		tokenRefreshError(403, []byte("<html>Cloudflare WAF</html>")),
	} {
		manager, accounts := newRenewalTest(t, func(string) (string, int64, error) {
			return "", 0, transientErr
		}, nil)
		if err := manager.RefreshAccount(renewalTestEmail); !errors.Is(err, transientErr) {
			t.Fatalf("RefreshAccount error = %v, want %v", err, transientErr)
		}
		got := onlyRenewalAccount(t, accounts)
		if got.Status != model.AccountStatusActive || got.LastErrorMessage != nil {
			t.Fatalf("transient error %v marked healthy account as %q (%v)", transientErr, got.Status, got.LastErrorMessage)
		}
	}

	banMsg := "TOS_VIOLATION: account has been suspended"
	manager, accounts := newRenewalTest(t, func(string) (string, int64, error) {
		return "", 0, errors.New("invalid_grant")
	}, nil)
	acc := onlyRenewalAccount(t, accounts)
	acc.Status = model.AccountStatusError
	acc.LastErrorMessage = &banMsg
	if err := accounts.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	if err := manager.RefreshAccount(renewalTestEmail); err == nil {
		t.Fatal("expected invalid_grant error")
	}
	got := onlyRenewalAccount(t, accounts)
	if !got.IsSuspended() || got.LastErrorMessage == nil || *got.LastErrorMessage != banMsg {
		t.Fatalf("suspended account error overwritten: %+v", got)
	}
}
