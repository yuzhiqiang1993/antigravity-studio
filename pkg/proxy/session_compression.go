package proxy

import (
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

const (
	gatewayCheckpointSubtype      = "gateway_checkpoint"
	sessionCompressionTTL         = 30 * time.Minute
	maxTrackedCompressionSessions = 512
)

// SavedTokens 为零时仍需写出，与尚未观察到压缩结果区分。
type compressionMetadata struct {
	JustHappened    bool   `json:"compression_just_happened,omitempty"`
	BeforeTokens    int64  `json:"compression_before_tokens,omitempty"`
	BeforeEstimated bool   `json:"compression_before_estimated,omitempty"`
	AfterTokens     int64  `json:"compression_after_tokens,omitempty"`
	SavedTokens     *int64 `json:"compression_saved_tokens,omitempty"`
	TaskLogID       string `json:"compression_task_log_id,omitempty"`
	SummaryTokens   int64  `json:"compression_summary_tokens,omitempty"`
}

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
	patch map[string]int64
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
	meta *compressionMetadata,
	logID string,
	purpose requestctx.RequestPurposeInfo,
	sessionID string,
	isAuxTask, isSubagent bool,
	metrics *sse.SSEMetrics,
	success bool,
	now time.Time,
) *compressionTaskPatch {
	if t == nil || meta == nil {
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
		t.recordCompressionTaskLocked(meta, logID, purpose, sessionID, ctxTokens, outputTokens, success, now)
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
	meta.JustHappened = true
	meta.BeforeTokens = pending.beforeTokens
	if pending.estimated {
		meta.BeforeEstimated = true
	}
	meta.AfterTokens = ctxTokens
	meta.SavedTokens = &savedTokens
	if pending.logID == "" {
		return nil
	}
	meta.TaskLogID = pending.logID
	return &compressionTaskPatch{
		logID: pending.logID,
		patch: map[string]int64{
			"compression_after_tokens": ctxTokens,
			"compression_saved_tokens": savedTokens,
		},
	}
}

func (t *sessionCompressionTracker) recordCompressionTaskLocked(
	meta *compressionMetadata,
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
		meta.BeforeTokens = beforeTokens
		if beforeEstimated {
			meta.BeforeEstimated = true
		}
	}
	if outputTokens > 0 {
		meta.SummaryTokens = outputTokens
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
	meta *compressionMetadata,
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
		meta,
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
	s.activityStore.PatchCompressionTokens(patch.logID, patch.patch)
}
