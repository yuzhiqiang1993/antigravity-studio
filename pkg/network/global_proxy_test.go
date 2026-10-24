package network

import (
	"net/http"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 全局出站代理必须在每次请求时按最新配置选路：设置页保存后无需重建客户端。
func TestGlobalProxyFuncFollowsConfig(t *testing.T) {
	registry := NewRegistry()
	defer registry.CloseAll()

	current := model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect}
	registry.SetOutboundProxyProvider(func() model.OutboundProxyConfig { return current })

	req, err := http.NewRequest(http.MethodGet, "https://daily-cloudcode-pa.googleapis.com", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	proxyFunc := registry.globalProxyFunc()

	if got, err := proxyFunc(req); err != nil || got != nil {
		t.Fatalf("direct mode proxy = %v, err = %v, want nil", got, err)
	}

	current = model.OutboundProxyConfig{
		Mode:     model.OutboundProxyModeManual,
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     "manual.local",
		Port:     8081,
		Auth:     &model.ProxyAuth{Username: "user", Password: "secret"},
	}
	got, err := proxyFunc(req)
	if err != nil || got == nil {
		t.Fatalf("manual mode proxy = %v, err = %v, want a proxy URL", got, err)
	}
	if got.Host != "manual.local:8081" || got.Scheme != "http" {
		t.Fatalf("manual proxy = %s, want http://manual.local:8081", got)
	}
	if user := got.User.Username(); user != "user" {
		t.Fatalf("proxy username = %q, want user", user)
	}
	if password, _ := got.User.Password(); password != "secret" {
		t.Fatalf("proxy password = %q, want secret", password)
	}
}

// 指向 Studio 自身的代理必须被剔除，避免请求打回本地网关形成环路。
func TestGlobalProxyFuncRejectsSelfProxy(t *testing.T) {
	registry := NewRegistry()
	defer registry.CloseAll()

	registry.SetOutboundProxyProvider(func() model.OutboundProxyConfig {
		return model.OutboundProxyConfig{
			Mode:     model.OutboundProxyModeManual,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     "127.0.0.1",
			Port:     8321,
		}
	})
	registry.SetGatewayPortProvider(func() int { return 8321 })

	req, err := http.NewRequest(http.MethodGet, "https://daily-cloudcode-pa.googleapis.com", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if got, err := registry.globalProxyFunc()(req); err != nil || got != nil {
		t.Fatalf("self proxy should be dropped, got %v err %v", got, err)
	}
}
