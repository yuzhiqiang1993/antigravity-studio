package service

import (
	"path/filepath"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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

	// 幽灵行防线：无物理库、无转录、且索引未指向有效 brain 目录时坚决丢弃。
	if !hasPhysicalDB && !hasTranscript && !(inIndex && hasBrainDir) {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}

	custom, _ := s.readSessionCustomMeta(id, root)
	// 官方父会话元数据可先于摘要索引的子代理标记落盘，不能仅依赖索引或标题。
	if custom.IsSubagent || subagents[id] || (candidate.index != nil && candidate.index.IsSubagent) {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}
	if hasTranscript && s.sessionMgr.transcriptHasSubagentMarker(transcriptPath) {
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

	// 统一步数口径为真实用户交互轮次（物理 .db 的 step_type = 14）；
	// ReadSessionDBMetadata 内置 .db/.db-wal 签名缓存，重复刷新零额外磁盘开销。
	needDBStep := hasSQLiteDB
	var dbMeta session.SessionDBMetadata
	if needDBStep || needDBWorkspace || needDBTokens {
		dbMeta = session.ReadSessionDBMetadata(dbFile, needDBStep, needDBWorkspace, needDBTokens)
	}

	annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.rootDir, id)
	hasKnownTitle := custom.Title != "" || annotationTitle != "" ||
		(candidate.index != nil && candidate.index.Title != "") ||
		sessionCLITitle(candidate) != "" ||
		sessionRowTitle(candidate.row) != ""
	needTranscriptTokens := tokensBySession != nil &&
		(max(st.TotalTokens, dbMeta.TokenStats.TotalTokens) <= 0 || max(st.ContextTokens, dbMeta.TokenStats.ContextTokens) <= 0)

	stepCount, meta := sessionCandidateSteps(candidate, transcriptPath, dbMeta.StepCount, hasKnownTitle && !needTranscriptTokens)

	// 丢弃 CLI 端的空会话（0 步）。
	if root.sourceType == model.SessionSourceCLI && stepCount <= 0 {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}

	title := sessionCandidateTitleWithAnnotation(candidate, custom, annotationTitle, annotationModMs, meta, brainDir)
	workspacePath, workspacePaths := sessionCandidateWorkspace(candidate, custom, dbFile, hasSQLiteDB, needDBWorkspace, dbMeta)

	workspaceName := ""
	if workspacePath != "" {
		workspaceName = filepath.Base(workspacePath)
	}

	updatedMs := sessionCandidateUpdatedAt(candidate, transcriptPath, dbFile, pbFile, brainDir)

	sourceType, hostDetail := resolveSessionSource(root, custom, id, vsCodeHelper)

	isAbnormal := !hasPhysicalDB && !hasTranscript

	item := model.SessionItem{
		ID:                   id,
		Title:                title,
		SourceType:           sourceType,
		WorkspacePath:        workspacePath,
		WorkspaceName:        workspaceName,
		StepCount:            stepCount,
		ModelCallCount:       dbMeta.ModelCallCount,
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
	if tokensBySession != nil {
		applyCandidateUsage(&item, st, dbMeta, needDBTokens, meta)
	}
	if hostDetail != "" {
		detail := hostDetail
		item.ClientSourceName = detail
		item.HostDetail = &detail
	}
	return item, custom, hasPhysicalDB || hasTranscript, true
}

func sessionCandidateSteps(candidate sessionCandidate, transcriptPath string, stepCount int, skipTranscriptForTitle bool) (int, *session.TranscriptMeta) {
	var meta *session.TranscriptMeta
	if transcriptPath != "" && (stepCount <= 0 || !skipTranscriptForTitle) {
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
	return stepCount, meta
}

func sessionCandidateTitleWithAnnotation(
	candidate sessionCandidate,
	custom sessionCustomMeta,
	annotationTitle string,
	annotationModMs int64,
	meta *session.TranscriptMeta,
	brainDir string,
) string {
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
		title = firstNonEmpty(readTaskMarkdownTitle(brainDir), sessionDefaultTitlePrefix+shortSessionID(candidate.id))
	}
	return cleanSessionDisplayTitle(title)
}

func sessionCandidateWorkspace(candidate sessionCandidate, custom sessionCustomMeta, dbFile string, hasSQLiteDB, needDBWorkspace bool, dbMeta session.SessionDBMetadata) (string, []string) {
	var workspacePath string
	var workspacePaths []string
	if custom.Workspace != "" {
		workspacePath = session.SanitizeWorkspacePath(custom.Workspace)
		workspacePaths = []string{workspacePath}
	} else {
		if candidate.index != nil {
			workspacePaths = append(workspacePaths, candidate.index.WorkspacePaths...)
			if workspacePath == "" {
				workspacePath = candidate.index.WorkspacePath
			}
		}
		if candidate.cli != nil && workspacePath == "" {
			workspacePath = session.SanitizeWorkspacePath(candidate.cli.WorkspacePath)
		}
		if candidate.row != nil {
			workspacePaths = append(workspacePaths, candidate.row.workspaces...)
			if workspacePath == "" && len(candidate.row.workspaces) > 0 {
				workspacePath = session.SanitizeWorkspacePath(candidate.row.workspaces[0])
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
	return workspacePath, workspacePaths
}

func sessionCandidateUpdatedAt(candidate sessionCandidate, transcriptPath, dbFile, pbFile, brainDir string) int64 {
	updatedMs := int64(0)
	if candidate.index != nil && candidate.index.TimestampMillis > 0 {
		updatedMs = candidate.index.TimestampMillis
	}
	if updatedMs <= 0 && candidate.cli != nil && candidate.cli.TimestampMillis > 0 {
		updatedMs = candidate.cli.TimestampMillis
	}
	if updatedMs <= 0 && transcriptPath != "" {
		updatedMs = latestFileModTimeMillis(transcriptPath)
	}
	// 无索引、无转录时回退到会话库文件时间，绝不用“当前时间”，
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
	return updatedMs
}

func applyCandidateUsage(item *model.SessionItem, st store.SessionTokenStats, dbMeta session.SessionDBMetadata, needDBTokens bool, meta *session.TranscriptMeta) {
	item.TotalTokens = st.TotalTokens
	item.ContextTokens = st.ContextTokens
	item.ContextBreakdown = st.ContextBreakdown
	item.LastModelID = st.LastModelID
	item.ModelCallCount = max(item.ModelCallCount, st.ModelCallCount)
	if needDBTokens {
		dbStats := dbMeta.TokenStats
		if item.TotalTokens <= 0 {
			item.TotalTokens = dbStats.TotalTokens
		}
		if item.ContextTokens <= 0 {
			item.ContextTokens = dbStats.ContextTokens
		}
		if item.LastModelID == "" {
			item.LastModelID = dbStats.LastModelID
		}
	}
	if (item.TotalTokens <= 0 || item.ContextTokens <= 0) && meta != nil {
		if item.TotalTokens <= 0 && meta.TotalTokens > 0 {
			item.TotalTokens = meta.TotalTokens
		}
		if item.ContextTokens <= 0 && meta.ContextTokens > 0 {
			item.ContextTokens = meta.ContextTokens
		}
	}
}
