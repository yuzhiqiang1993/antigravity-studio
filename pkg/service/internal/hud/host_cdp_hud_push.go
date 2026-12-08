package hud

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// NotifyActivityLogged 在网关完成并落盘一条活动日志后由应用组合根调用，异步触发 CDP HUD 指标推送（不暴露为 MyGo RPC）。
func NotifyActivityLogged(s *Deps, record *model.ActivityLog) {
	if s == nil {
		return
	}
	notifyActivityLogged(s, record)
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
				queuedIDs := make([]string, 0, 4)
				seenIDs := make(map[string]struct{}, 4)
				hasRefreshSignal := false
				recordQueued := func(raw string) {
					clean, ok := NormalizeConversationID(raw)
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
			drainLoop:
				for {
					select {
					case nextID := <-ch:
						recordQueued(nextID)
					default:
						break drainLoop
					}
				}
				if ctx.Err() != nil || s.CDPManager == nil || !s.CDPManager.HasActiveTargets() {
					continue
				}
				if len(queuedIDs) == 0 {
					if hasRefreshSignal {
						broadcastHUDRefreshSignal(s)
					}
					continue
				}
				for _, convID := range queuedIDs {
					if ctx.Err() != nil {
						return
					}
					pushCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
					if findActiveInFlightSession(s.ProxyServer, convID) == nil && isHUDHostDirect(s, pushCtx, "", convID) {
						cancel()
						hasRefreshSignal = true
						continue
					}
					metrics := BuildMetrics(s, pushCtx, "", convID, "", "")
					cancel()
					if metrics == nil {
						continue
					}
					if payload, err := json.Marshal(metrics); err == nil {
						s.CDPManager.BroadcastMetrics(string(payload))
					}
				}
				if hasRefreshSignal {
					broadcastHUDRefreshSignal(s)
				}
			}
		}
	})
}

func broadcastHUDRefreshSignal(s *Deps) {
	refreshPayload, err := json.Marshal(&model.ComposerHUDMetrics{
		Language:       CurrentLanguage(s.ConfigStore),
		RequestRefresh: true,
		OptimizeStyle:  model.PromptOptimizeStyleConcise,
		OptimizeModel:  CurrentOptimizeModel(s.ConfigStore),
		UpdatedAt:      time.Now().UnixMilli(),
	})
	if err == nil {
		s.CDPManager.BroadcastMetrics(string(refreshPayload))
	}
}

func notifyActivityLogged(s *Deps, record *model.ActivityLog) {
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
	convID, ok := NormalizeConversationID(rawID)
	if !ok || convID == "" {
		return
	}
	s.HUD.EnqueuePush(s.CDPManager, convID)
}

type hudInFlightPushState struct {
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
	ttftMs             int64
	ctxTokens          int64
	tokenCount         int64
	tpsDeci            int64
	subagentSig        string
	subagentTokens     int64
	subagentTpsDeci    int64
	pushedAt           time.Time
}

type hudGroupedInFlightSession struct {
	parent   *model.ActiveSessionNodeState
	children []*model.ActiveSessionNodeState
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
		subSig, subTok, subTpsDeci := buildHUDInFlightSubagentDigest(g.children)
		prev, existed := s.HUD.inFlightCache[convID]

		nextState := hudInFlightPushState{
			subagentSig:     subSig,
			subagentTokens:  subTok,
			subagentTpsDeci: subTpsDeci,
			pushedAt:        now,
		}
		immediate := !existed || prev.subagentSig != subSig
		throttledDelta := (prev.subagentTokens != subTok || prev.subagentTpsDeci != subTpsDeci) &&
			now.Sub(prev.pushedAt) >= 110*time.Millisecond

		if sess := g.parent; sess != nil {
			tpsDeci := int64(math.Round(sess.TokensPerSecond * 10))
			if prev.reqID != sess.RequestID ||
				prev.phase != sess.FlowPhase ||
				prev.actionKind != sess.ActionKind ||
				prev.actionLabel != sess.ActionLabel ||
				prev.bgTaskCount != sess.BackgroundTaskCount ||
				prev.toolCallName != sess.ToolCallName ||
				prev.actionTarget != sess.ActionTarget ||
				prev.routingStrategy != sess.RoutingStrategy ||
				prev.accountID != sess.AccountID ||
				prev.accountEmail != sess.AccountEmail ||
				prev.upstreamModelID != sess.UpstreamModelID ||
				prev.decisionReasonCode != sess.DecisionReasonCode ||
				prev.decisionReason != sess.DecisionReason ||
				prev.quotaBadge != sess.QuotaBadgeText ||
				(prev.ttftMs == 0 && sess.TimeToFirstTokenMs > 0) ||
				prev.ctxTokens != sess.ContextTokens {
				immediate = true
			}
			if (prev.tokenCount != sess.TokenCount || prev.tpsDeci != tpsDeci) &&
				now.Sub(prev.pushedAt) >= 110*time.Millisecond {
				throttledDelta = true
			}
			nextState.reqID = sess.RequestID
			nextState.phase = sess.FlowPhase
			nextState.actionKind = sess.ActionKind
			nextState.actionLabel = sess.ActionLabel
			nextState.bgTaskCount = sess.BackgroundTaskCount
			nextState.toolCallName = sess.ToolCallName
			nextState.actionTarget = sess.ActionTarget
			nextState.routingStrategy = sess.RoutingStrategy
			nextState.accountID = sess.AccountID
			nextState.accountEmail = sess.AccountEmail
			nextState.upstreamModelID = sess.UpstreamModelID
			nextState.decisionReasonCode = sess.DecisionReasonCode
			nextState.decisionReason = sess.DecisionReason
			nextState.quotaBadge = sess.QuotaBadgeText
			nextState.ttftMs = sess.TimeToFirstTokenMs
			nextState.ctxTokens = sess.ContextTokens
			nextState.tokenCount = sess.TokenCount
			nextState.tpsDeci = tpsDeci
		} else if prev.reqID != "" {
			immediate = true
		}

		if !immediate && !throttledDelta {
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
		if sess.ActionKind == "prompt_optimize" || sess.ActionKind == "title_generation" {
			continue
		}
		if sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted {
			continue
		}
		if sess.IsSubagent || strings.Contains(sess.SessionID, "::") {
			if model.IsAuxiliaryActionKind(sess.ActionKind) {
				continue
			}
			parentID, _ := ResolveParentSessionID(s, sess.SessionID, "")
			if parentID != "" {
				g := ensureGroup(parentID)
				g.children = append(g.children, sess)
				continue
			}
			if strings.Contains(sess.SessionID, "::") {
				continue
			}
		}
		convID, ok := NormalizeConversationID(sess.SessionID)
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
