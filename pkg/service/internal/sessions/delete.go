package sessions

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// DeleteSession 删除会话所属物理根中的数据，并定向清理宿主索引。
func (s *Service) DeleteSession(sessionID string) error {
	if !session.IsValidSessionID(sessionID) {
		return fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	_, err := s.deleteSessions([]string{sessionID}, false)
	return err
}

type sessionDeleteRootPlan struct {
	root       session.Root
	ideScope   *sessionrpc.ScopedSessionIndex
	targetHost model.HostType
}

const deleteProgressThrottle = 60 * time.Millisecond

type deleteProgressReporter struct {
	emit          func(model.SessionDeleteProgress)
	total         int
	batch         bool
	lastPhase     string
	lastCompleted int
	lastEmitted   time.Time
}

func newDeleteProgressReporter(emit func(model.SessionDeleteProgress), total int, batch bool) *deleteProgressReporter {
	return &deleteProgressReporter{emit: emit, total: total, batch: batch, lastCompleted: -1}
}

func (r *deleteProgressReporter) report(phase string, completed int, force bool) {
	if r == nil || r.emit == nil {
		return
	}
	if completed < 0 {
		completed = 0
	}
	if r.total > 0 && completed > r.total {
		completed = r.total
	}
	now := time.Now()
	if !force && phase == r.lastPhase && (completed == r.lastCompleted || now.Sub(r.lastEmitted) < deleteProgressThrottle) {
		return
	}
	r.lastPhase = phase
	r.lastCompleted = completed
	r.lastEmitted = now
	r.emit(model.SessionDeleteProgress{
		Phase:     phase,
		Completed: completed,
		Total:     r.total,
		Batch:     r.batch,
	})
}

func (r *deleteProgressReporter) finish() {
	r.report(model.SessionDeletePhaseDone, r.total, true)
}

// DeleteSessions 清理各会话所属的物理根目录、汇总库、墓碑及宿主索引。
// 文件、汇总库、墓碑和宿主索引不构成跨资源事务，失败时报告本地已提交数量。
func (s *Service) DeleteSessions(sessionIDs []string) (int, error) {
	return s.deleteSessions(sessionIDs, true)
}

func (s *Service) deleteSessions(sessionIDs []string, batch bool) (int, error) {
	cleaned, wanted := validSessionIDs(sessionIDs)
	if len(cleaned) == 0 {
		if len(sessionIDs) > 0 {
			return 0, fmt.Errorf("没有有效的会话 ID，未删除")
		}
		return 0, nil
	}

	progress := newDeleteProgressReporter(s.OnDeleteProgress, len(cleaned), batch)
	progress.report(model.SessionDeletePhasePreparing, 0, true)
	defer progress.finish()

	structured := collectSessionReferences(s)
	evidence := deleteEvidence{refs: structured, reader: s.State.Reader(), wanted: wanted}
	candidates := collectSessionCandidates(s)
	subagentScan := scanSessionSubagentLinks(s, candidates)
	lookup := &sessionMutationLookup{
		candidates: candidates,
		subagents:  subagentScan.children,
		refs:       &structured,
	}
	byRoot, plansByID, mainDeletingIDs, failures := buildDeletePlans(s, cleaned, lookup, &evidence)
	if len(plansByID) == 0 {
		return 0, errors.Join(failures...)
	}

	cascadeRootsByID := collectCascadeDeleteRoots(s, mainDeletingIDs, candidates, subagentScan, byRoot)
	progress.report(model.SessionDeletePhaseDeletingFiles, 0, true)
	results := executeDeleteFromRoots(s.State.Reader(), byRoot, plansByID, progress)
	deleted, syncFailures := dispatchDeleteHostSyncs(s, cleaned, plansByID, cascadeRootsByID, results, progress)
	failures = append(failures, syncFailures...)
	if deleted > 0 {
		s.State.InvalidateTitles(cleaned...)
	}
	if err := errors.Join(failures...); err != nil {
		return deleted, fmt.Errorf("批量删除部分失败，本地确认成功 %d/%d 个会话: %w", deleted, len(cleaned), err)
	}
	return deleted, nil
}

func buildDeletePlans(
	s *Service,
	cleaned []string,
	lookup *sessionMutationLookup,
	evidence *deleteEvidence,
) (map[session.Root][]string, map[string][]sessionDeleteRootPlan, []string, []error) {
	byRoot := make(map[session.Root][]string)
	plansByID := make(map[string][]sessionDeleteRootPlan, len(cleaned))
	var mainDeletingIDs []string
	var failures []error

	// 在物理删除发生前先固定每个会话的物理根与宿主通知目标，避免 custom-meta.json 被删后归属回退错投。
	for _, id := range cleaned {
		roots, err := sessionMutationRootsWithLookup(s, id, lookup)
		if err != nil || len(roots) == 0 {
			failures = append(failures, fmt.Errorf("会话 %s 无可确定的列表目标", id))
			continue
		}
		plans := make([]sessionDeleteRootPlan, 0, len(roots))
		for _, r := range roots {
			byRoot[r] = append(byRoot[r], id)
			plans = append(plans, sessionDeleteRootPlan{
				root:       r,
				ideScope:   findIDEScopeForRoot(s, r),
				targetHost: evidence.targetHost(r, id),
			})
		}
		plansByID[id] = plans
		mainDeletingIDs = append(mainDeletingIDs, id)
	}
	return byRoot, plansByID, mainDeletingIDs, failures
}

func collectCascadeDeleteRoots(
	s *Service,
	mainDeletingIDs []string,
	candidates []sessionCandidate,
	subagentScan sessionSubagentLinkScan,
	byRoot map[session.Root][]string,
) map[string][]session.Root {
	cascadeIDs := collectCascadeDeleteSubagentIDs(mainDeletingIDs, candidates, subagentScan)
	cascadeRootsByID := make(map[string][]session.Root, len(cascadeIDs))
	if len(cascadeIDs) == 0 {
		return cascadeRootsByID
	}
	allRoots := s.roots()
	for cid := range cascadeIDs {
		for _, r := range allRoots {
			if session.HasSessionPresenceInRoot(r.RootDir, cid) {
				byRoot[r] = append(byRoot[r], cid)
				cascadeRootsByID[cid] = append(cascadeRootsByID[cid], r)
			}
		}
	}
	return cascadeRootsByID
}

type deleteEvidence struct {
	refs   sessionReferences
	reader *session.Reader
	wanted map[string]struct{}
	// 同一批内每个根目录最多按需读取一次，不跨删除操作缓存归属证据。
	summaryIDs map[string]map[string]bool
}

func (e *deleteEvidence) hasSummary(root, id string) bool {
	if e.summaryIDs == nil {
		e.summaryIDs = make(map[string]map[string]bool)
	}
	ids, ok := e.summaryIDs[root]
	if !ok {
		ids = sessionrpc.AppSummaryIDs(e.reader, root, e.wanted)
		e.summaryIDs[root] = ids
	}
	return ids[id]
}

// targetHost 仅在存在唯一且无冲突的宿主归属证据时返回跨进程通知目标；
// 证据冲突（如 VS Code 引用 + App 元数据声明）或共享根目录缺少独立证据时返回空，避免向猜测宿主发送 DeleteCascadeTrajectory。
func (e *deleteEvidence) targetHost(root session.Root, sessionID string) model.HostType {
	// 共享根可能还属于未扫描到的宿主；此时仅清理本地数据，不投递跨进程删除。
	if root.SourceType == model.SessionSourceStandaloneApp && e.refs.incomplete {
		return ""
	}
	references := e.refs.byID[sessionID]
	var refSource model.SessionSourceType
	for _, candidate := range []model.SessionSourceType{model.SessionSourceStandaloneApp, model.SessionSourceIDE, model.SessionSourceVSCode, model.SessionSourceCLI} {
		if references[candidate] {
			if refSource != "" {
				return ""
			}
			refSource = candidate
		}
	}
	custom, _ := session.ReadCustomMetaFromBrainDir(filepath.Join(root.RootDir, "brain", sessionID))
	declared := declaredSessionSource(custom.HostClient)
	if strings.TrimSpace(custom.HostClient) != "" && declared == "" {
		return ""
	}
	if refSource != "" && declared != "" && refSource != declared {
		return ""
	}
	source := refSource
	if source == "" {
		source = declared
	}
	if source != "" {
		if sessionSourceCompatible(source, root.SourceType) {
			return renameHostForSource(source)
		}
		// 共享 IDE 会话（物理数据落在 App 共享根，但唯一无冲突证据指向 IDE）仅通知 IDE。
		if root.SourceType == model.SessionSourceStandaloneApp && source == model.SessionSourceIDE {
			return model.HostTypeIDE
		}
		return ""
	}
	if root.SourceType == model.SessionSourceStandaloneApp {
		// 共享 App 根缺少引用与元数据声明时，仅当 App 摘要索引明确记录该会话才通知 App。
		if e.hasSummary(root.RootDir, sessionID) {
			return model.HostTypeApp
		}
		return ""
	}
	return renameHostForSource(root.SourceType)
}

func executeDeleteFromRoots(
	sessions *session.Reader,
	byRoot map[session.Root][]string,
	plansByID map[string][]sessionDeleteRootPlan,
	progress *deleteProgressReporter,
) map[string]session.DeleteResult {
	results := make(map[string]session.DeleteResult)
	remainingRoots := make(map[string]int, len(plansByID))
	for id, plans := range plansByID {
		remainingRoots[id] = len(plans)
	}
	filesDone := 0
	targetCount := len(plansByID)
	onItemDone := func(id string) {
		left, tracked := remainingRoots[id]
		if !tracked || left <= 0 {
			return
		}
		left--
		remainingRoots[id] = left
		if left == 0 {
			filesDone++
			progress.report(model.SessionDeletePhaseDeletingFiles, filesDone, filesDone == targetCount)
		}
	}
	for root, ids := range byRoot {
		reportedInRoot := make(map[string]bool, len(ids))
		local, rootErr := sessions.DeleteSessionsFromRootWithProgress(root.RootDir, ids, store.WriteFileAtomically, func(id string) {
			reportedInRoot[id] = true
			onItemDone(id)
		})
		for _, id := range ids {
			if !reportedInRoot[id] {
				onItemDone(id)
			}
			result := results[id]
			result.Found = result.Found || local[id].Found
			if err := errors.Join(rootErr, local[id].Err); err != nil {
				result.Err = errors.Join(result.Err, fmt.Errorf("%s: %w", root.RootDir, err))
			}
			results[id] = result
		}
	}
	return results
}

func dispatchDeleteHostSyncs(
	s *Service,
	cleaned []string,
	plansByID map[string][]sessionDeleteRootPlan,
	cascadeRootsByID map[string][]session.Root,
	results map[string]session.DeleteResult,
	progress *deleteProgressReporter,
) (int, []error) {
	var failures []error
	deleted := 0
	synced := 0
	targetCount := len(plansByID)
	progress.report(model.SessionDeletePhaseSyncingHosts, 0, true)

	notifyByHost := make(map[model.HostType][]string)
	notifySeen := make(map[model.HostType]map[string]bool)
	for _, id := range cleaned {
		plans, ok := plansByID[id]
		if !ok {
			continue
		}
		result := results[id]
		if result.Err != nil {
			failures = append(failures, fmt.Errorf("会话 %s 本地删除未完成（可能已部分清理）: %w", id, result.Err))
			synced++
			progress.report(model.SessionDeletePhaseSyncingHosts, synced, synced == targetCount)
			continue
		}
		var syncErr error
		for _, plan := range plans {
			if err := syncHostSessionDeleteIndex(s.State.Reader(), plan.root, id, plan.ideScope); err != nil {
				syncErr = errors.Join(syncErr, err)
			}
			if plan.targetHost != "" {
				if notifySeen[plan.targetHost] == nil {
					notifySeen[plan.targetHost] = make(map[string]bool)
				}
				if !notifySeen[plan.targetHost][id] {
					notifySeen[plan.targetHost][id] = true
					notifyByHost[plan.targetHost] = append(notifyByHost[plan.targetHost], id)
				}
			}
		}
		deleted++
		if syncErr != nil {
			failures = append(failures, fmt.Errorf("会话 %s 本地已删除，但宿主同步未完成: %w", id, syncErr))
		}
		synced++
		progress.report(model.SessionDeletePhaseSyncingHosts, synced, synced == targetCount)
	}
	for cid, cRoots := range cascadeRootsByID {
		if results[cid].Err != nil {
			continue
		}
		for _, root := range cRoots {
			_ = syncHostSessionDeleteIndex(s.State.Reader(), root, cid, findIDEScopeForRoot(s, root))
		}
	}
	if s.Hosts != nil && len(notifyByHost) > 0 {
		progress.report(model.SessionDeletePhaseNotifyingHost, targetCount, true)
		broadcastDeleteHostNotifications(s, notifyByHost)
	}
	return deleted, failures
}

func validSessionIDs(sessionIDs []string) ([]string, map[string]struct{}) {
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
	return out, seen
}

func syncHostSessionDeleteIndex(reader *session.Reader, root session.Root, sessionID string, ideScope *sessionrpc.ScopedSessionIndex) error {
	scope, indexErr := sessionIndexScope(root)
	if indexErr == nil {
		_, indexErr = sessionrpc.DeleteScopedSessionIndex(reader, scope, sessionID)
	}
	if root.SourceType == model.SessionSourceCLI {
		// annotations/<id>.pbtxt 属可选残留文件，仅忽略不存在错误；符号链接等越界拒绝仍通过 indexErr 向上暴露。
		if err := session.DeleteSessionAnnotationFile(root.RootDir, sessionID); err != nil && !errors.Is(err, fs.ErrNotExist) {
			indexErr = errors.Join(indexErr, fmt.Errorf("清理会话标注文件失败: %w", err))
		}
		_, _ = sessionrpc.DeleteScopedSessionIndex(reader, sessionrpc.ScopedSessionIndex{
			Source:  model.SessionSourceStandaloneApp,
			RootDir: root.RootDir,
		}, sessionID)
	}
	if indexErr != nil {
		indexErr = fmt.Errorf("宿主索引更新失败: %w", indexErr)
	}
	if ideScope != nil {
		if _, err := sessionrpc.DeleteScopedSessionIndex(reader, *ideScope, sessionID); err != nil {
			indexErr = errors.Join(indexErr, fmt.Errorf("IDE 宿主索引更新失败: %w", err))
		}
	}
	return indexErr
}

// broadcastDeleteHostNotifications 尽力向运行中的宿主语言服务推送实时删除通知，
// 失败仅记录日志，不阻断也不向前端报告删除失败（与重命名/迁移工作区口径一致）。
func broadcastDeleteHostNotifications(s *Service, notifyByHost map[model.HostType][]string) {
	if s.Hosts == nil || len(notifyByHost) == 0 {
		return
	}
	client := sessionrpc.NewClient(s.Hosts.GetConnectRPCHandler())
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), sessionMutationTimeout)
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
