package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// TogglePinSession 切换会话置顶状态
func (s *StudioService) TogglePinSession(sessionID string) error {
	roots, err := sessionMutationRoots(s, sessionID)
	if err != nil {
		return err
	}
	custom, _ := readSessionCustomMeta(s, sessionID, roots[0])
	nextPinned := !custom.IsPinned
	var errs []error
	updated := 0
	for _, root := range roots {
		if err := updateSessionCustomMeta(s, root, sessionID, func(meta map[string]json.RawMessage) error {
			meta["isPinned"] = json.RawMessage(fmt.Sprintf("%t", nextPinned))
			return nil
		}); err != nil {
			errs = append(errs, err)
			continue
		}
		updated++
	}
	if len(errs) > 0 && updated > 0 {
		return fmt.Errorf("会话 %s 置顶状态已部分更新（%d/%d 个目录），但部分位置更新失败: %w", sessionID, updated, len(roots), errors.Join(errs...))
	}
	return errors.Join(errs...)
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
	matchedRoots, err := sessionMutationRoots(s, sessionID)
	if err != nil {
		return err
	}

	updatedCount := 0
	var updateErrors []error
	for _, r := range matchedRoots {
		if metaErr := updateSessionCustomMeta(s, r, sessionID, func(meta map[string]json.RawMessage) error {
			meta["customTitle"], _ = json.Marshal(newTitle)
			meta["titleUpdatedAt"] = json.RawMessage(fmt.Sprintf("%d", time.Now().UnixMilli()))
			return nil
		}); metaErr != nil {
			updateErrors = append(updateErrors, fmt.Errorf("目录 %s 元数据更新失败: %w", r.rootDir, metaErr))
			continue
		}
		if err := session.UpdateSummaryTitle(r.rootDir, sessionID, newTitle, statedb.RewriteSessionRawSummaryTitle); err != nil {
			updateErrors = append(updateErrors, fmt.Errorf("目录 %s 汇总库更新失败: %w", r.rootDir, err))
		}
		updatedCount++

		ideSc := findIDEScopeForRoot(s, r)
		if err := syncHostSessionRename(r, ideSc, sessionID, newTitle); err != nil {
			updateErrors = append(updateErrors, fmt.Errorf("目录 %s 宿主索引更新失败: %w", r.rootDir, err))
		}
	}

	if updatedCount > 0 {
		s.sessionMgr.InvalidateTitles(sessionID)
		_ = broadcastSessionRename(s, sessionID, newTitle)
	}
	if len(updateErrors) > 0 && updatedCount > 0 {
		return fmt.Errorf("会话 %s 本地标题已提交（%d/%d 个目录），但部分位置更新失败: %w", sessionID, updatedCount, len(matchedRoots), errors.Join(updateErrors...))
	}
	return errors.Join(updateErrors...)
}

// MoveSessionWorkspace 变更会话归属的工作区，并回写宿主物理索引。
func (s *StudioService) MoveSessionWorkspace(sessionID string, newWorkspace string) error {
	_, err := s.MoveSessionWorkspaceWithStatus(sessionID, newWorkspace)
	return err
}

const sessionMutationTimeout = 5 * time.Second

func updateSessionCustomMeta(s *StudioService, root sessionRoot, sessionID string, transform func(map[string]json.RawMessage) error) error {
	return session.UpdateCustomMeta(
		session.Root{SourceType: root.sourceType, RootDir: root.rootDir},
		toSessionPkgRoots(sessionRoots(s)),
		sessionID,
		transform,
		store.WriteFileAtomically,
	)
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

func broadcastSessionRename(s *StudioService, id, title string) error {
	if s.hostManager == nil {
		return nil
	}
	rawExpected, err := session.QuerySummaryTitleWorkspaces(
		toSessionPkgRoots(sessionRoots(s)),
		id,
		normalizeWorkspaceValue,
		session.WorkspaceFileURI,
	)
	if err != nil {
		return nil
	}
	expected := make([]sessionrpc.SessionTitleWorkspace, len(rawExpected))
	for i, w := range rawExpected {
		expected[i] = sessionrpc.SessionTitleWorkspace{
			WorkspaceURIs: w.WorkspaceURIs,
			ProjectID:     w.ProjectID,
			HasProjectID:  w.HasProjectID,
		}
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), sessionMutationTimeout)
	defer cancel()
	_, err = sessionrpc.NewClient(s.hostManager.GetConnectRPCHandler()).RenameSharedSessionTitle(ctx, id, title, expected...)
	return err
}

