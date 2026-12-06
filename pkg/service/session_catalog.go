package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/hud"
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

type appSessionRow = session.SummaryRow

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
func sessionRoots(s *StudioService) []sessionRoot {
	if len(s.sessionRootsOverride) > 0 {
		return s.sessionRootsOverride
	}
	defaults := session.DefaultRoots(s.paths.SharedRuntimeDir())
	out := make([]sessionRoot, len(defaults))
	for i, r := range defaults {
		out[i] = sessionRoot{sourceType: r.SourceType, rootDir: r.RootDir}
	}
	return out
}

func toSessionPkgRoots(roots []sessionRoot) []session.Root {
	out := make([]session.Root, len(roots))
	for i, r := range roots {
		out[i] = session.Root{SourceType: r.sourceType, RootDir: r.rootDir}
	}
	return out
}

func sessionRootDirs(roots []sessionRoot) []string {
	dirs := make([]string, 0, len(roots))
	for _, r := range roots {
		if r.rootDir != "" {
			dirs = append(dirs, r.rootDir)
		}
	}
	return dirs
}

// buildSessionCatalog 汇总三端会话，返回未经查询条件过滤的完整目录。
func buildSessionCatalog(s *StudioService) []model.SessionItem {
	items, _ := buildSessionCatalogWithStatus(s)
	return items
}

// buildSessionCatalogWithStatus 保留同一次来源扫描的完整性状态，即使没有候选会话。
func buildSessionCatalogWithStatus(s *StudioService) ([]model.SessionItem, bool) {
	if s == nil {
		return nil, false
	}
	raw, incomplete := s.sessionMgr.RunCatalogScanCoalesced(func() (any, bool) {
		return buildSessionCatalogOnceWithStatus(s)
	})
	items, _ := raw.([]model.SessionItem)
	return slices.Clone(items), incomplete
}

func buildSessionCatalogOnceWithStatus(s *StudioService) ([]model.SessionItem, bool) {
	summaries := make(map[string]map[string]appSessionRow)
	references := collectSessionReferencesWithSummaries(s, summaries)
	candidates, catalogIncomplete := collectSessionCandidatesWithSummaries(s, references, summaries)
	subagentScan := scanSessionSubagentLinks(s, candidates)
	subagents := subagentScan.children
	references.incomplete = references.incomplete || catalogIncomplete || subagentScan.incomplete
	if len(candidates) == 0 {
		return nil, references.incomplete
	}

	tokensBySession := s.sessionMgr.QuerySessionTokenStats(s.activityStore)
	vsCodeHelper := s.vsCodeHelper()

	items := make([]model.SessionItem, 0, len(candidates))
	physicalRank := make(map[string]bool, len(candidates))
	inferred := make(map[string]map[string]bool, len(candidates))
	fallbackRoot := make(map[string]string, len(candidates))
	indexOf := make(map[string]int, len(candidates))
	for _, candidate := range candidates {
		transcriptPath, err := session.ResolveTranscriptPathWithStatus(filepath.Join(candidate.root.rootDir, "brain", candidate.id))
		if err != nil {
			references.incomplete = true
		}
		item, custom, physical, ok := resolveSessionCandidate(s, candidate, transcriptPath, subagents, vsCodeHelper, tokensBySession)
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
			inferred[item.ID][candidate.root.sourceType] = true
		}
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
	applyActiveInFlightSubagentCounts(s, items)
	return items, references.incomplete
}

