package network

import (
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type networkTestTransport func(*http.Request) (*http.Response, error)

func (f networkTestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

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
	globalA := &model.AccountInfo{ID: "g1"}
	globalB := &model.AccountInfo{ID: "g2"}

	clientA := registry.GetAPIClient(sharedA)
	clientB := registry.GetAPIClient(sharedB)
	clientC := registry.GetAPIClient(isolated)
	clientG1 := registry.GetAPIClient(globalA)
	clientG2 := registry.GetAPIClient(globalB)
	if clientA == clientB || clientA.Transport == clientB.Transport {
		t.Fatal("different accounts with the same proxy configuration must use physically isolated transports")
	}
	if clientA == clientC || clientA.Transport == clientC.Transport {
		t.Fatal("accounts with different proxy configurations must not share a client or transport")
	}
	if clientG1 == clientG2 || clientG1.Transport == clientG2.Transport {
		t.Fatal("different accounts using global proxy must not share TCP/TLS/HTTP2 transport")
	}
	if clientG1.Transport == registry.GlobalTransport() {
		t.Fatal("account global transport must be physically isolated from shared global transport")
	}
	// 同账号的 API 与 Gateway 客户端复用自己账号的连接池
	if gwA := registry.GetGatewayClient(sharedA); gwA.Transport != clientA.Transport {
		t.Fatal("same account API and gateway clients should reuse their own isolated transport")
	}
	if got := registry.ActiveScopedTransportCount(); got != 5 {
		t.Fatalf("scoped transport count = %d, want 5", got)
	}
}

func TestAccountProxyAuthenticationIsolation(t *testing.T) {
	authHeaders := make(chan string, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeaders <- r.Header.Get("Proxy-Authorization")
		_, _ = io.WriteString(w, "ok")
	}))
	defer proxy.Close()
	address := proxy.Listener.Addr().(*net.TCPAddr)
	text := func(value string) *string { return &value }
	basic := func(user, password string) string {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
	}
	tests := []struct {
		name     string
		username *string
		password *string
		wantAuth string
	}{
		{name: "no credentials"},
		{name: "password without username", password: text("ignored")},
		{name: "alice nil password", username: text("alice"), wantAuth: basic("alice", "")},
		{name: "alice empty password", username: text("alice"), password: text(""), wantAuth: basic("alice", "")},
		{name: "alice space password", username: text("alice"), password: text(" "), wantAuth: basic("alice", " ")},
		{name: "alice secret", username: text("alice"), password: text("secret"), wantAuth: basic("alice", "secret")},
		{name: "bob nil password", username: text("bob"), wantAuth: basic("bob", "")},
	}

	for _, reverse := range []bool{false, true} {
		for _, gatewayFirst := range []bool{false, true} {
			name := "forward/api-first"
			if reverse {
				name = "reverse/api-first"
			}
			if gatewayFirst {
				name = strings.Replace(name, "api-first", "gateway-first", 1)
			}
			t.Run(name, func(t *testing.T) {
				registry := NewRegistry()
				defer registry.CloseAll()
				clients := make(map[string]*http.Client, len(tests))
				configs := make(map[string]model.AccountProxyConfig, len(tests))
				for i := range tests {
					index := i
					if reverse {
						index = len(tests) - 1 - i
					}
					tc := tests[index]
					cfg := model.AccountProxyConfig{
						Enabled: true, Protocol: model.OutboundProxyProtocolHTTP,
						Host: address.IP.String(), Port: address.Port, Username: tc.username, Password: tc.password,
					}
					account := &model.AccountInfo{ProxyConfig: &cfg}
					var apiClient, gatewayClient *http.Client
					if gatewayFirst {
						gatewayClient, apiClient = registry.GetGatewayClient(account), registry.GetAPIClient(account)
					} else {
						apiClient, gatewayClient = registry.GetAPIClient(account), registry.GetGatewayClient(account)
					}
					if apiClient.Transport != gatewayClient.Transport {
						t.Fatalf("%s: API and gateway must share a transport", tc.name)
					}
					clients[tc.name] = apiClient
					configs[tc.name] = cfg
					for _, client := range []*http.Client{apiClient, gatewayClient} {
						req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://destination.invalid/", nil)
						if err != nil {
							t.Fatal(err)
						}
						resp, err := client.Do(req)
						if err != nil {
							t.Fatal(err)
						}
						_, _ = io.Copy(io.Discard, resp.Body)
						resp.Body.Close()
						if got := <-authHeaders; got != tc.wantAuth {
							t.Fatalf("%s: proxy authentication mismatch", tc.name)
						}
					}
				}
				if clients["no credentials"] != clients["password without username"] || clients["alice nil password"] != clients["alice empty password"] {
					t.Fatal("equivalent effective proxy credentials should share clients")
				}
				if got := registry.ActiveScopedTransportCount(); got != 5 {
					t.Fatalf("distinct proxy transports = %d, want 5", got)
				}
				keep := []string{"no credentials", "alice space password", "alice secret", "bob nil password"}
				active := make([]model.AccountInfo, len(keep))
				for i, name := range keep {
					active[i].ProxyConfig = new(configs[name])
				}
				if removed := registry.PruneUnusedProxyClients(active); removed != 1 || registry.ActiveScopedTransportCount() != len(keep) {
					t.Fatalf("pruned %d transports, want only the unused alice credential", removed)
				}
				for i, name := range keep {
					if registry.GetAPIClient(&active[i]) != clients[name] {
						t.Fatalf("pruning evicted a retained client: %s", name)
					}
				}
			})
		}
	}
}

