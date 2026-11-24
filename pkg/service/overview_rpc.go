package service

import (
	"fmt"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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

func (c *overviewStatsCache) cachedSummaryStats(activityStore *store.ActivityStore) (int64, int64) {
	if activityStore == nil {
		return 0, 0
	}
	ver := activityStore.Version()
	c.mu.Lock()
	if c.summaryInit && c.summaryVer == ver {
		reqs, toks := c.totalRequests, c.totalTokens
		c.mu.Unlock()
		return reqs, toks
	}
	c.mu.Unlock()

	reqs, toks, err := activityStore.GetSummary()
	if err == nil {
		c.mu.Lock()
		if !c.summaryInit || ver >= c.summaryVer {
			c.summaryInit = true
			c.summaryVer = ver
			c.totalRequests = reqs
			c.totalTokens = toks
		}
		c.mu.Unlock()
	}
	return reqs, toks
}

func (c *overviewStatsCache) cachedTodayStats(activityStore *store.ActivityStore) (int64, float64) {
	if activityStore == nil {
		return 0, 0
	}
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	ver := activityStore.Version()

	c.mu.Lock()
	if c.todayInit && c.todayVer == ver && c.todayDayMs == startOfDay {
		reqs, lat := c.todayRequests, c.avgLatencySec
		c.mu.Unlock()
		return reqs, lat
	}
	c.mu.Unlock()

	reqs, lat, err := activityStore.GetTodayStats()
	if err == nil {
		c.mu.Lock()
		if !c.todayInit || ver >= c.todayVer || c.todayDayMs != startOfDay {
			c.todayInit = true
			c.todayVer = ver
			c.todayDayMs = startOfDay
			c.todayRequests = reqs
			c.avgLatencySec = lat
		}
		c.mu.Unlock()
	}
	return reqs, lat
}

func routingStrategySummaryName(s *StudioService) string {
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

	todayReqs, avgLatencySec := s.overviewStats.cachedTodayStats(s.activityStore)
	avgLatencyText := "--"
	if avgLatencySec > 0 {
		avgLatencyText = fmt.Sprintf("%.2f s", avgLatencySec)
	}

	hosts := getHosts(s, false)
	strategyName := routingStrategySummaryName(s)

	// 仅返回实际在途请求。空列表时前端展示「静息待命」待机卡片。
	var activeSessions []model.SessionItem
	var topologySessions []model.ActiveSessionNodeState
	if s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil {
		topologySessions = s.proxyServer.GetInFlightRegistry().GetActiveSessions()
		enrichActiveSessionsTitles(s, topologySessions)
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
	reqCount, tokenCount := s.overviewStats.cachedSummaryStats(s.activityStore)
	todayReqs, avgLatencySec := s.overviewStats.cachedTodayStats(s.activityStore)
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

	strategyName := routingStrategySummaryName(s)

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
				relayStatus = evaluateRelayPoolStatus(s, accounts, s.accountStore.QuotasSnapshotReadOnly(), rawRelayCfg)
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
