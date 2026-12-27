package quotas

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type disabledRefreshTransport struct {
	calls, probes atomic.Int32
	onModels      func()
}

func (tr *disabledRefreshTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.calls.Add(1)
	var body string
	switch req.URL.Path {
	case "/v1internal:loadCodeAssist":
		body = `{"cloudaicompanionProject":"fixture"}`
	case "/v1internal:retrieveUserQuotaSummary":
		body = `{"groups":[]}`
	case "/v1internal:fetchAvailableModels":
		if tr.onModels != nil {
			tr.onModels()
		}
		body = `{"models":{"gemini-flash":{}}}`
	case "/v1internal:streamGenerateContent":
		tr.probes.Add(1)
		body = "data: " + `{"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"ok"}]}}]}}` + "\n\n"
	default:
		return nil, errors.New("unexpected path: " + req.URL.Path)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func newDisabledRefreshFixture(t *testing.T) (*Service, *disabledRefreshTransport, model.AccountInfo) {
	t.Helper()
	db, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	acc := model.AccountInfo{ID: "a", Profile: model.AccountProfile{Email: "a@example.invalid"}, Tokens: model.OAuthTokens{AccessToken: "fixture"}}
	if err := db.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	tr := new(disabledRefreshTransport)
	registry := network.NewRegistry()
	t.Cleanup(registry.Close)
	registry.GlobalAPIClient().Transport = tr
	s := New(quota.NewFetcher(nil, nil, registry, fixtureQuotaUserAgent), db, nil, nil, nil)
	t.Cleanup(s.Close)
	return s, tr, acc
}

func TestDisabledAccountQueuedBatchAndSingle(t *testing.T) {
	for _, probe := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "probe"}[probe], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := context.Background()
				s, tr, acc := newDisabledRefreshFixture(t)
				db := s.accountStore
				slots := s.manualSlots
				if probe {
					slots = s.probeBatchSlots
				}
				for range cap(slots) {
					slots <- struct{}{}
				}
				go func() {
					result, err := s.RefreshAllWithOptions(ctx, probe)
					if err != nil || !result[acc.ID].Skipped || result[acc.ID].ProbeExecuted {
						t.Errorf("queued batch: %+v, %v", result, err)
					}
				}()
				synctest.Wait()
				if s.refreshAll == nil || s.refreshAll.calls[acc.ID] == nil {
					t.Fatal("batch was not queued")
				}
				if err := db.SetAccountDisabled(acc.ID, true); err != nil {
					t.Fatal(err)
				}
				if err := s.RefreshAfterSignIn(ctx, acc.ID); err != nil {
					t.Fatal(err)
				}
				if wake, err := s.RefreshAfterWake(ctx, acc.ID); err != nil || !wake.Skipped {
					t.Fatal("wake-up fetched a disabled account")
				}
				if snap, err := s.RefreshAccountSince(ctx, acc.ID, time.Now()); err != nil || snap != nil || tr.calls.Load() != 0 {
					t.Fatal("automatic correction fetched a disabled account")
				}
				one, err := s.RefreshAccountWithOptions(ctx, acc.ID, false)
				if err != nil || !one.Success || one.ProbeExecuted || !db.IsAccountDisabled(acc.ID) {
					t.Fatalf("single: %+v, %v", one, err)
				}
				<-slots
				synctest.Wait()
				result, err := s.RefreshAllWithOptions(ctx, true)
				if err != nil || !result[acc.ID].Skipped || tr.calls.Load() != 3 || tr.probes.Load() != 0 {
					t.Fatalf("want only one plain refresh, calls=%d probes=%d results=%+v", tr.calls.Load(), tr.probes.Load(), result)
				}
				if snap, ok := db.GetQuotaSnapshot(acc.ID); !ok || snap.FetchedAt == 0 {
					t.Fatal("single refresh did not persist the snapshot")
				}
			})
		})
	}
}

func TestDisabledAccountBeforeBatchInference(t *testing.T) {
	s, tr, acc := newDisabledRefreshFixture(t)
	db := s.accountStore
	tr.onModels = func() {
		if err := db.SetAccountDisabled(acc.ID, true); err != nil {
			t.Error(err)
		}
	}
	result, err := s.RefreshAllWithOptions(t.Context(), true)
	if err != nil || !result[acc.ID].Success || result[acc.ID].ProbeExecuted || tr.probes.Load() != 0 {
		t.Fatalf("disabled during active refresh: %+v %v", result, err)
	}
	one, err := s.RefreshAccountWithOptions(t.Context(), acc.ID, true)
	if err != nil || !one.ProbeExecuted || tr.probes.Load() != 1 || !db.IsAccountDisabled(acc.ID) {
		t.Fatalf("explicit single probe: %+v %v", one, err)
	}
}
