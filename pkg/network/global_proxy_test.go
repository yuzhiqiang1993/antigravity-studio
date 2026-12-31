package network

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestGatewayClientConnectsToLocalBYOKWithoutProxy(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer gateway.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("local BYOK request reached the outbound proxy")
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()

	registry := NewRegistry()
	defer registry.CloseAll()
	registry.SetOutboundProxyProvider(func() model.OutboundProxyConfig {
		return model.OutboundProxyConfig{
			Mode: model.OutboundProxyModeManual, Protocol: model.OutboundProxyProtocolHTTP,
			Host: "127.0.0.1", Port: proxy.Listener.Addr().(*net.TCPAddr).Port, FallbackToDirect: false,
		}
	})
	resp, err := registry.GetGatewayClient(nil).Get(gateway.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local gateway returned %d", resp.StatusCode)
	}
}

func TestGlobalProxyBypassesOnlyLocalTargets(t *testing.T) {
	registry := NewRegistry()
	defer registry.CloseAll()
	endpoint := model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7890}
	registry.systemProxy.entries = []model.NetworkProxyEndpoint{endpoint}
	registry.systemProxy.checked = time.Now()
	for _, mode := range []string{model.OutboundProxyModeManual, model.OutboundProxyModeSystem, model.OutboundProxyModeAuto} {
		registry.SetOutboundProxyProvider(func() model.OutboundProxyConfig {
			return model.OutboundProxyConfig{Mode: mode, Host: endpoint.Host, Port: endpoint.Port, Protocol: endpoint.Protocol}
		})
		for _, tc := range []struct {
			host   string
			direct bool
		}{
			{"LOCALHOST", true}, {"127.0.0.2", true}, {"[::1]", true}, {"[::ffff:127.0.0.1]", true},
			{"0.0.0.0", true}, {"[::]", true},
			{"localhost.example", false}, {"127.0.0.1.example", false}, {"192.168.1.1", false},
		} {
			req := httptest.NewRequest(http.MethodGet, "http://"+tc.host+":11434/", nil)
			got, err := registry.globalProxyFunc()(req)
			if err != nil || (got == nil) != tc.direct {
				t.Errorf("%s %s: direct=%v, err=%v, want direct=%v", mode, tc.host, got == nil, err, tc.direct)
			}
		}
	}
}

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
		// 不要直接格式化 *url.URL：Go 1.27 的 fmt 对 nil Stringer 指针会卡死。
		t.Fatalf("direct mode proxy non-nil=%v, err = %v, want nil", got != nil, err)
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
		t.Fatalf("manual mode proxy non-nil=%v, err = %v, want a proxy URL", got != nil, err)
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
			Mode:             model.OutboundProxyModeManual,
			Protocol:         model.OutboundProxyProtocolHTTP,
			Host:             "127.0.0.1",
			Port:             8321,
			FallbackToDirect: true,
		}
	})
	registry.SetGatewayPortProvider(func() int { return 8321 })

	req, err := http.NewRequest(http.MethodGet, "https://daily-cloudcode-pa.googleapis.com", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if got, err := registry.globalProxyFunc()(req); err != nil || got != nil {
		// 不要直接格式化 *url.URL：Go 1.27 的 fmt 对 nil Stringer 指针会卡死。
		t.Fatalf("self proxy should be dropped, got non-nil=%v err=%v", got != nil, err)
	}
}

// 关闭直连回退后，无可用代理必须显式阻断，而不是静默直连。
func TestGlobalProxyFuncBlocksWhenStrictAndNoRoute(t *testing.T) {
	registry := NewRegistry()
	defer registry.CloseAll()

	registry.SetOutboundProxyProvider(func() model.OutboundProxyConfig {
		return model.OutboundProxyConfig{
			Mode:             model.OutboundProxyModeManual,
			Protocol:         model.OutboundProxyProtocolHTTP,
			Host:             "127.0.0.1",
			Port:             8321,
			FallbackToDirect: false,
		}
	})
	registry.SetGatewayPortProvider(func() int { return 8321 })

	req, err := http.NewRequest(http.MethodGet, "https://daily-cloudcode-pa.googleapis.com", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got, err := registry.globalProxyFunc()(req)
	if err == nil || got != nil {
		t.Fatalf("strict mode should block, got non-nil=%v err=%v", got != nil, err)
	}
	if !strings.Contains(err.Error(), "直连回退") {
		t.Fatalf("block reason should mention direct fallback, got %v", err)
	}
	local := httptest.NewRequest(http.MethodGet, "http://localhost:11434/v1/models", nil)
	if proxy, err := registry.globalProxyFunc()(local); err != nil || proxy != nil {
		t.Fatalf("unavailable external proxy blocked local gateway: proxy=%v err=%v", proxy != nil, err)
	}
}

// noProxyBypass 直接判定目标是否命中 NO_PROXY，并保持无法确认时的保守结论。
func TestNoProxyBypass(t *testing.T) {
	for _, tc := range []struct {
		name, target, noProxy string
		want                  bool
	}{
		{"exact host", "https://api.example.com", "example.com", true},
		{"subdomain", "https://api.example.com", ".example.com", true},
		{"unrelated host", "https://other.com", "example.com", false},
		{"wildcard", "https://other.com", "*", true},
		{"port mismatch", "https://example.com:8443", "example.com:443", false},
		{"port match", "https://example.com", "example.com:443", true},
		{"cidr", "https://10.1.2.3", "10.0.0.0/8", true},
		{"loopback always direct", "http://127.0.0.1:8321/health", "", true},
		{"unicode target stays on proxy", "https://Ｂücher.example", "bücher.example", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, tc.target, nil)
			if err != nil {
				t.Fatal(err)
			}
			environment := map[string]string{"HTTPS_PROXY": "http://proxy.invalid:8080"}
			if tc.noProxy != "" {
				environment["NO_PROXY"] = tc.noProxy
			}
			if got := noProxyBypass(req, environment); got != tc.want {
				t.Fatalf("bypass = %v, want %v", got, tc.want)
			}
		})
	}
}

