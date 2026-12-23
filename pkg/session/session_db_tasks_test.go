package session

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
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
	r := NewReader()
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
	if tasks, ok := r.ReadSessionDBBackgroundTasks(legacyDB); ok || len(tasks) != 0 {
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
	if live, ok := r.ReadSessionDBLiveStep(dbPath); ok || live != nil {
		t.Fatalf("expected r.ReadSessionDBLiveStep nil after step_type=15 reply, got %+v", live)
	}

	tasks, ok := r.ReadSessionDBBackgroundTasks(dbPath)
	if !ok || len(tasks) != 1 {
		t.Fatalf("expected exactly 1 valid background task, got ok=%v tasks=%+v", ok, tasks)
	}
	got := tasks[0]
	if got.StepIndex != 3 || got.ToolSummary != "Build release" || got.LogPath != logFile || got.TurnStartedAtMs != userTurnMs || got.StartedAtMs != cmdStartMs {
		t.Fatalf("unexpected background task: %+v (want log=%q turn=%d start=%d)", got, logFile, userTurnMs, cmdStartMs)
	}
}

func TestLoadMergedSummaryStatesIncludesNotFullyIdle(t *testing.T) {
	r := NewReader()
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

	states, hasNotIdleCap := r.LoadMergedSummaryStatesWithCapabilities([]string{rootDir})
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
	single, ok := r.ReadSummaryDBSubagentStates(filepath.Join(rootDir, "conversation_summaries.db"))
	if !ok || !single["conv-bg-idle"].NotFullyIdle {
		t.Fatalf("editing the merged result affected the cached state: %+v", single)
	}
	delete(single, "conv-bg-idle")
	again, hasNotIdleCap := r.LoadMergedSummaryStatesWithCapabilities([]string{rootDir})
	if !hasNotIdleCap || !again["conv-bg-idle"].NotFullyIdle {
		t.Fatalf("editing the single-DB result affected the cached state: %+v", again)
	}
}

func encodeTestGenMetadataBlob(modelID string, inputTokens, outputTokens uint64) []byte {
	var usage []byte
	usage = encodeTestProtoVarint(usage, 2, inputTokens)
	usage = encodeTestProtoVarint(usage, 10, outputTokens)
	var chat []byte
	chat = encodeTestProtoBytes(chat, 19, []byte(modelID))
	chat = encodeTestProtoBytes(chat, 4, usage)
	return encodeTestProtoBytes(nil, 1, chat)
}

