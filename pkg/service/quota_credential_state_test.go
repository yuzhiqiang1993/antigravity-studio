package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// 凭据恢复后重新拉取成功，账号必须从 EXPIRED 回到 ACTIVE，并清除失效原因。
func TestQuotaSuccessClearsExpiredStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"test-project-1"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-weekly","remainingFraction":0.5,"resetTime":"2030-01-02T03:04:05Z"}]}]}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-pro":{"quotaInfo":{"remainingFraction":0.5}}}}`))
		default:
			http.NotFound(w, req)
		}
	}))
	defer server.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", server.URL)

	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	service := NewQuotaService(quota.NewFetcher(nil, nil, fixtureQuotaUserAgent), accountStore, nil, nil, nil)

	expiredReason := "HTTP 401 Unauthorized: Access Token 已失效"
	account := model.AccountInfo{
		ID:               "recovered",
		Profile:          model.AccountProfile{Email: "recovered@example.com"},
		Tokens:           model.OAuthTokens{AccessToken: "renewed-token"},
		Status:           model.AccountStatusExpired,
		LastErrorMessage: &expiredReason,
	}
	if err := accountStore.SaveAccount(account); err != nil {
		t.Fatalf("save account: %v", err)
	}

	if _, err := service.RefreshAccount(context.Background(), account.ID); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	got, _ := accountStore.GetAccount(context.Background(), account.ID)
	if got.Status != model.AccountStatusActive || got.LastErrorMessage != nil {
		t.Fatalf("account after recovery = %q, error %v", got.Status, got.LastErrorMessage)
	}
}

// 非凭据类失效原因不能被一次成功的额度拉取顺手清除。
func TestQuotaSuccessKeepsNonCredentialFailure(t *testing.T) {
	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	service := NewQuotaService(quota.NewFetcher(nil, nil), accountStore, nil, nil, nil)

	banned := "account banned by upstream"
	account := model.AccountInfo{
		ID:               "banned",
		Profile:          model.AccountProfile{Email: "banned@example.com"},
		Tokens:           model.OAuthTokens{AccessToken: "token"},
		Status:           model.AccountStatusExpired,
		LastErrorMessage: &banned,
	}
	if err := accountStore.SaveAccount(account); err != nil {
		t.Fatalf("save account: %v", err)
	}

	service.syncCredentialState(model.QuotaUpdateEvent{
		AccountID: account.ID,
		Email:     account.Profile.Email,
		Quota:     model.AccountQuotaSnapshot{AccountID: account.ID, FetchedAt: 1},
	})
	if got, _ := accountStore.GetAccount(context.Background(), account.ID); got.Status != model.AccountStatusExpired {
		t.Fatalf("non-credential failure was cleared: %q", got.Status)
	}
}
