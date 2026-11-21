package service

import (
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func (s *StudioService) routingStrategySummaryName() string {
	if s.configStore != nil && !s.configStore.Get().AccountPoolRelayConfig.Enabled {
		return "调度已关闭"
	}
	if s.accountPool == nil {
		return "故障转移"
	}
	switch s.accountPool.GetStrategy() {
	case model.StrategyResetFirst:
		return "重置优先"
	case model.StrategyFailoverRelay:
		return "故障转移"
	case model.StrategyStickySession:
		return "粘性会话"
	case model.StrategyRoundRobin:
		return "负载均衡"
	default:
		return "故障转移"
	}
}

// GetOverviewData 聚合全景调度驾驶舱综合状态数据。
func (s *StudioService) GetOverviewData() (*model.OverviewData, error) {
	port := s.gatewayPort()
	isRunning := false
	activeReqs := 0
	if s.proxyServer != nil {
		isRunning = s.proxyServer.IsRunning()
		activeReqs = s.proxyServer.GetActiveRequestsCount()
	}

	todayReqs, avgLatencySec, _ := s.activityStore.GetTodayStats()
	avgLatencyText := "--"
	if avgLatencySec > 0 {
		avgLatencyText = fmt.Sprintf("%.2f s", avgLatencySec)
	}

	hosts := s.getHosts(false)
	strategyName := s.routingStrategySummaryName()

	// 仅返回实际在途请求。空列表时前端展示「静息待命」待机卡片。
	var activeSessions []model.SessionItem
	var topologySessions []model.ActiveSessionNodeState
	if s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil {
		topologySessions = s.proxyServer.GetInFlightRegistry().GetActiveSessions()
		s.enrichActiveSessionsTitles(topologySessions)
		activeSessions = make([]model.SessionItem, 0, len(topologySessions))
		nonRetiring := 0
		for _, session := range topologySessions {
			activeSessions = append(activeSessions, session.ToSessionItem())
			if !session.IsRetiring {
				nonRetiring++
			}
		}
		activeReqs = max(activeReqs, nonRetiring)
	}

	return &model.OverviewData{
		GatewayPort:         port,
		IsGatewayRunning:    isRunning,
		TotalRequestsToday:  todayReqs,
		AvgLatencyText:      avgLatencyText,
		ActiveChannelsCount: activeReqs,
		RoutingStrategyName: strategyName,
		Hosts:               hosts,
		ActiveSessions:      activeSessions,
		TopologySessions:    topologySessions,
	}, nil
}

// GetSummary 获取系统汇总指标。
func (s *StudioService) GetSummary() model.SystemSummaryDTO {
	var reqCount, tokenCount, todayReqs int64
	var avgLatencySec float64
	if s.activityStore != nil {
		reqCount, tokenCount, _ = s.activityStore.GetSummary()
		todayReqs, avgLatencySec, _ = s.activityStore.GetTodayStats()
	}
	avgLatencyText := "--"
	if avgLatencySec > 0 {
		avgLatencyText = fmt.Sprintf("%.2f s", avgLatencySec)
	}

	port := s.gatewayPort()
	isRunning := false
	activeReqs := 0
	if s.proxyServer != nil {
		isRunning = s.proxyServer.IsRunning()
		activeReqs = s.proxyServer.GetActiveRequestsCount()
	}

	strategyName := s.routingStrategySummaryName()

	var accountCount int
	var relayStatus relayPoolStatus
	modelDispatchEnabled := false
	hasModelDispatchRules := false
	if s.configStore != nil {
		relayCfg := s.configStore.Get().AccountPoolRelayConfig
		if s.accountStore != nil {
			relayCfg = model.NormalizeRelayConfigWithAccounts(relayCfg, s.accountStore.GetAccounts())
		}
		modelDispatchEnabled = relayCfg.ModelDispatchEnabled
		hasModelDispatchRules = relayCfg.HasModelDispatchRules()
	}
	if s.accountStore != nil {
		accounts := s.accountStore.GetAccounts()
		accountCount = len(accounts)
		if s.configStore != nil {
			relayStatus = s.evaluateRelayPoolStatus(accounts, s.accountStore.GetQuotas(), s.configStore.Get().AccountPoolRelayConfig)
		}
	}

	return model.SystemSummaryDTO{
		TotalRequests:           reqCount,
		TodayRequests:           todayReqs,
		TotalTokens:             tokenCount,
		ProxyPort:               port,
		IsRunning:               isRunning,
		WindowVisible:           s.isMainWindowVisible(),
		AccountCount:            accountCount,
		RelayPoolCount:          relayStatus.PoolMemberCount,
		RelayPoolDisabledReason: relayStatus.DisableReason,
		ActiveReqs:              activeReqs,
		AvgLatency:              avgLatencyText,
		Strategy:                strategyName,
		ModelDispatchEnabled:    modelDispatchEnabled,
		HasModelDispatchRules:   hasModelDispatchRules,
	}
}

// RestartProxy 重启代理服务并同步广播代理状态变更事件。
func (s *StudioService) RestartProxy(desiredPort int) (int, error) {
	_ = s.proxyServer.Stop()
	newPort, err := s.proxyServer.Start(desiredPort)
	if s.eventBus != nil {
		errMsg := ""
		if err != nil {
			errMsg = err.Error()
		}
		s.eventBus.EmitProxyStatusChanged(model.ProxyStatusEvent{
			IsRunning: err == nil,
			Port:      newPort,
			Error:     errMsg,
		})
	}
	return newPort, err
}
