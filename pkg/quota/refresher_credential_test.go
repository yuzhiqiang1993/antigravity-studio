package quota

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 凭据失效时刷新必须留下可见证据：账号转 EXPIRED、错误快照清空旧余量。
func TestQuotaRefreshCredentialFailureMarksAccount(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		refreshErr error
		wantStatus model.AccountStatus
	}{
		{"unauthorized", http.StatusUnauthorized, nil, model.AccountStatusExpired},
		{"server error", http.StatusInternalServerError, nil, model.AccountStatusActive},
		{"misleading transport message", http.StatusUnauthorized, errors.New("upstream 401 invalid_grant"), model.AccountStatusActive},
		{"revoked and unauthorized", http.StatusUnauthorized, model.MarkPermanentTokenRefreshError(errors.New("invalid_grant")), model.AccountStatusExpired},
		{"timeout and unauthorized", http.StatusUnauthorized, context.DeadlineExceeded, model.AccountStatusActive},
		{"revoked but access token works", http.StatusOK, model.MarkPermanentTokenRefreshError(errors.New("invalid_grant")), model.AccountStatusActive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status != http.StatusOK {
					w.WriteHeader(tc.status)
					return
				}
				switch r.URL.Path {
				case "/v1internal:loadCodeAssist":
					_, _ = io.WriteString(w, `{"cloudaicompanionProject":"test-project"}`)
				case "/v1internal:retrieveUserQuotaSummary":
					_, _ = io.WriteString(w, `{"groups":[]}`)
				case "/v1internal:fetchAvailableModels":
					_, _ = io.WriteString(w, `{"models":{}}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			t.Setenv(network.EnvCloudCodeURL, server.URL)

			accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatalf("new account store: %v", err)
			}
			account := model.AccountInfo{
				ID:      "account-1",
				Profile: model.AccountProfile{Email: "account-1@example.com"},
				Tokens:  model.OAuthTokens{AccessToken: "expired-token"},
				Status:  model.AccountStatusActive,
			}
			fetcher := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent)
			refreshCalls := 0
			if tc.refreshErr != nil {
				account.Tokens.RefreshToken = "test-refresh-token"
				account.Tokens.ExpiryTimestamp = 1
				fetcher = NewFetcher(nil, func(context.Context, string) (string, error) {
					refreshCalls++
					return "", tc.refreshErr
				}, network.NewRegistry(), fixtureUserAgent)
			}
			if err := accountStore.SaveAccounts([]model.AccountInfo{account}); err != nil {
				t.Fatal(err)
			}
			if err := accountStore.SaveQuotaSnapshot(account.ID, model.AccountQuotaSnapshot{
				AccountID: account.ID,
				FetchedAt: 1,
				Groups:    []model.QuotaGroup{{ID: "claude", Family: "claude"}},
			}); err != nil {
				t.Fatal(err)
			}

			recorder := &quotaEventRecorder{}
			refresher := NewRefresher(fetcher, accountStore, recorder)
			_, err = refresher.RefreshAccount(context.Background(), account)
			if (err == nil) != (tc.status == http.StatusOK) {
				t.Fatalf("unexpected refresh result: %v", err)
			}
			if tc.refreshErr != nil && refreshCalls != 1 {
				t.Fatalf("refresh calls = %d, want 1", refreshCalls)
			}

			got := accountStore.GetAccounts()[0]
			if got.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got.Status, tc.wantStatus)
			}
			snapshot, _ := accountStore.GetQuotaSnapshot(account.ID)
			if tc.status == http.StatusOK {
				if snapshot.IsError || snapshot.FetchedAt <= 1 || recorder.count() != 1 {
					t.Fatalf("expected fresh successful snapshot and one event, got %+v and %d", snapshot, recorder.count())
				}
			} else if tc.wantStatus == model.AccountStatusExpired {
				if tc.refreshErr != nil && !errors.Is(err, tc.refreshErr) {
					t.Fatalf("missing refresh cause %v in %v", tc.refreshErr, err)
				}
				if !snapshot.IsError || snapshot.ErrorMessage == nil || len(snapshot.Groups) != 0 {
					t.Fatalf("credential failure snapshot = %+v", snapshot)
				}
				if recorder.count() != 1 {
					t.Fatalf("credential failure broadcast count = %d, want 1", recorder.count())
				}
			} else {
				if tc.refreshErr != nil && !errors.Is(err, tc.refreshErr) {
					t.Fatalf("missing transient refresh cause %v in %v", tc.refreshErr, err)
				}
				if snapshot.FetchedAt != 1 || len(snapshot.Groups) != 1 || snapshot.IsError {
					t.Fatalf("transient failure overwrote a usable snapshot: %+v", snapshot)
				}
				if recorder.count() != 0 {
					t.Fatalf("transient failure should not broadcast credential error snapshot, got %d", recorder.count())
				}
			}
		})
	}
}

func TestQuotaRefreshPreservesSuspendedEvidenceOn401AndSkipsTransientRefreshErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	banMsg := "TOS_VIOLATION: account has been suspended"
	banned := model.AccountInfo{
		ID:               "banned-acc",
		Profile:          model.AccountProfile{Email: "banned@example.com"},
		Tokens:           model.OAuthTokens{AccessToken: "expired-at", RefreshToken: "revoked-rt", ExpiryTimestamp: 1},
		Status:           model.AccountStatusError,
		LastErrorMessage: &banMsg,
	}
	healthy := model.AccountInfo{
		ID:      "healthy-acc",
		Profile: model.AccountProfile{Email: "healthy@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "expired-at", RefreshToken: "good-rt"},
		Status:  model.AccountStatusActive,
	}
	if err := accountStore.SaveAccounts([]model.AccountInfo{banned, healthy}); err != nil {
		t.Fatal(err)
	}
	if err := accountStore.SaveQuotaSnapshot(banned.ID, model.AccountQuotaSnapshot{
		AccountID:    banned.ID,
		IsForbidden:  true,
		ErrorMessage: &banMsg,
	}); err != nil {
		t.Fatal(err)
	}
	if err := accountStore.SaveQuotaSnapshot(healthy.ID, model.AccountQuotaSnapshot{
		AccountID: healthy.ID,
		FetchedAt: 42,
		Groups:    []model.QuotaGroup{{ID: "gemini", Family: "gemini"}},
	}); err != nil {
		t.Fatal(err)
	}

	// 1. 已封禁账号遭遇 401 + invalid_grant 时，不得用 401 文本覆盖封禁证据 LastErrorMessage。
	revokedRefresher := NewRefresher(NewFetcher(nil, func(context.Context, string) (string, error) {
		return "", model.MarkPermanentTokenRefreshError(errors.New("invalid_grant: Token has been expired or revoked"))
	}, network.NewRegistry(), fixtureUserAgent), accountStore, &quotaEventRecorder{})
	if _, err := revokedRefresher.RefreshAccount(context.Background(), banned); err == nil {
		t.Fatal("expected error for revoked token")
	}
	gotBanned, _ := accountStore.GetAccount(context.Background(), banned.ID)
	if !gotBanned.IsSuspended() || gotBanned.LastErrorMessage == nil || *gotBanned.LastErrorMessage != banMsg {
		t.Fatalf("suspended evidence was overwritten by 401: status=%q lastErr=%v", gotBanned.Status, gotBanned.LastErrorMessage)
	}
	gotBannedSnap, _ := accountStore.GetQuotaSnapshot(banned.ID)
	if !gotBannedSnap.IsForbidden || gotBannedSnap.ErrorMessage == nil || *gotBannedSnap.ErrorMessage != banMsg {
		t.Fatalf("expected IsForbidden and ban ErrorMessage preserved on banned snapshot, got %+v", gotBannedSnap)
	}

	// 2. 健康账号旧 AccessToken 401 但续签遇 EOF / 503 / 代理非凭据错误时，不清空原健康快照，也不触发凭据失效标记。
	for _, transientErr := range []error{
		io.ErrUnexpectedEOF,
		errors.New("Token 续期错误 (HTTP 503): service unavailable"),
		errors.New("Token 续期错误 (HTTP 407): Proxy Authentication Required"),
	} {
		transientRefresher := NewRefresher(NewFetcher(nil, func(context.Context, string) (string, error) {
			return "", transientErr
		}, network.NewRegistry(), fixtureUserAgent), accountStore, &quotaEventRecorder{})
		_, refreshErr := transientRefresher.RefreshAccount(context.Background(), healthy)
		if refreshErr == nil || IsCredentialFailure(refreshErr) {
			t.Fatalf("expected non-credential transient error for %v, got %v", transientErr, refreshErr)
		}
		gotSnap, _ := accountStore.GetQuotaSnapshot(healthy.ID)
		if gotSnap.IsError || gotSnap.FetchedAt != 42 || len(gotSnap.Groups) != 1 {
			t.Fatalf("transient refresh error %v wiped healthy snapshot: %+v", transientErr, gotSnap)
		}
	}
}
