package hud

import (
	"fmt"
	"os"
	"strconv"
	"strings"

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

func IsLocalExecutionActionKind(kind string) bool {
	return kind == "local_tool" || kind == "background_task"
}

func loadSummaryStatesForBackgroundTasks(s *Deps) *session.SummaryStatesSnapshot {
	if s == nil {
		return nil
	}
	return session.LoadMergedSummaryStatesSnapshot(SessionRootDirs(s.sessionRoots()))
}

func readSessionDBBackgroundTasks(
	s *Deps,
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
	for _, root := range s.sessionRoots() {
		if root.RootDir == "" {
			continue
		}
		dbPath := session.ConversationDBPath(root.RootDir, convID)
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
			bestSrc = root.SourceType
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
	s *Deps,
	convID string,
	nowMs int64,
	summarySnap *session.SummaryStatesSnapshot,
) ([]session.SessionDBBackgroundTask, model.SessionSourceType, string, bool) {
	if s == nil || convID == "" {
		return nil, "", "", false
	}
	hasNotIdleCap := summarySnap.HasNotIdleCap()
	if row, exists := summarySnap.Lookup(convID); exists {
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

func findValidBackgroundTasksSummaryWithSnap(
	s *Deps,
	convID string,
	nowMs int64,
	summarySnap *session.SummaryStatesSnapshot,
) (backgroundTaskSummary, bool) {
	tasks, srcType, dbPath, ok := findValidBackgroundTasks(s, convID, nowMs, summarySnap)
	if !ok || len(tasks) == 0 {
		return backgroundTaskSummary{}, false
	}
	return summarizeBackgroundTasks(tasks, srcType, dbPath), true
}

func FindValidBackgroundTasksSummary(s *Deps, convID string, nowMs int64) (backgroundTaskSummary, bool) {
	return findValidBackgroundTasksSummaryWithSnap(s, convID, nowMs, loadSummaryStatesForBackgroundTasks(s))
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
	s *Deps,
	cand *localSessionCandidate,
	summary backgroundTaskSummary,
	sourceHost, clientName string,
	nowMs int64,
) model.ActiveSessionNodeState {
	modelID, ctxTokens, isSub, quotaBadge := resolveLocalCandidateNodeMeta(s, cand, summary.DBPath)
	return localTopologyNode(cand, sourceHost, clientName, modelID, quotaBadge, ctxTokens, isSub, localTopologyAction{
		kind:            "background_task",
		label:           model.FormatBackgroundTaskLabelForLang(summary.Count, "zh-CN"),
		target:          summary.ActionTarget,
		backgroundCount: summary.Count,
		elapsedSec:      int(max(0, nowMs-summary.EarliestStartedAtMs) / 1000),
		requestID:       fmt.Sprintf("local_bg_%s", cand.convID),
	})
}
