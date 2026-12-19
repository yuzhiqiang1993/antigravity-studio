package assistance

import (
	"context"
	"errors"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// executionContext 承载提示词优化与会话标题生成共享的账号、配额、调度决策、HTTP 客户端与本地代理配置。
type executionContext struct {
	auxiliary.AuxiliaryExecution
	NoAccountReason  string
	Decision         *model.AccountSelectionDecision
	HostAccountEmail string
}

// prepareExecution 为优化与标题任务选取账号、预留探针并绑定同一出站策略。
func (s *Service) prepareExecution(
	ctx context.Context,
	modelID, sessionID, clientSource, operationID, endpoint string,
	forceLocalProxy bool,
) executionContext {
	execCtx := executionContext{AuxiliaryExecution: auxiliary.AuxiliaryExecution{
		Projects: s.Clients.Projects(), ForceLocalProxy: forceLocalProxy,
		UserAgentProvider: s.UserAgent, OfficialEndpoint: strings.TrimSpace(endpoint),
		ClientSource: clientSource, OperationID: operationID,
	}}
	if reg := s.Catalog.Identities; reg != nil {
		execCtx.LookupPlaceholder = reg.LookupPlaceholder
	}
	if s.Catalog.Probe != nil {
		snap, _ := s.Catalog.Probe.ReadOnlySnapshot()
		execCtx.OfficialModels = snap.Models
	}
	if forceLocalProxy {
		execCtx.LocalProxyBaseURL = s.ProxyURL()
	} else if s.Accounts != nil {
		sel := s.selectOfficialAccount(ctx, modelID, sessionID, clientSource)
		execCtx.Account = sel.account
		execCtx.Accounts = sel.accounts
		execCtx.PreselectedAccount = sel.preselected
		execCtx.Quotas = sel.quotas
		execCtx.NoAccountReason = sel.noAccountReason
		execCtx.Decision = sel.decision
		execCtx.HostAccountEmail = sel.hostAccountEmail
		execCtx.WriteProjectID = s.Accounts.UpdateCloudCodeProjectID
	}

	if s.Clients != nil {
		execCtx.HTTPClient = s.Clients.GetAPIClient(execCtx.Account)
		execCtx.ClientForAccount = s.Clients.GetAPIClient
	}
	return execCtx
}

func (execCtx *executionContext) missingAccountCause() error {
	if execCtx.ForceLocalProxy || execCtx.Account != nil || len(execCtx.Accounts) > 0 || execCtx.NoAccountReason == "" {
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

func (c *executionContext) takeReservation() *model.RelayReservation {
	if c == nil || c.Decision == nil || c.Decision.Reservation == nil {
		return nil
	}
	res := c.Decision.Reservation
	c.Decision.Reservation = nil
	return res
}
