package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 账号登录成功后必须立刻拉一次额度，而不是等下一次定时轮询。
func TestRefreshQuotaAfterSignInFetchesImmediately(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"test-project-1"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":0.5},{"bucketId":"gemini-weekly","remainingFraction":0.75,"resetTime":"2030-01-02T03:04:05Z"}]}]}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-pro":{"quotaInfo":{"remainingFraction":0.5}}}}`))
		default:
			t.Errorf("unexpected post-sign-in request: %s", req.URL.Path)
			http.NotFound(w, req)
		}
	}))
	defer server.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", server.URL)

	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	svc := &StudioService{
		accountStore: accountStore,
		quotaService: quotas.New(quota.NewFetcher(nil, nil, network.NewRegistry(), fixtureQuotaUserAgent), accountStore, nil, nil, nil),
	}
	svc.lifecycle.BeginStart()
	defer CloseStudioService(svc)

	acc := model.AccountInfo{
		ID:      "signed-in",
		Profile: model.AccountProfile{Email: "signed-in@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "fresh-access-token"},
	}
	if err := accountStore.SaveAccount(acc); err != nil {
		t.Fatalf("save account: %v", err)
	}

	if err := accountStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{AccountID: acc.ID, IsForbidden: true}); err != nil {
		t.Fatal(err)
	}
	svc.accounts().RefreshAfterSignIn(&acc)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if snapshot, ok := accountStore.GetQuotaSnapshot(acc.ID); ok && snapshot.FetchedAt > 0 {
			svc.lifecycle.Wait()
			if !snapshot.IsForbidden {
				t.Fatal("post-sign-in control-plane refresh cleared the existing restriction")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("登录成功后没有主动拉取额度快照")
}
