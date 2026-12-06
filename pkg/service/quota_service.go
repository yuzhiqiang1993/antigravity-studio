package service

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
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
	lifecycleMu               sync.Mutex
	closed                    bool
	baseCtx                   context.Context
	cancel                    context.CancelFunc
	wg                        sync.WaitGroup
	refreshAll                *quotaRefreshBatch
	refreshCalls              map[string]*quotaRefreshCall
	manualSlots               chan struct{}
	singleSlots               chan struct{}
	probeBatchSlots           chan struct{}
	accountStore              *store.AccountStore
	refresher                 *quota.Refresher
	proxyServer               *proxy.Server
	accountPool               *pool.AccountPool
	eventBus                  *EventBus
	refreshStateProvider      func(string) model.QuotaRefreshState
	onRelayEligibilityChanged func()
	onQuotaCommitted          func(string)
	onUpstreamOutcome         func(*model.AccountInfo, error)
}

type quotaRefreshCall struct {
	probe        bool
	forceProbe   bool
	explicit     bool
	skipped      bool
	skipReason   string
	done         chan struct{}
	snapshot     *model.AccountQuotaSnapshot
	probeOutcome quota.ProbeOutcome
	err          error
	requestedAt  time.Time
}

type quotaRefreshBatch struct {
	probe   bool
	done    chan struct{}
	calls   map[string]*quotaRefreshCall
	results map[string]model.QuotaRefreshResult
}

var manualBatchJitterFn = defaultManualBatchJitter

func defaultManualBatchJitter(ctx context.Context) bool {
	return network.SleepContext(ctx, time.Duration(120+rand.IntN(161))*time.Millisecond)
}

func waitManualBatchJitter(ctx context.Context) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	fn := manualBatchJitterFn
	if fn == nil {
		return true
	}
	return fn(ctx)
}

func NewQuotaService(
	fetcher *quota.Fetcher,
	accountStore *store.AccountStore,
	proxyServer *proxy.Server,
	accountPool *pool.AccountPool,
	eventBus *EventBus,
) *QuotaService {
	baseCtx, cancel := context.WithCancel(context.Background())
	service := &QuotaService{
		baseCtx:      baseCtx,
		cancel:       cancel,
		manualSlots:     make(chan struct{}, 2),
		singleSlots:     make(chan struct{}, 2),
		probeBatchSlots: make(chan struct{}, 1),
		accountStore: accountStore,
		proxyServer:  proxyServer,
		accountPool:  accountPool,
		eventBus:     eventBus,
	}
	service.refresher = quota.NewRefresher(fetcher, accountStore, service)
	return service
}

