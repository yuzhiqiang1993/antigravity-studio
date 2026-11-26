package pool

import (
	"container/list"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type sessionAccountEntry struct {
	sessionID string
	accountID string
	family    string
}

// sessionAccountTracker 在全部开启调度的策略下，按 LRU 轻量记录每个会话最近实际选出的主账号，
// 供同一会话产生的衍生操作（安全审查、生成标题、提示词优化、上下文压缩、子代理等）跟随复用。
// 所有方法均由 AccountPool.selectorMu 保护调用。
type sessionAccountTracker struct {
	evictMap map[string]*list.Element
	lruList  *list.List
	capacity int
}

func newSessionAccountTracker(capacity int) *sessionAccountTracker {
	if capacity <= 0 {
		capacity = StickySessionMaxCapacity
	}
	return &sessionAccountTracker{
		evictMap: make(map[string]*list.Element),
		lruList:  list.New(),
		capacity: capacity,
	}
}

func (t *sessionAccountTracker) Record(sessionID, family, accountID string) {
	if t == nil || sessionID == "" || accountID == "" {
		return
	}
	if family == "" {
		family = "gemini"
	}
	if elem, ok := t.evictMap[sessionID]; ok {
		t.lruList.MoveToFront(elem)
		entry := elem.Value.(*sessionAccountEntry)
		entry.accountID = accountID
		entry.family = family
		return
	}
	for t.lruList.Len() >= t.capacity {
		oldest := t.lruList.Back()
		if oldest == nil {
			break
		}
		t.removeLocked(oldest)
	}
	entry := &sessionAccountEntry{
		sessionID: sessionID,
		accountID: accountID,
		family:    family,
	}
	t.evictMap[sessionID] = t.lruList.PushFront(entry)
}

func (t *sessionAccountTracker) Get(sessionID string) (accountID, family string, ok bool) {
	if t == nil || sessionID == "" {
		return "", "", false
	}
	elem, exists := t.evictMap[sessionID]
	if !exists || elem == nil {
		return "", "", false
	}
	entry := elem.Value.(*sessionAccountEntry)
	t.lruList.MoveToFront(elem)
	return entry.accountID, entry.family, true
}

func (t *sessionAccountTracker) InvalidateAccount(accountID string) {
	if t == nil || accountID == "" {
		return
	}
	var toRemove []*list.Element
	for elem := t.lruList.Front(); elem != nil; elem = elem.Next() {
		if entry := elem.Value.(*sessionAccountEntry); entry.accountID == accountID {
			toRemove = append(toRemove, elem)
		}
	}
	for _, elem := range toRemove {
		t.removeLocked(elem)
	}
}

func (t *sessionAccountTracker) Clear() {
	if t == nil {
		return
	}
	t.evictMap = make(map[string]*list.Element)
	t.lruList.Init()
}

func (t *sessionAccountTracker) removeLocked(elem *list.Element) {
	if elem == nil {
		return
	}
	t.lruList.Remove(elem)
	if entry, ok := elem.Value.(*sessionAccountEntry); ok && entry != nil {
		delete(t.evictMap, entry.sessionID)
	}
}

// tryFollowSessionAccountLocked 尝试让会话衍生操作（辅助任务或子代理）跟随当前会话最近主调度到的账号。
// 仅当目标账号已通过本次请求的完整准入过滤（存在于 candidates）且拿到断路器租约时才复用；
// 若不合格则安全返回 nil，交由当前策略降级选举，且绝不污染原策略映射。
func (p *AccountPool) tryFollowSessionAccountLocked(
	effectiveSessionID, family string,
	strategy model.AccountSelectionStrategy,
	host *model.AccountInfo,
	candidates []model.AccountInfo,
	isAuxiliary bool,
	isInheritedSubagent bool,
) *model.AccountSelectionDecision {
	if effectiveSessionID == "" || len(candidates) == 0 {
		return nil
	}
	sticky := p.GetStickySelector()

	type candidateTarget struct {
		accountID  string
		sourceFam  string
		sameFamily bool
	}
	var targets []candidateTarget
	appendUnique := func(accountID, sourceFam string) {
		if accountID == "" {
			return
		}
		for _, t := range targets {
			if t.accountID == accountID {
				return
			}
		}
		targets = append(targets, candidateTarget{
			accountID:  accountID,
			sourceFam:  sourceFam,
			sameFamily: sourceFam == "" || sourceFam == family,
		})
	}

	// 1. 粘性会话策略下优先尊重同族既有粘性绑定。
	if sticky != nil && strategy == model.StrategyStickySession {
		if boundID, ok := sticky.GetBoundAccount(effectiveSessionID, family); ok {
			appendUnique(boundID, family)
		}
	}
	// 2. 全策略通用的会话最近主调度账号（覆盖 FAILOVER_RELAY / RESET_FIRST / STICKY_SESSION / ROUND_ROBIN，不屏蔽 Argon/Claude）。
	if accID, recFam, ok := p.sessionAccounts.Get(effectiveSessionID); ok {
		appendUnique(accID, recFam)
	}
	// 3. 兜底读取粘性绑定表（覆盖重启后从持久化恢复的历史绑定及跨族主会话）。
	if sticky != nil {
		if boundID, ok := sticky.GetBoundAccount(effectiveSessionID, family); ok {
			appendUnique(boundID, family)
		}
		if boundID, boundFam, ok := sticky.FindAnyBoundAccount(effectiveSessionID); ok {
			appendUnique(boundID, boundFam)
		}
	}

	for _, target := range targets {
		chosen := findAccountByID(candidates, target.accountID)
		if chosen == nil {
			continue
		}
		reservation, admitted := p.circuitBreaker.AcquireLease(chosen.ID, family)
		if !admitted {
			continue
		}
		reasonCode, reason := sessionFollowReason(isAuxiliary, isInheritedSubagent, target.sameFamily, effectiveSessionID)
		return &model.AccountSelectionDecision{
			SelectedAccount: chosen,
			Strategy:        strategy,
			IsRelayed:       IsRelayedAccount(chosen, host),
			ReasonCode:      reasonCode,
			Reason:          reason,
			Reservation:     reservation,
		}
	}
	return nil
}

func sessionFollowReason(isAuxiliary, isInheritedSubagent, sameFamily bool, sessionID string) (model.SelectionReasonCode, string) {
	if isAuxiliary {
		if sameFamily {
			return model.ReasonAuxiliaryReusedSameFamily, "Auxiliary task reused existing session account"
		}
		return model.ReasonAuxiliaryReusedOtherFamily, "Auxiliary task reused session account from another family"
	}
	if isInheritedSubagent {
		return model.ReasonStickyInheritedParent, "Inherited parent sticky session binding: " + sessionID
	}
	return model.ReasonStickyReusedBinding, "Reused sticky session binding"
}

func (p *AccountPool) recordSessionAccountLocked(
	dCtx model.AccountDecisionContext,
	effectiveSessionID, family string,
	decision *model.AccountSelectionDecision,
	isRetry bool,
) {
	if p == nil || p.sessionAccounts == nil || decision == nil || decision.SelectedAccount == nil {
		return
	}
	if effectiveSessionID == "" || dCtx.IsAuxiliaryTask || dCtx.PreserveStickyOnModelMismatch {
		return
	}
	if dCtx.IsSubagent {
		if !isRetry || dCtx.ModelScopedFailure {
			return
		}
	}
	p.sessionAccounts.Record(effectiveSessionID, family, decision.SelectedAccount.ID)
}

func (p *AccountPool) clearRuntimeSelectorsLocked() {
	if p == nil {
		return
	}
	p.selectors.ClearAll()
	if p.sessionAccounts != nil {
		p.sessionAccounts.Clear()
	}
}
