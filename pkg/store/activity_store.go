package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	_ "modernc.org/sqlite"
)

type logItem struct {
	log     *model.ActivityLog
	payload *model.ActivityPayload
}

type ActivityStore struct {
	db            *sql.DB
	path          string
	queue         chan logItem
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup
	closeOnce     sync.Once
	mu            sync.RWMutex
	closed        bool
	recordHandler func(*model.ActivityLog)
}

// SetRecordListener 注入落库回调：每条日志写入成功后同步触发，
// 供 service 层向桌面前端广播实时日志事件（对齐 CMP ActivityRecorder 的发布流）。
func (s *ActivityStore) SetRecordListener(handler func(*model.ActivityLog)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recordHandler = handler
}

// DB 暴露底层数据库连接句柄，供同进程模块复用连接池
func (s *ActivityStore) DB() *sql.DB {
	return s.db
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

	store.wg.Add(1)
	go store.batchWriter()

	return store, nil
}

func (s *ActivityStore) initTables() error {
	// 显式确保连接外键使能
	if _, err := s.db.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		return fmt.Errorf("failed to enable foreign_keys: %w", err)
	}

	createLogsSQL := `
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
	CREATE INDEX IF NOT EXISTS index_activity_logs_timestamp ON activity_logs (timestamp);
	CREATE INDEX IF NOT EXISTS index_activity_logs_status_code ON activity_logs (status_code);
	CREATE INDEX IF NOT EXISTS index_activity_logs_duration_ms ON activity_logs (duration_ms);
	CREATE INDEX IF NOT EXISTS index_activity_logs_first_token_ms ON activity_logs (first_token_ms);
	CREATE INDEX IF NOT EXISTS index_activity_logs_model_id ON activity_logs (model_id);
	CREATE INDEX IF NOT EXISTS index_activity_logs_compression_state ON activity_logs (compression_state);
	CREATE INDEX IF NOT EXISTS index_activity_logs_ts_client ON activity_logs (timestamp DESC, client_source);
	CREATE INDEX IF NOT EXISTS index_activity_logs_model_ts ON activity_logs (model_id, timestamp DESC);
	CREATE INDEX IF NOT EXISTS index_activity_logs_session_ts ON activity_logs (session_id, timestamp);

	CREATE TABLE IF NOT EXISTS activity_payloads (
		log_id TEXT NOT NULL PRIMARY KEY,
		request_headers_json TEXT,
		request_body TEXT,
		response_headers_json TEXT,
		response_body TEXT,
		FOREIGN KEY(log_id) REFERENCES activity_logs(id) ON DELETE CASCADE
	);`

	if _, err := s.db.Exec(createLogsSQL); err != nil {
		return err
	}

	// 历史库由 CMP Room v8 创建，没有 first_text_ms；SQLite ADD COLUMN 只改元数据，
	// 可重复执行，不重写现有行。
	if err := s.ensureActivityColumn("activity_logs", "first_text_ms", "INTEGER"); err != nil {
		return fmt.Errorf("failed to add first_text_ms column: %w", err)
	}

	// Go 的库结构已比 CMP v8 多一列，user_version 仅作为本实现的修订号；
	// CMP 已归档，Room 的 schema 校验不再作为兼容目标。
	var userVer int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&userVer); err == nil && userVer < 9 {
		_, _ = s.db.Exec(`PRAGMA user_version = 9;`)
	}

	return nil
}

// ensureActivityColumn 为历史库补列。table / column / decl 均为代码内常量，不接受外部输入。
func (s *ActivityStore) ensureActivityColumn(table, column, decl string) error {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}

	found := false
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
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	if found {
		return nil
	}
	_, err = s.db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + decl)
	return err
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

