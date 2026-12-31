package tray

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// traySnapshot 系统托盘完整状态快照（纯数据投影，与原生 GUI 解耦）。
type traySnapshot struct {
	ProxyRunning       bool
	ProxyPort          int
	InFlightCount      int
	RelayEnabled       bool
	Strategy           model.AccountSelectionStrategy
	StrategyLabel      string
	PrimaryEmail       string
	RelayActive        bool
	RelayServingEmail  string
	RelayReasonLabel   string
	VisualState        trayVisualState
	RateLimitedBlocked bool
	ToolTip            string
	TrayConfig         model.TrayTitleConfig
	AvgLatencySec      float64
	AvgTPS             float64
	LatestModel        string
	Language           string
}

// traySnapshotInput 构造托盘快照的输入源。
type traySnapshotInput struct {
	Config           model.AppConfig
	Accounts         []model.AccountInfo
	Quotas           map[string]model.AccountQuotaSnapshot
	ProxyRunning     bool
	ProxyPort        int
	InFlightCount    int
	AccountPool      *pool.AccountPool
	RelayAssignments []model.RelayServingAssignment
	Metrics          model.TodayTrayMetrics
}

func collectTraySnapshotWithMetrics(
	configStore *store.ConfigStore,
	accountStore *store.AccountStore,
	proxyServer *proxy.Server,
	accountPool *pool.AccountPool,
	activityStore *store.ActivityStore,
	precomputedMetrics *model.TodayTrayMetrics,
) traySnapshot {
	var cfg model.AppConfig
	if configStore != nil {
		if snap := configStore.ReadOnlySnapshot(); snap != nil {
			cfg = *snap
		} else {
			cfg = configStore.Get()
		}
	}

	var accounts []model.AccountInfo
	var quotas map[string]model.AccountQuotaSnapshot
	if accountStore != nil {
		accounts = accountStore.AccountsSnapshotReadOnly()
		quotas = accountStore.QuotasSnapshotReadOnly()
	}

	proxyRunning := false
	proxyPort := 0
	inFlightCount := 0
	if proxyServer != nil {
		proxyRunning = proxyServer.IsRunning()
		proxyPort = proxyServer.GetActualPort()
		if reg := proxyServer.GetInFlightRegistry(); reg != nil {
			inFlightCount = model.TrayTitleSessionCount(reg.GetActiveSessions())
		} else {
			inFlightCount = proxyServer.GetActiveRequestsCount()
		}
	}

	var metrics model.TodayTrayMetrics
	if precomputedMetrics != nil {
		metrics = *precomputedMetrics
	} else if activityStore != nil {
		metrics, _ = activityStore.GetTodayTrayMetrics()
	}

	return buildTraySnapshot(traySnapshotInput{
		Config:        cfg,
		Accounts:      accounts,
		Quotas:        quotas,
		ProxyRunning:  proxyRunning,
		ProxyPort:     proxyPort,
		InFlightCount: inFlightCount,
		AccountPool:   accountPool,
		Metrics:       metrics,
	})
}

