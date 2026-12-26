package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestProbeRejectsOldAccountRequestAfterSwitch(t *testing.T) {
	var current atomic.Value
	a := Source{Host: "app", AccountID: "a"}
	b := Source{Host: "app", AccountID: "b", Generation: 1}
	current.Store(a)
	probe := NewProbe(network.NewRegistry(), fixtureUserAgent)
	probe.SetSourceProvider(func() Source { return current.Load().(Source) })
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := probe.Fetch(context.Background(), FetchOptions{AccessToken: "a-token", Source: a, HTTPClient: httpDoerFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
				return probeResponse(200, `{"cloudaicompanionProject":"project-a"}`), nil
			}
			close(started)
			<-release
			return probeResponse(200, `{"models":{"a-model":{"displayName":"A"}}}`), nil
		})})
		done <- err
	}()
	<-started
	current.Store(b)
	const rawB = `{"models":{"b-model":{"displayName":"B"}}}`
	if _, err := probe.ApplyRawCatalogForSource(rawB, nil, b); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err == nil {
		t.Fatal("old request committed after account switch")
	}
	if probe.RawBody() != rawB || probe.RawBodyForSource(a) != "" {
		t.Fatal("account caches mixed")
	}
	current.Store(Source{Host: "app", AccountID: "a", Generation: 2})
	if probe.HasData() || len(probe.Models()) != 0 || probe.RawBody() != "" {
		t.Fatal("stale cache remained visible")
	}
	if snap := probe.Snapshot(); snap.Models == nil || len(snap.Models) != 0 {
		t.Fatalf("invalidated snapshot must carry non-nil empty models slice, got %#v", snap.Models)
	} else if encoded, err := json.Marshal(snap); err != nil || !strings.Contains(string(encoded), `"models":[]`) {
		t.Fatalf("invalidated snapshot json=%s err=%v", encoded, err)
	}
	if _, err := probe.ApplyRawCatalogForSource(rawB, nil, a); err == nil {
		t.Fatal("ABA selection accepted old generation")
	}
}

type httpDoerFunc func(*http.Request) (*http.Response, error)

