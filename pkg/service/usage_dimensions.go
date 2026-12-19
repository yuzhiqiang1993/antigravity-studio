package service

import (
	"cmp"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

const (
	maxUsageSessionBuckets   = 150
	maxUsageSessionDBLookups = 120
)

type usageSessionMeta struct {
	title         string
	workspacePath string
	physical      bool
	inCatalog     bool
	isSubagent    bool
	deleted       bool
	parentID      string
}

// enrichUsageSessionAndProjectBuckets 为用量统计回填会话标题与所属项目目录，
// 先将子代理归并至父会话并剔除会话页不可见的幽灵/临时/墓碑会话，再基于同一份真实主会话集合聚合项目明细，
// 确保「按项目」与「按会话」的会话数、列表与展开下钻 100% 一致，最后收敛下发会话上限。
func enrichUsageSessionAndProjectBuckets(s *StudioService, stats *model.UsageStats) {
	if stats == nil {
		return
	}
	if stats.SessionBuckets == nil {
		stats.SessionBuckets = []model.UsageSessionBucket{}
	}
	hasRoots := s != nil && (s.paths != nil || len(s.sessionRootsOverride) > 0)
	if len(stats.SessionBuckets) > 0 && hasRoots {
		metaMap := applyUsageSessionMetadata(s, stats.SessionBuckets)
		stats.SessionBuckets = filterAndMergeCatalogSessions(stats.SessionBuckets, metaMap)
	}
	// 基于截断前的全量真实主会话聚合项目，既保项目统计准确，又避免孤立的后台临时请求制造空壳「未关联项目」。
	stats.ProjectBuckets = aggregateUsageProjects(stats.SessionBuckets)
	if len(stats.SessionBuckets) > maxUsageSessionBuckets {
		sortUsageSessionsForLimit(stats.SessionBuckets)
		stats.SessionBuckets = stats.SessionBuckets[:maxUsageSessionBuckets]
	}
}

func applyUsageSessionMetadata(s *StudioService, buckets []model.UsageSessionBucket) map[string]usageSessionMeta {
	ids := make([]string, 0, len(buckets))
	seen := make(map[string]bool, len(buckets))
	for i := range buckets {
		id := strings.TrimSpace(buckets[i].ID)
		if id == "" || seen[id] || !session.IsValidSessionID(id) {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}

	metaMap := lookupUsageSessionMetaBatch(s, ids)
	resolveMissingUsageParentMeta(s, ids, metaMap)

	for i := range buckets {
		b := &buckets[i]
		meta, ok := metaMap[b.ID]
		if !ok {
			if b.Title != "" {
				b.Title = cleanSessionDisplayTitle(b.Title)
			}
			continue
		}
		if meta.title != "" {
			b.Title = meta.title
		} else if b.Title != "" {
			b.Title = cleanSessionDisplayTitle(b.Title)
		}
		if meta.workspacePath != "" {
			b.WorkspacePath = meta.workspacePath
			b.WorkspaceName = workspaceDisplayName(meta.workspacePath)
		}
	}
	return metaMap
}

func lookupUsageSessionMetaBatch(s *StudioService, validIDs []string) map[string]usageSessionMeta {
	out := make(map[string]usageSessionMeta, len(validIDs))
	dbLookupsLeft := maxUsageSessionDBLookups
	for _, root := range sessionRoots(s) {
		if strings.TrimSpace(root.rootDir) == "" {
			continue
		}
		lookupUsageSessionMetaInRoot(s, root, validIDs, out, &dbLookupsLeft)
	}
	return out
}

type rootMetaCaches struct {
	sessions   *session.Reader
	deleted    map[string]bool
	summary    map[string]session.SummaryRow
	pbIndex    map[string]session.AgyHubSummaryItem
	pbLoaded   bool
	cliHistory map[string]session.CliConversation
	cliLoaded  bool
}

func (c *rootMetaCaches) loadPB(root sessionRoot) map[string]session.AgyHubSummaryItem {
	if !c.pbLoaded {
		pbPath := session.JetboxSummariesProtoPath(root.rootDir, root.sourceType)
		if session.FileExists(pbPath) {
			c.pbIndex = c.sessions.DecodeAgyHubSummaries(pbPath)
		}
		c.pbLoaded = true
	}
	return c.pbIndex
}

func (c *rootMetaCaches) loadCLI(root sessionRoot) map[string]session.CliConversation {
	if !c.cliLoaded {
		c.cliHistory = c.sessions.ReadCliHistory(filepath.Join(root.rootDir, session.CLIHistoryName))
		c.cliLoaded = true
	}
	return c.cliHistory
}

func lookupUsageSessionMetaInRoot(
	s *StudioService,
	root sessionRoot,
	validIDs []string,
	out map[string]usageSessionMeta,
	dbLookupsLeft *int,
) {
	caches := &rootMetaCaches{
		sessions: s.sessionMgr.Reader(),
		deleted:  session.LoadDeletedSessionIDs(root.rootDir),
	}
	caches.summary, _ = session.QuerySummaryTitlesBatch(filepath.Join(root.rootDir, session.SummaryDBName), validIDs)

	for _, id := range validIDs {
		inspectUsageSessionInRoot(s, root, id, caches, out, dbLookupsLeft)
	}
}

func inspectUsageSessionInRoot(
	s *StudioService,
	root sessionRoot,
	id string,
	caches *rootMetaCaches,
	out map[string]usageSessionMeta,
	dbLookupsLeft *int,
) {
	if caches.deleted[id] {
		markUsageSessionDeleted(out, id)
		return
	}
	brainDir := filepath.Join(root.rootDir, "brain", id)
	dbFile := session.ConversationDBPath(root.rootDir, id)
	hasSQLiteDB := session.FileExists(dbFile)
	hasPhysicalDB := hasSQLiteDB || session.FileExists(session.ConversationStoreFilePath(root.rootDir, id, ".pb"))
	transcriptPath := session.ResolveTranscriptPath(brainDir)
	hasTranscript := transcriptPath != ""
	hasBrainDir := session.DirExists(brainDir)

	row, hasRow := caches.summary[id]
	var pbItem session.AgyHubSummaryItem
	inPB := false
	if pbIndex := caches.loadPB(root); pbIndex != nil {
		pbItem, inPB = pbIndex[id]
	}
	var cliItem session.CliConversation
	inCLI := false
	if root.sourceType == model.SessionSourceCLI {
		if cliHistory := caches.loadCLI(root); cliHistory != nil {
			cliItem, inCLI = cliHistory[id]
		}
	}

	inIndex := hasRow || inPB || inCLI
	// 与 session_catalog_item.go 保持完全一致的幽灵行防线：无物理库、无转录且索引无有效 brain 目录则不在会话页。
	existsInRoot := hasPhysicalDB || hasTranscript || (inIndex && hasBrainDir)
	if !existsInRoot {
		return
	}

	custom, _ := session.ReadCustomMetaFromBrainDir(brainDir)
	isSubagent := custom.IsSubagent || (inPB && pbItem.IsSubagent) ||
		(hasTranscript && s != nil && s.sessionMgr.TranscriptHasSubagentMarker(transcriptPath))

	title, workspace := resolveRootSessionTitleAndWorkspace(
		caches.sessions,
		root, id, brainDir, dbFile, transcriptPath,
		hasSQLiteDB, hasPhysicalDB || hasTranscript,
		custom, row, hasRow, pbItem, inPB, cliItem, inCLI, dbLookupsLeft,
	)

	mergeUsageSessionMeta(out, id, usageSessionMeta{
		title:         cleanSessionDisplayTitle(title),
		workspacePath: normalizeUsageWorkspacePath(workspace),
		physical:      hasPhysicalDB || hasTranscript,
		inCatalog:     !isSubagent,
		isSubagent:    isSubagent,
	})
}

func resolveRootSessionTitleAndWorkspace(
	sessions *session.Reader,
	root sessionRoot,
	id, brainDir, dbFile, transcriptPath string,
	hasSQLiteDB, hasPhysical bool,
	custom sessionCustomMeta,
	row session.SummaryRow, hasRow bool,
	pbItem session.AgyHubSummaryItem, inPB bool,
	cliItem session.CliConversation, inCLI bool,
	dbLookupsLeft *int,
) (string, string) {
	annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.rootDir, id)
	workspace := session.SanitizeWorkspacePath(custom.Workspace)
	if workspace == "" && hasRow && len(row.Workspaces) > 0 {
		workspace = session.SanitizeWorkspacePath(row.Workspaces[0])
	}
	indexTitle := ""
	if inPB {
		indexTitle = pbItem.Title
		if workspace == "" {
			workspace = session.SanitizeWorkspacePath(pbItem.WorkspacePath)
		}
	}
	rowTitle := ""
	if hasRow {
		rowTitle = row.Title
	}
	title := selectSessionAuthoritativeTitle(custom, annotationTitle, annotationModMs, indexTitle, rowTitle)
	if inCLI {
		if title == "" {
			title = cliItem.Title
		}
		if workspace == "" {
			workspace = session.SanitizeWorkspacePath(cliItem.WorkspacePath)
		}
	}
	if title == "" && transcriptPath != "" {
		if meta := sessions.ReadTranscriptMeta(transcriptPath); meta != nil {
			title = meta.Title
		}
	}
	if title == "" && hasRow {
		title = row.Preview
	}
	if title == "" && hasPhysical {
		title = session.ReadTaskMarkdownTitle(brainDir)
	}
	if workspace == "" && hasSQLiteDB && *dbLookupsLeft > 0 {
		*dbLookupsLeft--
		dbMeta := sessions.ReadSessionDBMetadata(dbFile, false, true, false)
		workspace = session.SanitizeWorkspacePath(dbMeta.Workspace)
	}
	return title, workspace
}

func markUsageSessionDeleted(out map[string]usageSessionMeta, id string) {
	prev := out[id]
	prev.deleted = true
	out[id] = prev
}

func mergeUsageSessionMeta(out map[string]usageSessionMeta, id string, next usageSessionMeta) {
	prev, exists := out[id]
	if !exists {
		out[id] = next
		return
	}
	prev.isSubagent = prev.isSubagent || next.isSubagent
	prev.inCatalog = (prev.inCatalog || next.inCatalog) && !prev.isSubagent && !prev.deleted
	if next.physical && !prev.physical {
		if next.title != "" {
			prev.title = next.title
		}
		if next.workspacePath != "" {
			prev.workspacePath = next.workspacePath
		}
		prev.physical = true
		out[id] = prev
		return
	}
	if prev.title == "" && next.title != "" {
		prev.title = next.title
	}
	if prev.workspacePath == "" && next.workspacePath != "" {
		prev.workspacePath = next.workspacePath
	}
	out[id] = prev
}

func resolveMissingUsageParentMeta(s *StudioService, ids []string, metaMap map[string]usageSessionMeta) {
	parentByChild := make(map[string]string)
	parentQueries := make([]string, 0)
	parentSeen := make(map[string]bool)
	for _, id := range ids {
		parentID := resolveTitleParentID(s.parentSessionResolver, id, "")
		if parentID == "" || parentID == id || !session.IsValidSessionID(parentID) {
			continue
		}
		meta := metaMap[id]
		meta.parentID = parentID
		meta.isSubagent = true
		meta.inCatalog = false
		metaMap[id] = meta

		parentByChild[id] = parentID
		if _, known := metaMap[parentID]; known || parentSeen[parentID] {
			continue
		}
		parentSeen[parentID] = true
		parentQueries = append(parentQueries, parentID)
	}
	if len(parentQueries) > 0 {
		for pid, pmeta := range lookupUsageSessionMetaBatch(s, parentQueries) {
			metaMap[pid] = pmeta
		}
	}
	for childID, parentID := range parentByChild {
		parent, ok := metaMap[parentID]
		if !ok {
			continue
		}
		child := metaMap[childID]
		if child.title == "" && parent.title != "" {
			child.title = parent.title
		}
		if child.workspacePath == "" && parent.workspacePath != "" {
			child.workspacePath = parent.workspacePath
		}
		metaMap[childID] = child
	}
}

// filterAndMergeCatalogSessions 仅保留在「会话」页真实可见的主会话，
// 并将已识别的子代理消耗归并到对应父会话，剔除无物理落盘的后台临时数字 ID 与已删除墓碑。
func filterAndMergeCatalogSessions(
	buckets []model.UsageSessionBucket,
	metaMap map[string]usageSessionMeta,
) []model.UsageSessionBucket {
	if len(buckets) == 0 || len(metaMap) == 0 {
		return []model.UsageSessionBucket{}
	}
	merged := make([]model.UsageSessionBucket, 0, len(buckets))
	indexByID := make(map[string]int, len(buckets))

	addOrMerge := func(targetID string, src model.UsageSessionBucket, meta usageSessionMeta) {
		if idx, exists := indexByID[targetID]; exists {
			dst := &merged[idx]
			mergeUsageSessionBucket(dst, src)
			return
		}
		item := src
		item.ID = targetID
		if meta.title != "" {
			item.Title = meta.title
		}
		if meta.workspacePath != "" {
			item.WorkspacePath = meta.workspacePath
			item.WorkspaceName = workspaceDisplayName(meta.workspacePath)
		}
		indexByID[targetID] = len(merged)
		merged = append(merged, item)
	}

	// 先纳入主会话，保留主会话自身的主模型与来源元数据。
	for _, b := range buckets {
		meta := metaMap[b.ID]
		if !meta.inCatalog || meta.deleted || meta.isSubagent {
			continue
		}
		addOrMerge(b.ID, b, meta)
	}
	// 再将子代理会话归并至真实存在的父会话。
	for _, b := range buckets {
		meta := metaMap[b.ID]
		if !meta.isSubagent || meta.parentID == "" {
			continue
		}
		parentMeta := metaMap[meta.parentID]
		if !parentMeta.inCatalog || parentMeta.deleted || parentMeta.isSubagent {
			continue
		}
		addOrMerge(meta.parentID, b, parentMeta)
	}
	return merged
}

func mergeUsageSessionBucket(dst *model.UsageSessionBucket, src model.UsageSessionBucket) {
	if src.LastActiveMs > dst.LastActiveMs {
		dst.LastActiveMs = src.LastActiveMs
	}
	if src.TotalTokens > dst.TotalTokens && src.PrimaryModelID != "" {
		dst.PrimaryModelID = src.PrimaryModelID
		dst.PrimaryModelName = src.PrimaryModelName
	}
	if src.ModelCount > dst.ModelCount {
		dst.ModelCount = src.ModelCount
	}
	dst.Calls += src.Calls
	dst.TotalTokens += src.TotalTokens
	dst.Input += src.Input
	dst.Output += src.Output
	dst.CacheRead += src.CacheRead
	dst.CacheWrite += src.CacheWrite
	dst.Reasoning += src.Reasoning
	dst.Unattributed += src.Unattributed
	dst.CostUsd += src.CostUsd
	dst.SavingsUsd += src.SavingsUsd
	dst.PricingMatched = dst.PricingMatched || src.PricingMatched
	dst.CostLowerBound = dst.CostLowerBound || src.CostLowerBound
	dst.UnpricedCalls += src.UnpricedCalls
}

func normalizeUsageWorkspacePath(raw string) string {
	clean := session.SanitizeWorkspacePath(raw)
	if clean == "" {
		return ""
	}
	if normalized, err := normalizeWorkspaceValue(clean); err == nil && normalized != "" {
		return normalized
	}
	return filepath.Clean(clean)
}

func usageWorkspaceProjectKey(workspacePath string) string {
	if workspacePath == "" {
		return ""
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(workspacePath)
	}
	return workspacePath
}

func workspaceDisplayName(workspacePath string) string {
	if workspacePath == "" {
		return ""
	}
	base := filepath.Base(workspacePath)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return workspacePath
	}
	return base
}

