package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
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

func (m *upstreamHealthMonitor) isHealthy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status.Status == "" || m.status.Status == model.UpstreamStatusHealthy
}

// GetUpstreamHealth 返回当前上游节点与官方模型目录健康状态快照。
func (s *StudioService) GetUpstreamHealth() model.UpstreamHealthStatus {
	if s == nil {
		return model.UpstreamHealthStatus{
			Status: model.UpstreamStatusHealthy,
			Kind:   model.UpstreamHealthHealthy,
		}
	}
	s.upstreamHealth.mu.Lock()
	snap := s.upstreamHealth.status
	s.upstreamHealth.mu.Unlock()

	if snap.Status == "" {
		snap.Status = model.UpstreamStatusHealthy
		snap.Kind = model.UpstreamHealthHealthy
	}
	enrichUpstreamHealthSnapshot(s, &snap)
	return snap
}

// RetryUpstreamSync 刷新系统代理缓存并驱逐空闲连接后，重新同步官方模型目录并返回最新节点健康状态。
func (s *StudioService) RetryUpstreamSync() model.UpstreamHealthStatus {
	if s == nil {
		return model.UpstreamHealthStatus{
			Status: model.UpstreamStatusHealthy,
			Kind:   model.UpstreamHealthHealthy,
		}
	}
	refreshOutboundNetworkRoutes(s.clientRegistry)

	ctx, cancel := context.WithTimeout(s.operationContext(), upstreamRetrySyncTimeout)
	defer cancel()

	// 优先走官方模型同步，既校验节点连通性又直接补齐完整模型目录。
	source := officialCatalogSource(s)
	if _, err := resolveOfficialCatalogAccount(s, source.Host); err == nil {
		_ = syncOfficialModels(s, ctx)
		return s.GetUpstreamHealth()
	}

	// 当前无可用官方目录账号时，退化执行一次真实出站会话探测，避免重试按钮失效。
	cfg := model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto}
	if s.configStore != nil {
		cfg = s.configStore.Get().OutboundProxy
	}
	res := network.TestOutboundProxy(ctx, cfg, outboundProbe(s), s.gatewayPort())
	observeOutboundTestResult(s, cfg, res)
	return s.GetUpstreamHealth()
}

// refreshOutboundNetworkRoutes 清理系统代理缓存与连接池空闲连接，避免 Clash 切换节点后复用旧隧道。
func refreshOutboundNetworkRoutes(clientRegistry *network.Registry) {
	network.InvalidateSystemProxyCache()
	if clientRegistry != nil {
		clientRegistry.CloseIdleConnections()
	}
}

func enrichUpstreamHealthSnapshot(s *StudioService, snap *model.UpstreamHealthStatus) {
	if s == nil || snap == nil {
		return
	}
	source := officialCatalogSource(s)
	snap.CatalogHost = source.Host
	snap.CatalogAccountID = source.AccountID
	snap.CatalogAccountEmail = resolveOfficialCatalogEmail(s, source)
	if s.catalogProbe != nil {
		snap.CachedModelCount = s.catalogProbe.VisibleModelCount(source)
		snap.FromDiskCache = s.catalogProbe.IsFromDiskCache(source)
		if syncedAt := s.catalogProbe.LastOnlineSyncAt(source); !syncedAt.IsZero() {
			snap.CatalogLastOnlineSyncAt = syncedAt.UnixMilli()
		} else {
			snap.CatalogLastOnlineSyncAt = 0
		}
	}
	if s.configStore != nil {
		snap.OutboundEndpoint = network.EffectiveOutboundEndpointLabel(s.configStore.Get().OutboundProxy, s.gatewayPort())
	}
}

func resolveOfficialCatalogEmail(s *StudioService, source catalog.Source) string {
	if s == nil {
		return ""
	}
	if source.AccountID != "" && s.accountStore != nil {
		for _, acc := range s.accountStore.AccountsSnapshotReadOnly() {
			if acc.ID == source.AccountID {
				return strings.TrimSpace(acc.Profile.Email)
			}
		}
	}
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil && strings.TrimSpace(snap.OfficialCatalogAccountID) != "" {
			return ""
		}
	}
	return officialCatalogHostEmail(source.Host, s.GetHostActiveEmails(), s.hostSup.observedSnapshot())
}

func emitUpstreamHealthSnapshot(s *StudioService) {
	if s == nil || s.eventBus == nil {
		return
	}
	s.eventBus.EmitUpstreamHealthChanged(s.GetUpstreamHealth())
}

