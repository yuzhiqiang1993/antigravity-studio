package service

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

const (
	// hudBgTaskLogStaleMs 后台任务日志文件存在时的静默保活窗口（20 分钟无输出判失效）。
	hudBgTaskLogStaleMs = 20 * 60 * 1000
	// hudBgTaskNoLogMaxAgeMs 后台任务日志文件缺失时的保守存活窗口（15 分钟）。
	hudBgTaskNoLogMaxAgeMs = 15 * 60 * 1000
	// hudBgTaskHardMaxAgeMs 后台任务绝对硬上限（4 小时），防异常泄漏进程长期霸占中枢。
	hudBgTaskHardMaxAgeMs = 4 * 60 * 60 * 1000
	// hudBgTaskDirectTurnSkewMs 判定代理轮次之后是否出现直连新用户输入的宽容时间窗（15 秒）。
	hudBgTaskDirectTurnSkewMs = 15 * 1000
)

type backgroundTaskSummary struct {
	Count               int
	EarliestStartedAtMs int64
	ActionTarget        string
	SourceType          model.SessionSourceType
	DBPath              string
}

func isLocalExecutionActionKind(kind string) bool {
	return kind == "local_tool" || kind == "background_task"
}

func loadSummaryStatesForBackgroundTasks(s *StudioService) (map[string]session.SummaryDBConversationState, bool) {
	if s == nil {
		return nil, false
	}
	return session.LoadMergedSummaryStatesWithCapabilities(sessionRootDirs(sessionRoots(s)))
}

func readSessionDBBackgroundTasks(
	s *StudioService,
	convID string,
) ([]session.SessionDBBackgroundTask, model.SessionSourceType, string, bool) {
	if s == nil || convID == "" {
		return nil, "", "", false
	}
	var (
		bestTasks  []session.SessionDBBackgroundTask
		bestSrc    model.SessionSourceType
		bestPath   string
		bestLatest int64
		bestIdx    int64
	)
	for _, root := range sessionRoots(s) {
		if root.rootDir == "" {
			continue
		}
		dbPath := session.ConversationDBPath(root.rootDir, convID)
		tasks, ok := session.ReadSessionDBBackgroundTasks(dbPath)
		if !ok || len(tasks) == 0 {
			continue
		}
		var latestStart, maxIdx int64
		for _, t := range tasks {
			if t.StartedAtMs > latestStart {
				latestStart = t.StartedAtMs
			}
			if t.StepIndex > maxIdx {
				maxIdx = t.StepIndex
			}
		}
		if len(bestTasks) == 0 || latestStart > bestLatest || (latestStart == bestLatest && maxIdx > bestIdx) {
			bestTasks = tasks
			bestSrc = root.sourceType
			bestPath = dbPath
			bestLatest = latestStart
			bestIdx = maxIdx
		}
	}
	if len(bestTasks) == 0 {
		return nil, "", "", false
	}
	return bestTasks, bestSrc, bestPath, true
}

func findValidBackgroundTasks(
	s *StudioService,
	convID string,
	nowMs int64,
	summaryStates map[string]session.SummaryDBConversationState,
	hasNotIdleCap bool,
) ([]session.SessionDBBackgroundTask, model.SessionSourceType, string, bool) {
	if s == nil || convID == "" {
		return nil, "", "", false
	}
	if row, exists := summaryStates[convID]; exists {
		if row.Killed {
			return nil, "", "", false
		}
		if hasNotIdleCap && !row.NotFullyIdle && !session.IsSummaryRunStatusRunning(row.Status) {
			return nil, "", "", false
		}
	} else if hasNotIdleCap {
		return nil, "", "", false
	}

	rawTasks, srcType, dbPath, ok := readSessionDBBackgroundTasks(s, convID)
	if !ok || len(rawTasks) == 0 {
		return nil, "", "", false
	}

	valid := make([]session.SessionDBBackgroundTask, 0, len(rawTasks))
	for _, t := range rawTasks {
		if isBackgroundTaskFresh(t, nowMs) {
			valid = append(valid, t)
		}
	}
	if len(valid) == 0 {
		return nil, "", "", false
	}
	return valid, srcType, dbPath, true
}

