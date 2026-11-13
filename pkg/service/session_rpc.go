package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	_ "modernc.org/sqlite"
)

// =========================================================================
// 5. 会话管理大盘 (Sessions Roaming)
// =========================================================================

var errSessionMultipleRoots = errors.New("在多个物理根目录存在，归属有歧义")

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

// updateSessionCustomMeta 原子更新会话 brain 目录下的 custom-meta.json
func (s *StudioService) updateSessionCustomMeta(root sessionRoot, sessionID string, transform func(map[string]json.RawMessage) error) error {
	if !session.IsValidSessionID(sessionID) {
		return fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	customMetaPath := filepath.Join(root.rootDir, "brain", sessionID, "custom-meta.json")
	if err := checkSessionWritePath(root.rootDir, customMetaPath); err != nil {
		return err
	}
	if info, err := os.Lstat(customMetaPath); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("会话元数据不是普通文件: %s", customMetaPath)
	}
	dataMap := make(map[string]json.RawMessage)
	raw, err := os.ReadFile(customMetaPath)
	if os.IsNotExist(err) {
		// 旧版固定写 App 根；只在目标缺失时继承当前生效的完整 JSON，不改旧文件。
		_, raw = s.readSessionCustomMeta(sessionID, root)
	} else if err != nil {
		return fmt.Errorf("读取会话元数据: %w", err)
	}
	if len(raw) > 0 {
		if json.Unmarshal(raw, &dataMap) != nil || dataMap == nil {
			dataMap = make(map[string]json.RawMessage)
		}
	}
	if _, hasTitle := dataMap["customTitle"]; hasTitle {
		if _, hasTitleTs := dataMap["titleUpdatedAt"]; !hasTitleTs {
			if prevUpdated, ok := dataMap["updatedAt"]; ok {
				dataMap["titleUpdatedAt"] = prevUpdated
			}
		}
	}
	if err := transform(dataMap); err != nil {
		return err
	}
	dataMap["updatedAt"] = json.RawMessage(fmt.Sprintf("%d", time.Now().UnixMilli()))
	data, err := json.MarshalIndent(dataMap, "", "  ")
	if err != nil {
		return fmt.Errorf("编码会话元数据: %w", err)
	}
	if err := store.WriteFileAtomically(customMetaPath, data, true); err != nil {
		return fmt.Errorf("写入会话元数据: %w", err)
	}
	return nil
}

// 根目录由 sessionRoots 提供；不允许其下的符号链接将写入或删除引向外部。
func checkSessionWritePath(rootDir, path string) error {
	rel, err := filepath.Rel(rootDir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("会话路径超出数据目录: %s", path)
	}
	current := rootDir
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("会话写入路径不能为符号链接: %s", current)
		}
	}
	return nil
}

// Unknown declarations must not be mistaken for an absent hostClient.
const unknownSessionHostClient = "unknown-host-client"

