package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	_ "modernc.org/sqlite"
)

type logItem struct {
	log        *model.ActivityLog
	payload    *model.ActivityPayload
	patchLogID string
	patchMeta  map[string]any
}

type ActivityStore struct {
	db              *sql.DB
	path            string
	queue           chan logItem
	ctx             context.Context
	cancel          context.CancelFunc
	wg              sync.WaitGroup
	closeOnce       sync.Once
	mu              sync.RWMutex
	writeMu         sync.Mutex // 串行化批量插入、修剪与全库清空，杜绝并发 VACUUM / CheckpointWAL 竞态
	closed          bool
	recordHandler   func(*model.ActivityLog)
	activityVersion atomic.Uint64
}

// SetRecordListener 注入落库回调；注销返回时，已取得的回调也已完成。
// 回调在写入锁内同步执行，不应在回调中重新设置监听器。
func (s *ActivityStore) SetRecordListener(handler func(*model.ActivityLog)) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recordHandler = handler
}

// DB 暴露底层数据库连接句柄，供同进程模块复用连接池
func (s *ActivityStore) DB() *sql.DB {
	return s.db
}

// ShrinkMemory 调整 SQLite 连接池与内存缓存占用。
func (s *ActivityStore) ShrinkMemory(lightweight bool) {
	if s == nil {
		return
	}
	s.mu.RLock()
	closed := s.closed || s.db == nil
	db := s.db
	s.mu.RUnlock()
	if closed {
		return
	}
	if lightweight {
		db.SetMaxIdleConns(1)
		_, _ = db.Exec("PRAGMA shrink_memory;")
		return
	}
	db.SetMaxIdleConns(2)
}

// NewActivityStore 初始化 SQLite 日志存储引擎
func NewActivityStore(paths ...*AppDataPaths) (*ActivityStore, error) {
	p := NewAppDataPaths()
	if len(paths) > 0 && paths[0] != nil {
		p = paths[0]
	}

	dbPath := p.ActivityDBPath()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return nil, fmt.Errorf("failed to create db directory: %w", err)
	}

	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(3000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)&_pragma=foreign_keys(ON)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite database: %w", err)
	}

	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(time.Hour)

	store := &ActivityStore{
		db:    db,
		path:  dbPath,
		queue: make(chan logItem, 2000),
	}
	store.ctx, store.cancel = context.WithCancel(context.Background())

	if err := store.initTables(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to init tables: %w", err)
	}

	// 启动自愈通道 4：从已落盘的历史高置信官方记录恢复已识别的占位符身份映射
	DefaultOfficialIdentityRegistry().LearnFromActivityHistory(store.db)

	store.wg.Add(1)
	go store.batchWriter()

	return store, nil
}

var activityLogColumnDefs = []struct {
	name string
	decl string
}{
	{"timestamp", "INTEGER NOT NULL DEFAULT 0"},
	{"method", "TEXT NOT NULL DEFAULT ''"},
	{"path", "TEXT NOT NULL DEFAULT ''"},
	{"status_code", "INTEGER NOT NULL DEFAULT 0"},
	{"duration_ms", "INTEGER NOT NULL DEFAULT 0"},
	{"first_token_ms", "INTEGER"},
	{"first_text_ms", "INTEGER"},
	{"last_token_ms", "INTEGER"},
	{"generation_duration_ms", "INTEGER"},
	{"tokens_per_second", "REAL"},
	{"time_per_output_token_ms", "REAL"},
	{"performance_output_tokens", "INTEGER"},
	{"first_chunk_performance_tokens", "INTEGER"},
	{"speed_metrics_version", "INTEGER"},
	{"speed_unmeasurable_reason", "TEXT"},
	{"max_chunk_gap_ms", "INTEGER"},
	{"stall_count", "INTEGER NOT NULL DEFAULT 0"},
	{"stall_duration_ms", "INTEGER"},
	{"input_tokens", "INTEGER"},
	{"output_tokens", "INTEGER"},
	{"cache_read_tokens", "INTEGER"},
	{"cache_write_tokens", "INTEGER"},
	{"reasoning_tokens", "INTEGER"},
	{"unattributed_tokens", "INTEGER"},
	{"total_tokens", "INTEGER"},
	{"model_id", "TEXT"},
	{"provider_name", "TEXT"},
	{"client_source", "TEXT"},
	{"is_official_passthrough", "INTEGER NOT NULL DEFAULT 0"},
	{"retry_count", "INTEGER NOT NULL DEFAULT 0"},
	{"session_id", "TEXT"},
	{"host_account_email", "TEXT"},
	{"routed_account_id", "TEXT"},
	{"routed_account_email", "TEXT"},
	{"is_relayed", "INTEGER NOT NULL DEFAULT 0"},
	{"error_message", "TEXT"},
	{"error_source", "TEXT"},
	{"has_payload", "INTEGER NOT NULL DEFAULT 0"},
	{"compression_state", "TEXT"},
	{"checkpoint_index", "INTEGER"},
	{"tool_call_name", "TEXT"},
	{"model_identity_json", "TEXT"},
	{"extra_metadata_json", "TEXT"},
	{"routing_strategy", "TEXT"},
	{"is_subagent", "INTEGER NOT NULL DEFAULT 0"},
}