func findValidBackgroundTasksSummary(s *StudioService, convID string, nowMs int64) (backgroundTaskSummary, bool) {
	summaryStates, hasNotIdleCap := loadSummaryStatesForBackgroundTasks(s)
	tasks, srcType, dbPath, ok := findValidBackgroundTasks(s, convID, nowMs, summaryStates, hasNotIdleCap)
	if !ok || len(tasks) == 0 {
		return backgroundTaskSummary{}, false
	}
	return summarizeBackgroundTasks(tasks, srcType, dbPath), true
}

func isBackgroundTaskFresh(t session.SessionDBBackgroundTask, nowMs int64) bool {
	if t.StartedAtMs <= 0 || t.StartedAtMs > nowMs+10_000 || nowMs-t.StartedAtMs > hudBgTaskHardMaxAgeMs {
		return false
	}
	freshMs := max(t.BackgroundedAtMs, t.StartedAtMs)
	if t.LogPath != "" {
		if info, err := os.Stat(t.LogPath); err == nil && !info.IsDir() {
			if modMs := info.ModTime().UnixMilli(); modMs > freshMs {
				freshMs = modMs
			}
			return nowMs-freshMs <= hudBgTaskLogStaleMs
		}
	}
	return nowMs-freshMs <= hudBgTaskNoLogMaxAgeMs
}

func filterGatewayBackgroundTasks(tasks []session.SessionDBBackgroundTask, lastTurnEndMs int64) []session.SessionDBBackgroundTask {
	if len(tasks) == 0 || lastTurnEndMs <= 0 {
		return tasks
	}
	filtered := make([]session.SessionDBBackgroundTask, 0, len(tasks))
	for _, t := range tasks {
		// 若该后台任务所属的 USER_INPUT 轮次晚于最近一条代理记录结束 15 秒以上，说明其由直连新轮次发起。
		if t.TurnStartedAtMs > 0 && t.TurnStartedAtMs > lastTurnEndMs+hudBgTaskDirectTurnSkewMs {
			continue
		}
		filtered = append(filtered, t)
	}
	return filtered
}

func summarizeBackgroundTasks(
	tasks []session.SessionDBBackgroundTask,
	srcType model.SessionSourceType,
	dbPath string,
) backgroundTaskSummary {
	if len(tasks) == 0 {
		return backgroundTaskSummary{}
	}
	var (
		earliest int64
		primary  session.SessionDBBackgroundTask
	)
	for i, t := range tasks {
		if t.StartedAtMs > 0 && (earliest == 0 || t.StartedAtMs < earliest) {
			earliest = t.StartedAtMs
		}
		if i == 0 || t.StepIndex > primary.StepIndex {
			primary = t
		}
	}
	target := formatSingleBackgroundTaskTarget(primary)
	if len(tasks) > 1 && target != "" {
		target = target + " (+" + strconv.Itoa(len(tasks)-1) + ")"
	}
	return backgroundTaskSummary{
		Count:               len(tasks),
		EarliestStartedAtMs: earliest,
		ActionTarget:        target,
		SourceType:          srcType,
		DBPath:              dbPath,
	}
}

func formatSingleBackgroundTaskTarget(t session.SessionDBBackgroundTask) string {
	raw := strings.TrimSpace(t.ToolSummary)
	if raw == "" {
		raw = strings.TrimSpace(t.Command)
	}
	if raw == "" {
		return ""
	}
	if idx := strings.IndexAny(raw, "\r\n"); idx >= 0 {
		raw = strings.TrimSpace(raw[:idx])
	}
	raw = strings.Join(strings.Fields(raw), " ")
	runes := []rune(raw)
	if len(runes) > 48 {
		return strings.TrimSpace(string(runes[:47])) + "…"
	}
	return raw
}

