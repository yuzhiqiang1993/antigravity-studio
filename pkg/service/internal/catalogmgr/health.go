package catalogmgr

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
)

const (
	upstreamTransientWindow       = 30 * time.Second
	upstreamTransientThreshold    = 2
	upstreamDesktopNotifyCooldown = 5 * time.Minute
	upstreamRetrySyncTimeout      = 10 * time.Second
)

// upstreamHealthMonitor 维护纯内存的上游节点与官方目录健康状态，无常驻轮询协程。
type upstreamHealthMonitor struct {
	mu                    sync.Mutex
	status                model.UpstreamHealthStatus
	transientReqFailures  int
	lastTransientReqAt    time.Time
	lastDesktopNotifyAt   time.Time
	lastDesktopNotifyKind model.UpstreamHealthKind
}

func (s *State) IsHealthy() bool {
	m := &s.health
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status.Status == "" || m.status.Status == model.UpstreamStatusHealthy
}

// GetUpstreamHealth 返回当前上游节点与官方模型目录健康状态快照。
func (s *Service) GetUpstreamHealth() model.UpstreamHealthStatus {
	if s == nil {
		return model.UpstreamHealthStatus{
			Status: model.UpstreamStatusHealthy,
			Kind:   model.UpstreamHealthHealthy,
		}
	}
	s.State.health.mu.Lock()
	snap := s.State.health.status
	s.State.health.mu.Unlock()

	if snap.Status == "" {
		snap.Status = model.UpstreamStatusHealthy
		snap.Kind = model.UpstreamHealthHealthy
	}
	enrichUpstreamHealthSnapshot(s, &snap)
	return snap
}

// RetryUpstreamSync 刷新系统代理缓存并驱逐空闲连接后，重新同步官方模型目录并返回最新节点健康状态。
func (s *Service) RetryUpstreamSync() model.UpstreamHealthStatus {
	if s == nil {
		return model.UpstreamHealthStatus{
			Status: model.UpstreamStatusHealthy,
			Kind:   model.UpstreamHealthHealthy,
		}
	}
	RefreshRoutes(s.Clients)

	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), upstreamRetrySyncTimeout)
	defer cancel()

	// 优先走官方模型同步，既校验节点连通性又直接补齐完整模型目录。
	source := s.Source()
	if _, err := s.Account(source.Host); err == nil {
		_ = s.Sync(ctx)
		return s.GetUpstreamHealth()
	}

	// 当前无可用官方目录账号时，退化执行一次真实出站会话探测，避免重试按钮失效。
	cfg := model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto}
	if s.Config != nil {
		cfg = s.Config.GetOutboundProxy()
	}
	res := s.Clients.TestOutboundProxy(ctx, cfg, s.ProbeContext(), s.GatewayPort())
	s.ObserveOutbound(cfg, res)
	return s.GetUpstreamHealth()
}

// RefreshRoutes 清理系统代理缓存与连接池空闲连接，避免 Clash 切换节点后复用旧隧道。
func RefreshRoutes(clientRegistry *network.Registry) {
	clientRegistry.InvalidateSystemProxyCache()
	if clientRegistry != nil {
		clientRegistry.CloseIdleConnections()
	}
}

func enrichUpstreamHealthSnapshot(s *Service, snap *model.UpstreamHealthStatus) {
	if s == nil || snap == nil {
		return
	}
	source := s.Source()
	snap.CatalogHost = source.Host
	snap.CatalogAccountID = source.AccountID
	snap.CatalogAccountEmail = resolveOfficialCatalogEmail(s, source)
	if s.Probe != nil {
		snap.CachedModelCount = s.Probe.VisibleModelCount(source)
		snap.FromDiskCache = s.Probe.IsFromDiskCache(source)
		if syncedAt := s.Probe.LastOnlineSyncAt(source); !syncedAt.IsZero() {
			snap.CatalogLastOnlineSyncAt = syncedAt.UnixMilli()
		} else {
			snap.CatalogLastOnlineSyncAt = 0
		}
	}
	if s.Config != nil {
		snap.OutboundEndpoint = s.Clients.EffectiveOutboundEndpointLabel(s.Config.GetOutboundProxy(), s.GatewayPort())
	}
}

