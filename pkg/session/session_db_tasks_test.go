package session

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func encodeTestVarint(buf []byte, v uint64) []byte {
	for v >= 0x80 {
		buf = append(buf, byte(v)|0x80)
		v >>= 7
	}
	return append(buf, byte(v))
}

func encodeTestProtoVarint(buf []byte, field int, v uint64) []byte {
	buf = encodeTestVarint(buf, uint64(field<<3))
	return encodeTestVarint(buf, v)
}

func encodeTestProtoBytes(buf []byte, field int, data []byte) []byte {
	buf = encodeTestVarint(buf, uint64((field<<3)|2))
	buf = encodeTestVarint(buf, uint64(len(data)))
	return append(buf, data...)
}

func encodeTestProtoTimestamp(ms int64) []byte {
	var b []byte
	b = encodeTestProtoVarint(b, 1, uint64(ms/1000))
	b = encodeTestProtoVarint(b, 2, uint64((ms%1000)*1_000_000))
	return b
}

func TestReadSessionDBBackgroundTasksAndFilters(t *testing.T) {
	dir := t.TempDir()

	// 1. 兼容缺少 task_details 列的旧库
	legacyDB := filepath.Join(dir, "legacy.db")
	db, err := sql.Open("sqlite", legacyDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO steps VALUES (1, 132, 2, NULL)`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if tasks, ok := ReadSessionDBBackgroundTasks(legacyDB); ok || len(tasks) != 0 {
		t.Fatalf("expected legacy db without task_details to return empty, got %+v (%v)", tasks, ok)
	}

	// 2. 含正常后台任务（后跟 step_type=15 回复）、IsDaemon、schedule 与 completedMs>0 的混合步骤
	dbPath := filepath.Join(dir, "conv.db")
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB, task_details BLOB)`); err != nil {
		t.Fatal(err)
	}

	nowMs := time.Now().UnixMilli()
	userTurnMs := nowMs - 30_000
	cmdStartMs := nowMs - 20_000
	bgAtMs := nowMs - 10_000
	logFile := filepath.Join(dir, "task-3.log")
	if err := os.WriteFile(logFile, []byte("building...\n"), 0644); err != nil {
		t.Fatal(err)
	}
	logURI := "file://" + filepath.ToSlash(logFile)

	makeMeta := func(toolName string, startedMs, completedMs int64) []byte {
		var meta []byte
		meta = encodeTestProtoBytes(meta, 1, encodeTestProtoTimestamp(startedMs))
		if toolName != "" {
			var tc []byte
			tc = encodeTestProtoBytes(tc, 2, []byte(toolName))
			meta = encodeTestProtoBytes(meta, 4, tc)
		}
		if completedMs > 0 {
			meta = encodeTestProtoBytes(meta, 8, encodeTestProtoTimestamp(completedMs))
		}
		meta = encodeTestProtoBytes(meta, 32, encodeTestProtoTimestamp(startedMs))
		return meta
	}
	makeTaskDetails := func(id, uri, cmd string, isDaemon bool, summary string, bgMs int64) []byte {
		var td []byte
		td = encodeTestProtoBytes(td, 1, []byte(id))
		td = encodeTestProtoBytes(td, 2, []byte(uri))
		td = encodeTestProtoBytes(td, 4, []byte(cmd))
		if isDaemon {
			td = encodeTestProtoVarint(td, 6, 1)
		}
		td = encodeTestProtoBytes(td, 7, []byte(summary))
		td = encodeTestProtoBytes(td, 8, encodeTestProtoTimestamp(bgMs))
		return td
	}

	userMeta := encodeTestProtoBytes(nil, 1, encodeTestProtoTimestamp(userTurnMs))
	rows := []struct {
		idx, st, status int
		meta, td        []byte
	}{
		{1, 14, 3, userMeta, nil},
		{2, 15, 3, nil, nil},
		{3, 132, 2, makeMeta("run_command", cmdStartMs, 0), makeTaskDetails("c/task-3", logURI, "task build", false, "Build release", bgAtMs)},
		{4, 132, 2, makeMeta("run_command", cmdStartMs, 0), makeTaskDetails("c/task-4", logURI, "npm run dev", true, "Dev server", bgAtMs)},
		{5, 132, 2, makeMeta("schedule", cmdStartMs, 0), makeTaskDetails("c/task-5", logURI, "Cron: */5 * * * *", false, "cron (every 5 minutes)", bgAtMs)},
		{6, 132, 2, makeMeta("run_command", cmdStartMs, nowMs-1000), makeTaskDetails("c/task-6", logURI, "done cmd", false, "Done cmd", bgAtMs)},
		{7, 15, 3, nil, nil}, // 转后台后的模型汇报回复
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO steps (idx, step_type, status, metadata, task_details) VALUES (?, ?, ?, ?, ?)`, r.idx, r.st, r.status, r.meta, r.td); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	// 常规尾部活步骤会被 step_type=15 阻断返回 nil
	if live, ok := ReadSessionDBLiveStep(dbPath); ok || live != nil {
		t.Fatalf("expected ReadSessionDBLiveStep nil after step_type=15 reply, got %+v", live)
	}

	tasks, ok := ReadSessionDBBackgroundTasks(dbPath)
	if !ok || len(tasks) != 1 {
		t.Fatalf("expected exactly 1 valid background task, got ok=%v tasks=%+v", ok, tasks)
	}
	got := tasks[0]
	if got.StepIndex != 3 || got.ToolSummary != "Build release" || got.LogPath != logFile || got.TurnStartedAtMs != userTurnMs || got.StartedAtMs != cmdStartMs {
		t.Fatalf("unexpected background task: %+v (want log=%q turn=%d start=%d)", got, logFile, userTurnMs, cmdStartMs)
	}
}

func TestLoadMergedSummaryStatesIncludesNotFullyIdle(t *testing.T) {
	rootDir := t.TempDir()
	createSummaryDBFixture(t, rootDir, `
		CREATE TABLE conversation_summaries (
			conversation_id TEXT PRIMARY KEY,
			parent_conversation_id TEXT DEFAULT '',
			status TEXT DEFAULT '',
			not_fully_idle INTEGER DEFAULT 0,
			killed INTEGER DEFAULT 0,
			agent_name TEXT DEFAULT '',
			last_modified_time TEXT DEFAULT ''
		)
	`,
		`INSERT INTO conversation_summaries VALUES ('conv-bg-idle', '', 'CASCADE_RUN_STATUS_IDLE', 1, 0, '', '2026-11-26T10:00:00Z')`,
		`INSERT INTO conversation_summaries VALUES ('conv-normal-idle', '', 'CASCADE_RUN_STATUS_IDLE', 0, 0, '', '2026-11-26T10:00:00Z')`,
	)

	states, hasNotIdleCap := LoadMergedSummaryStatesWithCapabilities([]string{rootDir})
	if !hasNotIdleCap {
		t.Fatal("expected hasNotIdleCap=true")
	}
	if row, ok := states["conv-bg-idle"]; !ok || !row.NotFullyIdle {
		t.Fatalf("expected conv-bg-idle with NotFullyIdle=true, got %+v", states)
	}
	if _, ok := states["conv-normal-idle"]; ok {
		t.Fatalf("expected normal idle session excluded, got %+v", states)
	}

	delete(states, "conv-bg-idle")
	single, ok := ReadSummaryDBSubagentStates(filepath.Join(rootDir, "conversation_summaries.db"))
	if !ok || !single["conv-bg-idle"].NotFullyIdle {
		t.Fatalf("editing the merged result affected the cached state: %+v", single)
	}
	delete(single, "conv-bg-idle")
	again, hasNotIdleCap := LoadMergedSummaryStatesWithCapabilities([]string{rootDir})
	if !hasNotIdleCap || !again["conv-bg-idle"].NotFullyIdle {
		t.Fatalf("editing the single-DB result affected the cached state: %+v", again)
	}
}
