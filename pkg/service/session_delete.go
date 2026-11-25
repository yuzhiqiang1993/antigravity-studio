package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/sessionrpc"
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

	structured := collectSessionReferences(s)
	candidates := collectSessionCandidates(s)
	subagentScan := scanSessionSubagentLinks(s, candidates)
	byRoot := make(map[sessionRoot][]string)
	rootsByID := make(map[string][]sessionRoot, len(cleaned))
	var mainDeletingIDs []string
	var failures []error

	for _, id := range cleaned {
		roots, err := sessionMutationRootsWithCandidates(s, id, candidates, subagentScan.children)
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

	cascadeIDs := collectCascadeDeleteSubagentIDs(mainDeletingIDs, candidates, subagentScan)
	cascadeRootsByID := make(map[string][]sessionRoot, len(cascadeIDs))
	if len(cascadeIDs) > 0 {
		allRoots := sessionRoots(s)
		for cid := range cascadeIDs {
			for _, r := range allRoots {
				if session.HasSessionPresenceInRoot(r.rootDir, cid) {
					byRoot[r] = append(byRoot[r], cid)
					cascadeRootsByID[cid] = append(cascadeRootsByID[cid], r)
				}
			}
		}
	}

	results := executeDeleteFromRoots(byRoot)
	deleted, syncFailures := dispatchDeleteHostSyncs(s, cleaned, rootsByID, cascadeRootsByID, results, structured)
	failures = append(failures, syncFailures...)
	if deleted > 0 {
		s.sessionMgr.invalidateTitles(cleaned...)
	}
	if err := errors.Join(failures...); err != nil {
		return deleted, fmt.Errorf("批量删除部分失败，本地确认成功 %d/%d 个会话: %w", deleted, len(cleaned), err)
	}
	return deleted, nil
}

func executeDeleteFromRoots(byRoot map[sessionRoot][]string) map[string]session.DeleteResult {
	results := make(map[string]session.DeleteResult)
	for root, ids := range byRoot {
		local, rootErr := session.DeleteSessionsFromRoot(root.rootDir, ids, store.WriteFileAtomically)
		for _, id := range ids {
			result := results[id]
			result.Found = result.Found || local[id].Found
			if err := errors.Join(rootErr, local[id].Err); err != nil {
				result.Err = errors.Join(result.Err, fmt.Errorf("%s: %w", root.rootDir, err))
			}
			results[id] = result
		}
	}
	return results
}

func dispatchDeleteHostSyncs(
	s *StudioService,
	cleaned []string,
	rootsByID map[string][]sessionRoot,
	cascadeRootsByID map[string][]sessionRoot,
	results map[string]session.DeleteResult,
	structured sessionReferences,
) (int, []error) {
	var failures []error
	deleted := 0
	notifyByHost := make(map[model.HostType][]string)
	notifySeen := make(map[model.HostType]map[string]bool)
	for _, id := range cleaned {
		roots, ok := rootsByID[id]
		if !ok {
			continue
		}
		result := results[id]
		if result.Err != nil {
			failures = append(failures, fmt.Errorf("会话 %s 本地删除未完成（可能已部分清理）: %w", id, result.Err))
			continue
		}
		var syncErr error
		for _, root := range roots {
			ideScope := findIDEScopeForRoot(s, root)
			targetHost := confirmedSessionDeleteHost(root, id, structured.byID[id])
			if targetHost == "" {
				if structured.byID[id][model.SessionSourceIDE] {
					targetHost = model.HostTypeIDE
				} else {
					targetHost = renameHostForSource(root.sourceType)
				}
			}
			if err := syncHostSessionDeleteIndex(root, id, ideScope); err != nil {
				syncErr = errors.Join(syncErr, err)
			}
			if targetHost != "" {
				if notifySeen[targetHost] == nil {
					notifySeen[targetHost] = make(map[string]bool)
				}
				if !notifySeen[targetHost][id] {
					notifySeen[targetHost][id] = true
					notifyByHost[targetHost] = append(notifyByHost[targetHost], id)
				}
			}
		}
		deleted++
		if syncErr != nil {
			failures = append(failures, fmt.Errorf("会话 %s 本地已删除，但宿主同步未完成: %w", id, syncErr))
		}
	}
	for cid, cRoots := range cascadeRootsByID {
		if results[cid].Err != nil {
			continue
		}
		for _, root := range cRoots {
			_ = syncHostSessionDeleteIndex(root, cid, findIDEScopeForRoot(s, root))
		}
	}
	broadcastDeleteHostNotifications(s, notifyByHost)
	return deleted, failures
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

func syncHostSessionDeleteIndex(root sessionRoot, sessionID string, ideScope *sessionrpc.ScopedSessionIndex) error {
	scope, indexErr := sessionIndexScope(root)
	if indexErr == nil {
		_, indexErr = sessionrpc.DeleteScopedSessionIndex(scope, sessionID)
	}
	if root.sourceType == model.SessionSourceCLI {
		// annotations/<id>.pbtxt 属可选残留文件，仅忽略不存在错误；符号链接等越界拒绝仍通过 indexErr 向上暴露。
		if err := session.DeleteSessionAnnotationFile(root.rootDir, sessionID); err != nil && !errors.Is(err, fs.ErrNotExist) {
			indexErr = errors.Join(indexErr, fmt.Errorf("清理会话标注文件失败: %w", err))
		}
		_, _ = sessionrpc.DeleteScopedSessionIndex(sessionrpc.ScopedSessionIndex{
			Source:  model.SessionSourceStandaloneApp,
			RootDir: root.rootDir,
		}, sessionID)
	}
	if indexErr != nil {
		indexErr = fmt.Errorf("宿主索引更新失败: %w", indexErr)
	}
	if ideScope != nil {
		if _, err := sessionrpc.DeleteScopedSessionIndex(*ideScope, sessionID); err != nil {
			indexErr = errors.Join(indexErr, fmt.Errorf("IDE 宿主索引更新失败: %w", err))
		}
	}
	return indexErr
}

// broadcastDeleteHostNotifications 尽力向运行中的宿主语言服务推送实时删除通知，
// 失败仅记录日志，不阻断也不向前端报告删除失败（与重命名/迁移工作区口径一致）。
func broadcastDeleteHostNotifications(s *StudioService, notifyByHost map[model.HostType][]string) {
	if s.hostManager == nil || len(notifyByHost) == 0 {
		return
	}
	client := sessionrpc.NewClient(s.hostManager.GetConnectRPCHandler())
	ctx, cancel := context.WithTimeout(s.operationContext(), 5*time.Second)
	defer cancel()
	for target, ids := range notifyByHost {
		if target == "" || len(ids) == 0 {
			continue
		}
		if _, err := client.BroadcastDeleteCascadesForHost(ctx, ids, target); err != nil {
			host.LogProbeError("host session delete RPC notification skipped", err)
		}
	}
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
	custom, _ := session.ReadCustomMetaFromBrainDir(filepath.Join(root.rootDir, "brain", sessionID))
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
