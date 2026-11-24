package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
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
func (s *StudioService) MoveSessionWorkspaceWithStatus(sessionID, newWorkspace string) (*SessionWorkspaceMoveResult, error) {
	if !session.IsValidSessionID(sessionID) {
		return nil, fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	workspace, err := normalizeMoveWorkspace(newWorkspace)
	if err != nil {
		return nil, err
	}

	roots, err := s.sessionMutationRoots(sessionID)
	if err != nil {
		return nil, err
	}

	var projectID string
	for _, root := range roots {
		if resolved, _ := s.resolveWorkspaceProject(root.rootDir, sessionID, workspace); resolved != "" {
			projectID = resolved
			break
		}
	}

	var moveErrors []error
	updated := 0
	for _, root := range roots {
		ideScope := s.findIDEScopeForRoot(root)
		if err := s.persistSessionWorkspace(root, ideScope, sessionID, workspace, projectID); err != nil {
			moveErrors = append(moveErrors, err)
			continue
		}
		updated++
	}
	if updated == 0 && len(moveErrors) > 0 {
		return nil, errors.Join(moveErrors...)
	}

	result := &SessionWorkspaceMoveResult{
		Workspace:    workspace,
		ProjectID:    projectID,
		SyncedHosts:  []string{},
		PendingHosts: []string{},
		Warnings:     []string{},
	}
	for _, moveErr := range moveErrors {
		result.Warnings = append(result.Warnings, moveErr.Error())
	}
	if status, checkErr := s.checkSessionWorkspace(sessionID, workspace, projectID); status != nil {
		result.SyncedHosts = status.SyncedHosts
		result.PendingHosts = status.PendingHosts
		result.Warnings = append(result.Warnings, status.Warnings...)
		if checkErr != nil {
			result.Warnings = append(result.Warnings, checkErr.Error())
		}
	} else if checkErr != nil {
		result.Warnings = append(result.Warnings, checkErr.Error())
	}
	return result, nil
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
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if mkErr := os.MkdirAll(dir, 0755); mkErr != nil {
			return "", fmt.Errorf("创建目标工作区目录失败: %w", mkErr)
		}
	} else if err != nil {
		return "", fmt.Errorf("检查目标工作区失败: %w", err)
	} else if !info.IsDir() {
		return "", fmt.Errorf("目标工作区必须是目录: %s", dir)
	}
	return dir, nil
}

func workspaceFileURI(dir string) string {
	slash := filepath.ToSlash(dir)
	if runtime.GOOS == "windows" {
		if rest, ok := strings.CutPrefix(slash, "//"); ok {
			parts := strings.SplitN(rest, "/", 2)
			if len(parts) == 2 {
				return (&url.URL{Scheme: "file", Host: parts[0], Path: "/" + parts[1]}).String()
			}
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
		singleMatch, multiFallback := resolveProjectFromSummaryDB(rootDir, id, workspace)
		if singleMatch != "" {
			return singleMatch, nil
		}
		if projectID := resolveProjectFromConfigDir(rootDir, workspace); projectID != "" {
			return projectID, nil
		}
		if multiFallback != "" {
			return multiFallback, nil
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

func resolveProjectFromSummaryDB(rootDir, id, workspace string) (singleMatch, multiRootFallback string) {
	db, err := openSessionSummary(rootDir)
	if err != nil || db == nil {
		return "", ""
	}
	defer db.Close()
	columns, err := sessionSummaryColumns(db)
	if err != nil || !columns["project_id"] || !columns["workspace_uris"] {
		return "", ""
	}
	query := "SELECT conversation_id, workspace_uris, project_id FROM conversation_summaries WHERE project_id IS NOT NULL AND project_id NOT IN ('', 'outside-of-project')"
	if columns["last_modified_time"] {
		query += " ORDER BY last_modified_time DESC"
	}
	rows, err := db.Query(query)
	if err != nil {
		return "", ""
	}
	defer rows.Close()
	for rows.Next() {
		var rowID, urisJSON, projectID string
		if err := rows.Scan(&rowID, &urisJSON, &projectID); err != nil || rowID == id {
			continue
		}
		var uris []string
		if json.Unmarshal([]byte(urisJSON), &uris) != nil {
			continue
		}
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
				return projectID, ""
			}
			if multiRootFallback == "" {
				multiRootFallback = projectID
			}
		}
	}
	return "", multiRootFallback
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
