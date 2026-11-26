package pool

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// FailoverRelayAccountSelector 故障转移与中继代跑选择器。
//
//  1. 宿主主号健康时始终优先主号；
//  2. 主号不合格时，保持当前仍在服务的代跑账号，避免每个请求在备用号之间抖动；
//  3. 仅当当前代跑账号也失效时，才按周重置优先级重新选举；
//  4. 主号恢复资格后立即清空代跑映射并切回主号。
type FailoverRelayAccountSelector struct {
	servingMapStore
}

func NewFailoverRelayAccountSelector() *FailoverRelayAccountSelector {
	return &FailoverRelayAccountSelector{servingMapStore: newServingMapStore()}
}

func (s *FailoverRelayAccountSelector) Strategy() model.AccountSelectionStrategy {
	return model.StrategyFailoverRelay
}

func servingKey(hostID, family string) string {
	if family == "" {
		family = "gemini"
	}
	return hostID + ":" + family
}

// splitServingKey 把 hostID:family 拆回宿主 ID 与调度分组，缺省分组为 gemini。
func splitServingKey(key string) (hostID, family string) {
	if idx := strings.Index(key, ":"); idx != -1 {
		return key[:idx], key[idx+1:]
	}
	return key, "gemini"
}

// servingMapStore 是故障转移与周重置优先策略共用的宿主代跑映射（key: hostID:family, value: servingID）。
type servingMapStore struct {
	mu      sync.Mutex
	serving map[string]string
}

func newServingMapStore() servingMapStore {
	return servingMapStore{serving: make(map[string]string)}
}

// GetServingAccount 获取宿主主号针对指定调度分组当前锁定的代跑账号 ID。
func (s *servingMapStore) GetServingAccount(hostID, family string) string {
	if hostID == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.serving[servingKey(hostID, family)]
}

// SetServingAccount 设置或清除宿主主号的代跑账号。
func (s *servingMapStore) SetServingAccount(hostID, family, servingID string) {
	if hostID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setServingAccountLocked(hostID, family, servingID)
}

func (s *servingMapStore) setServingAccountLocked(hostID, family, servingID string) {
	if hostID == "" {
		return
	}
	key := servingKey(hostID, family)
	if servingID == "" || servingID == hostID {
		delete(s.serving, key)
		return
	}
	s.serving[key] = servingID
}

// Clear 清空全部代跑映射。
func (s *servingMapStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.serving = make(map[string]string)
}

// GetServingMap 返回内部映射副本 (key: hostID:family, value: servingID)
func (s *servingMapStore) GetServingMap() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.serving)
}

// GetHostServingAccounts 返回宿主到当前代跑号的映射 (key: hostID, value: servingID)
func (s *servingMapStore) GetHostServingAccounts() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make(map[string]string)
	for k, v := range s.serving {
		hostID, _ := splitServingKey(k)
		res[hostID] = v
	}
	return res
}

// GetAllServingAccountIDs 返回当前正在承担代跑职责的所有账号 ID（去重）
func (s *servingMapStore) GetAllServingAccountIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]bool)
	var res []string
	for _, v := range s.serving {
		if v != "" && !seen[v] {
			seen[v] = true
			res = append(res, v)
		}
	}
	return res
}

// GetActiveRelayAssignments 返回结构化的代跑分配记录列表
func (s *servingMapStore) GetActiveRelayAssignments() []model.RelayServingAssignment {
	s.mu.Lock()
	defer s.mu.Unlock()
	var res []model.RelayServingAssignment
	for k, v := range s.serving {
		if v == "" {
			continue
		}
		hostID, family := splitServingKey(k)
		res = append(res, model.RelayServingAssignment{
			HostAccountID:    hostID,
			ServingAccountID: v,
			Family:           ResolveModelFamily(family),
			SchedulingGroup:  family,
		})
	}
	return res
}

