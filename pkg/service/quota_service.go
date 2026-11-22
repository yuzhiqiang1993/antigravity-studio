package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// QuotaService 组装手动刷新结果，并协调成功提交后的配额事件副作用。
type QuotaService struct {
	eventMu                   sync.Mutex
	refreshStateMu            sync.Mutex
	refreshMu                 sync.Mutex
	refreshAll                *quotaRefreshBatch
	refreshCalls              map[string]*quotaRefreshCall
	manualSlots               chan struct{}
	accountStore              *store.AccountStore
	refresher                 *quota.Refresher
	proxyServer               *proxy.Server
	accountPool               *pool.AccountPool
	eventBus                  *EventBus
	refreshStateProvider      func(string) model.QuotaRefreshState
	onRelayEligibilityChanged func()
}

type quotaRefreshCall struct {
	done        chan struct{}
	snapshot    *model.AccountQuotaSnapshot
	err         error
	requestedAt time.Time
}

type quotaRefreshBatch struct {
	done    chan struct{}
	calls   map[string]*quotaRefreshCall
	results map[string]model.QuotaRefreshResult
}

func NewQuotaService(
	fetcher *quota.Fetcher,
	accountStore *store.AccountStore,
	proxyServer *proxy.Server,
	accountPool *pool.AccountPool,
	eventBus *EventBus,
) *QuotaService {
	service := &QuotaService{
		manualSlots:  make(chan struct{}, 4),
		accountStore: accountStore,
		proxyServer:  proxyServer,
		accountPool:  accountPool,
		eventBus:     eventBus,
	}
	service.refresher = quota.NewRefresher(fetcher, accountStore, service)
	return service
}

