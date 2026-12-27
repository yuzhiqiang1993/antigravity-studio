package store

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ClearRevokedTokensIfUnchanged 在凭据仍与撤销前快照一致时原子清空本机令牌，
// 并将非封禁账号标记为 EXPIRED，避免并发下刚完成的新授权被旧撤销流程抹除。
func (s *AccountStore) ClearRevokedTokensIfUnchanged(accountID string, expected model.OAuthTokens, errorMessage string) (bool, error) {
	if strings.TrimSpace(accountID) == "" {
		return false, fmt.Errorf("account not found: %s", accountID)
	}
	cleared := false
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, accountID, accountLookupByID)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("account not found: %s", accountID)
		}
		if !reflect.DeepEqual(accounts[idx].Tokens, expected) {
			return nil, "", nil, false, nil
		}
		cleared = true
		emptyTokens := model.OAuthTokens{}
		msg := strings.TrimSpace(errorMessage)
		var nextErr *string
		if msg != "" {
			nextErr = &msg
		}
		suspended := accounts[idx].IsSuspended()
		sameTokens := reflect.DeepEqual(accounts[idx].Tokens, emptyTokens)
		sameStatus := suspended || (accounts[idx].Status == model.AccountStatusExpired && reflect.DeepEqual(accounts[idx].LastErrorMessage, nextErr))
		if sameTokens && sameStatus {
			return nil, "", nil, false, nil
		}
		accounts[idx].Tokens = emptyTokens
		if !suspended {
			accounts[idx].Status = model.AccountStatusExpired
			accounts[idx].LastErrorMessage = nextErr
		}
		return accounts, activeID, customTags, true, nil
	})
	if err != nil {
		return false, err
	}
	return cleared, nil
}