func TestCacheKeyDistinguishesProxyCredentialBoundaries(t *testing.T) {
	text := func(value string) *string { return &value }
	first := model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolSOCKS5, Host: "proxy.invalid", Port: 1080, Username: text("a:b"), Password: text("secret")}
	second := model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolSOCKS5, Host: "proxy.invalid", Port: 1080, Username: text("a"), Password: text("b:secret")}
	if CacheKey(first) == CacheKey(second) {
		t.Fatal("different SOCKS credentials must not share a cache key")
	}
	for _, order := range [][]model.AccountProxyConfig{{first, second}, {second, first}} {
		registry := NewRegistry()
		for _, cfg := range order {
			if strings.Contains(CacheKey(cfg), "secret") {
				t.Fatal("proxy credentials must not be included in cache keys as plaintext")
			}
			client := registry.GetGatewayClient(&model.AccountInfo{ProxyConfig: &cfg})
			proxyURL, err := client.Transport.(*http.Transport).Proxy(nil)
			if err != nil || proxyURL == nil || proxyURL.User == nil {
				t.Fatal("missing SOCKS proxy authentication")
			}
			password, _ := proxyURL.User.Password()
			if proxyURL.User.Username() != *cfg.Username || password != *cfg.Password {
				t.Fatal("SOCKS proxy reused different credentials")
			}
		}
		if registry.ActiveScopedTransportCount() != 2 {
			t.Fatal("different SOCKS credentials must use separate transports")
		}
		registry.CloseAll()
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

func TestTransportsEnableHTTP2PingHealthCheck(t *testing.T) {
	registry := NewRegistry()
	defer registry.CloseAll()

	globalTr, ok := registry.GlobalTransport().(*http.Transport)
	if !ok || globalTr.HTTP2 == nil {
		t.Fatalf("global transport missing HTTP2Config: %#v", registry.GlobalTransport())
	}
	if globalTr.HTTP2.SendPingTimeout != ScopedGatewayPingInterval || globalTr.HTTP2.PingTimeout != ScopedGatewayPingTimeout {
		t.Fatalf("global HTTP2Config = %+v, want SendPingTimeout=%v PingTimeout=%v",
			globalTr.HTTP2, ScopedGatewayPingInterval, ScopedGatewayPingTimeout)
	}

	scopedAcc := &model.AccountInfo{ID: "scoped", ProxyConfig: &model.AccountProxyConfig{
		Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "proxy.local", Port: 8080,
	}}
	gwClient := registry.GetGatewayClient(scopedAcc)
	scopedTr, ok := gwClient.Transport.(*http.Transport)
	if !ok || scopedTr.HTTP2 == nil {
		t.Fatalf("scoped transport missing HTTP2Config: %#v", gwClient.Transport)
	}
	if scopedTr.HTTP2.SendPingTimeout != ScopedGatewayPingInterval || scopedTr.HTTP2.PingTimeout != ScopedGatewayPingTimeout {
		t.Fatalf("scoped HTTP2Config = %+v, want SendPingTimeout=%v PingTimeout=%v",
			scopedTr.HTTP2, ScopedGatewayPingInterval, ScopedGatewayPingTimeout)
	}
}

func TestRegistryCloseIdleConnections(t *testing.T) {
	// 验证 nil 安全
	(*Registry)(nil).CloseIdleConnections()

	registry := NewRegistry()
	defer registry.CloseAll()

	scopedAcc := &model.AccountInfo{
		ID: "scoped-account",
		ProxyConfig: &model.AccountProxyConfig{
			Enabled:  true,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     "127.0.0.1",
			Port:     8080,
		},
	}

	client := registry.GetGatewayClient(scopedAcc)
	if client == nil {
		t.Fatal("expected non-nil gateway client")
	}

	if count := registry.ActiveScopedTransportCount(); count != 1 {
		t.Fatalf("expected 1 active scoped transport, got %d", count)
	}

	// 幂等调用 CloseIdleConnections，不应清空注册表或删除 Transport
	registry.CloseIdleConnections()
	registry.CloseIdleConnections()

	if count := registry.ActiveScopedTransportCount(); count != 1 {
		t.Fatalf("expected active scoped transport count to remain 1, got %d", count)
	}

	clientAfter := registry.GetGatewayClient(scopedAcc)
	if clientAfter != client {
		t.Fatal("expected GetGatewayClient to return the same client instance after closing idle connections")
	}
}

func TestPruneUnusedProxyClients(t *testing.T) {
	registry := NewRegistry()
	defer registry.CloseAll()

	sharedProxy := &model.AccountProxyConfig{
		Enabled:  true,
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     "127.0.0.1",
		Port:     18080,
	}
	staleProxy := &model.AccountProxyConfig{
		Enabled:  true,
		Protocol: model.OutboundProxyProtocolSOCKS5,
		Host:     "127.0.0.1",
		Port:     18081,
	}
	accA := model.AccountInfo{ID: "a", ProxyConfig: sharedProxy}
	accB := model.AccountInfo{ID: "b", ProxyConfig: sharedProxy}
	accC := model.AccountInfo{ID: "c", ProxyConfig: staleProxy}

	sharedClient := registry.GetAPIClient(&accA)
	clientB := registry.GetAPIClient(&accB)
	if clientB == sharedClient || clientB.Transport == sharedClient.Transport {
		t.Fatal("expected accA and accB to use isolated transports even with same proxy")
	}
	_ = registry.GetGatewayClient(&accC)

	if count := registry.ActiveScopedTransportCount(); count != 3 {
		t.Fatalf("ActiveScopedTransportCount = %d, want 3", count)
	}

	// 删除 accB 与 accC，仅保留 accA
	pruned := registry.PruneUnusedProxyClients([]model.AccountInfo{accA})
	if pruned != 2 {
		t.Fatalf("pruned = %d, want 2", pruned)
	}
	if count := registry.ActiveScopedTransportCount(); count != 1 {
		t.Fatalf("ActiveScopedTransportCount after prune = %d, want 1", count)
	}
	if registry.GetAPIClient(&accA) != sharedClient {
		t.Fatal("expected accA client to stay active while referenced")
	}
}

func TestProxyURLSupportsIPv6AndRawPasswordSpaces(t *testing.T) {
	user := " user1 "
	pass := " p@ss "
	for _, host := range []string{"::1", "[::1]"} {
		parsed := ProxyURL(model.AccountProxyConfig{
			Enabled:  true,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     host,
			Port:     7890,
			Username: &user,
			Password: &pass,
		})
		if parsed.Host != "[::1]:7890" {
			t.Fatalf("Host for %q = %q, want [::1]:7890", host, parsed.Host)
		}
		if parsed.User == nil || parsed.User.Username() != "user1" {
			t.Fatalf("Username = %v, want trimmed user1", parsed.User)
		}
		gotPass, hasPass := parsed.User.Password()
		if !hasPass || gotPass != " p@ss " {
			t.Fatalf("Password = (%q, %v), want raw spaces preserved", gotPass, hasPass)
		}
	}

	if IsValidProxyConfig(model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "http://127.0.0.1", Port: 7890}) {
		t.Fatal("host with scheme must be rejected by IsValidProxyConfig")
	}
	if IsValidProxyConfig(model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1/path", Port: 7890}) {
		t.Fatal("host with slash must be rejected by IsValidProxyConfig")
	}
}

func TestScopedAccountProxyBlocksSelfLoop(t *testing.T) {
	var upstreamHits int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	registry := NewRegistry()
	defer registry.CloseAll()
	registry.SetGatewayPortProvider(func() int { return 8321 })

	acc := &model.AccountInfo{
		ID: "self-loop-acc",
		ProxyConfig: &model.AccountProxyConfig{
			Enabled:  true,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     "127.0.0.1",
			Port:     8321,
		},
	}
	resp, err := registry.GetAPIClient(acc).Get(upstream.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatal("expected self-loop scoped proxy request to fail")
	}
	if !strings.Contains(err.Error(), "本地监听端口") {
		t.Fatalf("unexpected error = %v", err)
	}
	if upstreamHits != 0 {
		t.Fatalf("self-loop proxy must not fall back to direct, got %d upstream hits", upstreamHits)
	}
}
