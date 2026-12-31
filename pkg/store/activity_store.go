package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
)

type logItem struct {
	log        *model.ActivityLog
	payload    *model.ActivityPayload
	transient  bool
	patchLogID string
	patchMeta  map[string]int64
	flushDone  chan struct{}
}

const (
	maxRetainedActivityPayloads = 1500
	payloadBackpressureQueueCap = 256
	maxTrackedSessionVersions   = 2048
)

type ActivityStore struct {
	identities      *OfficialIdentityRegistry
	db              *sql.DB // 查询连接池（同时兼容单测灌入种子数据）
	writeDB         *sql.DB // 独立单连接写句柄，避免读查询占满连接池阻塞落盘并稳定维护 WAL 上限
	path            string
	queue           chan logItem
	wg              sync.WaitGroup
	closeOnce       sync.Once
	mu              sync.RWMutex
	writeMu         sync.Mutex // 串行化批量插入、修剪与全库清空，杜绝并发 VACUUM / CheckpointWAL 竞态
	closed          bool
	recordHandler   func(*model.ActivityLog)
	activityVersion atomic.Uint64
	sessionVerMu    sync.RWMutex
	sessionVerEpoch uint64
	sessionVersions map[string]uint64
	queryCache      activityQueryCache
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
	writeDB := s.writeDB
	s.mu.RUnlock()
	if closed {
		return
	}
	if lightweight {
		db.SetMaxIdleConns(0)
		db.SetMaxIdleConns(1)
		s.queryCache.reset()
		_, _ = db.Exec("PRAGMA shrink_memory;")
		if writeDB != nil {
			_, _ = writeDB.Exec("PRAGMA shrink_memory;")
		}
		return
	}
	db.SetMaxIdleConns(2)
}

// NewActivityStore 初始化 SQLite 日志存储引擎
func NewActivityStore(p *AppDataPaths, identities *OfficialIdentityRegistry) (*ActivityStore, error) {
	if identities == nil {
		identities = NewOfficialIdentityRegistry("")
	}
	dbPath := p.ActivityDBPath()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return nil, fmt.Errorf("failed to create db directory: %w", err)
	}

	const options = "&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)&_pragma=foreign_keys(ON)&_pragma=auto_vacuum(INCREMENTAL)"
	const journal = "&_pragma=journal_mode(WAL)"
	const writeOptions = "_txlock=immediate&" + sqliteutil.WriteTimeout + journal + "&_pragma=journal_size_limit(8388608)" + options + "&_pragma=cache_size(-1024)"
	const readOptions = sqliteutil.SharedTimeout + journal + options + "&_pragma=cache_size(-4096)"
	writeDB, err := sqliteutil.Open(dbPath, writeOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite write database: %w", err)
	}
	writeDB.SetMaxOpenConns(1)
	writeDB.SetMaxIdleConns(1)
	writeDB.SetConnMaxLifetime(0)

	db, err := sqliteutil.Open(dbPath, readOptions)
	if err != nil {
		_ = writeDB.Close()
		return nil, fmt.Errorf("failed to open sqlite database: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(time.Hour)

	store := &ActivityStore{
		identities: identities,
		db:         db,
		writeDB:    writeDB,
		path:       dbPath,
		queue:      make(chan logItem, 2000),
	}

	if err := store.initTables(); err != nil {
		_ = db.Close()
		_ = writeDB.Close()
		return nil, fmt.Errorf("failed to init tables: %w", err)
	}

	// 启动自愈通道 4：从已落盘的历史高置信官方记录恢复已识别的占位符身份映射
	identities.LearnFromActivityHistory(store.db)

	store.wg.Add(1)
	go store.batchWriter()

	return store, nil
}

// Enqueue 异步投递日志项到写入队列
func (s *ActivityStore) Enqueue(log *model.ActivityLog, payload *model.ActivityPayload) {
	s.enqueueItem(log, payload, false)
}

// EnqueueTransient 仅将日志投递至异步通知管线（触发实时事件与 HUD 唤醒），不写入 SQLite。
func (s *ActivityStore) EnqueueTransient(log *model.ActivityLog) {
	s.enqueueItem(log, nil, true)
}

func (s *ActivityStore) enqueueItem(log *model.ActivityLog, payload *model.ActivityPayload, transient bool) {
	if log == nil {
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	if payload != nil && len(s.queue) >= payloadBackpressureQueueCap {
		cp := *log
		cp.HasPayload = false
		log = &cp
		payload = nil
	}
	select {
	case s.queue <- logItem{log: log, payload: payload, transient: transient}:
	default:
		// 队列满丢弃日志，确保主请求转发永不被数据库 I/O 阻塞
	}
}

// PatchCompressionTokens 将后续请求确认的压缩统计合并到原始活动日志。
// 复用同一写入通道确保晚于同 ID 日志的入库时机，并在更新后通知前端按 id upsert。
func (s *ActivityStore) PatchCompressionTokens(logID string, patch map[string]int64) {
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
	const flushInterval = 150 * time.Millisecond
	flushTimer := time.NewTimer(flushInterval)
	flushTimer.Stop()
	defer flushTimer.Stop()
	timerActive := false

	var batch []logItem

	stopTimer := func() {
		if !timerActive {
			return
		}
		flushTimer.Stop()
		timerActive = false
	}

	flush := func() {
		stopTimer()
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
			if item.flushDone != nil {
				flush()
				close(item.flushDone)
				continue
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
			} else if !timerActive {
				flushTimer.Reset(flushInterval)
				timerActive = true
			}
		case <-flushTimer.C:
			timerActive = false
			flush()
		}
	}
}

func batchNeedsSQLiteWrite(items []logItem) bool {
	for _, item := range items {
		if item.log != nil && !item.transient {
			return true
		}
	}
	return false
}

func (s *ActivityStore) notifyRecorded(logs []*model.ActivityLog) {
	s.mu.RLock()
	handler := s.recordHandler
	s.mu.RUnlock()
	if handler == nil {
		return
	}
	for _, l := range logs {
		if l != nil {
			record := *l
			handler(&record)
		}
	}
}

func boolToSQLiteInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *ActivityStore) writerHandle() *sql.DB {
	if s.writeDB != nil {
		return s.writeDB
	}
	return s.db
}

