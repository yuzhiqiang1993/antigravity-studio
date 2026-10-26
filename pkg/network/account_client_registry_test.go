package network

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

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

func TestInvalidateGlobalPoolPreservesInFlightClients(t *testing.T) {
	for _, test := range []struct {
		name    string
		get     func(*Registry) *http.Client
		timeout time.Duration
	}{
		{"global API", (*Registry).GlobalAPIClient, APITimeout},
		{"account API fallback", func(r *Registry) *http.Client { return r.GetAPIClient(nil) }, APITimeout},
		{"gateway fallback", func(r *Registry) *http.Client { return r.GetGatewayClient(nil) }, GatewayTimeout},
	} {
		t.Run(test.name, func(t *testing.T) {
			release := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path == "/stream" {
					w.WriteHeader(http.StatusOK)
					w.(http.Flusher).Flush()
					select {
					case <-release:
					case <-req.Context().Done():
						return
					}
				}
				_, _ = io.WriteString(w, "complete")
			}))
			defer server.Close()

			registry := NewRegistry()
			registry.SetOutboundProxyProvider(func() model.OutboundProxyConfig {
				return model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect}
			})
			defer func() { registry.GlobalAPIClient().CloseIdleConnections() }()
			oldClient := test.get(registry)
			oldTransport := oldClient.Transport
			defer oldClient.CloseIdleConnections()

			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/stream", nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := oldClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()

			done := make(chan struct{})
			go func() {
				defer close(done)
				for range 50 {
					registry.InvalidateGlobalPool()
				}
			}()
			defer func() { <-done }()
			for range 50 {
				// 同时覆盖缓存旧客户端及重新获取客户端的调用方。
				for _, client := range []*http.Client{oldClient, test.get(registry)} {
					req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
					if err != nil {
						t.Fatal(err)
					}
					resp, err := client.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					_, err = io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			<-done

			newClient := test.get(registry)
			if newClient == oldClient || newClient.Transport == oldTransport {
				t.Fatal("invalidation must replace both client and transport")
			}
			if oldClient.Transport != oldTransport || oldClient.Timeout != test.timeout || newClient.Timeout != test.timeout {
				t.Fatal("invalidation mutated the old client or changed the timeout")
			}
			if registry.GlobalAPIClient().Transport != registry.GetGatewayClient(nil).Transport {
				t.Fatal("global API and gateway clients must share the replacement transport")
			}
			close(release)
			body, err := io.ReadAll(response.Body)
			if err != nil || string(body) != "complete" {
				t.Fatalf("in-flight response = %q, err = %v", body, err)
			}
		})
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
