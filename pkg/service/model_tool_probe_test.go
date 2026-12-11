package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestModelConnectionChecksToolsOnlyWhenRequested(t *testing.T) {
	requests := make(chan string, 2)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		select {
		case requests <- string(body):
		default:
			t.Error("unexpected upstream request")
		}
		// 连接有效，但没有按请求调用工具。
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
	unknown, err := svc.TestModelConnection(model.TestModelRequest{ModelID: "probe-model", CheckTools: true})
	if err != nil || unknown == nil || unknown.Status != "error" {
		t.Fatalf("tool probe without saved binding = %+v, %v", unknown, err)
	}
	if len(requests) != 2 {
		t.Fatalf("upstream received %d requests", len(requests))
	}
	first, second := <-requests, <-requests
	if strings.Contains(first, `"tools"`) || !strings.Contains(second, `"tool_choice":"required"`) {
		t.Fatalf("ordinary request=%s, tool probe=%s", first, second)
	}
}
