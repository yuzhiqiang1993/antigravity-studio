package pool

import (
	"container/list"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	StickySessionMaxCapacity = 1000
)

type lruItem struct {
	key       string // sessionID:family
	family    string
	accountID string
	updatedAt time.Time
}

// StickySessionAccountSelector 基于 1000 容量 LRU 的粘性会话选择器。
//
// 会话绑定长期保留（仅受容量 LRU 淘汰），不设置空闲 TTL，
// 以最大化守护上游 Prompt Cache；子代理统一穿透到父会话 Key。
type StickySessionAccountSelector struct {
	mu                    sync.Mutex
	evictMap              map[string]*list.Element
	lruList               *list.List
	bindingCounts         map[string]map[string]int // family -> accountID -> count
	capacity              int
	thresholdPercent      int
	parentSessionResolver func(string) string
}

func NewStickySessionAccountSelector() *StickySessionAccountSelector {
	return &StickySessionAccountSelector{
		evictMap:              make(map[string]*list.Element),
		lruList:               list.New(),
		bindingCounts:         make(map[string]map[string]int),
		capacity:              StickySessionMaxCapacity,
		thresholdPercent:      5,
		parentSessionResolver: model.ParseParentSessionID,
	}
}

// SetThresholdPercent 设置配额准入阈值，用于会话绑定时的账号效用排序。
func (s *StickySessionAccountSelector) SetThresholdPercent(thresholdPercent int) {
	if thresholdPercent <= 0 {
		thresholdPercent = 5
	}
	s.mu.Lock()
	s.thresholdPercent = thresholdPercent
	s.mu.Unlock()
}

func (s *StickySessionAccountSelector) Strategy() model.AccountSelectionStrategy {
	return model.StrategyStickySession
}

func (s *StickySessionAccountSelector) normalizeFamily(family string) string {
	if family == "" {
		return "gemini"
	}
	return family
}

func (s *StickySessionAccountSelector) makeKey(sessionID, family string) string {
	return sessionID + ":" + s.normalizeFamily(family)
}

func (s *StickySessionAccountSelector) addBindingCountLocked(family, accountID string) {
	if accountID == "" {
		return
	}
	family = s.normalizeFamily(family)
	if s.bindingCounts == nil {
		s.bindingCounts = make(map[string]map[string]int)
	}
	groupCounts := s.bindingCounts[family]
	if groupCounts == nil {
		groupCounts = make(map[string]int)
		s.bindingCounts[family] = groupCounts
	}
	groupCounts[accountID]++
}

func (s *StickySessionAccountSelector) subBindingCountLocked(family, accountID string) {
	if accountID == "" || s.bindingCounts == nil {
		return
	}
	family = s.normalizeFamily(family)
	groupCounts := s.bindingCounts[family]
	if groupCounts == nil {
		return
	}
	if next := groupCounts[accountID] - 1; next > 0 {
		groupCounts[accountID] = next
	} else {
		delete(groupCounts, accountID)
	}
}

func (s *StickySessionAccountSelector) removeElementLocked(elem *list.Element) {
	if elem == nil {
		return
	}
	s.lruList.Remove(elem)
	if item, ok := elem.Value.(*lruItem); ok && item != nil {
		delete(s.evictMap, item.key)
		s.subBindingCountLocked(item.family, item.accountID)
	}
}

// BindSession 手动或自动将 session 绑定至账号
func (s *StickySessionAccountSelector) BindSession(sessionID, family, accountID string) {
	if sessionID == "" || accountID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	s.bindSessionLocked(sessionID, family, accountID)
}

func (s *StickySessionAccountSelector) bindSessionLocked(sessionID, family, accountID string) {
	family = s.normalizeFamily(family)
	key := s.makeKey(sessionID, family)
	now := time.Now()

	if elem, ok := s.evictMap[key]; ok {
		s.lruList.MoveToFront(elem)
		item := elem.Value.(*lruItem)
		if item.accountID != accountID || item.family != family {
			s.subBindingCountLocked(item.family, item.accountID)
			s.addBindingCountLocked(family, accountID)
		}
		item.family = family
		item.accountID = accountID
		item.updatedAt = now
		return
	}

	for s.lruList.Len() >= s.capacity {
		oldest := s.lruList.Back()
		if oldest == nil {
			break
		}
		s.removeElementLocked(oldest)
	}

	item := &lruItem{
		key:       key,
		family:    family,
		accountID: accountID,
		updatedAt: now,
	}
	elem := s.lruList.PushFront(item)
	s.evictMap[key] = elem
	s.addBindingCountLocked(family, accountID)
}

