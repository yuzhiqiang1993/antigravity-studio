package reports

import (
	"fmt"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/relay"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessions"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/usage"
)

// State 按活动日志版本缓存汇总数据。Repository 与费率目录共享提交锁。
type State struct {
	Repository *usage.UsageRepository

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

func (c *State) cachedSummaryStats(activityStore *store.ActivityStore) (int64, int64) {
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

func (c *State) cachedTodayStats(activityStore *store.ActivityStore) (int64, float64) {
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

type Overview struct {
	State           *State
	Activity        *store.ActivityStore
	Accounts        *store.AccountStore
	Config          *store.ConfigStore
	Pool            *pool.AccountPool
	Proxy           *proxy.Server
	Hosts           func() []model.HostDetailedStatus
	Sessions        func() *sessions.Service
	Relay           func() *relay.Coordinator
	GatewayPort     func() int
	WindowVisible   func() bool
	UpdateConfig    func(func(*model.AppConfig) error) (model.AppConfig, error)
	EmitProxyStatus func(model.ProxyStatusEvent)
}

func (s *Overview) routingStrategyName() string {
	if s.Config != nil {
		if snap := s.Config.ReadOnlySnapshot(); snap != nil && !snap.AccountPoolRelayConfig.Enabled {
			return "调度已关闭"
		}
	}
	if s.Pool == nil {
		return "故障转移"
	}
	switch strategy := s.Pool.GetStrategy(); strategy {
	case model.StrategyResetFirst, model.StrategyFailoverRelay, model.StrategyStickySession, model.StrategyRoundRobin:
		return model.SelectionStrategyDisplayName(strategy)
	default:
		return "故障转移"
	}
}

// gatewayOverview 从同一份在途快照统计请求和宿主接力的本地步骤，退场节点仅用于展示。
func (s *Overview) gatewayOverview() model.OverviewData {
	todayReqs, avgLatencySec := s.State.cachedTodayStats(s.Activity)
	overview := model.OverviewData{
		GatewayPort:         s.GatewayPort(),
		TotalRequestsToday:  todayReqs,
		AvgLatencyText:      "--",
		RoutingStrategyName: s.routingStrategyName(),
	}
	if avgLatencySec > 0 {
		overview.AvgLatencyText = fmt.Sprintf("%.2f s", avgLatencySec)
	}
	if s.Proxy == nil {
		return overview
	}
	overview.IsGatewayRunning = s.Proxy.IsRunning()
	registry := s.Proxy.GetInFlightRegistry()
	if registry == nil {
		overview.ActiveChannelsCount = s.Proxy.GetActiveRequestsCount()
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
func (s *Overview) GetOverviewData() (*model.OverviewData, error) {
	hosts := s.Hosts()
	overview := s.gatewayOverview()
	overview.Hosts = hosts
	if overview.TopologySessions != nil {
		s.Sessions().EnrichActiveSessions(overview.TopologySessions)
		overview.ActiveSessions = make([]model.SessionItem, len(overview.TopologySessions))
		for i := range overview.TopologySessions {
			overview.ActiveSessions[i] = overview.TopologySessions[i].ToSessionItem()
		}
	}
	return &overview, nil
}

// GetSummary 获取系统汇总指标。
func (s *Overview) GetSummary() model.SystemSummaryDTO {
	reqCount, tokenCount := s.State.cachedSummaryStats(s.Activity)
	overview := s.gatewayOverview()

	var accounts []model.AccountInfo
	if s.Accounts != nil {
		accounts = s.Accounts.AccountsSnapshotReadOnly()
	}
	accountCount := len(accounts)

	var relayStatus relay.Status
	if s.Config != nil && s.Accounts != nil {
		if snap := s.Config.ReadOnlySnapshot(); snap != nil {
			relayStatus = s.Relay().Evaluate(accounts, s.Accounts.QuotasSnapshotReadOnly(), snap.AccountPoolRelayConfig)
		}
	}

	return model.SystemSummaryDTO{
		TotalRequests:           reqCount,
		TodayRequests:           overview.TotalRequestsToday,
		TotalTokens:             tokenCount,
		ProxyPort:               overview.GatewayPort,
		IsRunning:               overview.IsGatewayRunning,
		WindowVisible:           s.WindowVisible(),
		AccountCount:            accountCount,
		RelayPoolCount:          relayStatus.PoolMemberCount,
		RelayPoolDisabledReason: relayStatus.DisableReason,
		ActiveReqs:              overview.ActiveChannelsCount,
		AvgLatency:              overview.AvgLatencyText,
		Strategy:                overview.RoutingStrategyName,
	}
}

// RestartProxy 切换网关监听并持久化实际端口，失败时保留原监听和配置。
func (s *Overview) RestartProxy(desiredPort int) (int, error) {
	newPort, err := s.Proxy.RebindPort(desiredPort, func(port int) error {
		if s.Config.ReadOnlySnapshot().GoProxyPort == port {
			return nil
		}
		_, err := s.UpdateConfig(func(cfg *model.AppConfig) error {
			cfg.GoProxyPort = port
			return nil
		})
		return err
	})
	if s.EmitProxyStatus != nil {
		errMsg := ""
		if err != nil {
			errMsg = err.Error()
		}
		s.EmitProxyStatus(model.ProxyStatusEvent{
			IsRunning: s.Proxy.IsRunning(),
			Port:      s.Proxy.GetActualPort(),
			Error:     errMsg,
		})
	}
	return newPort, err
}
