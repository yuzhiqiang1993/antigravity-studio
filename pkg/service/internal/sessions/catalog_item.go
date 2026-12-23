package sessions

import (
	"path/filepath"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// resolveSessionCandidate 将候选会话解析为主列表条目；返回 false 表示应被丢弃。
// physical 表示该会话在本根目录下持有真实物理文件（会话库或转录）。
func resolveSessionCandidate(
	s *Service,
	candidate sessionCandidate,
	transcriptPath string,
	subagents map[string]bool,
	vsCodeHelper *host.VsCodeSessionStorageHelper,
	tokensBySession map[string]store.SessionTokenStats,
) (model.SessionItem, session.CustomMeta, bool, bool) {
	id := candidate.id
	root := candidate.root
	sessions := s.State.Reader()

	dbFile := session.ConversationDBPath(root.RootDir, id)
	pbFile := session.ConversationStoreFilePath(root.RootDir, id, ".pb")
	brainDir := filepath.Join(root.RootDir, "brain", id)
	hasSQLiteDB := session.FileExists(dbFile)
	hasPhysicalDB := hasSQLiteDB || session.FileExists(pbFile)

	hasTranscript := transcriptPath != ""
	inIndex := candidate.index != nil || candidate.cli != nil || candidate.row != nil

	// 幽灵行防线：无物理库、无转录、且索引未指向有效 brain 目录时坚决丢弃。
	if !hasPhysicalDB && !hasTranscript && !(inIndex && session.DirExists(brainDir)) {
		return model.SessionItem{}, session.CustomMeta{}, false, false
	}

	custom, _ := readSessionCustomMeta(s, id, root)
	if isSubagentCandidate(s, candidate, custom, subagents, transcriptPath) {
		return model.SessionItem{}, session.CustomMeta{}, false, false
	}

	// 先按显示规则归一工作区。即使索引中只有空路径，也只打开一次会话库。
	workspace, workspaces := sessionCandidateWorkspace(candidate, custom)
	needDBWorkspace := custom.Workspace == "" && workspace == "" && hasSQLiteDB

	var needDBTokens bool
	var st store.SessionTokenStats
	if tokensBySession != nil {
		st = tokensBySession[id]
		needDBTokens = (st.TotalTokens <= 0 || st.ContextTokens <= 0) && hasSQLiteDB
	}

	var dbMeta session.SessionDBMetadata
	if hasSQLiteDB {
		dbMeta = sessions.ReadSessionDBMetadata(dbFile, true, needDBWorkspace, needDBTokens)
	}

	annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.RootDir, id)
	hasKnownTitle := custom.Title != "" || annotationTitle != "" ||
		(candidate.index != nil && candidate.index.Title != "") ||
		sessionCLITitle(candidate) != "" ||
		sessionRowTitle(candidate.row) != ""
	needTranscriptTokens := tokensBySession != nil &&
		(max(st.TotalTokens, dbMeta.TokenStats.TotalTokens) <= 0 || max(st.ContextTokens, dbMeta.TokenStats.ContextTokens) <= 0)

	stepCount, meta := sessionCandidateSteps(sessions, candidate, transcriptPath, dbMeta.StepCount, hasKnownTitle && !needTranscriptTokens)
	if root.SourceType == model.SessionSourceCLI && stepCount <= 0 {
		return model.SessionItem{}, session.CustomMeta{}, false, false
	}

	if needDBWorkspace {
		workspace = dbMeta.Workspace
	}
	if custom.Workspace == "" {
		workspaces = dedupeSessionPaths(append(workspaces, workspace))
	}
	title, fromContent := sessionCandidateTitleWithAnnotation(candidate, custom, annotationTitle, annotationModMs, meta, brainDir)
	updated := sessionCandidateUpdatedAt(candidate, transcriptPath, dbFile, pbFile, brainDir)
	source, hostDetail := resolveSessionSource(root, custom, id, vsCodeHelper)
	item := model.SessionItem{
		ID:                   id,
		Title:                title,
		TitleFromContent:     fromContent,
		SourceType:           source,
		StepCount:            stepCount,
		ModelCallCount:       dbMeta.ModelCallCount,
		UpdatedAtEpochMillis: updated,
		CreatedAtEpochMillis: updated,
		SizeBytes:            session.SessionPhysicalSizeWithTranscript(root.RootDir, id, transcriptPath),
		IsAbnormal:           !hasPhysicalDB && transcriptPath == "",
		IsEmpty:              transcriptPath == "",
		IsPinned:             custom.IsPinned,
		BrainPath:            brainDir,
		IsRelay:              root.SourceType == model.SessionSourceStandaloneApp && source == model.SessionSourceVSCode,
		WorkspacePath:        workspace,
		WorkspacePaths:       workspaces,
	}
	if workspace != "" {
		item.WorkspaceName = filepath.Base(workspace)
	}
	if tokensBySession != nil {
		applyCandidateUsage(&item, st, dbMeta, needDBTokens, meta)
	}
	if hostDetail != "" {
		item.ClientSourceName = hostDetail
		item.HostDetail = &hostDetail
	}
	return item, custom, hasPhysicalDB || hasTranscript, true
}