// GetBoundAccount 获取指定 sessionID 绑定的账号 ID
func (s *StickySessionAccountSelector) GetBoundAccount(sessionID, family string) (string, bool) {
	if sessionID == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.getBoundAccountLocked(sessionID, family)
}

func (s *StickySessionAccountSelector) getBoundAccountLocked(sessionID, family string) (string, bool) {
	key := s.makeKey(sessionID, family)
	elem, ok := s.evictMap[key]
	if !ok {
		return "", false
	}

	item := elem.Value.(*lruItem)
	s.lruList.MoveToFront(elem)
	item.updatedAt = time.Now()
	return item.accountID, true
}

// Clear 清空全部会话绑定。
func (s *StickySessionAccountSelector) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evictMap = make(map[string]*list.Element)
	s.lruList.Init()
	s.bindingCounts = make(map[string]map[string]int)
}

// CurrentBindings 返回当前全部活跃会话绑定
func (s *StickySessionAccountSelector) CurrentBindings() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make(map[string]string, len(s.evictMap))
	for k, elem := range s.evictMap {
		if elem != nil && elem.Value != nil {
			if item, ok := elem.Value.(*lruItem); ok {
				res[k] = item.accountID
			}
		}
	}
	return res
}

func (s *StickySessionAccountSelector) invalidateSessionLocked(sessionID, family string) {
	key := s.makeKey(sessionID, family)
	if elem, ok := s.evictMap[key]; ok {
		s.removeElementLocked(elem)
	}
}

// InvalidateAccount 废除某个账号的所有粘性绑定（例如遇到 429 故障时）
func (s *StickySessionAccountSelector) InvalidateAccount(accountID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var toRemove []*list.Element
	for elem := s.lruList.Front(); elem != nil; elem = elem.Next() {
		item := elem.Value.(*lruItem)
		if item.accountID == accountID {
			toRemove = append(toRemove, elem)
		}
	}
	for _, elem := range toRemove {
		s.removeElementLocked(elem)
	}
}