func aggregateUsageProjects(sessions []model.UsageSessionBucket) []model.UsageProjectBucket {
	projects := make(map[string]*model.UsageProjectBucket)

	getOrCreate := func(wsPath string) *model.UsageProjectBucket {
		key := usageWorkspaceProjectKey(wsPath)
		pb := projects[key]
		if pb == nil {
			pb = &model.UsageProjectBucket{
				ID:            wsPath,
				Name:          workspaceDisplayName(wsPath),
				WorkspacePath: wsPath,
			}
			projects[key] = pb
		}
		return pb
	}

	for _, sb := range sessions {
		pb := getOrCreate(sb.WorkspacePath)
		pb.SessionCount++
		if sb.LastActiveMs > pb.LastActiveMs {
			pb.LastActiveMs = sb.LastActiveMs
		}
		pb.Calls += sb.Calls
		pb.TotalTokens += sb.TotalTokens
		pb.Input += sb.Input
		pb.Output += sb.Output
		pb.CacheRead += sb.CacheRead
		pb.CacheWrite += sb.CacheWrite
		pb.Reasoning += sb.Reasoning
		pb.Unattributed += sb.Unattributed
		pb.CostUsd += sb.CostUsd
		pb.SavingsUsd += sb.SavingsUsd
		pb.PricingMatched = pb.PricingMatched || sb.PricingMatched
		pb.CostLowerBound = pb.CostLowerBound || sb.CostLowerBound
		pb.UnpricedCalls += sb.UnpricedCalls
	}

	out := make([]model.UsageProjectBucket, 0, len(projects))
	for _, pb := range projects {
		if pb.TotalTokens <= 0 && pb.Calls <= 0 {
			continue
		}
		out = append(out, *pb)
	}
	slices.SortFunc(out, func(a, b model.UsageProjectBucket) int {
		if c := cmp.Compare(b.TotalTokens, a.TotalTokens); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func sortUsageSessionsForLimit(sessions []model.UsageSessionBucket) {
	hasAnyPriced := false
	for i := range sessions {
		if sessions[i].PricingMatched && sessions[i].CostUsd > 0 {
			hasAnyPriced = true
			break
		}
	}
	slices.SortFunc(sessions, func(a, b model.UsageSessionBucket) int {
		if hasAnyPriced {
			if c := cmp.Compare(b.CostUsd, a.CostUsd); c != 0 {
				return c
			}
		}
		if c := cmp.Compare(b.TotalTokens, a.TotalTokens); c != 0 {
			return c
		}
		return cmp.Compare(b.LastActiveMs, a.LastActiveMs)
	})
}
