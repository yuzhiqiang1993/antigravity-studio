package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

// SessionWorkspaceMoveResult separates committed metadata from runtime confirmation.
type SessionWorkspaceMoveResult struct {
	Workspace    string   `json:"workspace"`
	ProjectID    string   `json:"project_id"`
	SyncedHosts  []string `json:"synced_hosts"`
	PendingHosts []string `json:"pending_hosts"`
	Warnings     []string `json:"warnings"`
}

// MoveSessionWorkspaceWithStatus 将会话迁移至目标工作区目录，并回写宿主物理库与索引。
// 支持无脑正常迁移：不因运行时多宿主引用而阻断，目标目录未在宿主打开时也允许正常迁移并写回底层索引。
func (s *StudioService) MoveSessionWorkspaceWithStatus(sessionID, newWorkspace string) (*SessionWorkspaceMoveResult, error) {
	if !session.IsValidSessionID(sessionID) {
		return nil, fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	workspace, err := normalizeMoveWorkspace(newWorkspace)
	if err != nil {
		return nil, err
	}

	// 1. 物理实体歧义防御：若在多个不同的物理根目录均独立存在物理文件，则报告物理歧义
	var physicalRoots []sessionRoot
	for _, r := range s.sessionRoots() {
		for _, suffix := range []string{".db", ".pb"} {
			path := filepath.Join(r.rootDir, "conversations", sessionID+suffix)
			if entry, err := os.Lstat(path); err == nil && !entry.IsDir() {
				physicalRoots = append(physicalRoots, r)
				break
			}
		}
	}
	if len(physicalRoots) > 1 {
		return nil, fmt.Errorf("会话 %s 在多个物理根目录存在，归属有歧义", sessionID)
	}

	// 2. 元数据冲突防御：检查不同物理根目录下是否存在相互冲突或不兼容的 hostClient 显式声明
	declaredSources := make(map[model.SessionSourceType]bool)
	for _, r := range s.sessionRoots() {
		metaPath := filepath.Join(r.rootDir, "brain", sessionID, "custom-meta.json")
		if raw, readErr := os.ReadFile(metaPath); readErr == nil {
			var meta map[string]json.RawMessage
			if json.Unmarshal(raw, &meta) != nil || meta == nil {
				return nil, fmt.Errorf("读取或解析会话元数据失败: %s", metaPath)
			}
			if clientRaw, ok := meta["hostClient"]; ok {
				var client string
				if json.Unmarshal(clientRaw, &client) == nil {
					if src := declaredSessionSource(client); src != "" {
						declaredSources[src] = true
						if !sessionSourceCompatible(src, r.sourceType) {
							return nil, fmt.Errorf("会话 %s 存在多个宿主引用或声明，归属有歧义", sessionID)
						}
					}
				}
			}
		}
	}
	if len(declaredSources) > 1 {
		return nil, fmt.Errorf("会话 %s 存在多个宿主引用或声明，归属有歧义", sessionID)
	}

	// 3. 定位权威物理会话根目录
	root, _, err := s.sessionMutationTarget(sessionID)
	if err != nil {
		if len(physicalRoots) == 1 {
			root = physicalRoots[0]
		} else {
			matched := s.allSessionRootsFor(sessionID)
			if len(matched) == 0 {
				return nil, fmt.Errorf("未找到会话 %s 所属的数据目录", sessionID)
			}
			root = matched[0]
		}
	}

	// 4. 匹配关联的 IDE 作用域（若存在）
	var ideScope *host.ScopedSessionIndex
	if root.sourceType == model.SessionSourceIDE {
		if sc, scErr := sessionIndexScope(root); scErr == nil {
			ideScope = &sc
		}
	} else if root.sourceType == model.SessionSourceStandaloneApp {
		for _, candidate := range s.sessionRoots() {
			if candidate.sourceType == model.SessionSourceIDE {
				if sc, scErr := sessionIndexScope(candidate); scErr == nil {
					ideScope = &sc
					break
				}
			}
		}
	}

	// 5. 解析目标工作区 ProjectID（尽力而为，没有也能无脑正常迁移）
	projectID, _ := s.resolveWorkspaceProject(root.rootDir, sessionID, workspace)

	// 6. 持久化到底层物理库与各宿主索引
	if err := s.persistSessionWorkspace(root, ideScope, sessionID, workspace, projectID); err != nil {
		return nil, err
	}

	// 7. 尽力向运行中的宿主同步状态
	result := &SessionWorkspaceMoveResult{
		Workspace:    workspace,
		ProjectID:    projectID,
		SyncedHosts:  []string{},
		PendingHosts: []string{},
		Warnings:     []string{},
	}
	if status, _ := s.checkSessionWorkspace(sessionID, workspace, projectID); status != nil {
		result.SyncedHosts = status.SyncedHosts
		result.PendingHosts = status.PendingHosts
		result.Warnings = status.Warnings
	}
	return result, nil
}

// CheckSessionWorkspaceSync verifies native metadata after the user reloads hosts.
func (s *StudioService) CheckSessionWorkspaceSync(sessionID, newWorkspace string) (*host.SessionWorkspaceSyncStatus, error) {
	if !session.IsValidSessionID(sessionID) {
		return nil, fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	workspace, err := normalizeMoveWorkspace(newWorkspace)
	if err != nil {
		return nil, err
	}
	matchedRoots := s.allSessionRootsFor(sessionID)
	rootDir := ""
	if len(matchedRoots) > 0 {
		rootDir = matchedRoots[0].rootDir
	}
	projectID, _ := s.resolveWorkspaceProject(rootDir, sessionID, workspace)
	return s.checkSessionWorkspace(sessionID, workspace, projectID)
}

func (s *StudioService) checkSessionWorkspace(id, workspace, projectID string) (*host.SessionWorkspaceSyncStatus, error) {
	if s.hostManager == nil {
		return &host.SessionWorkspaceSyncStatus{SyncedHosts: []string{}, PendingHosts: []string{}, Warnings: []string{}}, nil
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 12*time.Second)
	defer cancel()
	return s.hostManager.GetConnectRPCHandler().CheckSessionWorkspace(ctx, id, workspace, projectID)
}

func normalizeWorkspaceValue(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(value), "file:") {
		u, err := url.Parse(value)
		if err != nil || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return "", fmt.Errorf("工作区 file URI 无效")
		}
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			if runtime.GOOS != "windows" || strings.ContainsAny(u.Host, ":\\") {
				return "", fmt.Errorf("工作区必须是本地目录")
			}
			value = filepath.FromSlash("//" + u.Host + u.Path)
		} else {
			value = filepath.FromSlash(u.Path)
			if runtime.GOOS == "windows" && len(value) >= 3 && value[0] == filepath.Separator && value[2] == ':' {
				value = value[1:]
			}
		}
	}
	if !filepath.IsAbs(value) {
		return "", fmt.Errorf("工作区必须是绝对目录路径")
	}
	value = filepath.Clean(value)
	if runtime.GOOS == "windows" {
		volume := filepath.VolumeName(value)
		value = strings.ToUpper(volume) + value[len(volume):]
	}
	return value, nil
}