func (f httpDoerFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func probeResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestProbeReplacesOnlyWithValidOfficialCatalog(t *testing.T) {
	probe := NewProbe(network.NewRegistry())
	initial := `{"response":{"models":{"stable":{"displayName":"Stable v1"},"removed":{"displayName":"Removed"}}}}`
	latest := `{"response":{"models":{"stable":{"displayName":"Stable v2"},"added":{"displayName":"Added"}}}}`

	if err := probe.SetRawCatalog(initial, nil); err != nil {
		t.Fatalf("set initial catalog: %v", err)
	}
	if err := probe.SetRawCatalog(latest, nil); err != nil {
		t.Fatalf("set latest catalog: %v", err)
	}

	models := probe.Models()
	if len(models) != 2 {
		t.Fatalf("latest catalog model count = %d, want 2", len(models))
	}
	byID := make(map[string]string, len(models))
	for _, entry := range models {
		byID[entry.CatalogModelID] = entry.DisplayName
	}
	if !reflect.DeepEqual(byID, map[string]string{"added": "Added", "stable": "Stable v2"}) {
		t.Fatalf("latest catalog = %v", byID)
	}

	wantModels := probe.Models()
	for name, body := range map[string]string{
		"malformed response": "{not-json",
		"empty catalog":      `{"response":{"models":{}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := probe.SetRawCatalog(body, nil); err != nil {
				t.Fatalf("SetRawCatalog: %v", err)
			}
			if probe.RawBody() != latest || !reflect.DeepEqual(probe.Models(), wantModels) {
				t.Fatalf("invalid response overwrote the last valid catalog")
			}
		})
	}
}

func TestProbeFetchBindsContextAndRefreshes401Once(t *testing.T) {
	t.Setenv(network.EnvCloudCodeURL, "")
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "bound")
	refreshCalls := 0
	requests := 0
	probe := NewProbeWithHTTPDoer(nil, httpDoerFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		if req.Context().Value(contextKey{}) != "bound" {
			t.Error("request context was not propagated")
		}
		if req.Header.Get("Authorization") == "Bearer expired" {
			return probeResponse(http.StatusUnauthorized, `{}`), nil
		}
		if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
			return probeResponse(http.StatusOK, `{"cloudaicompanionProject":"project-1"}`), nil
		}
		return probeResponse(http.StatusOK, `{"response":{"models":{"fresh":{"displayName":"Fresh"}}}}`), nil
	}), fixtureUserAgent)

	result, err := probe.Fetch(ctx, FetchOptions{
		AccessToken:     "expired",
		RefreshToken:    "refresh",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		TokenRefresh: func(refreshCtx context.Context, _ string) (string, error) {
			if refreshCtx != ctx {
				t.Error("refresh context was not propagated")
			}
			refreshCalls++
			return "renewed", nil
		},
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if refreshCalls != 1 || !result.RefreshedIn {
		t.Fatalf("refresh calls/result = %d/%+v", refreshCalls, result)
	}
	if requests != 3 || result.ProjectID != "project-1" || len(result.Models) != 1 || len(probe.Models()) != 1 {
		t.Fatalf("unexpected fetch result: requests=%d result=%+v", requests, result)
	}

	refreshCalls = 0
	unauthorized := NewProbeWithHTTPDoer(nil, httpDoerFunc(func(*http.Request) (*http.Response, error) {
		return probeResponse(http.StatusUnauthorized, `{}`), nil
	}), fixtureUserAgent)
	_, err = unauthorized.Fetch(context.Background(), FetchOptions{
		AccessToken:     "expired",
		RefreshToken:    "refresh",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		TokenRefresh: func(context.Context, string) (string, error) {
			refreshCalls++
			return "still-invalid", nil
		},
	})
	if !errors.Is(err, errUnauthorized) || refreshCalls != 1 {
		t.Fatalf("second 401 error/refresh calls = %v/%d", err, refreshCalls)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := probe.Fetch(cancelled, FetchOptions{AccessToken: "token"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled Fetch error = %v", err)
	}
}

func TestProbeRefreshCancellation(t *testing.T) {
	for _, preflight := range []bool{true, false} {
		t.Run(map[bool]string{true: "preflight", false: "401"}[preflight], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			requests := 0
			probe := NewProbeWithHTTPDoer(nil, httpDoerFunc(func(*http.Request) (*http.Response, error) {
				requests++
				return probeResponse(http.StatusUnauthorized, `{}`), nil
			}), fixtureUserAgent)
			opts := FetchOptions{
				AccessToken: "old", RefreshToken: "refresh", ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
				TokenRefresh: func(refreshCtx context.Context, _ string) (string, error) {
					if refreshCtx != ctx {
						t.Fatal("refresh context was not propagated")
					}
					cancel()
					return "", refreshCtx.Err()
				},
			}
			wantRequests := 1
			if preflight {
				opts.AccessToken = ""
				wantRequests = 0
			}
			if _, err := probe.Fetch(ctx, opts); !errors.Is(err, context.Canceled) || requests != wantRequests {
				t.Fatalf("error/requests = %v/%d, want cancellation/%d", err, requests, wantRequests)
			}
		})
	}
}

func TestProbeFetchPreservesCacheOnFailureOrEmptyCatalog(t *testing.T) {
	t.Setenv(network.EnvCloudCodeURL, "")
	const initial = `{"response":{"models":{"cached":{"displayName":"Cached"}}}}`

	cases := map[string]httpDoerFunc{
		"transport failure": func(*http.Request) (*http.Response, error) {
			return nil, errors.New("offline")
		},
		"empty catalog": func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
				return probeResponse(http.StatusOK, `{"cloudaicompanionProject":"test-project-1"}`), nil
			}
			return probeResponse(http.StatusOK, `{"response":{"models":{}}}`), nil
		},
		"oversized response": func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
				return probeResponse(http.StatusOK, `{"cloudaicompanionProject":"test-project-1"}`), nil
			}
			return probeResponse(http.StatusOK, strings.Repeat("x", maxCatalogResponseBytes+1)), nil
		},
	}

	for name, doer := range cases {
		t.Run(name, func(t *testing.T) {
			probe := NewProbeWithHTTPDoer(nil, doer, fixtureUserAgent)
			if err := probe.SetRawCatalog(initial, nil); err != nil {
				t.Fatalf("seed cache: %v", err)
			}
			wantModels := probe.Models()
			if _, err := probe.Fetch(context.Background(), FetchOptions{
				AccessToken:     "token",
				ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			}); err == nil {
				t.Fatal("expected fetch failure")
			}
			if probe.RawBody() != initial || !reflect.DeepEqual(probe.Models(), wantModels) {
				t.Fatal("failed fetch overwrote the last valid catalog")
			}
		})
	}
}

func TestProbeHasDataIdentityModelsAndExclusionGuards(t *testing.T) {
	t.Setenv(network.EnvCloudCodeURL, "")
	const validPayload = `{"models":{
		"gemini-3-flash":{"model":"MODEL_PLACEHOLDER_M18","displayName":"Gemini 3 Flash"},
		"chat_20706":{"model":"MODEL_PLACEHOLDER_M1","displayName":"Internal Chat","isInternal":true},
		"byok-custom":{"model":"MODEL_BYOK_1","displayName":"BYOK Custom"}
	}}`

	var nextBody string
	probe := NewProbeWithHTTPDoer(nil, httpDoerFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
			return probeResponse(http.StatusOK, `{"cloudaicompanionProject":"test-project-1"}`), nil
		}
		return probeResponse(http.StatusOK, nextBody), nil
	}), fixtureUserAgent)

	if probe.HasData() {
		t.Fatal("fresh probe should report HasData() == false")
	}

	if err := probe.SetRawCatalog(validPayload, []string{"byok-custom"}); err != nil {
		t.Fatalf("SetRawCatalog valid: %v", err)
	}
	if !probe.HasData() {
		t.Fatal("expected HasData() == true after valid SetRawCatalog")
	}
	if got := probe.Models(); len(got) != 1 || got[0].CatalogModelID != "gemini-3-flash" {
		t.Fatalf("probe.Models() = %+v, want only gemini-3-flash", got)
	}
	if got := probe.IdentityModels(); len(got) != 2 {
		t.Fatalf("probe.IdentityModels() len = %d, want 2 (visible + internal, excluding byok-custom)", len(got))
	}

	wantModels := probe.Models()
	wantIdentity := probe.IdentityModels()

	for name, body := range map[string]string{
		"empty":         "",
		"only-excluded": `{"models":{"byok-custom":{"model":"MODEL_BYOK_1","displayName":"BYOK Custom"}}}`,
		"only-internal": `{"models":{"chat_999":{"model":"MODEL_PLACEHOLDER_M99","isInternal":true}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := probe.SetRawCatalog(body, []string{"byok-custom"}); err != nil {
				t.Fatalf("SetRawCatalog(%s): %v", name, err)
			}
			if !probe.HasData() || probe.RawBody() != validPayload ||
				!reflect.DeepEqual(probe.Models(), wantModels) ||
				!reflect.DeepEqual(probe.IdentityModels(), wantIdentity) {
				t.Fatalf("SetRawCatalog(%s) mutated cached state", name)
			}

			if body == "" {
				return
			}
			nextBody = body
			if _, err := probe.Fetch(context.Background(), FetchOptions{
				AccessToken:      "token",
				ExpiryTimestamp:  time.Now().Add(time.Hour).Unix(),
				ExcludedModelIDs: []string{"byok-custom"},
			}); err == nil {
				t.Fatalf("Fetch(%s) expected error", name)
			}
			if probe.RawBody() != validPayload || !reflect.DeepEqual(probe.Models(), wantModels) {
				t.Fatalf("Fetch(%s) overwrote cached catalog", name)
			}
		})
	}

	probe.Clear()
	if probe.HasData() || probe.RawBody() != "" || len(probe.Models()) != 0 || len(probe.IdentityModels()) != 0 {
		t.Fatal("Clear() did not reset all probe state")
	}
}

func TestProbeFetchRequestBodyAndApplyIfChangedAndExcludedIDs(t *testing.T) {
	var fetchBody map[string]string
	probe := NewProbeWithHTTPDoer(nil, httpDoerFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
			return probeResponse(http.StatusOK, `{"cloudaicompanionProject":"proj-ultra","paidTier":{"id":"g1-ultra-tier"}}`), nil
		}
		rawReq, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(rawReq, &fetchBody)
		return probeResponse(http.StatusOK, `{"models":{"agent-ultra":{"model":"MODEL_PLACEHOLDER_M777","displayName":"Agent Ultra","roles":["agent"]}}}`), nil
	}), fixtureUserAgent)

	res, err := probe.Fetch(context.Background(), FetchOptions{
		AccessToken:     "tok",
		ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
	})
	if err != nil || res == nil || len(res.Models) != 1 || res.Models[0].CatalogModelID != "agent-ultra" {
		t.Fatalf("Fetch = %+v, err=%v", res, err)
	}
	if fetchBody["project"] != "proj-ultra" || len(fetchBody) != 1 {
		t.Fatalf("fetchBody = %+v, want strictly {project: proj-ultra}", fetchBody)
	}

	const sameCatalog = `{"models":{"agent-ultra":{"model":"MODEL_PLACEHOLDER_M777","displayName":"Agent Ultra","roles":["agent"]}}}`
	changed, err := probe.ApplyRawCatalogIfChanged(sameCatalog, nil)
	if err != nil || changed {
		t.Fatalf("unchanged ApplyRawCatalogIfChanged = (%v, %v), want (false, nil)", changed, err)
	}
	const updatedCatalog = `{"models":{"agent-ultra":{"model":"MODEL_PLACEHOLDER_M777","displayName":"Agent Ultra v2","roles":["agent"]}}}`
	changed, err = probe.ApplyRawCatalogIfChanged(updatedCatalog, nil)
	if err != nil || !changed {
		t.Fatalf("changed ApplyRawCatalogIfChanged = (%v, %v), want (true, nil)", changed, err)
	}

	excluded := ExcludedCustomModelIDs(&model.AppConfig{
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "var-1", CatalogModelID: "models/byok-1"},
			{CatalogModelID: "byok-2"},
		},
	})
	if !reflect.DeepEqual(excluded, []string{"var-1", "byok-1", "byok-2"}) {
		t.Fatalf("ExcludedCustomModelIDs = %v, want [var-1 byok-1 byok-2]", excluded)
	}
}

