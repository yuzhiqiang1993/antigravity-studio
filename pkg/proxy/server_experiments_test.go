package proxy

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestHostExperimentsNormalizationAndSanitize(t *testing.T) {
	cfg, err := model.NormalizeHostExperimentsConfig(model.HostExperimentsConfig{
		Enabled: true,
		Overrides: map[string]bool{
			"  enable-battle-mode  ": true,
			"enable-holiday-frost":   false,
		},
	})
	if err != nil {
		t.Fatalf("unexpected normalize error: %v", err)
	}
	if !cfg.Enabled || len(cfg.Overrides) != 2 || !cfg.Overrides["enable-battle-mode"] || cfg.Overrides["enable-holiday-frost"] {
		t.Fatalf("unexpected normalized config: %+v", cfg)
	}

	if _, err := model.NormalizeHostExperimentsConfig(model.HostExperimentsConfig{
		Enabled:   true,
		Overrides: map[string]bool{"bad flag!": true},
	}); err == nil {
		t.Fatalf("expected invalid flag name error")
	}

	sanitized := model.SanitizeHostExperimentsConfig(model.HostExperimentsConfig{
		Enabled: true,
		Overrides: map[string]bool{
			"":                    true,
			"invalid flag name":   true,
			" enable-good-flag  ": true,
		},
	})
	if len(sanitized.Overrides) != 1 || !sanitized.Overrides["enable-good-flag"] {
		t.Fatalf("unexpected sanitized config: %+v", sanitized)
	}
}

