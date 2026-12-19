package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func TestOfficialPipelineRejectsDeletedBYOKSlotAndAllowsOfficialSlot(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	probe := catalog.NewProbe(network.NewRegistry())
	s.SetCatalogProbe(probe)

	const deletedSlot = "MODEL_PLACEHOLDER_M912"
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		// 删光全部自定义模型，仅保留历史槽位记录
		cfg.Providers = nil
		cfg.ProviderModelBindings = nil
		cfg.ModelRouteVariants = nil
		cfg.CustomRuntimeModelSlots = map[string]model.CustomRuntimeModelSlot{
			deletedSlot: {
				ProviderConfigID: "p-deleted",
				ProviderModelID:  "old-custom",
				Retired:          true,
				RetiredAt:        1700000000,
			},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var upstreamCalls atomic.Int32
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		upstreamCalls.Add(1)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"response":{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]}}]}}`)),
			Request:    r,
		}, nil
	})}

	// 1. 历史已删 BYOK 槽位（含上下文后缀）：直接返回 404，绝不触达官方上游
	for _, modelID := range []string{deletedSlot, deletedSlot + "[1m]"} {
		body := `{"model":"` + modelID + `","request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer primary-token")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "自定义模型已停用或删除") {
			t.Fatalf("model=%s: status=%d body=%q, want 404 deleted BYOK message", modelID, rec.Code, rec.Body.String())
		}
	}
	if upstreamCalls.Load() != 0 {
		t.Fatalf("deleted BYOK slot reached official upstream %d times", upstreamCalls.Load())
	}

	// 2. 若官方目录已正式占用同一槽位（在 officialIDs 中），则允许走官方链路
	if err := probe.SetRawCatalog(`{"models":{"official-m912":{"model":"`+deletedSlot+`","displayName":"Official M912"}}}`, nil); err != nil {
		t.Fatal(err)
	}
	family, reset := "gemini", time.Now().Add(time.Hour).Unix()
	if err := s.accountStore.SaveQuotaSnapshot("primary", model.AccountQuotaSnapshot{
		AccountID: "primary", FetchedAt: time.Now().UnixMilli(),
		Models: []model.ModelQuotaInfo{
			{ID: deletedSlot, Family: &family, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset},
			{ID: "gemini-5h", Family: &family, Window: model.QuotaWindowFiveHour, Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset},
		},
	}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"`+deletedSlot+`","request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`))
	req.Header.Set("Authorization", "Bearer primary-token")
	rec := httptest.NewRecorder()
	s.handleOfficialRequest(rec, req)
	if rec.Code != http.StatusOK || upstreamCalls.Load() != 1 {
		t.Fatalf("official-occupied slot got status=%d calls=%d body=%s", rec.Code, upstreamCalls.Load(), rec.Body.String())
	}
}

func TestOfficialPipelineInvalidatesBYOKResponsesReasoningCache(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"response":{"candidates":[{"content":{"role":"model","parts":[{"text":"official ok"}]}}]}}`)),
			Request:    r,
		}, nil
	})}

	const sid = "sess-switch-to-official"
	scope := [32]byte{1, 2, 3}
	gen := s.responsesReasoning.Begin(sid, scope, true)
	s.responsesReasoning.Store(sid, scope, []codec.ResponsesReasoningBundle{{
		CallID:        "call_1",
		ToolName:      "read_file",
		CanonicalArgs: `{"path":"a.go"}`,
		PrefixItems:   []jsonwire.Object{{"type": jsonwire.Scalar("reasoning"), "encrypted_content": jsonwire.Scalar("secret")}},
	}}, gen)

	// 切回官方模型生成请求，应使该会话残留的 BYOK Responses 推理缓存失效
	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"claude-sonnet-4","request":{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`))
	req.Header.Set("Authorization", "Bearer primary-token")
	req.Header.Set("X-Session-Id", sid)
	rec := httptest.NewRecorder()
	s.handleOfficialRequest(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("official request status=%d body=%s", rec.Code, rec.Body.String())
	}

	probeReq := &codec.NeutralRequest{
		Messages: []codec.NeutralMessage{{
			Role: codec.NeutralRoleAssistant,
			Contents: []codec.NeutralContent{{
				Kind:       codec.NeutralContentToolCall,
				ToolCallID: "call_1",
				ToolName:   "read_file",
				Arguments:  `{"path":"a.go"}`,
			}},
		}},
	}
	s.responsesReasoning.Attach(probeReq, sid, scope, gen)
	encoded, err := codec.LookupProtocolAdapter(model.ProtocolOpenAIResponses)
	if !err {
		t.Fatal("missing responses adapter")
	}
	raw, buildErr := encoded.BuildUpstreamBody(probeReq, nil, nil)
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	if strings.Contains(string(raw), "secret") {
		t.Fatalf("stale BYOK Responses reasoning cache survived switch to official model: %s", raw)
	}
}
