package network

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestNodeCheckDirectAllowed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cfg    model.OutboundProxyConfig
		env    map[string]string
		system []model.NetworkProxyEndpoint
		want   bool
	}{
		{name: "foreign environment without proxy", cfg: model.OutboundProxyConfig{Mode: "auto"}, want: true},
		{name: "default empty config", want: true},
		{name: "explicit direct", cfg: model.OutboundProxyConfig{Mode: "direct"}, env: map[string]string{"HTTPS_PROXY": "http://127.0.0.1:9"}, system: []model.NetworkProxyEndpoint{{Host: "127.0.0.1", Port: 7890}}, want: true},
		{name: "manual unavailable", cfg: model.OutboundProxyConfig{Mode: "manual", Host: "127.0.0.1", Port: 9}},
		{name: "manual fallback allowed", cfg: model.OutboundProxyConfig{Mode: "manual", FallbackToDirect: true}},
		{name: "system missing", cfg: model.OutboundProxyConfig{Mode: "system"}},
		{name: "system fallback allowed", cfg: model.OutboundProxyConfig{Mode: "system", FallbackToDirect: true}},
		{name: "auto system proxy unavailable", cfg: model.OutboundProxyConfig{Mode: "auto"}, system: []model.NetworkProxyEndpoint{{Host: "127.0.0.1", Port: 9}}},
		{name: "auto env proxy unavailable", cfg: model.OutboundProxyConfig{Mode: "auto"}, env: map[string]string{"https_proxy": "http://127.0.0.1:9"}},
		{name: "auto all proxy", cfg: model.OutboundProxyConfig{Mode: "auto"}, env: map[string]string{"ALL_PROXY": "socks5://127.0.0.1:1080"}},
		{name: "auto no proxy exemptions", cfg: model.OutboundProxyConfig{Mode: "auto"}, env: map[string]string{"HTTPS_PROXY": "http://127.0.0.1:9", "NO_PROXY": "*"}},
		{name: "auto invalid env proxy", cfg: model.OutboundProxyConfig{Mode: "auto"}, env: map[string]string{"HTTPS_PROXY": "http://%invalid"}},
		{name: "fresh install with unused manual defaults", cfg: model.OutboundProxyConfig{Mode: "auto", Protocol: "http", Host: "127.0.0.1", Port: 7890, FallbackToDirect: true}, want: true},
		{name: "inactive manual fields ignored", cfg: model.OutboundProxyConfig{Mode: "auto", Host: "previous.proxy", Port: 3128}, want: true},
		{name: "unknown mode", cfg: model.OutboundProxyConfig{Mode: "unknown"}},
		{name: "Studio self system endpoint is excluded", cfg: model.OutboundProxyConfig{Mode: "auto"}, system: []model.NetworkProxyEndpoint{{Host: "127.0.0.1", Port: 8321}}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := func() []model.NetworkProxyEndpoint { return tc.system }
			if got := nodeCheckDirectAllowed(tc.cfg, tc.env, 8321, provider); got != tc.want {
				t.Fatalf("direct allowed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNodeCheckExplicitRouteDoesNotInspectNativeSettings(t *testing.T) {
	for _, mode := range []string{"direct", "manual", "system"} {
		provider := func() []model.NetworkProxyEndpoint {
			t.Fatal("native system probe should not run for explicit mode")
			return nil
		}
		if got := nodeCheckDirectAllowed(model.OutboundProxyConfig{Mode: mode}, nil, 8321, provider); got != (mode == "direct") {
			t.Fatalf("incorrect explicit route decision for %s", mode)
		}
	}
}
