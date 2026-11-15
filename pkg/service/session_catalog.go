package service

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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
	id         string
	root       sessionRoot
	index      *session.AgyHubSummaryItem
	indexModMs int64
	cli        *session.CliConversation
	row        *appSessionRow
	rowModMs   int64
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
	items, _ := s.buildSessionCatalogWithStatus()
	return items
}

// buildSessionCatalogWithStatus 保留同一次来源扫描的完整性状态，即使没有候选会话。
func (s *StudioService) buildSessionCatalogWithStatus() ([]model.SessionItem, bool) {
	summaries := make(map[string]map[string]appSessionRow)
	references := s.collectSessionReferencesWithSummaries(summaries)
	candidates, catalogIncomplete := s.collectSessionCandidatesWithSummaries(references, summaries)
	subagents, subagentIncomplete := s.sessionCandidateSubagentsWithStatus(candidates)
	references.incomplete = references.incomplete || catalogIncomplete || subagentIncomplete
	if len(candidates) == 0 {
		return nil, references.incomplete
	}

	tokensBySession := map[string]store.SessionTokenStats{}
	if s.activityStore != nil {
		if aggregated, err := s.activityStore.QuerySessionTokenStats(); err == nil {
			tokensBySession = aggregated
		}
	}

	vsCodeHelper := host.GetDefaultVsCodeSessionHelper()

	items := make([]model.SessionItem, 0, len(candidates))
	physicalRank := make(map[string]bool, len(candidates))
	inferred := make(map[string]map[string]bool, len(candidates))
	fallbackRoot := make(map[string]string, len(candidates))
	indexOf := make(map[string]int, len(candidates))
	for _, candidate := range candidates {
		if _, err := resolveTranscriptPathWithStatus(filepath.Join(candidate.root.rootDir, "brain", candidate.id)); err != nil {
			references.incomplete = true
		}
		item, custom, physical, ok := s.resolveSessionCandidate(candidate, subagents, vsCodeHelper, tokensBySession)
		if !ok {
			continue
		}
		if source := declaredSessionSource(custom.HostClient); source != "" {
			references.add(item.ID, source)
		}
		if physical {
			if inferred[item.ID] == nil {
				inferred[item.ID] = make(map[string]bool)
			}
			// Physical roots are hints; legacy source_type may contain a weak UUID fingerprint.
			inferred[item.ID][candidate.root.sourceType] = true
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
		fallbackRoot[item.ID] = candidate.root.sourceType
		physicalRank[item.ID] = physical
		items = append(items, item)
	}
	for i := range items {
		item := &items[i]
		if !physicalRank[item.ID] {
			inferred[item.ID] = map[string]bool{fallbackRoot[item.ID]: true}
		}
		item.SourceHosts = []string{}
		item.SourceInferredHosts = []string{}
		for _, source := range []string{model.SessionSourceStandaloneApp, model.SessionSourceIDE, model.SessionSourceCLI, model.SessionSourceVSCode} {
			if references.byID[item.ID][source] {
				item.SourceHosts = append(item.SourceHosts, source)
			} else if inferred[item.ID][source] && (source != model.SessionSourceStandaloneApp || len(references.byID[item.ID]) == 0) {
				item.SourceHosts = append(item.SourceHosts, source)
				item.SourceInferredHosts = append(item.SourceInferredHosts, source)
			}
		}
		item.SourceInferred = len(item.SourceInferredHosts) > 0
		item.SourceDetectionIncomplete = references.incomplete
	}
	return items, references.incomplete
}

// sessionMutationTarget 复用列表的物理优先级、墓碑过滤和宿主来源判定。
func (s *StudioService) sessionMutationTarget(sessionID string) (sessionRoot, model.SessionSourceType, error) {
	if !session.IsValidSessionID(sessionID) {
		return sessionRoot{}, "", fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	vsCodeHelper := host.GetDefaultVsCodeSessionHelper()
	findTarget := func(candidates []sessionCandidate) (sessionRoot, model.SessionSourceType, bool) {
		subagents := s.sessionCandidateSubagents(candidates)
		var root sessionRoot
		var sourceType model.SessionSourceType
		found := false
		for _, candidate := range candidates {
			if candidate.id != sessionID {
				continue
			}
			item, _, physical, ok := s.resolveSessionCandidate(candidate, subagents, vsCodeHelper, nil)
			if !ok {
				continue
			}
			if physical {
				return candidate.root, item.SourceType, true
			}
			if !found {
				root, sourceType, found = candidate.root, item.SourceType, true
			}
		}
		return root, sourceType, found
	}
	// Existing targets are resolved before reading new display references.
	if root, source, found := findTarget(s.collectSessionCandidates()); found {
		return root, source, nil
	}
	refs := s.collectSessionReferences()
	if root, source, found := findTarget(s.collectSessionCandidatesWithReferences(refs)); found {
		return root, source, nil
	}
	return sessionRoot{}, "", fmt.Errorf("未找到会话 %s 所属的数据目录", sessionID)
}

// collectSessionCandidates 按根目录收集候选会话 ID。
//
// 与 CMP 一致，三个物理根各自独立发现 ID，不跨根去重：某个 ID 可能同时
// 出现在 App 索引与 CLI 历史中，归属由“谁真正持有物理文件”在解析阶段裁定。
func (s *StudioService) collectSessionCandidates() []sessionCandidate {
	return s.collectSessionCandidatesWithReferences(sessionReferences{})
}

func (s *StudioService) collectSessionCandidatesWithReferences(references sessionReferences) []sessionCandidate {
	candidates, _ := s.collectSessionCandidatesWithStatus(references)
	return candidates
}

func (s *StudioService) collectSessionCandidatesWithStatus(references sessionReferences) ([]sessionCandidate, bool) {
	return s.collectSessionCandidatesWithSummaries(references, nil)
}

func (s *StudioService) collectSessionCandidatesWithSummaries(references sessionReferences, summaries map[string]map[string]appSessionRow) ([]sessionCandidate, bool) {
	var candidates []sessionCandidate
	incomplete := false
	dup := make(map[string]bool)

	for _, root := range s.sessionRoots() {
		fi, err := os.Stat(root.rootDir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !fi.IsDir() {
			incomplete = true
			continue
		}
		if _, err := os.ReadDir(root.rootDir); err != nil {
			incomplete = true
			continue
		}

		var index map[string]session.AgyHubSummaryItem
		var indexModMs int64
		if root.sourceType == model.SessionSourceStandaloneApp {
			pbPath := jetboxSummariesProtoPath(root)
			indexModMs = latestFileModTimeMillis(pbPath)
			index, err = session.DecodeAgyHubSummariesWithStatus(pbPath)
			if err != nil {
				incomplete = true
			}
		} else if root.sourceType == model.SessionSourceCLI {
			pbPath := jetboxSummariesProtoPath(root)
			indexModMs = latestFileModTimeMillis(pbPath)
			index, _ = session.DecodeAgyHubSummariesWithStatus(pbPath)
		}
		var cliHistory map[string]session.CliConversation
		if root.sourceType == model.SessionSourceCLI {
			cliHistory = session.ReadCliHistory(filepath.Join(root.rootDir, "history.jsonl"))
		}
		dbPath := filepath.Join(root.rootDir, "conversation_summaries.db")
		rowModMs := latestFileModTimeMillis(dbPath, dbPath+"-wal")
		rows, loaded := summaries[dbPath]
		if !loaded {
			rows, err = s.loadAppSessionRows(dbPath)
		} else {
			err = nil
		}
		if err != nil && root.sourceType == model.SessionSourceStandaloneApp {
			incomplete = true
		}

		deleted := loadDeletedSessionIDs(root.rootDir)
		ids := make([]string, 0, len(index)+len(cliHistory)+len(rows))
		for id := range index {
			ids = append(ids, id)
		}
		for id := range cliHistory {
			ids = append(ids, id)
		}
		for id := range rows {
			ids = append(ids, id)
		}
		physicalIDs, err := listConversationSessionIDs(filepath.Join(root.rootDir, "conversations"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			incomplete = true
		}
		ids = append(ids, physicalIDs...)

		for _, id := range ids {
			if id == "" || deleted[id] || !session.IsValidSessionID(id) {
				continue
			}
			// 同一根目录内（索引 + 文件）只保留一条候选。
			rootKey := root.rootDir + "\x00" + id
			if dup[rootKey] {
				continue
			}
			dup[rootKey] = true
			candidate := sessionCandidate{id: id, root: root, indexModMs: indexModMs, rowModMs: rowModMs}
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
	// Append newly discovered transcript-only candidates after all legacy candidates,
	// so additional display evidence cannot redirect an existing mutation target.
	for _, root := range s.sessionRoots() {
		deleted := loadDeletedSessionIDs(root.rootDir)
		for id := range references.byID {
			rootKey := root.rootDir + "\x00" + id
			if dup[rootKey] || deleted[id] {
				continue
			}
			if !hasConversationStoreFile(root.rootDir, id) {
				transcript, err := resolveTranscriptPathWithStatus(filepath.Join(root.rootDir, "brain", id))
				if err != nil {
					incomplete = true
				}
				if transcript == "" {
					continue
				}
			}
			dup[rootKey] = true
			candidates = append(candidates, sessionCandidate{id: id, root: root})
		}
	}
	return candidates, incomplete
}

// resolveSessionCandidate 将候选会话解析为主列表条目；返回 false 表示应被丢弃。
// physical 表示该会话在本根目录下持有真实物理文件（会话库或转录）。
func (s *StudioService) resolveSessionCandidate(
	candidate sessionCandidate,
	subagents map[string]bool,
	vsCodeHelper *host.VsCodeSessionStorageHelper,
	tokensBySession map[string]store.SessionTokenStats,
) (model.SessionItem, sessionCustomMeta, bool, bool) {
	id := candidate.id
	root := candidate.root

	dbFile := conversationDBPath(root.rootDir, id)
	pbFile := conversationStoreFilePath(root.rootDir, id, ".pb")
	brainDir := filepath.Join(root.rootDir, "brain", id)
	hasPhysicalDB := fileExists(dbFile) || fileExists(pbFile)
	hasBrainDir := dirExists(brainDir)

	transcriptPath := resolveTranscriptPath(brainDir)
	hasTranscript := transcriptPath != ""
	inIndex := candidate.index != nil || candidate.cli != nil || candidate.row != nil

	// 幽灵行防线（对齐 CMP）：无物理库、无转录、且索引未指向有效 brain 目录时坚决丢弃。
	if !hasPhysicalDB && !hasTranscript && !(inIndex && hasBrainDir) {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}

	custom, _ := s.readSessionCustomMeta(id, root)
	// 官方父会话元数据可先于摘要索引的子代理标记落盘，不能仅依赖索引或标题。
	if custom.IsSubagent || subagents[id] || (candidate.index != nil && candidate.index.IsSubagent) {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}
	if hasTranscript && transcriptHasSubagentMarkerFile(transcriptPath) {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}

	hasSQLiteDB := fileExists(dbFile)
	hasWorkspaceFromMemory := custom.Workspace != "" ||
		(candidate.index != nil && candidate.index.WorkspacePath != "") ||
		(candidate.cli != nil && candidate.cli.WorkspacePath != "") ||
		(candidate.row != nil && len(candidate.row.workspaces) > 0)
	needDBWorkspace := !hasWorkspaceFromMemory && hasSQLiteDB

	var needDBTokens bool
	var st store.SessionTokenStats
	if tokensBySession != nil {
		st = tokensBySession[id]
		needDBTokens = (st.TotalTokens <= 0 || st.ContextTokens <= 0) && hasSQLiteDB
	}

	// 统一步数口径为真实用户交互轮次（物理 .db 的 step_type = 14），与 Composer HUD 保持一致；
	// ReadSessionDBMetadata 内置 .db/.db-wal 签名缓存，重复刷新零额外磁盘开销。
	needDBStep := hasSQLiteDB
	var dbMeta session.SessionDBMetadata
	if needDBStep || needDBWorkspace || needDBTokens {
		dbMeta = session.ReadSessionDBMetadata(dbFile, needDBStep, needDBWorkspace, needDBTokens)
	}

	stepCount := dbMeta.StepCount
	var meta *session.TranscriptMeta
	if hasTranscript && (stepCount <= 0 || candidate.index == nil || candidate.index.Title == "") {
		meta = session.ReadTranscriptMeta(transcriptPath)
	}
	if stepCount <= 0 && meta != nil && meta.StepCount > 0 {
		stepCount = meta.StepCount
	}
	if stepCount <= 0 && candidate.cli != nil && candidate.cli.StepCount > 0 {
		stepCount = candidate.cli.StepCount
	}
	if stepCount <= 0 && candidate.index != nil && candidate.index.StepCount > 0 {
		stepCount = candidate.index.StepCount
	}
	if stepCount <= 0 && candidate.row != nil && candidate.row.stepCount > 0 {
		stepCount = candidate.row.stepCount
	}

	// CMP 会丢弃 CLI 端的空会话（0 步）。
	if root.sourceType == model.SessionSourceCLI && stepCount <= 0 {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}

	annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.rootDir, id)
	rowTitle := ""
	rowModMs := candidate.rowModMs
	if candidate.row != nil {
		rowTitle = candidate.row.title
		if ts := parseSessionTimestampMillis(candidate.row.lastModTime); ts > rowModMs {
			rowModMs = ts
		}
	}
	indexTitle := ""
	if candidate.index != nil {
		indexTitle = candidate.index.Title
	}
	title := firstNonEmpty(
		selectSessionAuthoritativeTitle(custom, annotationTitle, annotationModMs, indexTitle, candidate.indexModMs, rowTitle, rowModMs),
		sessionCLITitle(candidate),
		transcriptMetaTitle(meta),
		sessionRowTitle(candidate.row),
	)
	if title == "" {
		title = firstNonEmpty(readTaskMarkdownTitle(brainDir), sessionDefaultTitlePrefix+shortSessionID(id))
	}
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
		if workspacePath == "" && hasSQLiteDB {
			if needDBWorkspace {
				workspacePath = dbMeta.Workspace
			} else {
				workspacePath = session.ReadSessionDBWorkspace(dbFile)
			}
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

	isAbnormal := !hasPhysicalDB && !hasTranscript

	var totalTokens, contextTokens int64
	var contextBreakdown *model.ContextBreakdown
	var lastModelID string
	modelCallCount := dbMeta.ModelCallCount
	if tokensBySession != nil {
		totalTokens = st.TotalTokens
		contextTokens = st.ContextTokens
		contextBreakdown = st.ContextBreakdown
		lastModelID = st.LastModelID
		if st.ModelCallCount > modelCallCount {
			modelCallCount = st.ModelCallCount
		}
		if needDBTokens {
			dbStats := dbMeta.TokenStats
			if totalTokens <= 0 {
				totalTokens = dbStats.TotalTokens
			}
			if contextTokens <= 0 {
				contextTokens = dbStats.ContextTokens
			}
			if lastModelID == "" {
				lastModelID = dbStats.LastModelID
			}
		}
		if (totalTokens <= 0 || contextTokens <= 0) && meta != nil {
			if totalTokens <= 0 && meta.TotalTokens > 0 {
				totalTokens = meta.TotalTokens
			}
			if contextTokens <= 0 && meta.ContextTokens > 0 {
				contextTokens = meta.ContextTokens
			}
		}
	}

	item := model.SessionItem{
		ID:                   id,
		Title:                title,
		SourceType:           sourceType,
		WorkspacePath:        workspacePath,
		WorkspaceName:        workspaceName,
		StepCount:            stepCount,
		ModelCallCount:       modelCallCount,
		TotalTokens:          totalTokens,
		ContextTokens:        contextTokens,
		ContextBreakdown:     contextBreakdown,
		LastModelID:          lastModelID,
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
	return item, custom, hasPhysicalDB || hasTranscript, true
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

// declaredSessionSource accepts known host declarations, not the legacy parser's
// default-to-IDE fallback for unrecognized strings.
func declaredSessionSource(raw string) model.SessionSourceType {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(raw))), "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "standalone_app", "standalone", "app", "antigravity", "antigravity_2.0", "antigravity2.0", "antigravity_2", "antigravity2", "antigravity_2_0", "antigravity_app", "antigravityapp", "agyhub", "agy_hub", "hub",
		"cli", "antigravity_cli", "antigravitycli", "agy", "terminal", "cortex_trajectory_source_cli",
		"vscode", "vs_code", "visual_studio_code", "visual_studio", "visualstudio", "extension", "vscode_extension", "code",
		"ide", "antigravity_ide", "antigravityide", "cockpit", "cockpit_plugin", "plugin", "cortex_trajectory_source_ide":
		return sessionSourceTypeFromDB(normalized)
	default:
		return ""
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
func (s *StudioService) loadAppSessionRows(dbPath string) (map[string]appSessionRow, error) {
	rows := make(map[string]appSessionRow)
	info, err := os.Stat(dbPath)
	if errors.Is(err, os.ErrNotExist) {
		return rows, nil
	}
	if err != nil {
		return rows, err
	}
	if !info.Mode().IsRegular() {
		return rows, fmt.Errorf("invalid App summary database")
	}
	uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"), RawQuery: "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return rows, err
	}
	defer db.Close()

	result, err := db.Query(`SELECT conversation_id, title, preview, step_count, last_modified_time, workspace_uris, source
	                         FROM conversation_summaries`)
	if err != nil {
		return rows, err
	}
	defer result.Close()

	invalid := false
	for result.Next() {
		var id string
		var title, preview, lastMod, urisJSON, source sql.NullString
		var stepCount sql.NullInt64
		if err := result.Scan(&id, &title, &preview, &stepCount, &lastMod, &urisJSON, &source); err != nil {
			invalid = true
			continue
		}
		row := appSessionRow{title: title.String, preview: preview.String, source: source.String, stepCount: int(stepCount.Int64), lastModTime: lastMod.String}
		var uris []string
		if json.Unmarshal([]byte(urisJSON.String), &uris) == nil {
			for _, uri := range uris {
				if cleaned := sanitizeSessionWorkspace(uri); cleaned != "" {
					row.workspaces = append(row.workspaces, cleaned)
				}
			}
		}
		rows[id] = row
	}
	if err := result.Err(); err != nil {
		return rows, err
	}
	if invalid {
		return rows, fmt.Errorf("invalid App summary row")
	}
	return rows, nil
}

func (s *StudioService) sessionCandidateSubagents(candidates []sessionCandidate) map[string]bool {
	children, _ := s.sessionCandidateSubagentsWithStatus(candidates)
	return children
}

// sessionCandidateSubagentsWithStatus 预扫描各根的子代理元数据。
func (s *StudioService) sessionCandidateSubagentsWithStatus(candidates []sessionCandidate) (map[string]bool, bool) {
	children := make(map[string]bool)
	incomplete := false
	for _, candidate := range candidates {
		if candidate.index != nil && candidate.index.IsSubagent {
			children[candidate.id] = true
		}
	}
	for _, root := range s.sessionRoots() {
		brainDir := filepath.Join(root.rootDir, "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				incomplete = true
			}
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			subagentDir := filepath.Join(brainDir, entry.Name(), ".system_generated", "subagents")
			files, err := os.ReadDir(subagentDir)
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					incomplete = true
				}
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
	return children, incomplete
}

// listConversationSessionIDs 列出 conversations 目录下的会话 ID（.db / .pb）。
func listConversationSessionIDs(conversationsDir string) ([]string, error) {
	entries, err := os.ReadDir(conversationsDir)
	if err != nil {
		return nil, err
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
	return ids, nil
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
	path, _ := resolveTranscriptPathWithStatus(brainDir)
	return path
}

func resolveTranscriptPathWithStatus(brainDir string) (string, error) {
	logsDir := filepath.Join(brainDir, ".system_generated", "logs")
	var statErr error
	for _, name := range []string{"transcript.jsonl", "transcript_full.jsonl"} {
		path := filepath.Join(logsDir, name)
		info, err := os.Stat(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				statErr = errors.Join(statErr, err)
			}
			continue
		}
		if !info.IsDir() && info.Size() > 0 {
			return path, statErr
		}
	}
	return "", statErr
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
	file, err := os.Open(filepath.Join(brainDir, "task.md"))
	if err != nil {
		return ""
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return ""
		}
		cleaned := strings.TrimSpace(strings.TrimLeft(line, "#"))
		if cleaned != "" {
			if len([]rune(cleaned)) > 36 {
				return session.TruncateRunes(cleaned, 36) + "..."
			}
			return strings.Clone(cleaned)
		}
		if err != nil {
			return ""
		}
	}
}

func selectSessionAuthoritativeTitle(
	custom sessionCustomMeta,
	annotationTitle string, annotationModMs int64,
	indexTitle string, indexModMs int64,
	rowTitle string, rowModMs int64,
) string {
	customTitle := strings.TrimSpace(custom.Title)
	if customTitle == "" {
		return firstNonEmpty(annotationTitle, indexTitle, rowTitle)
	}
	if custom.TitleUpdatedAt > 0 {
		for _, candidate := range []struct {
			title string
			modMs int64
		}{
			{annotationTitle, annotationModMs},
			{indexTitle, indexModMs},
			{rowTitle, rowModMs},
		} {
			if t := strings.TrimSpace(candidate.title); t != "" && t != customTitle && candidate.modMs > custom.TitleUpdatedAt {
				return t
			}
		}
	}
	return customTitle
}

func sessionCLITitle(candidate sessionCandidate) string {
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
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func conversationStoreFilePath(rootDir, sessionID, suffix string) string {
	return filepath.Join(rootDir, "conversations", sessionID+suffix)
}

func conversationDBPath(rootDir, sessionID string) string {
	return conversationStoreFilePath(rootDir, sessionID, ".db")
}

func hasConversationStoreFile(rootDir, sessionID string) bool {
	return fileExists(conversationDBPath(rootDir, sessionID)) ||
		fileExists(conversationStoreFilePath(rootDir, sessionID, ".pb"))
}

func hasConversationStoreFileLstat(rootDir, sessionID string) bool {
	for _, suffix := range []string{".db", ".pb"} {
		if entry, err := os.Lstat(conversationStoreFilePath(rootDir, sessionID, suffix)); err == nil && !entry.IsDir() {
			return true
		}
	}
	return false
}

func jetboxSummariesProtoPath(root sessionRoot) string {
	if root.sourceType == model.SessionSourceCLI {
		if jetbox := filepath.Join(root.rootDir, "jetbox_summaries_proto.pb"); fileExists(jetbox) {
			return jetbox
		}
	}
	return filepath.Join(root.rootDir, "agyhub_summaries_proto.pb")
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
