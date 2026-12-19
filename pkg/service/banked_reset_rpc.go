package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// ClaimAccountBankedQuotaReset 为指定账号核销一枚预存配额重置券并返回最新配额快照。
func (s *StudioService) ClaimAccountBankedQuotaReset(accountID string, resetID string) (*model.AccountQuotaSnapshot, error) {
	return s.quotaService.ClaimBankedQuotaReset(s.operationContext(), accountID, resetID)
}

// ClaimBankedQuotaReset 为指定账号核销一枚预存配额重置券，成功后清理账号池冷却并同步最新配额快照。
func (s *QuotaService) ClaimBankedQuotaReset(ctx context.Context, accountID string, resetID string) (*model.AccountQuotaSnapshot, error) {
	if s == nil || s.accountStore == nil || s.refresher == nil {
		return nil, fmt.Errorf("配额服务未初始化")
	}
	cleanAccountID := strings.TrimSpace(accountID)
	if cleanAccountID == "" {
		return nil, fmt.Errorf("账号 ID 不能为空")
	}
	account, err := s.accountStore.GetAccount(ctx, cleanAccountID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(account.CloudCodeProjectID) == "" {
		return nil, fmt.Errorf("账号项目标识未同步，请先刷新该账号额度")
	}

	claimCtx, cancel := context.WithTimeout(ctx, network.APITimeout)
	defer cancel()

	snapshot, needsEmit, err := s.refresher.ClaimBankedQuotaReset(claimCtx, *account, resetID, "")
	if err != nil {
		return nil, err
	}
	if s.accountPool != nil {
		s.accountPool.ClearCooldown(cleanAccountID)
	}
	if needsEmit && snapshot != nil {
		s.EmitQuotaUpdated(model.QuotaUpdateEvent{
			AccountID: account.ID,
			Email:     account.Profile.Email,
			Quota:     *snapshot,
		})
	} else {
		if s.accountPool != nil {
			s.accountPool.CheckAndRestoreHostRelay()
		}
		if s.eventBus != nil {
			s.eventBus.EmitAccountPoolServingChanged()
		}
	}
	return snapshot, nil
}
