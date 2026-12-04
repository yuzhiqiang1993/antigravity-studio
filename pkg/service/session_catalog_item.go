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
func resolveSessionCandidate(
	s *StudioService,
	candidate sessionCandidate,
	subagents map[string]bool,
	vsCodeHelper *host.VsCodeSessionStorageHelper,
	tokensBySession map[string]store.SessionTokenStats,
) (model.SessionItem, sessionCustomMeta, bool, bool) {
	id := candidate.id
	root := candidate.root

	dbFile := session.ConversationDBPath(root.rootDir, id)
	pbFile := session.ConversationStoreFilePath(root.rootDir, id, ".pb")
	brainDir := filepath.Join(root.rootDir, "brain", id)
	hasPhysicalDB := session.FileExists(dbFile) || session.FileExists(pbFile)
	hasBrainDir := session.DirExists(brainDir)

	transcriptPath := session.ResolveTranscriptPath(brainDir)
	hasTranscript := transcriptPath != ""
	inIndex := candidate.index != nil || candidate.cli != nil || candidate.row != nil

	// 幽灵行防线：无物理库、无转录、且索引未指向有效 brain 目录时坚决丢弃。
	if !hasPhysicalDB && !hasTranscript && !(inIndex && hasBrainDir) {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}

	custom, _ := readSessionCustomMeta(s, id, root)
	if custom.IsSubagent || subagents[id] || (candidate.index != nil && candidate.index.IsSubagent) {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}
	if hasTranscript && s.sessionMgr.transcriptHasSubagentMarker(transcriptPath) {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}

	hasSQLiteDB := session.FileExists(dbFile)
	hasWorkspaceFromMemory := custom.Workspace != "" ||
		(candidate.index != nil && candidate.index.WorkspacePath != "") ||
		(candidate.cli != nil && candidate.cli.WorkspacePath != "") ||
		(candidate.row != nil && len(candidate.row.Workspaces) > 0)
	needDBWorkspace := !hasWorkspaceFromMemory && hasSQLiteDB

	var needDBTokens bool
	var st store.SessionTokenStats
	if tokensBySession != nil {
		st = tokensBySession[id]
		needDBTokens = (st.TotalTokens <= 0 || st.ContextTokens <= 0) && hasSQLiteDB
	}

	var dbMeta session.SessionDBMetadata
	if hasSQLiteDB || needDBWorkspace || needDBTokens {
		dbMeta = session.ReadSessionDBMetadata(dbFile, hasSQLiteDB, needDBWorkspace, needDBTokens)
	}

	annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.rootDir, id)
	hasKnownTitle := custom.Title != "" || annotationTitle != "" ||
		(candidate.index != nil && candidate.index.Title != "") ||
		sessionCLITitle(candidate) != "" ||
		sessionRowTitle(candidate.row) != ""
	needTranscriptTokens := tokensBySession != nil &&
		(max(st.TotalTokens, dbMeta.TokenStats.TotalTokens) <= 0 || max(st.ContextTokens, dbMeta.TokenStats.ContextTokens) <= 0)

	stepCount, meta := sessionCandidateSteps(candidate, transcriptPath, dbMeta.StepCount, hasKnownTitle && !needTranscriptTokens)
	if root.sourceType == model.SessionSourceCLI && stepCount <= 0 {
		return model.SessionItem{}, sessionCustomMeta{}, false, false
	}

	item := buildCandidateSessionItem(candidate, custom, vsCodeHelper, dbMeta, annotationTitle, annotationModMs, meta, stepCount, dbFile, pbFile, brainDir, transcriptPath, hasPhysicalDB, hasSQLiteDB, needDBWorkspace, needDBTokens, st, tokensBySession != nil)
	return item, custom, hasPhysicalDB || hasTranscript, true
}

func buildCandidateSessionItem(
	candidate sessionCandidate,
	custom sessionCustomMeta,
	vsCodeHelper *host.VsCodeSessionStorageHelper,
	dbMeta session.SessionDBMetadata,
	annotationTitle string,
	annotationModMs int64,
	meta *session.TranscriptMeta,
	stepCount int,
	dbFile, pbFile, brainDir, transcriptPath string,
	hasPhysicalDB, hasSQLiteDB, needDBWorkspace, needDBTokens bool,
	st store.SessionTokenStats,
	hasTokens bool,
) model.SessionItem {
	id := candidate.id
	root := candidate.root
	title := sessionCandidateTitleWithAnnotation(candidate, custom, annotationTitle, annotationModMs, meta, brainDir)
	workspacePath, workspacePaths := sessionCandidateWorkspace(candidate, custom, dbFile, hasSQLiteDB, needDBWorkspace, dbMeta)
	workspaceName := ""
	if workspacePath != "" {
		workspaceName = filepath.Base(workspacePath)
	}
	updatedMs := sessionCandidateUpdatedAt(candidate, transcriptPath, dbFile, pbFile, brainDir)
	sourceType, hostDetail := resolveSessionSource(root, custom, id, vsCodeHelper)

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
		SizeBytes:            session.SessionPhysicalSize(root.rootDir, id),
		IsAbnormal:           !hasPhysicalDB && transcriptPath == "",
		IsEmpty:              transcriptPath == "",
		IsPinned:             custom.IsPinned,
		IsSubagent:           false,
		WorkspacePaths:       workspacePaths,
		BrainPath:            brainDir,
		IsRelay:              root.sourceType == model.SessionSourceStandaloneApp && sourceType == model.SessionSourceVSCode,
	}
	if hasTokens {
		applyCandidateUsage(&item, st, dbMeta, needDBTokens, meta)
	}
	if hostDetail != "" {
		detail := hostDetail
		item.ClientSourceName = detail
		item.HostDetail = &detail
	}
	return item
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
	if stepCount <= 0 && candidate.row != nil && candidate.row.StepCount > 0 {
		stepCount = candidate.row.StepCount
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
		rowTitle = candidate.row.Title
		if ts := parseSessionTimestampMillis(candidate.row.LastModTime); ts > rowModMs {
			rowModMs = ts
		}
	}
	indexTitle := ""
	if candidate.index != nil {
		indexTitle = candidate.index.Title
	}
	title := model.FirstNonEmptyTrimmed(
		selectSessionAuthoritativeTitle(custom, annotationTitle, annotationModMs, indexTitle, candidate.indexModMs, rowTitle, rowModMs),
		sessionCLITitle(candidate),
		transcriptMetaTitle(meta),
		sessionRowTitle(candidate.row),
	)
	if title == "" {
		title = model.FirstNonEmptyTrimmed(session.ReadTaskMarkdownTitle(brainDir), sessionDefaultTitlePrefix+shortSessionID(candidate.id))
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
			workspacePaths = append(workspacePaths, candidate.row.Workspaces...)
			if workspacePath == "" && len(candidate.row.Workspaces) > 0 {
				workspacePath = session.SanitizeWorkspacePath(candidate.row.Workspaces[0])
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
		updatedMs = session.LatestFileModTimeMillis(transcriptPath)
	}
	if updatedMs <= 0 {
		updatedMs = session.LatestFileModTimeMillis(dbFile, pbFile)
	}
	if updatedMs <= 0 && candidate.row != nil {
		updatedMs = parseSessionTimestampMillis(candidate.row.LastModTime)
	}
	if updatedMs <= 0 {
		updatedMs = session.LatestFileModTimeMillis(brainDir)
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
