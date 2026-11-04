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
)

// SessionWorkspaceMoveResult separates committed metadata from runtime confirmation.
type SessionWorkspaceMoveResult struct {
	Workspace    string   `json:"workspace"`
	ProjectID    string   `json:"project_id"`
	SyncedHosts  []string `json:"synced_hosts"`
	PendingHosts []string `json:"pending_hosts"`
	Warnings     []string `json:"warnings"`
}

// MoveSessionWorkspaceWithStatus persists the shared session and checks every visible host.
// It never clears titles or restarts a host without explicit user confirmation.
func (s *StudioService) MoveSessionWorkspaceWithStatus(sessionID, newWorkspace string) (*SessionWorkspaceMoveResult, error) {
	root, ideScope, _, err := s.safeSessionMutationTarget(sessionID)
	if err != nil {
		return nil, err
	}
	workspace, err := normalizeMoveWorkspace(newWorkspace)
	if err != nil {
		return nil, err
	}
	projectID, err := s.resolveWorkspaceProject(root.rootDir, sessionID, workspace)
	if err != nil {
		return nil, err
	}
	if s.hostManager != nil && root.sourceType != model.SessionSourceCLI && projectID == "" {
		return nil, fmt.Errorf("无法确认目标目录的宿主项目 ID，请先在宿主中创建或打开目标项目；尚未迁移")
	}
	if err := s.persistSessionWorkspace(root, ideScope, sessionID, workspace, projectID); err != nil {
		return nil, err
	}
	result := &SessionWorkspaceMoveResult{Workspace: workspace, ProjectID: projectID, SyncedHosts: []string{}, PendingHosts: []string{}, Warnings: []string{}}
	status, err := s.checkSessionWorkspace(sessionID, workspace, projectID)
	if status != nil {
		result.SyncedHosts, result.PendingHosts, result.Warnings = status.SyncedHosts, status.PendingHosts, status.Warnings
	}
	if err != nil {
		result.Warnings = append(result.Warnings, "迁移已保存，但宿主同步核验失败: "+err.Error())
	}
	return result, nil
}

// CheckSessionWorkspaceSync verifies native metadata after the user reloads hosts.
func (s *StudioService) CheckSessionWorkspaceSync(sessionID, newWorkspace string) (*host.SessionWorkspaceSyncStatus, error) {
	root, _, _, err := s.safeSessionMutationTarget(sessionID)
	if err != nil {
		return nil, err
	}
	workspace, err := normalizeMoveWorkspace(newWorkspace)
	if err != nil {
		return nil, err
	}
	projectID, err := s.resolveWorkspaceProject(root.rootDir, sessionID, workspace)
	if err != nil {
		return nil, err
	}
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
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("目标工作区必须是已存在的真实目录: %s", dir)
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
		ctx, cancel := context.WithTimeout(s.operationContext(), 12*time.Second)
		defer cancel()
		projectID, err := s.hostManager.GetConnectRPCHandler().ResolveSessionWorkspaceProject(ctx, id, workspace)
		if err != nil {
			return "", fmt.Errorf("无法确认宿主目标项目，尚未迁移: %w", err)
		}
		if projectID != "" {
			return projectID, nil
		}
	}
	// 用户确认重载后宿主会暂时全部离线；只复用上次迁移从原生接口
	// 确认、且与同一目标目录绑定的项目 ID，避免重载间隙丢失项目关联。
	custom, _ := readSessionCustomMetaFromBrainDir(filepath.Join(rootDir, "brain", id))
	if custom.ProjectID != "" {
		if dir, err := normalizeWorkspaceValue(custom.Workspace); err == nil && dir == workspace {
			return custom.ProjectID, nil
		}
	}
	db, err := openSessionSummary(rootDir)
	if err != nil {
		return "", err
	}
	if db == nil {
		return "", nil
	}
	defer db.Close()
	columns, err := sessionSummaryColumns(db)
	if err != nil {
		return "", err
	}
	if !columns["project_id"] || !columns["workspace_uris"] {
		return "", nil
	}
	rows, err := db.Query("SELECT workspace_uris, project_id FROM conversation_summaries WHERE project_id IS NOT NULL AND project_id NOT IN ('', 'outside-of-project')")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	matched := ""
	for rows.Next() {
		var urisJSON, projectID string
		if err := rows.Scan(&urisJSON, &projectID); err != nil {
			return "", err
		}
		var uris []string
		if json.Unmarshal([]byte(urisJSON), &uris) != nil {
			continue
		}
		for _, uri := range uris {
			dir, err := normalizeWorkspaceValue(uri)
			if err == nil && dir == workspace {
				if matched != "" && matched != projectID {
					return "", fmt.Errorf("目标目录对应多个宿主项目，尚未迁移")
				}
				matched = projectID
			}
		}
	}
	return matched, rows.Err()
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