func buildLocalBackgroundTopologyNode(
	s *StudioService,
	cand *localSessionCandidate,
	summary backgroundTaskSummary,
	sourceHost, clientName string,
	nowMs int64,
) model.ActiveSessionNodeState {
	modelID, ctxTokens, isSub, quotaBadge := resolveLocalCandidateNodeMeta(s, cand, summary.DBPath)
	elapsedSec := int(max(0, nowMs-summary.EarliestStartedAtMs) / 1000)

	return model.ActiveSessionNodeState{
		SessionAttribution: model.SessionAttribution{
			RequestedModelID:   firstNonEmpty(cand.requestedModelID, modelID),
			RuntimeModelID:     firstNonEmpty(cand.runtimeModelID, modelID),
			UpstreamModelID:    firstNonEmpty(cand.upstreamModelID, modelID),
			ResponseModelID:    cand.responseModelID,
			RoutingStrategy:    cand.routingStrategy,
			DecisionReasonCode: cand.decisionReasonCode,
			DecisionReason:     cand.decisionReason,
			HostAccountEmail:   cand.hostAccountEmail,
			ProviderName:       cand.providerName,
			IsRelayed:          cand.isRelayed,
			StatusCode:         200,
		},
		SessionID:           cand.convID,
		SourceHost:          sourceHost,
		ClientSourceName:    clientName,
		AccountEmail:        cand.accountEmail,
		AccountID:           cand.accountID,
		IsOfficial:          cand.isOfficial,
		ModelName:           modelID,
		QuotaBadgeText:      quotaBadge,
		ElapsedSeconds:      elapsedSec,
		TokenCount:          0,
		ContextTokens:       ctxTokens,
		FlowPhase:           model.PhaseStreamingBack,
		ActionKind:          "background_task",
		ActionLabel:         model.FormatBackgroundTaskLabelForLang(summary.Count, "zh-CN"),
		ToolCallName:        "",
		ActionTarget:        summary.ActionTarget,
		BackgroundTaskCount: summary.Count,
		ExitAlpha:           1.0,
		IsRetiring:          false,
		IsSubagent:          isSub,
		RequestID:           fmt.Sprintf("local_bg_%s", cand.convID),
	}
}

func mergeNotFullyIdleCandidates(
	s *StudioService,
	base []localSessionCandidate,
	summaryStates map[string]session.SummaryDBConversationState,
) []localSessionCandidate {
	if s == nil || s.activityStore == nil || len(summaryStates) == 0 {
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
		norm, ok := normalizeHUDConversationID(cid)
		if !ok || norm == "" || inBase[norm] {
			continue
		}
		missing = append(missing, norm)
	}
	if len(missing) == 0 {
		return base
	}
	sort.Strings(missing)
	summaryKey := strings.Join(missing, ",")
	currentVer := s.activityStore.Version()

	s.hud.localStepMu.Lock()
	c := &s.hud.localStepCache
	if c.extraSummaryKey == summaryKey && c.extraActivityVer == currentVer {
		extra := append([]localSessionCandidate(nil), c.extraCandidates...)
		s.hud.localStepMu.Unlock()
		if len(extra) == 0 {
			return base
		}
		return append(append([]localSessionCandidate(nil), base...), extra...)
	}
	s.hud.localStepMu.Unlock()

	ctx, cancel := context.WithTimeout(s.operationContext(), 200*time.Millisecond)
	rows, err := s.activityStore.ListLatestLocalStepCandidatesBySessions(ctx, missing)
	cancel()
	if err != nil {
		return base
	}

	extra := make([]localSessionCandidate, 0, len(rows))
	for _, row := range rows {
		if _, cand, ok := localCandidateFromActivityRow(row); ok {
			extra = append(extra, cand)
		}
	}

	s.hud.localStepMu.Lock()
	s.hud.localStepCache.extraActivityVer = currentVer
	s.hud.localStepCache.extraSummaryKey = summaryKey
	s.hud.localStepCache.extraCandidates = extra
	s.hud.localStepMu.Unlock()

	if len(extra) == 0 {
		return base
	}
	return append(append([]localSessionCandidate(nil), base...), extra...)
}