// poolMember 判断账号是否仍在本次选号的账号池中。
//
// dCtx.PoolAccountIDs 由 AccountPool 在进入策略前填入全量会员 ID；调用方未提供时
// 退化为「无法证明存在」，返回 false，从而维持旧的清除映射行为——宁可抖动，
// 也不保留指向已删除账号的僵尸映射。
func poolMember(accountID string, dCtx model.AccountDecisionContext) bool {
	return slices.Contains(dCtx.PoolAccountIDs, accountID)
}

// selectTemporaryBackupLocked 在 serving 映射保持不变的前提下，为本次请求挑选一个
// 能服务当前模型的临时账号。调用方必须持有 s.mu。
//
// 与正常选举的区别：不写回 serving 映射。映射代表「本模型族的长期代跑选择」，
// 而这里只是当前模型权限带来的单次例外。
func (s *FailoverRelayAccountSelector) selectTemporaryBackupLocked(
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	family string,
) *model.AccountInfo {
	if len(accounts) == 0 {
		return nil
	}
	sorted := SortAccountsByResetPriority(accounts, quotas, family)
	return &sorted[0]
}

func (s *FailoverRelayAccountSelector) SelectAccount(
	ctx context.Context,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	if len(accounts) == 0 {
		return nil, fmt.Errorf("no candidate accounts available")
	}

	// Keep the current-serving check and election commit atomic, including across quota snapshots.
	s.mu.Lock()
	defer s.mu.Unlock()

	family := ResolveQuotaFamily(dCtx.ModelID)
	host := ResolveHostAccount(accounts, dCtx)
	hostID := ResolveHostKey(host, dCtx)

	// 1. 主号健康且在候选集中：独占优先，并清除历史代跑映射。
	if host != nil {
		if !dCtx.IsAuxiliaryTask {
			s.setServingAccountLocked(hostID, family, "")
		}
		return &model.AccountSelectionDecision{
			SelectedAccount: host,
			Strategy:        model.StrategyFailoverRelay,
			IsRelayed:       false,
			ReasonCode:      model.ReasonSelectedPrimaryHost,
			Reason:          "Selected primary host account",
		}, nil
	}

	// 2. 主号不合格但已有合格代跑账号：保持稳定，避免账号抖动。
	//
	// 这里必须区分两种「当前 serving 账号不在候选集」的原因，因为 serving 映射的
	// 粒度是模型族（hostID:family），而 accounts 已按具体模型权限过滤：
	//   - 账号已从池中移除，或已不可用 → 映射确实失效，清除后重新选举；
	//   - 账号仍在池中，只是没有本次请求模型的权限 → 映射对本族依然有效，
	//     保留映射，本次临时另选一个能服务该模型的账号，且不覆盖映射。
	// 旧实现把两者都当作「已不可用」直接清映射，导致同一模型族下不同模型交替请求时
	// （例如补全用 flash、对话用 pro）serving 映射反复横跳，破坏故障转移的稳定性
	// 与上游 Prompt Cache 亲和。
	if hostID != "" {
		if current := s.serving[servingKey(hostID, family)]; current != "" {
			for i := range accounts {
				if accounts[i].ID == current {
					return &model.AccountSelectionDecision{
						SelectedAccount: &accounts[i],
						Strategy:        model.StrategyFailoverRelay,
						IsRelayed:       true,
						ReasonCode:      model.ReasonKeepCurrentRelayServing,
						Reason:          "Keep current relay serving account",
					}, nil
				}
			}
			if poolMember(current, dCtx) {
				// 账号仍存在，仅缺本模型权限：临时另选，映射保持不变。
				if temp := s.selectTemporaryBackupLocked(accounts, quotas, family); temp != nil {
					return &model.AccountSelectionDecision{
						SelectedAccount: temp,
						Strategy:        model.StrategyFailoverRelay,
						IsRelayed:       true,
						ReasonCode:      model.ReasonTempBackupModelPermission,
						Reason:          "Temporary backup for model-scoped permission; serving mapping preserved",
					}, nil
				}
			}
			// 账号已不可用，废除旧映射。
			if !dCtx.IsAuxiliaryTask {
				s.setServingAccountLocked(hostID, family, "")
			}
		}
	}

	// 3. 主号冷却、熔断或受限时，按周重置优先级挑选备用号接力。
	sorted := SortAccountsByResetPriority(accounts, quotas, ResolveQuotaFamily(dCtx.ModelID))
	backup := &sorted[0]
	if hostID != "" && !dCtx.IsAuxiliaryTask {
		s.setServingAccountLocked(hostID, family, backup.ID)
	}

	return &model.AccountSelectionDecision{
		SelectedAccount: backup,
		Strategy:        model.StrategyFailoverRelay,
		IsRelayed:       true,
		ReasonCode:      model.ReasonPrimaryUnavailableFailover,
		Reason:          "Primary unavailable; failover relayed to optimal backup account",
	}, nil
}

