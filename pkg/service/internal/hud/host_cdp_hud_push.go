package hud

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const hudPushDedupTTL = 2 * time.Second

type hudPushDedupEntry struct {
	digest   [32]byte
	pushedAt time.Time
}

func StartPushWorker(s *Deps, ctx context.Context) {
	s.HUD.EnsureChannels()
	ch := s.HUD.pushCh
	s.goTracked(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case firstID := <-ch:
				queuedIDs, hasRefreshSignal := drainHUDPushQueue(ch, firstID)
				if ctx.Err() != nil || s.CDPManager == nil || !s.CDPManager.HasActiveTargets() {
					continue
				}
				for _, convID := range queuedIDs {
					if ctx.Err() != nil {
						return
					}
					pushCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
					metrics := buildMetrics(s, pushCtx, "", convID, "", "", true)
					cancel()
					if metrics == nil {
						hasRefreshSignal = true
						continue
					}
					if payload, shouldSend := s.HUD.prepareBroadcastPayload(convID, metrics, time.Now()); shouldSend {
						s.CDPManager.BroadcastMetrics(payload)
					}
				}
				if hasRefreshSignal {
					broadcastHUDRefreshSignal(s)
				}
			}
		}
	})
}

func drainHUDPushQueue(ch <-chan string, firstID string) (queuedIDs []string, hasRefreshSignal bool) {
	queuedIDs = make([]string, 0, 4)
	seenIDs := make(map[string]struct{}, 4)
	recordQueued := func(raw string) {
		clean, ok := model.NormalizeConversationID(raw)
		if !ok || clean == "" {
			hasRefreshSignal = true
			return
		}
		if _, dup := seenIDs[clean]; !dup {
			seenIDs[clean] = struct{}{}
			queuedIDs = append(queuedIDs, clean)
		}
	}
	recordQueued(firstID)
	for {
		select {
		case nextID := <-ch:
			recordQueued(nextID)
		default:
			return queuedIDs, hasRefreshSignal
		}
	}
}

func broadcastHUDRefreshSignal(s *Deps) {
	if s.HUD != nil {
		s.HUD.clearPushDedupCache()
	}
	cfg := s.ConfigStore.ReadOnlySnapshot()
	metrics := &model.ComposerHUDMetrics{
		Language:       hudLanguage(cfg),
		RequestRefresh: true,
		OptimizeStyle:  model.PromptOptimizeStyleConcise,
		UpdatedAt:      time.Now().UnixMilli(),
	}
	applyOptimizeConfig(metrics, cfg)
	refreshPayload, err := json.Marshal(metrics)
	if err == nil {
		s.CDPManager.BroadcastMetrics(string(refreshPayload))
	}
}

func (h *Coordinator) clearPushDedupCache() {
	if h == nil {
		return
	}
	h.pushDedupMu.Lock()
	clear(h.pushDedupCache)
	h.pushDedupMu.Unlock()
}

// prepareBroadcastPayload 忽略 UpdatedAt 对比同会话连续推送快照，在短窗口内跳过重复广播；
// 需发送时单次序列化并拼回原 updated_at，避免重复 JSON 编排。
func (h *Coordinator) prepareBroadcastPayload(convID string, metrics *model.ComposerHUDMetrics, now time.Time) (string, bool) {
	if metrics == nil {
		return "", false
	}
	if h == nil || convID == "" || metrics.RequestRefresh {
		payload, err := json.Marshal(metrics)
		return string(payload), err == nil
	}
	origUpdatedAt := metrics.UpdatedAt
	metrics.UpdatedAt = 0
	normalized, err := json.Marshal(metrics)
	metrics.UpdatedAt = origUpdatedAt
	if err != nil {
		return "", false
	}
	digest := sha256.Sum256(normalized)

	h.pushDedupMu.Lock()
	if prev, ok := h.pushDedupCache[convID]; ok && prev.digest == digest && now.Sub(prev.pushedAt) < hudPushDedupTTL {
		h.pushDedupMu.Unlock()
		return "", false
	}
	h.pushDedupCache = retainBoundedCache(h.pushDedupCache, convID, maxHUDL1SessionCacheEntries)
	h.pushDedupCache[convID] = hudPushDedupEntry{digest: digest, pushedAt: now}
	h.pushDedupMu.Unlock()

	if origUpdatedAt == 0 {
		return string(normalized), true
	}
	const zeroSuffix = `,"updated_at":0}`
	if bytes.HasSuffix(normalized, []byte(zeroSuffix)) {
		out := make([]byte, 0, len(normalized)+24)
		out = append(out, normalized[:len(normalized)-len(zeroSuffix)]...)
		out = append(out, `,"updated_at":`...)
		out = strconv.AppendInt(out, origUpdatedAt, 10)
		out = append(out, '}')
		return string(out), true
	}
	payload, err := json.Marshal(metrics)
	return string(payload), err == nil
}

