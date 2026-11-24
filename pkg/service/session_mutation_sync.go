package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

var errSkipSummaryTx = errors.New("skip summary transaction")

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
		if err := s.syncHostSessionRename(r, ideSc, sessionID, newTitle); err != nil {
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

// MoveSessionWorkspace 变更会话归属的工作区，并回写宿主物理索引。
func (s *StudioService) MoveSessionWorkspace(sessionID string, newWorkspace string) error {
	_, err := s.MoveSessionWorkspaceWithStatus(sessionID, newWorkspace)
	return err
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

// checkSessionWritePath 根目录由 sessionRoots 提供；不允许其下的符号链接将写入或删除引向外部。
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

func withSessionSummaryTx(
	rootDir string,
	requiredCols []string,
	missingColErr string,
	fn func(tx *sql.Tx, columns map[string]bool) error,
) error {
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
	for _, col := range requiredCols {
		if !columns[col] {
			return errors.New(missingColErr)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx, columns); err != nil {
		if errors.Is(err, errSkipSummaryTx) {
			return nil
		}
		return err
	}
	return tx.Commit()
}

// updateSessionHostTitle 在同一事务中更新宿主标题及原生摘要，不写 Studio 标题副本。
func (s *StudioService) updateSessionHostTitle(rootDir, id, title string) error {
	return withSessionSummaryTx(rootDir, []string{"title", "conversation_id"}, "宿主会话汇总表缺少标题字段", func(tx *sql.Tx, columns map[string]bool) error {
		sets, args := []string{"title = ?"}, []any{title}
		if columns["raw_summary"] {
			var size sql.NullInt64
			var raw []byte
			err := tx.QueryRow("SELECT length(raw_summary), CASE WHEN length(raw_summary) <= ? THEN raw_summary END FROM conversation_summaries WHERE conversation_id = ?", 16<<20, id).Scan(&size, &raw)
			if errors.Is(err, sql.ErrNoRows) {
				return errSkipSummaryTx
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
		_, err := tx.Exec("UPDATE conversation_summaries SET "+strings.Join(sets, ", ")+" WHERE conversation_id = ?", args...)
		return err
	})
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
	var updatedRaw []byte
	err := withSessionSummaryTx(rootDir, []string{"workspace_uris", "conversation_id"}, "宿主会话汇总表缺少工作区字段", func(tx *sql.Tx, columns map[string]bool) error {
		workspaceURIs, _ := json.Marshal([]string{workspaceFileURI(newWorkspace)})
		sets := []string{"workspace_uris = ?"}
		args := []any{string(workspaceURIs)}
		if columns["project_id"] {
			sets = append(sets, "project_id = ?")
			args = append(args, projectID)
		}
		if columns["raw_summary"] {
			var raw []byte
			if err := tx.QueryRow("SELECT raw_summary FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&raw); errors.Is(err, sql.ErrNoRows) {
				return errSkipSummaryTx
			} else if err != nil {
				return err
			}
			if len(raw) > 0 {
				updated, err := host.RewriteSessionRawSummary(raw, newWorkspace, projectID)
				if err != nil {
					return fmt.Errorf("宿主会话摘要损坏，未覆盖: %w", err)
				}
				updatedRaw = updated
				sets = append(sets, "raw_summary = ?")
				args = append(args, updated)
			}
		}
		args = append(args, sessionID)
		_, err := tx.Exec("UPDATE conversation_summaries SET "+strings.Join(sets, ", ")+" WHERE conversation_id = ?", args...)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updatedRaw, nil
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

func (s *StudioService) syncHostSessionRename(root sessionRoot, ideScope *host.ScopedSessionIndex, sessionID string, newTitle string) error {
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
