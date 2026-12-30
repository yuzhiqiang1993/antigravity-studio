package store

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func hasAuthoritativeTierEvidence(snapshot model.AccountQuotaSnapshot) bool {
	if snapshot.IsError {
		return false
	}
	if strings.TrimSpace(snapshot.PaidTierID) != "" {
		return true
	}
	return strings.TrimSpace(snapshot.CurrentTierID) != "" && !snapshot.IsForbidden
}

func normalizeProfileTier(raw model.AccountTier) model.AccountTier {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case model.TierUltra:
		return model.TierUltra
	case model.TierEnterprise:
		return model.TierEnterprise
	case model.TierFree:
		return model.TierFree
	case model.TierPro:
		return model.TierPro
	default:
		return ""
	}
}

func resolveProfileTierAndPlan(existing model.AccountProfile, snapshot model.AccountQuotaSnapshot) (model.AccountTier, *string, bool) {
	if !hasAuthoritativeTierEvidence(snapshot) {
		return existing.Tier, existing.PlanName, false
	}
	nextTier := normalizeProfileTier(snapshot.Tier)
	if nextTier == "" {
		return existing.Tier, existing.PlanName, false
	}

	nextPlan := existing.PlanName
	if paidName := strings.TrimSpace(snapshot.PaidTierName); paidName != "" {
		nextPlan = &paidName
	} else if snapshot.TierName != nil {
		tierName := strings.TrimSpace(*snapshot.TierName)
		if tierName != "" && !strings.EqualFold(tierName, "Antigravity") {
			nextPlan = &tierName
		} else if nextTier != existing.Tier {
			nextPlan = nil
		}
	} else if nextTier != existing.Tier {
		nextPlan = nil
	}

	if nextTier == existing.Tier && sameOptionalString(nextPlan, existing.PlanName) {
		return existing.Tier, existing.PlanName, false
	}
	return nextTier, nextPlan, true
}

func sameOptionalString(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return strings.TrimSpace(*a) == strings.TrimSpace(*b)
}

func (s *AccountStore) reconcileAccountTiersFromQuotasInMemory() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	anyChanged := false
	for i := range s.accounts {
		snap, ok := s.quotas[s.accounts[i].ID]
		if !ok {
			continue
		}
		if nextTier, nextPlan, changed := resolveProfileTierAndPlan(s.accounts[i].Profile, snap); changed {
			s.accounts[i].Profile.Tier = nextTier
			s.accounts[i].Profile.PlanName = nextPlan
			anyChanged = true
		}
	}
	if anyChanged {
		s.snapshotRev++
	}
}

// SyncAccountTierFromQuota 将有效配额快照中的权威订阅层级与计划名称同步回账号资料。
// 无变化时零磁盘 I/O；仅在层级或套餐名称确实变更时原子持久化并返回 true。
func (s *AccountStore) SyncAccountTierFromQuota(accountID string, snapshot model.AccountQuotaSnapshot) (bool, error) {
	if s == nil || strings.TrimSpace(accountID) == "" || !hasAuthoritativeTierEvidence(snapshot) {
		return false, nil
	}
	s.mu.RLock()
	idx := findAccountIndex(s.accounts, accountID, accountLookupByID)
	unchanged := idx < 0
	if idx >= 0 {
		_, _, changed := resolveProfileTierAndPlan(s.accounts[idx].Profile, snapshot)
		unchanged = !changed
	}
	s.mu.RUnlock()
	if unchanged {
		return false, nil
	}

	mutated := false
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		pos := findAccountIndex(accounts, accountID, accountLookupByID)
		if pos < 0 {
			return nil, "", nil, false, nil
		}
		nextTier, nextPlan, changed := resolveProfileTierAndPlan(accounts[pos].Profile, snapshot)
		if !changed {
			return nil, "", nil, false, nil
		}
		accounts[pos].Profile.Tier = nextTier
		accounts[pos].Profile.PlanName = nextPlan
		mutated = true
		return accounts, activeID, customTags, true, nil
	})
	return mutated, err
}
