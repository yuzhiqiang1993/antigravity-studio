package service

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// TestOutboundProxy 用一次真实的 Cloud Code 会话验证出站网络代理配置。
//
// 探测沿用网关相同的上游地址、UA 与主账号凭据：只有拿到 Google 的 2xx 会话响应才算通过，
// 单纯 TCP/TLS 握手不再视为成功。
func (s *StudioService) TestOutboundProxy(cfg model.OutboundProxyConfig) (*model.OutboundProxyTestResult, error) {
	network.InvalidateSystemProxyCache()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res := network.TestOutboundProxy(ctx, cfg, s.outboundProbe(), s.gatewayPort())
	s.observeOutboundTestResult(cfg, res)
	return res, nil
}

// outboundProbe 构造真实会话探测上下文。
func (s *StudioService) outboundProbe() network.OutboundProbe {
	probe := network.OutboundProbe{
		BaseURL:   network.CloudCodeEnvBaseURL(),
		UserAgent: s.resolveOfficialCloudCodeUserAgent(),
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

// InspectOutboundProxy 返回系统代理、环境代理与当前模式实际生效的路由。
//
// 纯本地检查，不发起请求。
func (s *StudioService) InspectOutboundProxy(cfg model.OutboundProxyConfig) model.OutboundProxyInspection {
	return network.InspectOutboundProxy(cfg, environmentMap(), s.gatewayPort())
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
// 判定在前端本地化，因此这里不返回任何文案；探测本身在 10 秒内完成。
func (s *StudioService) DiagnoseNetwork() model.NetworkDiagnosis {
	port := s.gatewayPort()
	proxiesConfigured := false
	if s.configStore != nil {
		inspection := network.InspectOutboundProxy(s.configStore.Get().OutboundProxy, environmentMap(), port)
		proxiesConfigured = len(inspection.EffectiveProxies) > 0
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 12*time.Second)
	defer cancel()
	return network.Diagnose(ctx, network.DiagnosisOptions{GatewayPort: port, ProxiesConfigured: proxiesConfigured})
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
	modelID := s.resolvePreferredAdviceModelID(cfg.AITitleModel)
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
