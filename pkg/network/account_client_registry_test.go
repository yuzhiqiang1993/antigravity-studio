package network

import (
	"reflect"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestAccountClientsAreIsolatedByProxyConfig(t *testing.T) {
	registry := NewRegistry()
	defer registry.CloseAll()

	sharedA := &model.AccountInfo{ID: "a", ProxyConfig: &model.AccountProxyConfig{
		Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "proxy-a.local", Port: 8080,
	}}
	sharedB := &model.AccountInfo{ID: "b", ProxyConfig: &model.AccountProxyConfig{
		Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "proxy-a.local", Port: 8080,
	}}
	isolated := &model.AccountInfo{ID: "c", ProxyConfig: &model.AccountProxyConfig{
		Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "proxy-b.local", Port: 8080,
	}}

	clientA := registry.GetAPIClient(sharedA)
	clientB := registry.GetAPIClient(sharedB)
	clientC := registry.GetAPIClient(isolated)
	if clientA != clientB {
		t.Fatal("accounts with the same proxy configuration should share a client")
	}
	if clientA == clientC || clientA.Transport == clientC.Transport {
		t.Fatal("accounts with different proxy configurations must not share a client or transport")
	}
	if got := registry.ActiveScopedTransportCount(); got != 2 {
		t.Fatalf("scoped transport count = %d, want 2", got)
	}
}

func TestOutboundProxyPolicy(t *testing.T) {
	systemProxy := model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: "system.local", Port: 8080}
	environmentProxy := model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: "environment.local", Port: 7890}
	selfProxy := model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8321}

	tests := []struct {
		name            string
		config          model.OutboundProxyConfig
		system          []model.NetworkProxyEndpoint
		environment     map[string]string
		actualProxyPort int
		wantEffective   []model.NetworkProxyEndpoint
		wantDirect      bool
		wantEnvironment bool
	}{
		{
			name:   "direct ignores discovered proxies",
			config: model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect},
			system: []model.NetworkProxyEndpoint{systemProxy}, environment: map[string]string{"HTTPS_PROXY": "http://environment.local:7890"},
			wantEffective: []model.NetworkProxyEndpoint{}, wantDirect: true, wantEnvironment: true,
		},
		{
			name:   "system blocks direct fallback",
			config: model.OutboundProxyConfig{Mode: model.OutboundProxyModeSystem, FallbackToDirect: false},
			system: []model.NetworkProxyEndpoint{systemProxy}, environment: map[string]string{"HTTPS_PROXY": "http://environment.local:7890"},
			wantEffective: []model.NetworkProxyEndpoint{systemProxy}, wantEnvironment: true,
		},
		{
			name:   "manual uses only configured proxy and allows fallback",
			config: model.OutboundProxyConfig{Mode: model.OutboundProxyModeManual, Protocol: model.OutboundProxyProtocolSOCKS5, Host: "manual.local", Port: 1080, FallbackToDirect: true},
			system: []model.NetworkProxyEndpoint{systemProxy}, environment: map[string]string{"HTTPS_PROXY": "http://environment.local:7890"},
			wantEffective: []model.NetworkProxyEndpoint{{Protocol: model.OutboundProxyProtocolSOCKS5, Host: "manual.local", Port: 1080}}, wantDirect: true, wantEnvironment: true,
		},
		{
			name:   "auto combines discovered routes and direct fallback",
			config: model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto},
			system: []model.NetworkProxyEndpoint{systemProxy}, environment: map[string]string{"HTTPS_PROXY": "http://environment.local:7890"},
			wantEffective: []model.NetworkProxyEndpoint{systemProxy, environmentProxy}, wantDirect: true, wantEnvironment: true,
		},
		{
			name:   "auto excludes the studio self proxy",
			config: model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto},
			system: []model.NetworkProxyEndpoint{selfProxy}, environment: map[string]string{"HTTPS_PROXY": "http://127.0.0.1:8321"}, actualProxyPort: 8321,
			wantEffective: []model.NetworkProxyEndpoint{}, wantDirect: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := inspectOutboundProxy(test.config, test.environment, test.actualProxyPort, func() []model.NetworkProxyEndpoint {
				return test.system
			})
			if !reflect.DeepEqual(got.EffectiveProxies, test.wantEffective) || got.DirectEnabled != test.wantDirect {
				t.Fatalf("inspection = %+v, want effective=%+v direct=%v", got, test.wantEffective, test.wantDirect)
			}
			if (got.EnvironmentProxy != nil) != test.wantEnvironment {
				t.Fatalf("environment proxy = %+v, want present=%v", got.EnvironmentProxy, test.wantEnvironment)
			}
		})
	}
}
