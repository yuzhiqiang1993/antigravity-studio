package netops

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestGatewayPortAndLocalProxyBaseURL(t *testing.T) {
	if got := LocalProxyBaseURL(nil); got != "" {
		t.Fatalf("LocalProxyBaseURL(nil) = %q, want empty", got)
	}
	if got := GatewayPort(nil, nil); got != model.DefaultGoProxyPort {
		t.Fatalf("GatewayPort(nil, nil) = %d, want %d", got, model.DefaultGoProxyPort)
	}

	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	if err := cfg.Update(func(c *model.AppConfig) error {
		c.GoProxyPort = 18321
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := GatewayPort(nil, cfg); got != 18321 {
		t.Fatalf("GatewayPort(nil, cfg) = %d, want 18321", got)
	}
}

func TestAccountProbeAndProxyValidation(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := accStore.SaveAccounts([]model.AccountInfo{
		{ID: "acc-1", Status: model.AccountStatusActive, IsActive: true, Tokens: model.OAuthTokens{AccessToken: "tok-active"}},
		{ID: "acc-2", Status: model.AccountStatusStandby, Tokens: model.OAuthTokens{AccessToken: "tok-second"}},
	}); err != nil {
		t.Fatal(err)
	}
	tasks := &lifecycle.Group{}
	clients := network.NewRegistry()
	clients.SetOutboundProxyProvider(cfg.GetOutboundProxy)
	svc := &Service{
		Tasks:       tasks,
		Accounts:    accStore,
		Config:      cfg,
		Clients:     clients,
		GatewayPort: func() int { return 8321 },
		UserAgent:   func() string { return "Antigravity/test" },
	}

	if probe := svc.OutboundProbe(); probe.AccessToken != "tok-active" {
		t.Fatalf("OutboundProbe picked wrong token: %q", probe.AccessToken)
	}
	if probe := svc.accountProbe("acc-2"); probe.AccessToken != "tok-second" {
		t.Fatalf("accountProbe(acc-2) = %q, want tok-second", probe.AccessToken)
	}
	if probe := svc.accountProbe("unknown"); probe.AccessToken != "" {
		t.Fatalf("accountProbe(unknown) leaked token: %q", probe.AccessToken)
	}

	// 自环到网关端口的专属代理必须被拦截，不得发请求。
	res, err := svc.TestAccountProxy("acc-2", model.AccountProxyConfig{
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     "127.0.0.1",
		Port:     8321,
	})
	if err != nil {
		t.Fatalf("TestAccountProxy unexpected error: %v", err)
	}
	if res == nil || res.Success || res.Error == "" {
		t.Fatalf("self-loop proxy should be rejected: %+v", res)
	}
}

func TestRegionGuardClausesAndFilters(t *testing.T) {
	tasks := &lifecycle.Group{}
	svc := &Service{
		Tasks:       tasks,
		GatewayPort: func() int { return 8321 },
	}

	if _, err := svc.DetectGlobalEgressRegion(); err != network.ErrMissingOutboundClient {
		t.Fatalf("DetectGlobalEgressRegion(nil clients) err = %v, want ErrMissingOutboundClient", err)
	}
	if res := svc.GetAntigravityRegions(false); res.Error == "" {
		t.Fatal("GetAntigravityRegions(nil clients) should return error text")
	}

	// 未匹配 expected 或空输入返回空 map 而不触发任何网络调用。
	out, err := svc.DetectAccountProxyEgressRegions(nil)
	if err != nil || len(out) != 0 {
		t.Fatalf("DetectAccountProxyEgressRegions(nil) = (%v, %v), want empty", out, err)
	}

	// ExplainNetworkDiagnosis 在未配置代理 URL 时直接返回空串。
	svc.ProxyURL = func() string { return "" }
	if advice := svc.ExplainNetworkDiagnosis(model.NetworkDiagnosis{}); advice != "" {
		t.Fatalf("ExplainNetworkDiagnosis without proxyURL = %q, want empty", advice)
	}
}
