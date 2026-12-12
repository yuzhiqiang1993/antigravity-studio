package hud

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	// MaxLiveStepAgeMs 本地工具步骤最长有效活跃窗口（15 分钟），防止宿主异常强退遗留的未闭环步骤长期挂起。
	MaxLiveStepAgeMs = 15 * 60 * 1000
	// localCandidateCacheTTL 候选活跃会话元数据缓存有效期。
	localCandidateCacheTTL     = 800 * time.Millisecond
	localCandidateQueryTimeout = 200 * time.Millisecond
	localCandidateLimit        = 64
)

type localSessionCandidate struct {
	convID             string
	clientSource       string
	modelID            string
	requestedModelID   string
	runtimeModelID     string
	upstreamModelID    string
	responseModelID    string
	accountID          string
	accountEmail       string
	hostAccountEmail   string
	routingStrategy    string
	decisionReasonCode model.SelectionReasonCode
	decisionReason     string
	isRelayed          bool
	providerName       string
	isOfficial         bool
	isSubagent         bool
	lastTimestamp      int64
	lastDurationMs     int64
	lastToolCallName   string
	contextTokens      int64
}

type localStepCandidateCache struct {
	updatedAt        time.Time
	activityVersion  uint64
	hasSnapshot      bool
	candidates       []localSessionCandidate
	extraActivityVer uint64
	extraSummaryKey  string
	extraCandidates  []localSessionCandidate
}

func getLocalSessionCandidates(s *Deps, now time.Time) []localSessionCandidate {
	nowMs := now.UnixMilli()
	cutoffMs := nowMs - MaxLiveStepAgeMs
	var currentVer uint64
	if s.ActivityStore != nil {
		currentVer = s.ActivityStore.Version()
	}

	s.HUD.localStepMu.Lock()
	c := &s.HUD.localStepCache
	if c.hasSnapshot && (c.activityVersion == currentVer || (!c.updatedAt.IsZero() && now.Sub(c.updatedAt) < localCandidateCacheTTL)) {
		// 缓存发布后只会整体替换，筛选和复制不必占用锁。
		cached := c.candidates
		s.HUD.localStepMu.Unlock()
		out := make([]localSessionCandidate, 0, len(cached))
		for i := range cached {
			if cached[i].lastTimestamp >= cutoffMs {
				out = append(out, cached[i])
			}
		}
		return out
	}
	s.HUD.localStepMu.Unlock()

	candidates := []localSessionCandidate{}
	if s.ActivityStore != nil {
		ctx, cancel := context.WithTimeout(s.operationContext(), localCandidateQueryTimeout)
		rows, err := s.ActivityStore.ListRecentLocalStepCandidates(ctx, cutoffMs, localCandidateLimit)
		cancel()
		if err == nil {
			seen := make(map[string]bool, len(rows))
			candidates = make([]localSessionCandidate, 0, len(rows))
			for _, row := range rows {
				norm, valid, cand := parseLocalStepCandidateRow(row)
				if norm == "" || seen[norm] {
					continue
				}
				// 查询已按时间和行号倒序。最新尝试失败或限流时，也不能回退到之前的成功记录。
				seen[norm] = true
				if valid {
					candidates = append(candidates, cand)
				}
			}
		}
	}

	s.HUD.localStepMu.Lock()
	s.HUD.localStepCache.updatedAt = now
	s.HUD.localStepCache.activityVersion = currentVer
	s.HUD.localStepCache.hasSnapshot = true
	s.HUD.localStepCache.candidates = candidates
	s.HUD.localStepMu.Unlock()
	return candidates
}

func parseLocalStepCandidateRow(row store.LocalStepActivityRow) (string, bool, localSessionCandidate) {
	cid := strings.TrimSpace(row.SessionID)
	isSub := row.IsSubagent
	if _, child, found := strings.Cut(cid, "::"); found {
		cid = strings.TrimSpace(child)
		isSub = true
	}
	norm, ok := NormalizeConversationID(cid)
	if !ok || norm == "" {
		return "", false, localSessionCandidate{}
	}
	if row.StatusCode < 200 || row.StatusCode >= 400 {
		return norm, false, localSessionCandidate{}
	}
	reqModel, runModel, upModel, respModel, reasonCode, reason := parseHUDCandidateIdentity(row.ModelIdentityJSON, row.ExtraMetadataJSON)
	return norm, true, localSessionCandidate{
		convID:             norm,
		clientSource:       row.ClientSource,
		modelID:            row.ModelID,
		requestedModelID:   reqModel,
		runtimeModelID:     runModel,
		upstreamModelID:    upModel,
		responseModelID:    respModel,
		accountID:          row.RoutedAccountID,
		accountEmail:       row.RoutedAccountEmail,
		hostAccountEmail:   row.HostAccountEmail,
		routingStrategy:    row.RoutingStrategy,
		decisionReasonCode: reasonCode,
		decisionReason:     reason,
		isRelayed:          row.IsRelayed,
		providerName:       row.ProviderName,
		isOfficial:         row.IsOfficialPassthrough,
		isSubagent:         isSub,
		lastTimestamp:      row.Timestamp,
		lastDurationMs:     row.DurationMs,
		lastToolCallName:   strings.TrimSpace(row.ToolCallName),
		contextTokens:      row.ContextTokens,
	}
}

func mergeNotFullyIdleCandidates(
	s *Deps,
	base []localSessionCandidate,
	summaryStates map[string]session.SummaryDBConversationState,
) []localSessionCandidate {
	if s == nil || s.ActivityStore == nil || len(summaryStates) == 0 {
		return base
	}
	inBase := make(map[string]bool, len(base))
	for i := range base {
		inBase[base[i].convID] = true
	}
	var missing []string
	for cid, row := range summaryStates {
		if row.Killed || !row.NotFullyIdle {
			continue
		}
		norm, ok := NormalizeConversationID(cid)
		if !ok || norm == "" || inBase[norm] {
			continue
		}
		missing = append(missing, norm)
	}
	if len(missing) == 0 {
		return base
	}
	slices.Sort(missing)
	summaryKey := strings.Join(missing, ",")
	currentVer := s.ActivityStore.Version()

	s.HUD.localStepMu.Lock()
	c := &s.HUD.localStepCache
	if c.extraSummaryKey == summaryKey && c.extraActivityVer == currentVer {
		extra := c.extraCandidates
		s.HUD.localStepMu.Unlock()
		if len(extra) == 0 {
			return base
		}
		return slices.Concat(base, extra)
	}
	s.HUD.localStepMu.Unlock()

	ctx, cancel := context.WithTimeout(s.operationContext(), localCandidateQueryTimeout)
	rows, err := s.ActivityStore.ListLatestLocalStepCandidatesBySessions(ctx, missing)
	cancel()
	if err != nil {
		return base
	}

	extra := make([]localSessionCandidate, 0, len(rows))
	for _, row := range rows {
		if _, ok, cand := parseLocalStepCandidateRow(row); ok {
			extra = append(extra, cand)
		}
	}

	s.HUD.localStepMu.Lock()
	s.HUD.localStepCache.extraActivityVer = currentVer
	s.HUD.localStepCache.extraSummaryKey = summaryKey
	s.HUD.localStepCache.extraCandidates = extra
	s.HUD.localStepMu.Unlock()

	if len(extra) == 0 {
		return base
	}
	return slices.Concat(base, extra)
}
