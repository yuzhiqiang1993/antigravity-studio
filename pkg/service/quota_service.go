package service

import (
	"context"
	"fmt"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// QuotaService 组装手动刷新结果，并协调成功提交后的配额事件副作用。
type QuotaService struct {
	eventMu      sync.Mutex
	accountStore *store.AccountStore
	refresher    *quota.Refresher
	proxyServer  *proxy.Server
	accountPool  *pool.AccountPool
	eventBus     *EventBus
}

func NewQuotaService(
	fetcher *quota.Fetcher,
	accountStore *store.AccountStore,
	proxyServer *proxy.Server,
	accountPool *pool.AccountPool,
	eventBus *EventBus,
) *QuotaService {
	service := &QuotaService{
		accountStore: accountStore,
		proxyServer:  proxyServer,
		accountPool:  accountPool,
		eventBus:     eventBus,
	}
	service.refresher = quota.NewRefresher(fetcher, accountStore, service)
	return service
}

func (s *QuotaService) RefreshAll(ctx context.Context) (map[string]model.QuotaRefreshResult, error) {
	if s == nil || s.accountStore == nil {
		return nil, fmt.Errorf("quota service not initialized")
	}
	accounts := s.accountStore.GetAccounts()
	results := make(map[string]model.QuotaRefreshResult, len(accounts))
	if len(accounts) == 0 {
		return results, nil
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i := range accounts {
		account := accounts[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				results[account.ID] = failedQuotaRefresh(account, nil, ctx.Err())
				mu.Unlock()
				return
			}

			snapshot, err := s.refresher.RefreshAccount(ctx, account)
			mu.Lock()
			if err != nil {
				results[account.ID] = failedQuotaRefresh(account, snapshot, err)
			} else {
				results[account.ID] = successfulQuotaRefresh(account, snapshot)
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return results, nil
}

func (s *QuotaService) RefreshAccount(ctx context.Context, accountID string) (*model.QuotaRefreshResult, error) {
	if s == nil || s.accountStore == nil {
		return nil, fmt.Errorf("quota service not initialized")
	}
	accounts := s.accountStore.GetAccounts()
	for i := range accounts {
		if accounts[i].ID != accountID {
			continue
		}
		account := accounts[i]
		snapshot, err := s.refresher.RefreshAccount(ctx, account)
		if err != nil {
			if snapshot != nil {
				return nil, fmt.Errorf("保存配额失败: %w", err)
			}
			result := failedQuotaRefresh(account, nil, err)
			return &result, err
		}
		result := successfulQuotaRefresh(account, snapshot)
		return &result, nil
	}
	return nil, fmt.Errorf("account not found: %s", accountID)
}

// EmitQuotaUpdated 串行执行配额提交后的业务副作用，确保每个事件的顺序稳定。
func (s *QuotaService) EmitQuotaUpdated(event model.QuotaUpdateEvent) {
	s.eventMu.Lock()
	defer s.eventMu.Unlock()

	if s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil {
		s.proxyServer.GetInFlightRegistry().RefreshAccountQuotas(event.AccountID)
	}
	if s.accountPool != nil {
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		s.eventBus.EmitQuotaUpdated(event)
		s.eventBus.EmitAccountPoolServingChanged()
	}
}

func successfulQuotaRefresh(account model.AccountInfo, snapshot *model.AccountQuotaSnapshot) model.QuotaRefreshResult {
	return model.QuotaRefreshResult{
		AccountID:   account.ID,
		Email:       account.Profile.Email,
		Success:     true,
		GroupCount:  len(snapshot.Groups),
		ModelCount:  len(snapshot.Models),
		IsForbidden: snapshot.IsForbidden,
		TierName:    snapshot.TierName,
		FetchedAt:   snapshot.FetchedAt,
	}
}

func failedQuotaRefresh(account model.AccountInfo, snapshot *model.AccountQuotaSnapshot, err error) model.QuotaRefreshResult {
	message := err.Error()
	if snapshot != nil {
		message = fmt.Sprintf("配额已拉取但写入失败: %v", err)
	}
	return model.QuotaRefreshResult{
		AccountID: account.ID,
		Email:     account.Profile.Email,
		Success:   false,
		Message:   message,
	}
}