// 删除需要完整的引用检查；其他写操作仍按物理根定位。
func (s *StudioService) checkSessionAmbiguity(ids []string, requireComplete bool) (map[string]sessionRoot, sessionReferences, error) {
	refs := s.collectSessionReferences()
	if requireComplete && refs.incomplete {
		return nil, refs, fmt.Errorf("会话宿主引用检查不完整，已拒绝删除")
	}
	for _, id := range ids {
		for _, root := range s.sessionRoots() {
			path := filepath.Join(root.rootDir, "brain", id, "custom-meta.json")
			if err := checkSessionWritePath(root.rootDir, path); err != nil {
				return nil, refs, fmt.Errorf("检查会话元数据 %s: %w", path, err)
			}
			info, err := os.Lstat(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil || !info.Mode().IsRegular() {
				return nil, refs, fmt.Errorf("检查会话元数据 %s: 不是可读取的普通文件: %v", path, err)
			}
			raw, err := os.ReadFile(path)
			var meta map[string]json.RawMessage
			if err != nil || json.Unmarshal(raw, &meta) != nil || meta == nil {
				return nil, refs, fmt.Errorf("读取或解析会话元数据失败: %s: %v", path, err)
			}
			if value, ok := meta["hostClient"]; ok {
				var client string
				if err := json.Unmarshal(value, &client); err != nil {
					return nil, refs, fmt.Errorf("解析会话宿主声明 %s: %w", path, err)
				}
				if source := declaredSessionSource(client); source != "" {
					refs.add(id, source)
				} else if strings.TrimSpace(client) != "" || strings.TrimSpace(string(value)) == "null" {
					refs.add(id, unknownSessionHostClient)
				}
			}
		}
		if len(refs.byID[id]) > 1 {
			return nil, refs, fmt.Errorf("会话 %s 存在多个宿主引用或声明，归属有歧义", id)
		}
	}
	physical := make(map[string]os.FileInfo, len(ids))
	roots := make(map[string]sessionRoot, len(ids))
	for _, root := range s.sessionRoots() {
		info, err := os.Stat(root.rootDir)
		if errors.Is(err, os.ErrNotExist) {
			if requireComplete {
				if _, linkErr := os.Lstat(root.rootDir); linkErr == nil || !errors.Is(linkErr, os.ErrNotExist) {
					return nil, refs, fmt.Errorf("检查会话物理根 %s: %w", root.rootDir, errors.Join(err, linkErr))
				}
			}
			continue
		}
		if err != nil {
			return nil, refs, fmt.Errorf("检查会话物理根 %s: %w", root.rootDir, err)
		}
		var deleted map[string]bool
		if requireComplete {
			for _, dir := range []string{"conversations", "brain"} {
				if err := checkSessionWritePath(root.rootDir, filepath.Join(root.rootDir, dir)); err != nil {
					return nil, refs, fmt.Errorf("检查会话物理目录: %w", err)
				}
			}
			marker := filepath.Join(root.rootDir, ".trash", "deleted_sessions.txt")
			if err := checkSessionWritePath(root.rootDir, marker); err != nil {
				return nil, refs, fmt.Errorf("检查会话墓碑: %w", err)
			}
			info, err := os.Lstat(marker)
			if err != nil && !os.IsNotExist(err) {
				return nil, refs, fmt.Errorf("检查会话墓碑: %w", err)
			}
			if err == nil {
				if !info.Mode().IsRegular() {
					return nil, refs, fmt.Errorf("会话墓碑不是普通文件: %s", marker)
				}
				raw, err := os.ReadFile(marker)
				if err != nil {
					return nil, refs, fmt.Errorf("读取会话墓碑: %w", err)
				}
				deleted = make(map[string]bool)
				for _, line := range strings.Split(string(raw), "\n") {
					if id := strings.TrimSpace(line); id != "" {
						deleted[id] = true
					}
				}
			}
		}
		for _, id := range ids {
			if deleted[id] {
				continue
			}
			found := false
			for _, suffix := range []string{".db", ".pb"} {
				path := filepath.Join(root.rootDir, "conversations", id+suffix)
				entry, err := os.Lstat(path)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return nil, refs, fmt.Errorf("检查会话物理文件 %s: %w", path, err)
				}
				if entry.Mode()&os.ModeSymlink != 0 {
					return nil, refs, fmt.Errorf("会话物理文件不能为符号链接: %s", path)
				}
				if !entry.IsDir() {
					if err := checkExactSessionEntry(path); err != nil {
						return nil, refs, err
					}
					found = true
				}
			}
			brain := filepath.Join(root.rootDir, "brain", id)
			entry, err := os.Lstat(brain)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, refs, fmt.Errorf("检查会话 brain %s: %w", brain, err)
			}
			if err == nil {
				if entry.Mode()&os.ModeSymlink != 0 {
					return nil, refs, fmt.Errorf("会话 brain 不能为符号链接: %s", brain)
				}
				if entry.IsDir() {
					if err := checkExactSessionEntry(brain); err != nil {
						return nil, refs, err
					}
					transcript, err := resolveTranscriptPathWithStatus(brain)
					if err != nil {
						return nil, refs, fmt.Errorf("检查会话转录 %s: %w", brain, err)
					}
					found = found || transcript != ""
				}
			}
			if !found {
				continue
			}
			if previous := physical[id]; previous != nil {
				if !os.SameFile(previous, info) {
					return nil, refs, fmt.Errorf("会话 %s %w", id, errSessionMultipleRoots)
				}
				continue
			}
			physical[id] = info
			roots[id] = root
		}
	}
	return roots, refs, nil
}

func checkExactSessionEntry(path string) error {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == filepath.Base(path) {
			return nil
		}
	}
	return fmt.Errorf("会话路径的实际名称与请求大小写不一致: %s", path)
}

func (s *StudioService) safeSessionMutationTarget(id string) (sessionRoot, *host.ScopedSessionIndex, model.HostType, error) {
	if !session.IsValidSessionID(id) {
		return sessionRoot{}, nil, "", fmt.Errorf("无效会话 ID: %q", id)
	}
	physical, refs, err := s.checkSessionAmbiguity([]string{id}, false)
	if err != nil {
		return sessionRoot{}, nil, "", err
	}
	structured := s.collectSessionReferences()
	root, _, err := s.sessionMutationTargetWithReferences(id, &structured)
	if err != nil {
		return root, nil, "", err
	}
	if target, ok := physical[id]; ok && filepath.Clean(target.rootDir) != filepath.Clean(root.rootDir) {
		return sessionRoot{}, nil, "", fmt.Errorf("会话 %s 的候选与物理根不一致", id)
	}
	sharedIDE := root.sourceType == model.SessionSourceStandaloneApp && !structured.incomplete &&
		len(structured.byID[id]) == 1 && structured.byID[id][model.SessionSourceIDE] &&
		len(refs.byID[id]) == 1 && refs.byID[id][model.SessionSourceIDE]
	for source := range refs.byID[id] {
		if source != unknownSessionHostClient && !sessionSourceCompatible(source, root.sourceType) && !(sharedIDE && source == model.SessionSourceIDE) {
			return sessionRoot{}, nil, "", fmt.Errorf("会话 %s 的宿主证据 %s 与物理根 %s 不兼容", id, source, root.sourceType)
		}
	}
	target := confirmedSessionRenameHost(id, refs, structured)
	if target == "" {
		if matched, _ := confirmedAppSummaryReference(root, id, physical, refs, structured); matched {
			target = model.HostTypeApp
		}
	}
	if sharedIDE {
		scope, err := s.sharedIDESessionScope(id)
		if err != nil {
			return sessionRoot{}, nil, "", err
		}
		return root, scope, target, nil
	}
	return root, nil, target, nil
}

