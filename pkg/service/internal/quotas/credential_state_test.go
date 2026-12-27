package quotas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func fixtureQuotaUserAgent() string { return "quota-test/1" }

func TestQuotaProbeStatusAndBatchEligibility(t *testing.T) {
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	msg := "TOS_VIOLATION"
	acc := model.AccountInfo{ID: "a", Profile: model.AccountProfile{Email: "a@example.invalid"}, Status: model.AccountStatusExpired, LastErrorMessage: &msg, Tokens: model.OAuthTokens{AccessToken: "fixture"}}
	if err := accounts.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	s := New(nil, accounts, nil, nil, nil)
	defer s.Close()
	if !s.syncCredentialState(model.QuotaUpdateEvent{AccountID: acc.ID, Quota: model.AccountQuotaSnapshot{IsForbidden: true, IsError: true, ErrorMessage: &msg}}) {
		t.Fatal("401 保留 ToS 原文时漏发账号过期事件")
	}
	for reason, skip := range map[string]bool{"": true, "TOS_VIOLATION": true, "VALIDATION_REQUIRED": false} {
		snap := &model.AccountQuotaSnapshot{IsForbidden: true, IneligibleReason: reason}
		if (batchSkipReason(model.AccountInfo{Status: model.AccountStatusActive}, snap) != "") != skip {
			t.Errorf("原因 %q 的批量跳过规则不符", reason)
		}
	}
}

func TestExplicitRecheckDoesNotReuseFinishedBatchProbe(t *testing.T) {
	s := New(nil, nil, nil, nil, nil)
	defer s.Close()
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	batchCall, _ := s.quotaCallLocked("a", true, true, refreshBatch)
	s.refreshAll = &quotaRefreshBatch{probe: true, calls: map[string]*quotaRefreshCall{"a": batchCall}}
	if call, owner := s.quotaCallLocked("a", true, true, refreshSingle); call != batchCall || owner {
		t.Fatal("同号在途探测应复用")
	}
	close(batchCall.done)
	if call, owner := s.quotaCallLocked("a", true, true, refreshSingle); call == batchCall || !owner {
		t.Fatal("批量任务尚未结束时，单号复核仍拿到已经完成的旧结论")
	}
}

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
	service := New(quota.NewFetcher(nil, nil, network.NewRegistry(), fixtureQuotaUserAgent), accountStore, nil, nil, nil)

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

// 旧凭据恢复不能覆盖判定后写入的新状态或新错误。
func TestQuotaCredentialRecoveryPreservesInterveningError(t *testing.T) {
	ban := "TOS_VIOLATION: account has been suspended"
	for _, tc := range []struct {
		name            string
		initial, latest model.AccountStatus
		message         string
	}{
		{"expired_then_suspended", model.AccountStatusExpired, model.AccountStatusError, ban},
		{"active_then_suspended", model.AccountStatusActive, model.AccountStatusError, ban},
		{"active_with_new_error", model.AccountStatusActive, model.AccountStatusActive, "quota unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			reason := "HTTP 401 Unauthorized"
			account := model.AccountInfo{
				ID:               "recovering",
				Profile:          model.AccountProfile{Email: "recovering@example.com"},
				Tokens:           model.OAuthTokens{AccessToken: "token"},
				Status:           tc.initial,
				LastErrorMessage: &reason,
			}
			if err := accountStore.SaveAccount(account); err != nil {
				t.Fatal(err)
			}
			if err := accountStore.MarkAccountStatus(account.ID, tc.latest, &tc.message); err != nil {
				t.Fatal(err)
			}
			changed, err := accountStore.RestoreAccountStatusIfCurrent(account.ID, account.Status, account.LastErrorMessage)
			if err != nil || changed {
				t.Fatalf("stale recovery: changed=%v err=%v", changed, err)
			}
			got, err := accountStore.GetAccount(context.Background(), account.ID)
			if err != nil || got.Status != tc.latest || got.LastErrorMessage == nil || *got.LastErrorMessage != tc.message {
				t.Fatalf("new status or error lost: account=%+v err=%v", got, err)
			}
		})
	}
}

