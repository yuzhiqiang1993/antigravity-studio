package session

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// SessionDBBackgroundTask 宿主会话库 steps 表中转入后台且仍在执行的命令任务快照。
type SessionDBBackgroundTask struct {
	StepIndex        int64
	TaskID           string
	LogPath          string
	Command          string
	ToolSummary      string
	ToolName         string
	StartedAtMs      int64
	BackgroundedAtMs int64
	TurnStartedAtMs  int64
	IsDaemon         bool
}

// ReadSessionDBBackgroundTasks 轻量读取会话物理库中仍在运行的非守护后台任务列表（与活步骤共用 .db/.db-wal 签名缓存）。
func ReadSessionDBBackgroundTasks(dbFile string) ([]SessionDBBackgroundTask, bool) {
	ConversationFilesMu.RLock()
	defer ConversationFilesMu.RUnlock()

	updatedAtMs, ok := sessionDBModTimeMillis(dbFile)
	if !ok {
		return nil, false
	}
	sig, hasSig := sessionDBFileSignature(dbFile)
	if hasSig {
		sessionDBHUDMu.Lock()
		if hudCached, hit := sessionDBHUDCache[dbFile]; hit && hudCached.sig == sig {
			tasks := cloneSessionDBBackgroundTasks(hudCached.detail.BackgroundTasks)
			sessionDBHUDMu.Unlock()
			return tasks, len(tasks) > 0
		}
		if stepCached, hit := sessionDBLiveStepCache[dbFile]; hit && stepCached.sig == sig {
			tasks := cloneSessionDBBackgroundTasks(stepCached.bgTasks)
			sessionDBHUDMu.Unlock()
			return tasks, len(tasks) > 0
		}
		sessionDBHUDMu.Unlock()
	}

	db, err := openSessionDBReadOnly(dbFile)
	if err != nil {
		return nil, false
	}
	defer db.Close()

	liveStep := querySessionDBLiveStep(db, updatedAtMs)
	bgTasks := querySessionDBBackgroundTasks(db, updatedAtMs)
	if hasSig {
		storeSessionDBLiveStepCache(dbFile, sig, liveStep, bgTasks)
	}
	return bgTasks, len(bgTasks) > 0
}

func cloneSessionDBBackgroundTasks(src []SessionDBBackgroundTask) []SessionDBBackgroundTask {
	if len(src) == 0 {
		return nil
	}
	return slices.Clone(src)
}

func querySessionDBBackgroundTasks(db *sql.DB, fallbackUpdatedMs int64) []SessionDBBackgroundTask {
	rows, err := db.Query(
		"SELECT idx, metadata, task_details FROM steps WHERE status = 2 AND step_type = 132 AND task_details IS NOT NULL AND length(task_details) > 0 ORDER BY idx DESC LIMIT 32",
	)
	if err != nil {
		// 兼容旧版宿主数据库缺少 task_details 列的情况
		return nil
	}
	defer rows.Close()

	var (
		tasks      []SessionDBBackgroundTask
		maxTaskIdx int64
	)
	for rows.Next() {
		var (
			idx      int64
			meta     []byte
			taskBlob []byte
		)
		if scanErr := rows.Scan(&idx, &meta, &taskBlob); scanErr != nil || len(taskBlob) == 0 {
			continue
		}
		toolName, _, metaStartedMs, completedMs := extractStepMetadataLiveInfo(meta)
		if completedMs > 0 {
			continue
		}
		parsed := parseBackgroundTaskDetails(taskBlob)
		if parsed.IsDaemon || isScheduledBackgroundTask(toolName, parsed.Command, parsed.ToolSummary) {
			continue
		}
		startedAtMs := metaStartedMs
		if startedAtMs <= 0 {
			startedAtMs = parsed.BackgroundedAtMs
		}
		if startedAtMs <= 0 {
			startedAtMs = fallbackUpdatedMs
		}
		parsed.StepIndex = idx
		parsed.ToolName = toolName
		parsed.StartedAtMs = startedAtMs
		tasks = append(tasks, parsed)
		if idx > maxTaskIdx {
			maxTaskIdx = idx
		}
	}
	if len(tasks) == 0 {
		return nil
	}
	populateBackgroundTaskTurnBoundaries(db, tasks, maxTaskIdx)
	return tasks
}

