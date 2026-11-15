package service

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	_ "modernc.org/sqlite"
)

// =========================================================================
// 5. 会话管理大盘 (Sessions Roaming) - 只读查询与元数据加载
// =========================================================================

// sessionCustomMeta 会话 brain 目录下 custom-meta.json 的增强元数据。
type sessionCustomMeta struct {
	Title          string
	TitleUpdatedAt int64
	Workspace      string
	ProjectID      string
	IsPinned       bool
	HostClient     string
	HostDetail     string
	IsSubagent     bool
}

// readSessionCustomMeta 目标根优先，再按列表既有顺序回退；同时保留原始 JSON 供旧元数据迁移。
func (s *StudioService) readSessionCustomMeta(sessionID string, root sessionRoot) (sessionCustomMeta, []byte) {
	if root.rootDir != "" {
		if custom, raw := readSessionCustomMetaFromBrainDir(filepath.Join(root.rootDir, "brain", sessionID)); raw != nil {
			return custom, raw
		}
	}
	for _, candidate := range s.sessionRoots() {
		if candidate.rootDir == root.rootDir {
			continue
		}
		if custom, raw := readSessionCustomMetaFromBrainDir(filepath.Join(candidate.rootDir, "brain", sessionID)); raw != nil {
			return custom, raw
		}
	}
	return sessionCustomMeta{}, nil
}

// readSessionCustomMetaFromBrainDir 读取指定 brain 目录下的 custom-meta.json。
func readSessionCustomMetaFromBrainDir(bDir string) (sessionCustomMeta, []byte) {
	customMetaFile := filepath.Join(bDir, "custom-meta.json")
	data, err := os.ReadFile(customMetaFile)
	if err != nil || len(data) == 0 {
		return sessionCustomMeta{}, nil
	}
	var meta struct {
		CustomTitle    string `json:"customTitle"`
		Title          string `json:"title"`
		TitleUpdatedAt int64  `json:"titleUpdatedAt"`
		UpdatedAt      int64  `json:"updatedAt"`
		Workspace      string `json:"workspacePath"`
		ProjectID      string `json:"workspaceProjectId"`
		IsPinned       bool   `json:"isPinned"`
		HostClient     string `json:"hostClient"`
		HostDetail     string `json:"hostDetail"`
		IsSubagent     bool   `json:"isSubagent"`
	}
	if json.Unmarshal(data, &meta) != nil {
		return sessionCustomMeta{}, nil
	}
	custom := sessionCustomMeta{
		Workspace:  meta.Workspace,
		ProjectID:  meta.ProjectID,
		IsPinned:   meta.IsPinned,
		HostClient: meta.HostClient,
		HostDetail: meta.HostDetail,
		IsSubagent: meta.IsSubagent,
	}
	if meta.CustomTitle != "" {
		custom.Title = meta.CustomTitle
	} else if meta.Title != "" {
		custom.Title = meta.Title
	}
	if meta.TitleUpdatedAt > 0 {
		custom.TitleUpdatedAt = meta.TitleUpdatedAt
	} else if meta.UpdatedAt > 0 {
		custom.TitleUpdatedAt = meta.UpdatedAt
	}
	return custom, data
}

// GetSessions 条件筛选并返回跨端会话列表
//
// 数据底座对齐 CMP：三端物理根目录独立扫描后合并，已剔除子代理、删除墓碑与幽灵行。
func (s *StudioService) GetSessions(filter model.SessionFilter) ([]model.SessionItem, error) {
	return filterSessions(s.buildSessionCatalog(), filter), nil
}