func applyActiveInFlightSubagentCounts(s *StudioService, items []model.SessionItem) {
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
		parentID, childID := hud.ResolveParentSessionID(s.hudDeps(), sess.SessionID, "")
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

type sessionMutationLookup struct {
	candidates       []sessionCandidate
	subagents        map[string]bool
	refs             *sessionReferences
	refCandidates    []sessionCandidate
	refSubagents     map[string]bool
	refCandidatesSet bool
}

// sessionMutationTarget 复用列表的物理优先级、墓碑过滤和宿主来源判定。
func sessionMutationTarget(s *StudioService, sessionID string) (sessionRoot, model.SessionSourceType, error) {
	return sessionMutationTargetWithLookup(s, sessionID, nil)
}

func sessionMutationTargetWithLookup(s *StudioService, sessionID string, lookup *sessionMutationLookup) (sessionRoot, model.SessionSourceType, error) {
	if !session.IsValidSessionID(sessionID) {
		return sessionRoot{}, "", fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	vsCodeHelper := s.vsCodeHelper()
	findTarget := func(candidates []sessionCandidate, subagents map[string]bool) (sessionRoot, model.SessionSourceType, bool) {
		if subagents == nil {
			subagents = sessionCandidateSubagents(s, candidates)
		}
		var root sessionRoot
		var sourceType model.SessionSourceType
		found := false
		for _, candidate := range candidates {
			if candidate.id != sessionID {
				continue
			}
			transcriptPath := session.ResolveTranscriptPath(filepath.Join(candidate.root.rootDir, "brain", candidate.id))
			item, _, physical, ok := resolveSessionCandidate(s, candidate, transcriptPath, subagents, vsCodeHelper, nil)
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

	var primaryCandidates []sessionCandidate
	var primarySubagents map[string]bool
	if lookup != nil && lookup.candidates != nil {
		primaryCandidates = lookup.candidates
		primarySubagents = lookup.subagents
	} else {
		primaryCandidates = collectSessionCandidates(s)
	}
	if root, source, found := findTarget(primaryCandidates, primarySubagents); found {
		return root, source, nil
	}

	var refCandidates []sessionCandidate
	var refSubagents map[string]bool
	if lookup != nil {
		if !lookup.refCandidatesSet {
			var refs sessionReferences
			if lookup.refs != nil {
				refs = *lookup.refs
			} else {
				refs = collectSessionReferences(s)
			}
			lookup.refCandidates = collectSessionCandidatesWithReferences(s, refs)
			lookup.refSubagents = sessionCandidateSubagents(s, lookup.refCandidates)
			lookup.refCandidatesSet = true
		}
		refCandidates = lookup.refCandidates
		refSubagents = lookup.refSubagents
	} else {
		refs := collectSessionReferences(s)
		refCandidates = collectSessionCandidatesWithReferences(s, refs)
	}
	if root, source, found := findTarget(refCandidates, refSubagents); found {
		return root, source, nil
	}
	return sessionRoot{}, "", fmt.Errorf("未找到会话 %s 所属的数据目录", sessionID)
}

func collectSessionCandidates(s *StudioService) []sessionCandidate {
	return collectSessionCandidatesWithReferences(s, sessionReferences{})
}

func collectSessionCandidatesWithReferences(s *StudioService, references sessionReferences) []sessionCandidate {
	candidates, _ := collectSessionCandidatesWithSummaries(s, references, nil)
	return candidates
}

func collectSessionCandidatesWithSummaries(s *StudioService, references sessionReferences, summaries map[string]map[string]appSessionRow) ([]sessionCandidate, bool) {
	var candidates []sessionCandidate
	incomplete := false
	dup := make(map[string]bool)

	for _, root := range sessionRoots(s) {
		rootCandidates, rootIncomplete := collectRootCandidates(root, summaries, dup)
		candidates = append(candidates, rootCandidates...)
		if rootIncomplete {
			incomplete = true
		}
	}
	withRefs, refsIncomplete := appendReferencedCandidates(s, candidates, references, dup)
	return withRefs, incomplete || refsIncomplete
}

func collectRootCandidates(root sessionRoot, summaries map[string]map[string]appSessionRow, dup map[string]bool) ([]sessionCandidate, bool) {
	exists, readable := session.CheckReadableDir(root.rootDir)
	if !exists {
		return nil, false
	}
	if !readable {
		return nil, true
	}
	var err error

	incomplete := false
	var index map[string]session.AgyHubSummaryItem
	var indexModMs int64
	if root.sourceType == model.SessionSourceStandaloneApp || root.sourceType == model.SessionSourceCLI {
		pbPath := session.JetboxSummariesProtoPath(root.rootDir, root.sourceType)
		indexModMs = session.LatestFileModTimeMillis(pbPath)
		index, err = session.DecodeAgyHubSummariesWithStatus(pbPath)
		if err != nil && root.sourceType == model.SessionSourceStandaloneApp {
			incomplete = true
		}
	}
	var cliHistory map[string]session.CliConversation
	if root.sourceType == model.SessionSourceCLI {
		cliHistory = session.ReadCliHistory(filepath.Join(root.rootDir, "history.jsonl"))
	}
	dbPath := filepath.Join(root.rootDir, "conversation_summaries.db")
	rowModMs := session.LatestFileModTimeMillis(dbPath, dbPath+"-wal")
	rows, loaded := summaries[dbPath]
	if !loaded {
		rows, err = session.LoadSummaryRows(dbPath)
	} else {
		err = nil
	}
	if err != nil && root.sourceType == model.SessionSourceStandaloneApp {
		incomplete = true
	}

	deleted := session.LoadDeletedSessionIDs(root.rootDir)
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
	physicalIDs, err := session.ListConversationSessionIDs(filepath.Join(root.rootDir, "conversations"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		incomplete = true
	}
	ids = append(ids, physicalIDs...)

	candidates := make([]sessionCandidate, 0, len(ids))
	for _, id := range ids {
		if id == "" || deleted[id] || !session.IsValidSessionID(id) {
			continue
		}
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
	return candidates, incomplete
}

// Append newly discovered transcript-only candidates after all legacy candidates,
// so additional display evidence cannot redirect an existing mutation target.
func appendReferencedCandidates(s *StudioService, candidates []sessionCandidate, references sessionReferences, dup map[string]bool) ([]sessionCandidate, bool) {
	incomplete := false
	for _, root := range sessionRoots(s) {
		deleted := session.LoadDeletedSessionIDs(root.rootDir)
		for id := range references.byID {
			rootKey := root.rootDir + "\x00" + id
			if dup[rootKey] || deleted[id] {
				continue
			}
			if !session.HasConversationStoreFile(root.rootDir, id) {
				transcript, err := session.ResolveTranscriptPathWithStatus(filepath.Join(root.rootDir, "brain", id))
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
