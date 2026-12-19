package accountmgr

import (
	"context"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// RefreshToken 用 refreshToken 换取新的 accessToken，并回写到账号存储（同步刷新 LastRefreshedAt）。
//
// 供配额刷新、`SyncOfficialModels` 与唤醒链路的 401 自动续期复用。
func (s *Service) RefreshToken(ctx context.Context, refreshToken string) (string, error) {
	return s.refreshToken(ctx, refreshToken, true)
}

// refreshDebugToken 专供开发者账号接口调试：仅原地刷新 AccessToken 与过期时间，不触碰元数据时间戳。
func (s *Service) refreshDebugToken(ctx context.Context, refreshToken string) (string, error) {
	return s.refreshToken(ctx, refreshToken, false)
}

func (s *Service) refreshToken(ctx context.Context, refreshToken string, touchLastRefreshed bool) (string, error) {
	var acc *model.AccountInfo
	if s.Accounts != nil {
		for _, a := range s.Accounts.AccountsSnapshotReadOnly() {
			if a.Tokens.RefreshToken == refreshToken {
				copyA := store.SnapshotAccount(a)
				acc = &copyA
				break
			}
		}
	}
	accessToken, expiresAt, err := s.OAuth.RefreshAccessTokenContext(ctx, refreshToken, acc, s.Clients)
	if err != nil {
		return "", err
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	// 仅在账号仍存在且 RefreshToken 未变更时原地更新，避免删号并发下复活已删除账号。
	if s.Accounts != nil && acc != nil {
		var (
			committed bool
			saveErr   error
		)
		if touchLastRefreshed {
			committed, saveErr = s.Accounts.RefreshAccessTokenIfPresent(acc.ID, refreshToken, accessToken, expiresAt)
		} else {
			committed, saveErr = s.Accounts.UpdateAccessTokenIfPresent(acc.ID, refreshToken, accessToken, expiresAt)
		}
		if saveErr == nil && committed && s.Events != nil {
			s.Events.EmitAccountListChanged(s.Accounts.AccountsSnapshotReadOnly())
		}
	}
	return accessToken, nil
}

// GetAccountToken 仅在用户明确复制凭据时读取指定账号的 Token，不通过列表或事件下发。
func (s *Service) GetAccountToken(accountID string) (string, error) {
	for _, account := range s.Accounts.AccountsSnapshotReadOnly() {
		if account.ID != accountID {
			continue
		}
		if token := strings.TrimSpace(account.Tokens.RefreshToken); token != "" {
			return token, nil
		}
		if pool.HasUsableCredential(account) {
			return strings.TrimSpace(account.Tokens.AccessToken), nil
		}
		return "", fmt.Errorf("该账号暂无有效 Token")
	}
	return "", fmt.Errorf("account not found: %s", accountID)
}
