package service

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

// 会话目录构建（1:1 对齐 CMP `SessionRepositoryImpl` + `SessionDataSource`）。
//
// CMP 以"物理存储根目录"为唯一真相来源，每个根目录独立扫描：
//
//	~/.gemini/antigravity        → STANDALONE_APP（含 VS Code 扩展归类）
//	~/.gemini/antigravity-ide    → IDE
//	~/.gemini/antigravity-cli    → CLI
//
// 会话 ID 来自"宿主索引 + conversations 物理文件"两侧的并集，随后逐条解析并丢弃
// 子代理会话、已删除墓碑与无任何物理落盘的幽灵行。

const (
	sessionDefaultTitlePrefix = "会话 "
)

// sessionStrictSubagentFilter 是否把「官方 subagents 元数据标记为子会话」的条目一并剔除。
//
// CMP 的子代理判定只认 pb 索引 Field 23 / 转录前 5 行特征 / custom-meta，
// 因此会漏出那些「brain 下已有 subagents/<id>.json、但 pb 未置 Field 23」的子代理（本机 29 条）。
// 默认 false = 1:1 复现 CMP 的计数（本机 197）；改为 true 则呈现真正的顶级会话（本机 168）。
//
// 仅作为对齐开关，运行时不会修改。
var sessionStrictSubagentFilter = false

// sessionRoot 会话物理存储根目录。
type sessionRoot struct {
	sourceType model.SessionSourceType
	rootDir    string
}

// sessionCustomMeta 定义在 session_rpc.go。

// appSessionRow App 端 conversation_summaries.db 的兜底字段。
type appSessionRow struct {
	title       string
	preview     string
	source      string
	stepCount   int
	lastModTime string
	workspaces  []string
}

// sessionCandidate 待解析的会话候选，承载各宿主索引来源。
type sessionCandidate struct {
	id    string
	root  sessionRoot
	index *session.AgyHubSummaryItem
	cli   *session.CliConversation
	row   *appSessionRow
}

// sessionRoots 返回三端物理根目录（与 CMP dataSources 完全一致）。
func (s *StudioService) sessionRoots() []sessionRoot {
	if len(s.sessionRootsOverride) > 0 {
		return s.sessionRootsOverride
	}
	appDir := s.paths.SharedRuntimeDir()
	baseDir := filepath.Dir(appDir)
	return []sessionRoot{
		{sourceType: model.SessionSourceStandaloneApp, rootDir: appDir},
		{sourceType: model.SessionSourceIDE, rootDir: filepath.Join(baseDir, "antigravity-ide")},
		{sourceType: model.SessionSourceCLI, rootDir: filepath.Join(baseDir, "antigravity-cli")},
	}
}

// buildSessionCatalog 汇总三端会话，返回未经查询条件过滤的完整目录。
func (s *StudioService) buildSessionCatalog() []model.SessionItem {
	candidates := s.collectSessionCandidates()
	if len(candidates) == 0 {
		return nil
	}

	tokensBySession := map[string]int64{}
	if s.activityStore != nil {
		if aggregated, err := s.activityStore.SumTokensBySession(); err == nil {
			tokensBySession = aggregated
		}
	}

	subagents := s.subagentChildIndex()
	vsCodeHelper := host.GetDefaultVsCodeSessionHelper()

	items := make([]model.SessionItem, 0, len(candidates))
	physicalRank := make(map[string]bool, len(candidates))
	indexOf := make(map[string]int, len(candidates))
	for _, candidate := range candidates {
		item, physical, ok := s.resolveSessionCandidate(candidate, subagents, vsCodeHelper, tokensBySession)
		if !ok {
			continue
		}
		// 同一 ID 可能在多个根目录同时被索引（如 App 索引里残留的 CLI 记录），
		// 只有真正持有物理会话文件的根才应宣称归属，否则会让来源分面整体偏移。
		if existing, seen := indexOf[item.ID]; seen {
			if physical && !physicalRank[item.ID] {
				items[existing] = item
				physicalRank[item.ID] = true
			}
			continue
		}
		indexOf[item.ID] = len(items)
		physicalRank[item.ID] = physical
		items = append(items, item)
	}
	return items
}

