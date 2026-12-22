package account

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// SyncHostAuthorization 仅允许用户修复已确认缺少权限的账号。宿主本地记录只用于筛选候选，
// 账号归属和实际授权以同一次 Google 换票及用户资料查询为准。
func (s *HostAccountSyncService) SyncHostAuthorization(ctx context.Context, accountID string, oauth *auth.OAuthFlowManager) error {
	if s == nil || s.accountStore == nil || s.credentials == nil || oauth == nil {
		return errors.New("宿主授权同步服务未初始化")
	}
	if err := s.lockSync(ctx); err != nil {
		return err
	}
	defer s.syncMu.Unlock()
	s.mu.Lock()
	blocked := s.syncBlockedErr
	s.mu.Unlock()
	if blocked != nil {
		return blocked
	}
	account, err := s.accountStore.GetAccount(ctx, accountID)
	if err != nil || account.ID != accountID || !NeedsAICodeReauth(*account) {
		return errors.New("账号不存在或无需补授权")
	}
	var candidates []string
	lock := s.credentials.switches.newLock("")
	if err := lock.WithLockContext(ctx, "antigravity-studio", func() error {
		candidates = s.credentials.personalHostGrants(ctx, *account)
		return ctx.Err()
	}); err != nil {
		return err
	}
	for _, candidate := range candidates {
		verified, valid := oauth.VerifyHostAuthorization(ctx, account, candidate)
		if err := ctx.Err(); err != nil {
			return err
		}
		if !valid {
			continue
		}
		committed, err := s.accountStore.UpdateTokensIfUnchanged(account.ID, account.Tokens, verified)
		if err != nil {
			return err
		}
		if !committed {
			return errors.New("账号授权已变化，请重试")
		}
		return nil
	}
	return errors.New("未能验证此账号的宿主授权，请在 Studio 重新登录")
}

func (c *SystemCredentials) personalHostGrants(ctx context.Context, account model.AccountInfo) []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	slot, err := activeCredentialSlot(home)
	if err != nil || slot != personalSlot {
		return nil
	}
	email := strings.TrimSpace(account.Profile.Email)
	var candidates []string
	add := func(refresh string) {
		refresh = strings.TrimSpace(refresh)
		if refresh != "" && refresh != strings.TrimSpace(account.Tokens.RefreshToken) && !slices.Contains(candidates, refresh) {
			candidates = append(candidates, refresh)
		}
	}
	if !forceFileTokenStorage() && c.store != nil {
		snap, err := c.readSystemCredential(ctx, slot)
		if snap != nil {
			defer snap.Clear()
		}
		if err == nil && snap != nil && snap.Existed {
			root := decodeSystemCredential(snap.OriginalBytes)
			owner, _, refresh, _ := systemCredentialFields(root)
			unified, _ := root.Bool("unified")
			if !unified && strings.EqualFold(strings.TrimSpace(owner), email) {
				add(refresh)
			}
		}
	}
	add(findAvailableRefreshToken(email))
	if tokens := findStateDbOAuthTokens(ctx, email); tokens != nil && switchCredentialSlot(model.AccountInfo{Tokens: *tokens}) == personalSlot {
		add(tokens.RefreshToken)
	}
	return candidates
}
