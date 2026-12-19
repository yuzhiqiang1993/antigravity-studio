package service

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// TestOutboundProxy 用一次真实的 Cloud Code 会话验证出站网络代理配置。
//
// 探测沿用网关相同的上游地址、UA 与主账号凭据：只有拿到 Google 的 2xx 会话响应才算通过，
// 单纯 TCP/TLS 握手不再视为成功。
func (s *StudioService) TestOutboundProxy(cfg model.OutboundProxyConfig) (*model.OutboundProxyTestResult, error) {
	s.clientRegistry.InvalidateSystemProxyCache()
	ctx, cancel := context.WithTimeout(s.operationContext(), 20*time.Second)
	defer cancel()
	res := s.clientRegistry.TestOutboundProxy(ctx, cfg, outboundProbe(s), s.gatewayPort())
	observeOutboundTestResult(s, cfg, res)
	return res, nil
}

// outboundProbe 构造真实会话探测上下文。
func outboundProbe(s *StudioService) network.OutboundProbe {
	probe := network.OutboundProbe{
		BaseURL:   network.CloudCodeEnvBaseURL(),
		UserAgent: resolveOfficialCloudCodeUserAgent(s),
	}
	if s.accountStore == nil {
		return probe
	}
	for _, account := range s.accountStore.GetAccounts() {
		if account.Status == model.AccountStatusActive || account.IsActive {
			probe.AccessToken = account.Tokens.AccessToken
			break
		}
	}
	return probe
}

// TestAccountProxy 使用指定账号自身凭据，严格通过传入的专属代理验证到 Google Cloud Code 的连通性。
//
// 不借用其他账号凭据、不回退直连、不修改全局上游健康状态。
func (s *StudioService) TestAccountProxy(accountID string, proxyConfig model.AccountProxyConfig) (*model.OutboundProxyTestResult, error) {
	proxyConfig.Enabled = true
	normalized, err := normalizeAccountProxyConfig(&proxyConfig, s.gatewayPort())
	if err != nil {
		return &model.OutboundProxyTestResult{Error: err.Error()}, nil
	}
	outboundCfg := model.OutboundProxyConfig{
		Mode:             model.OutboundProxyModeManual,
		Protocol:         normalized.Protocol,
		Host:             normalized.Host,
		Port:             normalized.Port,
		FallbackToDirect: false,
	}
	if normalized.Username != nil {
		outboundCfg.Auth = &model.ProxyAuth{
			Username: *normalized.Username,
			Password: derefStr(normalized.Password),
		}
	}

	ctx, cancel := context.WithTimeout(s.operationContext(), 20*time.Second)
	defer cancel()
	return s.clientRegistry.TestOutboundProxy(ctx, outboundCfg, accountOutboundProbe(s, accountID), s.gatewayPort()), nil
}

func accountOutboundProbe(s *StudioService, accountID string) network.OutboundProbe {
	probe := network.OutboundProbe{
		BaseURL:   network.CloudCodeEnvBaseURL(),
		UserAgent: resolveOfficialCloudCodeUserAgent(s),
	}
	if s == nil || s.accountStore == nil || strings.TrimSpace(accountID) == "" {
		return probe
	}
	for _, account := range s.accountStore.GetAccounts() {
		if account.ID == accountID {
			if tok := strings.TrimSpace(account.Tokens.AccessToken); tok != "" {
				probe.AccessToken = tok
			}
			break
		}
	}
	return probe
}

