package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newAccountDebugTestService(t *testing.T) (*StudioService, *store.AppDataPaths) {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range []model.AccountInfo{
		{ID: "primary-id", Profile: model.AccountProfile{Email: "primary@example.com", Tier: model.TierFree}, Tokens: model.OAuthTokens{AccessToken: "primary-access-secret"}},
		{ID: "target-id", Profile: model.AccountProfile{Email: "target@example.com", Tier: model.TierPro}, Tokens: model.OAuthTokens{AccessToken: "target-access-secret"}},
	} {
		if err := accountStore.SaveAccount(account); err != nil {
			t.Fatal(err)
		}
	}
	if err := accountStore.SetPrimaryAccount("primary-id"); err != nil {
		t.Fatal(err)
	}
	return &StudioService{configStore: configStore, accountStore: accountStore, clientRegistry: network.NewRegistry(), quotaService: &QuotaService{}}, paths
}

func enableAccountDebug(t *testing.T, svc *StudioService) {
	t.Helper()
	if err := svc.configStore.Update(func(cfg *model.AppConfig) error { cfg.DeveloperMode = true; return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestDebugAccountAPIGatesAndExactID(t *testing.T) {
	isolateCloudCodeHosts(t, fixtureInstalledApp())
	svc, _ := newAccountDebugTestService(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer target-access-secret" {
			t.Error("selected primary instead of requested account")
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", server.URL)

	got, err := svc.DebugAccountAPI("target-id", "loadCodeAssist")
	if err != nil || got.Error == "" || got.Attempts == nil || len(got.Attempts) != 0 || calls.Load() != 0 {
		t.Fatalf("developer mode gate: %+v, %v", got, err)
	}
	enableAccountDebug(t, svc)
	for _, tt := range []struct{ id, endpoint string }{
		{"target-id", ""}, {"target-id", "unknown"}, {"target-id", server.URL}, {"target-id", "LoadCodeAssist"},
		{"", "loadCodeAssist"}, {"missing-id", "loadCodeAssist"}, {"target@example.com", "loadCodeAssist"},
		{" target-id", "loadCodeAssist"}, {"TARGET-ID", "loadCodeAssist"},
	} {
		got, err := svc.DebugAccountAPI(tt.id, tt.endpoint)
		if err != nil || got.Error == "" || got.Attempts == nil || len(got.Attempts) != 0 || calls.Load() != 0 {
			t.Fatalf("invalid request %+v: %+v, %v", tt, got, err)
		}
	}
	got, err = svc.DebugAccountAPI("target-id", "loadCodeAssist")
	if err != nil || got.Error != "" || len(got.Attempts) != 1 || calls.Load() != 1 || got.AccountID != "target-id" || got.Endpoint != "loadCodeAssist" {
		t.Fatalf("exact ID result: %+v, %v", got, err)
	}
	if svc.accountStore.GetActiveAccountID() != "primary-id" {
		t.Fatal("debug changed primary account")
	}

	svc.accountStore = nil
	got, err = svc.DebugAccountAPI("target-id", "loadCodeAssist")
	if err != nil || got.Error == "" || len(got.Attempts) != 0 {
		t.Fatalf("nil account store: %+v, %v", got, err)
	}
	svc.configStore = nil
	got, err = svc.DebugAccountAPI("target-id", "loadCodeAssist")
	if err != nil || got.Error == "" {
		t.Fatalf("nil config store: %+v, %v", got, err)
	}
}

func TestDebugAccountAPIDoesNotWriteQuotaOrTier(t *testing.T) {
	isolateCloudCodeHosts(t, fixtureInstalledApp())
	svc, paths := newAccountDebugTestService(t)
	enableAccountDebug(t, svc)
	if err := svc.accountStore.SaveQuotaSnapshot("target-id", model.AccountQuotaSnapshot{AccountID: "target-id", Tier: model.TierPro, FetchedAt: 123}); err != nil {
		t.Fatal(err)
	}
	quotaBefore, err := os.ReadFile(paths.QuotasFile())
	if err != nil {
		t.Fatal(err)
	}
	accountsBefore, err := os.ReadFile(paths.AccountsFile())
	if err != nil {
		t.Fatal(err)
	}
	stateBefore := svc.accountStore.GetAccounts()
	snapshotBefore, _ := svc.accountStore.GetQuotaSnapshot("target-id")
	var targetStatus atomic.Int32
	targetStatus.Store(200)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer target-access-secret" {
			t.Error("wrong account")
		}
		if r.URL.Path == "/v1internal:loadCodeAssist" {
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":{"id":"actual-project"},"currentTier":{"id":"ultra-tier"},"access_token":"target-access-secret"}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"project":"actual-project"}` {
			t.Errorf("incorrect project: %s", body)
		}
		w.WriteHeader(int(targetStatus.Load()))
		_, _ = io.WriteString(w, `{"models":{},"error":"raw upstream evidence"}`)
	}))
	defer server.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", server.URL)
	for _, endpoint := range []string{"loadCodeAssist", "retrieveUserQuotaSummary", "fetchAvailableModels"} {
		for _, status := range []int{200, 403} {
			targetStatus.Store(int32(status))
			got, err := svc.DebugAccountAPI("target-id", endpoint)
			if err != nil || len(got.Attempts) == 0 {
				t.Fatalf("%s: %+v, %v", endpoint, got, err)
			}
			if endpoint != "loadCodeAssist" && (len(got.Attempts) != 2 || got.Attempts[1].StatusCode != status) {
				t.Fatalf("missing target attempt: %+v", got)
			}
			if !strings.Contains(got.Attempts[0].RequestHeaders, "Authorization: Bearer target-access-secret") {
				t.Fatalf("RPC omitted raw request credentials: %+v", got.Attempts[0])
			}
		}
	}
	quotaAfter, err := os.ReadFile(paths.QuotasFile())
	if err != nil {
		t.Fatal(err)
	}
	accountsAfter, err := os.ReadFile(paths.AccountsFile())
	if err != nil {
		t.Fatal(err)
	}
	snapshotAfter, _ := svc.accountStore.GetQuotaSnapshot("target-id")
	if !bytes.Equal(quotaBefore, quotaAfter) || !bytes.Equal(accountsBefore, accountsAfter) || !reflect.DeepEqual(stateBefore, svc.accountStore.GetAccounts()) || !reflect.DeepEqual(snapshotBefore, snapshotAfter) {
		t.Fatal("debug wrote quota/account tier or changed account state")
	}
}

