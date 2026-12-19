package netops

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const (
	proxyTestTimeout       = 20 * time.Second
	diagnosisTimeout       = 12 * time.Second
	diagnosisClientTimeout = 6 * time.Second
	adviceTimeout          = 6 * time.Second
)

// TestOutboundProxy 用一次真实的 Cloud Code 会话验证出站网络代理配置。
//
// 探测沿用网关相同的上游地址、UA 与主账号凭据：只有拿到 Google 的 2xx 会话响应才算通过，
// 单纯 TCP/TLS 握手不再视为成功。
func (s *Service) TestOutboundProxy(cfg model.OutboundProxyConfig) (*model.OutboundProxyTestResult, error) {
	s.Clients.InvalidateSystemProxyCache()
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), proxyTestTimeout)
	defer cancel()
	res := s.Clients.TestOutboundProxy(ctx, cfg, s.OutboundProbe(), s.GatewayPort())
	s.Observe(cfg, res)
	return res, nil
}

// OutboundProbe 构造真实会话探测上下文。
func (s *Service) OutboundProbe() network.OutboundProbe {
	probe := network.OutboundProbe{
		BaseURL:   network.CloudCodeEnvBaseURL(),
		UserAgent: s.UserAgent(),
	}
	if s.Accounts == nil {
		return probe
	}
	for _, account := range s.Accounts.AccountsSnapshotReadOnly() {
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
func (s *Service) TestAccountProxy(accountID string, proxyConfig model.AccountProxyConfig) (*model.OutboundProxyTestResult, error) {
	proxyConfig.Enabled = true
	normalized, err := network.NormalizeAccountProxyConfig(&proxyConfig, s.GatewayPort())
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
			Password: model.StringOrEmpty(normalized.Password),
		}
	}

	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), proxyTestTimeout)
	defer cancel()
	return s.Clients.TestOutboundProxy(ctx, outboundCfg, s.accountProbe(accountID), s.GatewayPort()), nil
}

func (s *Service) accountProbe(accountID string) network.OutboundProbe {
	probe := network.OutboundProbe{
		BaseURL:   network.CloudCodeEnvBaseURL(),
		UserAgent: s.UserAgent(),
	}
	if s == nil || s.Accounts == nil || strings.TrimSpace(accountID) == "" {
		return probe
	}
	for _, account := range s.Accounts.AccountsSnapshotReadOnly() {
		if account.ID == accountID {
			if tok := strings.TrimSpace(account.Tokens.AccessToken); tok != "" {
				probe.AccessToken = tok
			}
			break
		}
	}
	return probe
}

// InspectOutboundProxy 返回系统代理、环境代理与当前模式实际生效的路由。
//
// 纯本地检查，不发起请求。
func (s *Service) InspectOutboundProxy(cfg model.OutboundProxyConfig) model.OutboundProxyInspection {
	return s.Clients.InspectCurrentOutboundProxy(cfg, s.GatewayPort())
}

// DiagnoseNetwork 执行一次网络体检：分层探测后只返回命中的规则 ID。
//
// 判定在前端本地化，因此这里不返回任何文案；探测本身在 12 秒内完成。
func (s *Service) DiagnoseNetwork() model.NetworkDiagnosis {
	s.Clients.InvalidateSystemProxyCache()
	port := s.GatewayPort()
	proxiesConfigured := false
	if s.Config != nil {
		inspection := s.Clients.InspectCurrentOutboundProxy(s.Config.GetOutboundProxy(), port)
		proxiesConfigured = len(inspection.EffectiveProxies) > 0
	}
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), diagnosisTimeout)
	defer cancel()

	var proxyClient *http.Client
	if proxiesConfigured && s.Clients != nil {
		var cleanup func()
		proxyClient, cleanup = s.Clients.NewEphemeralAPIClient(diagnosisClientTimeout)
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
func (s *Service) ExplainNetworkDiagnosis(diag model.NetworkDiagnosis) string {
	if s.Config == nil {
		return ""
	}
	baseURL := s.ProxyURL()
	if baseURL == "" {
		return ""
	}
	cfg := s.Config.ReadOnlySnapshot()
	modelID := s.AdviceModel(cfg.AITitleModel)
	if modelID == "" {
		return ""
	}
	isZh := !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.Language)), "en")
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), adviceTimeout)
	defer cancel()
	advice, err := network.AdviseNetwork(ctx, baseURL, modelID, diag, isZh)
	if err != nil {
		log.Printf("[Network] AI 建议生成失败: %v", err)
		return ""
	}
	return advice
}
