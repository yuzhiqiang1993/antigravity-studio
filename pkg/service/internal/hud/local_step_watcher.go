package hud

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	localStepWatchPollInterval = 120 * time.Millisecond
	localStepWatchIdleExit     = 1600 * time.Millisecond
	localStepWatchMaxDuration  = 25 * time.Second
	maxActiveLocalStepWatchers = 8
)

// WatchLocalStepsForConversation 在工具调用轮次结束后的空窗期以 120ms 轻量探测本地步骤变更，
// 有变化时立即推送 HUD 与在途拓扑，避免短时工具（0.3s~1s）被 1.2s 前端轮询漏掉。
func WatchLocalStepsForConversation(s *Deps, convID string, lastTurnTs, lastTurnEndMs int64) {
	if s == nil || s.HUD == nil || s.Sessions == nil || s.shouldSkipAutoBackground() {
		return
	}
	cleanID, ok := model.NormalizeConversationID(convID)
	if !ok || cleanID == "" {
		return
	}
	parentCtx := s.operationContext()
	if parentCtx == nil || parentCtx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(parentCtx, localStepWatchMaxDuration)
	token, registered := s.HUD.registerLocalStepWatcher(cleanID, cancel)
	if !registered {
		cancel()
		return
	}

	s.goTracked(func() {
		defer s.HUD.unregisterLocalStepWatcher(cleanID, token)
		defer cancel()
		runLocalStepWatchLoop(s, ctx, cleanID, lastTurnTs, lastTurnEndMs)
	})
}

func (h *Coordinator) registerLocalStepWatcher(convID string, cancel context.CancelFunc) (uint64, bool) {
	if h == nil || convID == "" || cancel == nil {
		return 0, false
	}
	h.localWatchMu.Lock()
	defer h.localWatchMu.Unlock()
	if h.localWatchCancel == nil {
		h.localWatchCancel = make(map[string]context.CancelFunc, 4)
		h.localWatchSeq = make(map[string]uint64, 4)
	}
	if prev, exists := h.localWatchCancel[convID]; exists {
		prev()
	} else if len(h.localWatchCancel) >= maxActiveLocalStepWatchers {
		return 0, false
	}
	h.localWatchNext++
	token := h.localWatchNext
	h.localWatchCancel[convID] = cancel
	h.localWatchSeq[convID] = token
	return token, true
}

func (h *Coordinator) stopLocalStepWatcher(convID string) {
	if h == nil || convID == "" {
		return
	}
	h.localWatchMu.Lock()
	cancel := h.localWatchCancel[convID]
	delete(h.localWatchCancel, convID)
	delete(h.localWatchSeq, convID)
	h.localWatchMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (h *Coordinator) unregisterLocalStepWatcher(convID string, token uint64) {
	if h == nil || convID == "" || token == 0 {
		return
	}
	h.localWatchMu.Lock()
	if h.localWatchSeq[convID] == token {
		delete(h.localWatchCancel, convID)
		delete(h.localWatchSeq, convID)
	}
	h.localWatchMu.Unlock()
}

func runLocalStepWatchLoop(s *Deps, ctx context.Context, convID string, lastTurnTs, lastTurnEndMs int64) {
	ticker := time.NewTicker(localStepWatchPollInterval)
	defer ticker.Stop()

	lastSig := ""
	idleSince := time.Now()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if hasActiveGatewayRequestForConv(s, convID) {
				return
			}
			sig := currentLocalStepWatchSig(s, convID, lastTurnTs, lastTurnEndMs, now.UnixMilli())
			if sig != lastSig {
				lastSig = sig
				pushLocalStepWatchUpdate(s, convID)
			}
			if sig == "" {
				if idleSince.IsZero() {
					idleSince = now
				} else if now.Sub(idleSince) >= localStepWatchIdleExit {
					return
				}
			} else {
				idleSince = time.Time{}
			}
		}
	}
}

func hasActiveGatewayRequestForConv(s *Deps, convID string) bool {
	if s == nil || s.ProxyServer == nil {
		return false
	}
	sess := findActiveInFlightSession(s.ProxyServer, convID)
	return sess != nil && !sess.IsRetiring && !model.IsLocalExecutionActionKind(sess.ActionKind)
}

func currentLocalStepWatchSig(s *Deps, convID string, lastTurnTs, lastTurnEndMs, nowMs int64) string {
	if step, _, _, ok := FindValidLocalLiveStep(s, convID, lastTurnTs, lastTurnEndMs, true, nowMs); ok && step != nil {
		return fmt.Sprintf("step:%d:%d:%d:%s:%s", step.StepIndex, step.StepType, step.Status, strings.TrimSpace(step.ToolName), strings.TrimSpace(step.Target))
	}
	if bg, ok := FindValidBackgroundTasksSummary(s, convID, nowMs); ok && bg.Count > 0 {
		return fmt.Sprintf("bg:%d:%s", bg.Count, strings.TrimSpace(bg.ActionTarget))
	}
	return ""
}

func pushLocalStepWatchUpdate(s *Deps, convID string) {
	if s == nil {
		return
	}
	if s.HUD != nil && s.CDPManager != nil {
		s.HUD.EnqueuePush(s.CDPManager, convID)
	}
	if s.ProxyServer != nil {
		if reg := s.ProxyServer.GetInFlightRegistry(); reg != nil {
			reg.BroadcastActiveSessions()
		}
	}
}