func TestSessionDBHUDLargeWALCooldownAndTruncationFallback(t *testing.T) {
	r := NewReader()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "wal-cooldown.db")

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return now }

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		PRAGMA journal_mode=WAL;
		CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB);
		CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO steps VALUES (1, 14, 3, NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO gen_metadata VALUES (1, ?)`, encodeTestGenMetadataBlob("gemini-3-pro", 100, 50)); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	// 1. 首次读取 + 增量追加（无 WAL 冷却，立即反映最新写入）
	d1, ok := r.ReadSessionDBHUDDetail(dbPath)
	if !ok || d1.TotalTokens != 150 || len(d1.Rows) != 1 {
		t.Fatalf("first read = %+v (ok=%v), want total=150 rows=1", d1, ok)
	}

	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO gen_metadata VALUES (2, ?)`, encodeTestGenMetadataBlob("gemini-3-pro", 200, 100)); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	// 更新 mtime 确保跨平台时间戳变化触发签名更新
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(dbPath, future, future)

	d2, ok := r.ReadSessionDBHUDDetail(dbPath)
	if !ok || d2.TotalTokens != 450 || len(d2.Rows) != 2 {
		t.Fatalf("incremental read = %+v (ok=%v), want total=450 rows=2", d2, ok)
	}

	// 保持真实大 WAL 打开，让活步骤先刷新，模拟随后发起的 HUD 请求。
	func() {
		writer, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer writer.Close()
		writer.SetMaxOpenConns(1)
		mustExec := func(_ sql.Result, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		mustExec(writer.Exec(`PRAGMA wal_autocheckpoint=0; CREATE TABLE padding (data BLOB)`))
		mustExec(writer.Exec(`INSERT INTO padding VALUES (zeroblob(?))`, sessionDBMediumWALBytes))
		mustExec(writer.Exec(`INSERT INTO steps VALUES (2, 15, 8, NULL)`))
		mustExec(writer.Exec(`INSERT INTO gen_metadata VALUES (3, ?)`, encodeTestGenMetadataBlob("gemini-3-pro", 300, 100)))
		if _, _, _, walSize, ok := r.sessionDBFileMetaWithSize(dbPath); !ok || walSize < sessionDBMediumWALBytes {
			t.Fatalf("expected a large WAL, got %d bytes", walSize)
		}

		now = now.Add(500 * time.Millisecond)
		if detail, ok := r.ReadSessionDBHUDDetail(dbPath); !ok || detail.TotalTokens != 450 {
			t.Fatalf("during cooldown: total=%d, ok=%v", detail.TotalTokens, ok)
		}
		// 轻量活步骤查询不受 2s 全量统计冷却阻塞，在 500ms 时即可读到新步骤，且不影响全量统计冷却。
		if step, ok := r.ReadSessionDBLiveStep(dbPath); !ok || step.StepIndex != 2 {
			t.Fatalf("live step blocked by HUD full-scan cooldown: %+v", step)
		}
		if detail, ok := r.ReadSessionDBHUDDetail(dbPath); !ok || detail.TotalTokens != 450 {
			t.Fatalf("HUD full-scan cooldown bypassed after live step: total=%d, ok=%v", detail.TotalTokens, ok)
		}
		now = now.Add(sessionDBMediumWALCooldown)
		if detail, ok := r.ReadSessionDBHUDDetail(dbPath); !ok || detail.TotalTokens != 850 || len(detail.Rows) != 3 {
			t.Fatalf("HUD did not refresh after cooldown: total=%d, rows=%d, ok=%v", detail.TotalTokens, len(detail.Rows), ok)
		}
	}()

	// 3. 截断重建回退（maxGenIdx < cached.lastGenIdx）：无需 COUNT(*) 仍能回退全量重读
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM gen_metadata; INSERT INTO gen_metadata VALUES (1, ?)`, encodeTestGenMetadataBlob("gemini-3-pro", 70, 30)); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	future2 := time.Now().Add(4 * time.Second)
	_ = os.Chtimes(dbPath, future2, future2)
	dTrunc, ok := r.ReadSessionDBHUDDetail(dbPath)
	if !ok || dTrunc.TotalTokens != 100 || len(dTrunc.Rows) != 1 {
		t.Fatalf("truncation fallback read = %+v (ok=%v), want total=100 rows=1", dTrunc, ok)
	}
}

func TestBackgroundTasksQueryUsesStatusIndex(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "indexed.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`
		CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB, task_details BLOB);
		CREATE INDEX idx_steps_step_type ON steps(step_type);
		CREATE INDEX idx_steps_status ON steps(status);
	`); err != nil {
		t.Fatal(err)
	}

	rows, err := db.Query(`EXPLAIN QUERY PLAN SELECT idx, metadata, task_details FROM steps WHERE status = 2 AND +step_type = 132 AND task_details IS NOT NULL AND length(task_details) > 0 ORDER BY idx DESC LIMIT 32`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var plans []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plans = append(plans, detail)
	}
	joined := strings.Join(plans, "\n")
	if !strings.Contains(joined, "idx_steps_status") || strings.Contains(joined, "idx_steps_step_type") {
		t.Fatalf("expected query plan to use idx_steps_status instead of idx_steps_step_type, got:\n%s", joined)
	}
}

func TestSessionDBMainSizeCooldownIncrementalStepsAndSnapshotReuse(t *testing.T) {
	r := NewReader()
	if got := sessionDBCooldown(sessionDBMediumMainBytes, 0); got != sessionDBMediumMainCooldown {
		t.Fatalf("medium main db cooldown = %v, want %v", got, sessionDBMediumMainCooldown)
	}
	if got := sessionDBCooldown(sessionDBLargeMainBytes, 0); got != sessionDBLargeMainCooldown {
		t.Fatalf("large main db cooldown = %v, want %v", got, sessionDBLargeMainCooldown)
	}
	if got := sessionDBCooldown(sessionDBLargeMainBytes, sessionDBLargeWALBytes); got != sessionDBLargeWALCooldown {
		t.Fatalf("large main+wal cooldown = %v, want %v", got, sessionDBLargeWALCooldown)
	}

	// 验证 steps 增量计数：新增 step_type=14 累加，清空重写回退
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "steps-inc.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB);
		CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);
		INSERT INTO steps VALUES (1, 14, 3, NULL), (2, 15, 3, NULL);
		INSERT INTO gen_metadata VALUES (1, ?);
	`, encodeTestGenMetadataBlob("gemini-3-pro", 10, 5)); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	d1, ok := r.ReadSessionDBHUDDetail(dbPath)
	if !ok || d1.StepCount != 1 {
		t.Fatalf("initial StepCount = %d (ok=%v), want 1", d1.StepCount, ok)
	}

	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO steps VALUES (3, 14, 3, NULL), (4, 132, 3, NULL), (5, 14, 3, NULL)`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	t1 := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(dbPath, t1, t1)

	d2, ok := r.ReadSessionDBHUDDetail(dbPath)
	if !ok || d2.StepCount != 3 {
		t.Fatalf("incremental StepCount = %d (ok=%v), want 3", d2.StepCount, ok)
	}

	// 验证摘要库合并只读快照缓存命中返回同一不可变指针，零复制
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
	`, `INSERT INTO conversation_summaries VALUES ('child-1', 'parent-1', 'CASCADE_RUN_STATUS_RUNNING', 1, 0, 'research', '2026-12-16T10:00:00Z')`)

	snap1 := r.LoadMergedSummaryStatesSnapshot([]string{rootDir})
	snap2 := r.LoadMergedSummaryStatesSnapshot([]string{rootDir})
	if snap1 == nil || snap1 != snap2 {
		t.Fatalf("expected merged summary snapshot cache reuse, got %p vs %p", snap1, snap2)
	}
	if desc := snap1.Descendants("parent-1", nil, 4); desc["child-1"] != 1 {
		t.Fatalf("expected Descendants to find child-1 at depth 1, got %+v", desc)
	}
}