// direct 模式必须真正忽略环境变量代理。
func TestGlobalProxyFuncDirectIgnoresEnvironmentProxy(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://env.local:7890")
	t.Setenv("HTTP_PROXY", "http://env.local:7890")
	t.Setenv("ALL_PROXY", "socks5://env.local:1080")

	registry := NewRegistry()
	defer registry.CloseAll()
	registry.SetOutboundProxyProvider(func() model.OutboundProxyConfig {
		return model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect}
	})

	req, err := http.NewRequest(http.MethodGet, "https://daily-cloudcode-pa.googleapis.com", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if got, err := registry.globalProxyFunc()(req); err != nil || got != nil {
		t.Fatalf("direct mode must ignore env proxies, got non-nil=%v err=%v", got != nil, err)
	}
}

func TestParseLinuxGSettingsProxies(t *testing.T) {
	manualOut := strings.Join([]string{
		"org.gnome.system.proxy mode 'manual'",
		"org.gnome.system.proxy.http host '127.0.0.1'",
		"org.gnome.system.proxy.http port 7890",
		"org.gnome.system.proxy.https host '127.0.0.1'",
		"org.gnome.system.proxy.https port 7890",
		"org.gnome.system.proxy.socks host '127.0.0.1'",
		"org.gnome.system.proxy.socks port 7891",
	}, "\n")
	got := parseLinuxGSettingsProxies(manualOut)
	if len(got) != 2 || got[0].Protocol != model.OutboundProxyProtocolHTTP || got[0].Port != 7890 ||
		got[1].Protocol != model.OutboundProxyProtocolSOCKS5 || got[1].Port != 7891 {
		t.Fatalf("unexpected manual gsettings proxies: %+v", got)
	}
	noneOut := "org.gnome.system.proxy mode 'none'\norg.gnome.system.proxy.http host '127.0.0.1'\norg.gnome.system.proxy.http port 7890\n"
	if got := parseLinuxGSettingsProxies(noneOut); len(got) != 0 {
		t.Fatalf("non-manual mode must return empty, got %+v", got)
	}
}

func TestResolveGlobalProxyAuthIsolationAndEnvUserinfo(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "https://daily-cloudcode-pa.googleapis.com", nil)
	if err != nil {
		t.Fatal(err)
	}

	// 1. system 模式下存在历史 manual Auth 时，绝不能把旧账密附带给系统代理。
	registry := NewRegistry()
	registry.systemProxy.entries = []model.NetworkProxyEndpoint{{Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7890}}
	registry.systemProxy.checked = time.Now()
	defer registry.CloseAll()
	cfg := model.OutboundProxyConfig{
		Mode: model.OutboundProxyModeSystem,
		Auth: &model.ProxyAuth{Username: "old-manual-user", Password: "old-manual-password"},
	}
	got := registry.resolveGlobalProxyURL(req, cfg, 8321)
	if got == nil || got.Host != "127.0.0.1:7890" {
		t.Fatalf("system proxy = %v, want 127.0.0.1:7890", got)
	}
	if got.User != nil {
		t.Fatalf("system mode leaked manual proxy credentials: %v", got.User)
	}

	// 2. auto 模式下保留环境变量自带的账密，且不覆盖为历史 manual Auth。
	t.Setenv("HTTPS_PROXY", "http://corp-user:corp-pass@env-proxy.invalid:8080")
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("ALL_PROXY", "")
	autoReg := NewRegistry()
	autoReg.systemProxy.entries = nil
	autoReg.systemProxy.checked = time.Now()
	defer autoReg.CloseAll()
	autoCfg := model.OutboundProxyConfig{
		Mode: model.OutboundProxyModeAuto,
		Auth: &model.ProxyAuth{Username: "old-manual-user", Password: "old-manual-password"},
	}
	envGot := autoReg.resolveGlobalProxyURL(req, autoCfg, 8321)
	if envGot == nil || envGot.Host != "env-proxy.invalid:8080" || envGot.User == nil {
		t.Fatalf("auto env proxy = %v, want env-proxy.invalid:8080 with env credentials", envGot)
	}
	if pass, ok := envGot.User.Password(); envGot.User.Username() != "corp-user" || !ok || pass != "corp-pass" {
		t.Fatalf("env proxy userinfo = %v, want corp-user:corp-pass", envGot.User)
	}
}