func (s *FailoverRelayAccountSelector) SelectNextAfterFailure(
	ctx context.Context,
	failedAccountID string,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	family := ResolveQuotaFamily(dCtx.ModelID)

	remaining := accountsWithoutID(accounts, failedAccountID)
	if len(remaining) == 0 {
		return nil, fmt.Errorf("no candidate accounts available after failure")
	}

	host := ResolveHostAccount(remaining, dCtx)
	hostID := ResolveHostKey(host, dCtx)

	// 当前代跑账号仍可用时保持稳定。
	// 与正常选号一致：账号存在但缺本模型权限时，映射对本族仍有效，
	// 只做临时另选，不把同族其他模型的请求结果写回映射。
	preserveMapping := dCtx.ModelScopedFailure
	if hostID != "" {
		if current := s.serving[servingKey(hostID, family)]; current != "" && current != failedAccountID {
			for i := range remaining {
				if remaining[i].ID == current {
					return &model.AccountSelectionDecision{
						SelectedAccount: &remaining[i],
						Strategy:        model.StrategyFailoverRelay,
						IsRelayed:       true,
						ReasonCode:      model.ReasonKeepRelayServingAfterFailure,
						Reason:          "Keep current relay serving account after failure",
					}, nil
				}
			}
			preserveMapping = preserveMapping || poolMember(current, dCtx)
		}
	}

	// 优先从备用号中选举，全部不可用时才回退宿主主号。
	backups := make([]model.AccountInfo, 0, len(remaining))
	for _, acc := range remaining {
		if host != nil && acc.ID == host.ID {
			continue
		}
		backups = append(backups, acc)
	}
	if len(backups) > 0 {
		sorted := SortAccountsByResetPriority(backups, quotas, ResolveQuotaFamily(dCtx.ModelID))
		next := &sorted[0]
		if hostID != "" && !preserveMapping && !dCtx.IsAuxiliaryTask {
			s.setServingAccountLocked(hostID, family, next.ID)
		}
		reasonCode := model.ReasonFailoverNextBackup
		reason := "Failover relayed to next optimal backup account"
		if preserveMapping {
			reasonCode = model.ReasonFailoverNextBackupKeepMapping
			reason = "Failover relayed to next optimal backup account; serving mapping preserved"
		}
		return &model.AccountSelectionDecision{
			SelectedAccount: next,
			Strategy:        model.StrategyFailoverRelay,
			IsRelayed:       true,
			ReasonCode:      reasonCode,
			Reason:          reason,
		}, nil
	}

	if host != nil {
		if !dCtx.IsAuxiliaryTask {
			s.setServingAccountLocked(hostID, family, "")
		}
		return &model.AccountSelectionDecision{
			SelectedAccount: host,
			Strategy:        model.StrategyFailoverRelay,
			IsRelayed:       false,
			ReasonCode:      model.ReasonRestoredPrimaryAfterFailure,
			Reason:          "Restored primary host account after failure",
		}, nil
	}

	return nil, fmt.Errorf("no candidate accounts available after failure")
}
