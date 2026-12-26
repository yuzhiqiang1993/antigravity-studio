package proxy_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestBYOKPredictionActivity(t *testing.T) {
	cfg, _, activities, server := newSandboxServer(t)
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.GetActiveRequestsCount() != 0 || len(server.GetInFlightRegistry().GetActiveSessions()) != 0 {
			t.Error("预测进入了在途会话")
		}
		if r.Header.Get(model.HeaderStudioRequestPurpose) != "" || r.Header.Get(model.HeaderSessionID) != "" {
			t.Error("预测用途或会话 ID 透传到了上游")
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Unsupported parameter: 'temperature' is not supported for this model. private-error"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"model":"provider-model","choices":[{"message":{"role":"assistant","content":"private-output"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`)
	}))
	defer upstream.Close()
	configureProvider(t, cfg, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	if err := cfg.Update(func(c *model.AppConfig) error {
		c.DeveloperMode = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	server.SetPricingCatalog(store.NewPricingCatalogFromJSON([]byte(`{"provider-model":{"input":1,"output":2}}`)))
	endpoint := proxyURL(startProxy(t, server), "/v1/chat/completions")
	for i, code := range []int{400, 200} {
		resp, _ := requestJSON(t, http.MethodPost, endpoint,
			`{"model":"studio-custom-model","temperature":0.3,"messages":[{"role":"user","content":"private-input"}]}`,
			map[string]string{model.HeaderStudioRequestPurpose: "prompt_prediction", model.HeaderStudioOperationID: "op", model.HeaderSessionID: "conversation"})
		if resp.StatusCode != code || calls.Load() != int32(i+1) {
			t.Fatalf("预测请求不得自动重试，HTTP %d，累计 %d 次", resp.StatusCode, calls.Load())
		}
		row := waitActivity(t, activities, func(l model.ActivityLog) bool { return l.StatusCode == code })
		if row.CompressionState == nil || *row.CompressionState != "prompt_prediction" ||
			row.SessionID == nil || *row.SessionID != "conversation" || row.IsSubagent || row.HasPayload || row.RetryCount != 0 {
			t.Fatalf("预测活动归属错误：%+v", row)
		}
		var meta jsonwire.Object
		if row.ExtraMetadataJSON == nil || json.Unmarshal([]byte(*row.ExtraMetadataJSON), &meta) != nil ||
			meta.Text("purpose_subtype") != "prompt_prediction" || meta.Text("prompt_prediction_operation_id") != "op" {
			t.Fatalf("缺少预测用途或操作 ID：%v", meta)
		}
		serialized, _ := json.Marshal(row)
		if payload, err := activities.GetPayload(row.ID); err != nil || payload != nil || strings.Contains(string(serialized), "private-") {
			t.Fatal("预测原文或上游错误泄露到活动记录")
		}
		if code == 200 && (row.TotalTokens == nil || *row.TotalTokens != 8 || string(meta["pricing_matched"]) != "true" || len(meta["cost_usd"]) == 0) {
			t.Fatalf("预测计费丢失：%v", meta)
		}
	}
}