// NotifyActivityLogged 在网关完成并落盘一条活动日志后由应用组合根调用，异步触发 CDP HUD 指标推送。
func NotifyActivityLogged(s *Deps, record *model.ActivityLog) {
	if s == nil || record == nil {
		return
	}
	s.HUD.InvalidateLocalStepCandidates()
	if s.CDPManager == nil {
		return
	}
	if record.CompressionState != nil && isAuxiliaryHUDCompressionState(*record.CompressionState) {
		return
	}
	rawID := ""
	if record.SessionID != nil {
		rawID = *record.SessionID
	}
	if record.IsSubagent {
		extra := ""
		if record.ExtraMetadataJSON != nil {
			extra = *record.ExtraMetadataJSON
		}
		parentID, _ := ResolveParentSessionID(s, rawID, extra)
		if parentID != "" {
			s.HUD.EnqueuePush(s.CDPManager, parentID)
			return
		}
		if strings.Contains(rawID, "::") {
			return
		}
	}
	convID, ok := model.NormalizeConversationID(rawID)
	if !ok || convID == "" {
		return
	}
	s.HUD.EnqueuePush(s.CDPManager, convID)
	if record.StatusCode >= 200 && record.StatusCode < 400 &&
		record.ToolCallName != nil && strings.TrimSpace(*record.ToolCallName) != "" {
		endMs := record.Timestamp
		if record.DurationMs > 0 {
			endMs += record.DurationMs
		}
		WatchLocalStepsForConversation(s, convID, record.Timestamp, endMs)
	}
}

const hudProgressPushInterval = 110 * time.Millisecond

// 路由、动作或上下文变化必须立即推送，计量增量单独节流。
type hudInFlightDetails struct {
	reqID              string
	phase              model.SessionFlowPhase
	actionKind         string
	actionLabel        string
	bgTaskCount        int
	toolCallName       string
	actionTarget       string
	routingStrategy    string
	accountID          string
	accountEmail       string
	upstreamModelID    string
	decisionReasonCode model.SelectionReasonCode
	decisionReason     string
	quotaBadge         string
	ctxTokens          int64
}

type hudInFlightPushState struct {
	hudInFlightDetails
	ttftMs          int64
	tokenCount      int64
	tpsDeci         int64
	subagentSig     string
	subagentTokens  int64
	subagentTpsDeci int64
	pushedAt        time.Time
}

type hudGroupedInFlightSession struct {
	parent   *model.ActiveSessionNodeState
	children []*model.ActiveSessionNodeState
}

func (g *hudGroupedInFlightSession) pushState(now time.Time) hudInFlightPushState {
	state := hudInFlightPushState{pushedAt: now}
	state.subagentSig, state.subagentTokens, state.subagentTpsDeci = buildHUDInFlightSubagentDigest(g.children)
	if sess := g.parent; sess != nil {
		state.hudInFlightDetails = hudInFlightDetails{
			reqID:              sess.RequestID,
			phase:              sess.FlowPhase,
			actionKind:         sess.ActionKind,
			actionLabel:        sess.ActionLabel,
			bgTaskCount:        sess.BackgroundTaskCount,
			toolCallName:       sess.ToolCallName,
			actionTarget:       sess.ActionTarget,
			routingStrategy:    sess.RoutingStrategy,
			accountID:          sess.AccountID,
			accountEmail:       sess.AccountEmail,
			upstreamModelID:    sess.UpstreamModelID,
			decisionReasonCode: sess.DecisionReasonCode,
			decisionReason:     sess.DecisionReason,
			quotaBadge:         sess.QuotaBadgeText,
			ctxTokens:          sess.ContextTokens,
		}
		state.ttftMs = sess.TimeToFirstTokenMs
		state.tokenCount = sess.TokenCount
		state.tpsDeci = int64(math.Round(sess.TokensPerSecond * 10))
	}
	return state
}