// buildTraySnapshot 将配置、账号、配额及网关运行状态投影为不可变的 traySnapshot。
func buildTraySnapshot(in traySnapshotInput) traySnapshot {
	relayCfg := in.Config.AccountPoolRelayConfig
	strategy := relayCfg.Strategy
	if strategy == "" {
		strategy = model.StrategyFailoverRelay
	}
	lang := model.NormalizeStudioLanguage(in.Config.Language)
	strategyLabel := model.SelectionStrategyLabel(strategy, lang)

	var cooldownTracker *pool.CooldownTracker
	var circuitBreaker *pool.AccountCircuitBreaker
	if in.AccountPool != nil {
		cooldownTracker = in.AccountPool.GetCooldownTracker()
		circuitBreaker = in.AccountPool.GetCircuitBreaker()
	}

	primary := pool.InferHostAccount(in.Accounts)
	primaryEmail := ""
	if primary != nil {
		primaryEmail = primary.Profile.Email
	}

	relay := in.relayStatus()

	visualState := trayStateIdle
	rateLimitedBlocked := false
	blockingWarning := false

	if !in.ProxyRunning || in.ProxyPort <= 0 {
		visualState = trayStateError
	} else if len(in.Accounts) > 0 {
		blockingWarning, rateLimitedBlocked = in.evaluateBlockingWarning(primary, cooldownTracker, circuitBreaker)
		if blockingWarning {
			visualState = trayStateWarning
		}
	}

	if visualState != trayStateError && !blockingWarning {
		switch {
		case in.InFlightCount > 0:
			visualState = trayStateActive
		case relay.warning:
			visualState = trayStateWarning
		default:
			visualState = trayStateIdle
		}
	}

	poolCount := countEligiblePoolMembers(in.Accounts, relayCfg)
	tooltip := formatTrayToolTip(
		lang,
		in.ProxyRunning,
		in.ProxyPort,
		in.InFlightCount,
		relayCfg.Enabled,
		strategyLabel,
		primaryEmail,
		rateLimitedBlocked,
		poolCount,
		in.Metrics,
	)

	return traySnapshot{
		ProxyRunning:       in.ProxyRunning,
		ProxyPort:          in.ProxyPort,
		InFlightCount:      in.InFlightCount,
		RelayEnabled:       relayCfg.Enabled,
		Strategy:           strategy,
		StrategyLabel:      strategyLabel,
		PrimaryEmail:       primaryEmail,
		RelayActive:        relay.active,
		RelayServingEmail:  relay.servingEmail,
		RelayReasonLabel:   relay.reasonLabel,
		VisualState:        visualState,
		RateLimitedBlocked: rateLimitedBlocked,
		ToolTip:            tooltip,
		TrayConfig:         model.NormalizeTrayTitleConfig(in.Config.TrayConfig),
		AvgLatencySec:      in.Metrics.AvgLatencySec,
		AvgTPS:             in.Metrics.AvgTPS,
		LatestModel:        in.Metrics.LatestModel,
		Language:           lang,
	}
}

func (in *traySnapshotInput) evaluateBlockingWarning(
	primary *model.AccountInfo,
	cooldownTracker *pool.CooldownTracker,
	circuitBreaker *pool.AccountCircuitBreaker,
) (blockingWarning, rateLimitedBlocked bool) {
	relayCfg := in.Config.AccountPoolRelayConfig
	if !relayCfg.Enabled {
		if primary == nil {
			return true, false
		}
		var primarySnap *model.AccountQuotaSnapshot
		if in.Quotas != nil {
			if s, ok := in.Quotas[primary.ID]; ok {
				cp := s
				primarySnap = &cp
			}
		}
		usable := primary.Status != model.AccountStatusError &&
			pool.HasUsableCredential(*primary) &&
			!pool.CredentialExpired(*primary, primarySnap) &&
			(primarySnap == nil || !primarySnap.IsForbidden)
		if !usable {
			return true, false
		}
		if isAccountRateLimited(*primary, cooldownTracker, circuitBreaker) {
			return true, true
		}
		return false, false
	}

	if in.AccountPool == nil {
		return false, false
	}
	primaryID := ""
	if primary != nil {
		primaryID = primary.ID
	}
	rGemini := preflightReasonIfBlocked(in.AccountPool, relayCfg, in.Accounts, in.Quotas, primaryID, "gemini", cooldownTracker, circuitBreaker)
	rClaude := preflightReasonIfBlocked(in.AccountPool, relayCfg, in.Accounts, in.Quotas, primaryID, "claude", cooldownTracker, circuitBreaker)
	if rGemini == model.PreflightNoAccountReasonAllRateLimited || rClaude == model.PreflightNoAccountReasonAllRateLimited {
		return true, true
	}
	if isNonEmptyPreflightBlock(rGemini) && isNonEmptyPreflightBlock(rClaude) {
		return true, false
	}
	return false, false
}

type trayRelayStatus struct {
	active       bool
	warning      bool
	servingEmail string
	reasonLabel  string
}