func resolveOfficialCatalogEmail(s *Service, source catalog.Source) string {
	if s == nil {
		return ""
	}
	if source.AccountID != "" && s.Accounts != nil {
		for _, acc := range s.Accounts.AccountsSnapshotReadOnly() {
			if acc.ID == source.AccountID {
				return strings.TrimSpace(acc.Profile.Email)
			}
		}
	}
	if s.Config != nil {
		if snap := s.Config.ReadOnlySnapshot(); snap != nil && strings.TrimSpace(snap.OfficialCatalogAccountID) != "" {
			return ""
		}
	}
	return HostEmail(source.Host, s.ActiveEmails(), s.Hosts.ObservedSnapshot())
}

func (s *Service) EmitHealth() {
	if s == nil || s.Events == nil {
		return
	}
	s.Events.EmitUpstreamHealthChanged(s.GetUpstreamHealth())
}

func (s *Service) ObserveProxy(sig proxy.UpstreamHealthSignal) {
	if s == nil || !sig.GlobalRoute {
		return
	}
	if sig.Healthy {
		reportUpstreamHealthy(s, sig.Source)
		return
	}
	immediate := sig.Source != "proxy_request" || sig.Kind != model.UpstreamHealthNetworkUnreachable
	reportUpstreamFailure(s, sig.Source, sig.Kind, sig.Message, sig.ExpectedCount, sig.ObservedCount, immediate)
}

func (s *Service) ObserveQuota(account *model.AccountInfo, err error) {
	if s == nil || !network.UsesGlobalOutboundRoute(account) {
		return
	}
	if err == nil {
		reportUpstreamHealthy(s, "quota_refresh")
		return
	}
	s.ObserveError("quota_refresh", account, err, false)
}

func (s *Service) ObserveOutbound(cfg model.OutboundProxyConfig, res *model.OutboundProxyTestResult) {
	if s == nil || res == nil {
		return
	}
	if s.Config != nil && !s.Config.GetOutboundProxy().Equal(cfg) {
		return
	}
	if res.Success && strings.TrimSpace(res.Error) == "" {
		reportUpstreamHealthy(s, "outbound_test")
		return
	}
	if strings.TrimSpace(res.Error) == "" {
		return
	}
	kind := res.FailureKind
	if kind == "" {
		kind = model.UpstreamHealthNetworkUnreachable
	}
	reportUpstreamFailure(s, "outbound_test", kind, res.Error, 0, 0, true)
}

func (s *Service) ObserveError(source string, account *model.AccountInfo, err error, immediate bool) {
	if s == nil || err == nil || !network.UsesGlobalOutboundRoute(account) {
		return
	}
	kind, ok := network.ClassifyUpstreamError(err)
	if !ok {
		return
	}
	var expectedCount, observedCount int
	if typed, ok := network.AsUpstreamNodeError(err); ok {
		expectedCount = typed.ExpectedCount
		observedCount = typed.ObservedCount
	}
	reportUpstreamFailure(s, source, kind, err.Error(), expectedCount, observedCount, immediate)
}

func reportUpstreamHealthy(s *Service, source string) {
	if s == nil {
		return
	}
	nowMs := time.Now().UnixMilli()
	s.State.health.mu.Lock()
	prev := s.State.health.status
	wasUnhealthy := prev.Status != "" && prev.Status != model.UpstreamStatusHealthy
	s.State.health.transientReqFailures = 0
	s.State.health.lastTransientReqAt = time.Time{}
	next := model.UpstreamHealthStatus{
		Status:        model.UpstreamStatusHealthy,
		Kind:          model.UpstreamHealthHealthy,
		Source:        source,
		LastCheckedAt: nowMs,
		LastHealthyAt: nowMs,
	}
	s.State.health.status = next
	s.State.health.mu.Unlock()

	if (wasUnhealthy || source == "catalog_sync") && s.Events != nil {
		enrichUpstreamHealthSnapshot(s, &next)
		s.Events.EmitUpstreamHealthChanged(next)
	}
}

