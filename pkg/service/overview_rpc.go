package service

import (
	"fmt"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type overviewStatsCache struct {
	mu            sync.Mutex
	summaryInit   bool
	summaryVer    uint64
	totalRequests int64
	totalTokens   int64

	todayInit     bool
	todayVer      uint64
	todayDayMs    int64
	todayRequests int64
	avgLatencySec float64
}

func (s *StudioService) cachedSummaryStats() (int64, int64) {
	if s.activityStore == nil {
		return 0, 0
	}
	ver := s.activityStore.Version()
	s.overviewStats.mu.Lock()
	if s.overviewStats.summaryInit && s.overviewStats.summaryVer == ver {
		reqs, toks := s.overviewStats.totalRequests, s.overviewStats.totalTokens
		s.overviewStats.mu.Unlock()
		return reqs, toks
	}
	s.overviewStats.mu.Unlock()

	reqs, toks, err := s.activityStore.GetSummary()
	if err == nil {
		s.overviewStats.mu.Lock()
		if !s.overviewStats.summaryInit || ver >= s.overviewStats.summaryVer {
			s.overviewStats.summaryInit = true
			s.overviewStats.summaryVer = ver
			s.overviewStats.totalRequests = reqs
			s.overviewStats.totalTokens = toks
		}
		s.overviewStats.mu.Unlock()
	}
	return reqs, toks
}

func (s *StudioService) cachedTodayStats() (int64, float64) {
	if s.activityStore == nil {
		return 0, 0
	}
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	ver := s.activityStore.Version()

	s.overviewStats.mu.Lock()
	if s.overviewStats.todayInit && s.overviewStats.todayVer == ver && s.overviewStats.todayDayMs == startOfDay {
		reqs, lat := s.overviewStats.todayRequests, s.overviewStats.avgLatencySec
		s.overviewStats.mu.Unlock()
		return reqs, lat
	}
	s.overviewStats.mu.Unlock()

	reqs, lat, err := s.activityStore.GetTodayStats()
	if err == nil {
		s.overviewStats.mu.Lock()
		if !s.overviewStats.todayInit || ver >= s.overviewStats.todayVer || s.overviewStats.todayDayMs != startOfDay {
			s.overviewStats.todayInit = true
			s.overviewStats.todayVer = ver
			s.overviewStats.todayDayMs = startOfDay
			s.overviewStats.todayRequests = reqs
			s.overviewStats.avgLatencySec = lat
		}
		s.overviewStats.mu.Unlock()
	}
	return reqs, lat
}

func (s *StudioService) routingStrategySummaryName() string {
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil && !snap.AccountPoolRelayConfig.Enabled {
			return "调度已关闭"
		}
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

	todayReqs, avgLatencySec := s.cachedTodayStats()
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
	reqCount, tokenCount := s.cachedSummaryStats()
	todayReqs, avgLatencySec := s.cachedTodayStats()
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

	var accounts []model.AccountInfo
	if s.accountStore != nil {
		accounts = s.accountStore.AccountsSnapshotReadOnly()
	}
	accountCount := len(accounts)

	var relayStatus relayPoolStatus
	modelDispatchEnabled := false
	hasModelDispatchRules := false
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			rawRelayCfg := snap.AccountPoolRelayConfig
			relayCfg := rawRelayCfg
			if s.accountStore != nil {
				relayCfg = model.NormalizeRelayConfigWithAccounts(rawRelayCfg, accounts)
			}
			modelDispatchEnabled = relayCfg.ModelDispatchEnabled
			hasModelDispatchRules = relayCfg.HasModelDispatchRules()
			if s.accountStore != nil {
				relayStatus = s.evaluateRelayPoolStatus(accounts, s.accountStore.QuotasSnapshotReadOnly(), rawRelayCfg)
			}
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
