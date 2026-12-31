package store

import (
	"errors"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// AccountTarget 只携带操作确认需要的账号身份，不持有凭据或代理配置。
type AccountTarget struct {
	ID, Email string
	AddedAt   int64
	Active    bool
}

func TargetForAccount(a model.AccountInfo) AccountTarget {
	return AccountTarget{ID: a.ID, Email: strings.TrimSpace(a.Profile.Email), AddedAt: a.AddedAt, Active: a.IsActive}
}

func (t AccountTarget) matches(a model.AccountInfo) bool {
	return a.ID == t.ID && t.AddedAt == a.AddedAt && strings.EqualFold(t.Email, strings.TrimSpace(a.Profile.Email))
}

var ErrAccountTargetChanged = errors.New("account changed after confirmation")

// DeleteAccountIfCurrent 在同一写锁内复核用户确认的身份与主账号状态，并返回真正删除的目标。
// 旧调用方仍可传 nil 按 ID 或邮箱删除，不存在时幂等返回。
func (s *AccountStore) DeleteAccountIfCurrent(idOrEmail string, expected *AccountTarget) (*AccountTarget, error) {
	var removed *AccountTarget
	err := s.mutateAccountsWithSuppression(func(old []model.AccountInfo, activeID string, tags, suppressed []string) ([]model.AccountInfo, string, []string, []string, bool, error) {
		accounts := make([]model.AccountInfo, 0, len(old))
		for _, a := range old {
			if a.ID != idOrEmail && !strings.EqualFold(strings.TrimSpace(a.Profile.Email), strings.TrimSpace(idOrEmail)) {
				accounts = append(accounts, a)
				continue
			}
			if removed != nil {
				return nil, "", nil, nil, false, fmt.Errorf("标识与多个账号匹配，拒绝删除: %s", idOrEmail)
			}
			if expected != nil && (!expected.matches(a) || a.IsActive != expected.Active) {
				return nil, "", nil, nil, false, ErrAccountTargetChanged
			}
			removed = new(TargetForAccount(a))
		}
		if removed == nil {
			if expected != nil {
				return nil, "", nil, nil, false, ErrAccountTargetChanged
			}
			return nil, "", nil, nil, false, nil
		}
		nextActiveID, _ := normalizeActiveAccount(accounts, activeID)
		return accounts, nextActiveID, tags, addSuppressedEmails(suppressed, removed.Email), true, nil
	})
	if err != nil {
		return nil, err
	}
	if removed != nil {
		_ = s.deleteQuotaSnapshots(removed.ID)
	}
	return removed, nil
}
