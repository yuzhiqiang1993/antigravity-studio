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
	accountID string
	updatedAt time.Time
}

// StickySessionAccountSelector 基于 1000 容量 LRU 的粘性会话选择器。
//
// 与 CMP 对齐：会话绑定长期保留（仅受容量 LRU 淘汰），不设置空闲 TTL，
// 以最大化守护上游 Prompt Cache；子代理统一穿透到父会话 Key。
type StickySessionAccountSelector struct {
	mu                    sync.Mutex
	evictMap              map[string]*list.Element
	lruList               *list.List
	capacity              int
	thresholdPercent      int
	parentSessionResolver func(string) string
}

func NewStickySessionAccountSelector() *StickySessionAccountSelector {
	return &StickySessionAccountSelector{
		evictMap:              make(map[string]*list.Element),
		lruList:               list.New(),
		capacity:              StickySessionMaxCapacity,
		thresholdPercent:      5,
		parentSessionResolver: defaultParentSessionResolver,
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

func (s *StickySessionAccountSelector) makeKey(sessionID, family string) string {
	if family == "" {
		family = "gemini"
	}
	return sessionID + ":" + family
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
	key := s.makeKey(sessionID, family)
	now := time.Now()

	if elem, ok := s.evictMap[key]; ok {
		s.lruList.MoveToFront(elem)
		item := elem.Value.(*lruItem)
		item.accountID = accountID
		item.updatedAt = now
		return
	}

	for s.lruList.Len() >= s.capacity {
		oldest := s.lruList.Back()
		if oldest == nil {
			break
		}
		s.lruList.Remove(oldest)
		oldItem := oldest.Value.(*lruItem)
		delete(s.evictMap, oldItem.key)
	}

	item := &lruItem{
		key:       key,
		accountID: accountID,
		updatedAt: now,
	}
	elem := s.lruList.PushFront(item)
	s.evictMap[key] = elem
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
}

// CurrentBindings 返回当前全部活跃会话绑定（对齐 CMP sessionServingAccounts）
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

// InvalidateSession 废除指定 session 的粘性绑定
func (s *StickySessionAccountSelector) InvalidateSession(sessionID, family string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.invalidateSessionLocked(sessionID, family)
}

func (s *StickySessionAccountSelector) invalidateSessionLocked(sessionID, family string) {
	key := s.makeKey(sessionID, family)
	if elem, ok := s.evictMap[key]; ok {
		s.lruList.Remove(elem)
		delete(s.evictMap, key)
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
		s.lruList.Remove(elem)
		item := elem.Value.(*lruItem)
		delete(s.evictMap, item.key)
	}
}

// InvalidateAccountFamily 废除某个账号在指定模型族（含 default）上的绑定，
// 保留该账号在其它模型族上的粘性映射（对齐 CMP removeBindingsForAccount）。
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
		s.lruList.Remove(elem)
		item := elem.Value.(*lruItem)
		delete(s.evictMap, item.key)
	}
}

// countBindingsLocked 统计各候选账号当前活跃绑定的会话数
func (s *StickySessionAccountSelector) countBindingsLocked(group string) map[string]int {
	counts := make(map[string]int)
	for elem := s.lruList.Front(); elem != nil; elem = elem.Next() {
		item := elem.Value.(*lruItem)
		if strings.HasSuffix(item.key, ":"+group) {
			counts[item.accountID]++
		}
	}
	return counts
}

// defaultParentSessionResolver 仅解析 pool 自身约定的 parent::child 格式。
func defaultParentSessionResolver(sessionID string) string {
	parent, _, found := strings.Cut(strings.TrimSpace(sessionID), "::")
	if !found {
		return ""
	}
	return strings.TrimSpace(parent)
}

func (s *StickySessionAccountSelector) setParentSessionResolver(resolve func(string) string) {
	if resolve == nil {
		resolve = defaultParentSessionResolver
	}
	s.parentSessionResolver = resolve
}

func (s *StickySessionAccountSelector) resolveParentSessionID(sessionID string) string {
	if s.parentSessionResolver == nil {
		return defaultParentSessionResolver(sessionID)
	}
	return strings.TrimSpace(s.parentSessionResolver(sessionID))
}

