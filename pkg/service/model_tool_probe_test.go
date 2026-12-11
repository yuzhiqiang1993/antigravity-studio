package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestModelConnectionChecksToolsOnlyWhenRequested(t *testing.T) {
	requests := make(chan string, 3)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		select {
		case requests <- string(body):
		default:
			t.Error("unexpected upstream request")
		}
		// 可以生成正文，但没有按请求调用工具。
		if strings.Contains(string(body), `"stream":true`) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"OK"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()
	cfgStore, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.Providers = []model.Provider{{ID: "fixture", Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: upstream.URL + "/v1", Enabled: true}}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{{BindingID: "binding", ProviderConfigID: "fixture", ProviderModelID: "probe-model", Enabled: true}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	registry := network.NewRegistry()
	t.Cleanup(registry.Close)
	svc := &StudioService{configStore: cfgStore, clientRegistry: registry}
	ordinary, err := svc.TestModelConnection(model.TestModelRequest{BindingID: "binding"})
	if err != nil || ordinary == nil || ordinary.Status != "success" {
		t.Fatalf("connection test = %+v, %v", ordinary, err)
	}
	tools, err := svc.TestModelConnection(model.TestModelRequest{BindingID: "binding", CheckTools: true})
	if err != nil || tools == nil || tools.Status != "error" || tools.BindingID != "binding" || !strings.Contains(tools.Error, "第 1 轮") {
		t.Fatalf("tool test = %+v, %v", tools, err)
	}
	streaming, err := svc.TestModelConnection(model.ModelTestRequest{BindingID: "binding", CheckTools: true, ToolProbeStream: true})
	if err != nil || streaming == nil || streaming.Status != "error" || streaming.BindingID != "binding" || !strings.Contains(streaming.Error, "第 1 轮") {
		t.Fatalf("streaming tool test = %+v, %v", streaming, err)
	}
	unknown, err := svc.TestModelConnection(model.TestModelRequest{ModelID: "probe-model", CheckTools: true})
	if err != nil || unknown == nil || unknown.Status != "error" {
		t.Fatalf("tool probe without saved binding = %+v, %v", unknown, err)
	}
	if len(requests) != 3 {
		t.Fatalf("upstream received %d requests", len(requests))
	}
	first, second, third := <-requests, <-requests, <-requests
	if strings.Contains(first, `"tools"`) || !strings.Contains(second, `"tool_choice":"required"`) || strings.Contains(second, `"stream":true`) ||
		!strings.Contains(third, `"tool_choice":"required"`) || !strings.Contains(third, `"stream":true`) {
		t.Fatalf("ordinary=%s, non-streaming tool probe=%s, streaming tool probe=%s", first, second, third)
	}
}

func TestToolProbeTimeoutBudget(t *testing.T) {
	cases := []struct {
		timeoutMs int64
		want      time.Duration
	}{
		{0, 45 * time.Second},
		{5000, 45 * time.Second},
		{15000, 45 * time.Second},
		{20000, 45 * time.Second},
		{25000, 55 * time.Second},
		{30000, 65 * time.Second},
		{120000, 65 * time.Second},
	}
	for _, tc := range cases {
		if got := toolProbeTimeout(model.Provider{RequestTimeoutMs: tc.timeoutMs}); got != tc.want {
			t.Errorf("toolProbeTimeout(%dms) = %v, want %v", tc.timeoutMs, got, tc.want)
		}
	}
}