func normalizeAccountProxyConfig(raw *model.AccountProxyConfig, gatewayPort int) (*model.AccountProxyConfig, error) {
	if raw == nil || !raw.Enabled {
		return nil, nil
	}
	proto := model.OutboundProxyProtocol(strings.ToLower(strings.TrimSpace(string(raw.Protocol))))
	if proto != model.OutboundProxyProtocolHTTP && proto != model.OutboundProxyProtocolSOCKS5 {
		return nil, errors.New("不支持的代理协议，仅支持 HTTP 或 SOCKS5")
	}
	host := strings.TrimSpace(raw.Host)
	if host == "" || strings.Contains(host, "://") || strings.Contains(host, "/") {
		return nil, errors.New("代理主机格式无效，请仅填写主机名或 IP")
	}
	if !model.ValidTCPPort(raw.Port) {
		return nil, errors.New("代理端口需在 1~65535 之间")
	}
	if network.IsSelfProxyEndpoint(host, raw.Port, gatewayPort) {
		return nil, errors.New("账号专属代理不能指向 Studio 本地监听端口")
	}
	out := &model.AccountProxyConfig{
		Enabled:  true,
		Protocol: proto,
		Host:     host,
		Port:     raw.Port,
	}
	if raw.Username != nil {
		if user := strings.TrimSpace(*raw.Username); user != "" {
			out.Username = &user
			if raw.Password != nil && *raw.Password != "" {
				pass := *raw.Password
				out.Password = &pass
			}
		}
	}
	return out, nil
}

func derefStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// InspectOutboundProxy 返回系统代理、环境代理与当前模式实际生效的路由。
//
// 纯本地检查，不发起请求。
func (s *StudioService) InspectOutboundProxy(cfg model.OutboundProxyConfig) model.OutboundProxyInspection {
	return s.clientRegistry.InspectOutboundProxy(cfg, environmentMap(), s.gatewayPort())
}

func environmentMap() map[string]string {
	out := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			out[key] = value
		}
	}
	return out
}

// DiagnoseNetwork 执行一次网络体检：分层探测后只返回命中的规则 ID。
//
// 判定在前端本地化，因此这里不返回任何文案；探测本身在 12 秒内完成。
func (s *StudioService) DiagnoseNetwork() model.NetworkDiagnosis {
	s.clientRegistry.InvalidateSystemProxyCache()
	port := s.gatewayPort()
	proxiesConfigured := false
	if s.configStore != nil {
		inspection := s.clientRegistry.InspectOutboundProxy(s.configStore.Get().OutboundProxy, environmentMap(), port)
		proxiesConfigured = len(inspection.EffectiveProxies) > 0
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 12*time.Second)
	defer cancel()

	var proxyClient *http.Client
	if proxiesConfigured && s.clientRegistry != nil {
		var cleanup func()
		proxyClient, cleanup = s.clientRegistry.NewEphemeralAPIClient(6 * time.Second)
		defer cleanup()
	}
	return network.Diagnose(ctx, network.DiagnosisOptions{
		GatewayPort:       port,
		ProxiesConfigured: proxiesConfigured,
		ProxyClient:       proxyClient,
	})
}

// ExplainNetworkDiagnosis 让 AI 标题模型把体检结论润色成一句建议。
//
// 失败（未登录、网络不通、模型不支持）一律返回空串，前端保留规则文案。
func (s *StudioService) ExplainNetworkDiagnosis(diag model.NetworkDiagnosis) string {
	if s.configStore == nil {
		return ""
	}
	baseURL := s.localProxyBaseURL()
	if baseURL == "" {
		return ""
	}
	cfg := s.configStore.Get()
	modelID := resolvePreferredAdviceModelID(s, cfg.AITitleModel)
	if modelID == "" {
		return ""
	}
	isZh := !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.Language)), "en")
	ctx, cancel := context.WithTimeout(s.operationContext(), 6*time.Second)
	defer cancel()
	advice, err := network.AdviseNetwork(ctx, baseURL, modelID, diag, isZh)
	if err != nil {
		log.Printf("[Network] AI 建议生成失败: %v", err)
		return ""
	}
	return advice
}

// DetectGlobalEgressRegion 通过 Google 条款页自动探测当前全局出站代理的实际出口国家/地区。
func (s *StudioService) DetectGlobalEgressRegion() (*model.EgressRegionResult, error) {
	s.clientRegistry.InvalidateSystemProxyCache()
	ctx, cancel := context.WithTimeout(s.operationContext(), 10*time.Second)
	defer cancel()

	if s.clientRegistry == nil {
		return nil, network.ErrMissingOutboundClient
	}
	client, cleanup := s.clientRegistry.NewEphemeralAPIClient(8 * time.Second)
	defer cleanup()
	return network.DetectEgressRegion(ctx, client), nil
}