func (s *ActivityStore) insertBatch(items []logItem) error {
	if !batchNeedsSQLiteWrite(items) {
		recorded := make([]*model.ActivityLog, 0, len(items))
		for _, item := range items {
			if item.log != nil {
				recorded = append(recorded, item.log)
			}
		}
		s.notifyRecorded(recorded)
		return nil
	}

	tx, err := s.writerHandle().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	logStmt, err := tx.Prepare(insertActivityLogSQL)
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

	recorded := make([]*model.ActivityLog, 0, len(items))
	persistedCount := 0
	for _, item := range items {
		if item.log == nil {
			continue
		}
		l := item.log
		if item.transient {
			recorded = append(recorded, l)
			continue
		}
		hasPayload := boolToSQLiteInt(item.payload != nil || l.HasPayload)
		if _, err := logStmt.Exec(
			l.ID, l.Timestamp, l.Method, l.Path, l.StatusCode, l.DurationMs,
			l.FirstTokenMs, l.FirstTextMs, l.LastTokenMs, l.GenerationDurationMs, l.TokensPerSecond, l.TimePerOutputTokenMs,
			l.PerformanceOutputTokens, l.FirstChunkPerformanceTokens, l.SpeedMetricsVersion, l.SpeedUnmeasurableReason,
			l.MaxChunkGapMs, l.StallCount, l.StallDurationMs,
			l.InputTokens, l.OutputTokens, l.CacheReadTokens, l.CacheWriteTokens, l.ReasoningTokens, l.UnattributedTokens, l.TotalTokens,
			l.ModelID, l.ProviderName, l.ClientSource, boolToSQLiteInt(l.IsOfficialPassthrough), l.RetryCount,
			l.SessionID, l.HostAccountEmail, l.RoutedAccountID, l.RoutedAccountEmail, boolToSQLiteInt(l.IsRelayed),
			l.ErrorMessage, l.ErrorSource, hasPayload, l.CompressionState, l.CheckpointIndex,
			l.ToolCallName, l.ModelIdentityJSON, l.ExtraMetadataJSON, l.RoutingStrategy, boolToSQLiteInt(l.IsSubagent),
		); err != nil {
			return err
		}
		if item.payload != nil {
			p := item.payload
			if _, err = payloadStmt.Exec(l.ID, p.RequestHeadersJSON, p.RequestBody, p.ResponseHeadersJSON, p.ResponseBody); err != nil {
				return err
			}
		}
		persistedCount++
		recorded = append(recorded, l)
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	if persistedCount > 0 {
		s.activityVersion.Add(1)
		s.bumpSessionVersions(items)
	}
	s.notifyRecorded(recorded)
	return nil
}

func (s *ActivityStore) applyExtraMetadataPatch(logID string, patch map[string]int64) error {
	wdb := s.writerHandle()
	rows, err := wdb.Query("SELECT "+fullActivityLogColumns+" FROM activity_logs WHERE id = ?", logID)
	if err != nil {
		return err
	}
	if !rows.Next() {
		rows.Close()
		return rows.Err()
	}
	updated, err := scanFullActivityLog(rows)
	closeErr := rows.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}

	meta := make(jsonwire.Object)
	if updated.ExtraMetadataJSON != nil && *updated.ExtraMetadataJSON != "" {
		_ = json.Unmarshal([]byte(*updated.ExtraMetadataJSON), &meta)
		if meta == nil {
			meta = make(jsonwire.Object)
		}
	}
	for k, v := range patch {
		meta[k] = jsonwire.Scalar(v)
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	encoded := string(raw)
	if _, err := wdb.Exec(`UPDATE activity_logs SET extra_metadata_json = ? WHERE id = ?`, encoded, logID); err != nil {
		return err
	}
	updated.ExtraMetadataJSON = &encoded
	s.activityVersion.Add(1)
	s.bumpSessionVersions([]logItem{{log: &updated}})

	s.mu.RLock()
	handler := s.recordHandler
	s.mu.RUnlock()
	if handler != nil {
		record := updated
		handler(&record)
	}
	return nil
}

// Version 返回活动日志单调递增的写入版本号，供下游用量查询缓存感知失效。
func (s *ActivityStore) Version() uint64 {
	if s == nil {
		return 0
	}
	return s.activityVersion.Load()
}

// PurgeEpoch 返回仅在清空或裁剪历史活动日志时递增的纪元号。
func (s *ActivityStore) PurgeEpoch() uint64 {
	if s == nil {
		return 0
	}
	s.sessionVerMu.RLock()
	defer s.sessionVerMu.RUnlock()
	return s.sessionVerEpoch
}

// SessionVersion 返回指定会话（含其子代理日志）的局部写入版本号。
// 无关会话写入不会使该值变化，避免多会话并发时 HUD L1 与子代理查询缓存互相误失效。
func (s *ActivityStore) SessionVersion(convID string) uint64 {
	if s == nil {
		return 0
	}
	key := strings.ToLower(strings.TrimSpace(convID))
	if key == "" {
		return s.Version()
	}
	s.sessionVerMu.RLock()
	epoch := s.sessionVerEpoch
	ver := s.sessionVersions[key]
	s.sessionVerMu.RUnlock()
	return (epoch << 32) | (ver & 0xffffffff)
}

func (s *ActivityStore) bumpSessionVersionEpoch() {
	s.sessionVerMu.Lock()
	s.sessionVerEpoch++
	clear(s.sessionVersions)
	s.sessionVerMu.Unlock()
}

func (s *ActivityStore) bumpSessionVersions(items []logItem) {
	s.sessionVerMu.Lock()
	defer s.sessionVerMu.Unlock()
	if s.sessionVersions == nil {
		s.sessionVersions = make(map[string]uint64, 32)
	}
	bumpKey := func(raw string) {
		key := strings.ToLower(strings.TrimSpace(raw))
		if key == "" {
			return
		}
		if _, exists := s.sessionVersions[key]; !exists && len(s.sessionVersions) >= maxTrackedSessionVersions {
			s.sessionVerEpoch++
			clear(s.sessionVersions)
		}
		s.sessionVersions[key]++
	}
	for _, item := range items {
		if item.log == nil || item.transient {
			continue
		}
		if item.log.SessionID != nil && *item.log.SessionID != "" {
			sid := strings.TrimSpace(*item.log.SessionID)
			bumpKey(sid)
			if parent, child, found := strings.Cut(sid, "::"); found {
				bumpKey(parent)
				bumpKey(child)
			}
		}
		if item.log.ExtraMetadataJSON != nil && strings.Contains(*item.log.ExtraMetadataJSON, "parent_session_id") {
			var meta struct {
				ParentSessionID string `json:"parent_session_id"`
			}
			if json.Unmarshal([]byte(*item.log.ExtraMetadataJSON), &meta) == nil && meta.ParentSessionID != "" {
				bumpKey(meta.ParentSessionID)
			}
		}
	}
}

// Close 优雅退出：先关闭队列通知 Worker Drain 所有积压日志，等待落盘完成后关闭数据库
func (s *ActivityStore) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		close(s.queue)
		s.mu.Unlock()

		s.wg.Wait()
		if s.db != nil {
			_ = s.db.Close()
		}
		if s.writeDB != nil {
			_, _ = s.writeDB.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
			_ = s.writeDB.Close()
		}
	})
	return nil
}
