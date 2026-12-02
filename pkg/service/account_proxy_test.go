package service

import (
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func TestAccountProxyUsesTargetAccountTokenAndIsolatesHealth(t *testing.T) {
	t.Cleanup(network.ResetCloudCodeHostProfilesForTest)
	network.SetCloudCodeHostVersion("2.34.0")

	var upstreamHits atomic.Int32
	var mu sync.Mutex
	var authHeaders []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		mu.Lock()
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"currentTier":{"id":"standard-tier"}}`))
	}))
	defer upstream.Close()

	var proxyAuths []string
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		proxyAuths = append(proxyAuths, r.Header.Get("Proxy-Authorization"))
		mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		req, err := http.NewRequestWithContext(r.Context(), r.Method, upstream.URL+r.URL.Path, strings.NewReader(string(body)))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		req.Header = r.Header.Clone()
		req.Header.Del("Proxy-Authorization")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		for k, vs := range resp.Header {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxySrv.Close()

	svc, _ := newUpstreamHealthTestService(t, upstream.URL)
	targetAcc := model.AccountInfo{
		ID:       "acc-target-b",
		IsActive: false,
		Status:   model.AccountStatusStandby,
		Profile:  model.AccountProfile{Email: "target-b@example.com"},
		Tokens: model.OAuthTokens{
			AccessToken:     "target-b-token",
			ExpiryTimestamp: 4102444800,
		},
	}
	if err := svc.accountStore.SaveAccount(targetAcc); err != nil {
		t.Fatalf("SaveAccount target: %v", err)
	}

	proxyParsed, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}
	proxyPort, err := strconv.Atoi(proxyParsed.Port())
	if err != nil {
		t.Fatalf("parse proxy port: %v", err)
	}

	user := " user1 "
	pass := " p@ss "
	res, err := svc.TestAccountProxy(targetAcc.ID, model.AccountProxyConfig{
		Enabled:  false, // 即使前端传入未启用也应强制按启用探测
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     " " + proxyParsed.Hostname() + " ",
		Port:     proxyPort,
		Username: &user,
		Password: &pass,
	})
	if err != nil {
		t.Fatalf("TestAccountProxy error: %v", err)
	}
	if !res.Success || !res.SessionVerified || res.Direct {
		t.Fatalf("unexpected proxy test result: %+v", res)
	}

	mu.Lock()
	gotAuths := append([]string(nil), authHeaders...)
	gotProxyAuths := append([]string(nil), proxyAuths...)
	mu.Unlock()
	if len(gotAuths) != 1 || gotAuths[0] != "Bearer target-b-token" {
		t.Fatalf("upstream auth headers = %v, want [Bearer target-b-token]", gotAuths)
	}
	wantBasic := "Basic " + base64.StdEncoding.EncodeToString([]byte("user1: p@ss "))
	if len(gotProxyAuths) != 1 || gotProxyAuths[0] != wantBasic {
		t.Fatalf("Proxy-Authorization = %v, want [%s]", gotProxyAuths, wantBasic)
	}

	// 不可达代理必须失败且绝不回退直连，也不触发全局上游不健康告警
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	deadPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	beforeHits := upstreamHits.Load()
	deadRes, err := svc.TestAccountProxy(targetAcc.ID, model.AccountProxyConfig{
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     "127.0.0.1",
		Port:     deadPort,
	})
	if err != nil {
		t.Fatalf("dead TestAccountProxy error: %v", err)
	}
	if deadRes.Success || deadRes.FellBackToDirect {
		t.Fatalf("dead proxy must fail without direct fallback, got %+v", deadRes)
	}
	if upstreamHits.Load() != beforeHits {
		t.Fatalf("dead proxy must not hit upstream directly")
	}
	if got := svc.GetUpstreamHealth(); got.Status != model.UpstreamStatusHealthy {
		t.Fatalf("account proxy failure must not pollute global upstream health: %+v", got)
	}

	// 指向本地网关端口时应被拦截
	selfRes, err := svc.TestAccountProxy(targetAcc.ID, model.AccountProxyConfig{
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     "127.0.0.1",
		Port:     svc.gatewayPort(),
	})
	if err != nil {
		t.Fatalf("self TestAccountProxy error: %v", err)
	}
	if selfRes.Success || !strings.Contains(selfRes.Error, "本地监听端口") {
		t.Fatalf("expected self-loop rejection, got %+v", selfRes)
	}
}

func TestUpdateAccountProxyConfigValidationAndNormalization(t *testing.T) {
	svc, acc := newUpstreamHealthTestService(t, "http://127.0.0.1:1")

	if err := svc.UpdateAccountProxyConfig(acc.ID, &model.AccountProxyConfig{
		Enabled: true, Protocol: "ftp", Host: "127.0.0.1", Port: 7890,
	}); err == nil {
		t.Fatal("expected unsupported protocol error")
	}
	if err := svc.UpdateAccountProxyConfig(acc.ID, &model.AccountProxyConfig{
		Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "http://127.0.0.1", Port: 7890,
	}); err == nil {
		t.Fatal("expected scheme-prefixed host error")
	}
	if err := svc.UpdateAccountProxyConfig(acc.ID, &model.AccountProxyConfig{
		Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: svc.gatewayPort(),
	}); err == nil {
		t.Fatal("expected self-loop port error")
	}

	user := " alice "
	pass := " sec ret "
	if err := svc.UpdateAccountProxyConfig(acc.ID, &model.AccountProxyConfig{
		Enabled: true, Protocol: " SOCKS5 ", Host: " 127.0.0.1 ", Port: 7891, Username: &user, Password: &pass,
	}); err != nil {
		t.Fatalf("UpdateAccountProxyConfig valid failed: %v", err)
	}

	var saved *model.AccountProxyConfig
	for _, item := range svc.accountStore.GetAccounts() {
		if item.ID == acc.ID {
			saved = item.ProxyConfig
			break
		}
	}
	if saved == nil || !saved.Enabled || saved.Protocol != model.OutboundProxyProtocolSOCKS5 || saved.Host != "127.0.0.1" || saved.Port != 7891 {
		t.Fatalf("unexpected normalized saved config: %+v", saved)
	}
	if saved.Username == nil || *saved.Username != "alice" || saved.Password == nil || *saved.Password != " sec ret " {
		t.Fatalf("unexpected credentials normalization: user=%v pass=%v", saved.Username, saved.Password)
	}

	// 预热专有连接池后，切回 disabled/nil 应清除专有连接池并归一化为 nil
	_ = svc.clientRegistry.GetAPIClient(&model.AccountInfo{ID: acc.ID, ProxyConfig: saved})
	if count := svc.clientRegistry.ActiveScopedTransportCount(); count != 1 {
		t.Fatalf("ActiveScopedTransportCount = %d, want 1", count)
	}
	if err := svc.UpdateAccountProxyConfig(acc.ID, &model.AccountProxyConfig{Enabled: false}); err != nil {
		t.Fatalf("disable proxy failed: %v", err)
	}
	for _, item := range svc.accountStore.GetAccounts() {
		if item.ID == acc.ID && item.ProxyConfig != nil {
			t.Fatalf("expected disabled proxy to normalize to nil, got %+v", item.ProxyConfig)
		}
	}
	if count := svc.clientRegistry.ActiveScopedTransportCount(); count != 0 {
		t.Fatalf("expected scoped transport pruned after disabling proxy, got %d", count)
	}
}