func (s *ActivityStore) initTables() error {
	// 显式确保连接外键使能
	if _, err := s.db.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		return fmt.Errorf("failed to enable foreign_keys: %w", err)
	}

	createTablesSQL := `
	CREATE TABLE IF NOT EXISTS activity_logs (
		id TEXT NOT NULL PRIMARY KEY,
		timestamp INTEGER NOT NULL,
		method TEXT NOT NULL,
		path TEXT NOT NULL,
		status_code INTEGER NOT NULL,
		duration_ms INTEGER NOT NULL,
		first_token_ms INTEGER,
		first_text_ms INTEGER,
		last_token_ms INTEGER,
		generation_duration_ms INTEGER,
		tokens_per_second REAL,
		time_per_output_token_ms REAL,
		performance_output_tokens INTEGER,
		first_chunk_performance_tokens INTEGER,
		speed_metrics_version INTEGER,
		speed_unmeasurable_reason TEXT,
		max_chunk_gap_ms INTEGER,
		stall_count INTEGER NOT NULL DEFAULT 0,
		stall_duration_ms INTEGER,
		input_tokens INTEGER,
		output_tokens INTEGER,
		cache_read_tokens INTEGER,
		cache_write_tokens INTEGER,
		reasoning_tokens INTEGER,
		unattributed_tokens INTEGER,
		total_tokens INTEGER,
		model_id TEXT,
		provider_name TEXT,
		client_source TEXT,
		is_official_passthrough INTEGER NOT NULL DEFAULT 0,
		retry_count INTEGER NOT NULL DEFAULT 0,
		session_id TEXT,
		host_account_email TEXT,
		routed_account_id TEXT,
		routed_account_email TEXT,
		is_relayed INTEGER NOT NULL DEFAULT 0,
		error_message TEXT,
		error_source TEXT,
		has_payload INTEGER NOT NULL DEFAULT 0,
		compression_state TEXT,
		checkpoint_index INTEGER,
		tool_call_name TEXT,
		model_identity_json TEXT,
		extra_metadata_json TEXT,
		routing_strategy TEXT,
		is_subagent INTEGER NOT NULL DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS activity_payloads (
		log_id TEXT NOT NULL PRIMARY KEY,
		request_headers_json TEXT,
		request_body TEXT,
		response_headers_json TEXT,
		response_body TEXT,
		FOREIGN KEY(log_id) REFERENCES activity_logs(id) ON DELETE CASCADE
	);`

	if _, err := s.db.Exec(createTablesSQL); err != nil {
		return err
	}

	// 历史库可能由旧版本创建，缺失 is_subagent、first_text_ms 等后续演进列；
	// 在创建索引前统一扫描并幂等补齐所有缺失列。
	if err := s.ensureActivityLogColumns(); err != nil {
		return fmt.Errorf("failed to migrate activity_logs columns: %w", err)
	}

	// 父会话索引跳过历史损坏 JSON；查询须包含 json_valid 才能使用这个部分索引。
	createIndexesSQL := `
	CREATE INDEX IF NOT EXISTS index_activity_logs_timestamp ON activity_logs (timestamp);
	CREATE INDEX IF NOT EXISTS index_activity_logs_status_code ON activity_logs (status_code);
	CREATE INDEX IF NOT EXISTS index_activity_logs_duration_ms ON activity_logs (duration_ms);
	CREATE INDEX IF NOT EXISTS index_activity_logs_first_token_ms ON activity_logs (first_token_ms);
	CREATE INDEX IF NOT EXISTS index_activity_logs_model_id ON activity_logs (model_id);
	CREATE INDEX IF NOT EXISTS index_activity_logs_compression_state ON activity_logs (compression_state);
	CREATE INDEX IF NOT EXISTS index_activity_logs_ts_client ON activity_logs (timestamp DESC, client_source);
	CREATE INDEX IF NOT EXISTS index_activity_logs_model_ts ON activity_logs (model_id, timestamp DESC);
	CREATE INDEX IF NOT EXISTS index_activity_logs_session_ts ON activity_logs (session_id, timestamp);
	CREATE INDEX IF NOT EXISTS index_activity_logs_parent_session ON activity_logs (json_extract(extra_metadata_json, '$.parent_session_id')) WHERE json_valid(extra_metadata_json);
	CREATE INDEX IF NOT EXISTS index_activity_logs_subagent_session ON activity_logs (session_id COLLATE NOCASE) WHERE is_subagent = 1;`

	if _, err := s.db.Exec(createIndexesSQL); err != nil {
		return err
	}

	var userVer int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&userVer); err == nil && userVer < 10 {
		_, _ = s.db.Exec(`PRAGMA user_version = 10;`)
	}

	return nil
}