func populateBackgroundTaskTurnBoundaries(db *sql.DB, tasks []SessionDBBackgroundTask, maxTaskIdx int64) {
	if db == nil || len(tasks) == 0 || maxTaskIdx <= 0 {
		return
	}
	rows, err := db.Query(
		"SELECT idx, metadata FROM steps WHERE step_type = 14 AND idx < ? ORDER BY idx DESC LIMIT 64",
		maxTaskIdx,
	)
	if err != nil {
		return
	}
	defer rows.Close()

	type turnBoundary struct {
		idx       int64
		createdMs int64
	}
	var boundaries []turnBoundary
	for rows.Next() {
		var (
			idx  int64
			meta []byte
		)
		if scanErr := rows.Scan(&idx, &meta); scanErr != nil {
			continue
		}
		if createdMs := extractStepMetadataCreatedMs(meta); createdMs > 0 {
			boundaries = append(boundaries, turnBoundary{idx: idx, createdMs: createdMs})
		}
	}
	if len(boundaries) == 0 {
		return
	}
	for i := range tasks {
		for _, b := range boundaries {
			if b.idx < tasks[i].StepIndex {
				tasks[i].TurnStartedAtMs = b.createdMs
				break
			}
		}
	}
}

func parseBackgroundTaskDetails(blob []byte) SessionDBBackgroundTask {
	var out SessionDBBackgroundTask
	if len(blob) == 0 {
		return out
	}
	fields := readProtoFields(blob)
	if f1 := model.FindProtoField(fields, 1, model.WireLengthDelim); f1 != nil && len(f1.Bytes) > 0 {
		out.TaskID = strings.TrimSpace(string(f1.Bytes))
	}
	if f2 := model.FindProtoField(fields, 2, model.WireLengthDelim); f2 != nil && len(f2.Bytes) > 0 {
		out.LogPath = parseFileURIToLocalPath(string(f2.Bytes))
	}
	if f4 := model.FindProtoField(fields, 4, model.WireLengthDelim); f4 != nil && len(f4.Bytes) > 0 {
		out.Command = strings.TrimSpace(string(f4.Bytes))
	}
	if f6 := model.FindProtoField(fields, 6, model.WireVarint); f6 != nil && f6.Varint != 0 {
		out.IsDaemon = true
	}
	if f7 := model.FindProtoField(fields, 7, model.WireLengthDelim); f7 != nil && len(f7.Bytes) > 0 {
		out.ToolSummary = strings.TrimSpace(string(f7.Bytes))
	}
	if f8 := model.FindProtoField(fields, 8, model.WireLengthDelim); f8 != nil && len(f8.Bytes) > 0 {
		out.BackgroundedAtMs = parseProtoDurationMillis(f8.Bytes)
	}
	return out
}

func isScheduledBackgroundTask(toolName, command, summary string) bool {
	if strings.EqualFold(strings.TrimSpace(toolName), "schedule") {
		return true
	}
	cmdLower := strings.ToLower(strings.TrimSpace(command))
	if strings.HasPrefix(cmdLower, "cron:") || strings.HasPrefix(cmdLower, "timer:") {
		return true
	}
	sumLower := strings.ToLower(strings.TrimSpace(summary))
	return strings.HasPrefix(sumLower, "cron (") ||
		strings.HasPrefix(sumLower, "timer (") ||
		sumLower == "cron" ||
		sumLower == "timer"
}

func parseFileURIToLocalPath(rawURI string) string {
	trimmed := strings.TrimSpace(rawURI)
	if trimmed == "" || !strings.HasPrefix(strings.ToLower(trimmed), "file://") {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "file") {
		return ""
	}
	p := u.Path
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		p = "//" + u.Host + p
	}
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	if strings.TrimSpace(p) == "" {
		return ""
	}
	return filepath.FromSlash(p)
}
