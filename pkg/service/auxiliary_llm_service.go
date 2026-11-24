package service

import (
	"context"
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// auxiliaryExecutionContext 承载提示词优化与会话标题生成共享的账号、配额、HTTP 客户端与本地代理配置。
type auxiliaryExecutionContext struct {
	Account           *model.AccountInfo
	Accounts          []model.AccountInfo
	Quotas            map[string]model.AccountQuotaSnapshot
	OfficialModels    []model.OfficialCatalogModel
	LookupPlaceholder func(string) (string, bool)
	NoAccountReason   string
	HTTPClient        *http.Client
	ClientForAccount  func(*model.AccountInfo) *http.Client
	WriteProjectID    network.ProjectIDWriter
	LocalProxyBaseURL string
	ForceLocalProxy   bool
}

// prepareAuxiliaryExecution 统一为辅助 LLM 任务（提示词优化 / AI 会话标题）装配账号凭据与网络客户端，
// 消除 host_cdp_optimize.go 与 session_title_rpc.go 两处的逐行重复。
func (s *StudioService) prepareAuxiliaryExecution(ctx context.Context, modelID string, forceLocalProxy bool) auxiliaryExecutionContext {
	execCtx := auxiliaryExecutionContext{
		ForceLocalProxy: forceLocalProxy,
	}
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		execCtx.LookupPlaceholder = reg.LookupPlaceholder
	}
	if s.catalogProbe != nil {
		execCtx.OfficialModels = s.catalogProbe.Models()
	}
	if forceLocalProxy {
		execCtx.LocalProxyBaseURL = s.localProxyBaseURL()
	} else if s.accountStore != nil {
		execCtx.Account, execCtx.Accounts, execCtx.Quotas, execCtx.NoAccountReason = s.prepareOptimizeAccounts(ctx, modelID)
		execCtx.WriteProjectID = s.accountStore.UpdateCloudCodeProjectID
	}

	if s.clientRegistry != nil {
		if execCtx.Account != nil {
			execCtx.HTTPClient = s.clientRegistry.GetAPIClient(execCtx.Account)
		} else {
			execCtx.HTTPClient = s.clientRegistry.GlobalAPIClient()
		}
		execCtx.ClientForAccount = func(acc *model.AccountInfo) *http.Client {
			if acc != nil {
				return s.clientRegistry.GetAPIClient(acc)
			}
			return s.clientRegistry.GlobalAPIClient()
		}
	}
	return execCtx
}
