package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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

// collectTraySnapshot 从运行时存储、网关服务与调度池采集实时托盘快照。
func collectTraySnapshot(
	configStore *store.ConfigStore,
	accountStore *store.AccountStore,
	proxyServer *proxy.Server,
	accountPool *pool.AccountPool,
	activityStore *store.ActivityStore,
) traySnapshot {
	var cfg model.AppConfig
	if configStore != nil {
		cfg = configStore.Get()
	}

	var accounts []model.AccountInfo
	var quotas map[string]model.AccountQuotaSnapshot
	if accountStore != nil {
		accounts = accountStore.GetAccounts()
		quotas = accountStore.GetQuotas()
	}

	proxyRunning := false
	proxyPort := 0
	inFlightCount := 0
	if proxyServer != nil {
		proxyRunning = proxyServer.IsRunning()
		proxyPort = proxyServer.GetActualPort()
		inFlightCount = proxyServer.GetActiveRequestsCount()
	}

	var metrics model.TodayTrayMetrics
	if activityStore != nil {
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
	strategyLabel := strategyDisplayName(strategy)

	var cooldownTracker *pool.CooldownTracker
	var circuitBreaker *pool.AccountCircuitBreaker
	if in.AccountPool != nil {
		cooldownTracker = in.AccountPool.GetCooldownTracker()
		circuitBreaker = in.AccountPool.GetCircuitBreaker()
	}

	primary := pool.InferHostAccount(in.Accounts)
	primaryID := ""
	primaryEmail := ""
	if primary != nil {
		primaryID = primary.ID
		primaryEmail = primary.Profile.Email
	}

	assignments := in.RelayAssignments
	if len(assignments) == 0 && relayCfg.Enabled && in.AccountPool != nil {
		assignments = in.AccountPool.AnnotateSuspendedReasons(in.AccountPool.GetActiveRelayAssignments())
	}

	relayActive := false
	hasWarningRelay := false
	relayServingEmail := ""
	relayReasonLabel := ""

	if relayCfg.Enabled && len(assignments) > 0 {
		var chosen *model.RelayServingAssignment
		for i := range assignments {
			a := &assignments[i]
			if a.ServingAccountID == "" {
				continue
			}
			if a.SuspendedReason == model.SuspendedReasonRateLimited || a.SuspendedReason == model.SuspendedReasonQuotaLow {
				chosen = a
				hasWarningRelay = true
				break
			}
			if chosen == nil {
				chosen = a
			}
		}
		if chosen != nil {
			relayActive = true
			relayReasonLabel = suspendedReasonDisplayName(chosen.SuspendedReason)
			for _, acc := range in.Accounts {
				if acc.ID == chosen.ServingAccountID {
					relayServingEmail = acc.Profile.Email
					break
				}
			}
			if relayServingEmail == "" {
				relayServingEmail = chosen.ServingAccountID
			}
		}
	}

	visualState := trayStateIdle
	rateLimitedBlocked := false
	blockingWarning := false

	if !in.ProxyRunning || in.ProxyPort <= 0 {
		visualState = trayStateError
	} else if len(in.Accounts) > 0 {
		if !relayCfg.Enabled {
			if primary == nil {
				blockingWarning = true
			} else {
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
					blockingWarning = true
				} else if isAccountRateLimited(*primary, cooldownTracker, circuitBreaker) {
					rateLimitedBlocked = true
					blockingWarning = true
				}
			}
		} else if in.AccountPool != nil {
			rGemini := preflightReasonIfBlocked(in.AccountPool, relayCfg, in.Accounts, in.Quotas, primaryID, "gemini", cooldownTracker, circuitBreaker)
			rClaude := preflightReasonIfBlocked(in.AccountPool, relayCfg, in.Accounts, in.Quotas, primaryID, "claude", cooldownTracker, circuitBreaker)
			if rGemini == model.PreflightNoAccountReasonAllRateLimited || rClaude == model.PreflightNoAccountReasonAllRateLimited {
				rateLimitedBlocked = true
				blockingWarning = true
			} else if isNonEmptyPreflightBlock(rGemini) && isNonEmptyPreflightBlock(rClaude) {
				blockingWarning = true
			}
		}

		if blockingWarning {
			visualState = trayStateWarning
		}
	}

	if visualState != trayStateError && !blockingWarning {
		switch {
		case in.InFlightCount > 0:
			visualState = trayStateActive
		case hasWarningRelay:
			visualState = trayStateWarning
		default:
			visualState = trayStateIdle
		}
	}

	tooltip := formatTrayToolTip(
		in.ProxyRunning,
		in.ProxyPort,
		in.InFlightCount,
		relayCfg.Enabled,
		strategyLabel,
		primaryEmail,
		relayActive,
		relayServingEmail,
		rateLimitedBlocked,
		len(in.Accounts),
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
		RelayActive:        relayActive,
		RelayServingEmail:  relayServingEmail,
		RelayReasonLabel:   relayReasonLabel,
		VisualState:        visualState,
		RateLimitedBlocked: rateLimitedBlocked,
		ToolTip:            tooltip,
		TrayConfig:         model.NormalizeTrayTitleConfig(in.Config.TrayConfig),
		AvgLatencySec:      in.Metrics.AvgLatencySec,
		AvgTPS:             in.Metrics.AvgTPS,
		LatestModel:        in.Metrics.LatestModel,
		Language:           in.Config.Language,
	}
}