// sessionMutationTarget 复用列表的物理优先级、墓碑过滤和宿主来源判定。
func (s *StudioService) sessionMutationTarget(sessionID string) (sessionRoot, model.SessionSourceType, error) {
	if !session.IsValidSessionID(sessionID) {
		return sessionRoot{}, "", fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	candidates := s.collectSessionCandidates()
	var subagents map[string]bool
	if sessionStrictSubagentFilter {
		subagents = s.subagentChildIndex()
	}
	vsCodeHelper := host.GetDefaultVsCodeSessionHelper()
	var root sessionRoot
	var sourceType model.SessionSourceType
	found := false
	for _, candidate := range candidates {
		if candidate.id != sessionID {
			continue
		}
		item, physical, ok := s.resolveSessionCandidate(candidate, subagents, vsCodeHelper, nil)
		if !ok {
			continue
		}
		if physical {
			return candidate.root, item.SourceType, nil
		}
		if !found {
			root, sourceType, found = candidate.root, item.SourceType, true
		}
	}
	if found {
		return root, sourceType, nil
	}
	return sessionRoot{}, "", fmt.Errorf("未找到会话 %s 所属的数据目录", sessionID)
}

// collectSessionCandidates 按根目录收集候选会话 ID。
//
// 与 CMP 一致，三个物理根各自独立发现 ID，不跨根去重：某个 ID 可能同时
// 出现在 App 索引与 CLI 历史中，归属由“谁真正持有物理文件”在解析阶段裁定。
func (s *StudioService) collectSessionCandidates() []sessionCandidate {
	var candidates []sessionCandidate
	dup := make(map[string]bool)

	for _, root := range s.sessionRoots() {
		if fi, err := os.Stat(root.rootDir); err != nil || !fi.IsDir() {
			continue
		}

		var index map[string]session.AgyHubSummaryItem
		if root.sourceType == model.SessionSourceStandaloneApp {
			index = session.DecodeAgyHubSummaries(filepath.Join(root.rootDir, "agyhub_summaries_proto.pb"))
		}
		var cliHistory map[string]session.CliConversation
		if root.sourceType == model.SessionSourceCLI {
			cliHistory = session.ReadCliHistory(filepath.Join(root.rootDir, "history.jsonl"))
		}
		var rows map[string]appSessionRow
		if root.sourceType == model.SessionSourceStandaloneApp {
			rows = s.loadAppSessionRows(filepath.Join(root.rootDir, "conversation_summaries.db"))
		}

		deleted := loadDeletedSessionIDs(root.rootDir)
		ids := make([]string, 0, len(index)+len(cliHistory))
		for id := range index {
			ids = append(ids, id)
		}
		for id := range cliHistory {
			ids = append(ids, id)
		}
		ids = append(ids, listConversationSessionIDs(filepath.Join(root.rootDir, "conversations"))...)

		for _, id := range ids {
			if id == "" || deleted[id] || !session.IsValidSessionID(id) {
				continue
			}
			// 同一根目录内（索引 + 文件）只保留一条候选。
			rootKey := root.sourceType + ":" + id
			if dup[rootKey] {
				continue
			}
			dup[rootKey] = true
			candidate := sessionCandidate{id: id, root: root}
			if index != nil {
				if entry, ok := index[id]; ok {
					copied := entry
					candidate.index = &copied
				}
			}
			if cliHistory != nil {
				if entry, ok := cliHistory[id]; ok {
					copied := entry
					candidate.cli = &copied
				}
			}
			if rows != nil {
				if entry, ok := rows[id]; ok {
					copied := entry
					candidate.row = &copied
				}
			}
			candidates = append(candidates, candidate)
		}
	}
	return candidates
}

// resolveSessionCandidate 将候选会话解析为主列表条目；返回 false 表示应被丢弃。
// physical 表示该会话在本根目录下持有真实物理文件（会话库或转录）。
func (s *StudioService) resolveSessionCandidate(
	candidate sessionCandidate,
	subagents map[string]bool,
	vsCodeHelper *host.VsCodeSessionStorageHelper,
	tokensBySession map[string]int64,
) (model.SessionItem, bool, bool) {
	id := candidate.id
	root := candidate.root

	conversationsDir := filepath.Join(root.rootDir, "conversations")
	brainDir := filepath.Join(root.rootDir, "brain", id)
	dbFile := filepath.Join(conversationsDir, id+".db")
	pbFile := filepath.Join(conversationsDir, id+".pb")
	hasPhysicalDB := fileExists(dbFile) || fileExists(pbFile)
	hasBrainDir := dirExists(brainDir)

	transcriptPath := resolveTranscriptPath(brainDir)
	hasTranscript := transcriptPath != ""
	inIndex := candidate.index != nil || candidate.cli != nil

	// 幽灵行防线（对齐 CMP）：无物理库、无转录、且索引未指向有效 brain 目录时坚决丢弃。
	if !hasPhysicalDB && !hasTranscript && !(inIndex && hasBrainDir) {
		return model.SessionItem{}, false, false
	}

	custom, _ := s.readSessionCustomMeta(id, root)
	if custom.IsSubagent || (sessionStrictSubagentFilter && subagents[id]) || (candidate.index != nil && candidate.index.IsSubagent) {
		return model.SessionItem{}, false, false
	}
	if hasTranscript && transcriptHasSubagentMarkerFile(transcriptPath) {
		return model.SessionItem{}, false, false
	}

	var meta *session.TranscriptMeta
	if hasTranscript && (candidate.index == nil || candidate.index.StepCount <= 0 || candidate.index.Title == "") {
		meta = session.ReadTranscriptMeta(transcriptPath)
	}

	stepCount := 0
	if candidate.index != nil {
		stepCount = candidate.index.StepCount
	}
	if stepCount <= 0 && meta != nil && meta.StepCount > 0 {
		stepCount = meta.StepCount
	}
	if stepCount <= 0 && candidate.row != nil {
		stepCount = candidate.row.stepCount
	}
	if stepCount <= 0 && hasPhysicalDB {
		stepCount = session.ReadSessionDBStepCount(dbFile)
	}

	// CMP 会丢弃 CLI 端的空会话（0 步）。
	if root.sourceType == model.SessionSourceCLI && stepCount <= 0 {
		return model.SessionItem{}, false, false
	}

	title := firstNonEmpty(
		custom.Title,
		sessionIndexTitle(candidate),
		transcriptMetaTitle(meta),
		sessionRowTitle(candidate.row),
		readTaskMarkdownTitle(brainDir),
		sessionDefaultTitlePrefix+shortSessionID(id),
	)
	title = cleanSessionDisplayTitle(title)

	var workspacePath string
	var workspacePaths []string
	if custom.Workspace != "" {
		workspacePath = sanitizeSessionWorkspace(custom.Workspace)
		workspacePaths = []string{workspacePath}
	} else {
		if candidate.index != nil {
			workspacePaths = append(workspacePaths, candidate.index.WorkspacePaths...)
			if workspacePath == "" {
				workspacePath = candidate.index.WorkspacePath
			}
		}
		if candidate.cli != nil && workspacePath == "" {
			workspacePath = sanitizeSessionWorkspace(candidate.cli.WorkspacePath)
		}
		if candidate.row != nil {
			workspacePaths = append(workspacePaths, candidate.row.workspaces...)
			if workspacePath == "" && len(candidate.row.workspaces) > 0 {
				workspacePath = sanitizeSessionWorkspace(candidate.row.workspaces[0])
			}
		}
		if workspacePath == "" && hasPhysicalDB {
			workspacePath = session.ReadSessionDBWorkspace(dbFile)
		}
		workspacePaths = append(workspacePaths, workspacePath)
		workspacePaths = dedupeSessionPaths(workspacePaths)
	}

	workspaceName := ""
	if workspacePath != "" {
		workspaceName = filepath.Base(workspacePath)
	}

	updatedMs := int64(0)
	if candidate.index != nil && candidate.index.TimestampMillis > 0 {
		updatedMs = candidate.index.TimestampMillis
	}
	if updatedMs <= 0 && candidate.cli != nil && candidate.cli.TimestampMillis > 0 {
		updatedMs = candidate.cli.TimestampMillis
	}
	if updatedMs <= 0 && hasTranscript {
		updatedMs = latestFileModTimeMillis(transcriptPath)
	}
	// 对齐 CMP：无索引、无转录时回退到会话库文件时间，绝不用“当前时间”，
	// 否则空壳会话会在每次刷新时都伪装成“刚刚”并置顶。
	if updatedMs <= 0 {
		updatedMs = latestFileModTimeMillis(dbFile, pbFile)
	}
	if updatedMs <= 0 && candidate.row != nil {
		updatedMs = parseSessionTimestampMillis(candidate.row.lastModTime)
	}
	if updatedMs <= 0 {
		updatedMs = latestFileModTimeMillis(brainDir)
	}

	sourceType, hostDetail := resolveSessionSource(root, custom, id, vsCodeHelper)

	isAbnormal := false
	if root.sourceType == model.SessionSourceCLI {
		isAbnormal = candidate.cli == nil
	} else {
		isAbnormal = !hasPhysicalDB && !hasTranscript
	}

	item := model.SessionItem{
		ID:                   id,
		Title:                title,
		SourceType:           sourceType,
		WorkspacePath:        workspacePath,
		WorkspaceName:        workspaceName,
		StepCount:            stepCount,
		TotalTokens:          tokensBySession[id],
		UpdatedAtEpochMillis: updatedMs,
		CreatedAtEpochMillis: updatedMs,
		SizeBytes:            sessionPhysicalSize(root.rootDir, id),
		IsAbnormal:           isAbnormal,
		IsEmpty:              !hasTranscript,
		IsPinned:             custom.IsPinned,
		IsSubagent:           false,
		WorkspacePaths:       workspacePaths,
		BrainPath:            brainDir,
		IsRelay:              root.sourceType == model.SessionSourceStandaloneApp && sourceType == model.SessionSourceVSCode,
	}
	if hostDetail != "" {
		detail := hostDetail
		item.ClientSourceName = detail
		item.HostDetail = &detail
	}
	return item, hasPhysicalDB || hasTranscript, true
}

// resolveSessionSource 判定会话真实宿主来源（四级梯次对齐 CMP）。
func resolveSessionSource(
	root sessionRoot,
	custom sessionCustomMeta,
	id string,
	vsCodeHelper *host.VsCodeSessionStorageHelper,
) (model.SessionSourceType, string) {
	sourceType := root.sourceType
	hostDetail := sessionSourceDisplayName(sourceType)

	if custom.HostClient != "" {
		parsed := sessionSourceTypeFromClientMeta(custom.HostClient)
		if parsed != "" && sessionSourceCompatible(parsed, root.sourceType) {
			sourceType = parsed
			hostDetail = firstNonEmpty(custom.HostDetail, sessionSourceDisplayName(parsed))
		} else {
			hostDetail = firstNonEmpty(custom.HostDetail, sessionSourceDisplayName(root.sourceType))
		}
	}

	// App 根目录上的 VS Code 指纹覆盖（对齐 CMP Tier 3）。
	if root.sourceType == model.SessionSourceStandaloneApp {
		if strings.EqualFold(custom.HostClient, "vscode") ||
			(sourceType != model.SessionSourceVSCode && vsCodeHelper != nil && vsCodeHelper.IsKnownVsCodeSession(id)) {
			sourceType = model.SessionSourceVSCode
			hostDetail = firstNonEmpty(custom.HostDetail, sessionSourceDisplayName(model.SessionSourceVSCode))
		}
	}
	return sourceType, hostDetail
}

// sessionSourceCompatible 判定宿主声明是否与物理存储根目录兼容（对齐 CMP isCompatibleWith）。
func sessionSourceCompatible(declared, physical model.SessionSourceType) bool {
	switch physical {
	case model.SessionSourceStandaloneApp:
		return declared == model.SessionSourceStandaloneApp || declared == model.SessionSourceVSCode
	case model.SessionSourceIDE:
		return declared == model.SessionSourceIDE
	case model.SessionSourceCLI:
		return declared == model.SessionSourceCLI
	default:
		return declared == physical
	}
}

// sessionSourceTypeFromClientMeta 解析 custom-meta 中的宿主声明。
func sessionSourceTypeFromClientMeta(raw string) model.SessionSourceType {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(raw))), "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "", "unknown":
		return ""
	}
	return sessionSourceTypeFromDB(normalized)
}

