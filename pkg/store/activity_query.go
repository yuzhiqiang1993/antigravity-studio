package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// HTTP 状态码保留上游原值，流读取等终态错误通过错误字段判定。
const (
	activityHasErrorSQL = "(coalesce(error_source, '') <> '' OR coalesce(error_message, '') <> '')"
	activitySuccessSQL  = "(status_code >= 200 AND status_code < 400 AND NOT " + activityHasErrorSQL + ")"
	activityFailedSQL   = "(status_code >= 400 OR " + activityHasErrorSQL + ")"
	activityPendingSQL  = "((status_code = 0 OR status_code IS NULL) AND NOT " + activityHasErrorSQL + ")"
)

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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// GetSummary 获取汇总统计指标
func (s *ActivityStore) GetSummary() (totalRequests int64, totalTokens int64, err error) {
	row := s.db.QueryRow(`SELECT count(*), coalesce(sum(total_tokens), 0) FROM activity_logs`)
	err = row.Scan(&totalRequests, &totalTokens)
	return
}

// SessionTokenStats 会话级 Token 聚合与最新上下文快照
type SessionTokenStats struct {
	TotalTokens      int64
	ModelCallCount   int
	ContextTokens    int64
	ContextBreakdown *model.ContextBreakdown
	LastModelID      string
}

// SumTokensBySession 按 session_id 聚合真实 Token 消耗。
//
// 供会话列表展示真实用量，替代「按步数推算」的伪数据；无记录的会话不出现在结果中。
func (s *ActivityStore) SumTokensBySession() (map[string]int64, error) {
	stats, err := s.QuerySessionTokenStats()
	if err != nil {
		return nil, err
	}
	result := make(map[string]int64, len(stats))
	for id, st := range stats {
		result[id] = st.TotalTokens
	}
	return result, nil
}

