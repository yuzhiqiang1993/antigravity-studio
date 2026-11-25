package service

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

// =========================================================================
// 5. 会话管理大盘 (Sessions Roaming) - 只读查询与元数据加载
// =========================================================================

// sessionCustomMeta 复用 session.CustomMeta。
type sessionCustomMeta = session.CustomMeta

// readSessionCustomMeta 目标根优先，再按列表既有顺序回退；同时保留原始 JSON 供旧元数据迁移。
func readSessionCustomMeta(s *StudioService, sessionID string, root sessionRoot) (sessionCustomMeta, []byte) {
	return session.ReadCustomMeta(
		sessionID,
		session.Root{SourceType: root.sourceType, RootDir: root.rootDir},
		toSessionPkgRoots(sessionRoots(s)),
	)
}

// GetSessions 条件筛选并返回跨端会话列表。
// 三端物理根目录独立扫描后合并，已剔除子代理、删除墓碑与幽灵行。
func (s *StudioService) GetSessions(filter model.SessionFilter) ([]model.SessionItem, error) {
	return filterSessions(buildSessionCatalog(s), filter), nil
}

// GetSessionsWithStatus 返回筛选结果及同一次来源扫描的完整性状态。
func (s *StudioService) GetSessionsWithStatus(filter model.SessionFilter) (model.SessionCatalogResult, error) {
	items, incomplete := buildSessionCatalogWithStatus(s)
	filtered := filterSessions(items, filter)
	if filtered == nil {
		filtered = []model.SessionItem{}
	}
	return model.SessionCatalogResult{Items: filtered, SourceDetectionIncomplete: incomplete}, nil
}

func filterSessions(items []model.SessionItem, filter model.SessionFilter) []model.SessionItem {
	var filtered []model.SessionItem
	qLower := strings.ToLower(strings.TrimSpace(filter.Query))
	for _, it := range items {
		if filter.SourceType != nil && *filter.SourceType != "" && *filter.SourceType != "all" {
			matched := false
			for _, source := range it.SourceHosts {
				if source == *filter.SourceType {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if filter.SelectedWorkspace != nil && *filter.SelectedWorkspace != "" {
			if it.WorkspaceName != *filter.SelectedWorkspace && it.WorkspacePath != *filter.SelectedWorkspace {
				continue
			}
		}
		if qLower != "" {
			match := strings.Contains(strings.ToLower(it.Title), qLower) ||
				strings.Contains(strings.ToLower(it.ID), qLower) ||
				strings.Contains(strings.ToLower(it.WorkspaceName), qLower)
			if !match {
				continue
			}
		}
		filtered = append(filtered, it)
	}

	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].IsPinned != filtered[j].IsPinned {
			return filtered[i].IsPinned
		}
		switch filter.SortOrder {
		case model.SessionSortOrderInteractions:
			return filtered[i].StepCount > filtered[j].StepCount
		case model.SessionSortOrderTitle:
			return filtered[i].Title < filtered[j].Title
		default: // Recent
			return filtered[i].UpdatedAtEpochMillis > filtered[j].UpdatedAtEpochMillis
		}
	})

	return filtered
}

// allSessionRootsFor 查找包含指定会话物理数据或索引的所有物理根目录。
func allSessionRootsFor(s *StudioService, sessionID string) []sessionRoot {
	var matched []sessionRoot
	seenPaths := make(map[string]bool)
	for _, root := range sessionRoots(s) {
		cleanRoot := filepath.Clean(root.rootDir)
		if seenPaths[cleanRoot] {
			continue
		}
		found := session.HasConversationStoreFileLstat(root.rootDir, sessionID)
		if !found {
			found = session.HasBrainDirLstat(root.rootDir, sessionID)
		}
		if !found {
			found = session.HasSummaryRow(root.rootDir, sessionID)
		}
		if found {
			seenPaths[cleanRoot] = true
			matched = append(matched, root)
		}
	}
	return matched
}

func hasActiveSessionDataInRoot(root sessionRoot, sessionID string) bool {
	if session.HasConversationStoreFileLstat(root.rootDir, sessionID) {
		return true
	}
	return session.ResolveTranscriptPath(filepath.Join(root.rootDir, "brain", sessionID)) != ""
}

// sessionMutationRoots 定位会话所在的所有有效物理根目录，自动过滤隐藏子代理与已删除墓碑。
func sessionMutationRoots(s *StudioService, sessionID string) ([]sessionRoot, error) {
	return sessionMutationRootsWithLookup(s, sessionID, nil)
}

func sessionMutationRootsWithLookup(s *StudioService, sessionID string, lookup *sessionMutationLookup) ([]sessionRoot, error) {
	if !session.IsValidSessionID(sessionID) {
		return nil, fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	var candidates []sessionCandidate
	var subagents map[string]bool
	if lookup != nil {
		candidates = lookup.candidates
		subagents = lookup.subagents
	}
	if candidates == nil {
		candidates = collectSessionCandidates(s)
	}
	if subagents == nil {
		subagents = sessionCandidateSubagents(s, candidates)
	}
	if subagents[sessionID] {
		return nil, fmt.Errorf("会话 %s 无可确定的列表目标", sessionID)
	}
	for _, r := range sessionRoots(s) {
		custom, _ := session.ReadCustomMetaFromBrainDir(filepath.Join(r.rootDir, "brain", sessionID))
		if custom.IsSubagent {
			return nil, fmt.Errorf("会话 %s 无可确定的列表目标", sessionID)
		}
		if tp := session.ResolveTranscriptPath(filepath.Join(r.rootDir, "brain", sessionID)); tp != "" && session.TranscriptHasSubagentMarkerFile(tp) {
			return nil, fmt.Errorf("会话 %s 无可确定的列表目标", sessionID)
		}
	}

	var roots []sessionRoot
	seen := make(map[string]bool)
	addRoot := func(r sessionRoot) {
		clean := filepath.Clean(r.rootDir)
		if !seen[clean] {
			seen[clean] = true
			roots = append(roots, r)
		}
	}

	if primary, _, err := sessionMutationTargetWithLookup(s, sessionID, lookup); err == nil {
		addRoot(primary)
	}
	for _, r := range allSessionRootsFor(s, sessionID) {
		if session.LoadDeletedSessionIDs(r.rootDir)[sessionID] {
			continue
		}
		if hasActiveSessionDataInRoot(r, sessionID) {
			addRoot(r)
		}
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("会话 %s 无可确定的列表目标", sessionID)
	}
	return roots, nil
}

func findIDEScopeForRoot(s *StudioService, root sessionRoot) *sessionrpc.ScopedSessionIndex {
	if root.sourceType == model.SessionSourceIDE {
		if sc, err := sessionIndexScope(root); err == nil {
			return &sc
		}
	} else if root.sourceType == model.SessionSourceStandaloneApp {
		for _, candidate := range sessionRoots(s) {
			if candidate.sourceType == model.SessionSourceIDE {
				if sc, err := sessionIndexScope(candidate); err == nil {
					return &sc
				}
			}
		}
	}
	return nil
}