// sessionSourceDisplayName 宿主来源品牌展示名（对齐 CMP SessionSourceType.displayName）。
func sessionSourceDisplayName(sourceType model.SessionSourceType) string {
	switch sourceType {
	case model.SessionSourceStandaloneApp:
		return "Antigravity App"
	case model.SessionSourceIDE:
		return "Antigravity IDE"
	case model.SessionSourceCLI:
		return "Antigravity CLI"
	case model.SessionSourceVSCode:
		return "VS Code"
	case model.SessionSourceIntelliJ:
		return "IntelliJ IDEA"
	case model.SessionSourceAndroidStudio:
		return "Android Studio"
	case model.SessionSourceXcode:
		return "Xcode"
	case model.SessionSourceZed:
		return "Zed"
	case model.SessionSourceJetBrains:
		return "JetBrains"
	default:
		return sourceType
	}
}

// loadAppSessionRows 读取 App 端 conversation_summaries.db 作为解析兜底。
func (s *StudioService) loadAppSessionRows(dbPath string) map[string]appSessionRow {
	rows := make(map[string]appSessionRow)
	if !fileExists(dbPath) {
		return rows
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(2000)&_pragma=mode(ro)", dbPath))
	if err != nil {
		return rows
	}
	defer db.Close()

	result, err := db.Query(`SELECT conversation_id, title, preview, step_count, last_modified_time, workspace_uris, source
	                         FROM conversation_summaries`)
	if err != nil {
		return rows
	}
	defer result.Close()

	for result.Next() {
		var id, title, preview, lastMod, urisJSON, source string
		var stepCount int
		if err := result.Scan(&id, &title, &preview, &stepCount, &lastMod, &urisJSON, &source); err != nil {
			continue
		}
		row := appSessionRow{title: title, preview: preview, source: source, stepCount: stepCount, lastModTime: lastMod}
		var uris []string
		if json.Unmarshal([]byte(urisJSON), &uris) == nil {
			for _, uri := range uris {
				if cleaned := sanitizeSessionWorkspace(uri); cleaned != "" {
					row.workspaces = append(row.workspaces, cleaned)
				}
			}
		}
		rows[id] = row
	}
	return rows
}

// subagentChildIndex 预扫描三端 brain 目录下的 subagents 元数据，O(1) 判定子代理。
func (s *StudioService) subagentChildIndex() map[string]bool {
	children := make(map[string]bool)
	for _, root := range s.sessionRoots() {
		brainDir := filepath.Join(root.rootDir, "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			subagentDir := filepath.Join(brainDir, entry.Name(), ".system_generated", "subagents")
			files, err := os.ReadDir(subagentDir)
			if err != nil {
				continue
			}
			for _, file := range files {
				if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
					continue
				}
				children[strings.TrimSuffix(file.Name(), ".json")] = true
			}
		}
	}
	return children
}