// resolveSnapshotTier 严格从配额快照解析订阅层级标签；无快照时返回 ""，绝不读取 Profile.Tier。
func resolveSnapshotTier(snap *model.AccountQuotaSnapshot) string {
	if snap == nil {
		return ""
	}

	if tier, ok := matchSnapshotTierEvidence(snap.PaidTierID, snap.PaidTierName); ok {
		return tier
	}

	currentTierName := ""
	if snap.TierName != nil {
		currentTierName = *snap.TierName
	}
	currentTier, hasCurrent := matchSnapshotTierEvidence(snap.CurrentTierID, currentTierName)
	if hasCurrent && currentTier != "Free" {
		return currentTier
	}

	switch strings.ToUpper(strings.TrimSpace(snap.Tier)) {
	case model.TierUltra:
		return "Ultra"
	case model.TierEnterprise:
		return "Ent"
	case model.TierPro:
		return "Pro"
	}
	if snap.IsPro {
		return "Pro"
	}

	if hasCurrent {
		return currentTier
	}
	if snap.FetchedAt > 0 && !snap.IsForbidden && !snap.IsError {
		return "Free"
	}
	return ""
}

func matchSnapshotTierEvidence(id, name string) (string, bool) {
	tid := strings.ToLower(strings.TrimSpace(id))
	tname := strings.ToLower(strings.TrimSpace(name))
	if tid == "antigravity" {
		tid = ""
	}
	if tname == "antigravity" {
		tname = ""
	}
	if tid == "" && tname == "" {
		return "", false
	}

	switch {
	case strings.Contains(tid, "ultra") || strings.Contains(tname, "ultra"):
		return "Ultra", true
	case strings.Contains(tid, "enterprise") || strings.Contains(tname, "enterprise"):
		return "Ent", true
	case tid == "g1-pro-tier" ||
		strings.Contains(tid, "pro") ||
		strings.Contains(tid, "premium") ||
		strings.Contains(tname, "google ai pro") ||
		strings.Contains(tname, "ai premium") ||
		strings.Contains(tid, "standard") ||
		strings.Contains(tid, "basic") ||
		strings.Contains(tname, "standard") ||
		strings.Contains(tname, "basic"):
		return "Pro", true
	case tid == "free-tier" ||
		strings.Contains(tid, "free") ||
		strings.Contains(tname, "free") ||
		strings.Contains(tname, "starter"):
		return "Free", true
	default:
		return "", false
	}
}

// formatAccountQuotaSummary 提取单账号菜单配额状态摘要，严格基于真实窗口，缺失周窗口时绝不复制 5h 伪造。
func formatAccountQuotaSummary(
	acc model.AccountInfo,
	snap *model.AccountQuotaSnapshot,
	cooldownTracker *pool.CooldownTracker,
	circuitBreaker *pool.AccountCircuitBreaker,
) string {
	if !pool.HasUsableCredential(acc) || pool.CredentialExpired(acc, snap) {
		return "凭据失效"
	}
	if snap != nil && snap.IsForbidden {
		return "403 受限"
	}
	if isAccountRateLimited(acc, cooldownTracker, circuitBreaker) {
		return "429 冷却中"
	}
	if snap == nil {
		return ""
	}

	fam := representativeFamily(acc)
	var parts []string

	fiveHours := pool.FamilyFiveHourQuotas(snap, fam)
	if len(fiveHours) > 0 {
		frac := pool.FiveHourFraction(snap, fam)
		isExhausted := frac <= 0
		for _, q := range fiveHours {
			if q.IsExhausted {
				isExhausted = true
				break
			}
		}
		parts = append(parts, fmt.Sprintf("5h %d%%", formatQuotaPercent(frac, isExhausted)))
	}

	if w := pool.FamilyWeeklyQuota(snap, fam); w != nil {
		parts = append(parts, fmt.Sprintf("周 %d%%", formatQuotaPercent(w.RemainingFraction, w.IsExhausted)))
	}

	return strings.Join(parts, " · ")
}

