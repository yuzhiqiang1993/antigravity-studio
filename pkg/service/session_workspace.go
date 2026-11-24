package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/sessionrpc"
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

	roots, err := sessionMutationRoots(s, sessionID)
	if err != nil {
		return nil, err
	}

	var projectID string
	for _, root := range roots {
		if resolved, _ := resolveWorkspaceProject(s, root.rootDir, sessionID, workspace); resolved != "" {
			projectID = resolved
			break
		}
	}

	var moveErrors []error
	updated := 0
	for _, root := range roots {
		ideScope := findIDEScopeForRoot(s, root)
		if err := persistSessionWorkspace(s, root, ideScope, sessionID, workspace, projectID); err != nil {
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
	if status, checkErr := checkSessionWorkspace(s, sessionID, workspace, projectID); status != nil {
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

func checkSessionWorkspace(s *StudioService, id, workspace, projectID string) (*sessionrpc.SessionWorkspaceSyncStatus, error) {
	if s.hostManager == nil {
		return &sessionrpc.SessionWorkspaceSyncStatus{SyncedHosts: []string{}, PendingHosts: []string{}, Warnings: []string{}}, nil
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 12*time.Second)
	defer cancel()
	return sessionrpc.NewClient(s.hostManager.GetConnectRPCHandler()).CheckSessionWorkspace(ctx, id, workspace, projectID)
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

func resolveWorkspaceProject(s *StudioService, rootDir, id, workspace string) (string, error) {
	if s.hostManager != nil {
		ctx, cancel := context.WithTimeout(s.operationContext(), 3*time.Second)
		defer cancel()
		if projectID, err := sessionrpc.NewClient(s.hostManager.GetConnectRPCHandler()).ResolveSessionWorkspaceProject(ctx, id, workspace); err == nil && projectID != "" {
			return projectID, nil
		}
	}
	if rootDir != "" {
		singleMatch, multiFallback := session.ResolveProjectFromSummaryDB(rootDir, id, workspace, normalizeWorkspaceValue)
		if singleMatch != "" {
			return singleMatch, nil
		}
		if projectID := session.ResolveProjectFromConfigDir(rootDir, workspace, normalizeWorkspaceValue); projectID != "" {
			return projectID, nil
		}
		if multiFallback != "" {
			return multiFallback, nil
		}
		custom, _ := session.ReadCustomMetaFromBrainDir(filepath.Join(rootDir, "brain", id))
		if custom.ProjectID != "" {
			if dir, err := normalizeWorkspaceValue(custom.Workspace); err == nil && dir == workspace {
				return custom.ProjectID, nil
			}
		}
	}
	return "", nil
}
