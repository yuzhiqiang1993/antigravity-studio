package network

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func strp(s string) *string { return &s }

// 有效性判定必须与 Kotlin isValid() 完全一致。
func TestIsValidProxyConfig(t *testing.T) {
	cases := []struct {
		name string
		cfg  model.AccountProxyConfig
		want bool
	}{
		{"enabled http", model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080}, true},
		{"enabled socks5", model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolSOCKS5, Host: "127.0.0.1", Port: 1080}, true},
		{"disabled", model.AccountProxyConfig{Enabled: false, Host: "127.0.0.1", Port: 8080}, false},
		{"blank host", model.AccountProxyConfig{Enabled: true, Host: "   ", Port: 8080}, false},
		{"port zero", model.AccountProxyConfig{Enabled: true, Host: "127.0.0.1", Port: 0}, false},
		{"port too high", model.AccountProxyConfig{Enabled: true, Host: "127.0.0.1", Port: 65536}, false},
		{"port max ok", model.AccountProxyConfig{Enabled: true, Host: "127.0.0.1", Port: 65535}, true},
		{"port min ok", model.AccountProxyConfig{Enabled: true, Host: "127.0.0.1", Port: 1}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IsValidProxyConfig(c.cfg); got != c.want {
				t.Errorf("IsValidProxyConfig = %v, want %v", got, c.want)
			}
		})
	}
}

// 缓存键必须与 Kotlin cacheKey 完全一致（含鉴权摘要与小写主机）。
func TestCacheKey(t *testing.T) {
	sum := sha256.Sum256([]byte("user:pass"))
	authDigest := hex.EncodeToString(sum[:]) + "@"

	cases := []struct {
		name string
		cfg  model.AccountProxyConfig
		want string
	}{
		{
			"http no auth",
			model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080},
			"http://127.0.0.1:8080",
		},
		{
			"socks5 no auth",
			model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolSOCKS5, Host: "Proxy.Local", Port: 1080},
			"socks5://proxy.local:1080",
		},
		{
			"http with auth",
			model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080, Username: strp("user"), Password: strp("pass")},
			fmt.Sprintf("http://%s127.0.0.1:8080", authDigest),
		},
		{
			"auth with blank username ignored",
			model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080, Username: strp("  "), Password: strp("pass")},
			"http://127.0.0.1:8080",
		},
		{
			"auth with blank password ignored",
			model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080, Username: strp("user"), Password: strp("")},
			"http://127.0.0.1:8080",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CacheKey(c.cfg); got != c.want {
				t.Errorf("CacheKey = %q, want %q", got, c.want)
			}
		})
	}
}

// 相同代理配置必须命中同一 Transport（资源复用）。
func TestSameProxyConfigSharesTransport(t *testing.T) {
	r := NewRegistry()
	cfg := &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080}
	accA := &model.AccountInfo{ID: "a", ProxyConfig: cfg}
	accB := &model.AccountInfo{ID: "b", ProxyConfig: cfg}

	r.GetAPIClient(accA)
	r.GetAPIClient(accB)

	if got := r.ActiveScopedTransportCount(); got != 1 {
		t.Fatalf("相同配置应共享 1 个 Transport，实际 %d", got)
	}
}

// 不同代理配置必须各自独立（账号级隔离）。
func TestDifferentProxyConfigsIsolateTransports(t *testing.T) {
	r := NewRegistry()
	accA := &model.AccountInfo{ID: "a", ProxyConfig: &model.AccountProxyConfig{
		Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "10.0.0.1", Port: 8080,
	}}
	accB := &model.AccountInfo{ID: "b", ProxyConfig: &model.AccountProxyConfig{
		Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "10.0.0.2", Port: 8080,
	}}

	r.GetAPIClient(accA)
	r.GetAPIClient(accB)

	if got := r.ActiveScopedTransportCount(); got != 2 {
		t.Fatalf("不同配置应有 2 个 Transport，实际 %d", got)
	}
}