// DetectAccountProxyEgressRegions 探测所有已配置有效专属代理的账号对应的出口国家/地区（按代理配置去重）。
func (s *StudioService) DetectAccountProxyEgressRegions(expected map[string]model.AccountProxyConfig) (map[string]model.EgressRegionResult, error) {
	out := map[string]model.EgressRegionResult{}
	if s.accountStore == nil || s.clientRegistry == nil || len(expected) == 0 {
		return out, nil
	}

	type proxyGroup struct {
		rep     model.AccountInfo
		members []string
	}
	groups := make(map[string]*proxyGroup)
	var keys []string
	for _, acc := range s.accountStore.GetAccounts() {
		cfg, ok := expected[acc.ID]
		if !ok || acc.ProxyConfig == nil || !network.IsValidProxyConfig(*acc.ProxyConfig) {
			continue
		}
		key := network.CacheKey(*acc.ProxyConfig)
		if !network.IsValidProxyConfig(cfg) || network.CacheKey(cfg) != key {
			continue
		}
		grp, exists := groups[key]
		if !exists {
			grp = &proxyGroup{rep: acc}
			groups[key] = grp
			keys = append(keys, key)
		}
		grp.members = append(grp.members, acc.ID)
	}
	if len(keys) == 0 {
		return out, nil
	}

	ctx, cancel := context.WithTimeout(s.operationContext(), 15*time.Second)
	defer cancel()

	resultsByKey := make(map[string]*model.EgressRegionResult, len(keys))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)

	for _, key := range keys {
		grp := groups[key]
		wg.Add(1)
		go func(k string, rep model.AccountInfo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			res := network.DetectEgressRegion(ctx, s.clientRegistry.GetAPIClient(&rep))
			mu.Lock()
			resultsByKey[k] = res
			mu.Unlock()
		}(key, grp.rep)
	}
	wg.Wait()

	for _, key := range keys {
		if res := resultsByKey[key]; res != nil {
			for _, id := range groups[key].members {
				out[id] = *res
			}
		}
	}
	return out, nil
}

// GetAntigravityRegions 返回官方地区名单。force 请求立即刷新，连续点击仍会合并。
func (s *StudioService) GetAntigravityRegions(force bool) model.AntigravityRegions {
	if s.clientRegistry == nil {
		return model.AntigravityRegions{Error: "出站网络尚未初始化"}
	}
	return s.antigravityRegions.Get(s.operationContext(), s.clientRegistry.GetAPIClient(nil), force)
}

// ProbeCurrentNetwork 匿名探测当前全局出站路由的 Antigravity 可用性、出口地区与本地网关健康。
// 全程不携带任何 Google 账号凭据，也不复用旧连接池中的空闲隧道。
func (s *StudioService) ProbeCurrentNetwork() model.CurrentNetworkStatus {
	s.clientRegistry.InvalidateSystemProxyCache()
	ctx, cancel := context.WithTimeout(s.operationContext(), 10*time.Second)
	defer cancel()

	cfg := model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto}
	if s.configStore != nil {
		cfg = s.configStore.Get().OutboundProxy
	}

	var client *http.Client
	if s.clientRegistry != nil {
		var cleanup func()
		client, cleanup = s.clientRegistry.NewEphemeralAPIClient(8 * time.Second)
		defer cleanup()
	}

	return s.clientRegistry.ProbeCurrentNetwork(ctx, network.CurrentNetworkOptions{
		Client:          client,
		OutboundConfig:  cfg,
		PublicRegionURL: network.CloudflareTraceURL,
		GatewayPort:     s.gatewayPort(),
		Regions:         &s.antigravityRegions,
	})
}