// The shared App index is only a notification reference when both scans have
// no competing host evidence and a matching physical target exists.
func confirmedAppSummaryReference(root sessionRoot, id string, physical map[string]sessionRoot, refs, structured sessionReferences) (bool, error) {
	actual, ok := physical[id]
	if root.sourceType != model.SessionSourceStandaloneApp || !ok || actual.sourceType != model.SessionSourceStandaloneApp || filepath.Clean(actual.rootDir) != filepath.Clean(root.rootDir) ||
		refs.incomplete || structured.incomplete || len(refs.byID[id]) != 0 || len(structured.byID[id]) != 0 {
		return false, nil
	}
	scope, err := sessionIndexScope(root)
	if err != nil {
		return false, err
	}
	return host.HasScopedAppSessionSummary(scope, id)
}

// An incomplete or changed reference scan cannot establish a unique notification target.
func confirmedSessionRenameHost(id string, refs, structured sessionReferences) model.HostType {
	if refs.incomplete || structured.incomplete || len(refs.byID[id]) != 1 {
		return ""
	}
	for source := range structured.byID[id] {
		if !refs.byID[id][source] {
			return ""
		}
	}
	for source := range refs.byID[id] {
		return renameHostForSource(source)
	}
	return ""
}

func renameHostForSource(source string) model.HostType {
	switch source {
	case model.SessionSourceStandaloneApp:
		return model.HostTypeApp
	case model.SessionSourceIDE:
		return model.HostTypeIDE
	case model.SessionSourceVSCode:
		return model.HostTypeExtension
	case model.SessionSourceCLI:
		return model.HostTypeCLI
	default:
		return ""
	}
}

// multiRootNotificationHost 在物理证据跨根冲突时，只用结构化引用确认重命名通知目标；
// 无法确认时返回空串，只改索引不发实时通知。
func multiRootNotificationHost(id string, structured sessionReferences, source model.SessionSourceType) model.HostType {
	if structured.incomplete || len(structured.byID[id]) != 1 {
		return ""
	}
	for ref := range structured.byID[id] {
		if ref == unknownSessionHostClient || !sessionSourceCompatible(ref, source) {
			return ""
		}
		return renameHostForSource(ref)
	}
	return ""
}

// TogglePinSession 切换会话置顶状态
func (s *StudioService) TogglePinSession(sessionID string) error {
	roots, err := s.sessionMutationRoots(sessionID)
	if err != nil {
		return err
	}
	custom, _ := s.readSessionCustomMeta(sessionID, roots[0])
	nextPinned := !custom.IsPinned
	var errs []error
	updated := 0
	for _, root := range roots {
		if err := s.updateSessionCustomMeta(root, sessionID, func(meta map[string]json.RawMessage) error {
			meta["isPinned"] = json.RawMessage(fmt.Sprintf("%t", nextPinned))
			return nil
		}); err != nil {
			errs = append(errs, err)
			continue
		}
		updated++
	}
	if updated == 0 && len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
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
	switch filter.SortOrder {
	case model.SessionSortOrderInteractions:
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].IsPinned != filtered[j].IsPinned {
				return filtered[i].IsPinned
			}
			return filtered[i].StepCount > filtered[j].StepCount
		})
	case model.SessionSortOrderTitle:
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].IsPinned != filtered[j].IsPinned {
				return filtered[i].IsPinned
			}
			return filtered[i].Title < filtered[j].Title
		})
	default: // Recent
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].IsPinned != filtered[j].IsPinned {
				return filtered[i].IsPinned
			}
			return filtered[i].UpdatedAtEpochMillis > filtered[j].UpdatedAtEpochMillis
		})
	}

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
		found := false
		for _, suffix := range []string{".db", ".pb"} {
			path := filepath.Join(root.rootDir, "conversations", sessionID+suffix)
			if entry, err := os.Lstat(path); err == nil && !entry.IsDir() {
				found = true
				break
			}
		}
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
	for _, suffix := range []string{".db", ".pb"} {
		path := filepath.Join(root.rootDir, "conversations", sessionID+suffix)
		if entry, err := os.Lstat(path); err == nil && !entry.IsDir() {
			return true
		}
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

// RenameSession 重命名会话标题并更新 SQLite 数据库，同时回写宿主物理索引。
// 若会话在多个物理根目录存在，将所有存在的物理位置及其宿主索引全部更新。
func (s *StudioService) RenameSession(sessionID string, newTitle string) error {
	if !session.IsValidSessionID(sessionID) {
		return fmt.Errorf("无效会话 ID: %q", sessionID)
	}

	newTitle = strings.TrimSpace(newTitle)
	if newTitle == "" {
		return fmt.Errorf("会话标题不能为空")
	}
	matchedRoots, err := s.sessionMutationRoots(sessionID)
	if err != nil {
		return err
	}

	updatedCount := 0
	var updateErrors []error
	for _, r := range matchedRoots {
		if metaErr := s.updateSessionCustomMeta(r, sessionID, func(meta map[string]json.RawMessage) error {
			meta["customTitle"], _ = json.Marshal(newTitle)
			meta["titleUpdatedAt"] = json.RawMessage(fmt.Sprintf("%d", time.Now().UnixMilli()))
			return nil
		}); metaErr != nil {
			updateErrors = append(updateErrors, fmt.Errorf("目录 %s 元数据更新失败: %w", r.rootDir, metaErr))
			continue
		}
		if err := s.updateSessionHostTitle(r.rootDir, sessionID, newTitle); err != nil {
			updateErrors = append(updateErrors, fmt.Errorf("目录 %s 汇总库更新失败: %w", r.rootDir, err))
		}
		updatedCount++

		ideSc := s.findIDEScopeForRoot(r)
		if err := s.syncHostSessionRename(r, ideSc, "", sessionID, newTitle); err != nil {
			updateErrors = append(updateErrors, fmt.Errorf("目录 %s 宿主索引更新失败: %w", r.rootDir, err))
		}
	}

	if updatedCount > 0 {
		s.invalidateSessionTitleCache(sessionID)
		_ = s.broadcastSessionRename(sessionID, newTitle)
	}
	if len(updateErrors) > 0 && updatedCount > 0 {
		return fmt.Errorf("会话 %s 本地标题已提交（%d/%d 个目录），但部分位置更新失败: %w", sessionID, updatedCount, len(matchedRoots), errors.Join(updateErrors...))
	}
	return errors.Join(updateErrors...)
}

func (s *StudioService) broadcastSessionRename(id, title string) error {
	if s.hostManager == nil {
		return nil
	}
	expected, err := s.sessionTitleWorkspaces(id)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 5*time.Second)
	defer cancel()
	_, err = s.hostManager.GetConnectRPCHandler().RenameSharedSessionTitle(ctx, id, title, expected...)
	return err
}