type accountDebugRoundTripFunc func(*http.Request) (*http.Response, error)

func (f accountDebugRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestDebugAccountAPIRealRefreshDoesNotWriteQuotaOrTier(t *testing.T) {
	isolateCloudCodeHosts(t, fixtureInstalledApp())
	svc, paths := newAccountDebugTestService(t)
	enableAccountDebug(t, svc)
	accounts := svc.accountStore.GetAccounts()
	for i := range accounts {
		if accounts[i].ID == "target-id" {
			accounts[i].Tokens.RefreshToken = "target-refresh-secret"
			accounts[i].Tokens.ExpiryTimestamp = 1
			if err := svc.accountStore.SaveAccount(accounts[i]); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, id := range []string{"primary-id", "target-id"} {
		if err := svc.accountStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{AccountID: id, Tier: model.TierPro, FetchedAt: 123}); err != nil {
			t.Fatal(err)
		}
	}
	quotaBefore, err := os.ReadFile(paths.QuotasFile())
	if err != nil {
		t.Fatal(err)
	}
	accountsBefore := svc.accountStore.GetAccounts()
	snapshotsBefore := map[string]model.AccountQuotaSnapshot{}
	for _, account := range accountsBefore {
		snapshotsBefore[account.ID], _ = svc.accountStore.GetQuotaSnapshot(account.ID)
	}
	primaryBefore := svc.accountStore.GetActiveAccountID()
	var refreshes, calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			refreshes.Add(1)
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			if r.Method != http.MethodPost || r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "target-refresh-secret" {
				t.Error("real OAuth callback used incorrect refresh request")
			}
			_, _ = io.WriteString(w, `{"access_token":"renewed-target-secret","expires_in":3600}`)
			return
		}
		calls.Add(1)
		if r.Header.Get("Authorization") == "Bearer target-access-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"expired"}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer renewed-target-secret" {
			t.Error("retry did not use refreshed account token")
		}
		if r.URL.Path == "/v1internal:loadCodeAssist" {
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"actual-project","currentTier":{"id":"ultra-tier"}}`)
			return
		}
		if r.URL.Path != "/v1internal:fetchAvailableModels" {
			t.Errorf("unexpected local request path: %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"models":{}}`)
	}))
	defer server.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", server.URL)
	localURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := svc.clientRegistry.GlobalAPIClient()
	transport := client.Transport
	// 仅改本测试实例的传输层，真实 refreshAccountToken/OAuth/持久化路径不替换；
	// 任何非本地、非预期 OAuth 目的地都拒绝，不能访问真实上游。
	client.Transport = accountDebugRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == auth.GoogleTokenURL {
			clone := req.Clone(req.Context())
			target := *req.URL
			target.Scheme, target.Host = localURL.Scheme, localURL.Host
			clone.URL, clone.Host = &target, ""
			return transport.RoundTrip(clone)
		}
		if req.URL.Scheme != localURL.Scheme || req.URL.Host != localURL.Host {
			return nil, errors.New("test blocked non-local upstream")
		}
		return transport.RoundTrip(req)
	})
	got, err := svc.DebugAccountAPI("target-id", "fetchAvailableModels")
	if err != nil || got.Error != "" || refreshes.Load() != 1 || calls.Load() != 3 || len(got.Attempts) != 3 {
		t.Fatalf("real refresh result: %+v, %v; refreshes=%d calls=%d", got, err, refreshes.Load(), calls.Load())
	}
	if got.Attempts[0].StatusCode != 401 || got.Attempts[1].StatusCode != 200 || got.Attempts[2].StatusCode != 200 {
		t.Fatalf("lost refresh attempts: %+v", got.Attempts)
	}
	accountsAfter := svc.accountStore.GetAccounts()
	for _, account := range accountsAfter {
		if account.ID == "target-id" {
			if account.Tokens.AccessToken != "renewed-target-secret" || account.Tokens.ExpiryTimestamp <= 1 {
				t.Fatal("real callback did not persist refreshed token/expiry")
			}
			for i := range accountsBefore {
				if accountsBefore[i].ID == account.ID {
					accountsBefore[i].Tokens.AccessToken = account.Tokens.AccessToken
					accountsBefore[i].Tokens.ExpiryTimestamp = account.Tokens.ExpiryTimestamp
				}
			}
		}
		snapshot, _ := svc.accountStore.GetQuotaSnapshot(account.ID)
		if !reflect.DeepEqual(snapshotsBefore[account.ID], snapshot) {
			t.Fatal("real refresh changed in-memory quota")
		}
	}
	quotaAfter, err := os.ReadFile(paths.QuotasFile())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(quotaBefore, quotaAfter) || !reflect.DeepEqual(accountsBefore, accountsAfter) || svc.accountStore.GetActiveAccountID() != primaryBefore {
		t.Fatal("real refresh changed quota/tier or account fields beyond access token/expiry")
	}
	reloaded, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(accountsBefore, reloaded.GetAccounts()) {
		t.Fatal("persisted account state differs beyond access token/expiry")
	}
}

func TestDebugAccountAPIJSONContract(t *testing.T) {
	svc, _ := newAccountDebugTestService(t)
	got, err := svc.DebugAccountAPI("target-id", "loadCodeAssist")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	if len(root) != 4 || string(root["attempts"]) != "[]" || string(root["accountId"]) != `"target-id"` || string(root["endpoint"]) != `"loadCodeAssist"` || len(root["error"]) == 0 {
		t.Fatalf("unexpected result JSON: %s", data)
	}
	got.Attempts = append(got.Attempts, model.AccountAPIDebugAttempt{})
	data, _ = json.Marshal(got.Attempts[0])
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(data, &fields)
	for _, key := range []string{"endpoint", "url", "method", "requestHeaders", "requestBody", "statusCode", "durationMs", "body", "truncated", "error"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("missing field %s: %s", key, data)
		}
	}
	if len(fields) != 10 || string(fields["statusCode"]) != "0" || string(fields["durationMs"]) != "0" || string(fields["truncated"]) != "false" || string(fields["error"]) != `""` {
		t.Fatalf("attempt JSON contract: %s", data)
	}
}