// listConversationSessionIDs 列出 conversations 目录下的会话 ID（.db / .pb）。
func listConversationSessionIDs(conversationsDir string) []string {
	entries, err := os.ReadDir(conversationsDir)
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".db") && !strings.HasSuffix(name, ".pb") {
			continue
		}
		ids = append(ids, strings.TrimSuffix(name, filepath.Ext(name)))
	}
	return ids
}

// loadDeletedSessionIDs 读取根目录下的删除墓碑清单（对齐 CMP loadDeletedSessionIds）。
func loadDeletedSessionIDs(rootDir string) map[string]bool {
	deleted := make(map[string]bool)
	raw, err := os.ReadFile(filepath.Join(rootDir, ".trash", "deleted_sessions.txt"))
	if err != nil || len(raw) == 0 {
		return deleted
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			deleted[id] = true
		}
	}
	return deleted
}

// resolveTranscriptPath 优先 transcript.jsonl，缺失或为空时回退 transcript_full.jsonl。
func resolveTranscriptPath(brainDir string) string {
	logsDir := filepath.Join(brainDir, ".system_generated", "logs")
	for _, name := range []string{"transcript.jsonl", "transcript_full.jsonl"} {
		path := filepath.Join(logsDir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() > 0 {
			return path
		}
	}
	return ""
}

// transcriptHasSubagentMarkerFile 检查转录前 5 行是否带有子代理特征。
func transcriptHasSubagentMarkerFile(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	return transcriptHasSubagentMarker(file)
}

// readTaskMarkdownTitle 从 brain/task.md 首行提炼标题。
func readTaskMarkdownTitle(brainDir string) string {
	raw, err := os.ReadFile(filepath.Join(brainDir, "task.md"))
	if err != nil || len(raw) == 0 {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		cleaned := strings.TrimSpace(strings.TrimLeft(line, "#"))
		if cleaned == "" {
			continue
		}
		if len([]rune(cleaned)) > 36 {
			return session.TruncateRunes(cleaned, 36) + "..."
		}
		return cleaned
	}
	return ""
}

func sessionIndexTitle(candidate sessionCandidate) string {
	if candidate.index != nil && strings.TrimSpace(candidate.index.Title) != "" {
		return candidate.index.Title
	}
	if candidate.cli != nil && strings.TrimSpace(candidate.cli.Title) != "" {
		return candidate.cli.Title
	}
	return ""
}

func transcriptMetaTitle(meta *session.TranscriptMeta) string {
	if meta == nil {
		return ""
	}
	return meta.Title
}

func sessionRowTitle(row *appSessionRow) string {
	if row == nil {
		return ""
	}
	return firstNonEmpty(row.title, row.preview)
}

// cleanSessionDisplayTitle 剔除 XML 残留与换行，保证主列表标题干净。
func cleanSessionDisplayTitle(raw string) string {
	title := strings.TrimSpace(session.SanitizeUTF8(raw))
	if title == "" {
		return ""
	}
	if strings.ContainsAny(title, "<>") {
		title = strings.TrimSpace(session.CleanRawPrompt(title))
	}
	title = strings.TrimSpace(strings.SplitN(title, "\n", 2)[0])
	return title
}

func sanitizeSessionWorkspace(raw string) string {
	return session.SanitizeWorkspacePath(raw)
}

func dedupeSessionPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseSessionTimestampMillis(raw string) int64 {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	layouts := []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UnixMilli()
		}
	}
	return 0
}

func shortSessionID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// latestFileModTimeMillis 返回给定路径中最新的修改时间；均不存在时返回 0。
func latestFileModTimeMillis(paths ...string) int64 {
	var latest int64
	for _, path := range paths {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if modified := info.ModTime().UnixMilli(); modified > latest {
			latest = modified
		}
	}
	return latest
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