func normalizeMoveWorkspace(raw string) (string, error) {
	dir, err := normalizeWorkspaceValue(raw)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(dir); os.IsNotExist(err) {
		_ = os.MkdirAll(dir, 0755)
	} else if err == nil && !info.IsDir() {
		return "", fmt.Errorf("目标工作区必须是目录: %s", dir)
	}
	return dir, nil
}

func workspaceFileURI(dir string) string {
	slash := filepath.ToSlash(dir)
	if runtime.GOOS == "windows" && strings.HasPrefix(slash, "//") {
		parts := strings.SplitN(strings.TrimPrefix(slash, "//"), "/", 2)
		if len(parts) == 2 {
			return (&url.URL{Scheme: "file", Host: parts[0], Path: "/" + parts[1]}).String()
		}
	}
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{Scheme: "file", Path: slash}).String()
}

func (s *StudioService) resolveWorkspaceProject(rootDir, id, workspace string) (string, error) {
	if s.hostManager != nil {
		ctx, cancel := context.WithTimeout(s.operationContext(), 3*time.Second)
		defer cancel()
		if projectID, err := s.hostManager.GetConnectRPCHandler().ResolveSessionWorkspaceProject(ctx, id, workspace); err == nil && projectID != "" {
			return projectID, nil
		}
	}
	if rootDir != "" {
		var multiRootFallback string
		db, err := openSessionSummary(rootDir)
		if err == nil && db != nil {
			defer db.Close()
			if columns, err := sessionSummaryColumns(db); err == nil && columns["project_id"] && columns["workspace_uris"] {
				query := "SELECT conversation_id, workspace_uris, project_id FROM conversation_summaries WHERE project_id IS NOT NULL AND project_id NOT IN ('', 'outside-of-project')"
				if columns["last_modified_time"] {
					query += " ORDER BY last_modified_time DESC"
				}
				rows, err := db.Query(query)
				if err == nil {
					defer rows.Close()
					for rows.Next() {
						var rowID, urisJSON, projectID string
						if err := rows.Scan(&rowID, &urisJSON, &projectID); err == nil {
							if rowID == id {
								continue
							}
							var uris []string
							if json.Unmarshal([]byte(urisJSON), &uris) == nil {
								matched := false
								uniqueDirs := make(map[string]bool, len(uris))
								for _, uri := range uris {
									if dir, err := normalizeWorkspaceValue(uri); err == nil {
										uniqueDirs[dir] = true
										if dir == workspace {
											matched = true
										}
									}
								}
								if matched {
									if len(uniqueDirs) == 1 {
										return projectID, nil
									}
									if multiRootFallback == "" {
										multiRootFallback = projectID
									}
								}
							}
						}
					}
				}
			}
		}
		if projectID := resolveProjectFromConfigDir(rootDir, workspace); projectID != "" {
			return projectID, nil
		}
		if multiRootFallback != "" {
			return multiRootFallback, nil
		}
		custom, _ := readSessionCustomMetaFromBrainDir(filepath.Join(rootDir, "brain", id))
		if custom.ProjectID != "" {
			if dir, err := normalizeWorkspaceValue(custom.Workspace); err == nil && dir == workspace {
				return custom.ProjectID, nil
			}
		}
	}
	return "", nil
}

