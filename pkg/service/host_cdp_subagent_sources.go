package service

import (
	"context"
	"encoding/json"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func applyHUDSubagentDiskEntries(parsed []session.SubagentDiskEntry, ensureState func(string) *hudSubagentWorkState) {
	for _, e := range parsed {
		st := ensureState(e.ChildID)
		if st == nil {
			continue
		}
		st.diskModMs = max(st.diskModMs, e.DiskModMs)
		st.spawnStepIndex = max(st.spawnStepIndex, e.SpawnStepIndex)
		if e.SourceKind == "swarm" {
			if e.Role != "" {
				st.item.Role = e.Role
			}
			if e.TypeName != "" && st.item.TypeName == "" {
				st.item.TypeName = e.TypeName
			}
			if e.ModelID != "" && st.item.ModelID == "" {
				st.item.ModelID = e.ModelID
			}
			if st.item.SourceKind == "" {
				st.item.SourceKind = "swarm"
			}
		} else {
			if e.TypeName != "" && st.item.TypeName == "" {
				st.item.TypeName = e.TypeName
			}
			if e.Role != "" && st.item.Role == "" {
				st.item.Role = e.Role
			}
			if st.item.SourceKind == "" {
				st.item.SourceKind = "disk"
			}
		}
		if e.Killed {
			st.killed = true
			st.swarmWorking = false
		} else if e.SwarmWorking {
			st.swarmWorking = true
		}
		if e.FinishedOnDisk {
			st.finishedOnDisk = true
		}
		if e.LastErrKind != "" {
			st.lastErrKind = e.LastErrKind
			st.lastErrCode = 0
		}
	}
}

func scanHUDSubagentDiskMetadata(s *StudioService, convID string, ensureState func(string) *hudSubagentWorkState) {
	rootDirs := sessionRootDirs(sessionRoots(s))
	stamp := session.ComputeSubagentDiskStamp(rootDirs, convID, hudSubagentMaxDiskScan)
	if cached, ok := s.hud.loadSubagentDiskCache(convID, stamp); ok {
		applyHUDSubagentDiskEntries(cached, ensureState)
		return
	}
	parsed := session.ScanSubagentDiskEntries(rootDirs, convID, hudSubagentMaxDiskScan, 32)
	s.hud.storeSubagentDiskCache(convID, stamp, parsed)
	applyHUDSubagentDiskEntries(parsed, ensureState)
}

func mergeHUDSubagentSummaryStates(
	s *StudioService,
	convID string,
	ensureState func(string) *hudSubagentWorkState,
	states map[string]*hudSubagentWorkState,
) {
	summaryStates := session.LoadMergedSummarySubagentStates(sessionRootDirs(sessionRoots(s)))
	if len(summaryStates) == 0 {
		return
	}
	seedIDs := make([]string, 0, len(states))
	for cid := range states {
		seedIDs = append(seedIDs, cid)
	}
	descendants := session.CollectSummarySubagentDescendants(convID, seedIDs, summaryStates, 8)
	for cid := range descendants {
		sumRow, ok := summaryStates[cid]
		if !ok {
			continue
		}
		st := ensureState(cid)
		if st == nil {
			continue
		}
		st.summaryModMs = max(st.summaryModMs, sumRow.UpdatedAtMs)
		if st.item.TypeName == "" && sumRow.AgentName != "" {
			st.item.TypeName = sumRow.AgentName
		}
		if st.item.SourceKind == "" {
			st.item.SourceKind = "disk"
		}
		if sumRow.Killed {
			st.killed = true
			st.summaryRunning = false
			st.swarmWorking = false
		} else if session.IsSummaryRunStatusRunning(sumRow.Status) {
			st.summaryRunning = true
		}
	}
}

func mergeHUDSubagentActivityLogs(
	s *StudioService,
	ctx context.Context,
	convID string,
	ensureState func(string) *hudSubagentWorkState,
) {
	if s == nil || s.activityStore == nil {
		return
	}
	actVer := s.activityStore.Version()
	rows, hit := s.hud.loadSubagentActivityCache(convID, actVer)
	if !hit {
		var err error
		rows, err = s.activityStore.ListSubagentActivities(ctx, convID, "")
		if err != nil {
			return
		}
		s.hud.storeSubagentActivityCache(convID, actVer, rows)
	}

	for _, row := range rows {
		st := ensureState(row.SessionID)
		if st == nil {
			continue
		}
		st.activityCount++
		st.lastActivityTs = max(st.lastActivityTs, row.Timestamp)
		if m := strings.TrimSpace(row.ModelID); m != "" {
			st.item.ModelID = m
		}
		if hasSubagentRowRouting(row) {
			applyActivityRowRoutingToSubagent(st, row)
		}
		if extra := parseHUDExtraSubagentMeta(row.ExtraMetadataJSON); extra.SubagentTask != "" || extra.TypeName != "" || extra.Role != "" || extra.PolicyMatch != "" {
			if st.subagentTaskHint == "" && extra.SubagentTask != "" {
				st.subagentTaskHint = extra.SubagentTask
			}
			if st.item.TypeName == "" && extra.TypeName != "" {
				st.item.TypeName = extra.TypeName
			}
			if st.item.Role == "" && extra.Role != "" {
				st.item.Role = extra.Role
			}
			if st.item.RoleBucket == "" && extra.RoleBucket != "" {
				st.item.RoleBucket = extra.RoleBucket
			}
			if extra.PolicyMatch != "" {
				st.item.PolicyMatch = extra.PolicyMatch
			}
		}
		if st.item.SourceKind == "" || st.item.SourceKind == "disk" {
			st.item.SourceKind = "gateway"
		}

		if row.StatusCode == 0 {
			st.hasPendingTurn = true
			st.lastPendingTs = row.Timestamp
			st.lastErrKind = ""
			st.lastErrCode = 0
			continue
		}

		st.hasPendingTurn = false
		isOK := row.StatusCode >= 200 && row.StatusCode < 400 && strings.TrimSpace(row.ErrorSource) == "" && strings.TrimSpace(row.ErrorMessage) == ""
		if !isOK {
			st.lastErrKind = sessionrpc.ClassifyHUDErrorStatus(row.StatusCode, row.ErrorSource, row.ErrorMessage)
			st.lastErrCode = row.StatusCode
			continue
		}

		st.lastErrKind = ""
		st.lastErrCode = 0
		inVal, outVal := row.InputTokens, row.OutputTokens
		crVal, cwVal, reasVal := row.CacheReadTokens, row.CacheWriteTokens, row.ReasoningTokens

		st.item.TotalTokens += int64(inVal) + int64(outVal) + int64(crVal) + int64(cwVal)
		st.item.EstimatedCostUsd += estimateHUDActivityCostWithIdentity(&s.pricing, row.ModelID, row.IsOfficialPassthrough, row.ModelIdentityJSON, row.ExtraMetadataJSON, inVal, outVal, crVal, cwVal, reasVal)
		if row.DurationMs > 0 {
			d := row.DurationMs
			st.item.DurationMs = &d
		}
		if row.TokensPerSecond != nil && *row.TokensPerSecond > 0 {
			v := math.Round(*row.TokensPerSecond*10) / 10
			st.item.TokensPerSecond = &v
		}
	}
}

func mergeHUDSubagentInFlight(
	s *StudioService,
	convID string,
	nowMs int64,
	lang string,
	ensureState func(string) *hudSubagentWorkState,
) int64 {
	if s == nil || s.proxyServer == nil {
		return 0
	}
	reg := s.proxyServer.GetInFlightRegistry()
	if reg == nil {
		return 0
	}
	sessions := reg.GetActiveSessions()
	var totalInFlightTokens int64
	for i := range sessions {
		sess := &sessions[i]
		if (!sess.IsSubagent && !strings.Contains(sess.SessionID, "::")) ||
			model.IsAuxiliaryActionKind(sess.ActionKind) ||
			(sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted) {
			continue
		}
		parentID, childID := resolveHUDParentSessionID(s, sess.SessionID, "")
		if parentID != convID || childID == "" {
			continue
		}
		st := ensureState(childID)
		if st == nil {
			continue
		}
		totalInFlightTokens += applyInFlightSessionToSubagentState(st, sess, reg, nowMs, lang)
	}
	return totalInFlightTokens
}

func applyInFlightSessionToSubagentState(
	st *hudSubagentWorkState,
	sess *model.ActiveSessionNodeState,
	reg *inflight.Registry,
	nowMs int64,
	lang string,
) int64 {
	modelID := model.FirstNonEmptyTrimmed(
		sess.RuntimeModelID,
		sess.UpstreamModelID,
		sess.ResponseModelID,
		sess.RequestedModelID,
		sess.ModelName,
	)
	if modelID != "" {
		st.item.ModelID = modelID
	}
	if st.item.TypeName == "" && strings.TrimSpace(sess.SubagentTypeName) != "" {
		st.item.TypeName = strings.TrimSpace(sess.SubagentTypeName)
	}
	if st.item.Role == "" && strings.TrimSpace(sess.SubagentRole) != "" {
		st.item.Role = strings.TrimSpace(sess.SubagentRole)
	}
	if st.item.RoleBucket == "" && strings.TrimSpace(sess.SubagentRoleBucket) != "" {
		st.item.RoleBucket = strings.TrimSpace(sess.SubagentRoleBucket)
	}
	if strings.TrimSpace(sess.SubagentPolicyMatch) != "" {
		st.item.PolicyMatch = strings.TrimSpace(sess.SubagentPolicyMatch)
	}
	if st.subagentTaskHint == "" && strings.TrimSpace(sess.SubagentTask) != "" {
		st.subagentTaskHint = strings.TrimSpace(sess.SubagentTask)
	}
	applyInFlightRoutingToSubagent(st, sess)
	st.item.SourceKind = "gateway"
	st.killed = false

	if sess.IsRetiring {
		if sess.TokensPerSecond > 0 {
			tps := math.Round(sess.TokensPerSecond*10) / 10
			st.item.TokensPerSecond = &tps
		}
		if sess.RequestID != "" {
			if start, end, ok := reg.GetSessionTimingMillis(sess.RequestID); ok && start > 0 && end >= start {
				d := end - start
				st.item.DurationMs = &d
			}
		}
		return 0
	}

	st.hasInFlightActive = true
	kind, label, target := model.ResolveSessionActionLabelForLang(sess, lang)
	st.item.ActionKind = kind
	st.item.ActionLabel = label
	st.item.ActionTarget = target
	if sess.TokensPerSecond > 0 {
		tps := math.Round(sess.TokensPerSecond*10) / 10
		st.item.TokensPerSecond = &tps
	}
	var startedMs int64
	if sess.RequestID != "" {
		if start, _, ok := reg.GetSessionTimingMillis(sess.RequestID); ok && start > 0 {
			startedMs = start
		}
	}
	if startedMs == 0 && sess.ElapsedSeconds > 0 {
		startedMs = nowMs - int64(sess.ElapsedSeconds)*1000
	}
	if startedMs > 0 {
		st.inFlightStartedMs = startedMs
		st.item.StartedAtMs = startedMs
		if nowMs > startedMs {
			d := nowMs - startedMs
			st.item.DurationMs = &d
		}
	}
	if sess.TokenCount > 0 {
		st.inFlightTokens += sess.TokenCount
		st.item.TotalTokens += sess.TokenCount
		return sess.TokenCount
	}
	return 0
}

func formatHUDSubagentErrorShort(classified string, statusCode int, lang string) string {
	switch classified {
	case "rate_limited":
		return model.LocalizedText(lang, "限流 (429)", "Rate Limited (429)")
	case "quota_exhausted":
		return model.LocalizedText(lang, "配额耗尽", "Quota Exhausted")
	case "context_overflow":
		return model.LocalizedText(lang, "上下文超限", "Context Limit")
	case "auth_error":
		return model.LocalizedText(lang, "鉴权失败", "Auth Failed")
	case "service_unavailable":
		return model.LocalizedText(lang, "上游繁忙", "Upstream Busy")
	case "network_error":
		return model.LocalizedText(lang, "网络中断", "Network Error")
	case "canceled":
		return model.LocalizedText(lang, "已取消", "Canceled")
	default:
		if statusCode >= 400 {
			return model.LocalizedText(lang, "请求异常", "Request Error")
		}
		return model.LocalizedText(lang, "运行异常", "Run Error")
	}
}

func hasSubagentRowRouting(row store.SubagentActivityRow) bool {
	return strings.TrimSpace(row.RoutedAccountEmail) != "" ||
		strings.TrimSpace(row.RoutedAccountID) != "" ||
		strings.TrimSpace(row.ProviderName) != "" ||
		strings.TrimSpace(row.RoutingStrategy) != ""
}

func applyActivityRowRoutingToSubagent(st *hudSubagentWorkState, row store.SubagentActivityRow) {
	if st == nil {
		return
	}
	var extraDoc hudExtraMetaPayload
	if strings.TrimSpace(row.ExtraMetadataJSON) != "" {
		_ = json.Unmarshal([]byte(row.ExtraMetadataJSON), &extraDoc)
	}
	st.accountID = strings.TrimSpace(row.RoutedAccountID)
	st.item.AccountEmail = strings.TrimSpace(row.RoutedAccountEmail)
	st.item.HostAccountEmail = strings.TrimSpace(row.HostAccountEmail)
	st.item.ProviderName = strings.TrimSpace(row.ProviderName)
	st.item.IsOfficial = row.IsOfficialPassthrough
	st.item.IsRelayed = row.IsRelayed
	st.item.Strategy = model.FirstNonEmptyTrimmed(row.RoutingStrategy, extraDoc.RoutingStrategy)
	st.reasonCode = strings.TrimSpace(extraDoc.DecisionReasonCode)
	st.rawReason = strings.TrimSpace(extraDoc.DecisionReason)
}

func applyInFlightRoutingToSubagent(st *hudSubagentWorkState, sess *model.ActiveSessionNodeState) {
	if st == nil || sess == nil {
		return
	}
	hasCarrier := strings.TrimSpace(sess.AccountEmail) != "" ||
		strings.TrimSpace(sess.AccountID) != "" ||
		strings.TrimSpace(sess.ProviderName) != "" ||
		strings.TrimSpace(sess.RoutingStrategy) != ""
	if !hasCarrier {
		return
	}
	if aid := strings.TrimSpace(sess.AccountID); aid != "" {
		st.accountID = aid
	}
	if email := strings.TrimSpace(sess.AccountEmail); email != "" {
		st.item.AccountEmail = email
	}
	if hostEmail := strings.TrimSpace(sess.HostAccountEmail); hostEmail != "" {
		st.item.HostAccountEmail = hostEmail
	}
	if prov := strings.TrimSpace(sess.ProviderName); prov != "" {
		st.item.ProviderName = prov
	}
	st.item.IsOfficial = sess.IsOfficial
	st.item.IsRelayed = sess.IsRelayed
	if strat := strings.TrimSpace(sess.RoutingStrategy); strat != "" {
		st.item.Strategy = strat
	}
	if rc := strings.TrimSpace(sess.DecisionReasonCode); rc != "" {
		st.reasonCode = rc
	}
	if rr := strings.TrimSpace(sess.DecisionReason); rr != "" {
		st.rawReason = rr
	}
	if qb := strings.TrimSpace(sess.QuotaBadgeText); qb != "" {
		st.item.QuotaBadge = qb
	}
}

func enrichHUDSubagentRoutingAndQuota(s *StudioService, st *hudSubagentWorkState, lang string) {
	if st == nil {
		return
	}
	hasCarrier := st.item.AccountEmail != "" || st.item.ProviderName != "" || st.item.Strategy != "" || st.accountID != ""
	if !hasCarrier {
		return
	}
	st.item.StrategyLabel = formatHUDRoutingStrategyLabel(
		st.item.Strategy,
		st.item.IsOfficial,
		st.item.ProviderName,
		st.reasonCode,
		st.rawReason,
		lang,
	)
	if s != nil {
		if q := resolveHUDQuotaBadge(s.proxyServer, st.accountID, st.item.AccountEmail, st.item.IsOfficial, st.item.ModelID); q != "" {
			st.item.QuotaBadge = localizeHUDQuotaBadge(q, lang)
			return
		}
	}
	st.item.QuotaBadge = localizeHUDQuotaBadge(st.item.QuotaBadge, lang)
}