func (s *StudioService) sessionTitleWorkspaces(id string) ([]host.SessionTitleWorkspace, error) {
	var result []host.SessionTitleWorkspace
	for _, root := range s.sessionRoots() {
		db, err := openSessionSummary(root.rootDir)
		if err != nil {
			return nil, err
		}
		if db == nil {
			continue
		}
		columns, err := sessionSummaryColumns(db)
		if err != nil {
			db.Close()
			return nil, err
		}
		if !columns["workspace_uris"] {
			db.Close()
			continue
		}
		projection := "workspace_uris, NULL"
		if columns["project_id"] {
			projection = "workspace_uris, project_id"
		}
		var uris, project sql.NullString
		err = db.QueryRow("SELECT "+projection+" FROM conversation_summaries WHERE conversation_id = ?", id).Scan(&uris, &project)
		db.Close()
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		state := host.SessionTitleWorkspace{ProjectID: project.String, HasProjectID: columns["project_id"]}
		if uris.Valid && strings.TrimSpace(uris.String) != "" {
			if err := json.Unmarshal([]byte(uris.String), &state.WorkspaceURIs); err != nil {
				return nil, fmt.Errorf("宿主工作区快照损坏: %w", err)
			}
		}
		for i, uri := range state.WorkspaceURIs {
			dir, err := normalizeWorkspaceValue(uri)
			if err != nil {
				return nil, err
			}
			state.WorkspaceURIs[i] = workspaceFileURI(dir)
		}
		result = append(result, state)
	}
	return result, nil
}