// Close 取消手动批量/单账号后台刷新协程并等待其退出。
func (s *QuotaService) Close() {
	if s == nil {
		return
	}
	s.lifecycleMu.Lock()
	if s.closed {
		s.lifecycleMu.Unlock()
		s.wg.Wait()
		return
	}
	s.closed = true
	cancel := s.cancel
	s.lifecycleMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

func (s *QuotaService) spawnSharedRefresh(fn func(parent context.Context)) bool {
	s.lifecycleMu.Lock()
	if s.closed {
		s.lifecycleMu.Unlock()
		return false
	}
	parent := s.baseCtx
	if parent == nil {
		parent = context.Background()
	}
	s.wg.Add(1)
	s.lifecycleMu.Unlock()
	go func() {
		defer s.wg.Done()
		fn(parent)
	}()
	return true
}

func (s *QuotaService) RefreshAll(ctx context.Context) (map[string]model.QuotaRefreshResult, error) {
	return s.RefreshAllWithOptions(ctx, false)
}

// quotaCallLocked 要求持有 refreshMu。已完成任务仅保留至本次全刷结束，不是时间缓存。
func (s *QuotaService) quotaCallLocked(accountID string, probe, forceProbe, explicit bool) (*quotaRefreshCall, bool) {
	canReuse := func(call *quotaRefreshCall) bool {
		if call == nil || (probe && !call.probe) || (forceProbe && !call.forceProbe) || (explicit && call.skipped) {
			return false
		}
		return true
	}
	if call := s.refreshCalls[accountID]; canReuse(call) {
		if explicit {
			call.explicit = true
		}
		return call, false
	}
	if !probe && s.refreshAll != nil {
		if call := s.refreshAll.calls[accountID]; canReuse(call) {
			if explicit {
				call.explicit = true
			}
			return call, false
		}
	}
	if s.refreshCalls == nil {
		s.refreshCalls = make(map[string]*quotaRefreshCall)
	}
	call := &quotaRefreshCall{probe: probe, forceProbe: forceProbe, explicit: explicit, done: make(chan struct{}), requestedAt: time.Now()}
	s.refreshCalls[accountID] = call
	return call, true
}

func (s *QuotaService) markCallSkippedIfBatch(call *quotaRefreshCall, reason string) bool {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if call.explicit {
		return false
	}
	call.skipped = true
	call.skipReason = reason
	return true
}

func (s *QuotaService) runQuotaCall(ctx context.Context, account model.AccountInfo, call *quotaRefreshCall, slots chan struct{}, batchJitter, probeBatch bool) {
	if slots == nil {
		slots = s.manualSlots
	}
	if ctx != nil && ctx.Err() != nil {
		call.err = ctx.Err()
	} else {
		select {
		case slots <- struct{}{}:
			if latest, err := s.accountStore.GetAccount(ctx, account.ID); err == nil {
				if reason := s.batchSkipReasonFor(*latest); reason != "" && s.markCallSkippedIfBatch(call, reason) {
					<-slots
					break
				}
			}
			jitterOK := true
			if batchJitter {
				if probeBatch {
					jitterOK = waitAvailabilityBatchJitter(ctx)
				} else {
					jitterOK = waitManualBatchJitter(ctx)
				}
			}
			if !jitterOK {
				call.err = ctx.Err()
			} else {
				latest, err := s.accountStore.GetAccount(ctx, account.ID)
				if err != nil {
					call.err = err
				} else if latest.ID != account.ID || !strings.EqualFold(strings.TrimSpace(latest.Profile.Email), strings.TrimSpace(account.Profile.Email)) {
					call.err = fmt.Errorf("账号 %s 在等待刷新时已换绑", account.ID)
				} else if reason := s.batchSkipReasonFor(*latest); reason != "" && s.markCallSkippedIfBatch(call, reason) {
					// 排队或抖动期间账号转为需重登或已封禁，跳过批量上游拉取。
				} else {
					if call.forceProbe || (call.probe && s.restricted(*latest)) {
						runCtx := quota.WithInferenceProbe(ctx)
						call.snapshot, call.probeOutcome, _, call.err = s.refresher.RefreshAccountSinceWithProbe(runCtx, *latest, call.requestedAt)
					} else {
						call.snapshot, call.err = s.refresher.RefreshAccountSince(ctx, *latest, call.requestedAt)
					}
					if s.onUpstreamOutcome != nil && ctx.Err() == nil {
						s.onUpstreamOutcome(latest, call.err)
					}
				}
			}
			<-slots
		case <-ctx.Done():
			call.err = ctx.Err()
		}
	}
	s.refreshMu.Lock()
	close(call.done)
	if s.refreshCalls[account.ID] == call && (s.refreshAll == nil || s.refreshAll.calls[account.ID] != call) {
		delete(s.refreshCalls, account.ID)
	}
	s.refreshMu.Unlock()
}

func (s *QuotaService) runQuotaBatch(ctx context.Context, batch *quotaRefreshBatch, accounts []model.AccountInfo, calls []*quotaRefreshCall, owned []bool) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := s.manualSlots
	if batch.probe && s.probeBatchSlots != nil {
		slots = s.probeBatchSlots
	}
	for i, account := range accounts {
		call := calls[i]
		owner := owned[i]
		wg.Add(1)
		go func(idx int, account model.AccountInfo, call *quotaRefreshCall, owner bool) {
			defer wg.Done()
			if owner {
				s.runQuotaCall(ctx, account, call, slots, idx > 0 && len(accounts) > 1, batch.probe)
			}
			var result model.QuotaRefreshResult
			select {
			case <-call.done:
				if call.skipped {
					result = skippedQuotaRefreshWithReason(account, call.skipReason)
				} else if call.err != nil {
					result = failedQuotaRefresh(account, call.snapshot, call.err)
					applyProbeOutcomeToRefreshResult(&result, call.probeOutcome)
				} else {
					result = successfulQuotaRefresh(account, call.snapshot)
					applyProbeOutcomeToRefreshResult(&result, call.probeOutcome)
				}
			case <-ctx.Done():
				result = failedQuotaRefresh(account, nil, ctx.Err())
			}
			mu.Lock()
			batch.results[account.ID] = result
			mu.Unlock()
		}(i, account, call, owner)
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

func (s *QuotaService) batchSkipReasonFor(account model.AccountInfo) string {
	var snap *model.AccountQuotaSnapshot
	if s != nil && s.accountStore != nil {
		if existing, ok := s.accountStore.GetQuotaSnapshot(account.ID); ok {
			snap = &existing
		}
	}
	return batchSkipReason(account, snap)
}

func batchSkipReason(account model.AccountInfo, snap *model.AccountQuotaSnapshot) string {
	if quota.AccountNeedsReauth(account, snap) {
		return "账号登录已过期，请重新登录"
	}
	if account.IsSuspended() {
		return "账号已被停用或封禁，请单独点击刷新复核"
	}
	if quota.IsConfirmedSuspensionSnapshot(snap) {
		return "账号已被停用或封禁，请单独点击刷新复核"
	}
	return ""
}

func (s *QuotaService) restricted(account model.AccountInfo) bool {
	snapshot, ok := s.accountStore.GetQuotaSnapshot(account.ID)
	return account.IsSuspended() || (ok && quota.IsConfirmedSuspensionSnapshot(&snapshot))
}

func (s *QuotaService) RefreshAccount(ctx context.Context, accountID string) (*model.QuotaRefreshResult, error) {
	return s.refreshAccount(ctx, accountID, true, nil)
}

func (s *QuotaService) refreshAccount(ctx context.Context, accountID string, explicit bool, probeOverride *bool) (*model.QuotaRefreshResult, error) {
	if s == nil || s.accountStore == nil || s.refresher == nil {
		return nil, fmt.Errorf("quota service not initialized")
	}
	account, err := s.accountStore.GetAccount(ctx, accountID)
	if err != nil || account.ID != accountID {
		return nil, fmt.Errorf("account not found: %s", accountID)
	}
	if err := ctx.Err(); err != nil {
		result := failedQuotaRefresh(*account, nil, err)
		return &result, err
	}
	probe := explicit && s.restricted(*account)
	forceProbe := false
	if probeOverride != nil {
		probe = *probeOverride
		forceProbe = *probeOverride
	}
	s.refreshMu.Lock()
	call, owner := s.quotaCallLocked(account.ID, probe, forceProbe, true)
	s.refreshMu.Unlock()
	if owner {
		run := func(parent context.Context) {
			callCtx, cancel := context.WithTimeout(parent, 45*time.Second)
			defer cancel()
			s.runQuotaCall(callCtx, *account, call, s.singleSlots, false, false)
		}
		if explicit {
			// RPC 等待者取消不应取消共享任务，但应用关闭（Close）会统一取消并等待。
			if !s.spawnSharedRefresh(run) {
				s.refreshMu.Lock()
				call.err = context.Canceled
				close(call.done)
				if s.refreshCalls[account.ID] == call && (s.refreshAll == nil || s.refreshAll.calls[account.ID] != call) {
					delete(s.refreshCalls, account.ID)
				}
				s.refreshMu.Unlock()
			}
		} else {
			run(ctx) // 登录后台任务由服务统一取消并等待。
		}
	}
	select {
	case <-call.done:
	case <-ctx.Done():
		result := failedQuotaRefresh(*account, nil, ctx.Err())
		return &result, ctx.Err()
	}
	if call.err != nil {
		if call.snapshot != nil {
			return nil, fmt.Errorf("保存配额失败: %w", call.err)
		}
		result := failedQuotaRefresh(*account, nil, call.err)
		applyProbeOutcomeToRefreshResult(&result, call.probeOutcome)
		return &result, call.err
	}
	result := successfulQuotaRefresh(*account, call.snapshot)
	applyProbeOutcomeToRefreshResult(&result, call.probeOutcome)
	return &result, nil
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
	if s.onQuotaCommitted != nil {
		s.onQuotaCommitted(event.AccountID)
	}
	if s.onUpstreamOutcome != nil && !event.Quota.IsError && !event.Quota.IsForbidden && s.accountStore != nil {
		if acc, err := s.accountStore.GetAccount(context.Background(), event.AccountID); err == nil && acc != nil {
			s.onUpstreamOutcome(acc, nil)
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
	err := errors.New(trimmed)
	return quota.IsCredentialFailure(err) ||
		model.IsCredentialFailureMessage(trimmed) ||
		model.IsTransientTokenRefreshError(err)
}

// syncCredentialState 让账号状态跟随配额结论，并返回是否需要向前端重推账号列表。
//
// 失效标记由 Refresher 在凭据类失败时统一写入；这里只负责广播，并把重新拉取成功的
// 失效账号或保留 ACTIVE 状态但残留历史 401/瞬态 EOF 报错的账号清理恢复：
// 一次成功抓取本身就证明 Access Token 可用，不必等续签巡检。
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

	switch account.Status {
	case model.AccountStatusExpired:
		// 既有失效原因不是凭据/瞬态恢复类问题时不擅自解除，交由对应流程处理。
		if account.LastErrorMessage != nil && !isRecoverableQuotaAccountError(*account.LastErrorMessage) {
			return false
		}
		return s.accountStore.MarkAccountStatus(account.ID, model.AccountStatusActive, nil) == nil
	case model.AccountStatusActive:
		if account.LastErrorMessage != nil && isRecoverableQuotaAccountError(*account.LastErrorMessage) {
			return s.accountStore.MarkAccountStatus(account.ID, model.AccountStatusActive, nil) == nil
		}
		return false
	default:
		return false
	}
}

// EmitAccountStatusChanged 在封禁账号经实测复核恢复 ACTIVE 时向前端与托盘广播最新账号列表。
func (s *QuotaService) EmitAccountStatusChanged() {
	if s != nil && s.eventBus != nil && s.accountStore != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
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

func skippedQuotaRefreshWithReason(account model.AccountInfo, reason string) model.QuotaRefreshResult {
	if strings.TrimSpace(reason) == "" {
		reason = "账号登录已过期，请重新登录"
	}
	return model.QuotaRefreshResult{
		AccountID: account.ID,
		Email:     account.Profile.Email,
		Success:   false,
		Skipped:   true,
		Message:   reason,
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
