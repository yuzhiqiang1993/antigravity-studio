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
	switch strategy := s.accountPool.GetStrategy(); strategy {
	case model.StrategyResetFirst, model.StrategyFailoverRelay, model.StrategyStickySession, model.StrategyRoundRobin:
		return model.SelectionStrategyDisplayName(strategy)
	default:
		return "故障转移"
	}
}

// gatewayOverview 从同一份在途快照统计请求和宿主接力的本地步骤，退场节点仅用于展示。
func (s *StudioService) gatewayOverview() model.OverviewData {
	todayReqs, avgLatencySec := s.overviewStats.cachedTodayStats(s.activityStore)
	overview := model.OverviewData{
		GatewayPort:         s.gatewayPort(),
		TotalRequestsToday:  todayReqs,
		AvgLatencyText:      "--",
		RoutingStrategyName: routingStrategySummaryName(s),
	}
	if avgLatencySec > 0 {
		overview.AvgLatencyText = fmt.Sprintf("%.2f s", avgLatencySec)
	}
	if s.proxyServer == nil {
		return overview
	}
	overview.IsGatewayRunning = s.proxyServer.IsRunning()
	registry := s.proxyServer.GetInFlightRegistry()
	if registry == nil {
		overview.ActiveChannelsCount = s.proxyServer.GetActiveRequestsCount()
		return overview
	}
	overview.TopologySessions = registry.GetActiveSessions()
	for i := range overview.TopologySessions {
		if !overview.TopologySessions[i].IsRetiring {
			overview.ActiveChannelsCount++
		}
	}
	return overview
}

// GetOverviewData 聚合全景调度驾驶舱综合状态数据。
func (s *StudioService) GetOverviewData() (*model.OverviewData, error) {
	hosts := getHosts(s, false)
	overview := s.gatewayOverview()
	overview.Hosts = hosts
	if overview.TopologySessions != nil {
		enrichActiveSessionsTitles(s, overview.TopologySessions)
		overview.ActiveSessions = make([]model.SessionItem, len(overview.TopologySessions))
		for i := range overview.TopologySessions {
			overview.ActiveSessions[i] = overview.TopologySessions[i].ToSessionItem()
		}
	}
	return &overview, nil
}

// GetSummary 获取系统汇总指标。
func (s *StudioService) GetSummary() model.SystemSummaryDTO {
	reqCount, tokenCount := s.overviewStats.cachedSummaryStats(s.activityStore)
	overview := s.gatewayOverview()

	var accounts []model.AccountInfo
	if s.accountStore != nil {
		accounts = s.accountStore.AccountsSnapshotReadOnly()
	}
	accountCount := len(accounts)

	var relayStatus relayPoolStatus
	if s.configStore != nil && s.accountStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			relayStatus = evaluateRelayPoolStatus(s, accounts, s.accountStore.QuotasSnapshotReadOnly(), snap.AccountPoolRelayConfig)
		}
	}

	return model.SystemSummaryDTO{
		TotalRequests:           reqCount,
		TodayRequests:           overview.TotalRequestsToday,
		TotalTokens:             tokenCount,
		ProxyPort:               overview.GatewayPort,
		IsRunning:               overview.IsGatewayRunning,
		WindowVisible:           s.isMainWindowVisible(),
		AccountCount:            accountCount,
		RelayPoolCount:          relayStatus.PoolMemberCount,
		RelayPoolDisabledReason: relayStatus.DisableReason,
		ActiveReqs:              overview.ActiveChannelsCount,
		AvgLatency:              overview.AvgLatencyText,
		Strategy:                overview.RoutingStrategyName,
	}
}

// RestartProxy 切换网关监听并持久化实际端口，失败时保留原监听和配置。
func (s *StudioService) RestartProxy(desiredPort int) (int, error) {
	newPort, err := s.proxyServer.RebindPort(desiredPort, func(port int) error {
		if s.configStore.ReadOnlySnapshot().GoProxyPort == port {
			return nil
		}
		_, err := s.updateConfig(func(cfg *model.AppConfig) error {
			cfg.GoProxyPort = port
			return nil
		})
		return err
	})
	if s.eventBus != nil {
		errMsg := ""
		if err != nil {
			errMsg = err.Error()
		}
		s.eventBus.EmitProxyStatusChanged(model.ProxyStatusEvent{
			IsRunning: s.proxyServer.IsRunning(),
			Port:      s.proxyServer.GetActualPort(),
			Error:     errMsg,
		})
	}
	return newPort, err
}
