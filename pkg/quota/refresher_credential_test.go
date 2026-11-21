package quota

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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
		{"revoked and unauthorized", http.StatusUnauthorized, errors.New("invalid_grant"), model.AccountStatusExpired},
		{"timeout and unauthorized", http.StatusUnauthorized, context.DeadlineExceeded, model.AccountStatusActive},
		{"revoked but access token works", http.StatusOK, errors.New("invalid_grant"), model.AccountStatusActive},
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
			fetcher := NewFetcher(nil, nil)
			refreshCalls := 0
			if tc.refreshErr != nil {
				account.Tokens.RefreshToken = "test-refresh-token"
				account.Tokens.ExpiryTimestamp = 1
				fetcher = NewFetcher(func(context.Context, string) (string, error) {
					refreshCalls++
					return "", tc.refreshErr
				}, nil)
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
			} else if tc.status == http.StatusUnauthorized {
				if tc.refreshErr != nil && !errors.Is(err, tc.refreshErr) {
					t.Fatalf("missing refresh cause %v in %v", tc.refreshErr, err)
				}
				if !snapshot.IsError || snapshot.ErrorMessage == nil || len(snapshot.Groups) != 0 {
					t.Fatalf("credential failure snapshot = %+v", snapshot)
				}
				if recorder.count() != 1 {
					t.Fatalf("credential failure broadcast count = %d, want 1", recorder.count())
				}
			} else if snapshot.FetchedAt != 1 || len(snapshot.Groups) != 1 {
				t.Fatalf("transient failure overwrote a usable snapshot: %+v", snapshot)
			}
		})
	}
}