func (s *ActivityStore) batchWriter() {
	defer s.wg.Done()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	var batch []logItem

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := s.insertBatch(batch); err != nil {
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

const fullActivityLogColumns = `
	id, timestamp, method, path, status_code, duration_ms,
	first_token_ms, first_text_ms, last_token_ms, generation_duration_ms, tokens_per_second, time_per_output_token_ms,
	performance_output_tokens, first_chunk_performance_tokens, speed_metrics_version, speed_unmeasurable_reason,
	max_chunk_gap_ms, stall_count, stall_duration_ms,
	input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens, unattributed_tokens, total_tokens,
	model_id, provider_name, client_source, is_official_passthrough, retry_count,
	session_id, host_account_email, routed_account_id, routed_account_email, is_relayed,
	error_message, error_source, has_payload, compression_state, checkpoint_index,
	tool_call_name, model_identity_json, extra_metadata_json, routing_strategy, is_subagent
`

func scanFullActivityLog(scanner interface{ Scan(dest ...any) error }) (model.ActivityLog, error) {
	var l model.ActivityLog
	var isOfficial, isRelayed, hasPayload, isSubagent int

	err := scanner.Scan(
		&l.ID, &l.Timestamp, &l.Method, &l.Path, &l.StatusCode, &l.DurationMs,
		&l.FirstTokenMs, &l.FirstTextMs, &l.LastTokenMs, &l.GenerationDurationMs, &l.TokensPerSecond, &l.TimePerOutputTokenMs,
		&l.PerformanceOutputTokens, &l.FirstChunkPerformanceTokens, &l.SpeedMetricsVersion, &l.SpeedUnmeasurableReason,
		&l.MaxChunkGapMs, &l.StallCount, &l.StallDurationMs,
		&l.InputTokens, &l.OutputTokens, &l.CacheReadTokens, &l.CacheWriteTokens, &l.ReasoningTokens, &l.UnattributedTokens, &l.TotalTokens,
		&l.ModelID, &l.ProviderName, &l.ClientSource, &isOfficial, &l.RetryCount,
		&l.SessionID, &l.HostAccountEmail, &l.RoutedAccountID, &l.RoutedAccountEmail, &isRelayed,
		&l.ErrorMessage, &l.ErrorSource, &hasPayload, &l.CompressionState, &l.CheckpointIndex,
		&l.ToolCallName, &l.ModelIdentityJSON, &l.ExtraMetadataJSON, &l.RoutingStrategy, &isSubagent,
	)
	if err != nil {
		return l, err
	}
	l.IsOfficialPassthrough = isOfficial != 0
	l.IsRelayed = isRelayed != 0
	l.HasPayload = hasPayload != 0
	l.IsSubagent = isSubagent != 0
	return l, nil
}

// ListRecent 获取最近日志（完整 45 列）
func (s *ActivityStore) ListRecent(limit int) ([]model.ActivityLog, error) {
	return s.listRecent(limit, false)
}

// ListRecentCompleted 获取最近已结束的调用，避免在途记录占满概览历史列表。
func (s *ActivityStore) ListRecentCompleted(limit int) ([]model.ActivityLog, error) {
	return s.listRecent(limit, true)
}

func (s *ActivityStore) listRecent(limit int, completedOnly bool) ([]model.ActivityLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	where := ""
	if completedOnly {
		where = "WHERE status_code != 0"
	}
	query := fmt.Sprintf(`
		SELECT %s
		FROM activity_logs
		%s
		ORDER BY timestamp DESC
		LIMIT ?`, fullActivityLogColumns, where)

	rows, err := s.db.Query(query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []model.ActivityLog
	for rows.Next() {
		l, err := scanFullActivityLog(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, l)
	}
	return results, nil
}

// GetSummary 获取汇总统计指标
func (s *ActivityStore) GetSummary() (totalRequests int64, totalTokens int64, err error) {
	row := s.db.QueryRow(`SELECT count(*), coalesce(sum(total_tokens), 0) FROM activity_logs`)
	err = row.Scan(&totalRequests, &totalTokens)
	return
}

// SumTokensBySession 按 session_id 聚合真实 Token 消耗。
//
// 供会话列表展示真实用量，替代「按步数推算」的伪数据；无记录的会话不出现在结果中。
func (s *ActivityStore) SumTokensBySession() (map[string]int64, error) {
	rows, err := s.db.Query(`
		SELECT session_id, coalesce(sum(total_tokens), 0)
		FROM activity_logs
		WHERE session_id IS NOT NULL AND session_id <> ''
		GROUP BY session_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]int64)
	for rows.Next() {
		var sessionID string
		var tokens int64
		if err := rows.Scan(&sessionID, &tokens); err != nil {
			return nil, err
		}
		result[sessionID] = tokens
	}
	return result, rows.Err()
}

// QueryLogs 条件分页查询日志（完整 45 列）
func (s *ActivityStore) QueryLogs(page, pageSize int, search, modelID string, statusCode int) (model.ActivityLogPage, error) {
	return s.QueryLogsMulti(page, pageSize, search, modelID, statusCode, nil)
}

// inClause 组装 IN (?, ?, ...) 子句。
func inClause(column string, values []string) (string, []any) {
	if len(values) == 0 {
		return "1=1", nil
	}
	placeholders := make([]string, 0, len(values))
	args := make([]any, 0, len(values))
	for _, v := range values {
		placeholders = append(placeholders, "?")
		args = append(args, v)
	}
	return column + " IN (" + strings.Join(placeholders, ",") + ")", args
}

// activityRouteKeySQL 对齐 CMP routeKey：官方直连 / 未知服务商 / 服务商名。
func activityRouteKeySQL() string {
	return "(case when is_official_passthrough = 1 then '__official_passthrough__'" +
		" when provider_name is null or trim(provider_name) = '' then '__unknown_provider__'" +
		" else trim(provider_name) end)"
}

// searchGroup 是一组语义搜索别名与对应 SQL 条件。
// 仅用于搜索，不参与落库、分类或统计判定。
type searchGroup struct {
	terms   []string
	clauses []string
	args    []any
}

var compressionSearchGroups = []searchGroup{
	{terms: []string{"上下文压缩", "压缩任务", "checkpoint"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"compression_task"}},
	{terms: []string{"压缩上下文", "已压缩", "checkpoint"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"compressed"}},
	{terms: []string{"会话标题", "标题生成", "title"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"title_generation"}},
	{terms: []string{"终端交互", "终端输入", "终端", "terminal", "stdin", "interaction"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"terminal_classifier"}},
	{terms: []string{"联网搜索", "搜索", "search"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"web_search"}},
}

// endpointSearchGroups 把端点展示名/描述映射到路径片段；
// 展示名与 frontend/src/screens/Activity/endpointClassifier.ts 保持同源。
var endpointSearchGroups = []searchGroup{
	{terms: []string{"服务连通性探测", "connectivity ping", "客户端网络连通", "liveness check"}, clauses: []string{"path = '/'"}},
	{terms: []string{"服务健康检查", "health check", "运行状态健康"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%health%"}},
	{terms: []string{"流式内容生成", "stream generation", "流式文本生成"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%streamgeneratecontent%"}},
	{terms: []string{"内容生成", "content generation", "单次文本生成"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%generatecontent%"}},
	{terms: []string{"代码智能补全", "code completion", "编辑器代码补全"}, clauses: []string{"lower(path) LIKE ? OR lower(path) LIKE ? OR lower(path) LIKE ?"}, args: []any{"%completecode%", "%inlinecompletion%", "%getcompletions%"}},
	{terms: []string{"指标数据上报", "telemetry", "性能监控"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%recordmetrics%"}},
	{terms: []string{"可用模型拉取", "available models", "模型目录"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%models%"}},
	{terms: []string{"账号配额同步", "quota sync", "账号配额"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%quotas%"}},
	{terms: []string{"用户资料同步", "user profile", "用户账号信息"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%userinfo%"}},
	{terms: []string{"实验特性检测", "experiment", "灰度"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%experiments%"}},
	{terms: []string{"新手指引", "onboarding", "引导"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%nuxes%"}},
	{terms: []string{"辅助模块配置", "assist config", "辅助配置"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%loadcodeassist%"}},
	{terms: []string{"企业策略", "admin controls", "管理员控制"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%fetchadmincontrols%"}},
	{terms: []string{"消息接口", "messages api", "anthropic messages"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%messages%"}},
	{terms: []string{"响应接口", "responses api", "openai responses"}, clauses: []string{"lower(path) LIKE ?"}, args: []any{"%responses%"}},
}

// routeSearchGroups 覆盖路由与重试的展示文案（CMP additionalSearchTerms）。
var routeSearchGroups = []searchGroup{
	{terms: []string{"官方直连", "official passthrough"}, clauses: []string{"is_official_passthrough = 1"}},
	{terms: []string{"三方路由", "custom route"}, clauses: []string{"is_official_passthrough = 0"}},
	{terms: []string{"重试", "retry"}, clauses: []string{"retry_count > 0"}},
}

var actionSearchGroups = []searchGroup{
	{terms: []string{"代码检索", "代码搜索", "search", "grep"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('grep_search', 'find_by_name', 'list_dir')"}},
	{terms: []string{"文件阅读", "查看文件", "view", "read"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('view_file', 'read_resource')"}},
	{terms: []string{"代码编辑", "修改代码", "edit", "write"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('replace_file_content', 'write_to_file')"}},
	{terms: []string{"命令执行", "终端命令", "command", "run"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('run_command', 'manage_task')"}},
	{terms: []string{"联网检索", "web"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('search_web', 'read_url_content')"}},
	{terms: []string{"委派代理", "子代理", "subagent"}, clauses: []string{"is_subagent = 1 OR lower(coalesce(tool_call_name, '')) IN ('invoke_subagent', 'manage_subagents', 'send_message', 'define_subagent')"}},
}

// semanticSearchClauses 匹配方向与 CMP 一致：展示名/别名包含查询词即命中。
func semanticSearchClauses(search string) ([]string, []any) {
	query := strings.ToLower(strings.TrimSpace(search))
	if query == "" {
		return nil, nil
	}
	var clauses []string
	var args []any
	for _, groups := range [][]searchGroup{compressionSearchGroups, endpointSearchGroups, actionSearchGroups, routeSearchGroups} {
		for _, group := range groups {
			if !matchesSearchTerm(query, group.terms) {
				continue
			}
			clauses = append(clauses, group.clauses...)
			args = append(args, group.args...)
		}
	}
	return clauses, args
}

func matchesSearchTerm(query string, terms []string) bool {
	for _, term := range terms {
		if strings.Contains(strings.ToLower(term), query) {
			return true
		}
	}
	return false
}

// clientKindAliases 定义 client_source 原始值到归并 kind 的映射表。
//
// 1:1 对齐 CMP `ActivityClientKind`（IDE / CLI / APP / VSCODE / PLUGIN / OTHER）的归并语义，
// 按任务约定简化为 app / ide / cli / vscode / cursor / windsurf 六类（cursor、windsurf 单列，
// IDE 插件（cockpit/plugin）并入 ide，其余如 JetBrains/Zed/Xcode 保留 lower(trim()) 原值）。
// value 为匹配用的 `lower(trim(client_source))` 别名集合，同时收录常见多词展示名
// （"Antigravity App"/"Antigravity IDE"/"VS Code" 等，来自 proxy.DetectClientSource）
// 以覆盖大小写与分隔符差异；未命中则保留其 lower(trim()) 结果（任务“其它保留原值小写”）。
var clientKindAliases = []struct {
	kind    string
	aliases []string
}{
	{"app", []string{
		"antigravity", "app", "standalone", "standalone_app", "antigravity_app", "antigravity app",
		"antigravity 2.0", "antigravity_2.0", "antigravity2.0", "hub", "desktop", "electron", "agyhub",
	}},
	{"ide", []string{
		"ide", "antigravity ide", "antigravity_ide", "antigravityide",
		"cockpit", "plugin", "cockpit plugin", "cockpit_plugin",
	}},
	{"cli", []string{
		"cli", "antigravity cli", "antigravity_cli", "antigravitycli", "agy", "terminal",
	}},
	{"vscode", []string{
		"vscode", "vs code", "vs_code", "visual studio code", "visual_studio_code",
		"vscodium", "extension", "antigravity for vs code",
	}},
	{"cursor", []string{"cursor"}},
	{"windsurf", []string{"windsurf"}},
}

// clientKindCaseSQL 生成统一的 client_source → kind 派生表达式。
//
// facets 聚合（GROUP BY）与 clients 过滤（WHERE 的 IN 左值）复用同一表达式，
// 保证「facets 展示归并」与「查询命中」两端口径一致。
// 别名均为代码内常量（非用户输入），内联为 SQL 字符串字面量；仅对用户输入的筛选值走参数化。
func clientKindCaseSQL() string {
	var b strings.Builder
	b.WriteString("CASE")
	for _, k := range clientKindAliases {
		b.WriteString(" WHEN lower(trim(client_source)) IN (")
		for i, a := range k.aliases {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("'")
			b.WriteString(strings.ReplaceAll(a, "'", "''"))
			b.WriteString("'")
		}
		b.WriteString(") THEN '")
		b.WriteString(k.kind)
		b.WriteString("'")
	}
	b.WriteString(" ELSE lower(trim(client_source)) END")
	return b.String()
}

// buildActivityWhere 构造日志查询的多维过滤 WHERE 子句与绑定参数（对齐 CMP 筛选口径）。
func buildActivityWhere(
	search, modelID string,
	statusCode int,
	filter *model.ActivityLogFilter,
) (string, []any) {
	return buildActivityWhereInternal(search, modelID, statusCode, filter, true)
}

// buildActivityWhereWithoutStatus 构造不含状态过滤的 WHERE 子句（用于统计全量基数与异常数）。
func buildActivityWhereWithoutStatus(
	search, modelID string,
	statusCode int,
	filter *model.ActivityLogFilter,
) (string, []any) {
	return buildActivityWhereInternal(search, modelID, statusCode, filter, false)
}

func buildActivityWhereInternal(
	search, modelID string,
	statusCode int,
	filter *model.ActivityLogFilter,
	includeStatus bool,
) (string, []any) {
	whereClauses := []string{"1=1"}
	var args []any

	if search != "" {
		// 富匹配字段（1:1 对齐 CMP matchesLogQuery 的可结构化字段子集）：
		// 命中任一列即可（OR 连接），全部参数化；NULL 列 LIKE 结果为空、自然不命中。
		searchColumns := []string{
			"id", "path", "method", "model_id", "routed_account_email",
			"host_account_email", "session_id", "error_message", "error_source",
			"tool_call_name", "provider_name", "compression_state",
			// 模型身份与工具元数据以 JSON 文本存储：LIKE 可覆盖全部模型 ID、展示名
			// 以及工具 target / summary，无需为每个字段单独建列。
			"model_identity_json", "extra_metadata_json",
		}
		parts := make([]string, 0, len(searchColumns)+8)
		pattern := "%" + search + "%"
		for _, col := range searchColumns {
			parts = append(parts, col+" LIKE ?")
			args = append(args, pattern)
		}
		parts = append(parts, "CAST(status_code AS TEXT) LIKE ?")
		args = append(args, pattern)

		// 语义别名：压缩状态、端点展示名/描述、工具动作、子代理。
		semanticClauses, semanticArgs := semanticSearchClauses(search)
		parts = append(parts, semanticClauses...)
		args = append(args, semanticArgs...)

		whereClauses = append(whereClauses, "("+strings.Join(parts, " OR ")+")")
	}
	if modelID != "" {
		whereClauses = append(whereClauses, "model_id = ?")
		args = append(args, modelID)
	}
	if statusCode > 0 {
		whereClauses = append(whereClauses, "status_code = ?")
		args = append(args, statusCode)
	}

	// 多维过滤（1:1 对齐 Kotlin filterActivityLogs 的六个维度）
	if filter != nil {
		if len(filter.Clients) > 0 {
			// 归并 key（如 "app"）经派生列命中其全部原始值；并保留原始 client_source 精确匹配，
			// 向后兼容直接传原始值的调用（1:1 对齐 CMP filterActivityLogs 的 clients 维度）。
			kindClause, kindArgs := inClause(clientKindCaseSQL(), filter.Clients)
			rawClause, rawArgs := inClause("client_source", filter.Clients)
			whereClauses = append(whereClauses, "("+kindClause+" OR "+rawClause+")")
			args = append(args, kindArgs...)
			args = append(args, rawArgs...)
		}
		if len(filter.Endpoints) > 0 {
			clause, clauseArgs := inClause("path", filter.Endpoints)
			whereClauses = append(whereClauses, clause)
			args = append(args, clauseArgs...)
		}
		if len(filter.Routes) > 0 {
			// 路由维度按 CMP routeKey：官方直连 / 未知服务商 / 服务商名。
			clause, clauseArgs := inClause(activityRouteKeySQL(), filter.Routes)
			whereClauses = append(whereClauses, clause)
			args = append(args, clauseArgs...)
		}
		if includeStatus && len(filter.Statuses) > 0 {
			var bands []string
			for _, st := range filter.Statuses {
				switch st {
				case "success":
					// 成功含 3xx（1:1 对齐 CMP ActivityStatusKind.SUCCESS）
					bands = append(bands, "(status_code >= 200 AND status_code < 400)")
				case "failed":
					bands = append(bands, "(status_code >= 400)")
				case "pending":
					// 在途：尚未回填状态码（1:1 对齐 CMP ActivityStatusKind.PENDING）
					bands = append(bands, "(status_code = 0 OR status_code IS NULL)")
				case "retried":
					// 重试：发生过重试（1:1 对齐 CMP ActivityStatusKind.RETRIED，与状态码正交）
					bands = append(bands, "(retry_count > 0)")
				// 兼容旧筛选值与外部调用方
				case "2xx":
					bands = append(bands, "(status_code >= 200 AND status_code < 300)")
				case "3xx":
					bands = append(bands, "(status_code >= 300 AND status_code < 400)")
				case "4xx":
					bands = append(bands, "(status_code >= 400 AND status_code < 500)")
				case "5xx":
					bands = append(bands, "(status_code >= 500 AND status_code < 600)")
				}
			}
			if len(bands) > 0 {
				whereClauses = append(whereClauses, "("+strings.Join(bands, " OR ")+")")
			}
		}
		if len(filter.CompressionStates) > 0 {
			clause, clauseArgs := inClause("coalesce(compression_state, '')", filter.CompressionStates)
			whereClauses = append(whereClauses, clause)
			args = append(args, clauseArgs...)
		}
		if filter.OnlyAiChat {
			// 对齐 CMP isAiChatRequest：排除压缩任务/标题生成/联网搜索等辅助请求，
			// 覆盖官方生成路径与 BYOK 的 chat / messages / responses 协议。
			whereClauses = append(whereClauses, "(lower(path) LIKE '%generatecontent%' OR lower(path) LIKE '%chat%' OR lower(path) LIKE '%complet%' OR lower(path) LIKE '%messages%' OR lower(path) LIKE '%responses%')")
			whereClauses = append(whereClauses, "(compression_state IS NULL OR lower(compression_state) NOT IN ('terminal_classifier', 'title_generation', 'web_search'))")
		}
	}

	return " WHERE " + strings.Join(whereClauses, " AND "), args
}

// QueryLogsMulti 按多维过滤条件分页查询调用日志。
func (s *ActivityStore) QueryLogsMulti(
	page, pageSize int,
	search, modelID string,
	statusCode int,
	filter *model.ActivityLogFilter,
) (model.ActivityLogPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	whereSQL, args := buildActivityWhere(search, modelID, statusCode, filter)
	statsWhereSQL, statsArgs := buildActivityWhereWithoutStatus(search, modelID, statusCode, filter)

	// 1. 统计筛选范围内（不受状态过滤截断，确保全部/异常总数基线稳定）的 6 大 KPI。
	//    口径对齐 CMP `calculateActivityStatistics`：
	//    - 首字/耗时/速率只取成功请求（2xx–3xx）；
	//    - 生成速率要求 Version 5 且无不可测原因，另给 E2E 回退；
	//    - 缓存命中率分母 = 输入 + 缓存读取 + 缓存写入。
	//    *Samples 为 0 时前端展示“--”，不能用 0 冒充真实测量值。
	const success = "status_code >= 200 and status_code < 400"
	const tpsEligible = success + " and tokens_per_second > 0 and speed_metrics_version = 5 and speed_unmeasurable_reason is null"
	const e2eEligible = success + " and output_tokens > 0 and duration_ms > 0"
	const ttftEligible = success + " and first_token_ms > 0"
	const durationEligible = success + " and duration_ms > 0"
	const cacheEligible = "input_tokens >= 0 and cache_read_tokens >= 0 and coalesce(cache_write_tokens, 0) >= 0"

	statsQuery := fmt.Sprintf(`SELECT count(*),
	                      coalesce(count(case when status_code >= 400 then 1 end), 0),
	                      coalesce(avg(case when %s then first_token_ms end), 0),
	                      coalesce(count(case when %s then 1 end), 0),
	                      coalesce(avg(case when %s then tokens_per_second end), 0),
	                      coalesce(count(case when %s then 1 end), 0),
	                      coalesce(avg(case when %s then output_tokens * 1000.0 / duration_ms end), 0),
	                      coalesce(count(case when %s then 1 end), 0),
	                      coalesce(avg(case when %s then duration_ms end), 0),
	                      coalesce(count(case when %s then 1 end), 0),
	                      coalesce(sum(case when %s then cache_read_tokens end) * 100.0 /
	                        nullif(sum(case when %s then coalesce(input_tokens, 0) + cache_read_tokens + coalesce(cache_write_tokens, 0) end), 0), 0),
	                      coalesce(count(case when %s then 1 end), 0)
	               FROM activity_logs%s`,
		ttftEligible, ttftEligible, tpsEligible, tpsEligible, e2eEligible, e2eEligible,
		durationEligible, durationEligible, cacheEligible, cacheEligible, cacheEligible, statsWhereSQL)
	var total, failed int
	var avgFirstToken, avgTps, avgE2E, avgDuration, cacheHitRate float64
	var firstTokenSamples, tpsSamples, e2eSamples, durationSamples, cacheSamples int
	if err := s.db.QueryRow(statsQuery, statsArgs...).Scan(
		&total, &failed,
		&avgFirstToken, &firstTokenSamples,
		&avgTps, &tpsSamples,
		&avgE2E, &e2eSamples,
		&avgDuration, &durationSamples,
		&cacheHitRate, &cacheSamples,
	); err != nil {
		return model.ActivityLogPage{}, err
	}

	stats := model.ActivityStatistics{
		TotalCount:          total,
		FailedCount:         failed,
		AverageFirstTokenMs: avgFirstToken,
		FirstTokenSamples:   firstTokenSamples,
		AverageTps:          avgTps,
		TpsSamples:          tpsSamples,
		AverageE2eTps:       avgE2E,
		E2eTpsSamples:       e2eSamples,
		AverageDuration:     avgDuration,
		DurationSamples:     durationSamples,
		CacheHitRate:        cacheHitRate,
		CacheSamples:        cacheSamples,
	}

	// 2. 查询分页数据 (45 列完整查询)
	querySQL := fmt.Sprintf(`
		SELECT %s
		FROM activity_logs
		%s
		ORDER BY timestamp DESC
		LIMIT ? OFFSET ?`, fullActivityLogColumns, whereSQL)

	queryArgs := append(args, pageSize, offset)
	rows, err := s.db.Query(querySQL, queryArgs...)
	if err != nil {
		return model.ActivityLogPage{}, err
	}
	defer rows.Close()

	var items []model.ActivityLog
	for rows.Next() {
		l, err := scanFullActivityLog(rows)
		if err != nil {
			return model.ActivityLogPage{}, err
		}
		items = append(items, l)
	}

	filteredTotal := total
	if filter != nil && len(filter.Statuses) > 0 {
		countQuery := fmt.Sprintf("SELECT count(*) FROM activity_logs%s", whereSQL)
		if err := s.db.QueryRow(countQuery, args...).Scan(&filteredTotal); err != nil {
			return model.ActivityLogPage{}, err
		}
	}

	totalPages := (filteredTotal + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}

	return model.ActivityLogPage{
		Items:      items,
		Total:      filteredTotal,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
		Statistics: stats,
	}, nil
}

// GetTodayStats 获取今日请求量与近 50 条平均耗时
func (s *ActivityStore) GetTodayStats() (todayRequests int64, avgLatencySec float64, err error) {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	_ = s.db.QueryRow(`SELECT count(*) FROM activity_logs WHERE timestamp >= ?`, startOfDay).Scan(&todayRequests)
	var avgMs float64
	_ = s.db.QueryRow(`SELECT coalesce(avg(duration_ms), 0) FROM (SELECT duration_ms FROM activity_logs WHERE duration_ms > 0 ORDER BY timestamp DESC LIMIT 50)`).Scan(&avgMs)
	avgLatencySec = avgMs / 1000.0
	return
}

// QueryLogsFilter 基于结构化过滤器分页查询日志
func (s *ActivityStore) QueryLogsFilter(filter model.ActivityLogFilter) (model.ActivityLogPage, error) {
	return s.QueryLogsMulti(filter.Page, filter.PageSize, filter.Search, filter.ModelID, filter.StatusCode, &filter)
}

// GetModelLatencyOverview 结构化查询当前筛选范围内的全量模型耗时与生成速率统计。
//
// 统计范围为当前筛选条件下的整库全量历史数据，与 QueryLogsMulti 的 6 大 KPI 卡片保持完全一致的口径与作用域。
func (s *ActivityStore) GetModelLatencyOverview(filter model.ActivityLogFilter) (model.ModelLatencyOverview, error) {
	emptyOverview := model.ModelLatencyOverview{
		ActiveModelCount:       0,
		TotalCompletedRequests: 0,
		OverallAvgTtft:         nil,
		OverallAvgTps:          nil,
		OverallAvgDuration:     0,
		MaxAvgTtft:             1,
		MaxAvgTps:              100.0,
		MaxAvgDuration:         1,
		Models:                 []model.ModelLatencyStat{},
	}
	if s.db == nil {
		return emptyOverview, fmt.Errorf("数据库未初始化")
	}

	whereSQL, args := buildActivityWhere(filter.Search, filter.ModelID, filter.StatusCode, &filter)

	// 查询当前筛选范围内全部记录的指标关键列（不取大字段报文，极速轻量扫描）
	querySQL := fmt.Sprintf(`SELECT
		coalesce(model_id, ''),
		coalesce(model_identity_json, ''),
		coalesce(status_code, 0),
		coalesce(first_token_ms, 0),
		coalesce(duration_ms, 0),
		coalesce(tokens_per_second, 0),
		coalesce(speed_metrics_version, 0),
		coalesce(speed_unmeasurable_reason, ''),
		coalesce(max_chunk_gap_ms, 0),
		coalesce(stall_count, 0)
	FROM activity_logs%s`, whereSQL)

	rows, err := s.db.Query(querySQL, args...)
	if err != nil {
		return emptyOverview, fmt.Errorf("查询模型延迟日志失败: %w", err)
	}
	defer rows.Close()

	type rawRow struct {
		modelID                 string
		modelIdentityJSON       string
		statusCode              int
		firstTokenMs            int64
		durationMs              int64
		tokensPerSecond         float64
		speedMetricsVersion     int
		speedUnmeasurableReason string
		maxChunkGapMs           int64
		stallCount              int
	}

	type modelBucket struct {
		identityModelID string
		displayName     *string
		totalRequests   int
		completedCount  int
		firstTokenList  []int64
		durationList    []int64
		tpsList         []float64
		gapList         []int64
		totalStallCount int
	}

	buckets := make(map[string]*modelBucket)
	var allValidTtft []int64
	var allValidTps []float64
	var totalCompletedAll int
	var totalDurationAllMs int64

	for rows.Next() {
		var r rawRow
		if err := rows.Scan(
			&r.modelID,
			&r.modelIdentityJSON,
			&r.statusCode,
			&r.firstTokenMs,
			&r.durationMs,
			&r.tokensPerSecond,
			&r.speedMetricsVersion,
			&r.speedUnmeasurableReason,
			&r.maxChunkGapMs,
			&r.stallCount,
		); err != nil {
			return emptyOverview, err
		}

		primaryID, displayName := resolveModelIdentityDoc(r.modelIdentityJSON, r.modelID)
		if primaryID == "" {
			continue
		}

		b, exists := buckets[primaryID]
		if !exists {
			b = &modelBucket{
				identityModelID: primaryID,
				displayName:     displayName,
			}
			buckets[primaryID] = b
		} else if b.displayName == nil && displayName != nil {
			b.displayName = displayName
		}

		b.totalRequests++
		isSuccess := r.statusCode >= 200 && r.statusCode < 400

		if isSuccess {
			if r.durationMs > 0 {
				b.completedCount++
				b.durationList = append(b.durationList, r.durationMs)
				totalCompletedAll++
				totalDurationAllMs += r.durationMs
			}

			// 首字样本：与主界面 statsQuery 保持一致 (first_token_ms > 0)
			if r.firstTokenMs > 0 {
				b.firstTokenList = append(b.firstTokenList, r.firstTokenMs)
				allValidTtft = append(allValidTtft, r.firstTokenMs)
			}

			// TPS 样本：要求 Version 5 且无不可测原因
			if r.tokensPerSecond > 0 && r.speedMetricsVersion == 5 && r.speedUnmeasurableReason == "" {
				b.tpsList = append(b.tpsList, r.tokensPerSecond)
				allValidTps = append(allValidTps, r.tokensPerSecond)
			}

			if r.maxChunkGapMs > 0 {
				b.gapList = append(b.gapList, r.maxChunkGapMs)
			}
			b.totalStallCount += r.stallCount
		}
	}

	statsList := make([]model.ModelLatencyStat, 0, len(buckets))
	for _, b := range buckets {
		var avgTtft int64
		var minTtft int64
		var maxTtft int64
		if len(b.firstTokenList) > 0 {
			var sum int64
			minTtft = b.firstTokenList[0]
			maxTtft = b.firstTokenList[0]
			for _, v := range b.firstTokenList {
				sum += v
				if v < minTtft {
					minTtft = v
				}
				if v > maxTtft {
					maxTtft = v
				}
			}
			avgTtft = sum / int64(len(b.firstTokenList))
		}

		var avgDuration int64
		var minDuration int64
		var maxDuration int64
		if len(b.durationList) > 0 {
			var sum int64
			minDuration = b.durationList[0]
			maxDuration = b.durationList[0]
			for _, v := range b.durationList {
				sum += v
				if v < minDuration {
					minDuration = v
				}
				if v > maxDuration {
					maxDuration = v
				}
			}
			avgDuration = sum / int64(len(b.durationList))
		}

		var avgTpsPtr *float64
		var minTpsPtr *float64
		var maxTpsPtr *float64
		if len(b.tpsList) > 0 {
			var sum float64
			minVal := b.tpsList[0]
			maxVal := b.tpsList[0]
			for _, v := range b.tpsList {
				sum += v
				if v < minVal {
					minVal = v
				}
				if v > maxVal {
					maxVal = v
				}
			}
			avgVal := sum / float64(len(b.tpsList))
			avgTpsPtr = &avgVal
			minTpsPtr = &minVal
			maxTpsPtr = &maxVal
		}

		stat := model.ModelLatencyStat{
			ModelID:               b.identityModelID,
			DisplayName:           b.displayName,
			SampleCount:           len(b.firstTokenList),
			AverageFirstTokenMs:   avgTtft,
			MinFirstTokenMs:       minTtft,
			MaxFirstTokenMs:       maxTtft,
			P50FirstTokenMs:       calculateIntPercentile(b.firstTokenList, 50),
			P95FirstTokenMs:       calculateIntPercentile(b.firstTokenList, 95),
			AverageDurationMs:     avgDuration,
			MinDurationMs:         minDuration,
			MaxDurationMs:         maxDuration,
			P50DurationMs:         calculateIntPercentile(b.durationList, 50),
			P95DurationMs:         calculateIntPercentile(b.durationList, 95),
			AverageTps:            avgTpsPtr,
			MinTps:                minTpsPtr,
			MaxTps:                maxTpsPtr,
			P50Tps:                calculateFloatPercentile(b.tpsList, 50),
			ThroughputSampleCount: len(b.tpsList),
			P95MaxChunkGapMs:      calculateIntPercentile(b.gapList, 95),
			TotalStallCount:       b.totalStallCount,
			CompletedCount:        b.completedCount,
			TotalRequests:         b.totalRequests,
		}
		statsList = append(statsList, stat)
	}

	// 排序逻辑与前端 1:1 对齐：有数据优先 -> 请求数降序 -> 均值升序
	sort.Slice(statsList, func(i, j int) bool {
		a := statsList[i]
		b := statsList[j]
		aHasData := a.SampleCount > 0 || a.CompletedCount > 0
		bHasData := b.SampleCount > 0 || b.CompletedCount > 0
		if aHasData != bHasData {
			return aHasData
		}
		if a.TotalRequests != b.TotalRequests {
			return a.TotalRequests > b.TotalRequests
		}
		aMetric := a.AverageDurationMs
		if a.SampleCount > 0 {
			aMetric = a.AverageFirstTokenMs
		}
		bMetric := b.AverageDurationMs
		if b.SampleCount > 0 {
			bMetric = b.AverageFirstTokenMs
		}
		return aMetric < bMetric
	})

	// 计算全局 OverallSummary
	validStats := make([]model.ModelLatencyStat, 0, len(statsList))
	for _, s := range statsList {
		if s.SampleCount > 0 || s.CompletedCount > 0 {
			validStats = append(validStats, s)
		}
	}

	var overallAvgTtft *int64
	if len(allValidTtft) > 0 {
		var sum int64
		for _, v := range allValidTtft {
			sum += v
		}
		avg := sum / int64(len(allValidTtft))
		overallAvgTtft = &avg
	}

	var overallAvgTps *float64
	if len(allValidTps) > 0 {
		var sum float64
		for _, v := range allValidTps {
			sum += v
		}
		avg := sum / float64(len(allValidTps))
		overallAvgTps = &avg
	}

	var overallAvgDuration int64
	if totalCompletedAll > 0 {
		overallAvgDuration = totalDurationAllMs / int64(totalCompletedAll)
	}

	var maxAvgTtft int64 = 1
	var maxAvgTps float64 = 100.0
	var maxAvgDuration int64 = 1
	for _, s := range validStats {
		if s.AverageFirstTokenMs > maxAvgTtft {
			maxAvgTtft = s.AverageFirstTokenMs
		}
		if s.AverageTps != nil && *s.AverageTps > maxAvgTps {
			maxAvgTps = *s.AverageTps
		}
		if s.AverageDurationMs > maxAvgDuration {
			maxAvgDuration = s.AverageDurationMs
		}
	}

	return model.ModelLatencyOverview{
		ActiveModelCount:       len(validStats),
		TotalCompletedRequests: totalCompletedAll,
		OverallAvgTtft:         overallAvgTtft,
		OverallAvgTps:          overallAvgTps,
		OverallAvgDuration:     overallAvgDuration,
		MaxAvgTtft:             maxAvgTtft,
		MaxAvgTps:              maxAvgTps,
		MaxAvgDuration:         maxAvgDuration,
		Models:                 statsList,
	}, nil
}

type modelIdentityDoc struct {
	PrimaryModelID           string `json:"primaryModelId"`
	PrimaryModelIDSnake      string `json:"primary_model_id"`
	RuntimeModelID           string `json:"runtimeModelId"`
	RuntimeModelIDSnake      string `json:"runtime_model_id"`
	DisplayName              string `json:"displayName"`
	DisplayNameSnake         string `json:"display_name"`
	DetailedDisplayName      string `json:"detailedDisplayName"`
	DetailedDisplayNameSnake string `json:"detailed_display_name"`
}

func resolveModelIdentityDoc(rawJSON, fallbackModelID string) (primaryID string, displayName *string) {
	if s := strings.TrimSpace(rawJSON); s != "" {
		var doc modelIdentityDoc
		if err := json.Unmarshal([]byte(s), &doc); err == nil {
			id := doc.PrimaryModelID
			if id == "" {
				id = doc.PrimaryModelIDSnake
			}
			if id == "" {
				id = doc.RuntimeModelID
			}
			if id == "" {
				id = doc.RuntimeModelIDSnake
			}
			if id != "" {
				name := doc.DetailedDisplayName
				if name == "" {
					name = doc.DetailedDisplayNameSnake
				}
				if name == "" {
					name = doc.DisplayName
				}
				if name == "" {
					name = doc.DisplayNameSnake
				}
				var ptr *string
				if strings.TrimSpace(name) != "" {
					cleanName := strings.TrimSpace(name)
					ptr = &cleanName
				}
				return id, ptr
			}
		}
	}
	if s := strings.TrimSpace(fallbackModelID); s != "" {
		return s, nil
	}
	return "", nil
}

func calculateIntPercentile(values []int64, percentile float64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := make([]int64, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	idx := int(math.Ceil(percentile/100.0*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func calculateFloatPercentile(values []float64, percentile float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	sorted := make([]float64, len(values))
	copy(sorted, values)
	sort.Float64s(sorted)
	idx := int(math.Ceil(percentile/100.0*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	res := sorted[idx]
	return &res
}

// ActivityFilterFacets 返回筛选面板各维度的候选值及真实命中计数。
//
// 1:1 对齐 Kotlin `ActivityFilterDialog` 的
// clientCounts / endpointCounts / routeCounts / statusCounts 入参来源。
func (s *ActivityStore) ActivityFilterFacets(limit int) (model.ActivityFilterFacets, error) {
	facets := model.ActivityFilterFacets{
		Clients:           []model.ActivityFilterFacet{},
		Endpoints:         []model.ActivityFilterFacet{},
		Routes:            []model.ActivityFilterFacet{},
		Statuses:          []model.ActivityFilterFacet{},
		CompressionStates: []model.ActivityFilterFacet{},
	}
	if limit <= 0 {
		limit = 50
	}
	if s.db == nil {
		return facets, nil
	}

	groupQueries := []struct {
		column string
		out    *[]model.ActivityFilterFacet
	}{
		{"path", &facets.Endpoints},
		{"coalesce(compression_state, '')", &facets.CompressionStates},
	}
	for _, q := range groupQueries {
		rows, err := s.db.Query(
			"SELECT "+q.column+" AS k, count(*) AS c FROM activity_logs WHERE "+q.column+" IS NOT NULL AND "+q.column+" != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?",
			limit,
		)
		if err != nil {
			continue
		}
		for rows.Next() {
			var f model.ActivityFilterFacet
			if err := rows.Scan(&f.Key, &f.Count); err == nil {
				*q.out = append(*q.out, f)
			}
		}
		rows.Close()
	}

	// 来源客户端：按归并 kind 聚合（1:1 对齐 CMP ActivityClientKind 六类归并）。
	// 复用查询层同一 CASE 派生表达式，保证 facets 计数与 clients 过滤口径一致。
	clientRows, err := s.db.Query(
		"SELECT "+clientKindCaseSQL()+" AS k, count(*) AS c FROM activity_logs WHERE client_source IS NOT NULL AND client_source != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?",
		limit,
	)
	if err == nil {
		for clientRows.Next() {
			var f model.ActivityFilterFacet
			if err := clientRows.Scan(&f.Key, &f.Count); err == nil {
				facets.Clients = append(facets.Clients, f)
			}
		}
		clientRows.Close()
	}

	// 路由维度：按 CMP routeKey 归并为官方直连 / 未知服务商 / 服务商名。
	routeRows, err := s.db.Query(
		"SELECT "+activityRouteKeySQL()+" AS k, count(*) AS c FROM activity_logs GROUP BY k ORDER BY c DESC, k ASC LIMIT ?",
		limit,
	)
	if err == nil {
		for routeRows.Next() {
			var f model.ActivityFilterFacet
			if err := routeRows.Scan(&f.Key, &f.Count); err == nil {
				facets.Routes = append(facets.Routes, f)
			}
		}
		routeRows.Close()
	}

	// 状态码分档：成功（2xx–3xx）/ 失败（4xx–5xx）/ 在途 / 有重试
	// （1:1 对齐 CMP ActivityStatusKind）。
	statusRows, err := s.db.Query(`SELECT
		coalesce(sum(case when status_code >= 200 and status_code < 400 then 1 else 0 end), 0),
		coalesce(sum(case when status_code >= 400 then 1 else 0 end), 0),
		coalesce(sum(case when status_code = 0 or status_code is null then 1 else 0 end), 0),
		coalesce(sum(case when retry_count > 0 then 1 else 0 end), 0)
		FROM activity_logs`)
	if err == nil {
		if statusRows.Next() {
			var success, failed, pending, retried int64
			if err := statusRows.Scan(&success, &failed, &pending, &retried); err == nil {
				facets.Statuses = append(facets.Statuses,
					model.ActivityFilterFacet{Key: "success", Count: success},
					model.ActivityFilterFacet{Key: "failed", Count: failed},
					model.ActivityFilterFacet{Key: "pending", Count: pending},
					model.ActivityFilterFacet{Key: "retried", Count: retried},
				)
			}
		}
		statusRows.Close()
	}

	return facets, nil
}

// GetPayload 获取请求/响应 Payload 明细
func (s *ActivityStore) GetPayload(logID string) (*model.ActivityPayload, error) {
	row := s.db.QueryRow(`
		SELECT log_id, request_headers_json, request_body, response_headers_json, response_body
		FROM activity_payloads
		WHERE log_id = ?`, logID)

	var p model.ActivityPayload
	err := row.Scan(&p.LogID, &p.RequestHeadersJSON, &p.RequestBody, &p.ResponseHeadersJSON, &p.ResponseBody)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// GetUsageMetrics 聚合用量指标
func (s *ActivityStore) GetUsageMetrics() (map[string]any, error) {
	totalReqs, totalTokens, err := s.GetSummary()
	if err != nil {
		return nil, err
	}

	// 统计模型分布
	rows, err := s.db.Query(`
		SELECT coalesce(model_id, 'unknown'), count(*), coalesce(sum(total_tokens), 0)
		FROM activity_logs
		GROUP BY model_id
		ORDER BY count(*) DESC
		LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var modelStats []map[string]any
	for rows.Next() {
		var modelID string
		var count int64
		var tokens int64
		if err := rows.Scan(&modelID, &count, &tokens); err == nil {
			modelStats = append(modelStats, map[string]any{
				"model_id":     modelID,
				"requests":     count,
				"total_tokens": tokens,
			})
		}
	}

	// 统计按客户端分布
	cRows, err := s.db.Query(`
		SELECT coalesce(client_source, 'unknown'), count(*), coalesce(sum(total_tokens), 0)
		FROM activity_logs
		GROUP BY client_source
		ORDER BY count(*) DESC`)
	if err == nil {
		defer cRows.Close()
	}
	var clientStats []map[string]any
	if err == nil {
		for cRows.Next() {
			var client string
			var count int64
			var tokens int64
			if err := cRows.Scan(&client, &count, &tokens); err == nil {
				clientStats = append(clientStats, map[string]any{
					"client":       client,
					"requests":     count,
					"total_tokens": tokens,
				})
			}
		}
	}

	return map[string]any{
		"total_requests": totalReqs,
		"total_tokens":   totalTokens,
		"by_models":      modelStats,
		"by_clients":     clientStats,
	}, nil
}

// PruneLogs 按保留天数清理过期记录并触发 WAL Checkpoint
func (s *ActivityStore) PruneLogs(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays < 1 {
		retentionDays = 7
	} else if retentionDays > 30 {
		retentionDays = 30
	}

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

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit pruning: %w", err)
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
func (s *ActivityStore) ClearLogs() error {
	if _, err := s.db.Exec(`DELETE FROM activity_logs; DELETE FROM activity_payloads;`); err != nil {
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