// ensureActivityLogColumns 为历史库一次性检查并补齐所有缺失列。
func (s *ActivityStore) ensureActivityLogColumns() error {
	rows, err := s.db.Query(`PRAGMA table_info(activity_logs)`)
	if err != nil {
		return err
	}

	existing := make(map[string]bool, len(activityLogColumnDefs)+1)
	for rows.Next() {
		var (
			cid          int
			name         string
			columnType   string
			notNull      int
			defaultValue any
			primaryKey   int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, col := range activityLogColumnDefs {
		if existing[col.name] {
			continue
		}
		if _, err := s.db.Exec(`ALTER TABLE activity_logs ADD COLUMN ` + col.name + ` ` + col.decl); err != nil {
			return fmt.Errorf("add column %s: %w", col.name, err)
		}
	}
	return nil
}

// Enqueue 异步投递日志项到写入队列
func (s *ActivityStore) Enqueue(log *model.ActivityLog, payload *model.ActivityPayload) {
	if log == nil {
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	select {
	case s.queue <- logItem{log: log, payload: payload}:
	default:
		// 队列满丢弃日志，确保主请求转发永不被数据库 I/O 阻塞
	}
}

// PatchExtraMetadata 将扩展元数据合并写入指定日志的 extra_metadata_json。
// 复用同一写入通道确保晚于同 ID 日志的入库时机，并在更新后通知前端按 id upsert。
func (s *ActivityStore) PatchExtraMetadata(logID string, patch map[string]any) {
	if s == nil || logID == "" || len(patch) == 0 {
		return
	}
	cloned := maps.Clone(patch)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	select {
	case s.queue <- logItem{patchLogID: logID, patchMeta: cloned}:
	default:
	}
}

func (s *ActivityStore) batchWriter() {
	defer s.wg.Done()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()

	var batch []logItem

	flush := func() {
		if len(batch) == 0 {
			return
		}
		s.writeMu.Lock()
		err := s.insertBatch(batch)
		s.writeMu.Unlock()
		if err != nil {
			log.Printf("[ActivityStore] 批量写入日志失败: %v", err)
		}
		clear(batch)
		batch = batch[:0]
	}

	for {
		select {
		case item, ok := <-s.queue:
			if !ok {
				// 通道已关闭，将剩余积压全量落盘后退出
				flush()
				return
			}
			if item.patchLogID != "" {
				flush()
				s.writeMu.Lock()
				err := s.applyExtraMetadataPatch(item.patchLogID, item.patchMeta)
				s.writeMu.Unlock()
				if err != nil {
					log.Printf("[ActivityStore] 更新日志扩展元数据失败 (%s): %v", item.patchLogID, err)
				}
				continue
			}
			batch = append(batch, item)
			if len(batch) >= 50 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (s *ActivityStore) insertBatch(items []logItem) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var recorded []*model.ActivityLog

	logStmt, err := tx.Prepare(`
		INSERT OR REPLACE INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			first_token_ms, first_text_ms, last_token_ms, generation_duration_ms, tokens_per_second, time_per_output_token_ms,
			performance_output_tokens, first_chunk_performance_tokens, speed_metrics_version, speed_unmeasurable_reason,
			max_chunk_gap_ms, stall_count, stall_duration_ms,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens, unattributed_tokens, total_tokens,
			model_id, provider_name, client_source, is_official_passthrough, retry_count,
			session_id, host_account_email, routed_account_id, routed_account_email, is_relayed,
			error_message, error_source, has_payload, compression_state, checkpoint_index,
			tool_call_name, model_identity_json, extra_metadata_json, routing_strategy, is_subagent
		) VALUES (
			?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?,
			?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?
		)`)
	if err != nil {
		return err
	}
	defer logStmt.Close()

	payloadStmt, err := tx.Prepare(`
		INSERT OR REPLACE INTO activity_payloads (
			log_id, request_headers_json, request_body, response_headers_json, response_body
		) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer payloadStmt.Close()

	for _, item := range items {
		if item.log == nil {
			continue
		}
		l := item.log
		isOfficial := 0
		if l.IsOfficialPassthrough {
			isOfficial = 1
		}
		isRelayed := 0
		if l.IsRelayed {
			isRelayed = 1
		}
		hasPayload := 0
		if item.payload != nil || l.HasPayload {
			hasPayload = 1
		}
		isSubagent := 0
		if l.IsSubagent {
			isSubagent = 1
		}

		if _, err := logStmt.Exec(
			l.ID, l.Timestamp, l.Method, l.Path, l.StatusCode, l.DurationMs,
			l.FirstTokenMs, l.FirstTextMs, l.LastTokenMs, l.GenerationDurationMs, l.TokensPerSecond, l.TimePerOutputTokenMs,
			l.PerformanceOutputTokens, l.FirstChunkPerformanceTokens, l.SpeedMetricsVersion, l.SpeedUnmeasurableReason,
			l.MaxChunkGapMs, l.StallCount, l.StallDurationMs,
			l.InputTokens, l.OutputTokens, l.CacheReadTokens, l.CacheWriteTokens, l.ReasoningTokens, l.UnattributedTokens, l.TotalTokens,
			l.ModelID, l.ProviderName, l.ClientSource, isOfficial, l.RetryCount,
			l.SessionID, l.HostAccountEmail, l.RoutedAccountID, l.RoutedAccountEmail, isRelayed,
			l.ErrorMessage, l.ErrorSource, hasPayload, l.CompressionState, l.CheckpointIndex,
			l.ToolCallName, l.ModelIdentityJSON, l.ExtraMetadataJSON, l.RoutingStrategy, isSubagent,
		); err != nil {
			return err
		}

		if item.payload != nil {
			p := item.payload
			if _, err = payloadStmt.Exec(l.ID, p.RequestHeadersJSON, p.RequestBody, p.ResponseHeadersJSON, p.ResponseBody); err != nil {
				return err
			}
		}

		recorded = append(recorded, l)
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	if len(recorded) > 0 {
		s.activityVersion.Add(1)
	}

	// 事务提交成功后逐条广播（pending 与终态都走这条链，前端按 id upsert）
	s.mu.RLock()
	handler := s.recordHandler
	s.mu.RUnlock()
	if handler != nil {
		for _, l := range recorded {
			record := *l
			handler(&record)
		}
	}
	return nil
}

func (s *ActivityStore) applyExtraMetadataPatch(logID string, patch map[string]any) error {
	row := s.db.QueryRow(fmt.Sprintf(`SELECT %s FROM activity_logs WHERE id = ?`, fullActivityLogColumns), logID)
	updated, err := scanFullActivityLog(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}

	meta := make(map[string]any)
	if updated.ExtraMetadataJSON != nil && *updated.ExtraMetadataJSON != "" {
		_ = json.Unmarshal([]byte(*updated.ExtraMetadataJSON), &meta)
		if meta == nil {
			meta = make(map[string]any)
		}
	}
	for k, v := range patch {
		meta[k] = v
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	encoded := string(raw)
	if _, err := s.db.Exec(`UPDATE activity_logs SET extra_metadata_json = ? WHERE id = ?`, encoded, logID); err != nil {
		return err
	}
	updated.ExtraMetadataJSON = &encoded
	s.activityVersion.Add(1)

	s.mu.RLock()
	handler := s.recordHandler
	s.mu.RUnlock()
	if handler != nil {
		record := updated
		handler(&record)
	}
	return nil
}

// PruneLogs 按保留天数清理过期记录并触发 WAL Checkpoint
func (s *ActivityStore) PruneLogs(ctx context.Context, retentionDays int) (int64, error) {
	s.mu.RLock()
	if s.closed || s.db == nil {
		s.mu.RUnlock()
		return 0, fmt.Errorf("activity store is closed")
	}
	s.mu.RUnlock()

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	if retentionDays < 1 {
		retentionDays = 7
	}
	retentionDays = min(retentionDays, 30)

	cutoffTimestamp := time.Now().UnixMilli() - int64(retentionDays)*24*60*60*1000

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. 删除主表过期日志 (由于外键启用了 CASCADE，对应的 payload 会自动级联删除)
	res, err := tx.ExecContext(ctx, `DELETE FROM activity_logs WHERE timestamp < ?`, cutoffTimestamp)
	if err != nil {
		return 0, fmt.Errorf("failed to prune activity_logs: %w", err)
	}
	deletedCount, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	// 2. 兜底清除遗留孤儿报文
	_, _ = tx.ExecContext(ctx, `DELETE FROM activity_payloads WHERE log_id NOT IN (SELECT id FROM activity_logs)`)

	commitErr := tx.Commit()
	if deletedCount > 0 {
		// On commit error the driver may have already committed the deletion.
		s.activityVersion.Add(1)
	}
	if commitErr != nil {
		return 0, fmt.Errorf("failed to commit pruning: %w", commitErr)
	}

	// 3. 截断 WAL 文件以释放物理磁盘占用
	_, _ = s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)

	return deletedCount, nil
}

// CheckpointWAL 主动执行 WAL 检查点
func (s *ActivityStore) CheckpointWAL(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

// ClearLogs 清理全部日志
//
// DELETE 只打空闲页标记，不会缩小 db 文件；WAL 也需要 checkpoint 才能截断。
// 两步都不做的话，用户清空日志后在文件管理器里看到的体积毫无变化。
// 必须在 writeMu 互斥保护下与 batchWriter 串行执行，避免并发写入与 VACUUM 冲突。
func (s *ActivityStore) ClearLogs() error {
	s.mu.RLock()
	if s.closed || s.db == nil {
		s.mu.RUnlock()
		return fmt.Errorf("activity store is closed")
	}
	s.mu.RUnlock()

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	_, err := s.db.Exec(`DELETE FROM activity_logs; DELETE FROM activity_payloads;`)
	// A failed multi-statement execution may still have deleted logs.
	s.activityVersion.Add(1)
	if err != nil {
		return err
	}
	// VACUUM 把释放出的页交还操作系统；必须先于 checkpoint，否则 WAL 会重新膨胀。
	if _, err := s.db.Exec(`VACUUM;`); err != nil {
		return fmt.Errorf("failed to compact activity db: %w", err)
	}
	return s.CheckpointWAL(context.Background())
}

// DatabaseSizeBytes 返回活动库的物理占用（db + wal + shm）。
//
// SQLite 的删除只会打空闲页标记，不计入 WAL 时体积感知会明显偏低，
// 因此三者一并统计，与用户在文件管理器里看到的总量一致。
func (s *ActivityStore) DatabaseSizeBytes() (int64, error) {
	if s.path == "" {
		return 0, fmt.Errorf("activity db path is unknown")
	}
	var total int64
	for _, suffix := range []string{"", "-wal", "-shm"} {
		info, err := os.Stat(s.path + suffix)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return total, err
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total, nil
}

// Version 返回活动日志单调递增的写入版本号，供下游用量查询缓存感知失效。
func (s *ActivityStore) Version() uint64 {
	if s == nil {
		return 0
	}
	return s.activityVersion.Load()
}

// Close 优雅退出：先关闭队列通知 Worker Drain 所有积压日志，等待落盘完成后关闭数据库
func (s *ActivityStore) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		close(s.queue) // 关闭队列，通知 batchWriter 处理完剩余日志
		s.mu.Unlock()

		s.wg.Wait() // 等待 Worker 刷盘完毕
		_ = s.db.Close()
	})
	return nil
}
