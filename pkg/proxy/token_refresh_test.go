package proxy

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestEnsureAccountAccessTokenConditionalCommit(t *testing.T) {
	for _, tc := range []struct {
		name, change string
		force        bool
	}{
		{"normal", "none", false},
		{"normal forced", "none", true},
		{"reauthorized", "reauthorize", false},
		{"reauthorized forced", "reauthorize", true},
		{"deleted", "delete", true},
		{"same email replacement", "replace", true},
		{"persistence failure", "persist", true},
		{"cancelled", "cancel", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths := store.NewAppDataPaths(t.TempDir())
			accounts, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			idToken := "original-id-token"
			original := model.AccountInfo{
				ID: "original", Profile: model.AccountProfile{Email: "fixture@example.invalid"},
				Tokens:      model.OAuthTokens{AccessToken: "original-access", RefreshToken: "original-refresh", ExpiryTimestamp: time.Now().Add(-time.Hour).Unix(), TokenType: "Bearer", IDToken: &idToken},
				ProxyConfig: &model.AccountProxyConfig{Enabled: true, Host: "original-proxy.invalid", Port: 8080},
			}
			if err := accounts.SaveAccount(original); err != nil {
				t.Fatal(err)
			}
			account := accounts.GetAccounts()[0]
			before := account
			started, resume := make(chan struct{}), make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(resume) }) }
			defer unblock()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			expires := time.Now().Add(time.Hour).UnixMilli()
			s := &Server{accountStore: accounts, refreshAccessToken: func(gotCtx context.Context, refresh string, selected *model.AccountInfo, _ *network.Registry) (model.OAuthTokens, error) {
				if gotCtx != ctx || selected.ID != "original" || refresh != "original-refresh" {
					t.Error("refresh lost its request context or credential snapshot")
				}
				close(started)
				<-resume
				return model.OAuthTokens{AccessToken: "refresh-result", ExpiryTimestamp: expires}, nil
			}}
			result := make(chan string, 1)
			go func() { result <- s.ensureAccountAccessToken(ctx, &account, tc.force) }()
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("refresh did not start")
			}
			switch tc.change {
			case "reauthorize":
				current := accounts.GetAccounts()[0]
				newIDToken := "reauthorized-id-token"
				current.Tokens = model.OAuthTokens{AccessToken: "reauthorized-access", RefreshToken: "reauthorized-refresh", ExpiryTimestamp: expires, TokenType: "Bearer", IDToken: &newIDToken}
				current.ProxyConfig = &model.AccountProxyConfig{Enabled: true, Host: "new-proxy.invalid", Port: 8081}
				if err := accounts.SaveAccount(current); err != nil {
					t.Fatal(err)
				}
			case "delete", "replace":
				if err := accounts.DeleteAccount("original"); err != nil {
					t.Fatal(err)
				}
				if tc.change == "replace" {
					replacement := original
					replacement.ID = "replacement"
					replacement.Tokens = model.OAuthTokens{AccessToken: "replacement-access", RefreshToken: "replacement-refresh", ExpiryTimestamp: expires}
					if err := accounts.SaveAccount(replacement); err != nil {
						t.Fatal(err)
					}
				}
			case "persist":
				if err := os.Remove(paths.AccountsFile()); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(paths.AccountsFile(), 0700); err != nil {
					t.Fatal(err)
				}
			case "cancel":
				cancel()
			}
			wantAccounts := accounts.GetAccounts()
			unblock()
			var token string
			select {
			case token = <-result:
			case <-time.After(5 * time.Second):
				t.Fatal("refresh did not finish")
			}
			if tc.change != "none" {
				if token != "" || !reflect.DeepEqual(account, before) || !reflect.DeepEqual(accounts.GetAccounts(), wantAccounts) {
					t.Fatal("rejected refresh returned a token or changed request/store state")
				}
				return
			}
			wantTokens := before.Tokens
			wantTokens.AccessToken, wantTokens.ExpiryTimestamp = "refresh-result", expires
			reloaded, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			if token != "refresh-result" || !reflect.DeepEqual(account.Tokens, wantTokens) || !reflect.DeepEqual(reloaded.GetAccounts()[0].Tokens, wantTokens) {
				t.Fatal("normal refresh was not committed before returning the token")
			}
		})
	}
}