func (next *hudInFlightPushState) shouldPush(prev *hudInFlightPushState, hasParent bool) bool {
	if prev.subagentSig != next.subagentSig {
		return true
	}
	progress := prev.subagentTokens != next.subagentTokens || prev.subagentTpsDeci != next.subagentTpsDeci
	if hasParent {
		if prev.hudInFlightDetails != next.hudInFlightDetails || (prev.ttftMs == 0 && next.ttftMs > 0) {
			return true
		}
		progress = progress || prev.tokenCount != next.tokenCount || prev.tpsDeci != next.tpsDeci
	} else if prev.reqID != "" {
		return true
	}
	return progress && next.pushedAt.Sub(prev.pushedAt) >= hudProgressPushInterval
}

func NotifyInFlightHUD(s *Deps, sessions []model.ActiveSessionNodeState) {
	if s == nil || s.CDPManager == nil || s.HUD.pushCh == nil {
		return
	}
	now := time.Now()
	grouped := groupHUDInFlightSessions(s, sessions)

	var toPush []string
	s.HUD.inFlightMu.Lock()
	if s.HUD.inFlightCache == nil {
		s.HUD.inFlightCache = make(map[string]hudInFlightPushState)
	}
	for convID, g := range grouped {
		if g.parent != nil && !g.parent.IsRetiring && !model.IsLocalExecutionActionKind(g.parent.ActionKind) {
			s.HUD.stopLocalStepWatcher(convID)
		}
		nextState := g.pushState(now)
		prev, existed := s.HUD.inFlightCache[convID]
		if existed && !nextState.shouldPush(&prev, g.parent != nil) {
			continue
		}
		s.HUD.inFlightCache[convID] = nextState
		toPush = append(toPush, convID)
	}
	for convID, prev := range s.HUD.inFlightCache {
		if _, ok := grouped[convID]; !ok {
			if prev.reqID != "" || prev.subagentSig != "" {
				toPush = append(toPush, convID)
			}
			delete(s.HUD.inFlightCache, convID)
		}
	}
	s.HUD.inFlightMu.Unlock()

	for _, convID := range toPush {
		s.HUD.EnqueuePush(s.CDPManager, convID)
	}
	for convID, g := range grouped {
		if g.parent != nil && g.parent.IsRetiring && g.parent.FlowPhase == model.PhaseCompleted &&
			strings.TrimSpace(g.parent.ToolCallName) != "" {
			nowMs := now.UnixMilli()
			WatchLocalStepsForConversation(s, convID, nowMs-int64(g.parent.ElapsedSeconds)*1000, nowMs)
		}
	}
}

func groupHUDInFlightSessions(s *Deps, sessions []model.ActiveSessionNodeState) map[string]*hudGroupedInFlightSession {
	grouped := make(map[string]*hudGroupedInFlightSession, len(sessions))
	ensureGroup := func(convID string) *hudGroupedInFlightSession {
		g, ok := grouped[convID]
		if !ok {
			g = &hudGroupedInFlightSession{}
			grouped[convID] = g
		}
		return g
	}

	for i := range sessions {
		sess := &sessions[i]
		if model.IsComposerAuxiliaryAction(sess.ActionKind) {
			continue
		}
		if sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted {
			continue
		}
		if sess.IsSubagent || strings.Contains(sess.SessionID, "::") {
			if model.IsAuxiliaryActionKind(sess.ActionKind) {
				continue
			}
			parentID, _ := ResolveParentSessionID(s, sess.SessionID, sess.ParentSessionID)
			if parentID != "" {
				g := ensureGroup(parentID)
				g.children = append(g.children, sess)
				continue
			}
			if strings.Contains(sess.SessionID, "::") {
				continue
			}
		}
		convID, ok := model.NormalizeConversationID(sess.SessionID)
		if !ok || convID == "" {
			continue
		}
		g := ensureGroup(convID)
		if g.parent == nil || (g.parent.IsRetiring && !sess.IsRetiring) {
			g.parent = sess
		}
	}
	return grouped
}

func (h *Coordinator) EnqueuePush(cdpManager *cdp.CDPManager, convID string) {
	if h == nil || cdpManager == nil || h.pushCh == nil {
		return
	}
	convID = strings.TrimSpace(convID)
	select {
	case h.pushCh <- convID:
	default:
		select {
		case <-h.pushCh:
		default:
		}
		select {
		case h.pushCh <- convID:
		default:
		}
	}
}