// 官方目录同时用于可见模型、完整身份学习和运行时占位。即使条目被隐藏也不能漏学。
func BenchmarkApplyOfficialCatalog(b *testing.B) {
	const count = 128
	body := benchmarkCatalog(count)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for b.Loop() {
		var probe Probe
		ok, err := probe.applyRawCatalog(body, nil, false)
		if err != nil || !ok || len(probe.snapshot.Models) != count-count/8 || len(probe.identityModels) != count {
			b.Fatalf("catalog count mismatch: %v", err)
		}
	}
}

func TestProbePreservesCatalogIdentityAcrossEquivalentJSON(t *testing.T) {
	var probe Probe
	source := Source{Host: "app", AccountID: "a"}
	initial := `{"models":{"one":{"model":"one","extra":{"b":2,"a":1.0,"c":-0}},"two":{"disabled":true,"model":"two"}}}`
	equivalent := `{"response":{"models":{"two":{"model":"two","disabled":true},"one":{"extra":{"a":0,"a":1e0, "b":2,"c":-0.0}, "model":"one"}}}}`
	if changed, err := probe.ApplyRawCatalogForSource(initial, nil, source); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if changed, err := probe.ApplyRawCatalogForSource(equivalent, nil, source); err != nil || changed {
		t.Fatalf("equivalent response changed snapshot: %v %v", changed, err)
	}
	if len(probe.Models()) != 1 || len(probe.IdentityModels()) != 2 || probe.RawBody() != initial {
		t.Fatal("visible catalog, identity metadata or original diagnostics lost")
	}
}