func TestEnsureAccountAccessTokenWithoutStorePreservesBehavior(t *testing.T) {
	expires := time.Now().Add(time.Hour).UnixMilli()
	account := &model.AccountInfo{Tokens: model.OAuthTokens{
		AccessToken: "expired-access", RefreshToken: "fixture-refresh", ExpiryTimestamp: time.Now().Add(-time.Hour).Unix(),
	}}
	s := &Server{refreshAccessToken: func(context.Context, string, *model.AccountInfo, *network.Registry) (model.OAuthTokens, error) {
		return model.OAuthTokens{AccessToken: "refresh-result", ExpiryTimestamp: expires}, nil
	}}
	if got := s.ensureAccountAccessToken(context.Background(), account, false); got != "refresh-result" || account.Tokens.AccessToken != got || account.Tokens.ExpiryTimestamp != expires || account.Tokens.RefreshToken != "fixture-refresh" {
		t.Fatal("refresh without a store changed its original success behavior")
	}
	s.refreshAccessToken = func(context.Context, string, *model.AccountInfo, *network.Registry) (model.OAuthTokens, error) {
		return model.OAuthTokens{}, errors.New("fixture refresh failure")
	}
	account.Tokens.ExpiryTimestamp = time.Now().Add(-time.Hour).Unix()
	before := account.Tokens
	if got := s.ensureAccountAccessToken(context.Background(), account, false); got != before.AccessToken || !reflect.DeepEqual(account.Tokens, before) {
		t.Fatal("non-forced refresh failure without a store changed its original fallback")
	}
	if got := s.ensureAccountAccessToken(context.Background(), account, true); got != "" || !reflect.DeepEqual(account.Tokens, before) {
		t.Fatal("forced refresh failure without a store used a token")
	}
	account.Tokens.RefreshToken = ""
	if got := s.ensureAccountAccessToken(context.Background(), account, true); got != before.AccessToken {
		t.Fatal("missing refresh token without a store changed its original behavior")
	}
}

func TestEnsureAccountAccessTokenConcurrentCommitReusesFreshToken(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	idToken := "original-id-token"
	expired := time.Now().Add(-time.Hour).UnixMilli()
	freshExp := time.Now().Add(time.Hour).UnixMilli()
	acc := model.AccountInfo{
		ID:      "acct-concurrent",
		Profile: model.AccountProfile{Email: "concurrent@example.invalid"},
		Tokens: model.OAuthTokens{
			AccessToken: "expired-access", RefreshToken: "same-refresh", ExpiryTimestamp: expired, TokenType: "Bearer", IDToken: &idToken,
		},
	}
	if err := accounts.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	resume := make(chan struct{})
	s := &Server{
		accountStore: accounts,
		refreshAccessToken: func(ctx context.Context, _ string, _ *model.AccountInfo, _ *network.Registry) (model.OAuthTokens, error) {
			close(started)
			<-resume
			return model.OAuthTokens{AccessToken: "stale-loser-token", ExpiryTimestamp: freshExp}, nil
		},
	}
	gotCh := make(chan string, 1)
	go func() {
		cp := acc
		gotCh <- s.ensureAccountAccessToken(context.Background(), &cp, false)
	}()
	<-started
	winnerTokens := acc.Tokens
	winnerTokens.AccessToken = "winner-fresh-token"
	winnerTokens.ExpiryTimestamp = freshExp
	committed, err := accounts.UpdateTokensIfUnchanged(acc.ID, acc.Tokens, winnerTokens)
	if err != nil || !committed {
		t.Fatalf("winner UpdateTokensIfUnchanged failed: committed=%v err=%v", committed, err)
	}
	close(resume)
	if got := <-gotCh; got != "winner-fresh-token" {
		t.Fatalf("got=%q, want winner-fresh-token", got)
	}
}