// GetSessionsWithStatus 返回筛选结果及同一次来源扫描的完整性状态。
func (s *StudioService) GetSessionsWithStatus(filter model.SessionFilter) (model.SessionCatalogResult, error) {
	items, incomplete := s.buildSessionCatalogWithStatus()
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

	// 排序：置顶会话一律排在最前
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
func (s *StudioService) allSessionRootsFor(sessionID string) []sessionRoot {
	var matched []sessionRoot
	seenPaths := make(map[string]bool)
	for _, root := range s.sessionRoots() {
		cleanRoot := filepath.Clean(root.rootDir)
		if seenPaths[cleanRoot] {
			continue
		}
		found := hasConversationStoreFileLstat(root.rootDir, sessionID)
		if !found {
			brain := filepath.Join(root.rootDir, "brain", sessionID)
			if entry, err := os.Lstat(brain); err == nil && entry.IsDir() {
				found = true
			}
		}
		if !found {
			if db, err := openSessionSummary(root.rootDir); err == nil && db != nil {
				var count int
				if err := db.QueryRow("SELECT COUNT(1) FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&count); err == nil && count > 0 {
					found = true
				}
				_ = db.Close()
			}
		}
		if found {
			seenPaths[cleanRoot] = true
			matched = append(matched, root)
		}
	}
	return matched
}

func (s *StudioService) hasActiveSessionDataInRoot(root sessionRoot, sessionID string) bool {
	if hasConversationStoreFileLstat(root.rootDir, sessionID) {
		return true
	}
	return resolveTranscriptPath(filepath.Join(root.rootDir, "brain", sessionID)) != ""
}

// sessionMutationRoots 定位会话所在的所有有效物理根目录，自动过滤隐藏子代理与已删除墓碑。
func (s *StudioService) sessionMutationRoots(sessionID string) ([]sessionRoot, error) {
	return s.sessionMutationRootsWithCandidates(sessionID, nil, nil)
}

func (s *StudioService) sessionMutationRootsWithCandidates(sessionID string, cachedCandidates []sessionCandidate, cachedSubagents map[string]bool) ([]sessionRoot, error) {
	if !session.IsValidSessionID(sessionID) {
		return nil, fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	candidates := cachedCandidates
	if candidates == nil {
		candidates = s.collectSessionCandidates()
	}
	subagents := cachedSubagents
	if subagents == nil {
		subagents = s.sessionCandidateSubagents(candidates)
	}
	if subagents[sessionID] {
		return nil, fmt.Errorf("会话 %s 无可确定的列表目标", sessionID)
	}
	for _, r := range s.sessionRoots() {
		custom, _ := readSessionCustomMetaFromBrainDir(filepath.Join(r.rootDir, "brain", sessionID))
		if custom.IsSubagent {
			return nil, fmt.Errorf("会话 %s 无可确定的列表目标", sessionID)
		}
		if tp := resolveTranscriptPath(filepath.Join(r.rootDir, "brain", sessionID)); tp != "" && transcriptHasSubagentMarkerFile(tp) {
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

	if primary, _, err := s.sessionMutationTarget(sessionID); err == nil {
		addRoot(primary)
	}
	for _, r := range s.allSessionRootsFor(sessionID) {
		if loadDeletedSessionIDs(r.rootDir)[sessionID] {
			continue
		}
		if s.hasActiveSessionDataInRoot(r, sessionID) {
			addRoot(r)
		}
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("会话 %s 无可确定的列表目标", sessionID)
	}
	return roots, nil
}

func (s *StudioService) findIDEScopeForRoot(root sessionRoot) *host.ScopedSessionIndex {
	if root.sourceType == model.SessionSourceIDE {
		if sc, err := sessionIndexScope(root); err == nil {
			return &sc
		}
	} else if root.sourceType == model.SessionSourceStandaloneApp {
		for _, candidate := range s.sessionRoots() {
			if candidate.sourceType == model.SessionSourceIDE {
				if sc, err := sessionIndexScope(candidate); err == nil {
					return &sc
				}
			}
		}
	}
	return nil
}

// openSessionSummary 打开汇总库；缺少汇总库是正常情况，已存在但不可读、损坏或执行失败必须向上传播。
func openSessionSummary(rootDir string) (*sql.DB, error) {
	dbPath := filepath.Join(rootDir, "conversation_summaries.db")
	if err := checkSessionWritePath(rootDir, dbPath); err != nil {
		return nil, err
	}
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(5000)", dbPath))
}
