package store

import (
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// isAccountConfirmedSuspendedLocked 检查账号或已持久化快照是否携带已确认的 ToS 封禁记录。
// 调用方必须至少持有 s.mu 的读锁。
func (s *AccountStore) isAccountConfirmedSuspendedLocked(acc model.AccountInfo) bool {
	return s.suspendedErrorMessageLocked(acc) != nil
}

// suspendedErrorMessageLocked 返回账号或已持久化快照中的服务封禁错误信息（无封禁记录返回 nil）。
// 调用方必须至少持有 s.mu 的读锁。
func (s *AccountStore) suspendedErrorMessageLocked(acc model.AccountInfo) *string {
	if acc.IsSuspended() {
		msg := *acc.LastErrorMessage
		return &msg
	}
	snap, ok := s.quotas[acc.ID]
	if ok && snap.IsForbidden && snap.ErrorMessage != nil && model.IsAccountSuspendedMessage(*snap.ErrorMessage) {
		msg := *snap.ErrorMessage
		return &msg
	}
	return nil
}

// syncSuspendedQuotaSnapshot 在账号因 ToS 封禁被标为 ERROR 时，同步将配额快照收口为 IsForbidden=true，
// 保留原有订阅层级与金色 Pro 历史证据并清空模型与分组配额，避免卡片继续展示旧的满额进度条。
func (s *AccountStore) syncSuspendedQuotaSnapshot(accountID, email, fatalErr string) {
	if s == nil || accountID == "" || !model.IsAccountSuspendedMessage(fatalErr) {
		return
	}
	existing, hasExisting := s.GetQuotaSnapshot(accountID)
	if hasExisting && existing.IsForbidden && !existing.IsError &&
		len(existing.Models) == 0 && len(existing.Groups) == 0 &&
		existing.ErrorMessage != nil && *existing.ErrorMessage == fatalErr {
		return
	}

	msg := fatalErr
	snapshot := model.AccountQuotaSnapshot{
		AccountID:    accountID,
		Email:        email,
		FetchedAt:    time.Now().UnixMilli(),
		Models:       []model.ModelQuotaInfo{},
		Groups:       []model.QuotaGroup{},
		IsForbidden:  true,
		IsError:      false,
		ErrorMessage: &msg,
	}
	if hasExisting {
		snapshot.TierName = existing.TierName
		snapshot.Tier = existing.Tier
		snapshot.IsPro = existing.IsPro
		snapshot.CurrentTierID = existing.CurrentTierID
		snapshot.PaidTierID = existing.PaidTierID
		snapshot.PaidTierName = existing.PaidTierName
		snapshot.ProChannelTier = existing.ProChannelTier
		snapshot.HasAdvancedModelsCohort = existing.HasAdvancedModelsCohort || existing.DetectAdvancedModelsCohort()
		snapshot.AICredits = existing.AICredits
		if snapshot.Email == "" {
			snapshot.Email = existing.Email
		}
	}
	_ = s.SaveQuotaSnapshot(accountID, snapshot)
}
