package accountmgr

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const defaultOAuthWaitSeconds = 120

// StartGoogleOAuth 启动本地回调监听并生成 Google 授权 URL
func (s *Service) StartGoogleOAuth(openBrowser bool) (*auth.OAuthURLResponse, error) {
	return s.OAuth.StartOAuthFlow(openBrowser)
}

// StartAccountReauthorization 补授权始终使用仓储中的真实邮箱和账号专属代理。
func (s *Service) StartAccountReauthorization(accountID string, openBrowser bool) (*auth.OAuthURLResponse, error) {
	account, err := s.Accounts.GetAccount(s.Tasks.OperationContext(), accountID)
	if err != nil || account.ID != accountID || !model.IsValidAccountEmail(account.Profile.Email) {
		return nil, fmt.Errorf("目标账号不存在")
	}
	return s.OAuth.StartOAuthFlowForAccount(openBrowser, account)
}

// CancelOAuthFlow 取消当前正在进行的 Google OAuth 流程
func (s *Service) CancelOAuthFlow() {
	s.OAuth.CancelAuthorization()
}

// WaitForOAuthResult 供前端显式挂起等待 OAuth 结果
func (s *Service) WaitForOAuthResult(timeoutSeconds int) (*model.AccountInfo, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = defaultOAuthWaitSeconds
	}
	acc, err := s.OAuth.WaitForOAuthResult(time.Duration(timeoutSeconds) * time.Second)
	if err != nil {
		return nil, err
	}
	return s.commitSignIn(acc)
}

func (s *Service) commitSignIn(acc *model.AccountInfo) (*model.AccountInfo, error) {
	if acc == nil {
		return nil, nil
	}
	if err := s.Accounts.ImportAuthenticatedAccount(*acc); err != nil {
		return nil, err
	}
	// 按邮箱合并后，本机 ID 和主账号状态可能与换票结果不同。
	acc = s.Accounts.GetAccountByEmail(acc.Profile.Email)
	if acc == nil {
		return nil, fmt.Errorf("登录的账号已被移除")
	}
	s.Sync.ClearAccountTombstones(acc.Profile.Email)
	s.emitMutation()
	s.RefreshAfterSignIn(acc)
	projected := ForIPC(*acc)
	return &projected, nil
}

// RefreshAfterSignIn 新账号入池后主动拉取一次额度，
// 避免账号卡片停留在“配额未知”直到下一次定时轮询。
// 异步执行：不拖慢登录返回；失败只记日志，不影响账号入池。
func (s *Service) RefreshAfterSignIn(acc *model.AccountInfo) {
	if acc == nil || s.Quotas == nil {
		return
	}
	accountID := acc.ID
	s.Tasks.Spawn(false, false, func(ctx context.Context) {
		if err := s.Quotas.RefreshAfterSignIn(ctx, accountID); err != nil {
			log.Printf("[Quota] 账号 %s 登录后首次额度刷新失败: %v", accountID, err)
		}
	})
}

// SubmitOAuthCode 提交授权码换取 Token 并保存新账号
//
// 入参既可能是纯 code，也可能是浏览器地址栏里的完整回调 URL，
// 必须统一提取后再向 Google 换票。
func (s *Service) SubmitOAuthCode(rawInput string) (*model.AccountInfo, error) {
	code, err := auth.ExtractAuthCode(rawInput)
	if err != nil {
		return nil, err
	}
	manager := s.OAuth
	acc, err := manager.ExchangeTokenAndFetchProfile(code)
	if err != nil {
		return nil, err
	}
	// 手动换票已成功，关闭本次授权启动的本地回调监听
	manager.CancelAuthorization()
	projected, err := s.commitSignIn(acc)
	if err != nil {
		return nil, fmt.Errorf("保存新账号失败: %w", err)
	}
	return projected, nil
}
