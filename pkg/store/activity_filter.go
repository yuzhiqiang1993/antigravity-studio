package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const activityGenerationPathSQL = `(lower(path) LIKE '%generatecontent%' OR lower(path) LIKE '%chat%' OR lower(path) LIKE '%complet%' OR lower(path) LIKE '%messages%' OR lower(path) LIKE '%responses%')`

// 一个查询只绑定一次已编码的过滤值，SQL 中的键和数组下标均由本地生成。
// SQLite 对常量 JSON 只需提取一次。列表通过 json_each 展开，IN 左侧保留可索引的列。
type activityBindings struct {
	Start, End     int64
	Pattern, Model string
	Status         int
	Aliases        []string
	Lists          [][]string
}

func (v *activityBindings) in(column string, values []string, nullable bool) string {
	if nullable && slices.Contains(values, "") {
		nonEmpty := make([]string, 0, len(values))
		for _, value := range values {
			if value != "" {
				nonEmpty = append(nonEmpty, value)
			}
		}
		missing := column + " IS NULL OR " + column + " = ''"
		if len(nonEmpty) == 0 {
			return "(" + missing + ")"
		}
		return "(" + v.in(column, nonEmpty, false) + " OR " + missing + ")"
	}
	// 客户端的归并值与原始值、会话与父会话共用同一组候选。
	index := len(v.Lists) - 1
	if index < 0 || !slices.Equal(v.Lists[index], values) {
		index++
		v.Lists = append(v.Lists, values)
	}
	return fmt.Sprintf("%s IN (SELECT value FROM json_each(?1,'$.Lists[%d]'))", column, index)
}

type activitySelection struct {
	base, band string
	values     string
}

func (q activitySelection) where() string {
	if q.band == "" {
		return q.base
	}
	return q.base + " AND " + q.band
}

func (q activitySelection) query(db *sql.DB, stmt string) (*sql.Rows, error) {
	if q.values == "" {
		return db.Query(stmt)
	}
	return db.Query(stmt, q.values)
}

func (q activitySelection) row(db *sql.DB, stmt string) *sql.Row {
	if q.values == "" {
		return db.QueryRow(stmt)
	}
	return db.QueryRow(stmt, q.values)
}

// activityRouteKeySQL 归并路由标识：官方直连 / 未知服务商 / 服务商名。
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
	args    []string
}

var compressionSearchGroups = []searchGroup{
	{terms: []string{"提示词优化", "prompt optimize", "prompt optimization", "prompt_optimize"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"prompt_optimize"}},
	{terms: []string{"下一句预测", "下一句預測", "next prompt prediction", "prompt prediction", "prompt_prediction"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"prompt_prediction"}},
	{terms: []string{"安全审查", "安全复审", "安全护栏", "护栏", "safety", "monitoring", "agent_monitoring"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"agent_monitoring"}},
	{terms: []string{"上下文压缩", "压缩任务", "checkpoint"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"compression_task"}},
	{terms: []string{"压缩上下文", "已压缩", "checkpoint"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"compressed"}},
	{terms: []string{"生成标题", "会话标题", "会话标题生成", "标题生成", "title"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"title_generation"}},
	{terms: []string{"章节标题", "章节标题生成", "章节", "chapter", "chapter_title"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"chapter_title"}},
	{terms: []string{"终端检测", "终端交互检测", "终端交互", "终端输入", "终端", "terminal", "stdin", "interaction"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"terminal_classifier"}},
	{terms: []string{"联网搜索", "搜索", "search"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"web_search"}},
	{terms: []string{"图像生成", "图片生成", "生图", "画图", "image generation", "image_generation", "image_gen", "nano banana"}, clauses: []string{"lower(coalesce(compression_state, '')) = ?"}, args: []string{"image_generation"}},
}

