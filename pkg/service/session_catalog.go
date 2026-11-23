package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

// 会话目录构建：以物理存储根目录为唯一真相来源，每个根目录独立扫描：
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

// sessionRoots 返回三端物理根目录。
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
	subagentScan := s.scanSessionSubagentLinks(candidates)
	subagents := subagentScan.children
	references.incomplete = references.incomplete || catalogIncomplete || subagentScan.incomplete
	if len(candidates) == 0 {
		return nil, references.incomplete
	}

	tokensBySession := s.sessionMgr.querySessionTokenStats(s.activityStore)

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
		item.SubagentCount = countDescendantSubagents(item.ID, subagentScan.byParent)
	}
	s.applyActiveInFlightSubagentCounts(items)
	return items, references.incomplete
}

func (s *StudioService) applyActiveInFlightSubagentCounts(items []model.SessionItem) {
	if s.proxyServer == nil || s.proxyServer.GetInFlightRegistry() == nil || len(items) == 0 {
		return
	}
	activeByParent := make(map[string]map[string]struct{})
	for _, sess := range s.proxyServer.GetInFlightRegistry().GetActiveSessions() {
		if sess.IsRetiring || (!sess.IsSubagent && !strings.Contains(sess.SessionID, "::")) {
			continue
		}
		if model.IsAuxiliaryActionKind(sess.ActionKind) {
			continue
		}
		parentID, childID := s.resolveHUDParentSessionID(sess.SessionID, "")
		if parentID == "" || childID == "" {
			continue
		}
		set := activeByParent[parentID]
		if set == nil {
			set = make(map[string]struct{})
			activeByParent[parentID] = set
		}
		set[childID] = struct{}{}
	}
	if len(activeByParent) == 0 {
		return
	}
	for i := range items {
		if set := activeByParent[items[i].ID]; len(set) > 0 {
			items[i].ActiveSubagentCount = len(set)
			if items[i].SubagentCount < len(set) {
				items[i].SubagentCount = len(set)
			}
		}
	}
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
// 三个物理根各自独立发现 ID，不跨根去重：某个 ID 可能同时
// 出现在 App 索引与 CLI 历史中，归属由“谁真正持有物理文件”在解析阶段裁定。
func (s *StudioService) collectSessionCandidates() []sessionCandidate {
	return s.collectSessionCandidatesWithReferences(sessionReferences{})
}

func (s *StudioService) collectSessionCandidatesWithReferences(references sessionReferences) []sessionCandidate {
	candidates, _ := s.collectSessionCandidatesWithSummaries(references, nil)
	return candidates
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
	withRefs, refsIncomplete := s.appendReferencedCandidates(candidates, references, dup)
	return withRefs, incomplete || refsIncomplete
}

// Append newly discovered transcript-only candidates after all legacy candidates,
// so additional display evidence cannot redirect an existing mutation target.
func (s *StudioService) appendReferencedCandidates(candidates []sessionCandidate, references sessionReferences, dup map[string]bool) ([]sessionCandidate, bool) {
	incomplete := false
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