func reportUpstreamFailure(
	s *Service,
	source string,
	kind model.UpstreamHealthKind,
	message string,
	expectedCount, observedCount int,
	immediate bool,
) {
	if s == nil || kind == "" || kind == model.UpstreamHealthHealthy {
		return
	}
	now := time.Now()
	nowMs := now.UnixMilli()
	canNotifyDesktop := s.CanNotify()

	s.State.health.mu.Lock()
	if !immediate {
		if now.Sub(s.State.health.lastTransientReqAt) > upstreamTransientWindow {
			s.State.health.transientReqFailures = 0
		}
		s.State.health.transientReqFailures++
		s.State.health.lastTransientReqAt = now
		if s.State.health.transientReqFailures < upstreamTransientThreshold &&
			(s.State.health.status.Status == "" || s.State.health.status.Status == model.UpstreamStatusHealthy) {
			s.State.health.mu.Unlock()
			return
		}
	}

	prev := s.State.health.status
	wasHealthy := prev.Status == "" || prev.Status == model.UpstreamStatusHealthy
	statusLevel := model.UpstreamStatusUnhealthy
	if kind == model.UpstreamHealthCatalogIncomplete {
		statusLevel = model.UpstreamStatusDegraded
	}
	detectedAt := prev.DetectedAt
	if wasHealthy || prev.Kind != kind || detectedAt == 0 {
		detectedAt = nowMs
	}
	failures := prev.ConsecutiveFailures + 1
	next := model.UpstreamHealthStatus{
		Status:              statusLevel,
		Kind:                kind,
		Source:              source,
		Message:             strings.TrimSpace(message),
		DetectedAt:          detectedAt,
		LastCheckedAt:       nowMs,
		LastHealthyAt:       prev.LastHealthyAt,
		ExpectedModelCount:  expectedCount,
		ObservedModelCount:  observedCount,
		ConsecutiveFailures: failures,
	}
	s.State.health.status = next

	shouldNotifyDesktop := false
	if canNotifyDesktop &&
		(wasHealthy || prev.Kind != kind) &&
		(s.State.health.lastDesktopNotifyKind != kind || now.Sub(s.State.health.lastDesktopNotifyAt) >= upstreamDesktopNotifyCooldown) {
		s.State.health.lastDesktopNotifyAt = now
		s.State.health.lastDesktopNotifyKind = kind
		shouldNotifyDesktop = true
	}
	s.State.health.mu.Unlock()

	enrichUpstreamHealthSnapshot(s, &next)
	if s.Events != nil {
		s.Events.EmitUpstreamHealthChanged(next)
	}
	if shouldNotifyDesktop {
		s.Notify(formatUpstreamDesktopNotice(kind, expectedCount, observedCount))
	}
}

func formatUpstreamDesktopNotice(kind model.UpstreamHealthKind, expectedCount, observedCount int) string {
	switch kind {
	case model.UpstreamHealthLocationUnsupported:
		return "当前代理节点所在地区不支持 Antigravity 服务，请在代理工具中切换节点后重试。"
	case model.UpstreamHealthProxyIntercepted:
		return "代理节点响应异常或被拦截，无法正常访问 Antigravity 官方服务，请更换节点。"
	case model.UpstreamHealthCatalogIncomplete:
		if expectedCount > 0 && observedCount > 0 {
			return fmt.Sprintf("官方模型列表不完整（仅获取到 %d/%d 个），当前代理节点可能受限，已保留本地缓存。", observedCount, expectedCount)
		}
		return "获取到的官方模型列表不完整，当前代理节点可能受限，请切换节点后刷新。"
	default:
		return "无法通过当前网络或代理连接 Antigravity 官方接口，模型同步与请求可能失败，请检查代理节点。"
	}
}
