package quota

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// 配额抓取必须真实走账号专属代理（消除 AccountProxyConfig 的伪支持）。
//
// 1:1 对齐 Kotlin：`QuotaFetchService` 经 `AccountHttpClientRegistry.getApiClient(account)` 发信。
func TestFetcherHonorsAccountProxyConfig(t *testing.T) {
	var proxyHits int
	var mu sync.Mutex
	fakeProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		proxyHits++
		mu.Unlock()
		http.Error(w, "tunnel unsupported", http.StatusNotImplemented)
	}))
	defer fakeProxy.Close()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	host, portStr, _ := strings.Cut(strings.TrimPrefix(fakeProxy.URL, "http://"), ":")
	var port int
	_, _ = fmt.Sscanf(portStr, "%d", &port)

	registry := network.NewRegistry()
	defer registry.CloseAll()
	fetcher := NewFetcher(nil, registry)

	account := model.AccountInfo{
		ID: "acc-proxy",
		ProxyConfig: &model.AccountProxyConfig{
			Enabled:  true,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     host,
			Port:     port,
		},
		// 必须提供有效 Access Token，否则三阶段抓取会在发信前直接返回
		Tokens: model.OAuthTokens{AccessToken: "test-access-token"},
	}

	// 假代理拒绝隧道，请求必然失败；此处只断言流量确实经过了账号专属代理
	_, _ = fetcher.FetchAccountQuota(account)

	mu.Lock()
	hits := proxyHits
	mu.Unlock()
	// 上游为 https，Go 会以 CONNECT 隧道方式经代理发信
	if hits == 0 {
		t.Fatal("配额拉取未使用账号专属代理：AccountProxyConfig 仍是伪支持")
	}
	if registry.ActiveScopedTransportCount() != 1 {
		t.Fatalf("应创建 1 个账号专属 Transport，实际 %d", registry.ActiveScopedTransportCount())
	}
}

// 未配置专属代理的账号不得产生专有连接池。
//
// 直接校验客户端选路：避免真实 DNS/连接耗时把测试拖长。
func TestFetcherWithoutProxyCreatesNoScopedTransport(t *testing.T) {
	registry := network.NewRegistry()
	defer registry.CloseAll()
	fetcher := NewFetcher(nil, registry)

	direct := model.AccountInfo{ID: "acc-direct"}
	if fetcher.clientFor(&direct) != registry.GlobalAPIClient() {
		t.Fatal("无代理账号应复用全局 apiClient 单例")
	}

	// 失效配置同样不得创建专有 Transport
	invalid := model.AccountInfo{ID: "acc-invalid", ProxyConfig: &model.AccountProxyConfig{
		Enabled: false, Host: "127.0.0.1", Port: 8080,
	}}
	if fetcher.clientFor(&invalid) != registry.GlobalAPIClient() {
		t.Fatal("失效代理配置应复用全局 apiClient 单例")
	}

	if got := registry.ActiveScopedTransportCount(); got != 0 {
		t.Fatalf("无代理账号不应创建专有 Transport，实际 %d", got)
	}
}

// nil 注册表时必须安全回退默认客户端（兼容未注入注册表的调用方）。
func TestFetcherWithNilRegistryFallsBack(t *testing.T) {
	fetcher := NewFetcher(nil, nil)
	if got := fetcher.clientFor(&model.AccountInfo{ID: "x"}); got == nil {
		t.Fatal("nil 注册表应回退默认客户端")
	}
	if got := fetcher.clientFor(nil); got == nil {
		t.Fatal("nil 账号应回退默认客户端")
	}
}