// endpointSearchGroups 把端点展示名/描述映射到路径片段；
var endpointSearchGroups = []searchGroup{
	{terms: []string{"服务连通性探测", "connectivity ping", "客户端网络连通", "liveness check"}, clauses: []string{"path = '/'"}},
	{terms: []string{"服务健康检查", "health check", "运行状态健康"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%health%"}},
	{terms: []string{"流式内容生成", "stream generation", "流式文本生成"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%streamgeneratecontent%"}},
	{terms: []string{"内容生成", "content generation", "单次文本生成"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%generatecontent%"}},
	{terms: []string{"代码智能补全", "code completion", "编辑器代码补全"}, clauses: []string{"lower(path) LIKE ? OR lower(path) LIKE ? OR lower(path) LIKE ?"}, args: []string{"%completecode%", "%inlinecompletion%", "%getcompletions%"}},
	{terms: []string{"指标数据上报", "telemetry", "性能监控"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%recordmetrics%"}},
	{terms: []string{"可用模型拉取", "available models", "模型目录"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%models%"}},
	{terms: []string{"账号配额同步", "quota sync", "账号配额"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%quotas%"}},
	{terms: []string{"用户资料同步", "user profile", "用户账号信息"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%userinfo%"}},
	{terms: []string{"实验特性检测", "experiment", "灰度"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%experiments%"}},
	{terms: []string{"新手指引", "onboarding", "引导"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%nuxes%"}},
	{terms: []string{"辅助模块配置", "assist config", "辅助配置"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%loadcodeassist%"}},
	{terms: []string{"企业策略", "admin controls", "管理员控制"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%fetchadmincontrols%"}},
	{terms: []string{"消息接口", "messages api", "anthropic messages"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%messages%"}},
	{terms: []string{"响应接口", "responses api", "openai responses"}, clauses: []string{"lower(path) LIKE ?"}, args: []string{"%responses%"}},
}

// routeSearchGroups 覆盖路由与重试的展示文案。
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
	{terms: []string{"生成图片", "图像生成", "生图", "画图", "generate_image", "image_generation"}, clauses: []string{"lower(coalesce(tool_call_name, '')) = 'generate_image' OR lower(coalesce(compression_state, '')) = 'image_generation'"}},
	{terms: []string{"唤起子代理", "管理子代理", "定义子代理", "发送消息", "蜂群调度", "读取看板", "等待协作", "委派代理", "子代理", "多代理", "蜂群", "subagent", "swarm"}, clauses: []string{"is_subagent = 1 OR lower(coalesce(tool_call_name, '')) IN ('invoke_subagent', 'agent', 'task', 'manage_subagents', 'send_message', 'define_subagent', 'swarm', 'read_board', 'post_message', 'swarm_wait')"}},
}

// semanticSearchClauses 语义搜索匹配：展示名/别名包含查询词即命中。
func semanticSearchClauses(search string) ([]string, []string) {
	query := strings.ToLower(strings.TrimSpace(search))
	if query == "" {
		return nil, nil
	}
	var clauses []string
	var args []string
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
	start, end, valid := UsageTimeRange(filter.TimeRange, filter.CustomRange, now)
	if !valid {
		return nil, fmt.Errorf("无效的日志时间范围 %q：日期和时间必须有效，且开始时间须早于结束时间", filter.TimeRange)
	}
	return &activityTimeBounds{start: start, end: end}, nil
}

func (v *activityBindings) searchClause(search string) string {
	// 富匹配字段：
	// 命中任一列即可（OR 连接），全部参数化；NULL 列 LIKE 结果为空、自然不命中。
	searchColumns := []string{
		"id", "path", "method", "model_id", "routed_account_email",
		"host_account_email", "session_id", "error_message", "error_source",
		"tool_call_name", "provider_name", "compression_state",
		// 模型身份与工具元数据以 JSON 文本存储：LIKE 可覆盖全部模型 ID、展示名
		// 以及工具 target / summary，无需为每个字段单独建列。
		"model_identity_json", "extra_metadata_json", "CAST(status_code AS TEXT)",
	}
	parts := make([]string, 0, len(searchColumns)+8)
	v.Pattern = "%" + search + "%"
	for _, col := range searchColumns {
		parts = append(parts, col+" LIKE json_extract(?1,'$.Pattern')")
	}
	aliases, values := semanticSearchClauses(search)
	v.Aliases = values
	index := 0
	for _, expr := range aliases {
		var clause strings.Builder
		for {
			before, tail, found := strings.Cut(expr, "?")
			clause.WriteString(before)
			if !found {
				break
			}
			fmt.Fprintf(&clause, "json_extract(?1,'$.Aliases[%d]')", index)
			index++
			expr = tail
		}
		parts = append(parts, clause.String())
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

// 分页和模型统计包含状态条件，其余统计以相同的基础条件计算。
func buildActivityWhere(search, modelID string, statusCode int, filter *model.ActivityLogFilter, bounds *activityTimeBounds) activitySelection {
	var q activitySelection
	var values activityBindings
	clauses := []string{"1=1"}
	if bounds != nil {
		values.Start, values.End = bounds.start, bounds.end
		clauses = append(clauses, "timestamp >= json_extract(?1,'$.Start')", "timestamp <= json_extract(?1,'$.End')")
	}
	if search != "" {
		clauses = append(clauses, values.searchClause(search))
	}
	if modelID != "" {
		values.Model = modelID
		clauses = append(clauses, "model_id = json_extract(?1,'$.Model')")
	}
	if statusCode > 0 {
		values.Status = statusCode
		clauses = append(clauses, "status_code = json_extract(?1,'$.Status')")
	}
	if filter != nil {
		if len(filter.Clients) > 0 {
			kind := values.in(clientKindCaseSQL(), filter.Clients, false)
			raw := values.in("client_source", filter.Clients, false)
			clauses = append(clauses, "("+kind+" OR "+raw+")")
		}
		if len(filter.Endpoints) > 0 {
			clauses = append(clauses, values.in("path", filter.Endpoints, false))
		}
		if len(filter.Routes) > 0 {
			clauses = append(clauses, values.in(activityRouteKeySQL(), filter.Routes, false))
		}
		q.band = buildActivityStatusBandsClause(filter.Statuses)
		if len(filter.CompressionStates) > 0 {
			clauses = append(clauses, values.in("compression_state", filter.CompressionStates, true))
		}
		if len(filter.ExcludeCompressionStates) > 0 {
			// 普通请求的状态可为 NULL。和正向筛选一样，只有显式排除空值时才过滤它。
			clauses = append(clauses, "NOT ("+values.in("coalesce(compression_state, '')", filter.ExcludeCompressionStates, false)+")")
		}
		if len(filter.Models) > 0 {
			clauses = append(clauses, values.in("model_id", filter.Models, true))
		}
		if len(filter.Sessions) > 0 {
			parent := values.in("json_extract(extra_metadata_json, '$.parent_session_id')", filter.Sessions, false)
			session := values.in("session_id", filter.Sessions, true)
			clauses = append(clauses, "((json_valid(extra_metadata_json) AND "+parent+") OR ("+session+" AND NOT (json_valid(extra_metadata_json) AND coalesce(json_extract(extra_metadata_json, '$.parent_session_id'), '') <> '')))")
		}
		if filter.OnlyAiChat {
			// Studio 辅助请求保留在默认 AI 请求列表；其余宿主后台辅助任务沿用既有排除口径。
			clauses = append(clauses, "("+activityStudioAuxiliarySQL+" OR ("+activityGenerationPathSQL+" AND (compression_state IS NULL OR lower(compression_state) NOT IN ("+activityAuxiliaryCompressionStatesSQL+"))))")
		}
	}
	q.base = " WHERE " + strings.Join(clauses, " AND ")
	if bounds != nil || search != "" || modelID != "" || statusCode > 0 || len(values.Lists) > 0 {
		data, _ := json.Marshal(values)
		q.values = string(data)
	}
	return q
}

func buildActivityStatusBandsClause(statuses []string) string {
	var bands []string
	for _, st := range statuses {
		switch st {
		case "success":
			bands = append(bands, activitySuccessSQL)
		case "failed":
			bands = append(bands, activityFailedSQL)
		case "pending":
			bands = append(bands, activityPendingSQL)
		case "retried":
			// 重试：发生过重试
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
	if len(bands) == 0 {
		return ""
	}
	return "(" + strings.Join(bands, " OR ") + ")"
}
