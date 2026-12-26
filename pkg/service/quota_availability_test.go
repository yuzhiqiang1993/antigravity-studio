package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestRefreshAllWithOptionsChecksDarkSuspendedAccountsSerially(t *testing.T) {
	var streamInFlight atomic.Int32
	var maxStreamInFlight atomic.Int32
	var streamCalls atomic.Int32
	tosBody := `{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-test"}`)
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = io.WriteString(w, `{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":0.9,"resetTime":"2030-01-02T03:04:05Z"}]}]}`)
		case "/v1internal:fetchAvailableModels":
			_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"quotaInfo":{"remainingFraction":0.9}}}}`)
		case "/v1internal:streamGenerateContent":
			cur := streamInFlight.Add(1)
			for {
				prev := maxStreamInFlight.Load()
				if cur <= prev || maxStreamInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			defer streamInFlight.Add(-1)
			streamCalls.Add(1)
			time.Sleep(10 * time.Millisecond)
			if token == "Bearer tok-dark" {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, tosBody)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	suspendedMsg := "TOS_VIOLATION: already suspended"
	accounts := []model.AccountInfo{
		{ID: "healthy", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "h@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-h"}},
		{ID: "dark", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "dark@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-dark"}},
		{ID: "exp", Status: model.AccountStatusExpired, Profile: model.AccountProfile{Email: "exp@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-exp"}},
		{ID: "sus", Status: model.AccountStatusError, LastErrorMessage: &suspendedMsg, Profile: model.AccountProfile{Email: "sus@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-sus"}},
	}
	if err := accStore.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	svc := quotas.New(quota.NewFetcher(nil, nil, network.NewRegistry(), fixtureQuotaUserAgent), accStore, nil, nil, nil)

	// 1. 默认 RefreshAll 不发送推理探针
	resPlain, err := svc.RefreshAll(context.Background())
	if err != nil || streamCalls.Load() != 0 || resPlain["dark"].IsForbidden {
		t.Fatalf("plain RefreshAll must not probe: calls=%d dark=%+v err=%v", streamCalls.Load(), resPlain["dark"], err)
	}

	// 2. 开启可用性检测的批量刷新单并发探针并检出暗封号
	resProbe, err := svc.RefreshAllWithOptions(context.Background(), true)
	if err != nil {
		t.Fatalf("RefreshAllWithOptions(true): %v", err)
	}
	if maxStreamInFlight.Load() > 1 {
		t.Fatalf("probe batch max concurrency = %d, want 1", maxStreamInFlight.Load())
	}
	if !resProbe["exp"].Skipped || !resProbe["sus"].Skipped {
		t.Fatalf("expired and suspended accounts must still be skipped: exp=%+v sus=%+v", resProbe["exp"], resProbe["sus"])
	}
	if !resProbe["healthy"].ProbeExecuted || resProbe["healthy"].ProbeStatus != model.AvailabilityProbeAvailable {
		t.Fatalf("healthy probe result unexpected: %+v", resProbe["healthy"])
	}
	if !resProbe["dark"].ProbeExecuted || resProbe["dark"].ProbeStatus != model.AvailabilityProbeSuspended || !resProbe["dark"].IsForbidden {
		t.Fatalf("dark suspended probe result unexpected: %+v", resProbe["dark"])
	}
	darkAcc, _ := accStore.GetAccount(context.Background(), "dark")
	if darkAcc.Status != model.AccountStatusError || !darkAcc.IsSuspended() {
		t.Fatalf("dark account should be persisted ERROR & suspended, got %+v", darkAcc)
	}
}

func TestRefreshAllWithOptionsDoesNotCollapseIntoInFlightPlainBatch(t *testing.T) {
	plainStarted := make(chan struct{})
	releasePlain := make(chan struct{})
	var phase atomic.Int32
	var probeCalls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			if phase.Load() == 0 {
				select {
				case <-plainStarted:
				default:
					close(plainStarted)
				}
				<-releasePlain
			}
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-1"}`)
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = io.WriteString(w, `{"groups":[]}`)
		case "/v1internal:fetchAvailableModels":
			_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"quotaInfo":{"remainingFraction":0.9}}}}`)
		case "/v1internal:streamGenerateContent":
			probeCalls.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accStore, _ := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	_ = accStore.SaveAccounts([]model.AccountInfo{
		{ID: "a1", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "a1@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-1"}},
	})
	svc := quotas.New(quota.NewFetcher(nil, nil, network.NewRegistry(), fixtureQuotaUserAgent), accStore, nil, nil, nil)

	plainDone := make(chan error, 1)
	go func() {
		_, err := svc.RefreshAll(context.Background())
		plainDone <- err
	}()
	<-plainStarted

	probeDone := make(chan map[string]model.QuotaRefreshResult, 1)
	go func() {
		res, _ := svc.RefreshAllWithOptions(context.Background(), true)
		probeDone <- res
	}()

	time.Sleep(30 * time.Millisecond)
	phase.Store(1)
	close(releasePlain)
	if err := <-plainDone; err != nil {
		t.Fatalf("plain batch error: %v", err)
	}
	res := <-probeDone
	if probeCalls.Load() != 1 || !res["a1"].ProbeExecuted || res["a1"].ProbeStatus != model.AvailabilityProbeAvailable {
		t.Fatalf("probe batch should run independently after plain batch, calls=%d res=%+v", probeCalls.Load(), res["a1"])
	}
}

func TestRefreshAccountWithOptionsAndCheckAccountAvailability(t *testing.T) {
	var streamCalls atomic.Int32
	var returnTos atomic.Bool
	returnTos.Store(true)
	tosBody := `{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-single"}`)
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = io.WriteString(w, `{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":1,"resetTime":"2030-01-02T03:04:05Z"}]}]}`)
		case "/v1internal:fetchAvailableModels":
			_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"quotaInfo":{"remainingFraction":1}}}}`)
		case "/v1internal:streamGenerateContent":
			streamCalls.Add(1)
			if returnTos.Load() {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, tosBody)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accStore, _ := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	acc := model.AccountInfo{
		ID:      "single-dark",
		Status:  model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "single@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "tok-single"},
	}
	_ = accStore.SaveAccount(acc)
	svc := quotas.New(quota.NewFetcher(nil, nil, network.NewRegistry(), fixtureQuotaUserAgent), accStore, nil, nil, NewEventBus())

	// 1. 单刷关闭检测时，不触发探针
	resNoProbe, err := svc.RefreshAccountWithOptions(context.Background(), acc.ID, false)
	if err != nil || !resNoProbe.Success || streamCalls.Load() != 0 || resNoProbe.ProbeExecuted {
		t.Fatalf("RefreshAccountWithOptions(false) unexpected: res=%+v calls=%d err=%v", resNoProbe, streamCalls.Load(), err)
	}

	// 2. 单刷开启检测时，对 ACTIVE 暗封号强制探针并标为封禁
	resProbe, err := svc.RefreshAccountWithOptions(context.Background(), acc.ID, true)
	if err != nil || !resProbe.ProbeExecuted || resProbe.ProbeStatus != model.AvailabilityProbeSuspended || !resProbe.IsForbidden {
		t.Fatalf("RefreshAccountWithOptions(true) should detect TOS ban: res=%+v err=%v", resProbe, err)
	}

	// 3. 已封禁号在单刷取消检测时，不发探针且不被洗白
	returnTos.Store(false)
	beforeCalls := streamCalls.Load()
	resSkipProbe, err := svc.RefreshAccountWithOptions(context.Background(), acc.ID, false)
	if err != nil || streamCalls.Load() != beforeCalls || !resSkipProbe.IsForbidden {
		t.Fatalf("RefreshAccountWithOptions(false) must keep suspended account forbidden without probe: res=%+v calls=%d/%d err=%v",
			resSkipProbe, streamCalls.Load(), beforeCalls, err)
	}

	// 4. 独立检测入口在解封后恢复 ACTIVE
	availRes, err := svc.CheckAccountAvailability(context.Background(), acc.ID)
	if err != nil || availRes.Status != model.AvailabilityProbeAvailable || !availRes.RestoredFromSuspension {
		t.Fatalf("CheckAccountAvailability recovery failed: res=%+v err=%v", availRes, err)
	}
	recovered, _ := accStore.GetAccount(context.Background(), acc.ID)
	if recovered.Status != model.AccountStatusActive || recovered.LastErrorMessage != nil {
		t.Fatalf("account should be restored ACTIVE, got %+v", recovered)
	}
}

func TestReportAuxiliaryUpstreamFeedbackPersistsToSSuspension(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accA := model.AccountInfo{ID: "aux-tos", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "aux-tos@example.com"}}
	accB := model.AccountInfo{ID: "aux-model", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "aux-model@example.com"}}
	if err := accStore.SaveAccounts([]model.AccountInfo{accA, accB}); err != nil {
		t.Fatal(err)
	}
	bus := NewEventBus()
	var trayNotifications atomic.Int32
	unsub := bus.SubscribeTrayState(func() { trayNotifications.Add(1) })
	defer unsub()

	// 未接受条款是权限限制，不得触发永久账号错误或清空配额。
	terms := `{"error":{"message":"Please accept the Terms of Service","details":[{"reason":"CONSUMER_TERMS_NOT_ACCEPTED"}]}}`
	(&StudioService{accountStore: accStore, eventBus: bus}).assist().ReportFeedback(
		sessionAttemptFixture(accB.ID, "gemini-2.5-flash", http.StatusForbidden, terms),
		&model.AccountSelectionDecision{ReasonCode: model.ReasonPoolDisabledUseHost},
	)
	if got, _ := accStore.GetAccount(t.Context(), accB.ID); got.IsSuspended() || got.Status != model.AccountStatusActive {
		t.Fatal("待确认服务条款被误判为封禁")
	}

	// 1. 即使 accountPool == nil，辅助请求命中 403 TOS_VIOLATION 也必须持久化 ERROR、收口快照并广播事件
	tosBody := `{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}`
	(&StudioService{accountStore: accStore, eventBus: bus}).assist().ReportFeedback(
		sessionAttemptFixture(accA.ID, "gemini-2.5-flash", http.StatusForbidden, tosBody), nil,
	)
	gotA, _ := accStore.GetAccount(context.Background(), accA.ID)
	snapA, okA := accStore.GetQuotaSnapshot(accA.ID)
	if gotA.Status != model.AccountStatusError || !gotA.IsSuspended() || !okA || !snapA.IsForbidden {
		t.Fatalf("auxiliary 403 TOS_VIOLATION should persist suspended state and snapshot, got acc=%+v snap=%+v", gotA, snapA)
	}
	if trayNotifications.Load() < 2 {
		t.Fatalf("expected quota & account list events emitted (>=2 tray notifications), got %d", trayNotifications.Load())
	}

	// 2. 普通单模型 403 仅做模型冷却，不得持久化为封禁
	ap := pool.NewAccountPool(accStore)
	defer ap.Close()
	(&StudioService{accountStore: accStore, accountPool: ap, eventBus: bus}).assist().ReportFeedback(
		sessionAttemptFixture(accB.ID, "claude-opus-5-5", http.StatusForbidden, `{"error":{"status":"PERMISSION_DENIED","message":"You do not have access to this model"}}`), nil,
	)
	gotB, _ := accStore.GetAccount(context.Background(), accB.ID)
	if gotB.Status != model.AccountStatusActive || gotB.IsSuspended() {
		t.Fatalf("ordinary single-model 403 must not mark account suspended, got %+v", gotB)
	}
}