func persistSessionWorkspace(s *StudioService, root sessionRoot, ideScope *sessionrpc.ScopedSessionIndex, sessionID, newWorkspace, projectID string) error {
	if _, err := sessionrpc.UpdateSessionDatabaseWorkspace(s.sessionMgr.Reader(), root.rootDir, sessionID, newWorkspace, projectID); err != nil {
		return fmt.Errorf("会话 %s 迁移未完成，底层会话数据库更新失败: %w", sessionID, err)
	}
	if ideScope != nil && ideScope.RootDir != "" && ideScope.RootDir != root.rootDir {
		if _, err := sessionrpc.UpdateSessionDatabaseWorkspace(s.sessionMgr.Reader(), ideScope.RootDir, sessionID, newWorkspace, projectID); err != nil {
			return err
		}
	}

	workspaceURIsJSON, _ := json.Marshal([]string{session.WorkspaceFileURI(newWorkspace)})
	rewriteRaw := func(raw []byte) ([]byte, error) {
		return sessionrpc.RewriteSessionRawSummary(raw, newWorkspace, projectID)
	}
	rawSummary, err := session.UpdateSummaryWorkspace(root.rootDir, sessionID, string(workspaceURIsJSON), projectID, rewriteRaw)
	if err != nil {
		return fmt.Errorf("会话 %s 迁移未完成，部分数据可能已更新，汇总库更新失败: %w", sessionID, err)
	}
	if ideScope != nil && ideScope.RootDir != "" && ideScope.RootDir != root.rootDir {
		if ideRaw, err := session.UpdateSummaryWorkspace(ideScope.RootDir, sessionID, string(workspaceURIsJSON), projectID, rewriteRaw); err != nil {
			return err
		} else if len(rawSummary) == 0 {
			rawSummary = ideRaw
		}
	}

	if err := syncHostSessionWorkspace(root, ideScope, sessionID, newWorkspace, projectID); err != nil {
		return fmt.Errorf("会话 %s 迁移未完成，部分数据可能已更新，宿主索引更新失败: %w", sessionID, err)
	}
	if len(rawSummary) == 0 {
		rawSummary = sessionrpc.ReadScopedAppSessionSummary(root.rootDir, sessionID)
	}
	if s.hostManager != nil && len(rawSummary) > 0 {
		ctx, cancel := context.WithTimeout(s.operationContext(), sessionMutationTimeout)
		_ = sessionrpc.NewClient(s.hostManager.GetConnectRPCHandler()).BroadcastSessionSummaryUpdate(ctx, sessionID, rawSummary)
		cancel()
	}

	return updateSessionCustomMeta(s, root, sessionID, func(meta map[string]json.RawMessage) error {
		meta["workspacePath"], _ = json.Marshal(newWorkspace)
		meta["workspaceProjectId"], _ = json.Marshal(projectID)
		return nil
	})
}

func sessionIndexScope(root sessionRoot) (sessionrpc.ScopedSessionIndex, error) {
	rootDir, err := filepath.Abs(root.rootDir)
	if err != nil {
		return sessionrpc.ScopedSessionIndex{}, err
	}
	scope := sessionrpc.ScopedSessionIndex{Source: root.sourceType, RootDir: filepath.Clean(rootDir)}
	if root.sourceType == model.SessionSourceIDE {
		scope.IDEStateDB, err = statedb.ResolveStateDbPath(model.HostTypeIDE)
	}
	return scope, err
}

func syncHostSessionRename(root sessionRoot, ideScope *sessionrpc.ScopedSessionIndex, sessionID string, newTitle string) error {
	scope, err := sessionIndexScope(root)
	if err != nil {
		return err
	}
	_, indexErr := sessionrpc.RenameScopedSessionIndex(scope, sessionID, newTitle)
	if root.sourceType == model.SessionSourceCLI {
		_, err := sessionrpc.RenameScopedSessionIndex(sessionrpc.ScopedSessionIndex{
			Source:  model.SessionSourceStandaloneApp,
			RootDir: root.rootDir,
		}, sessionID, newTitle)
		indexErr = errors.Join(indexErr, err)
	}
	if ideScope != nil {
		_, err := sessionrpc.RenameScopedSessionIndex(*ideScope, sessionID, newTitle)
		indexErr = errors.Join(indexErr, err)
	}
	if indexErr != nil {
		return indexErr
	}
	for _, kind := range []model.HostType{model.HostTypeIDE, model.HostTypeVSCode} {
		path, err := statedb.ResolveStateDbPath(kind)
		if err != nil {
			return err
		}
		if ideScope != nil && path == ideScope.IDEStateDB {
			continue
		}
		if _, err := sessionrpc.SyncHostStateDBTitle(path, sessionID, newTitle); err != nil {
			return err
		}
	}
	return nil
}

func syncHostSessionWorkspace(root sessionRoot, ideScope *sessionrpc.ScopedSessionIndex, sessionID string, newWorkspace string, projectID ...string) error {
	scope, err := sessionIndexScope(root)
	if err != nil {
		return err
	}
	_, indexErr := sessionrpc.MoveScopedSessionIndexWorkspace(scope, sessionID, newWorkspace, projectID...)
	if ideScope != nil {
		_, err := sessionrpc.MoveScopedSessionIndexWorkspace(*ideScope, sessionID, newWorkspace, projectID...)
		indexErr = errors.Join(indexErr, err)
	}

	for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeVSCode} {
		if statePath, err := statedb.ResolveStateDbPath(hostType); err == nil && statePath != "" {
			if ideScope != nil && ideScope.IDEStateDB == statePath {
				continue
			}
			_, err := sessionrpc.SyncHostStateDBWorkspace(statePath, sessionID, newWorkspace, projectID...)
			indexErr = errors.Join(indexErr, err)
		}
	}

	return indexErr
}