func formatQuotaPercent(frac float64, isExhausted bool) int {
	if isExhausted || math.IsNaN(frac) || math.IsInf(frac, 0) || frac <= 0 {
		return 0
	}
	if frac > 1 {
		frac = 1
	}
	pct := int(math.Round(frac * 100))
	if pct == 0 && frac > 0 {
		return 1
	}
	return pct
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

func canAccountServeClaudeFamily(acc model.AccountInfo, snap *model.AccountQuotaSnapshot) bool {
	if acc.ClaudeStatus == model.ProviderStatusRestricted {
		return false
	}
	for _, tag := range acc.Tags {
		if strings.EqualFold(tag, "jio") {
			return false
		}
	}
	if snap != nil {
		if snap.ProChannelTier == model.ProChannelPromoGemini {
			return false
		}
		if len(snap.Groups) > 0 {
			hasClaudeGroup := false
			for _, g := range snap.Groups {
				if strings.EqualFold(g.Family, "claude") {
					hasClaudeGroup = true
					break
				}
			}
			if !hasClaudeGroup {
				return false
			}
		}
	}
	return true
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
	minPercent := relayCfg.CandidateMinPercent
	if minPercent < 1 {
		minPercent = 5
	}
	relayCfg.CandidateMinPercent = minPercent
	relayCfg.ExcludedAccountIDs = model.NormalizeRelayExcludedAccountIDs(relayCfg.ExcludedAccountIDs, accounts)

	strategy := relayCfg.Strategy
	if strategy == "" {
		strategy = model.StrategyFailoverRelay
	}
	allowRelaxed := strategy == model.StrategyStickySession || strategy == model.StrategyRoundRobin

	if len(accounts) == 1 {
		acc := accounts[0]
		var snap *model.AccountQuotaSnapshot
		if len(quotas) > 0 {
			if s, ok := quotas[acc.ID]; ok {
				snap = &s
			} else {
				return false
			}
		}
		if acc.Status != model.AccountStatusActive && acc.Status != "" {
			return false
		}
		if !pool.HasUsableCredential(acc) || pool.CredentialExpired(acc, snap) {
			return false
		}
		if snap != nil && (snap.IsForbidden || snap.IsError) {
			return false
		}
		if fam == "gemini" && acc.GeminiStatus == model.ProviderStatusRestricted {
			return false
		}
		if fam == "claude" && !canAccountServeClaudeFamily(acc, snap) {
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
		if pool.IsEligibleForWeeklyResetSelection(&snap, fam, minPercent, nowSec) {
			return true
		}
		if pool.FamilyWeeklyQuota(&snap, fam) == nil && !pool.IsAccountBelowThreshold(&snap, fam, minPercent) {
			return true
		}
	}
	return false
}

// strategyDisplayName 返回调度策略的标准中文名称。
func strategyDisplayName(s model.AccountSelectionStrategy) string {
	switch s {
	case model.StrategyFailoverRelay:
		return "故障转移"
	case model.StrategyResetFirst:
		return "重置优先"
	case model.StrategyStickySession:
		return "粘性会话"
	case model.StrategyRoundRobin:
		return "负载均衡"
	default:
		if s == "" {
			return "故障转移"
		}
		return string(s)
	}
}

func suspendedReasonDisplayName(reason string) string {
	switch reason {
	case model.SuspendedReasonRateLimited:
		return "官方限流"
	case model.SuspendedReasonQuotaLow:
		return "额度告急"
	case model.SuspendedReasonPreemptive:
		return "待命中"
	default:
		return reason
	}
}

func formatTrayToolTip(
	running bool,
	port int,
	inFlight int,
	relayEnabled bool,
	strategyLabel string,
	primaryEmail string,
	_ bool,
	_ string,
	rateLimitedBlocked bool,
	accountCount int,
	metrics ...model.TodayTrayMetrics,
) string {
	if !running || port <= 0 {
		return "Antigravity Studio · 代理未就绪"
	}

	var base string
	if !relayEnabled {
		if primaryEmail != "" {
			base = fmt.Sprintf("Antigravity Studio · 调度已关闭 (%s)", primaryEmail)
		} else {
			base = "Antigravity Studio · 调度已关闭"
		}
	} else if accountCount > 1 {
		base = fmt.Sprintf("Antigravity Studio · %s (%d 个账号)", strategyLabel, accountCount)
	} else if primaryEmail != "" {
		base = fmt.Sprintf("Antigravity Studio · %s (%s)", strategyLabel, primaryEmail)
	} else {
		base = fmt.Sprintf("Antigravity Studio · %s", strategyLabel)
	}

	if inFlight > 0 {
		base += fmt.Sprintf(" · %d 个会话", inFlight)
	} else if rateLimitedBlocked {
		base += " · 429 冷却中"
	}

	if len(metrics) > 0 {
		m := metrics[0]
		if m.AvgLatencySec > 0 {
			base += fmt.Sprintf(" · 耗时 %.2fs", m.AvgLatencySec)
		}
		if m.AvgTPS > 0 {
			base += fmt.Sprintf(" · TPS %.1f", m.AvgTPS)
		}
		if m.LatestModel != "" {
			clean := cleanModelDisplayName(m.LatestModel)
			if clean != "" {
				base += fmt.Sprintf(" · %s", clean)
			}
		}
	}

	return base
}
