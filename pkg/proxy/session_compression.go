package proxy

import (
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
)

const (
	gatewayCheckpointSubtype      = "gateway_checkpoint"
	sessionCompressionTTL         = 30 * time.Minute
	maxTrackedCompressionSessions = 512
)

type sessionContextSample struct {
	ctxTokens int64
	updatedAt time.Time
}

type pendingCompressionState struct {
	logID        string
	beforeTokens int64
	estimated    bool
	recordedAt   time.Time
}

type compressionTaskPatch struct {
	logID string
	patch map[string]any
}

// sessionCompressionTracker 记录各会话在上下文压缩前后的真实上下文 Token 变化。
type sessionCompressionTracker struct {
	mu      sync.Mutex
	lastCtx map[string]sessionContextSample
	pending map[string]*pendingCompressionState
}

func (t *sessionCompressionTracker) pruneLocked(now time.Time) {
	for sid, sample := range t.lastCtx {
		if now.Sub(sample.updatedAt) > sessionCompressionTTL {
			delete(t.lastCtx, sid)
		}
	}
	for sid, p := range t.pending {
		if p == nil || now.Sub(p.recordedAt) > sessionCompressionTTL {
			delete(t.pending, sid)
		}
	}
	for len(t.lastCtx) > maxTrackedCompressionSessions {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range t.lastCtx {
			if oldestKey == "" || v.updatedAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.updatedAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(t.lastCtx, oldestKey)
	}
	for len(t.pending) > maxTrackedCompressionSessions {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range t.pending {
			if oldestKey == "" || v.recordedAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.recordedAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(t.pending, oldestKey)
	}
}

func sseMetricsContextAndOutputTokens(metrics *sse.SSEMetrics) (ctxTokens, outputTokens int64) {
	if metrics == nil {
		return 0, 0
	}
	ctxTokens = metrics.ContextTokens()
	outputTokens = int64(metrics.OutputTokens)
	return ctxTokens, outputTokens
}

func (t *sessionCompressionTracker) record(
	metaMap map[string]any,
	logID string,
	purpose requestctx.RequestPurposeInfo,
	sessionID string,
	isAuxTask, isSubagent bool,
	metrics *sse.SSEMetrics,
	success bool,
	now time.Time,
) *compressionTaskPatch {
	if t == nil || metaMap == nil {
		return nil
	}
	ctxTokens, outputTokens := sseMetricsContextAndOutputTokens(metrics)

	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lastCtx == nil {
		t.lastCtx = make(map[string]sessionContextSample)
	}
	if t.pending == nil {
		t.pending = make(map[string]*pendingCompressionState)
	}
	t.pruneLocked(now)

	if purpose.CompressionState == requestctx.CompressionStateCompressionTask {
		t.recordCompressionTaskLocked(metaMap, logID, purpose, sessionID, ctxTokens, outputTokens, success, now)
		return nil
	}
	if !success || isAuxTask || isSubagent || sessionID == "" || ctxTokens <= 0 {
		return nil
	}
	t.lastCtx[sessionID] = sessionContextSample{ctxTokens: ctxTokens, updatedAt: now}

	pending, ok := t.pending[sessionID]
	if !ok || pending == nil {
		return nil
	}
	if now.Sub(pending.recordedAt) > sessionCompressionTTL {
		delete(t.pending, sessionID)
		return nil
	}
	if purpose.CompressionState != requestctx.CompressionStateCompressed && ctxTokens >= pending.beforeTokens {
		return nil
	}

	delete(t.pending, sessionID)
	savedTokens := max(int64(0), pending.beforeTokens-ctxTokens)
	metaMap["compression_just_happened"] = true
	metaMap["compression_before_tokens"] = pending.beforeTokens
	if pending.estimated {
		metaMap["compression_before_estimated"] = true
	}
	metaMap["compression_after_tokens"] = ctxTokens
	metaMap["compression_saved_tokens"] = savedTokens
	if pending.logID == "" {
		return nil
	}
	metaMap["compression_task_log_id"] = pending.logID
	return &compressionTaskPatch{
		logID: pending.logID,
		patch: map[string]any{
			"compression_after_tokens": ctxTokens,
			"compression_saved_tokens": savedTokens,
		},
	}
}

func (t *sessionCompressionTracker) recordCompressionTaskLocked(
	metaMap map[string]any,
	logID string,
	purpose requestctx.RequestPurposeInfo,
	sessionID string,
	ctxTokens, outputTokens int64,
	success bool,
	now time.Time,
) {
	targetSession := strings.TrimSpace(sessionID)
	if targetSession == "" {
		targetSession = strings.TrimSpace(purpose.ParentSessionID)
	}
	beforeTokens := ctxTokens
	beforeEstimated := false
	// Gateway 摘要请求只带入选片段，不能用其输入量代替压缩前主会话的水位。
	if (beforeTokens <= 0 || purpose.PurposeSubtype == gatewayCheckpointSubtype) && targetSession != "" {
		if prev, ok := t.lastCtx[targetSession]; ok && now.Sub(prev.updatedAt) <= sessionCompressionTTL && prev.ctxTokens > 0 {
			beforeTokens = prev.ctxTokens
			beforeEstimated = true
		}
	}
	if beforeTokens > 0 {
		metaMap["compression_before_tokens"] = beforeTokens
		if beforeEstimated {
			metaMap["compression_before_estimated"] = true
		}
	}
	if outputTokens > 0 {
		metaMap["compression_summary_tokens"] = outputTokens
	}
	if success && logID != "" && targetSession != "" && beforeTokens > 0 {
		t.pending[targetSession] = &pendingCompressionState{
			logID:        logID,
			beforeTokens: beforeTokens,
			estimated:    beforeEstimated,
			recordedAt:   now,
		}
	}
}

func (s *Server) applySessionCompressionMetadata(
	metaMap map[string]any,
	logID string,
	purpose requestctx.RequestPurposeInfo,
	sessionID string,
	isAuxTask, isSubagent bool,
	metrics *sse.SSEMetrics,
	success bool,
) *compressionTaskPatch {
	if s == nil {
		return nil
	}
	return s.sessionCompressions.record(
		metaMap,
		logID,
		purpose,
		sessionID,
		isAuxTask,
		isSubagent,
		metrics,
		success,
		time.Now(),
	)
}

func (s *Server) commitCompressionTaskPatch(patch *compressionTaskPatch) {
	if s == nil || s.activityStore == nil || patch == nil || patch.logID == "" || len(patch.patch) == 0 {
		return
	}
	s.activityStore.PatchExtraMetadata(patch.logID, patch.patch)
}