// 未配置专属代理必须回退全局单例，且不产生专有 Transport。
func TestNoProxyFallsBackToGlobalSingleton(t *testing.T) {
	r := NewRegistry()

	noCfg := &model.AccountInfo{ID: "a"}
	invalid := &model.AccountInfo{ID: "b", ProxyConfig: &model.AccountProxyConfig{Enabled: false, Host: "127.0.0.1", Port: 8080}}

	gotNoCfg := r.GetAPIClient(noCfg)
	gotInvalid := r.GetAPIClient(invalid)

	if gotNoCfg != r.apiClient || gotInvalid != r.apiClient {
		t.Error("未配置有效代理时应返回全局 apiClient 单例")
	}
	if got := r.ActiveScopedTransportCount(); got != 0 {
		t.Fatalf("不应创建专有 Transport，实际 %d", got)
	}
}

// 空账号必须安全回退全局单例。
func TestNilAccountFallsBackToGlobal(t *testing.T) {
	r := NewRegistry()
	if r.GetAPIClient(nil) != r.apiClient {
		t.Error("nil 账号应返回全局 apiClient")
	}
	if r.GetGatewayClient(nil) != r.gatewayClient {
		t.Error("nil 账号应返回全局 gatewayClient")
	}
}

// api 与 gateway 必须使用不同超时（短请求 vs 长流式）。
func TestAPIGatewayClientTimeoutsDiffer(t *testing.T) {
	r := NewRegistry()
	if r.apiClient.Timeout != APITimeout {
		t.Errorf("apiClient.Timeout = %v, want %v", r.apiClient.Timeout, APITimeout)
	}
	if r.gatewayClient.Timeout != GatewayTimeout {
		t.Errorf("gatewayClient.Timeout = %v, want %v", r.gatewayClient.Timeout, GatewayTimeout)
	}
	if APITimeout >= GatewayTimeout {
		t.Error("api 超时必须小于 gateway 超时")
	}
}

// api 与 gateway 在相同代理配置下应复用同一 Transport。
func TestAPIGatewayShareTransportForSameConfig(t *testing.T) {
	r := NewRegistry()
	cfg := &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolSOCKS5, Host: "127.0.0.1", Port: 1080}
	acc := &model.AccountInfo{ID: "a", ProxyConfig: cfg}

	r.GetAPIClient(acc)
	r.GetGatewayClient(acc)

	if got := r.ActiveScopedTransportCount(); got != 1 {
		t.Fatalf("api 与 gateway 应复用同一 Transport，实际 %d", got)
	}
}

// 专属 HTTP 代理必须真实生效：请求必须经由代理抵达上游。
func TestScopedProxyIsActuallyUsed(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("upstream-ok"))
	}))
	defer upstream.Close()

	// 用一个会记录请求的假代理验证流量确实经过它
	var proxyHits int
	var proxyMu sync.Mutex
	fakeProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyMu.Lock()
		proxyHits++
		proxyMu.Unlock()
		if r.Method == http.MethodConnect {
			// CONNECT 隧道：简单拒绝，避免依赖真实隧道实现
			http.Error(w, "tunnel unsupported", http.StatusNotImplemented)
			return
		}
	}))
	defer fakeProxy.Close()

	proxyHost := strings.TrimPrefix(fakeProxy.URL, "http://")
	host, portStr, _ := strings.Cut(proxyHost, ":")
	var port int
	_, _ = fmt.Sscanf(portStr, "%d", &port)

	r := NewRegistry()
	acc := &model.AccountInfo{ID: "a", ProxyConfig: &model.AccountProxyConfig{
		Enabled:  true,
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     host,
		Port:     port,
	}}

	client := r.GetAPIClient(acc)
	resp, err := client.Get(upstream.URL)
	if err == nil {
		resp.Body.Close()
	}

	proxyMu.Lock()
	hits := proxyHits
	proxyMu.Unlock()
	if hits == 0 {
		t.Fatal("专属代理未被使用：请求绕过了账号级代理配置")
	}
}

