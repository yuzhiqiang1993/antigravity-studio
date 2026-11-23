package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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
	subagentScan := s.scanSessionSubagentLinks(candidates)
	subagents := subagentScan.children
	byRoot := make(map[sessionRoot][]string)
	rootsByID := make(map[string][]sessionRoot, len(cleaned))
	var mainDeletingIDs []string
	var failures []error

	for _, id := range cleaned {
		roots, err := s.sessionMutationRootsWithCandidates(id, candidates, subagents)
		if err != nil || len(roots) == 0 {
			failures = append(failures, fmt.Errorf("会话 %s 无可确定的列表目标", id))
			continue
		}
		rootsByID[id] = roots
		mainDeletingIDs = append(mainDeletingIDs, id)
		for _, r := range roots {
			byRoot[r] = append(byRoot[r], id)
		}
	}
	if len(rootsByID) == 0 {
		return 0, errors.Join(failures...)
	}

	cascadeIDs := s.collectCascadeDeleteSubagentIDs(mainDeletingIDs, candidates, subagentScan)
	cascadeRootsByID := make(map[string][]sessionRoot, len(cascadeIDs))
	if len(cascadeIDs) > 0 {
		allRoots := s.sessionRoots()
		for cid := range cascadeIDs {
			for _, r := range allRoots {
				if hasSessionPresenceInRoot(r.rootDir, cid) {
					byRoot[r] = append(byRoot[r], cid)
					cascadeRootsByID[cid] = append(cascadeRootsByID[cid], r)
				}
			}
		}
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
	for cid, cRoots := range cascadeRootsByID {
		if results[cid].err != nil {
			continue
		}
		for _, root := range cRoots {
			_ = s.syncHostSessionDelete(root, cid, "", s.findIDEScopeForRoot(root))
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
		path := conversationStoreFilePath(rootDir, sessionID, suffix)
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

// markSessionsDeleted 写入删除墓碑，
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
	return renameHostForSource(source)
}