func (in *traySnapshotInput) relayStatus() trayRelayStatus {
	if !in.Config.AccountPoolRelayConfig.Enabled {
		return trayRelayStatus{}
	}
	assignments := in.RelayAssignments
	if len(assignments) == 0 && in.AccountPool != nil {
		assignments = in.AccountPool.AnnotateSuspendedReasons(in.AccountPool.GetActiveRelayAssignments())
	}

	var chosen *model.RelayServingAssignment
	var status trayRelayStatus
	for i := range assignments {
		a := &assignments[i]
		if a.ServingAccountID == "" {
			continue
		}
		if a.SuspendedReason == model.SuspendedReasonRateLimited || a.SuspendedReason == model.SuspendedReasonQuotaLow {
			chosen = a
			status.warning = true
			break
		}
		if chosen == nil {
			chosen = a
		}
	}
	if chosen == nil {
		return status
	}
	status.active = true
	status.reasonLabel = suspendedReasonDisplayName(chosen.SuspendedReason, in.Config.Language)
	status.servingEmail = chosen.ServingAccountID
	for _, acc := range in.Accounts {
		if acc.ID == chosen.ServingAccountID {
			if acc.Profile.Email != "" {
				status.servingEmail = acc.Profile.Email
			}
			break
		}
	}
	return status
}

func representativeFamily(acc model.AccountInfo) string {
	if acc.GeminiStatus == model.ProviderStatusRestricted && acc.ClaudeStatus != model.ProviderStatusRestricted {
		return "claude"
	}
	return "gemini"
}

func isAccountRateLimited(
	acc model.AccountInfo,
	cooldownTracker *pool.CooldownTracker,
	circuitBreaker *pool.AccountCircuitBreaker,
) bool {
	fam := representativeFamily(acc)
	if cooldownTracker != nil && cooldownTracker.IsCoolingDown(acc.ID) {
		return true
	}
	if circuitBreaker != nil && !circuitBreaker.CanAcquireLease(acc.ID, fam, true) {
		return true
	}
	return false
}

func isFamilyBlockedByCooldownOrBreaker(
	accountID string,
	fam string,
	cooldownTracker *pool.CooldownTracker,
	circuitBreaker *pool.AccountCircuitBreaker,
) bool {
	if cooldownTracker != nil {
		if cooldownTracker.IsCoolingDown(accountID, fam) ||
			cooldownTracker.IsCoolingDown(accountID, "quota/"+fam) ||
			cooldownTracker.IsCoolingDown(accountID, "model/"+fam) {
			return true
		}
	}
	if circuitBreaker != nil && !circuitBreaker.CanAcquireLease(accountID, fam, true) {
		return true
	}
	return false
}

func preflightReasonIfBlocked(
	accountPool *pool.AccountPool,
	relayCfg model.AccountPoolRelayConfig,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	primaryID string,
	fam string,
	cooldownTracker *pool.CooldownTracker,
	circuitBreaker *pool.AccountCircuitBreaker,
) string {
	if hasSchedulableCandidateForFamily(relayCfg, accounts, quotas, primaryID, fam, cooldownTracker, circuitBreaker) {
		return model.PreflightNoAccountReasonNone
	}
	return accountPool.ResolvePreflightNoAccountReason(fam, fam)
}

func isNonEmptyPreflightBlock(reason string) bool {
	return reason != "" && reason != model.PreflightNoAccountReasonNone
}