// 注销单个代理配置必须释放其 Transport。
func TestUnregisterProxyClient(t *testing.T) {
	r := NewRegistry()
	cfg := model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "10.0.0.1", Port: 8080}
	acc := &model.AccountInfo{ID: "a", ProxyConfig: &cfg}

	r.GetAPIClient(acc)
	if r.ActiveScopedTransportCount() != 1 {
		t.Fatal("应先存在 1 个 Transport")
	}

	r.UnregisterProxyClient(cfg)
	if got := r.ActiveScopedTransportCount(); got != 0 {
		t.Fatalf("注销后应为 0 个 Transport，实际 %d", got)
	}
}

// 批量清理必须只移除不再被引用的孤儿客户端。
func TestEvictUnusedClients(t *testing.T) {
	r := NewRegistry()
	cfgA := model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "10.0.0.1", Port: 8080}
	cfgB := model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "10.0.0.2", Port: 8080}

	r.GetAPIClient(&model.AccountInfo{ID: "a", ProxyConfig: &cfgA})
	r.GetAPIClient(&model.AccountInfo{ID: "b", ProxyConfig: &cfgB})
	if r.ActiveScopedTransportCount() != 2 {
		t.Fatal("应先存在 2 个 Transport")
	}

	// 仅 cfgA 仍被活跃账号引用
	r.EvictUnusedClients([]model.AccountProxyConfig{cfgA})
	if got := r.ActiveScopedTransportCount(); got != 1 {
		t.Fatalf("应仅保留 cfgA，实际 %d", got)
	}

	// cfgA 仍可命中缓存
	if r.GetAPIClient(&model.AccountInfo{ID: "a", ProxyConfig: &cfgA}) == nil {
		t.Fatal("保留的客户端应仍可复用")
	}
}

// CloseAll 必须清空全部专有资源。
func TestCloseAll(t *testing.T) {
	r := NewRegistry()
	r.GetAPIClient(&model.AccountInfo{ID: "a", ProxyConfig: &model.AccountProxyConfig{
		Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "10.0.0.1", Port: 8080,
	}})
	r.CloseAll()
	if got := r.ActiveScopedTransportCount(); got != 0 {
		t.Fatalf("CloseAll 后应为 0，实际 %d", got)
	}
}

// 并发获取必须安全且保持复用语义（注册表会被多路请求同时访问）。
func TestConcurrentAccessIsSafe(t *testing.T) {
	r := NewRegistry()
	cfg := &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "10.0.0.1", Port: 8080}
	acc := &model.AccountInfo{ID: "a", ProxyConfig: cfg}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.GetAPIClient(acc)
			r.GetGatewayClient(acc)
		}()
	}
	wg.Wait()

	if got := r.ActiveScopedTransportCount(); got != 1 {
		t.Fatalf("并发下应仍只有 1 个 Transport，实际 %d", got)
	}
}

// 代理 URL 组装必须按协议输出正确 scheme 与鉴权。
func TestProxyURL(t *testing.T) {
	cases := []struct {
		name     string
		cfg      model.AccountProxyConfig
		wantHost string
		wantUser bool
	}{
		{"http", model.AccountProxyConfig{Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080}, "127.0.0.1:8080", false},
		{"socks5", model.AccountProxyConfig{Protocol: model.OutboundProxyProtocolSOCKS5, Host: "127.0.0.1", Port: 1080}, "127.0.0.1:1080", false},
		{"http auth", model.AccountProxyConfig{Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080, Username: strp("u"), Password: strp("p")}, "127.0.0.1:8080", true},
		{"bracketed host", model.AccountProxyConfig{Protocol: model.OutboundProxyProtocolHTTP, Host: "[::1]", Port: 8080}, "::1:8080", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := ProxyURL(c.cfg)
			if u.Host != c.wantHost {
				t.Errorf("Host = %q, want %q", u.Host, c.wantHost)
			}
			if c.wantUser && u.User == nil {
				t.Error("应包含 Basic 鉴权信息")
			}
			if !c.wantUser && u.User != nil {
				t.Errorf("不应包含鉴权信息，实际 %v", u.User)
			}
		})
	}
}
