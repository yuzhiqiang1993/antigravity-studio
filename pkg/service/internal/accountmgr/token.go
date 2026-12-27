package accountmgr

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	revokeTokenTimeout       = 20 * time.Second
	revokedCredentialMessage = "OAuth token revoked"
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
	refreshed, err := s.OAuth.RefreshAccessTokenContext(ctx, refreshToken, acc, s.Clients)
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
			committed, saveErr = s.Accounts.RefreshAccessTokenIfPresent(acc.ID, refreshToken, refreshed)
		} else {
			committed, saveErr = s.Accounts.UpdateAccessTokenIfPresent(acc.ID, refreshToken, refreshed)
		}
		if saveErr == nil && committed && s.Events != nil {
			s.Events.EmitAccountListChanged(s.Accounts.AccountsSnapshotReadOnly())
		}
	}
	return refreshed.AccessToken, nil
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

// RevokeAccountRefreshToken 调用 Google OAuth 2.0 撤销端点移除该账号的反重力授权，
// 使该账号所有历史签发的 Refresh Token 失效；仅在远程确认撤销或令牌已无效时清空本机旧凭据。
func (s *Service) RevokeAccountRefreshToken(accountID string) (*model.RevokeRefreshTokenResult, error) {
	if s.Accounts == nil {
		return nil, fmt.Errorf("账号存储未初始化")
	}
	baseCtx := context.Background()
	if s.Tasks != nil {
		baseCtx = s.Tasks.OperationContext()
	}
	ctx, cancel := context.WithTimeout(baseCtx, revokeTokenTimeout)
	defer cancel()

	acc, err := s.Accounts.GetAccount(ctx, accountID)
	if err != nil || acc == nil || acc.ID != accountID {
		return nil, fmt.Errorf("目标账号不存在")
	}

	candidates := revokeTokenCandidates(acc.Tokens)
	status := model.RevokeRefreshTokenNoLocalToken
	remoteRevoked := false
	if len(candidates) > 0 {
		if s.OAuth == nil {
			return nil, fmt.Errorf("OAuth 服务未初始化")
		}
		status = model.RevokeRefreshTokenAlreadyInvalid
		for _, tok := range candidates {
			outcome, err := s.OAuth.RevokeTokenContext(ctx, tok, acc, s.Clients)
			if err != nil {
				return nil, err
			}
			if outcome == auth.TokenRevokeSuccess {
				status = model.RevokeRefreshTokenRevoked
				remoteRevoked = true
				break
			}
		}
	}

	cleared, err := s.Accounts.ClearRevokedTokensIfUnchanged(acc.ID, acc.Tokens, revokedCredentialMessage)
	if err != nil {
		return nil, err
	}
	if cleared {
		s.notifyAccountRevoked(acc.ID)
	}
	return &model.RevokeRefreshTokenResult{
		Status:        status,
		RemoteRevoked: remoteRevoked,
		LocalCleared:  cleared,
	}, nil
}

func revokeTokenCandidates(tokens model.OAuthTokens) []string {
	var list []string
	rt := strings.TrimSpace(tokens.RefreshToken)
	if rt != "" {
		list = append(list, rt)
	}
	at := strings.TrimSpace(tokens.AccessToken)
	if at != "" && !strings.HasPrefix(at, "host:") && at != rt {
		list = append(list, at)
	}
	return list
}

func (s *Service) notifyAccountRevoked(accountID string) {
	if s.Pool != nil {
		if sticky := s.Pool.GetStickySelector(); sticky != nil {
			sticky.InvalidateAccount(accountID)
		}
		s.Pool.CheckAndRestoreHostRelay()
		s.Pool.ScheduleRuntimeStateSave()
	}
	if s.EnforceRelay != nil {
		s.EnforceRelay()
	}
	if s.Quotas != nil {
		s.Quotas.EmitQuotaRefreshState(accountID)
	}
	s.emitStoreChanged()
}
