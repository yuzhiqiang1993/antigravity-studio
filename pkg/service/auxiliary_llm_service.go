package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// auxiliaryExecutionContext 承载提示词优化与会话标题生成共享的账号、配额、调度决策、HTTP 客户端与本地代理配置。
type auxiliaryExecutionContext struct {
	Projects           *network.CloudCodeProjects
	Account            *model.AccountInfo
	Accounts           []model.AccountInfo
	PreselectedAccount bool
	Quotas             map[string]model.AccountQuotaSnapshot
	OfficialModels     []model.OfficialCatalogModel
	LookupPlaceholder  func(string) (string, bool)
	NoAccountReason    string
	Decision           *model.AccountSelectionDecision
	HostAccountEmail   string
	HTTPClient         *http.Client
	ClientForAccount   func(*model.AccountInfo) *http.Client
	WriteProjectID     network.ProjectIDWriter
	LocalProxyBaseURL  string
	ForceLocalProxy    bool
}

func (e auxiliaryExecutionContext) execution(userAgent func() string, endpoint, clientSource, operationID string) auxiliary.AuxiliaryExecution {
	return auxiliary.AuxiliaryExecution{
		Projects:           e.Projects,
		Account:            e.Account,
		Accounts:           e.Accounts,
		PreselectedAccount: e.PreselectedAccount,
		Quotas:             e.Quotas,
		OfficialModels:     e.OfficialModels,
		LookupPlaceholder:  e.LookupPlaceholder,
		HTTPClient:         e.HTTPClient,
		ClientForAccount:   e.ClientForAccount,
		WriteProjectID:     e.WriteProjectID,
		UserAgentProvider:  userAgent,
		OfficialEndpoint:   endpoint,
		LocalProxyBaseURL:  e.LocalProxyBaseURL,
		ForceLocalProxy:    e.ForceLocalProxy,
		ClientSource:       clientSource,
		OperationID:        operationID,
	}
}

// prepareAuxiliaryExecution 统一为辅助 LLM 任务（提示词优化 / AI 会话标题）装配账号凭据、调度决策与网络客户端，
// 消除 host_cdp_optimize.go 与 session_title_rpc.go 两处的逐行重复。
func prepareAuxiliaryExecution(
	s *StudioService,
	ctx context.Context,
	modelID, sessionID, clientSource string,
	forceLocalProxy bool,
) auxiliaryExecutionContext {
	execCtx := auxiliaryExecutionContext{
		Projects:        s.clientRegistry.Projects(),
		ForceLocalProxy: forceLocalProxy,
	}
	if reg := s.identities; reg != nil {
		execCtx.LookupPlaceholder = reg.LookupPlaceholder
	}
	if s.catalogProbe != nil {
		execCtx.OfficialModels = s.catalogProbe.Models()
	}
	if forceLocalProxy {
		execCtx.LocalProxyBaseURL = s.localProxyBaseURL()
	} else if s.accountStore != nil {
		sel := selectAuxiliaryOfficialAccount(s, ctx, modelID, sessionID, clientSource)
		execCtx.Account = sel.account
		execCtx.Accounts = sel.accounts
		execCtx.PreselectedAccount = sel.preselected
		execCtx.Quotas = sel.quotas
		execCtx.NoAccountReason = sel.noAccountReason
		execCtx.Decision = sel.decision
		execCtx.HostAccountEmail = sel.hostAccountEmail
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

func auxiliaryMissingAccountCause(execCtx auxiliaryExecutionContext, forceLocalProxy bool) error {
	if forceLocalProxy || execCtx.Account != nil || len(execCtx.Accounts) > 0 || execCtx.NoAccountReason == "" {
		return nil
	}
	return errors.New(execCtx.NoAccountReason)
}

func auxiliaryUnattemptedCause(err error, ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (c *auxiliaryExecutionContext) takeReservation() *model.RelayReservation {
	if c == nil || c.Decision == nil || c.Decision.Reservation == nil {
		return nil
	}
	res := c.Decision.Reservation
	c.Decision.Reservation = nil
	return res
}