// FindBoundAccountBySessionPrefix 查找同一会话（任意模型族）的现有绑定。
// 用于辅助任务在未命中精确模型族 Key 时复用主会话已绑定的账号。
func (s *StickySessionAccountSelector) FindBoundAccountBySessionPrefix(sessionID string) (string, bool) {
	if sessionID == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.findBoundAccountBySessionPrefixLocked(sessionID)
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

	// 查找、分配和写入绑定必须原子完成，避免同一新会话被并发分配到不同账号。
	s.mu.Lock()
	defer s.mu.Unlock()

	// 辅助任务（标题生成 / 终端分类器）：只复用已有绑定，绝不占用新的会话账号。
	// 对齐 CMP StickySessionAccountSelector 场景 B。
	if dCtx.IsAuxiliaryTask {
		if effectiveSessionID != "" {
			if boundAccID, ok := s.getBoundAccountLocked(effectiveSessionID, family); ok {
				for i := range accounts {
					if accounts[i].ID == boundAccID {
						host := ResolveHostAccount(accounts, dCtx)
						return &model.AccountSelectionDecision{
							SelectedAccount: &accounts[i],
							Strategy:        model.StrategyStickySession,
							IsRelayed:       IsRelayedAccount(&accounts[i], host),
							Reason:          "Auxiliary task reused existing sticky session binding",
						}, nil
					}
				}
			}
			// Preserve legacy Gemini/Claude auxiliary reuse, without crossing the Argon group.
			if family != model.QuotaGroupGeminiArgon {
				if boundAccID, ok := s.findBoundAccountBySessionPrefixLocked(effectiveSessionID, model.QuotaGroupGeminiArgon); ok {
					for i := range accounts {
						if accounts[i].ID == boundAccID {
							host := ResolveHostAccount(accounts, dCtx)
							return &model.AccountSelectionDecision{
								SelectedAccount: &accounts[i], Strategy: model.StrategyStickySession,
								IsRelayed: IsRelayedAccount(&accounts[i], host),
								Reason:    "Auxiliary task reused session binding from another family",
							}, nil
						}
					}
				}
			}
		}

		sorted := SortAccountsByUtility(accounts, quotas, ResolveQuotaFamily(dCtx.ModelID), s.thresholdPercent)
		chosen := sorted[0]
		host := ResolveHostAccount(accounts, dCtx)
		return &model.AccountSelectionDecision{
			SelectedAccount: &chosen,
			Strategy:        model.StrategyStickySession,
			IsRelayed:       IsRelayedAccount(&chosen, host),
			Reason:          "Auxiliary task selected without occupying a new session binding",
		}, nil
	}

	// 1. 子代理/普通会话统一使用父会话 Key 复用绑定
	if effectiveSessionID != "" {
		if boundAccID, ok := s.getBoundAccountLocked(effectiveSessionID, family); ok {
			for i := range accounts {
				if accounts[i].ID == boundAccID {
					host := ResolveHostAccount(accounts, dCtx)
					reason := "Reused existing sticky session binding"
					if isSubagent && effectiveSessionID != sessionID {
						reason = "Inherited parent sticky session binding: " + effectiveSessionID
					}
					return &model.AccountSelectionDecision{
						SelectedAccount: &accounts[i],
						Strategy:        model.StrategyStickySession,
						IsRelayed:       IsRelayedAccount(&accounts[i], host),
						Reason:          reason,
					}, nil
				}
			}
			// 绑定账号已不在健康候选集，废除旧绑定
			s.invalidateSessionLocked(effectiveSessionID, family)
		}
	}

	// 2. 全新绑定：独占优先与平滑分摊
	counts := s.countBindingsLocked(family)

	// 优先挑选活跃绑定数为 0 的空闲账号（独占优先）
	var idleCandidates []model.AccountInfo
	for _, acc := range accounts {
		if counts[acc.ID] == 0 {
			idleCandidates = append(idleCandidates, acc)
		}
	}

	var chosen model.AccountInfo
	if len(idleCandidates) > 0 {
		// 空闲账号按 CMP AccountUtilityComparator 挑最优
		sorted := SortAccountsByUtility(idleCandidates, quotas, ResolveQuotaFamily(dCtx.ModelID), s.thresholdPercent)
		chosen = sorted[0]
	} else {
		// 全池均被绑定，挑绑定数最少且效用最优的账号平滑分摊
		minCount := int(^uint(0) >> 1)
		for _, acc := range accounts {
			if cnt := counts[acc.ID]; cnt < minCount {
				minCount = cnt
			}
		}
		var leastLoaded []model.AccountInfo
		for _, acc := range accounts {
			if counts[acc.ID] == minCount {
				leastLoaded = append(leastLoaded, acc)
			}
		}
		sorted := SortAccountsByUtility(leastLoaded, quotas, ResolveQuotaFamily(dCtx.ModelID), s.thresholdPercent)
		chosen = sorted[0]
	}

	if effectiveSessionID != "" {
		s.bindSessionLocked(effectiveSessionID, family, chosen.ID)
	}

	host := ResolveHostAccount(accounts, dCtx)
	return &model.AccountSelectionDecision{
		SelectedAccount: &chosen,
		Strategy:        model.StrategyStickySession,
		IsRelayed:       IsRelayedAccount(&chosen, host),
		Reason:          "Bound new sticky session to account",
	}, nil
}

func (s *StickySessionAccountSelector) SelectNextAfterFailure(
	ctx context.Context,
	failedAccountID string,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	family := ResolveQuotaFamily(dCtx.ModelID)

	// 仅清理失败账号在该模型族的绑定，保留其它模型族的粘性映射。
	s.InvalidateAccountFamily(failedAccountID, family)

	var remaining []model.AccountInfo
	for _, a := range accounts {
		if a.ID != failedAccountID {
			remaining = append(remaining, a)
		}
	}
	return s.SelectAccount(ctx, remaining, quotas, dCtx)
}
