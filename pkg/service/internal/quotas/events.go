package quotas

import (
	"context"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
)

type Events interface {
	quota.EventBroadcaster
	EmitQuotaRefreshState(model.QuotaRefreshState)
	EmitAccountPoolServingChanged()
	EmitAccountListChanged([]model.AccountInfo)
}

// EmitQuotaRefreshState 发布手动、自动及按需刷新共用的真实任务状态。
func (s *Service) EmitQuotaRefreshState(accountID string) {
	s.refreshStateMu.Lock()
	defer s.refreshStateMu.Unlock()
	if s.eventBus != nil && s.RefreshStateProvider != nil {
		s.eventBus.EmitQuotaRefreshState(s.RefreshStateProvider(accountID))
	}
}

// EmitQuotaUpdated 串行执行配额提交后的业务副作用，确保每个事件的顺序稳定。
func (s *Service) EmitQuotaUpdated(event model.QuotaUpdateEvent) {
	s.eventMu.Lock()
	defer s.eventMu.Unlock()

	if s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil {
		s.proxyServer.GetInFlightRegistry().RefreshAccountQuotas(event.AccountID)
	}
	if s.accountPool != nil {
		s.accountPool.CheckAndRestoreHostRelay()
	}
	// 凭据失效与恢复都会改变账号状态，前端账号列表需要同步刷新，不能只推配额。
	credentialStateChanged := s.syncCredentialState(event)
	if s.OnRelayEligibilityChanged != nil {
		s.OnRelayEligibilityChanged()
	}
	if s.OnQuotaCommitted != nil {
		s.OnQuotaCommitted(event.AccountID)
	}
	if s.OnUpstreamOutcome != nil && !event.Quota.IsError && !event.Quota.IsForbidden && s.accountStore != nil {
		if acc, err := s.accountStore.GetAccount(context.Background(), event.AccountID); err == nil && acc != nil {
			s.OnUpstreamOutcome(acc, nil)
		}
	}
	if s.eventBus != nil {
		s.eventBus.EmitQuotaUpdated(event)
		s.eventBus.EmitAccountPoolServingChanged()
		if credentialStateChanged {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		}
	}
}

func isRecoverableQuotaAccountError(msg string) bool {
	trimmed := strings.TrimSpace(msg)
	if trimmed == "" || model.IsAccountSuspendedMessage(trimmed) {
		return false
	}
	return model.IsPermanentTokenRefreshMessage(trimmed) ||
		model.IsCredentialFailureMessage(trimmed) ||
		model.IsTransientTokenRefreshMessage(trimmed)
}

// syncCredentialState 让账号状态跟随配额结论，并返回是否需要向前端重推账号列表。
//
// 失效标记由 Refresher 在凭据类失败时统一写入；这里只负责广播，并把重新拉取成功的
// 失效账号或保留 ACTIVE 状态但残留历史 401/瞬态 EOF 报错的账号清理恢复：
// 一次成功抓取本身就证明 Access Token 可用，不必等续签巡检。
func (s *Service) syncCredentialState(event model.QuotaUpdateEvent) bool {
	if s.accountStore == nil {
		return false
	}
	account, err := s.accountStore.GetAccount(context.Background(), event.AccountID)
	if err != nil || account == nil {
		return false
	}
	if event.Quota.IsError {
		// 401 可能保留历史 ToS 错误原文，此时也要把新的 EXPIRED 状态推给账号卡片。
		return account.Status == model.AccountStatusExpired ||
			(event.Quota.ErrorMessage != nil && quota.IsStoredCredentialFailure(*event.Quota.ErrorMessage))
	}
	if event.Quota.IsForbidden {
		return event.Quota.ErrorMessage != nil && model.IsAccountSuspendedMessage(*event.Quota.ErrorMessage)
	}

	switch account.Status {
	case model.AccountStatusExpired:
		// 既有失效原因不是凭据/瞬态恢复类问题时不擅自解除，交由对应流程处理。
		if account.LastErrorMessage != nil && !isRecoverableQuotaAccountError(*account.LastErrorMessage) {
			return false
		}
	case model.AccountStatusActive:
		if account.LastErrorMessage == nil || !isRecoverableQuotaAccountError(*account.LastErrorMessage) {
			return false
		}
	default:
		return false
	}
	changed, _ := s.accountStore.RestoreAccountStatusIfCurrent(account.ID, account.Status, account.LastErrorMessage)
	return changed
}

// EmitAccountStatusChanged 在封禁账号经实测复核恢复 ACTIVE 时向前端与托盘广播最新账号列表。
func (s *Service) EmitAccountStatusChanged() {
	if s != nil && s.eventBus != nil && s.accountStore != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
	}
}