func hasSchedulableCandidateForFamily(
	relayCfg model.AccountPoolRelayConfig,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	primaryID string,
	fam string,
	cooldownTracker *pool.CooldownTracker,
	circuitBreaker *pool.AccountCircuitBreaker,
) bool {
	if len(accounts) == 0 {
		return false
	}
	thresholds := relayCfg.QuotaThresholds()
	relayCfg.ExcludedAccountIDs = model.NormalizeRelayExcludedAccountIDs(relayCfg.ExcludedAccountIDs, accounts)

	strategy := relayCfg.Strategy
	if strategy == "" {
		strategy = model.StrategyFailoverRelay
	}
	allowRelaxed := strategy == model.StrategyStickySession || strategy == model.StrategyRoundRobin

	if len(accounts) == 1 {
		acc := accounts[0]
		if slices.Contains(relayCfg.ExcludedAccountIDs, acc.ID) {
			return false
		}
		var snap *model.AccountQuotaSnapshot
		if len(quotas) > 0 {
			if s, ok := quotas[acc.ID]; ok {
				snap = &s
			} else {
				return false
			}
		}
		if !pool.CanServeModelFamily(acc, snap, fam) {
			return false
		}
		if isFamilyBlockedByCooldownOrBreaker(acc.ID, fam, cooldownTracker, circuitBreaker) {
			return false
		}
		if snap == nil {
			return true
		}
		return !pool.IsQuotaZero(snap, fam)
	}

	dCtx := model.AccountDecisionContext{
		ModelID:       fam,
		HostAccountID: primaryID,
	}
	candidates := pool.FilterEligibleCandidates(accounts, quotas, dCtx, relayCfg, cooldownTracker, circuitBreaker)
	if len(candidates) == 0 {
		return false
	}
	if len(quotas) == 0 {
		return true
	}

	nowSec := time.Now().Unix()
	for _, c := range candidates {
		snap, ok := quotas[c.ID]
		if !ok {
			continue
		}
		if allowRelaxed {
			return true
		}
		if pool.IsEligibleForWeeklyResetSelection(&snap, fam, thresholds, nowSec) {
			return true
		}
		if pool.FamilyWeeklyQuota(&snap, fam) == nil && !pool.IsAccountBelowThreshold(&snap, fam, thresholds) {
			return true
		}
	}
	return false
}

func countEligiblePoolMembers(accounts []model.AccountInfo, relayCfg model.AccountPoolRelayConfig) int {
	excluded := make(map[string]struct{}, len(relayCfg.ExcludedAccountIDs))
	for _, id := range relayCfg.ExcludedAccountIDs {
		excluded[id] = struct{}{}
	}
	count := 0
	for _, acc := range accounts {
		if acc.Disabled {
			continue
		}
		if _, skip := excluded[acc.ID]; skip {
			continue
		}
		count++
	}
	return count
}

func suspendedReasonDisplayName(reason, lang string) string {
	switch reason {
	case model.SuspendedReasonRateLimited:
		return msgRateLimited.Text(lang)
	case model.SuspendedReasonQuotaLow:
		return msgLowQuota.Text(lang)
	case model.SuspendedReasonPreemptive:
		return msgStandby.Text(lang)
	default:
		return reason
	}
}

func formatTrayToolTip(
	lang string,
	running bool,
	port int,
	inFlight int,
	relayEnabled bool,
	strategyLabel string,
	primaryEmail string,
	rateLimitedBlocked bool,
	accountCount int,
	m model.TodayTrayMetrics,
) string {
	if !running || port <= 0 {
		return model.AppName + " · " + msgProxyNotReady.Text(lang)
	}
	label := strategyLabel
	if !relayEnabled {
		label = model.SchedulingDisabledLabel(lang)
	}
	if relayEnabled && accountCount > 1 {
		label = fmt.Sprintf(msgPoolCount.Text(lang, accountCount), label, accountCount)
	} else if primaryEmail != "" {
		label += " (" + primaryEmail + ")"
	}
	parts := []string{model.AppName, label}
	switch {
	case inFlight > 0:
		parts = append(parts, fmt.Sprintf(msgSessions.Text(lang, inFlight), inFlight))
	case rateLimitedBlocked:
		parts = append(parts, msgCooldown.Text(lang))
	}
	if m.AvgLatencySec > 0 {
		parts = append(parts, fmt.Sprintf(msgLatency.Text(lang), m.AvgLatencySec))
	}
	if m.AvgTPS > 0 {
		parts = append(parts, fmt.Sprintf("TPS %.1f", m.AvgTPS))
	}
	if clean := cleanModelDisplayName(m.LatestModel); clean != "" {
		parts = append(parts, clean)
	}
	return strings.Join(parts, " · ")
}
