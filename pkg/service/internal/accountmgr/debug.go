package accountmgr

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// DebugAccountAPI 调试指定账号的白名单上游接口，仅开发者模式可用。
// targetModel 为可选的目标模型 ID（当 endpoint 为 streamGenerateContent 时生效；为空时自动选用账号实际可用模型）。
func (s *Service) DebugAccountAPI(accountID string, endpoint string, targetModel ...string) (*model.AccountAPIDebugResult, error) {
	var modelID string
	if len(targetModel) > 0 {
		modelID = targetModel[0]
	}
	result := &model.AccountAPIDebugResult{AccountID: accountID, Endpoint: endpoint, Attempts: []model.AccountAPIDebugAttempt{}}
	// 预期的拒绝和上游失败都走统一结果形状，避免 IPC 丢失 attempts。
	if s.Config == nil || !s.Config.ReadOnlySnapshot().DeveloperMode {
		result.Error = "账号接口调试仅在开发者模式下可用"
		return result, nil
	}
	if !quota.IsAccountDebugEndpoint(endpoint) {
		result.Error = "不支持的调试端点"
		return result, nil
	}
	if s.Accounts == nil || accountID == "" {
		result.Error = "未找到指定 ID 的账号"
		return result, nil
	}
	// GetAccount 同时支持邮箱匹配，这里必须只按精确 ID 选择，绝不回退主账号。
	for _, account := range s.Accounts.AccountsSnapshotReadOnly() {
		if account.ID != accountID {
			continue
		}
		ctx := s.Tasks.OperationContext()
		fetcher := quota.NewFetcher(s.Identities, s.refreshDebugToken, s.Clients, s.UserAgent)
		return fetcher.DebugAccountAPI(ctx, store.SnapshotAccount(account), endpoint, modelID), nil
	}
	result.Error = "未找到指定 ID 的账号"
	return result, nil
}
