package service

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
)

func (s *StudioService) debugAccountAPI(accountID, endpoint string) (*model.AccountAPIDebugResult, error) {
	result := &model.AccountAPIDebugResult{AccountID: accountID, Endpoint: endpoint, Attempts: []model.AccountAPIDebugAttempt{}}
	// 预期的拒绝和上游失败都走统一结果形状，避免 IPC 丢失 attempts。
	if s.configStore == nil || !s.configStore.Get().DeveloperMode {
		result.Error = "账号接口调试仅在开发者模式下可用"
		return result, nil
	}
	if !quota.IsAccountDebugEndpoint(endpoint) {
		result.Error = "不支持的调试端点"
		return result, nil
	}
	if s.accountStore == nil || accountID == "" {
		result.Error = "未找到指定 ID 的账号"
		return result, nil
	}
	// GetAccount 同时支持邮箱匹配，这里必须只按精确 ID 选择，绝不回退主账号。
	for _, account := range s.accountStore.GetAccounts() {
		if account.ID != accountID {
			continue
		}
		s.lifecycleMu.Lock()
		ctx := s.lifecycleCtx
		s.lifecycleMu.Unlock()
		if ctx == nil {
			ctx = context.Background()
		}
		fetcher := quota.NewFetcher(s.refreshAccountTokenContext, s.clientRegistry, cloudCodeUserAgentProvider(s.hostManager, s.configStore))
		return fetcher.DebugAccountAPI(ctx, account, endpoint), nil
	}
	result.Error = "未找到指定 ID 的账号"
	return result, nil
}