func BenchmarkReadIdentitySnapshot(b *testing.B) {
	body := benchmarkCatalog(128)
	b.ReportAllocs()
	for b.Loop() {
		snap, identities := ParseCatalog(body)
		if len(snap.Models) != 112 || len(identities) != 128 {
			b.Fatal("可见目录与身份条目不匹配")
		}
	}
}

func benchmarkCatalog(count int) string {
	var models strings.Builder
	models.WriteString(`{"response":{"models":{`)
	for i := range count {
		if i > 0 {
			models.WriteByte(',')
		}
		fmt.Fprintf(&models, `"agent-%d":{"model":"model-%d","vertexModelId":"vertex-%d","displayName":"Agent %d","modelProvider":"GOOGLE","supportsImages":true,"isInternal":%t,"maxTokens":128000,"quotaInfo":{"remainingFraction":0.75,"resetTime":"2026-01-02T12:00:00Z"},"tags":{"title":"Preview"},"roles":["agent"]}`, i, i, i, i, i%8 == 0)
	}
	models.WriteString(`},"agentModelSorts":[{"groups":[{"modelIds":["agent-1","agent-2"]}]}]}}`)
	return models.String()

}

func BenchmarkCatalogQuotaOverlay(b *testing.B) {
	body := benchmarkCatalog(128)
	for _, mode := range []string{"unchanged", "one", "all"} {
		b.Run(mode, func(b *testing.B) {
			resolve := func(id, runtime string, existing jsonwire.Object) (CatalogQuotaInfoOverride, bool) {
				if runtime == "" || len(existing) != 2 {
					b.Fatal("missing model metadata")
				}
				return CatalogQuotaInfoOverride{RemainingFraction: 0.92}, mode == "all" || mode == "one" && id == "agent-4"
			}
			b.ReportAllocs()
			for b.Loop() {
				projected, err := ApplyCatalogQuotaOverrides(body, resolve)
				if err != nil || (projected == body) != (mode == "unchanged") {
					b.Fatalf("quota projection: %v", err)
				}
			}
		})
	}
}