// InvalidateAccountFamily 废除某个账号在指定模型族（含 default）上的绑定，
// 保留该账号在其它模型族上的粘性映射。
func (s *StickySessionAccountSelector) InvalidateAccountFamily(accountID, family string) {
	if accountID == "" {
		return
	}
	if family == "" {
		s.InvalidateAccount(accountID)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	suffix := ":" + strings.ToLower(family)
	var toRemove []*list.Element
	for elem := s.lruList.Front(); elem != nil; elem = elem.Next() {
		item := elem.Value.(*lruItem)
		if item.accountID == accountID &&
			(strings.HasSuffix(item.key, suffix) || strings.HasSuffix(item.key, ":default")) {
			toRemove = append(toRemove, elem)
		}
	}
	for _, elem := range toRemove {
		s.removeElementLocked(elem)
	}
}

// countBindingsLocked 直接返回增量维护的模型族绑定计数表，避免持锁遍历 1000 节点链表。
func (s *StickySessionAccountSelector) countBindingsLocked(group string) map[string]int {
	if s.bindingCounts == nil {
		return nil
	}
	return s.bindingCounts[s.normalizeFamily(group)]
}

func (s *StickySessionAccountSelector) resolveParentSessionID(sessionID string) string {
	if s.parentSessionResolver == nil {
		return model.ParseParentSessionID(sessionID)
	}
	return strings.TrimSpace(s.parentSessionResolver(sessionID))
}

// FindAnyBoundAccount 按最近使用顺序查找指定会话在任意模型族上的既有绑定账号。
func (s *StickySessionAccountSelector) FindAnyBoundAccount(sessionID string) (accountID, family string, ok bool) {
	if s == nil || sessionID == "" {
		return "", "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	prefix := sessionID + ":"
	for elem := s.lruList.Front(); elem != nil; elem = elem.Next() {
		item := elem.Value.(*lruItem)
		if strings.HasPrefix(item.key, prefix) && item.accountID != "" {
			return item.accountID, s.normalizeFamily(item.family), true
		}
	}
	return "", "", false
}

func (s *StickySessionAccountSelector) findBoundAccountBySessionPrefixLocked(sessionID string, excludedGroup ...string) (string, bool) {
	prefix := sessionID + ":"
	for elem := s.lruList.Front(); elem != nil; elem = elem.Next() {
		item := elem.Value.(*lruItem)
		if len(excludedGroup) > 0 && strings.HasSuffix(item.key, ":"+excludedGroup[0]) {
			continue
		}
		if strings.HasPrefix(item.key, prefix) {
			return item.accountID, true
		}
	}
	return "", false
}

func (s *StickySessionAccountSelector) SelectAccount(
	ctx context.Context,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	if len(accounts) == 0 {
		return nil, fmt.Errorf("no candidate accounts available")
	}

	family := ResolveQuotaFamily(dCtx.ModelID)
	sessionID := dCtx.SessionID

	parentID := dCtx.ParentSessionID
	if parentID == "" && sessionID != "" {
		parentID = s.resolveParentSessionID(sessionID)
	}
	isSubagent := dCtx.IsSubagent || parentID != ""
	effectiveSessionID := sessionID
	if isSubagent && parentID != "" {
		effectiveSessionID = parentID
	}

	host := ResolveHostAccount(accounts, dCtx)

	s.mu.Lock()
	threshold := s.thresholdPercent

	// 辅助任务（标题生成 / 终端分类器）：只复用已有绑定，绝不占用新的会话账号。
	if dCtx.IsAuxiliaryTask {
		chosen, reasonCode, reason := s.auxiliaryBindingLocked(effectiveSessionID, family, accounts)
		s.mu.Unlock()
		if chosen == nil {
			best := SortAccountsByUtility(accounts, quotas, family, threshold)[0]
			chosen = &best
			reasonCode = model.ReasonAuxiliaryWithoutBinding
			reason = "Auxiliary task selected without occupying a new session binding"
		}
		return stickyDecision(chosen, host, reasonCode, reason), nil
	}

	if decision := s.reuseStickyBindingLocked(effectiveSessionID, sessionID, family, accounts, host, isSubagent, dCtx.PreserveStickyOnModelMismatch); decision != nil {
		s.mu.Unlock()
		return decision, nil
	}
	s.mu.Unlock()

	// 在锁外预计算候选账号效用顺序；其任意子集保持相同相对次序。
	sorted := SortAccountsByUtility(accounts, quotas, family, threshold)

	// 查找、分配和写入绑定在锁内原子收口，避免同一新会话被并发分配到不同账号。
	s.mu.Lock()
	defer s.mu.Unlock()

	if decision := s.reuseStickyBindingLocked(effectiveSessionID, sessionID, family, accounts, host, isSubagent, dCtx.PreserveStickyOnModelMismatch); decision != nil {
		return decision, nil
	}

	return s.allocateStickyBindingLocked(sorted, effectiveSessionID, family, host, dCtx.PreserveStickyOnModelMismatch), nil
}

func (s *StickySessionAccountSelector) reuseStickyBindingLocked(
	effectiveSessionID, rawSessionID, family string,
	accounts []model.AccountInfo,
	host *model.AccountInfo,
	isSubagent, preserve bool,
) *model.AccountSelectionDecision {
	if effectiveSessionID == "" {
		return nil
	}
	boundID, ok := s.getBoundAccountLocked(effectiveSessionID, family)
	if !ok {
		return nil
	}
	if chosen := findAccountByID(accounts, boundID); chosen != nil {
		reasonCode := model.ReasonStickyReusedBinding
		reason := "Reused existing sticky session binding"
		if isSubagent && effectiveSessionID != rawSessionID {
			reasonCode = model.ReasonStickyInheritedParent
			reason = "Inherited parent sticky session binding: " + effectiveSessionID
		}
		return stickyDecision(chosen, host, reasonCode, reason)
	}
	if !preserve {
		s.invalidateSessionLocked(effectiveSessionID, family)
	}
	return nil
}

func (s *StickySessionAccountSelector) allocateStickyBindingLocked(
	sorted []model.AccountInfo,
	effectiveSessionID, family string,
	host *model.AccountInfo,
	preserve bool,
) *model.AccountSelectionDecision {
	// 全新绑定：独占优先（counts == 0）与最少绑定平滑分摊，直接从已排序列表中取首个最小负载账号
	counts := s.countBindingsLocked(family)
	minCount := int(^uint(0) >> 1)
	var chosen model.AccountInfo
	for _, acc := range sorted {
		cnt := counts[acc.ID]
		if cnt < minCount {
			minCount = cnt
			chosen = acc
			if minCount == 0 {
				break
			}
		}
	}

	if effectiveSessionID != "" && !preserve {
		s.bindSessionLocked(effectiveSessionID, family, chosen.ID)
	}

	reasonCode := model.ReasonStickyBoundNew
	reason := "Bound new sticky session to account"
	if preserve {
		reasonCode = model.ReasonStickyTempModelPermission
		reason = "Temporary account for model-scoped permission; sticky binding preserved"
	}
	return stickyDecision(&chosen, host, reasonCode, reason)
}

func stickyDecision(chosen, host *model.AccountInfo, reasonCode model.SelectionReasonCode, reason string) *model.AccountSelectionDecision {
	return &model.AccountSelectionDecision{SelectedAccount: chosen, Strategy: model.StrategyStickySession, IsRelayed: IsRelayedAccount(chosen, host), ReasonCode: reasonCode, Reason: reason}
}

func (s *StickySessionAccountSelector) auxiliaryBindingLocked(sessionID, family string, accounts []model.AccountInfo) (*model.AccountInfo, model.SelectionReasonCode, string) {
	if sessionID == "" {
		return nil, "", ""
	}
	if id, ok := s.getBoundAccountLocked(sessionID, family); ok {
		if chosen := findAccountByID(accounts, id); chosen != nil {
			return chosen, model.ReasonAuxiliaryReusedSameFamily, "Auxiliary task reused existing sticky session binding"
		}
	}
	// 会话衍生辅助任务允许跨模型族/分组（含 Argon）复用同会话账号，前提是目标账号已通过本次模型准入（存在于 accounts）。
	if id, ok := s.findBoundAccountBySessionPrefixLocked(sessionID); ok {
		if chosen := findAccountByID(accounts, id); chosen != nil {
			return chosen, model.ReasonAuxiliaryReusedOtherFamily, "Auxiliary task reused session binding from another family"
		}
	}
	return nil, "", ""
}

func (s *StickySessionAccountSelector) SelectNextAfterFailure(
	ctx context.Context,
	failedAccountID string,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	family := ResolveQuotaFamily(dCtx.ModelID)

	remaining := accountsWithoutID(accounts, failedAccountID)

	if dCtx.ModelScopedFailure {
		// 单模型能力/权限拒绝时，保留失败账号在同族其他正常会话上的粘性绑定。
		sessionID := dCtx.SessionID
		parentID := dCtx.ParentSessionID
		if parentID == "" && sessionID != "" {
			parentID = s.resolveParentSessionID(sessionID)
		}
		isSubagent := dCtx.IsSubagent || parentID != ""
		if isSubagent && parentID != "" {
			dCtx.PreserveStickyOnModelMismatch = true
		} else if len(remaining) > 0 && sessionID != "" && !dCtx.IsAuxiliaryTask && !dCtx.PreserveStickyOnModelMismatch {
			s.mu.Lock()
			if boundAccID, ok := s.getBoundAccountLocked(sessionID, family); ok && boundAccID == failedAccountID {
				s.invalidateSessionLocked(sessionID, family)
			}
			s.mu.Unlock()
		}
	} else {
		// 仅清理失败账号在该模型族的绑定，保留其它模型族的粘性映射。
		s.InvalidateAccountFamily(failedAccountID, family)
	}

	return s.SelectAccount(ctx, remaining, quotas, dCtx)
}
