package store

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// GetCustomTags 获取用户自定义分类标签
func (s *AccountStore) GetCustomTags() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.customTags) == 0 {
		return []string{}
	}
	return slices.Clone(s.customTags)
}

func dedupTrimmedTags(groups ...[]string) []string {
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	result := make([]string, 0, total)
	seen := make(map[string]bool, total)
	for _, group := range groups {
		for _, tag := range group {
			tag = strings.TrimSpace(tag)
			if tag == "" || seen[tag] {
				continue
			}
			seen[tag] = true
			result = append(result, tag)
		}
	}
	return result
}

// SetCustomTags 更新用户自定义标签
func (s *AccountStore) SetCustomTags(tags []string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, _ []string) ([]model.AccountInfo, string, []string, bool, error) {
		return accounts, activeID, dedupTrimmedTags(tags), true, nil
	})
}

// UpdateAccountTags 原子更新账号标签/备注，并把新标签并入全局标签库。
func (s *AccountStore) UpdateAccountTags(id string, tags []string, note string) error {
	return s.updateAccountLabels(id, &tags, &note, nil, nil)
}

// UpdateConfirmedAccountNote 在账号写锁内确认身份和备注。nil 标签表示只改备注，非 nil 空列表明确清空标签。
func (s *AccountStore) UpdateConfirmedAccountNote(id, email, expected, next string, tags []string) error {
	var patch *[]string
	if tags != nil {
		patch = &tags
	}
	return s.updateAccountLabels(id, patch, &next, &email, &expected)
}

// PatchAccountLabels 在写锁内核对账号身份。未指定的标签或备注保留最新值。
func (s *AccountStore) PatchAccountLabels(id, email string, tags *[]string, note *string) error {
	return s.updateAccountLabels(id, tags, note, &email, nil)
}

func (s *AccountStore) updateAccountLabels(id string, tags *[]string, note, email, expected *string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		lookup := accountLookupByIDOrTrimmedEmail
		if email != nil {
			lookup = accountLookupByID
		}
		index := findAccountIndex(accounts, id, lookup)
		if index < 0 {
			return nil, "", nil, false, fmt.Errorf("account not found: %s", id)
		}
		if (email != nil && !strings.EqualFold(accounts[index].Profile.Email, *email)) ||
			(expected != nil && model.StringOrEmpty(accounts[index].CustomNote) != *expected) {
			return nil, "", nil, false, fmt.Errorf("账号或备注已变更，请重新检查")
		}
		if tags != nil {
			accounts[index].Tags = dedupTrimmedTags(*tags)
			customTags = dedupTrimmedTags(customTags, accounts[index].Tags)
		}
		if note != nil {
			accounts[index].CustomNote = nil
			if trimmed := strings.TrimSpace(*note); trimmed != "" {
				accounts[index].CustomNote = &trimmed
			}
		}

		return accounts, activeID, customTags, true, nil
	})
}

// BatchUpdateAccountTags 仅对身份仍匹配的账号增删标签。基于写锁内的当前值，一次落盘，不改备注。
func (s *AccountStore) BatchUpdateAccountTags(confirmed map[string]string, tags []string, remove bool) (int, error) {
	delta := dedupTrimmedTags(tags)
	changed := 0
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		for i := range accounts {
			a := &accounts[i]
			if email, ok := confirmed[a.ID]; !ok || !strings.EqualFold(email, a.Profile.Email) {
				continue
			}
			next := a.Tags
			if remove {
				next = slices.DeleteFunc(next, func(tag string) bool { return slices.Contains(delta, tag) })
			} else {
				next = dedupTrimmedTags(next, delta)
			}
			if !slices.Equal(a.Tags, next) {
				a.Tags = next
				changed++
			}
		}
		if !remove && changed > 0 {
			customTags = dedupTrimmedTags(customTags, delta)
		}
		return accounts, activeID, customTags, changed > 0, nil
	})
	if err != nil {
		return 0, err
	}
	return changed, nil
}

// CreateCustomTag 创建全局自定义标签
func (s *AccountStore) CreateCustomTag(tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		if slices.Contains(customTags, tag) {
			return nil, "", nil, false, nil
		}
		nextTags := append(append([]string{}, customTags...), tag)
		return accounts, activeID, nextTags, true, nil
	})
}

// RenameCustomTag 重命名全局自定义标签并级联更新所有引用该标签的账号
func (s *AccountStore) RenameCustomTag(oldTag, newTag string) error {
	oldTag = strings.TrimSpace(oldTag)
	newTag = strings.TrimSpace(newTag)
	if oldTag == "" || newTag == "" || oldTag == newTag {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		// 1. 更新全局标签库
		updatedTags := make([]string, 0, len(customTags))
		found := false
		for _, t := range customTags {
			if t == oldTag {
				updatedTags = append(updatedTags, newTag)
				found = true
			} else if t == newTag {
				// 避免重复
			} else {
				updatedTags = append(updatedTags, t)
			}
		}
		if !found {
			updatedTags = append(updatedTags, newTag)
		}

		// 2. 级联更新账号中的标签
		for i := range accounts {
			hasOld := false
			newAccTags := make([]string, 0, len(accounts[i].Tags))
			for _, t := range accounts[i].Tags {
				if t == oldTag {
					hasOld = true
					newAccTags = append(newAccTags, newTag)
				} else {
					newAccTags = append(newAccTags, t)
				}
			}
			if hasOld {
				accounts[i].Tags = newAccTags
			}
		}
		return accounts, activeID, updatedTags, true, nil
	})
}

// DeleteCustomTag 删除全局自定义标签并级联从所有账号中移除
func (s *AccountStore) DeleteCustomTag(tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		// 1. 从全局库移除
		updatedTags := make([]string, 0, len(customTags))
		for _, t := range customTags {
			if t != tag {
				updatedTags = append(updatedTags, t)
			}
		}

		// 2. 级联从所有账号中移除该标签
		for i := range accounts {
			newAccTags := make([]string, 0, len(accounts[i].Tags))
			for _, t := range accounts[i].Tags {
				if t != tag {
					newAccTags = append(newAccTags, t)
				}
			}
			accounts[i].Tags = newAccTags
		}
		return accounts, activeID, updatedTags, true, nil
	})
}

// UpdateAccountNote 更新指定账号的自定义备注（对齐 AccountStore.updateAccountNote）。
// note 传空或空串时清除备注。
func (s *AccountStore) UpdateAccountNote(idOrEmail string, note string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		targetIdx := findAccountIndex(accounts, idOrEmail, accountLookupByIDOrTrimmedEmail)
		if targetIdx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", idOrEmail)
		}

		trimmed := strings.TrimSpace(note)
		if trimmed == "" {
			accounts[targetIdx].CustomNote = nil
		} else {
			accounts[targetIdx].CustomNote = &trimmed
		}
		return accounts, activeID, customTags, true, nil
	})
}