func isSubagentCandidate(s *Service, candidate sessionCandidate, custom session.CustomMeta, subagents map[string]bool, transcriptPath string) bool {
	return custom.IsSubagent || subagents[candidate.id] || (candidate.index != nil && candidate.index.IsSubagent) ||
		(transcriptPath != "" && s.State.TranscriptHasSubagentMarker(transcriptPath))
}

func sessionCandidateSteps(sessions *session.Reader, candidate sessionCandidate, transcriptPath string, stepCount int, skipTranscriptForTitle bool) (int, *session.TranscriptMeta) {
	var meta *session.TranscriptMeta
	if transcriptPath != "" && (stepCount <= 0 || !skipTranscriptForTitle) {
		meta = sessions.ReadTranscriptMeta(transcriptPath)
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
	custom session.CustomMeta,
	annotationTitle string,
	annotationModMs int64,
	meta *session.TranscriptMeta,
	brainDir string,
) (string, bool) {
	rowTitle := ""
	if candidate.row != nil {
		rowTitle = candidate.row.Title
	}
	indexTitle := ""
	if candidate.index != nil {
		indexTitle = candidate.index.Title
	}
	if title := selectSessionAuthoritativeTitle(custom, annotationTitle, annotationModMs, indexTitle, rowTitle); title != "" {
		return cleanSessionDisplayTitle(title), false
	}
	title := model.FirstNonEmptyTrimmed(sessionCLITitle(candidate), transcriptMetaTitle(meta), sessionRowTitle(candidate.row))
	if title == "" {
		title = session.ReadTaskMarkdownTitle(brainDir)
	}
	if title == "" {
		return sessionDefaultTitlePrefix + shortSessionID(candidate.id), false
	}
	return cleanSessionDisplayTitle(title), true
}

func sessionCandidateWorkspace(candidate sessionCandidate, custom session.CustomMeta) (string, []string) {
	if custom.Workspace != "" {
		path := session.SanitizeWorkspacePath(custom.Workspace)
		return path, []string{path}
	}
	var path string
	var paths []string
	if candidate.index != nil {
		paths = append(paths, candidate.index.WorkspacePaths...)
		path = candidate.index.WorkspacePath
	}
	if candidate.cli != nil && path == "" {
		path = session.SanitizeWorkspacePath(candidate.cli.WorkspacePath)
	}
	if candidate.row != nil {
		paths = append(paths, candidate.row.Workspaces...)
		if path == "" && len(candidate.row.Workspaces) > 0 {
			path = session.SanitizeWorkspacePath(candidate.row.Workspaces[0])
		}
	}
	return path, paths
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