// 非凭据类失效原因不能被一次成功的额度拉取顺手清除。
func TestQuotaSuccessKeepsNonCredentialFailure(t *testing.T) {
	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	service := New(quota.NewFetcher(nil, nil, network.NewRegistry()), accountStore, nil, nil, nil)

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

// 批量刷新必须跳过处于需要重新登录状态的账号，不向上游发请求也不报失败；
// 同时保留刚重新登录（新凭据晚于旧错误快照）与封禁账号的拉取，并保持显式单刷可恢复。
func TestQuotaServiceRefreshAllSkipsAccountsNeedingReauth(t *testing.T) {
	var mu sync.Mutex
	seenTokens := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		token := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		mu.Lock()
		seenTokens[token]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"test-project-1"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-weekly","remainingFraction":0.6,"resetTime":"2030-01-02T03:04:05Z"}]}]}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-pro":{"quotaInfo":{"remainingFraction":0.6}}}}`))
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
	credErr := "HTTP 401 Unauthorized: Access Token 已失效；续签失败: invalid_grant"
	suspendedErr := "TOS_VIOLATION: account has been suspended"
	accounts := []model.AccountInfo{
		{ID: "healthy", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "healthy@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-healthy"}},
		{ID: "expired", Status: model.AccountStatusExpired, LastErrorMessage: &credErr, Profile: model.AccountProfile{Email: "expired@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-expired"}},
		{ID: "err-cred", Status: model.AccountStatusError, LastErrorMessage: &credErr, Profile: model.AccountProfile{Email: "errcred@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-err-cred"}},
		{ID: "snap-cred", Status: model.AccountStatusActive, LastRefreshedAt: 100, Profile: model.AccountProfile{Email: "snapcred@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-snap-cred"}},
		{ID: "reauthed", Status: model.AccountStatusActive, LastRefreshedAt: 200, Profile: model.AccountProfile{Email: "reauthed@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-reauthed"}},
		{ID: "suspended", Status: model.AccountStatusError, LastErrorMessage: &suspendedErr, Profile: model.AccountProfile{Email: "suspended@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-suspended"}},
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	if err := accountStore.SaveQuotaSnapshot("snap-cred", model.AccountQuotaSnapshot{
		AccountID: "snap-cred", IsError: true, ErrorMessage: &credErr, FetchedAt: 100,
	}); err != nil {
		t.Fatalf("save snap-cred snapshot: %v", err)
	}
	if err := accountStore.SaveQuotaSnapshot("reauthed", model.AccountQuotaSnapshot{
		AccountID: "reauthed", IsError: true, ErrorMessage: &credErr, FetchedAt: 100,
	}); err != nil {
		t.Fatalf("save reauthed snapshot: %v", err)
	}

	service := New(quota.NewFetcher(nil, nil, network.NewRegistry(), fixtureQuotaUserAgent), accountStore, nil, nil, nil)
	results, err := service.RefreshAll(context.Background())
	if err != nil {
		t.Fatalf("RefreshAll: %v", err)
	}
	if len(results) != len(accounts) {
		t.Fatalf("results len = %d, want %d", len(results), len(accounts))
	}
	for _, id := range []string{"expired", "err-cred", "snap-cred", "suspended"} {
		res := results[id]
		if !res.Skipped || res.Success {
			t.Fatalf("account %s want skipped=true success=false, got %+v", id, res)
		}
		if seenTokens["tok-"+id] != 0 {
			t.Fatalf("skipped account %s still hit upstream (%d calls)", id, seenTokens["tok-"+id])
		}
	}
	for _, id := range []string{"healthy", "reauthed"} {
		res := results[id]
		if res.Skipped || !res.Success {
			t.Fatalf("account %s want skipped=false success=true, got %+v", id, res)
		}
		if seenTokens["tok-"+id] == 0 {
			t.Fatalf("account %s was not fetched from upstream", id)
		}
	}

	// 显式单刷仍允许对已封禁账号发起实测复核，不被批量跳过拦截。
	if singleSus, susErr := service.RefreshAccount(context.Background(), "suspended"); susErr != nil || singleSus == nil || singleSus.Skipped {
		t.Fatalf("explicit RefreshAccount for suspended account failed: res=%+v err=%v", singleSus, susErr)
	}
	if seenTokens["tok-suspended"] == 0 {
		t.Fatal("explicit RefreshAccount for suspended account did not hit upstream")
	}

	// 显式单刷仍允许对已过期账号发起实测复核并恢复 ACTIVE。
	singleRes, err := service.RefreshAccount(context.Background(), "expired")
	if err != nil || singleRes == nil || !singleRes.Success || singleRes.Skipped {
		t.Fatalf("explicit RefreshAccount for expired account failed: res=%+v err=%v", singleRes, err)
	}
	if got, _ := accountStore.GetAccount(context.Background(), "expired"); got.Status != model.AccountStatusActive {
		t.Fatalf("expired account status after explicit refresh = %q, want ACTIVE", got.Status)
	}

	// 全部账号均需重新登录时，RefreshAll 零上游请求且直接全部返回 Skipped。
	onlyExpiredStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("new onlyExpiredStore: %v", err)
	}
	if err := onlyExpiredStore.SaveAccounts([]model.AccountInfo{
		{ID: "only-exp", Status: model.AccountStatusExpired, LastErrorMessage: &credErr, Profile: model.AccountProfile{Email: "only@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-only-exp"}},
	}); err != nil {
		t.Fatalf("save only-exp: %v", err)
	}
	onlyExpSvc := New(quota.NewFetcher(nil, nil, network.NewRegistry(), fixtureQuotaUserAgent), onlyExpiredStore, nil, nil, nil)
	onlyResults, err := onlyExpSvc.RefreshAll(context.Background())
	if err != nil {
		t.Fatalf("only-expired RefreshAll: %v", err)
	}
	if res := onlyResults["only-exp"]; !res.Skipped || res.Success {
		t.Fatalf("only-exp result = %+v, want skipped=true success=false", res)
	}
	if seenTokens["tok-only-exp"] != 0 {
		t.Fatalf("only-expired account hit upstream (%d calls)", seenTokens["tok-only-exp"])
	}
}

func TestQuotaSuccessClearsStale401EOFErrorOnActiveAccount(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	eofErr := `HTTP 401 Post "https://oauth2.googleapis.com/token": EOF`
	otherErr := "upstream rate limit cooled down"
	for _, acc := range []model.AccountInfo{
		{
			ID:               "acc-stale-eof",
			Profile:          model.AccountProfile{Email: "stale@example.com"},
			Tokens:           model.OAuthTokens{AccessToken: "tok-1"},
			Status:           model.AccountStatusActive,
			LastErrorMessage: &eofErr,
		},
		{
			ID:               "acc-other-err",
			Profile:          model.AccountProfile{Email: "other@example.com"},
			Tokens:           model.OAuthTokens{AccessToken: "tok-2"},
			Status:           model.AccountStatusActive,
			LastErrorMessage: &otherErr,
		},
	} {
		if err := accountStore.SaveAccount(acc); err != nil {
			t.Fatalf("SaveAccount(%s): %v", acc.ID, err)
		}
	}

	service := New(nil, accountStore, nil, nil, nil)

	if changed := service.syncCredentialState(model.QuotaUpdateEvent{
		AccountID: "acc-stale-eof",
		Email:     "stale@example.com",
		Quota:     model.AccountQuotaSnapshot{AccountID: "acc-stale-eof", FetchedAt: 1},
	}); !changed {
		t.Fatalf("syncCredentialState should report changed=true when clearing stale 401 EOF error")
	}

	acc1, err := accountStore.GetAccount(context.Background(), "acc-stale-eof")
	if err != nil {
		t.Fatalf("GetAccount(acc-stale-eof): %v", err)
	}
	if acc1.Status != model.AccountStatusActive || acc1.LastErrorMessage != nil {
		t.Fatalf("acc-stale-eof = (%s, %v), want (ACTIVE, nil)", acc1.Status, acc1.LastErrorMessage)
	}

	if changed := service.syncCredentialState(model.QuotaUpdateEvent{
		AccountID: "acc-other-err",
		Email:     "other@example.com",
		Quota:     model.AccountQuotaSnapshot{AccountID: "acc-other-err", FetchedAt: 1},
	}); changed {
		t.Fatalf("syncCredentialState should keep non-recoverable error on ACTIVE account unchanged")
	}

	acc2, err := accountStore.GetAccount(context.Background(), "acc-other-err")
	if err != nil {
		t.Fatalf("GetAccount(acc-other-err): %v", err)
	}
	if acc2.LastErrorMessage == nil || *acc2.LastErrorMessage != otherErr {
		t.Fatalf("acc-other-err LastErrorMessage = %v, want preserved %q", acc2.LastErrorMessage, otherErr)
	}
}

// 业务链路续签成功应同步刷新 LastRefreshedAt（使过时的 401 快照不再阻塞重登判定），
// 同时保持非凭据错误不被误清，且只读调试路径的 UpdateAccessTokenIfPresent 仍不触碰元数据时间戳。
func TestBusinessTokenRefreshUpdatesLastRefreshedAtAndUnblocksReauth(t *testing.T) {
	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	nonCredErr := "custom note error"
	acc := model.AccountInfo{
		ID:               "acc-refresh-ts",
		Profile:          model.AccountProfile{Email: "refresh@example.com"},
		Tokens:           model.OAuthTokens{AccessToken: "old-token", RefreshToken: "rt-1", ExpiryTimestamp: 1},
		Status:           model.AccountStatusActive,
		LastErrorMessage: &nonCredErr,
		LastRefreshedAt:  500,
	}
	if err := accountStore.SaveAccount(acc); err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}

	stale401Msg := "HTTP 401 Unauthorized: Access Token 已失效"
	staleSnap := &model.AccountQuotaSnapshot{
		AccountID:    acc.ID,
		IsError:      true,
		ErrorMessage: &stale401Msg,
		FetchedAt:    1000,
	}
	if !quota.AccountNeedsReauth(acc, staleSnap) {
		t.Fatal("expected stale 401 snapshot newer than LastRefreshedAt to require reauth before refresh")
	}

	// 1. 调试路径只更新 token/expiry，不触碰 LastRefreshedAt
	if committed, err := accountStore.UpdateAccessTokenIfPresent(acc.ID, "rt-1", model.OAuthTokens{AccessToken: "debug-token", ExpiryTimestamp: 2000}); err != nil || !committed {
		t.Fatalf("UpdateAccessTokenIfPresent = (%v, %v), want (true, nil)", committed, err)
	}
	afterDebug, err := accountStore.GetAccount(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("GetAccount after debug refresh: %v", err)
	}
	if afterDebug.LastRefreshedAt != 500 || afterDebug.Tokens.AccessToken != "debug-token" {
		t.Fatalf("debug refresh altered LastRefreshedAt or missed token: %+v", afterDebug)
	}

	// 2. RefreshToken 不匹配时拒绝提交
	if committed, err := accountStore.RefreshAccessTokenIfPresent(acc.ID, "rt-stale", model.OAuthTokens{AccessToken: "biz-token", ExpiryTimestamp: 3000}); err != nil || committed {
		t.Fatalf("RefreshAccessTokenIfPresent with mismatched refresh token = (%v, %v), want (false, nil)", committed, err)
	}

	// 3. 业务链路续签更新 AccessToken/ExpiryTimestamp/LastRefreshedAt，解除旧 401 快照的 reauth 判定，且不误清其他错误
	if committed, err := accountStore.RefreshAccessTokenIfPresent(acc.ID, "rt-1", model.OAuthTokens{AccessToken: "biz-token", ExpiryTimestamp: 4000, AICodeScope: model.AICodeScopeMissing}); err != nil || !committed {
		t.Fatalf("RefreshAccessTokenIfPresent = (%v, %v), want (true, nil)", committed, err)
	}
	afterBiz, err := accountStore.GetAccount(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("GetAccount after business refresh: %v", err)
	}
	if afterBiz.Tokens.AccessToken != "biz-token" || afterBiz.Tokens.ExpiryTimestamp != 4000 || afterBiz.Tokens.AICodeScope != model.AICodeScopeMissing || afterBiz.LastRefreshedAt <= staleSnap.FetchedAt {
		t.Fatalf("business refresh did not update token/LastRefreshedAt: %+v", afterBiz)
	}
	if afterBiz.LastErrorMessage == nil || *afterBiz.LastErrorMessage != nonCredErr {
		t.Fatalf("business refresh unexpectedly cleared unrelated error: %v", afterBiz.LastErrorMessage)
	}
	if quota.AccountNeedsReauth(*afterBiz, staleSnap) {
		t.Fatalf("expected updated LastRefreshedAt (%d) > stale snapshot (%d) to unblock reauth", afterBiz.LastRefreshedAt, staleSnap.FetchedAt)
	}
}
