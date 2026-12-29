package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/netops"
)

func (s *StudioService) netOps() *netops.Service {
	if s != nil && s.netOpsSvc != nil {
		return s.netOpsSvc
	}
	return s.buildNetOpsService()
}

func (s *StudioService) buildNetOpsService() *netops.Service {
	n := &netops.Service{
		Tasks: &s.lifecycle, Accounts: s.accountStore, Config: s.configStore, Clients: s.clientRegistry,
		Regions: &s.antigravityRegions, GatewayPort: s.gatewayPort, Proxy: s.proxyServer, ProxyURL: s.localProxyBaseURL,
		UserAgent: s.hostEnv().UserAgent, UpdateConfig: s.updateConfig,
		Observe: func(cfg model.OutboundProxyConfig, result *model.OutboundProxyTestResult) {
			s.upstream().ObserveOutbound(cfg, result)
		},
		AdviceModel: func(preferred string) string { return s.assist().AdviceModelID(preferred) },
	}
	if s.eventBus != nil {
		n.EmitProxyStatus = s.eventBus.EmitProxyStatusChanged
	}
	return n
}

// TestOutboundProxy 用一次真实的 Cloud Code 会话验证出站网络代理配置。
//
// 探测沿用网关相同的上游地址、UA 与主账号凭据：只有拿到 Google 的 2xx 会话响应才算通过，
// 单纯 TCP/TLS 握手不再视为成功。
func (s *StudioService) TestOutboundProxy(cfg model.OutboundProxyConfig) (*model.OutboundProxyTestResult, error) {
	return s.netOps().TestOutboundProxy(cfg)
}

// TestAccountProxy 使用指定账号自身凭据，严格通过传入的专属代理验证到 Google Cloud Code 的连通性。
//
// 不借用其他账号凭据、不回退直连、不修改全局上游健康状态。
func (s *StudioService) TestAccountProxy(accountID string, proxyConfig model.AccountProxyConfig) (*model.OutboundProxyTestResult, error) {
	return s.netOps().TestAccountProxy(accountID, proxyConfig)
}

// InspectOutboundProxy 返回系统代理、环境代理与当前模式实际生效的路由。
//
// 纯本地检查，不发起请求。
func (s *StudioService) InspectOutboundProxy(cfg model.OutboundProxyConfig) model.OutboundProxyInspection {
	return s.netOps().InspectOutboundProxy(cfg)
}

// DiagnoseNetwork 执行一次网络体检：分层探测后只返回命中的规则 ID。
//
// 判定在前端本地化，因此这里不返回任何文案；探测本身在 12 秒内完成。
func (s *StudioService) DiagnoseNetwork() model.NetworkDiagnosis {
	return s.netOps().DiagnoseNetwork()
}

// ExplainNetworkDiagnosis 让 AI 标题模型把体检结论润色成一句建议。
//
// 失败（未登录、网络不通、模型不支持）一律返回空串，前端保留规则文案。
func (s *StudioService) ExplainNetworkDiagnosis(diag model.NetworkDiagnosis) string {
	return s.netOps().ExplainNetworkDiagnosis(diag)
}

// DetectGlobalEgressRegion 通过 Google 条款页自动探测当前全局出站代理的实际出口国家/地区。
func (s *StudioService) DetectGlobalEgressRegion() (*model.EgressRegionResult, error) {
	return s.netOps().DetectGlobalEgressRegion()
}

// DetectAccountProxyEgressRegions 探测所有已配置有效专属代理的账号对应的出口国家/地区（按代理配置去重）。
func (s *StudioService) DetectAccountProxyEgressRegions(expected map[string]model.AccountProxyConfig) (map[string]model.EgressRegionResult, error) {
	return s.netOps().DetectAccountProxyEgressRegions(expected)
}

// GetAntigravityRegions 返回官方地区名单。force 请求立即刷新，连续点击仍会合并。
func (s *StudioService) GetAntigravityRegions(force bool) model.AntigravityRegions {
	return s.netOps().GetAntigravityRegions(force)
}

// ProbeCurrentNetwork 匿名探测当前全局出站路由的 Antigravity 可用性、出口地区与本地网关健康。
// 全程不携带任何 Google 账号凭据，也不复用旧连接池中的空闲隧道。
func (s *StudioService) ProbeCurrentNetwork() model.CurrentNetworkStatus {
	return s.netOps().ProbeCurrentNetwork()
}

// RestartProxy 切换网关监听并持久化实际端口，失败时保留原监听和配置。
func (s *StudioService) RestartProxy(desiredPort int) (int, error) {
	return s.netOps().RestartProxy(desiredPort)
}