func handleProxyUpstreamHealthSignal(s *StudioService, sig proxy.UpstreamHealthSignal) {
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

func observeQuotaUpstreamOutcome(s *StudioService, account *model.AccountInfo, err error) {
	if s == nil || !isGlobalOutboundAccount(account) {
		return
	}
	if err == nil {
		reportUpstreamHealthy(s, "quota_refresh")
		return
	}
	observeUpstreamError(s, "quota_refresh", account, err, false)
}

func observeOutboundTestResult(s *StudioService, cfg model.OutboundProxyConfig, res *model.OutboundProxyTestResult) {
	if s == nil || res == nil {
		return
	}
	if s.configStore != nil && !s.configStore.Get().OutboundProxy.Equal(cfg) {
		return
	}
	if res.Success && strings.TrimSpace(res.Error) == "" {
		reportUpstreamHealthy(s, "outbound_test")
		return
	}
	if strings.TrimSpace(res.Error) == "" {
		return
	}
	kind, ok := network.ClassifyUpstreamError(fmt.Errorf("%s", res.Error))
	if !ok {
		kind = model.UpstreamHealthNetworkUnreachable
	}
	reportUpstreamFailure(s, "outbound_test", kind, res.Error, 0, 0, true)
}

func observeUpstreamError(s *StudioService, source string, account *model.AccountInfo, err error, immediate bool) {
	if s == nil || err == nil || !isGlobalOutboundAccount(account) {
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

func reportUpstreamHealthy(s *StudioService, source string) {
	if s == nil {
		return
	}
	nowMs := time.Now().UnixMilli()
	s.upstreamHealth.mu.Lock()
	prev := s.upstreamHealth.status
	wasUnhealthy := prev.Status != "" && prev.Status != model.UpstreamStatusHealthy
	s.upstreamHealth.transientReqFailures = 0
	s.upstreamHealth.lastTransientReqAt = time.Time{}
	next := model.UpstreamHealthStatus{
		Status:        model.UpstreamStatusHealthy,
		Kind:          model.UpstreamHealthHealthy,
		Source:        source,
		LastCheckedAt: nowMs,
		LastHealthyAt: nowMs,
	}
	s.upstreamHealth.status = next
	s.upstreamHealth.mu.Unlock()

	if (wasUnhealthy || source == "catalog_sync") && s.eventBus != nil {
		enrichUpstreamHealthSnapshot(s, &next)
		s.eventBus.EmitUpstreamHealthChanged(next)
	}
}

func reportUpstreamFailure(
	s *StudioService,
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
	canNotifyDesktop := canSendBackgroundDesktopNotice(s)

	s.upstreamHealth.mu.Lock()
	if !immediate {
		if now.Sub(s.upstreamHealth.lastTransientReqAt) > upstreamTransientWindow {
			s.upstreamHealth.transientReqFailures = 0
		}
		s.upstreamHealth.transientReqFailures++
		s.upstreamHealth.lastTransientReqAt = now
		if s.upstreamHealth.transientReqFailures < upstreamTransientThreshold &&
			(s.upstreamHealth.status.Status == "" || s.upstreamHealth.status.Status == model.UpstreamStatusHealthy) {
			s.upstreamHealth.mu.Unlock()
			return
		}
	}

	prev := s.upstreamHealth.status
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
	s.upstreamHealth.status = next

	shouldNotifyDesktop := false
	if canNotifyDesktop &&
		(wasHealthy || prev.Kind != kind) &&
		(s.upstreamHealth.lastDesktopNotifyKind != kind || now.Sub(s.upstreamHealth.lastDesktopNotifyAt) >= upstreamDesktopNotifyCooldown) {
		s.upstreamHealth.lastDesktopNotifyAt = now
		s.upstreamHealth.lastDesktopNotifyKind = kind
		shouldNotifyDesktop = true
	}
	s.upstreamHealth.mu.Unlock()

	enrichUpstreamHealthSnapshot(s, &next)
	if s.eventBus != nil {
		s.eventBus.EmitUpstreamHealthChanged(next)
	}
	if shouldNotifyDesktop {
		s.notifyDesktop(formatUpstreamDesktopNotice(kind, expectedCount, observedCount))
	}
}

func canSendBackgroundDesktopNotice(s *StudioService) bool {
	bridge := s.desktopHostBridge()
	if bridge.IsWindowVisible != nil {
		return !bridge.IsWindowVisible()
	}
	if bridge.DesktopNotifier != nil {
		return !s.isMainWindowVisible()
	}
	return false
}

func isGlobalOutboundAccount(account *model.AccountInfo) bool {
	if account == nil || account.ProxyConfig == nil {
		return true
	}
	return !network.IsValidProxyConfig(*account.ProxyConfig)
}

func formatUpstreamDesktopNotice(kind model.UpstreamHealthKind, expectedCount, observedCount int) string {
	switch kind {
	case model.UpstreamHealthLocationUnsupported:
		return "当前代理节点所在地区不支持反重力服务，请在代理工具中切换节点后重试。"
	case model.UpstreamHealthProxyIntercepted:
		return "代理节点响应异常或存在拦截，无法正常访问反重力官方服务，请更换节点。"
	case model.UpstreamHealthCatalogIncomplete:
		if expectedCount > 0 && observedCount > 0 {
			return fmt.Sprintf("官方模型列表不完整（仅获取到 %d/%d 个），疑似代理节点受限，已保护本地缓存。", observedCount, expectedCount)
		}
		return "获取到的官方模型列表不完整，疑似当前代理节点受限，请切换节点后刷新。"
	default:
		return "无法通过当前网络/代理连接反重力官方接口，模型同步与请求可能失败，请检查代理节点。"
	}
}
