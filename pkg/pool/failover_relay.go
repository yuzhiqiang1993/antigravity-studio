package pool

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// FailoverRelayAccountSelector 故障转移与中继代跑选择器。
//
// 与 CMP 对齐的核心语义：
//  1. 宿主主号健康时始终优先主号；
//  2. 主号不合格时，保持当前仍在服务的代跑账号，避免每个请求在备用号之间抖动；
//  3. 仅当当前代跑账号也失效时，才按周重置优先级重新选举；
//  4. 主号恢复资格后立即清空代跑映射并切回主号。
type FailoverRelayAccountSelector struct {
	mu      sync.Mutex
	serving map[string]string // key: hostID + ":" + family, value: servingAccountID
}

func NewFailoverRelayAccountSelector() *FailoverRelayAccountSelector {
	return &FailoverRelayAccountSelector{
		serving: make(map[string]string),
	}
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

// GetServingAccount 获取宿主主号针对指定模型族当前锁定的代跑账号 ID。
func (s *FailoverRelayAccountSelector) GetServingAccount(hostID, family string) string {
	if hostID == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.serving[servingKey(hostID, family)]
}

// SetServingAccount 设置或清除宿主主号的代跑账号。
func (s *FailoverRelayAccountSelector) SetServingAccount(hostID, family, servingID string) {
	if hostID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setServingAccountLocked(hostID, family, servingID)
}

func (s *FailoverRelayAccountSelector) setServingAccountLocked(hostID, family, servingID string) {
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
func (s *FailoverRelayAccountSelector) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.serving = make(map[string]string)
}

// GetServingMap 返回内部映射副本 (key: hostID:family, value: servingID)
func (s *FailoverRelayAccountSelector) GetServingMap() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make(map[string]string, len(s.serving))
	for k, v := range s.serving {
		res[k] = v
	}
	return res
}

// GetHostServingAccounts 返回宿主到当前代跑号的映射 (key: hostID, value: servingID)
func (s *FailoverRelayAccountSelector) GetHostServingAccounts() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make(map[string]string)
	for k, v := range s.serving {
		hostID := k
		if idx := strings.Index(k, ":"); idx != -1 {
			hostID = k[:idx]
		}
		res[hostID] = v
	}
	return res
}

// GetAllServingAccountIDs 返回当前正在承担代跑职责的所有账号 ID（去重）
func (s *FailoverRelayAccountSelector) GetAllServingAccountIDs() []string {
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
func (s *FailoverRelayAccountSelector) GetActiveRelayAssignments() []model.RelayServingAssignment {
	s.mu.Lock()
	defer s.mu.Unlock()
	var res []model.RelayServingAssignment
	for k, v := range s.serving {
		if v == "" {
			continue
		}
		hostID := k
		family := "gemini"
		if idx := strings.Index(k, ":"); idx != -1 {
			hostID = k[:idx]
			family = k[idx+1:]
		}
		res = append(res, model.RelayServingAssignment{
			HostAccountID:    hostID,
			ServingAccountID: v,
			Family:           ResolveModelFamily(family),
			SchedulingGroup:  family,
		})
	}
	return res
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
		s.setServingAccountLocked(hostID, family, "")
		return &model.AccountSelectionDecision{
			SelectedAccount: host,
			Strategy:        model.StrategyFailoverRelay,
			IsRelayed:       false,
			Reason:          "Selected primary host account",
		}, nil
	}

	// 2. 主号不合格但已有合格代跑账号：保持稳定，避免账号抖动。
	if hostID != "" {
		if current := s.serving[servingKey(hostID, family)]; current != "" {
			for i := range accounts {
				if accounts[i].ID == current {
					return &model.AccountSelectionDecision{
						SelectedAccount: &accounts[i],
						Strategy:        model.StrategyFailoverRelay,
						IsRelayed:       true,
						Reason:          "Keep current relay serving account",
					}, nil
				}
			}
			// 当前代跑账号已不可用，废除旧映射。
			s.setServingAccountLocked(hostID, family, "")
		}
	}

	// 3. 主号冷却、熔断或受限时，按周重置优先级挑选备用号接力。
	sorted := SortAccountsByResetPriority(accounts, quotas, ResolveQuotaFamily(dCtx.ModelID))
	backup := &sorted[0]
	if hostID != "" {
		s.setServingAccountLocked(hostID, family, backup.ID)
	}

	return &model.AccountSelectionDecision{
		SelectedAccount: backup,
		Strategy:        model.StrategyFailoverRelay,
		IsRelayed:       true,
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

	remaining := make([]model.AccountInfo, 0, len(accounts))
	for _, a := range accounts {
		if a.ID != failedAccountID {
			remaining = append(remaining, a)
		}
	}
	if len(remaining) == 0 {
		return nil, fmt.Errorf("no candidate accounts available after failure")
	}

	host := ResolveHostAccount(remaining, dCtx)
	hostID := ResolveHostKey(host, dCtx)

	// 当前代跑账号仍可用时保持稳定。
	if hostID != "" {
		if current := s.serving[servingKey(hostID, family)]; current != "" && current != failedAccountID {
			for i := range remaining {
				if remaining[i].ID == current {
					return &model.AccountSelectionDecision{
						SelectedAccount: &remaining[i],
						Strategy:        model.StrategyFailoverRelay,
						IsRelayed:       true,
						Reason:          "Keep current relay serving account after failure",
					}, nil
				}
			}
		}
	}

	// 与 CMP 一致：优先从备用号中选举，全部不可用时才回退宿主主号。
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
		if hostID != "" {
			s.setServingAccountLocked(hostID, family, next.ID)
		}
		return &model.AccountSelectionDecision{
			SelectedAccount: next,
			Strategy:        model.StrategyFailoverRelay,
			IsRelayed:       true,
			Reason:          "Failover relayed to next optimal backup account",
		}, nil
	}

	if host != nil {
		s.setServingAccountLocked(hostID, family, "")
		return &model.AccountSelectionDecision{
			SelectedAccount: host,
			Strategy:        model.StrategyFailoverRelay,
			IsRelayed:       false,
			Reason:          "Restored primary host account after failure",
		}, nil
	}

	return nil, fmt.Errorf("no candidate accounts available after failure")
}
