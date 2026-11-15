package quota

import (
	"context"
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
		wantStatus model.AccountStatus
	}{
		{"unauthorized", http.StatusUnauthorized, model.AccountStatusExpired},
		{"server error", http.StatusInternalServerError, model.AccountStatusActive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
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
			refresher := NewRefresher(NewFetcher(nil, nil), accountStore, recorder)
			if _, err := refresher.RefreshAccount(context.Background(), account); err == nil {
				t.Fatal("expected refresh failure")
			}

			got := accountStore.GetAccounts()[0]
			if got.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got.Status, tc.wantStatus)
			}
			snapshot, _ := accountStore.GetQuotaSnapshot(account.ID)
			if tc.wantStatus == model.AccountStatusExpired {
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
