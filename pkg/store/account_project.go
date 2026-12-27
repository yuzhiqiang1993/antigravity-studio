package store

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 整表保存可以替换本地 ID 的归属，但不能把旧账号或备份中的 project 带给新身份。
func replacementAccountSnapshot(old, incoming []model.AccountInfo) ([]model.AccountInfo, error) {
	local := make(map[string]int, len(old))
	for i := range old {
		local[old[i].ID] = i
	}
	next := snapshotAccountList(incoming)
	seen := make(map[string]bool, len(next))
	for i, a := range next {
		if a.ID != "" && seen[a.ID] {
			return nil, fmt.Errorf("账号 ID 不唯一: %s", a.ID)
		}
		seen[a.ID] = true
		next[i].CloudCodeProjectID = ""
		if idx, ok := local[a.ID]; ok && strings.EqualFold(strings.TrimSpace(old[idx].Profile.Email), strings.TrimSpace(a.Profile.Email)) {
			next[i].CloudCodeProjectID = old[idx].CloudCodeProjectID
			next[i].Disabled = old[idx].Disabled
		}
	}
	return next, nil
}

// GetCloudCodeProjectID 只读取原查询身份的已提交项目，不按邮箱或 ID 单独兜底。
func (s *AccountStore) GetCloudCodeProjectID(account model.AccountInfo) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx, err := projectAccountIndex(s.accounts, account)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(s.accounts[idx].CloudCodeProjectID), nil
}

// UpdateCloudCodeProjectID 只提交原快照仍有效的观测；同一结果可由多个调用方幂等补写。
func (s *AccountStore) UpdateCloudCodeProjectID(account model.AccountInfo, projectID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return fmt.Errorf("无法写回空项目")
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx, err := projectAccountIndex(accounts, account)
		if err != nil {
			return nil, "", nil, false, err
		}
		current := strings.TrimSpace(accounts[idx].CloudCodeProjectID)
		if current == projectID {
			return nil, "", nil, false, nil
		}
		if current != strings.TrimSpace(account.CloudCodeProjectID) {
			return nil, "", nil, false, fmt.Errorf("账号 %s 的项目已改变，拒绝过时的查询结果", account.ID)
		}
		accounts[idx].CloudCodeProjectID = projectID
		return accounts, activeID, customTags, true, nil
	})
}

func projectAccountIndex(accounts []model.AccountInfo, account model.AccountInfo) (int, error) {
	idx := findAccountIndex(accounts, account.ID, accountLookupByID)
	if strings.TrimSpace(account.ID) == "" || idx < 0 {
		return -1, fmt.Errorf("account not found: %s", account.ID)
	}
	if findAccountIndex(accounts[idx+1:], account.ID, accountLookupByID) >= 0 {
		return -1, fmt.Errorf("账号 ID 不唯一: %s", account.ID)
	}
	email := strings.TrimSpace(account.Profile.Email)
	if email == "" || !strings.EqualFold(strings.TrimSpace(accounts[idx].Profile.Email), email) {
		return -1, fmt.Errorf("账号 %s 与项目查询身份不符", account.ID)
	}
	return idx, nil
}

var (
	legacySyntheticProjectAdjectives = map[string]struct{}{
		"amber": {}, "autumn": {}, "bamboo": {}, "bright": {}, "calm": {}, "cedar": {}, "clear": {}, "cobalt": {},
		"coral": {}, "cosmic": {}, "gentle": {}, "golden": {}, "lunar": {}, "misty": {}, "quiet": {}, "velvet": {},
	}
	legacySyntheticProjectNouns = map[string]struct{}{
		"aurora": {}, "beacon": {}, "breeze": {}, "canyon": {}, "comet": {}, "falcon": {}, "forest": {}, "glacier": {},
		"harbor": {}, "horizon": {}, "meadow": {}, "orbit": {}, "prism": {}, "river": {}, "summit": {}, "zephyr": {},
	}
)

// isLegacySyntheticCloudCodeProjectID 仅精确匹配历史版本生成的 16x16 词表三段式假项目 ID，
// 供加载账号文件时一次性清理，避免历史假项目继续作为缓存跳过 loadCodeAssist。
func isLegacySyntheticCloudCodeProjectID(projectID string) bool {
	parts := strings.Split(strings.TrimSpace(projectID), "-")
	if len(parts) != 3 || len(parts[2]) != 5 {
		return false
	}
	if _, ok := legacySyntheticProjectAdjectives[parts[0]]; !ok {
		return false
	}
	if _, ok := legacySyntheticProjectNouns[parts[1]]; !ok {
		return false
	}
	for i := 0; i < len(parts[2]); i++ {
		c := parts[2][i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func clearLegacySyntheticProjectIDs(accounts []model.AccountInfo) bool {
	cleared := false
	for i := range accounts {
		if isLegacySyntheticCloudCodeProjectID(accounts[i].CloudCodeProjectID) {
			accounts[i].CloudCodeProjectID = ""
			cleared = true
		}
	}
	return cleared
}