func resolveProjectFromConfigDir(rootDir, workspace string) string {
	for _, dir := range []string{
		filepath.Join(filepath.Dir(rootDir), "config", "projects"),
		filepath.Join(rootDir, "config", "projects"),
	} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var singleMatches []string
		var multiMatches []string
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				continue
			}
			var proj struct {
				ID               string `json:"id"`
				ProjectResources struct {
					Resources []struct {
						FolderURI string `json:"folderUri"`
						GitFolder *struct {
							FolderURI string `json:"folderUri"`
						} `json:"gitFolder"`
					} `json:"resources"`
				} `json:"projectResources"`
			}
			if json.Unmarshal(raw, &proj) != nil || strings.TrimSpace(proj.ID) == "" {
				continue
			}
			uniqueDirs := make(map[string]bool)
			for _, res := range proj.ProjectResources.Resources {
				folders := []string{res.FolderURI}
				if res.GitFolder != nil {
					folders = append(folders, res.GitFolder.FolderURI)
				}
				for _, folder := range folders {
					if folder == "" {
						continue
					}
					if normalized, err := normalizeWorkspaceValue(folder); err == nil {
						uniqueDirs[normalized] = true
					}
				}
			}
			if uniqueDirs[workspace] {
				if len(uniqueDirs) == 1 {
					singleMatches = append(singleMatches, proj.ID)
				} else {
					multiMatches = append(multiMatches, proj.ID)
				}
			}
		}
		if len(singleMatches) == 1 {
			return singleMatches[0]
		}
		if len(singleMatches) == 0 && len(multiMatches) == 1 {
			return multiMatches[0]
		}
	}
	return ""
}

func sessionSummaryColumns(db *sql.DB) (map[string]bool, error) {
	rows, err := db.Query("PRAGMA table_info(conversation_summaries)")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := make(map[string]bool)
	for rows.Next() {
		var cid, notnull, pk int
		var name, kind string
		var def any
		if err := rows.Scan(&cid, &name, &kind, &notnull, &def, &pk); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}