// updateSessionHostTitle 在同一事务中更新宿主标题及原生摘要，不写 Studio 标题副本。
func (s *StudioService) updateSessionHostTitle(rootDir, id, title string) error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := checkSessionWritePath(rootDir, filepath.Join(rootDir, "conversation_summaries.db"+suffix)); err != nil {
			return err
		}
	}
	db, err := openSessionSummary(rootDir)
	if err != nil || db == nil {
		return err
	}
	defer db.Close()
	columns, err := sessionSummaryColumns(db)
	if err != nil {
		return err
	}
	if !columns["title"] || !columns["conversation_id"] {
		return fmt.Errorf("宿主会话汇总表缺少标题字段")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	sets, args := []string{"title = ?"}, []any{title}
	if columns["raw_summary"] {
		var size sql.NullInt64
		var raw []byte
		err := tx.QueryRow("SELECT length(raw_summary), CASE WHEN length(raw_summary) <= ? THEN raw_summary END FROM conversation_summaries WHERE conversation_id = ?", 16<<20, id).Scan(&size, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if size.Valid && size.Int64 > 16<<20 {
			return fmt.Errorf("宿主会话摘要超过大小上限")
		}
		if len(raw) > 0 {
			updated, err := host.RewriteSessionRawSummaryTitle(raw, title)
			if err != nil {
				return fmt.Errorf("宿主会话摘要损坏，未覆盖: %w", err)
			}
			sets = append(sets, "raw_summary = ?")
			args = append(args, updated)
		}
	}
	args = append(args, id)
	if _, err := tx.Exec("UPDATE conversation_summaries SET "+strings.Join(sets, ", ")+" WHERE conversation_id = ?", args...); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteSession 删除会话所属物理根中的数据，并定向清理宿主索引。
func (s *StudioService) DeleteSession(sessionID string) error {
	if !session.IsValidSessionID(sessionID) {
		return fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	_, err := s.DeleteSessions([]string{sessionID})
	return err
}

// DeleteSessions 清理各会话所属的物理根目录、汇总库、墓碑及宿主索引。
// 文件、汇总库、墓碑和宿主索引不构成跨资源事务，失败时报告本地已提交数量。
func (s *StudioService) DeleteSessions(sessionIDs []string) (int, error) {
	cleaned := validSessionIDs(sessionIDs)
	if len(cleaned) == 0 {
		if len(sessionIDs) > 0 {
			return 0, fmt.Errorf("没有有效的会话 ID，未删除")
		}
		return 0, nil
	}

	structured := s.collectSessionReferences()
	candidates := s.collectSessionCandidates()
	subagents := s.sessionCandidateSubagents(candidates)
	byRoot := make(map[sessionRoot][]string)
	rootsByID := make(map[string][]sessionRoot, len(cleaned))
	var failures []error

	for _, id := range cleaned {
		roots, err := s.sessionMutationRootsWithCandidates(id, candidates, subagents)
		if err != nil || len(roots) == 0 {
			failures = append(failures, fmt.Errorf("会话 %s 无可确定的列表目标", id))
			continue
		}
		rootsByID[id] = roots
		for _, r := range roots {
			byRoot[r] = append(byRoot[r], id)
		}
	}
	if len(rootsByID) == 0 {
		return 0, errors.Join(failures...)
	}

	results := make(map[string]sessionDeleteResult, len(cleaned))
	for root, ids := range byRoot {
		local, rootErr := deleteSessionsFromRoot(root.rootDir, ids)
		for _, id := range ids {
			result := results[id]
			result.found = result.found || local[id].found
			if err := errors.Join(rootErr, local[id].err); err != nil {
				result.err = errors.Join(result.err, fmt.Errorf("%s: %w", root.rootDir, err))
			}
			results[id] = result
		}
	}

	deleted := 0
	for _, id := range cleaned {
		roots, ok := rootsByID[id]
		if !ok {
			continue
		}
		result := results[id]
		if result.err != nil {
			failures = append(failures, fmt.Errorf("会话 %s 本地删除未完成（可能已部分清理）: %w", id, result.err))
			continue
		}
		var syncErr error
		for _, root := range roots {
			ideScope := s.findIDEScopeForRoot(root)
			targetHost := confirmedSessionDeleteHost(root, id, structured.byID[id])
			if targetHost == "" {
				if structured.byID[id][model.SessionSourceIDE] {
					targetHost = model.HostTypeIDE
				} else {
					targetHost = renameHostForSource(root.sourceType)
				}
			}
			if err := s.syncHostSessionDelete(root, id, targetHost, ideScope); err != nil {
				syncErr = errors.Join(syncErr, err)
			}
		}
		deleted++
		if syncErr != nil {
			failures = append(failures, fmt.Errorf("会话 %s 本地已删除，但宿主同步未完成: %w", id, syncErr))
		}
	}
	if deleted > 0 {
		s.invalidateSessionTitleCache(cleaned...)
	}
	if err := errors.Join(failures...); err != nil {
		return deleted, fmt.Errorf("批量删除部分失败，本地确认成功 %d/%d 个会话: %w", deleted, len(cleaned), err)
	}
	return deleted, nil
}

type sessionDeleteResult struct {
	found bool
	err   error
}

// 每根只提交一次汇总库事务、一次墓碑；文件错误逐 ID 保留，不阻断其他会话。
func deleteSessionsFromRoot(rootDir string, sessionIDs []string) (map[string]sessionDeleteResult, error) {
	session.ConversationFilesMu.Lock()
	defer session.ConversationFilesMu.Unlock()

	results := make(map[string]sessionDeleteResult, len(sessionIDs))
	if _, err := os.Stat(rootDir); os.IsNotExist(err) {
		return results, nil
	} else if err != nil {
		return results, err
	}
	markerPath := filepath.Join(rootDir, ".trash", "deleted_sessions.txt")
	for _, path := range []string{
		filepath.Join(rootDir, "conversations"),
		markerPath,
	} {
		if err := checkSessionWritePath(rootDir, path); err != nil {
			return results, err
		}
	}
	if info, err := os.Lstat(markerPath); err == nil && !info.Mode().IsRegular() {
		return results, fmt.Errorf("会话墓碑不是普通文件: %s", markerPath)
	}
	var completed []string
	for _, id := range sessionIDs {
		result := results[id]
		found, err := deleteSessionFiles(rootDir, id)
		result.found, result.err = result.found || found, err
		results[id] = result
		if err == nil {
			completed = append(completed, id)
		}
	}
	if len(completed) > 0 {
		if db, err := openSessionSummary(rootDir); err == nil && db != nil {
			if tx, txErr := db.Begin(); txErr == nil {
				for _, id := range completed {
					if result, execErr := tx.Exec("DELETE FROM conversation_summaries WHERE conversation_id = ?", id); execErr == nil {
						if rows, rowsErr := result.RowsAffected(); rowsErr == nil && rows > 0 {
							result := results[id]
							result.found = true
							results[id] = result
						}
					}
				}
				_ = tx.Commit()
			}
			_ = db.Close()
		}
		if err := markSessionsDeleted(rootDir, completed); err != nil {
			for _, id := range completed {
				result := results[id]
				result.err = fmt.Errorf("写入删除墓碑: %w", err)
				results[id] = result
			}
		}
	}
	return results, nil
}

func deleteSessionFiles(rootDir, sessionID string) (bool, error) {
	if err := checkSessionWritePath(rootDir, filepath.Join(rootDir, "brain", sessionID)); err != nil {
		return false, err
	}
	found := false
	for _, suffix := range []string{".db", ".db-wal", ".db-shm", ".pb"} {
		path := filepath.Join(rootDir, "conversations", sessionID+suffix)
		err := os.Remove(path)
		// ERROR_SHARING_VIOLATION 可能在短暂读取结束后解除。
		const windowsSharingViolation syscall.Errno = 32
		for attempt := 0; runtime.GOOS == "windows" && errors.Is(err, windowsSharingViolation) && attempt < 5; attempt++ {
			time.Sleep(100 * time.Millisecond)
			err = os.Remove(path)
		}
		if err == nil {
			found = true
		} else if !os.IsNotExist(err) {
			return found, fmt.Errorf("删除会话文件: %w", err)
		}
	}
	brainDir := filepath.Join(rootDir, "brain", sessionID)
	if _, err := os.Lstat(brainDir); err == nil {
		found = true
	} else if !os.IsNotExist(err) {
		return found, err
	}
	if err := os.RemoveAll(brainDir); err != nil {
		return found, fmt.Errorf("删除会话 brain: %w", err)
	}
	_ = os.Remove(filepath.Join(rootDir, "presence", sessionID+".lock"))
	return found, nil
}

// 缺少汇总库是正常情况；已存在但不可读、损坏或执行失败必须向上传播。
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

// markSessionsDeleted 写入删除墓碑（对齐 CMP markSessionsAsDeleted），
// 防止宿主索引或 brain 目录残留导致会话在下次扫描时死灰复然。
func markSessionsDeleted(rootDir string, sessionIDs []string) error {
	markerPath := filepath.Join(rootDir, ".trash", "deleted_sessions.txt")
	raw, err := os.ReadFile(markerPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	existing := make(map[string]bool)
	for _, line := range strings.Split(string(raw), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			existing[id] = true
		}
	}

	var builder strings.Builder
	for id := range existing {
		builder.WriteString(id)
		builder.WriteString("\n")
	}
	for _, id := range sessionIDs {
		if existing[id] {
			continue
		}
		existing[id] = true
		builder.WriteString(id)
		builder.WriteString("\n")
	}
	return store.WriteFileAtomically(markerPath, []byte(builder.String()), true)
}

func validSessionIDs(sessionIDs []string) []string {
	seen := make(map[string]struct{}, len(sessionIDs))
	out := make([]string, 0, len(sessionIDs))
	for _, raw := range sessionIDs {
		id := strings.TrimSpace(raw)
		if !session.IsValidSessionID(id) {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// MoveSessionWorkspace 变更会话归属的工作区，并回写宿主物理索引。
func (s *StudioService) MoveSessionWorkspace(sessionID string, newWorkspace string) error {
	_, err := s.MoveSessionWorkspaceWithStatus(sessionID, newWorkspace)
	return err
}

func (s *StudioService) persistSessionWorkspace(root sessionRoot, ideScope *host.ScopedSessionIndex, sessionID, newWorkspace, projectID string) error {
	// 先回写宿主数据，最后发布 Studio 覆盖值，避免仅修改显示就返回成功。
	// 1. 同步底层物理会话数据库 conversations/<id>.db 中的 trajectory_metadata_blob
	// 无论 App、VS Code、IDE 还是 CLI，统一底座均依赖此权威物理文件
	if _, err := host.UpdateSessionDatabaseWorkspace(root.rootDir, sessionID, newWorkspace, projectID); err != nil {
		return fmt.Errorf("会话 %s 迁移未完成，底层会话数据库更新失败: %w", sessionID, err)
	}
	if ideScope != nil && ideScope.RootDir != "" && ideScope.RootDir != root.rootDir {
		if _, err := host.UpdateSessionDatabaseWorkspace(ideScope.RootDir, sessionID, newWorkspace, projectID); err != nil {
			return err
		}
	}

	// 2. 同步汇总库 conversation_summaries.db（含 workspace_uris、清理 outside-of-project 及改写 raw_summary blob）
	rawSummary, err := s.updateSessionSummaryWorkspace(root.rootDir, sessionID, newWorkspace, projectID)
	if err != nil {
		return fmt.Errorf("会话 %s 迁移未完成，部分数据可能已更新，汇总库更新失败: %w", sessionID, err)
	}
	if ideScope != nil && ideScope.RootDir != "" && ideScope.RootDir != root.rootDir {
		if ideRaw, err := s.updateSessionSummaryWorkspace(ideScope.RootDir, sessionID, newWorkspace, projectID); err != nil {
			return err
		} else if len(rawSummary) == 0 {
			rawSummary = ideRaw
		}
	}

	// 3. 回写各宿主物理索引（pb、state.vscdb、history.jsonl）
	if err := s.syncHostSessionWorkspace(root, ideScope, sessionID, newWorkspace, projectID); err != nil {
		return fmt.Errorf("会话 %s 迁移未完成，部分数据可能已更新，宿主索引更新失败: %w", sessionID, err)
	}
	if len(rawSummary) == 0 {
		rawSummary = host.ReadScopedAppSessionSummary(root.rootDir, sessionID)
	}
	if s.hostManager != nil && len(rawSummary) > 0 {
		ctx, cancel := context.WithTimeout(s.operationContext(), 5*time.Second)
		_ = s.hostManager.GetConnectRPCHandler().BroadcastSessionSummaryUpdate(ctx, sessionID, rawSummary)
		cancel()
	}

	return s.updateSessionCustomMeta(root, sessionID, func(meta map[string]json.RawMessage) error {
		meta["workspacePath"], _ = json.Marshal(newWorkspace)
		meta["workspaceProjectId"], _ = json.Marshal(projectID)
		return nil
	})
}

func (s *StudioService) updateSessionSummaryWorkspace(rootDir, sessionID, newWorkspace, projectID string) ([]byte, error) {
	dbPath := filepath.Join(rootDir, "conversation_summaries.db")
	if err := checkSessionWritePath(rootDir, dbPath); err != nil {
		return nil, err
	}
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	db, err := openSessionSummary(rootDir)
	if err != nil || db == nil {
		return nil, err
	}
	defer db.Close()

	columns, err := sessionSummaryColumns(db)
	if err != nil {
		return nil, err
	}
	if !columns["workspace_uris"] || !columns["conversation_id"] {
		return nil, fmt.Errorf("宿主会话汇总表缺少工作区字段")
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	workspaceURIs, _ := json.Marshal([]string{workspaceFileURI(newWorkspace)})
	sets := []string{"workspace_uris = ?"}
	args := []any{string(workspaceURIs)}
	if columns["project_id"] {
		sets = append(sets, "project_id = ?")
		args = append(args, projectID)
	}
	var updatedRaw []byte
	if columns["raw_summary"] {
		var raw []byte
		if err := tx.QueryRow("SELECT raw_summary FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&raw); errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			updated, err := host.RewriteSessionRawSummary(raw, newWorkspace, projectID)
			if err != nil {
				return nil, fmt.Errorf("宿主会话摘要损坏，未覆盖: %w", err)
			}
			updatedRaw = updated
			sets = append(sets, "raw_summary = ?")
			args = append(args, updated)
		}
	}
	args = append(args, sessionID)
	if _, err := tx.Exec("UPDATE conversation_summaries SET "+strings.Join(sets, ", ")+" WHERE conversation_id = ?", args...); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return updatedRaw, nil
}

func sessionSourceTypeFromDB(source string) model.SessionSourceType {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(source))), "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "standalone_app", "standalone", "app", "antigravity", "antigravity_2.0", "antigravity2.0", "antigravity_2", "antigravity2", "antigravity_2_0", "antigravity_app", "antigravityapp", "agyhub", "agy_hub", "hub", "":
		return model.SessionSourceStandaloneApp
	case "cli", "antigravity_cli", "antigravitycli", "agy", "terminal", "cortex_trajectory_source_cli":
		return model.SessionSourceCLI
	case "vscode", "vs_code", "visual_studio_code", "visual_studio", "visualstudio", "extension", "vscode_extension", "cursor", "windsurf", "vscodium", "codium", "code":
		return model.SessionSourceVSCode
	case "android_studio", "androidstudio", "as":
		return model.SessionSourceAndroidStudio
	case "intellij", "idea", "intellij_idea", "intellijidea":
		return model.SessionSourceIntelliJ
	case "xcode", "xcode_app", "xcodeapp":
		return model.SessionSourceXcode
	case "zed", "zed_editor", "zededitor":
		return model.SessionSourceZed
	case "jetbrains", "jet_brains", "webstorm", "pycharm", "clion", "goland", "rider", "rubymine", "appcode", "fleet", "rustrover", "rust_rover", "datagrip", "data_grip", "phpstorm", "php_storm", "aqua":
		return model.SessionSourceJetBrains
	case "ide", "antigravity_ide", "antigravityide", "cockpit", "cockpit_plugin", "plugin", "cortex_trajectory_source_ide":
		return model.SessionSourceIDE
	default:
		return model.SessionSourceIDE
	}
}

func sessionIndexScope(root sessionRoot) (host.ScopedSessionIndex, error) {
	rootDir, err := filepath.Abs(root.rootDir)
	if err != nil {
		return host.ScopedSessionIndex{}, err
	}
	scope := host.ScopedSessionIndex{Source: root.sourceType, RootDir: filepath.Clean(rootDir)}
	if root.sourceType == model.SessionSourceIDE {
		scope.IDEStateDB, err = host.ResolveStateDbPath(model.HostTypeIDE)
	}
	return scope, err
}

func (s *StudioService) syncHostSessionRename(root sessionRoot, ideScope *host.ScopedSessionIndex, _ model.HostType, sessionID string, newTitle string) error {
	scope, err := sessionIndexScope(root)
	if err != nil {
		return err
	}
	_, indexErr := host.RenameScopedSessionIndex(scope, sessionID, newTitle)
	if root.sourceType == model.SessionSourceCLI {
		_, err := host.RenameScopedSessionIndex(host.ScopedSessionIndex{
			Source:  model.SessionSourceStandaloneApp,
			RootDir: root.rootDir,
		}, sessionID, newTitle)
		indexErr = errors.Join(indexErr, err)
	}
	if ideScope != nil {
		_, err := host.RenameScopedSessionIndex(*ideScope, sessionID, newTitle)
		indexErr = errors.Join(indexErr, err)
	}
	if indexErr != nil {
		return indexErr
	}
	for _, kind := range []model.HostType{model.HostTypeIDE, model.HostTypeVSCode} {
		path, err := host.ResolveStateDbPath(kind)
		if err != nil {
			return err
		}
		if ideScope != nil && path == ideScope.IDEStateDB {
			continue
		}
		if _, err := host.SyncHostStateDBTitle(path, sessionID, newTitle); err != nil {
			return err
		}
	}
	// 原生标题广播由 RenameSession 统一等待所有可见宿主确认，不按来源单播。
	return nil
}

func (s *StudioService) syncHostSessionDelete(root sessionRoot, sessionID string, target model.HostType, ideScope *host.ScopedSessionIndex) error {
	scope, indexErr := sessionIndexScope(root)
	if indexErr == nil {
		_, indexErr = host.DeleteScopedSessionIndex(scope, sessionID)
	}
	if root.sourceType == model.SessionSourceCLI {
		_ = os.Remove(filepath.Join(root.rootDir, "annotations", sessionID+".pbtxt"))
		_, _ = host.DeleteScopedSessionIndex(host.ScopedSessionIndex{
			Source:  model.SessionSourceStandaloneApp,
			RootDir: root.rootDir,
		}, sessionID)
	}
	if indexErr != nil {
		indexErr = fmt.Errorf("宿主索引更新失败: %w", indexErr)
	}
	if ideScope != nil {
		if _, err := host.DeleteScopedSessionIndex(*ideScope, sessionID); err != nil {
			indexErr = errors.Join(indexErr, fmt.Errorf("IDE 宿主索引更新失败: %w", err))
		}
	}
	if s.hostManager == nil || target == "" {
		return indexErr
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 5*time.Second)
	defer cancel()
	if delivered, err := s.hostManager.GetConnectRPCHandler().BroadcastDeleteCascadeForHost(ctx, sessionID, target); err != nil {
		return errors.Join(indexErr, fmt.Errorf("实时删除通知尽力发送未完成，%d 个端点确认成功: %w", delivered, err))
	}
	return indexErr
}

func (s *StudioService) sharedIDESessionScope(id string) (*host.ScopedSessionIndex, error) {
	var result *host.ScopedSessionIndex
	for _, root := range s.sessionRoots() {
		if root.sourceType != model.SessionSourceIDE {
			continue
		}
		if result != nil {
			return nil, fmt.Errorf("会话 %s 存在多个 IDE 索引目录，归属有歧义", id)
		}
		scope, err := sessionIndexScope(root)
		if err != nil {
			return nil, fmt.Errorf("解析 IDE 会话索引: %w", err)
		}
		result = &scope
	}
	if result == nil {
		return nil, fmt.Errorf("会话 %s 缺少 IDE 索引目录", id)
	}
	return result, nil
}

// A reference or explicit metadata is evidence; the shared App root alone is not.
func confirmedSessionDeleteHost(root sessionRoot, sessionID string, references map[string]bool) model.HostType {
	var source model.SessionSourceType
	for _, candidate := range []model.SessionSourceType{model.SessionSourceStandaloneApp, model.SessionSourceIDE, model.SessionSourceVSCode, model.SessionSourceCLI} {
		if references[candidate] {
			if source != "" {
				return ""
			}
			source = candidate
		}
	}
	custom, _ := readSessionCustomMetaFromBrainDir(filepath.Join(root.rootDir, "brain", sessionID))
	declared := declaredSessionSource(custom.HostClient)
	if strings.TrimSpace(custom.HostClient) != "" && declared == "" {
		return ""
	}
	if source != "" && declared != "" && source != declared {
		return ""
	}
	if source == "" {
		source = declared
	}
	if !sessionSourceCompatible(source, root.sourceType) {
		return ""
	}
	switch source {
	case model.SessionSourceStandaloneApp:
		return model.HostTypeApp
	case model.SessionSourceIDE:
		return model.HostTypeIDE
	case model.SessionSourceVSCode:
		return model.HostTypeExtension
	case model.SessionSourceCLI:
		return model.HostTypeCLI
	}
	return ""
}

func (s *StudioService) syncHostSessionWorkspace(root sessionRoot, ideScope *host.ScopedSessionIndex, sessionID string, newWorkspace string, projectID ...string) error {
	scope, err := sessionIndexScope(root)
	if err != nil {
		return err
	}
	_, indexErr := host.MoveScopedSessionIndexWorkspace(scope, sessionID, newWorkspace, projectID...)
	if ideScope != nil {
		_, err := host.MoveScopedSessionIndexWorkspace(*ideScope, sessionID, newWorkspace, projectID...)
		indexErr = errors.Join(indexErr, err)
	}

	// 统一底座宿主覆盖：同步 IDE 与 VS Code 的 state.vscdb 索引（若存在且包含该会话）
	for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeVSCode} {
		if statePath, err := host.ResolveStateDbPath(hostType); err == nil && statePath != "" {
			if ideScope != nil && ideScope.IDEStateDB == statePath {
				continue
			}
			_, err := host.SyncHostStateDBWorkspace(statePath, sessionID, newWorkspace, projectID...)
			indexErr = errors.Join(indexErr, err)
		}
	}

	return indexErr
}

// sessionPhysicalSize 统计会话物理占用，口径对齐 CMP SessionDataSource：
// conversation db + wal + pb + 当前 transcript 文件，不递归 brain 目录。
func sessionPhysicalSize(runtimeDir, sessionID string) int64 {
	if strings.TrimSpace(sessionID) == "" || filepath.Base(sessionID) != sessionID {
		return 0
	}
	conversationsDir := filepath.Join(runtimeDir, "conversations")
	var total int64
	paths := []string{
		filepath.Join(conversationsDir, sessionID+".db"),
		filepath.Join(conversationsDir, sessionID+".db-wal"),
		filepath.Join(conversationsDir, sessionID+".pb"),
		filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript.jsonl"),
	}
	// CMP 优先读 transcript.jsonl，仅在其缺失或为空时回退 transcript_full.jsonl。
	transcript := paths[len(paths)-1]
	if info, err := os.Stat(transcript); err != nil || info.Size() == 0 {
		paths[len(paths)-1] = filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript_full.jsonl")
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total
}