// QuerySessionTokenStats 按 session_id 汇总累计 Token 并提取该会话最新一轮有效主对话请求的上下文水位。
//
// 上下文水位排除子代理 (is_subagent=1) 与辅助任务 (title_generation/chapter_title/agent_monitoring/web_search/terminal_classifier/compression_task)，
// 避免生成会话标题等百级 Token 的后台请求冲掉真实长对话上下文。
func (s *ActivityStore) QuerySessionTokenStats() (map[string]SessionTokenStats, error) {
	rows, err := s.db.Query(`
		SELECT session_id,
		       coalesce(sum(total_tokens), 0),
		       sum(CASE
		           WHEN status_code >= 200 AND status_code < 400
		            AND coalesce(is_subagent, 0) = 0
		            AND coalesce(lower(compression_state), '') NOT IN ('title_generation', 'chapter_title', 'agent_monitoring', 'web_search', 'terminal_classifier', 'compression_task')
		           THEN 1 ELSE 0
		       END)
		FROM activity_logs
		WHERE session_id IS NOT NULL AND session_id <> ''
		GROUP BY session_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]SessionTokenStats)
	for rows.Next() {
		var sessionID string
		var tokens int64
		var modelCalls int
		if err := rows.Scan(&sessionID, &tokens, &modelCalls); err != nil {
			return nil, err
		}
		result[sessionID] = SessionTokenStats{TotalTokens: tokens, ModelCallCount: modelCalls}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	ctxRows, err := s.db.Query(`
		WITH ranked AS (
			SELECT session_id,
			       coalesce(input_tokens, 0) + coalesce(cache_read_tokens, 0) + coalesce(cache_write_tokens, 0) + coalesce(output_tokens, 0) AS ctx_tokens,
			       coalesce(model_id, '') AS model_id,
			       coalesce(extra_metadata_json, '') AS extra_metadata_json,
			       row_number() OVER (PARTITION BY session_id ORDER BY timestamp DESC, rowid DESC) AS rn
			FROM activity_logs
			WHERE session_id IS NOT NULL AND session_id <> ''
			  AND status_code >= 200 AND status_code < 400
			  AND is_subagent = 0
			  AND coalesce(lower(compression_state), '') NOT IN ('title_generation', 'chapter_title', 'agent_monitoring', 'web_search', 'terminal_classifier', 'compression_task')
			  AND (coalesce(input_tokens, 0) + coalesce(cache_read_tokens, 0) + coalesce(cache_write_tokens, 0) + coalesce(output_tokens, 0)) > 0
		)
		SELECT session_id, ctx_tokens, model_id, extra_metadata_json
		FROM ranked
		WHERE rn = 1`)
	if err != nil {
		return result, nil
	}
	defer ctxRows.Close()

	for ctxRows.Next() {
		var sessionID, modelID, extraMetaJSON string
		var ctxTokens int64
		if err := ctxRows.Scan(&sessionID, &ctxTokens, &modelID, &extraMetaJSON); err != nil {
			continue
		}
		entry := result[sessionID]
		entry.ContextTokens = ctxTokens
		entry.LastModelID = modelID
		entry.ContextBreakdown = parseContextBreakdownFromExtraMetadata(extraMetaJSON)
		result[sessionID] = entry
	}
	return result, nil
}

func parseContextBreakdownFromExtraMetadata(raw string) *model.ContextBreakdown {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.Contains(trimmed, `"context_breakdown"`) {
		return nil
	}
	var payload struct {
		ContextBreakdown *model.ContextBreakdown `json:"context_breakdown"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return nil
	}
	return payload.ContextBreakdown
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
	{terms: []string{"安全审查", "安全复审", "安全护栏", "护栏", "safety", "monitoring", "agent_monitoring"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"agent_monitoring"}},
	{terms: []string{"上下文压缩", "压缩任务", "checkpoint"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"compression_task"}},
	{terms: []string{"压缩上下文", "已压缩", "checkpoint"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"compressed"}},
	{terms: []string{"生成标题", "会话标题", "会话标题生成", "标题生成", "title"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"title_generation"}},
	{terms: []string{"章节标题", "章节标题生成", "章节", "chapter", "chapter_title"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"chapter_title"}},
	{terms: []string{"终端检测", "终端交互检测", "终端交互", "终端输入", "终端", "terminal", "stdin", "interaction"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []any{"terminal_classifier"}},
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
	{terms: []string{"检索文件", "代码检索", "代码搜索", "search", "grep", "glob", "ripgrep"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('grep_search', 'find_by_name', 'list_dir', 'glob', 'ripgrep', 'search_code')"}},
	{terms: []string{"查看文件", "文件阅读", "读取文件", "view", "read"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('view_file', 'read_resource', 'read_file', 'view_file_outline', 'view_code_item', 'read_notebook')"}},
	{terms: []string{"创建文件", "write", "create"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('write_to_file', 'write_file', 'create_file')"}},
	{terms: []string{"编辑文件", "修改文件", "代码编辑", "修改代码", "edit"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('replace_file_content', 'multi_replace_file_content', 'edit_file', 'modify_file', 'notebook_edit')"}},
	{terms: []string{"删除文件", "delete", "remove"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('delete_file', 'remove_file')"}},
	{terms: []string{"执行命令", "命令执行", "终端命令", "command", "run", "bash"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('run_command', 'bash', 'execute_command', 'run_shell_command')"}},
	{terms: []string{"查看终端", "终端交互", "terminal", "manage_task"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('command_status', 'send_command_input', 'read_terminal', 'manage_task')"}},
	{terms: []string{"联网搜索", "网页搜索", "联网检索", "web_search"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('search_web', 'web_search')"}},
	{terms: []string{"读取网页", "网页搜索", "fetch", "url"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('read_url_content', 'fetch_url', 'web_fetch')"}},
	{terms: []string{"操作浏览器", "浏览器", "browser", "playwright", "chrome-devtools", "puppeteer"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('open_browser_url', 'read_browser_page', 'click_browser_pixel', 'capture_browser_screenshot', 'browser_subagent') OR lower(coalesce(tool_call_name, '')) LIKE 'browser\\_%' ESCAPE '\\' OR lower(coalesce(tool_call_name, '')) LIKE '%playwright%' OR lower(coalesce(tool_call_name, '')) LIKE '%chrome-devtools%' OR lower(coalesce(tool_call_name, '')) LIKE '%puppeteer%'"}},
	{terms: []string{"规划任务", "task_boundary", "todo", "schedule"}, clauses: []string{"lower(coalesce(tool_call_name, '')) IN ('task_boundary', 'todo_write', 'update_task', 'schedule')"}},
	{terms: []string{"等待确认", "ask_question"}, clauses: []string{"lower(coalesce(tool_call_name, '')) = 'ask_question'"}},
	{terms: []string{"生成回复", "notify_user"}, clauses: []string{"lower(coalesce(tool_call_name, '')) = 'notify_user'"}},
	{terms: []string{"唤起子代理", "管理子代理", "定义子代理", "发送消息", "蜂群调度", "读取看板", "等待协作", "委派代理", "子代理", "多代理", "蜂群", "subagent", "swarm"}, clauses: []string{"is_subagent = 1 OR lower(coalesce(tool_call_name, '')) IN ('invoke_subagent', 'agent', 'task', 'manage_subagents', 'send_message', 'define_subagent', 'swarm', 'read_board', 'post_message', 'swarm_wait')"}},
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

type activityTimeBounds struct {
	start, end int64
}

func resolveActivityTimeBounds(filter *model.ActivityLogFilter, now time.Time) (*activityTimeBounds, error) {
	if filter == nil {
		return nil, nil
	}
	switch filter.TimeRange {
	case "", "all":
		return nil, nil
	case "today", "1d", "24h", "7d", "14d", "30d":
	case "custom":
		if filter.CustomRange == nil {
			return nil, fmt.Errorf("自定义日志时间范围缺少 custom_range")
		}
	default:
		return nil, fmt.Errorf("不支持的日志时间范围 %q", filter.TimeRange)
	}
	start, end, valid := usageTimeRange(filter.TimeRange, filter.CustomRange, now)
	if !valid {
		return nil, fmt.Errorf("无效的日志时间范围 %q：日期和时间必须有效，且开始时间须早于结束时间", filter.TimeRange)
	}
	return &activityTimeBounds{start: start, end: end}, nil
}

// buildActivityWhere 构造日志查询的多维过滤 WHERE 子句与绑定参数（对齐 CMP 筛选口径）。
func buildActivityWhere(
	search, modelID string,
	statusCode int,
	filter *model.ActivityLogFilter,
	bounds *activityTimeBounds,
) (string, []any) {
	return buildActivityWhereInternal(search, modelID, statusCode, filter, bounds, true)
}

// buildActivityWhereWithoutStatus 构造不含状态过滤的 WHERE 子句（用于统计全量基数与异常数）。
func buildActivityWhereWithoutStatus(
	search, modelID string,
	statusCode int,
	filter *model.ActivityLogFilter,
	bounds *activityTimeBounds,
) (string, []any) {
	return buildActivityWhereInternal(search, modelID, statusCode, filter, bounds, false)
}

func buildActivityWhereInternal(
	search, modelID string,
	statusCode int,
	filter *model.ActivityLogFilter,
	bounds *activityTimeBounds,
	includeStatus bool,
) (string, []any) {
	whereClauses := []string{"1=1"}
	var args []any

	if bounds != nil {
		whereClauses = append(whereClauses, "timestamp >= ?", "timestamp <= ?")
		args = append(args, bounds.start, bounds.end)
	}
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
					bands = append(bands, activitySuccessSQL)
				case "failed":
					bands = append(bands, activityFailedSQL)
				case "pending":
					bands = append(bands, activityPendingSQL)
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
		if len(filter.ExcludeCompressionStates) > 0 {
			clause, clauseArgs := inClause("coalesce(compression_state, '')", filter.ExcludeCompressionStates)
			whereClauses = append(whereClauses, "NOT ("+clause+")")
			args = append(args, clauseArgs...)
		}
		if len(filter.Models) > 0 {
			clause, clauseArgs := inClause("coalesce(model_id, '')", filter.Models)
			whereClauses = append(whereClauses, clause)
			args = append(args, clauseArgs...)
		}
		if len(filter.Sessions) > 0 {
			clause, clauseArgs := inClause("coalesce(nullif(json_extract(extra_metadata_json, '$.parent_session_id'), ''), session_id)", filter.Sessions)
			whereClauses = append(whereClauses, clause)
			args = append(args, clauseArgs...)
		}
		if filter.OnlyAiChat {
			// 对齐 CMP isAiChatRequest：排除压缩任务/标题生成/联网搜索等辅助请求，
			// 覆盖官方生成路径与 BYOK 的 chat / messages / responses 协议。
			whereClauses = append(whereClauses, "(lower(path) LIKE '%generatecontent%' OR lower(path) LIKE '%chat%' OR lower(path) LIKE '%complet%' OR lower(path) LIKE '%messages%' OR lower(path) LIKE '%responses%')")
			whereClauses = append(whereClauses, "(compression_state IS NULL OR lower(compression_state) NOT IN ('terminal_classifier', 'title_generation', 'chapter_title', 'agent_monitoring', 'web_search', 'compression_task'))")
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

	// 固定一次 now，避免滚动范围的列表、分页计数与去状态 KPI 使用不同边界。
	bounds, err := resolveActivityTimeBounds(filter, time.Now())
	if err != nil {
		return model.ActivityLogPage{}, err
	}
	whereSQL, args := buildActivityWhere(search, modelID, statusCode, filter, bounds)
	statsWhereSQL, statsArgs := buildActivityWhereWithoutStatus(search, modelID, statusCode, filter, bounds)

	// 1. 统计筛选范围内（不受状态过滤截断，确保全部/异常总数基线稳定）的 6 大 KPI。
	//    口径对齐 CMP `calculateActivityStatistics`：
	//    - 首字/耗时/速率只取成功请求（2xx–3xx 且无终态错误）；
	//    - 生成速率要求 Version 5 且无不可测原因，另给 E2E 回退；
	//    - 缓存命中率分母 = 输入 + 缓存读取 + 缓存写入。
	//    *Samples 为 0 时前端展示“--”，不能用 0 冒充真实测量值。
	const success = activitySuccessSQL
	const tpsEligible = success + " and tokens_per_second > 0 and speed_metrics_version = 5 and speed_unmeasurable_reason is null"
	const e2eEligible = success + " and output_tokens > 0 and duration_ms > 0"
	const ttftEligible = success + " and first_token_ms > 0"
	const durationEligible = success + " and duration_ms > 0"
	const cacheEligible = "input_tokens >= 0 and cache_read_tokens >= 0 and coalesce(cache_write_tokens, 0) >= 0"

	statsQuery := fmt.Sprintf(`SELECT count(*),
	                      coalesce(count(case when %s then 1 end), 0),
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
		activityFailedSQL, ttftEligible, ttftEligible, tpsEligible, tpsEligible, e2eEligible, e2eEligible,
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
	if err := rows.Err(); err != nil {
		return model.ActivityLogPage{}, err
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

// GetTodayStats 获取今日请求量与今日有效会话的平均耗时。
//
// 耗时统计口径对齐 QueryLogsMulti / ActivityStatistics（2xx–3xx、无终态错误且 duration_ms > 0），
// 真实反映成功会话从发出到完整完成的耗时，排除报错与限流中断造成的瞬间短时延干扰。
func (s *ActivityStore) GetTodayStats() (todayRequests int64, avgLatencySec float64, err error) {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	if err = s.db.QueryRow(`SELECT count(*) FROM activity_logs WHERE timestamp >= ?`, startOfDay).Scan(&todayRequests); err != nil {
		return
	}
	var avgMs float64
	if err = s.db.QueryRow(`SELECT coalesce(avg(duration_ms), 0) FROM activity_logs WHERE timestamp >= ? AND `+activitySuccessSQL+` AND duration_ms > 0`, startOfDay).Scan(&avgMs); err != nil {
		return
	}
	avgLatencySec = avgMs / 1000.0
	return
}

// GetTodayTrayMetrics 聚合今日运行指标快照（耗时、TPS 与最新模型）供系统状态栏与托盘使用。
func (s *ActivityStore) GetTodayTrayMetrics() (model.TodayTrayMetrics, error) {
	var metrics model.TodayTrayMetrics
	if s == nil || s.db == nil {
		return metrics, nil
	}
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()

	// 1–3. 今日请求数、成功会话平均耗时与平均 TPS 共用一次扫描。
	const tpsCond = activitySuccessSQL + ` AND tokens_per_second > 0 AND speed_metrics_version = 5 AND speed_unmeasurable_reason IS NULL`
	var avgMs float64
	if err := s.db.QueryRow(`
		SELECT count(*),
		       coalesce(avg(CASE WHEN `+activitySuccessSQL+` AND duration_ms > 0 THEN duration_ms END), 0),
		       coalesce(avg(CASE WHEN `+tpsCond+` THEN tokens_per_second END), 0)
		FROM activity_logs WHERE timestamp >= ?`, startOfDay).Scan(&metrics.TodayRequests, &avgMs, &metrics.AvgTPS); err != nil {
		// Scan 可能已写入部分结果；清零后逐项回退，保留独立的零值默认。
		metrics.TodayRequests, avgMs, metrics.AvgTPS = 0, 0, 0
		_ = s.db.QueryRow(`SELECT count(*) FROM activity_logs WHERE timestamp >= ?`, startOfDay).Scan(&metrics.TodayRequests)
		_ = s.db.QueryRow(`SELECT coalesce(avg(duration_ms), 0) FROM activity_logs WHERE timestamp >= ? AND `+activitySuccessSQL+` AND duration_ms > 0`, startOfDay).Scan(&avgMs)
		_ = s.db.QueryRow(`SELECT coalesce(avg(tokens_per_second), 0) FROM activity_logs WHERE timestamp >= ? AND `+tpsCond, startOfDay).Scan(&metrics.AvgTPS)
	}
	metrics.AvgLatencySec = avgMs / 1000.0

	// 4. 最新调用的模型展示名（优先复用 model_identity_json 中现成的可读展示名，避免暴露 byok-... 等内部 ID）
	rows, err := s.db.Query(`
		SELECT coalesce(model_id, ''), coalesce(model_identity_json, '')
		FROM activity_logs
		WHERE (trim(coalesce(model_id, '')) != '' AND lower(trim(model_id)) != 'unknown')
		   OR trim(coalesce(model_identity_json, '')) != ''
		ORDER BY timestamp DESC, rowid DESC
		LIMIT 5
	`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var rawModelID, rawIdentityJSON string
			if scanErr := rows.Scan(&rawModelID, &rawIdentityJSON); scanErr != nil {
				continue
			}
			if resolved := resolveTrayLatestModel(rawModelID, rawIdentityJSON); resolved != "" {
				metrics.LatestModel = resolved
				break
			}
		}
	}

	return metrics, nil
}

// QueryLogsFilter 基于结构化过滤器分页查询日志
func (s *ActivityStore) QueryLogsFilter(filter model.ActivityLogFilter) (model.ActivityLogPage, error) {
	return s.QueryLogsMulti(filter.Page, filter.PageSize, filter.Search, filter.ModelID, filter.StatusCode, &filter)
}

// ActivityFilterFacets 返回筛选面板各维度的候选值及真实命中计数。
//
// 1:1 对齐 Kotlin `ActivityFilterDialog` 的
// clientCounts / endpointCounts / routeCounts / statusCounts 入参来源。
func (s *ActivityStore) ActivityFilterFacets(limit int) (model.ActivityFilterFacets, error) {
	return s.ActivityFilterFacetsForQuery(limit, nil)
}

// ActivityFilterFacetsForQuery 仅按 query 的时间范围统计候选，不联动搜索、模型或其他维度。
func (s *ActivityStore) ActivityFilterFacetsForQuery(limit int, query *model.ActivityQuery) (model.ActivityFilterFacets, error) {
	facets := model.ActivityFilterFacets{
		Clients:           []model.ActivityFilterFacet{},
		Endpoints:         []model.ActivityFilterFacet{},
		Routes:            []model.ActivityFilterFacet{},
		Statuses:          []model.ActivityFilterFacet{},
		CompressionStates: []model.ActivityFilterFacet{},
		Models:            []model.ActivityFilterFacet{},
		Sessions:          []model.ActivityFilterFacet{},
	}
	if limit <= 0 {
		limit = 50
	}
	if s.db == nil {
		return facets, fmt.Errorf("数据库未初始化")
	}
	bounds, err := resolveActivityTimeBounds(query, time.Now())
	if err != nil {
		return facets, err
	}
	whereSQL, args := buildActivityWhere("", "", 0, nil, bounds)

	// 与查询过滤共用客户端和路由表达式，合并 6 组聚合扫描为单次 UNION ALL 查询
	var unionArgs []any
	for i := 0; i < 6; i++ {
		unionArgs = append(unionArgs, args...)
		unionArgs = append(unionArgs, limit)
	}

	combinedSQL := fmt.Sprintf(`
		SELECT 'endpoint' AS kind, k, c FROM (SELECT path AS k, count(*) AS c FROM activity_logs %s AND path IS NOT NULL AND path != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'compression' AS kind, k, c FROM (SELECT coalesce(compression_state, '') AS k, count(*) AS c FROM activity_logs %s AND coalesce(compression_state, '') != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'client' AS kind, k, c FROM (SELECT %s AS k, count(*) AS c FROM activity_logs %s AND client_source IS NOT NULL AND client_source != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'route' AS kind, k, c FROM (SELECT %s AS k, count(*) AS c FROM activity_logs %s GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'model' AS kind, k, c FROM (SELECT coalesce(model_id, '') AS k, count(*) AS c FROM activity_logs %s AND model_id IS NOT NULL AND model_id != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'session' AS kind, k, c FROM (SELECT coalesce(nullif(json_extract(extra_metadata_json, '$.parent_session_id'), ''), session_id) AS k, count(*) AS c FROM activity_logs %s AND session_id IS NOT NULL AND session_id != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
	`, whereSQL, whereSQL, clientKindCaseSQL(), whereSQL, activityRouteKeySQL(), whereSQL, whereSQL, whereSQL)

	rows, err := s.db.Query(combinedSQL, unionArgs...)
	if err != nil {
		return facets, fmt.Errorf("查询日志筛选项失败: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var kind string
		var f model.ActivityFilterFacet
		if err := rows.Scan(&kind, &f.Key, &f.Count); err != nil {
			return facets, fmt.Errorf("读取日志筛选项失败: %w", err)
		}
		switch kind {
		case "endpoint":
			facets.Endpoints = append(facets.Endpoints, f)
		case "compression":
			facets.CompressionStates = append(facets.CompressionStates, f)
		case "client":
			facets.Clients = append(facets.Clients, f)
		case "route":
			facets.Routes = append(facets.Routes, f)
		case "model":
			facets.Models = append(facets.Models, f)
		case "session":
			facets.Sessions = append(facets.Sessions, f)
		}
	}
	if err := rows.Err(); err != nil {
		return facets, fmt.Errorf("遍历日志筛选项失败: %w", err)
	}

	// 与状态筛选共用终态判断；重试仍与成功/失败/在途正交。
	var success, failed, pending, retried int64
	if err := s.db.QueryRow(`SELECT
		coalesce(sum(case when `+activitySuccessSQL+` then 1 else 0 end), 0),
		coalesce(sum(case when `+activityFailedSQL+` then 1 else 0 end), 0),
		coalesce(sum(case when `+activityPendingSQL+` then 1 else 0 end), 0),
		coalesce(sum(case when retry_count > 0 then 1 else 0 end), 0)
		FROM activity_logs`+whereSQL, args...).Scan(&success, &failed, &pending, &retried); err != nil {
		return facets, fmt.Errorf("查询日志状态计数失败: %w", err)
	}
	facets.Statuses = append(facets.Statuses,
		model.ActivityFilterFacet{Key: "success", Count: success},
		model.ActivityFilterFacet{Key: "failed", Count: failed},
		model.ActivityFilterFacet{Key: "pending", Count: pending},
		model.ActivityFilterFacet{Key: "retried", Count: retried},
	)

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

type trayModelIdentityDoc struct {
	DetailedDisplayName      string                          `json:"detailedDisplayName"`
	DetailedDisplayNameSnake string                          `json:"detailed_display_name"`
	DisplayName              string                          `json:"displayName"`
	DisplayNameSnake         string                          `json:"display_name"`
	CanonicalModelID         string                          `json:"canonicalModelId"`
	CanonicalModelIDSnake    string                          `json:"canonical_model_id"`
	ProviderModelID          string                          `json:"providerModelId"`
	ProviderModelIDSnake     string                          `json:"provider_model_id"`
	UpstreamModelID          string                          `json:"upstreamModelId"`
	UpstreamModelIDSnake     string                          `json:"upstream_model_id"`
	RequestedModelID         string                          `json:"requestedModelId"`
	RequestedModelIDSnake    string                          `json:"requested_model_id"`
	PrimaryModelID           string                          `json:"primaryModelId"`
	PrimaryModelIDSnake      string                          `json:"primary_model_id"`
	CatalogModelID           string                          `json:"catalogModelId"`
	CatalogModelIDSnake      string                          `json:"catalog_model_id"`
	ResponseModelID          string                          `json:"responseModelId"`
	ResponseModelIDSnake     string                          `json:"response_model_id"`
	RuntimeModelID           string                          `json:"runtimeModelId"`
	RuntimeModelIDSnake      string                          `json:"runtime_model_id"`
	ReasoningProfile         *model.ActivityReasoningProfile `json:"reasoning_profile"`
	ReasoningProfileCamel    *model.ActivityReasoningProfile `json:"reasoningProfile"`
}

func stripModelWrapperPrefix(raw string) string {
	s := strings.TrimSpace(raw)
	for {
		lower := strings.ToLower(s)
		trimmed := s
		for _, p := range []string{
			"official-variant:", "official-binding:",
			"variant:", "binding:", "catalog:", "runtime:",
			"models/",
		} {
			if strings.HasPrefix(lower, p) {
				trimmed = strings.TrimSpace(s[len(p):])
				break
			}
		}
		if trimmed == s {
			return s
		}
		s = trimmed
	}
}

func isInternalModelIdentifier(raw string) bool {
	cleaned := stripModelWrapperPrefix(raw)
	if cleaned == "" {
		return true
	}
	lower := strings.ToLower(cleaned)
	if lower == "unknown" {
		return true
	}
	for _, prefix := range []string{
		"byok-", "variant-", "binding-", "catalog-", "runtime-", "model_placeholder_",
		"tab_", "chat_", "internal_", "checkpointer", "summarizer",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return DefaultOfficialIdentityRegistry().isKnownInternal(lower)
}

func firstNonEmptyTrimmed(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// resolveTrayLatestModel 从活动日志的 model_id 与 model_identity_json 中解析最适合托盘/状态栏展示的模型名称：
// 1. 优先复用 BYOK/身份快照中现成的非脏 detailed_display_name / display_name；
// 2. 官方请求未写 display_name 时，保留非内部的 model_id，避免误退化为截断的 response_model_id；
// 3. 若 model_id 为内部合成或占位 ID，从身份快照挑选真实可读模型名或查动态注册表还原。
func resolveTrayLatestModel(rawModelID, rawIdentityJSON string) string {
	var doc trayModelIdentityDoc
	hasDoc := false
	if trimmedJSON := strings.TrimSpace(rawIdentityJSON); trimmedJSON != "" {
		if err := json.Unmarshal([]byte(trimmedJSON), &doc); err == nil {
			hasDoc = true
		}
	}

	if hasDoc {
		if detailed := firstNonEmptyTrimmed(doc.DetailedDisplayNameSnake, doc.DetailedDisplayName); detailed != "" && !isInternalModelIdentifier(detailed) && !upperConstantRegex.MatchString(detailed) {
			return detailed
		}
		if base := firstNonEmptyTrimmed(doc.DisplayNameSnake, doc.DisplayName); base != "" && !isInternalModelIdentifier(base) && !upperConstantRegex.MatchString(base) {
			profile := doc.ReasoningProfile
			if profile == nil {
				profile = doc.ReasoningProfileCamel
			}
			if profile != nil && profile.Level != nil {
				level := model.ReasoningLevel(strings.ToLower(strings.TrimSpace(string(*profile.Level))))
				if level != "" && level != model.ReasoningLevelOff {
					if label := model.ActivityReasoningLevelLabel(level); label != "" && !strings.Contains(strings.ToLower(base), strings.ToLower(label)) {
						return model.StripDisplayLevelSuffix(base) + " (" + label + ")"
					}
				}
			}
			return base
		}
	}

	cleanedModelID := stripModelWrapperPrefix(rawModelID)
	if cleanedModelID != "" && !isInternalModelIdentifier(cleanedModelID) {
		return cleanedModelID
	}

	reg := DefaultOfficialIdentityRegistry()
	if hasDoc {
		for _, candidate := range []string{
			doc.CanonicalModelIDSnake, doc.CanonicalModelID,
			doc.ProviderModelIDSnake, doc.ProviderModelID,
			doc.UpstreamModelIDSnake, doc.UpstreamModelID,
			doc.RequestedModelIDSnake, doc.RequestedModelID,
			doc.PrimaryModelIDSnake, doc.PrimaryModelID,
			doc.CatalogModelIDSnake, doc.CatalogModelID,
			doc.ResponseModelIDSnake, doc.ResponseModelID,
			doc.RuntimeModelIDSnake, doc.RuntimeModelID,
		} {
			if cleaned := stripModelWrapperPrefix(candidate); cleaned != "" && !isInternalModelIdentifier(cleaned) {
				return cleaned
			}
		}

		for _, placeholder := range []string{
			cleanedModelID,
			doc.CanonicalModelIDSnake, doc.CanonicalModelID,
			doc.UpstreamModelIDSnake, doc.UpstreamModelID,
			doc.RequestedModelIDSnake, doc.RequestedModelID,
			doc.RuntimeModelIDSnake, doc.RuntimeModelID,
		} {
			if canonical, ok := reg.LookupPlaceholder(placeholder); ok {
				return canonical
			}
		}
	} else if canonical, ok := reg.LookupPlaceholder(cleanedModelID); ok {
		return canonical
	}

	if strings.EqualFold(cleanedModelID, "unknown") {
		return ""
	}
	return cleanedModelID
}