func TestHandleOfficialExperimentsLifecycleAndRelayDisabled(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)

	var upstreamStatus = http.StatusOK
	var upstreamBody = `{"experimentIds":["exp-1"],"flags":[{"name":"enable-battle-mode","boolValue":false},{"name":"enable-legacy","bool_value":true},{"name":"use-aicode-mendel","boolValue":false}],"debugString":"ok"}`
	var upstreamHeaders = http.Header{"Content-Type": []string{"application/json"}}
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: upstreamStatus,
			Header:     upstreamHeaders.Clone(),
			Body:       io.NopCloser(strings.NewReader(upstreamBody)),
		}, nil
	})}

	// 1. 未启用覆写且无活跃路由开关时：原样透传，但观测统计正确记账。
	req := httptest.NewRequest(http.MethodPost, "/v1internal:listExperiments", strings.NewReader(`{}`))
	req.Header.Set("X-Antigravity-Client", "Antigravity App")
	req.Header.Set("Authorization", "Bearer host-token")
	rec := httptest.NewRecorder()
	s.handleOfficialRequest(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != upstreamBody {
		t.Fatalf("disabled passthrough = (%d, %s)", rec.Code, rec.Body.String())
	}
	st := s.HostExperimentsStatus()
	if st.InterceptCount != 1 || st.LastUpstreamFlagCount != 3 || st.LastAppliedCount != 0 {
		t.Fatalf("unexpected telemetry after passthrough: %+v", st)
	}

	// 1b. 未启用 HostExperiments 覆写时，上游下发全部 9 个 AICODE 路由开关为 true 也必须自动压制为 false。
	upstreamBody = `{"flags":[` +
		`{"name":"enable-legacy","boolValue":true},` +
		`{"name":"use-aicode-mendel","boolValue":true},` +
		`{"name":"shadow-call-aicode-mendel","boolValue":true},` +
		`{"name":"use-aicode-jetski-endpoint","bool_value":true},` +
		`{"name":"use-aicode-preprod-endpoint","boolValue":true},` +
		`{"name":"enable-inference-traffic-migration","boolValue":true},` +
		`{"name":"shadow-call-aicode-models","boolValue":true},` +
		`{"name":"use-aicode-fetch-licenses","boolValue":true},` +
		`{"name":"shadow-call-aicode-fetch-licenses","boolValue":true},` +
		`{"name":"shadow-call-aicode-user-settings","boolValue":true}` +
		`]}`
	reqGuard := httptest.NewRequest(http.MethodPost, "/v1internal:listExperiments", strings.NewReader(`{}`))
	reqGuard.Header.Set("X-Antigravity-Client", "Antigravity App")
	reqGuard.Header.Set("Authorization", "Bearer host-token")
	recGuard := httptest.NewRecorder()
	s.handleOfficialRequest(recGuard, reqGuard)
	if recGuard.Code != http.StatusOK {
		t.Fatalf("routing guard status = %d body=%s", recGuard.Code, recGuard.Body.String())
	}
	var guarded struct {
		Flags []struct {
			Name      string `json:"name"`
			BoolValue *bool  `json:"boolValue"`
			BoolSnake *bool  `json:"bool_value"`
		} `json:"flags"`
	}
	if err := json.Unmarshal(recGuard.Body.Bytes(), &guarded); err != nil {
		t.Fatalf("unmarshal guarded body: %v", err)
	}
	guardedMap := make(map[string]bool)
	for _, f := range guarded.Flags {
		if f.BoolValue != nil {
			guardedMap[f.Name] = *f.BoolValue
		} else if f.BoolSnake != nil {
			guardedMap[f.Name] = *f.BoolSnake
		}
	}
	for _, flagName := range []string{
		"use-aicode-mendel",
		"shadow-call-aicode-mendel",
		"use-aicode-jetski-endpoint",
		"use-aicode-preprod-endpoint",
		"enable-inference-traffic-migration",
		"shadow-call-aicode-models",
		"use-aicode-fetch-licenses",
		"shadow-call-aicode-fetch-licenses",
		"shadow-call-aicode-user-settings",
	} {
		if val, ok := guardedMap[flagName]; !ok || val {
			t.Fatalf("routing flag %s = (%v, %v), want false", flagName, val, ok)
		}
	}
	if !guardedMap["enable-legacy"] {
		t.Fatalf("non-routing flag enable-legacy unexpectedly altered: %+v", guardedMap)
	}
	stGuard := s.HostExperimentsStatus()
	if stGuard.InterceptCount != 2 || stGuard.LastAppliedCount != 9 || stGuard.ActiveOverrideCount != 0 {
		t.Fatalf("routing guard telemetry mismatch (want applied=9, activeOverrides=0): %+v", stGuard)
	}

	upstreamBody = `{"experimentIds":["exp-1"],"flags":[{"name":"enable-battle-mode","boolValue":false},{"name":"enable-legacy","bool_value":true},{"name":"use-aicode-mendel","boolValue":true}],"debugString":"ok"}`

	// 2. 开启覆写且关闭账号池调度（relayDisabled = true）：覆写仍必须生效，且默认屏蔽 use-aicode-mendel。
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.Enabled = false
		cfg.HostExperiments = model.HostExperimentsConfig{
			Enabled: true,
			Overrides: map[string]bool{
				"enable-battle-mode":          true,
				"enable-legacy":               false,
				"enable-conversation-forking": true,
				"enable-holiday-frost":        false,
			},
		}
		return nil
	}); err != nil {
		t.Fatalf("update config failed: %v", err)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/v1internal:listExperiments", strings.NewReader(`{}`))
	req2.Header.Set("X-Antigravity-Client", "Antigravity App")
	req2.Header.Set("Authorization", "Bearer host-token")
	rec2 := httptest.NewRecorder()
	s.handleOfficialRequest(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("patched status = %d body=%s", rec2.Code, rec2.Body.String())
	}

	var parsed struct {
		ExperimentIDs []string `json:"experimentIds"`
		Flags         []struct {
			Name      string `json:"name"`
			BoolValue *bool  `json:"boolValue"`
			BoolSnake *bool  `json:"bool_value"`
		} `json:"flags"`
		DebugString string `json:"debugString"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal patched body failed: %v (%s)", err, rec2.Body.String())
	}
	if parsed.DebugString != "ok" || len(parsed.ExperimentIDs) != 1 {
		t.Fatalf("non-flag fields corrupted: %+v", parsed)
	}

	got := make(map[string]bool)
	for _, f := range parsed.Flags {
		if f.BoolValue != nil {
			got[f.Name] = *f.BoolValue
		} else if f.BoolSnake != nil {
			got[f.Name] = *f.BoolSnake
		}
	}
	want := map[string]bool{
		"enable-battle-mode":          true,
		"enable-legacy":               false,
		"enable-conversation-forking": true,
		"enable-holiday-frost":        false,
		"use-aicode-mendel":           false,
	}
	for k, w := range want {
		v, ok := got[k]
		if !ok || v != w {
			t.Fatalf("flag %s = (%v, %v), want %v; body=%s", k, v, ok, w, rec2.Body.String())
		}
	}
	st2 := s.HostExperimentsStatus()
	if st2.InterceptCount != 3 || st2.LastAppliedCount != 5 || st2.ActiveOverrideCount != 4 || !st2.Enabled {
		t.Fatalf("unexpected telemetry after patch (want applied=5: 4 overrides + 1 suppressed routing flag): %+v", st2)
	}
	if len(st2.LastChanges) != st2.LastAppliedCount {
		t.Fatalf("missing change details: %+v", st2)
	}
	for _, change := range st2.LastChanges {
		if change.To != want[change.Name] || (change.Source == "routing") != (change.Name == "use-aicode-mendel") {
			t.Fatalf("wrong target or source: %+v", change)
		}
		if change.Added != (change.From == nil) || change.From != nil && *change.From == change.To {
			t.Fatalf("wrong old value: %+v", change)
		}
	}

	// 3. 验证包装字段 {"response":{"flags":[...]}} 以及显式设置 use-aicode-mendel=true 时保留用户值。
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.HostExperiments.Overrides["use-aicode-mendel"] = true
		return nil
	}); err != nil {
		t.Fatalf("update config failed: %v", err)
	}
	upstreamBody = `{"response":{"flags":[{"name":"use-aicode-mendel","boolValue":false}]}}`
	req3 := httptest.NewRequest(http.MethodPost, "/v1internal:listExperiments", strings.NewReader(`{}`))
	req3.Header.Set("X-Antigravity-Client", "Antigravity IDE")
	req3.Header.Set("Authorization", "Bearer host-token")
	rec3 := httptest.NewRecorder()
	s.handleOfficialRequest(rec3, req3)
	var wrapped struct {
		Response struct {
			Flags []struct {
				Name      string `json:"name"`
				BoolValue bool   `json:"boolValue"`
			} `json:"flags"`
		} `json:"response"`
	}
	if err := json.Unmarshal(rec3.Body.Bytes(), &wrapped); err != nil {
		t.Fatalf("unmarshal wrapped body failed: %v", err)
	}
	foundMendel := false
	for _, f := range wrapped.Response.Flags {
		if f.Name == "use-aicode-mendel" && f.BoolValue {
			foundMendel = true
		}
	}
	if !foundMendel {
		t.Fatalf("expected explicit use-aicode-mendel=true to win, got %s", rec3.Body.String())
	}
	if st3 := s.HostExperimentsStatus(); st3.LastAppliedCount != 5 || st3.ActiveOverrideCount != 5 {
		t.Fatalf("unexpected telemetry after explicit override patch: %+v", st3)
	}

	// 4. 断开接管宿主走透明直通，不应修改响应。
	upstreamBody = `{"flags":[{"name":"enable-battle-mode","boolValue":false}]}`
	s.SetHostDirectPassthroughChecker(func(ht model.HostType) bool {
		return ht == model.HostTypeApp
	})
	reqBypass := httptest.NewRequest(http.MethodPost, "/v1internal:listExperiments", strings.NewReader(`{}`))
	reqBypass.Header.Set("X-Antigravity-Client", "Antigravity App")
	reqBypass.Header.Set("Authorization", "Bearer host-token")
	recBypass := httptest.NewRecorder()
	s.handleOfficialRequest(recBypass, reqBypass)
	if recBypass.Code != http.StatusOK || recBypass.Body.String() != upstreamBody {
		t.Fatalf("direct bypass modified experiments response: %s", recBypass.Body.String())
	}
	s.SetHostDirectPassthroughChecker(nil)

	// 5. 上游返回非 200 时原样透传并记录 LastError。
	upstreamStatus = http.StatusServiceUnavailable
	upstreamBody = `{"error":"unavailable"}`
	reqErr := httptest.NewRequest(http.MethodPost, "/v1internal:listExperiments", strings.NewReader(`{}`))
	reqErr.Header.Set("X-Antigravity-Client", "Antigravity IDE")
	reqErr.Header.Set("Authorization", "Bearer host-token")
	recErr := httptest.NewRecorder()
	s.handleOfficialRequest(recErr, reqErr)
	if recErr.Code != http.StatusServiceUnavailable || recErr.Body.String() != upstreamBody {
		t.Fatalf("expected 503 passthrough, got (%d, %s)", recErr.Code, recErr.Body.String())
	}
	if stErr := s.HostExperimentsStatus(); stErr.LastError == "" || len(stErr.LastChanges) != 0 || stErr.LastAppliedCount != 0 || stErr.LastUpstreamFlagCount != 0 {
		t.Fatalf("failed request retained prior changes: %+v", stErr)
	}
}

func TestExperimentStatusIsolationAndRedaction(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	const secret = "private-marker"
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("unreachable https://example.invalid/path?api_key=" + secret)
	})}
	req := httptest.NewRequest(http.MethodPost, "/v1internal:listExperiments", strings.NewReader(`{}`))
	req.Header.Set("X-Antigravity-Client", "Antigravity App")
	req.Header.Set("Authorization", "Bearer host-token")
	rec := httptest.NewRecorder()
	s.handleOfficialRequest(rec, req)
	status := s.HostExperimentsStatus()
	if rec.Code != http.StatusBadGateway || status.LastError == "" || strings.Contains(status.LastError+rec.Body.String(), secret) {
		t.Fatal("experiment fetch error was missing or exposed credentials")
	}
	s.experimentsState.record("app", 1, []model.HostExperimentChange{{Name: "flag", From: new(true), To: false, Source: "override"}}, "")
	first := s.HostExperimentsStatus()
	*first.LastChanges[0].From = false
	first.LastChanges[0].Name = "edited"
	second := s.HostExperimentsStatus()
	if second.LastChanges[0].Name != "flag" || !*second.LastChanges[0].From {
		t.Fatal("a caller modified the tracker's change history")
	}
}

func TestExperimentChangesAreDistinctAndKeepSnakeCase(t *testing.T) {
	body := []byte(`{"response":{"flags":[{"name":"legacy","bool_value":false},{"name":"legacy","bool_value":false},{"name":"use-aicode-mendel","bool_value":true}]}}`)
	patched, upstream, changes, err := patchExperimentsResponseBody(body, map[string]bool{"legacy": true, "new": false})
	if err != nil || upstream != 3 || len(changes) != 3 || strings.Contains(string(patched), "boolValue") {
		t.Fatalf("unexpected patch: %s, %+v, %v", patched, changes, err)
	}
	logged := describeExperimentChanges(changes)
	for _, expected := range []string{"override:legacy=false->true", "routing:use-aicode-mendel=true->false", "override:new=added->false"} {
		if strings.Count(logged, expected) != 1 {
			t.Errorf("missing %q in %s", expected, logged)
		}
	}
}

func TestPatchExperimentsAppliedCountSemantics(t *testing.T) {
	t.Run("matching override does not change bytes or count", func(t *testing.T) {
		body := []byte(`{"flags": [ {"name":"user", "bool_value":false}, {"name":"use-aicode-mendel","bool_value":false} ]}`)
		patched, _, changes, err := patchExperimentsResponseBody(body, map[string]bool{"user": false})
		applied := len(changes)
		if err != nil || applied != 0 || string(patched) != string(body) {
			t.Fatalf("unchanged flags counted or reencoded: %s, %d, %v", patched, applied, err)
		}
	})
	t.Run("conflicting aliases agree after routing protection", func(t *testing.T) {
		body := []byte(`{"flags":[{"name":"use-aicode-mendel","boolValue":true,"bool_value":false}]}`)
		patched, _, changes, err := patchExperimentsResponseBody(body, nil)
		applied := len(changes)
		if err != nil || applied != 1 || strings.Contains(string(patched), "true") {
			t.Fatalf("conflicting route: %s %v", patched, err)
		}
	})
	t.Run("no overrides and already false routing flags", func(t *testing.T) {
		body := []byte(`{"flags":[{"name":"use-aicode-mendel","boolValue":false}]}`)
		_, upstream, changes, err := patchExperimentsResponseBody(body, nil)
		applied := len(changes)
		if err != nil || upstream != 1 || applied != 0 {
			t.Fatalf("got upstream=%d applied=%d err=%v", upstream, applied, err)
		}
	})

	t.Run("override with already false mendel does not overcount", func(t *testing.T) {
		body := []byte(`{"flags":[{"name":"enable-battle-mode","boolValue":false},{"name":"use-aicode-mendel","boolValue":false}]}`)
		_, upstream, changes, err := patchExperimentsResponseBody(body, map[string]bool{"enable-battle-mode": true})
		applied := len(changes)
		if err != nil || upstream != 2 || applied != 1 {
			t.Fatalf("got upstream=%d applied=%d err=%v", upstream, applied, err)
		}
	})

	t.Run("override with missing mendel counts appended protection flag", func(t *testing.T) {
		body := []byte(`{"flags":[{"name":"enable-battle-mode","boolValue":false}]}`)
		patched, upstream, changes, err := patchExperimentsResponseBody(body, map[string]bool{"enable-battle-mode": true})
		applied := len(changes)
		if err != nil || upstream != 1 || applied != 2 || !strings.Contains(string(patched), `"use-aicode-mendel"`) {
			t.Fatalf("got upstream=%d applied=%d err=%v body=%s", upstream, applied, err, patched)
		}
	})
}
