package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/assistance"
)

func (s *StudioService) assist() *assistance.Service {
	if s == nil {
		return nil
	}
	if s.assistSvc != nil {
		return s.assistSvc
	}
	return s.buildAssistService()
}

func (s *StudioService) buildAssistService() *assistance.Service {
	if s == nil {
		return nil
	}
	a := &assistance.Service{
		Guard: &s.optimizeGuard, Config: s.configStore, Accounts: s.accountStore, Pool: s.accountPool, Relay: s.relay(),
		Activity: s.activityStore, Catalog: s.upstream(), Listings: &s.listings, Sessions: s.sessions(), Prices: &s.pricing,
		OAuth: s.oauthManager, Clients: s.clientRegistry, UserAgent: s.officialUserAgentProvider, ProxyURL: s.localProxyBaseURL,
	}
	if s.eventBus != nil {
		a.Events = s.eventBus
	}
	return a
}

// OptimizePrompt 调用官方或本地 BYOK 模型对用户输入提示词进行结构化增强优化。
func (s *StudioService) OptimizePrompt(req model.PromptOptimizeRequest) (*model.PromptOptimizeResult, error) {
	return s.assist().OptimizePrompt(s.operationContext(), req)
}

// GetPromptOptimizeModelOptions 返回已报告的官方文本生成模型及可路由的 BYOK 目录项，不发起探测。
func (s *StudioService) GetPromptOptimizeModelOptions() []model.TitleModelOption {
	return s.assist().GetPromptOptimizeModelOptions()
}

// GenerateSessionTitles 根据会话内容自动生成候选标题。
//
// 模型数据源、默认轻量模型选择、官方多账号重试与 BYOK 本地代理路由均与提示词优化完全复用，
// 并将每次调用（官方直连或 BYOK 代理）同步记录到 Studio 活动日志。
// 云端不可用、模型不可用或请求失败时直接返回明确错误，不做本地启发式降级。
func (s *StudioService) GenerateSessionTitles(sessionID string, rejectedTitles []string) ([]string, error) {
	return s.assist().GenerateSessionTitles(s.operationContext(), sessionID, rejectedTitles)
}
