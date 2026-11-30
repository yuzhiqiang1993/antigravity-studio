package network

import (
	"net/http"
	"strings"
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