func (s *QuotaService) RefreshAll(ctx context.Context) (map[string]model.QuotaRefreshResult, error) {
	if s == nil || s.accountStore == nil || s.refresher == nil {
		return nil, fmt.Errorf("quota service not initialized")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.refreshMu.Lock()
	batch := s.refreshAll
	if batch == nil {
		accounts := s.accountStore.GetAccounts()
		batch = &quotaRefreshBatch{
			done:    make(chan struct{}),
			calls:   make(map[string]*quotaRefreshCall, len(accounts)),
			results: make(map[string]model.QuotaRefreshResult, len(accounts)),
		}
		s.refreshAll = batch
		calls := make([]*quotaRefreshCall, len(accounts))
		owned := make([]bool, len(accounts))
		// 入队前预留全部账号；单刷可以复用排队中及本批次已完成的账号任务。
		for i, account := range accounts {
			calls[i], owned[i] = s.quotaCallLocked(account.ID)
			batch.calls[account.ID] = calls[i]
		}
		batchCtx, batchCancel := context.WithTimeout(quota.WithInferenceProbe(context.WithoutCancel(ctx)), 3*time.Minute)
		go func() {
			defer batchCancel()
			s.runQuotaBatch(batchCtx, batch, accounts, calls, owned)
		}()
	}
	s.refreshMu.Unlock()

	select {
	case <-batch.done:
		return maps.Clone(batch.results), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// quotaCallLocked 要求持有 refreshMu。已完成任务仅保留至本次全刷结束，不是时间缓存。
func (s *QuotaService) quotaCallLocked(accountID string) (*quotaRefreshCall, bool) {
	if call := s.refreshCalls[accountID]; call != nil {
		return call, false
	}
	if s.refreshCalls == nil {
		s.refreshCalls = make(map[string]*quotaRefreshCall)
	}
	call := &quotaRefreshCall{done: make(chan struct{}), requestedAt: time.Now()}
	s.refreshCalls[accountID] = call
	return call, true
}

func (s *QuotaService) runQuotaCall(ctx context.Context, account model.AccountInfo, call *quotaRefreshCall) {
	select {
	case s.manualSlots <- struct{}{}:
		if s.accountStore != nil {
			if latest, err := s.accountStore.GetAccount(ctx, account.ID); err == nil && latest != nil {
				account = *latest
			}
		}
		call.snapshot, call.err = s.refresher.RefreshAccountSince(ctx, account, call.requestedAt)
		<-s.manualSlots
	case <-ctx.Done():
		call.err = ctx.Err()
	}
	s.refreshMu.Lock()
	close(call.done)
	if s.refreshAll == nil || s.refreshAll.calls[account.ID] != call {
		delete(s.refreshCalls, account.ID)
	}
	s.refreshMu.Unlock()
}

func (s *QuotaService) runQuotaBatch(ctx context.Context, batch *quotaRefreshBatch, accounts []model.AccountInfo, calls []*quotaRefreshCall, owned []bool) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i, account := range accounts {
		call := calls[i]
		owner := owned[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			if owner {
				s.runQuotaCall(ctx, account, call)
			}
			var result model.QuotaRefreshResult
			select {
			case <-call.done:
				if call.err != nil {
					result = failedQuotaRefresh(account, call.snapshot, call.err)
				} else {
					result = successfulQuotaRefresh(account, call.snapshot)
				}
			case <-ctx.Done():
				result = failedQuotaRefresh(account, nil, ctx.Err())
			}
			mu.Lock()
			batch.results[account.ID] = result
			mu.Unlock()
		}()
	}
	wg.Wait()
	s.refreshMu.Lock()
	s.refreshAll = nil
	for id, call := range s.refreshCalls {
		select {
		case <-call.done:
			delete(s.refreshCalls, id)
		default:
		}
	}
	close(batch.done)
	s.refreshMu.Unlock()
}

func (s *QuotaService) RefreshAccount(ctx context.Context, accountID string) (*model.QuotaRefreshResult, error) {
	if s == nil || s.accountStore == nil || s.refresher == nil {
		return nil, fmt.Errorf("quota service not initialized")
	}
	accounts := s.accountStore.GetAccounts()
	for i := range accounts {
		if accounts[i].ID != accountID {
			continue
		}
		account := accounts[i]
		if err := ctx.Err(); err != nil {
			result := failedQuotaRefresh(account, nil, err)
			return &result, err
		}
		s.refreshMu.Lock()
		call, owner := s.quotaCallLocked(account.ID)
		s.refreshMu.Unlock()
		if owner {
			callCtx, callCancel := context.WithTimeout(quota.WithInferenceProbe(context.WithoutCancel(ctx)), 45*time.Second)
			go func() {
				defer callCancel()
				s.runQuotaCall(callCtx, account, call)
			}()
		}
		select {
		case <-call.done:
		case <-ctx.Done():
			result := failedQuotaRefresh(account, nil, ctx.Err())
			return &result, ctx.Err()
		}
		snapshot, err := call.snapshot, call.err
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

// RefreshAccountSince 在指定账号自 since 以来尚未完成过配额刷新时，执行一次去重刷新。
// 与手动单刷、全刷和后台轮询共享底层 Refresher 的在途单飞与完成时间记录。
func (s *QuotaService) RefreshAccountSince(ctx context.Context, accountID string, since time.Time) (*model.AccountQuotaSnapshot, error) {
	if s == nil || s.accountStore == nil || s.refresher == nil {
		return nil, fmt.Errorf("quota service not initialized")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	latest, err := s.accountStore.GetAccount(ctx, accountID)
	if err != nil || latest == nil {
		return nil, fmt.Errorf("account not found: %s", accountID)
	}
	return s.refresher.RefreshAccountSince(ctx, *latest, since)
}

// EmitQuotaRefreshState 发布手动、自动及按需刷新共用的真实任务状态。
func (s *QuotaService) EmitQuotaRefreshState(accountID string) {
	s.refreshStateMu.Lock()
	defer s.refreshStateMu.Unlock()
	if s.eventBus != nil && s.refreshStateProvider != nil {
		s.eventBus.EmitQuotaRefreshState(s.refreshStateProvider(accountID))
	}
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
	// 凭据失效与恢复都会改变账号状态，前端账号列表需要同步刷新，不能只推配额。
	credentialStateChanged := s.syncCredentialState(event)
	if s.onRelayEligibilityChanged != nil {
		s.onRelayEligibilityChanged()
	}
	if s.eventBus != nil {
		s.eventBus.EmitQuotaUpdated(event)
		s.eventBus.EmitAccountPoolServingChanged()
		if credentialStateChanged {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		}
	}
}

// syncCredentialState 让账号状态跟随配额结论，并返回是否需要向前端重推账号列表。
//
// 失效标记由 Refresher 在凭据类失败时统一写入；这里只负责广播，并把重新拉取成功的
// 失效账号恢复为 ACTIVE：一次成功抓取本身就证明 Access Token 可用，不必等续签巡检。
func (s *QuotaService) syncCredentialState(event model.QuotaUpdateEvent) bool {
	if s.accountStore == nil {
		return false
	}
	account, err := s.accountStore.GetAccount(context.Background(), event.AccountID)
	if err != nil || account == nil {
		return false
	}
	if event.Quota.IsError {
		return event.Quota.ErrorMessage != nil && quota.IsCredentialFailure(errors.New(*event.Quota.ErrorMessage))
	}
	if event.Quota.IsForbidden {
		return event.Quota.ErrorMessage != nil && model.IsAccountSuspendedMessage(*event.Quota.ErrorMessage)
	}
	if account.Status == model.AccountStatusError && account.IsSuspended() {
		return s.accountStore.MarkAccountStatus(account.ID, model.AccountStatusActive, nil) == nil
	}
	if account.Status != model.AccountStatusExpired {
		return false
	}
	// 既有失效原因不是凭据问题时不擅自解除，交由对应流程处理。
	if account.LastErrorMessage != nil && !quota.IsCredentialFailure(errors.New(*account.LastErrorMessage)) {
		return false
	}
	return s.accountStore.MarkAccountStatus(account.ID, model.AccountStatusActive, nil) == nil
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
