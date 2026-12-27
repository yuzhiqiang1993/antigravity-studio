// Package quotas 编排手动、自动和登录后的额度刷新以及提交后的事件。
package quotas

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const accountRefreshTimeout = 45 * time.Second

// Service 组装手动刷新结果，并协调成功提交后的配额事件副作用。
type Service struct {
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
	Refresher                 *quota.Refresher
	proxyServer               *proxy.Server
	accountPool               *pool.AccountPool
	eventBus                  Events
	RefreshStateProvider      func(string) model.QuotaRefreshState
	OnRelayEligibilityChanged func()
	OnQuotaCommitted          func(string)
	OnUpstreamOutcome         func(*model.AccountInfo, error)
}

type refreshOrigin uint8

const (
	refreshBatch refreshOrigin = iota
	refreshAutomatic
	refreshSingle
)

type quotaRefreshCall struct {
	probe        bool
	forceProbe   bool
	origin       refreshOrigin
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

func New(
	fetcher *quota.Fetcher,
	accountStore *store.AccountStore,
	proxyServer *proxy.Server,
	accountPool *pool.AccountPool,
	eventBus Events,
) *Service {
	baseCtx, cancel := context.WithCancel(context.Background())
	service := &Service{
		baseCtx:         baseCtx,
		cancel:          cancel,
		manualSlots:     make(chan struct{}, 2),
		singleSlots:     make(chan struct{}, 2),
		probeBatchSlots: make(chan struct{}, 1),
		accountStore:    accountStore,
		proxyServer:     proxyServer,
		accountPool:     accountPool,
		eventBus:        eventBus,
	}
	service.Refresher = quota.NewRefresher(fetcher, accountStore, service)
	return service
}

// Close 取消手动批量/单账号后台刷新协程并等待其退出。
func (s *Service) Close() {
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

func (s *Service) spawnSharedRefresh(fn func(parent context.Context)) bool {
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

func (s *Service) RefreshAll(ctx context.Context) (map[string]model.QuotaRefreshResult, error) {
	return s.RefreshAllWithOptions(ctx, false)
}

// quotaCallLocked 要求持有 refreshMu。已完成任务仅保留至本次全刷结束，不是时间缓存。
func (s *Service) quotaCallLocked(accountID string, probe, forceProbe bool, origin refreshOrigin) (*quotaRefreshCall, bool) {
	explicit := origin == refreshSingle
	canReuse := func(call *quotaRefreshCall) bool {
		if call == nil || (probe && !call.probe) || (forceProbe && !call.forceProbe) || (explicit && call.skipped) {
			return false
		}
		// 等待者不得改变任务来源，尤其不能用普通单刷授权排队中的批量探针。
		if call.origin != origin {
			if !explicit || call.origin != refreshBatch || call.probe != probe {
				return false
			}
			if s.accountStore != nil && s.accountStore.IsAccountDisabled(accountID) {
				return false
			}
		}
		// 其余账号仍在排队时，已完成的探测不能替代用户新发起的单号复核。
		if explicit && probe {
			select {
			case <-call.done:
				return false
			default:
			}
		}
		return true
	}
	if call := s.refreshCalls[accountID]; canReuse(call) {
		return call, false
	}
	if !probe && s.refreshAll != nil {
		if call := s.refreshAll.calls[accountID]; canReuse(call) {
			return call, false
		}
	}
	if s.refreshCalls == nil {
		s.refreshCalls = make(map[string]*quotaRefreshCall)
	}
	call := &quotaRefreshCall{probe: probe, forceProbe: forceProbe, origin: origin, done: make(chan struct{}), requestedAt: time.Now()}
	s.refreshCalls[accountID] = call
	return call, true
}

func (s *Service) skipRefresh(call *quotaRefreshCall, account model.AccountInfo) bool {
	if call.origin == refreshSingle {
		return false
	}
	// 登录后的普通补刷可以更新受限快照，但不能绕过本机禁用或触发推理探针。
	if call.origin == refreshAutomatic && !account.Disabled {
		return false
	}
	reason := s.batchSkipReasonFor(account)
	if reason == "" {
		return false
	}
	s.markSkipped(call, reason)
	return true
}

func (s *Service) markSkipped(call *quotaRefreshCall, reason string) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	call.skipped = true
	call.skipReason = reason
}

func (s *Service) runQuotaCall(ctx context.Context, account model.AccountInfo, call *quotaRefreshCall, slots chan struct{}, batchJitter, probeBatch bool) {
	if slots == nil {
		slots = s.manualSlots
	}
	if ctx != nil && ctx.Err() != nil {
		call.err = ctx.Err()
	} else {
		select {
		case slots <- struct{}{}:
			if latest, err := s.accountStore.GetAccount(ctx, account.ID); err == nil {
				if s.skipRefresh(call, *latest) {
					<-slots
					break
				}
			}
			jitterOK := true
			if batchJitter {
				if probeBatch {
					jitterOK = network.SleepJitter(ctx, 600, 1400)
				} else {
					jitterOK = network.SleepJitter(ctx, 120, 280)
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
				} else if s.skipRefresh(call, *latest) {
					// 排队或抖动期间账号状态发生变化，跳过上游拉取。
				} else {
					refresh := s.Refresher.RefreshAccountSinceWithProbe
					if call.origin == refreshSingle {
						refresh = s.Refresher.RefreshSingleSince
					}
					if call.forceProbe || (call.probe && s.restricted(*latest)) {
						ctx = quota.WithInferenceProbe(ctx)
					}
					call.snapshot, call.probeOutcome, _, call.err = refresh(ctx, *latest, call.requestedAt)
					if call.snapshot == nil && call.err == nil {
						s.markSkipped(call, disabledSkipReason)
					} else if s.OnUpstreamOutcome != nil && ctx.Err() == nil {
						s.OnUpstreamOutcome(latest, call.err)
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

func (s *Service) runQuotaBatch(ctx context.Context, batch *quotaRefreshBatch, accounts []model.AccountInfo, calls []*quotaRefreshCall, owned []bool) {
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

func (s *Service) batchSkipReasonFor(account model.AccountInfo) string {
	var snap *model.AccountQuotaSnapshot
	if s != nil && s.accountStore != nil {
		if existing, ok := s.accountStore.GetQuotaSnapshot(account.ID); ok {
			snap = &existing
		}
	}
	return batchSkipReason(account, snap)
}

const disabledSkipReason = "账号已手动禁用，仍可单独刷新"

// SkipBatchRefresh 供原生确认框与后台派发共用同一跳过规则。
func SkipBatchRefresh(account model.AccountInfo, snap *model.AccountQuotaSnapshot) bool {
	return batchSkipReason(account, snap) != ""
}

func batchSkipReason(account model.AccountInfo, snap *model.AccountQuotaSnapshot) string {
	if account.Disabled {
		return disabledSkipReason
	}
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

func (s *Service) restricted(account model.AccountInfo) bool {
	snapshot, ok := s.accountStore.GetQuotaSnapshot(account.ID)
	return account.IsSuspended() || (ok && quota.IsConfirmedSuspensionSnapshot(&snapshot))
}

// RefreshAfterSignIn 沿用服务的后台上下文，不触发仅显式刷新使用的可用性探针。
func (s *Service) RefreshAfterSignIn(ctx context.Context, accountID string) error {
	_, err := s.refreshAccount(ctx, accountID, refreshAutomatic, nil)
	return err
}

// RefreshAfterWake 是唤醒后的自动补刷，不授予手动单刷权限。
func (s *Service) RefreshAfterWake(ctx context.Context, accountID string) (*model.QuotaRefreshResult, error) {
	return s.refreshAccount(ctx, accountID, refreshAutomatic, nil)
}

func (s *Service) RefreshAccount(ctx context.Context, accountID string) (*model.QuotaRefreshResult, error) {
	return s.refreshAccount(ctx, accountID, refreshSingle, nil)
}

func (s *Service) refreshAccount(ctx context.Context, accountID string, origin refreshOrigin, probeOverride *bool) (*model.QuotaRefreshResult, error) {
	explicit := origin == refreshSingle
	if s == nil || s.accountStore == nil || s.Refresher == nil {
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
	if !explicit && account.Disabled {
		result := skippedQuotaRefreshWithReason(*account, disabledSkipReason)
		return &result, nil
	}
	probe := explicit && s.restricted(*account)
	forceProbe := false
	if probeOverride != nil {
		probe = *probeOverride
		forceProbe = *probeOverride
	}
	s.refreshMu.Lock()
	call, owner := s.quotaCallLocked(account.ID, probe, forceProbe, origin)
	s.refreshMu.Unlock()
	if owner {
		run := func(parent context.Context) {
			callCtx, cancel := context.WithTimeout(parent, accountRefreshTimeout)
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
	if call.skipped {
		if explicit {
			// 复用的批量任务在排队期间被跳过，单刷仍应独立执行。
			return s.refreshAccount(ctx, accountID, origin, probeOverride)
		}
		result := skippedQuotaRefreshWithReason(*account, call.skipReason)
		return &result, nil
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
func (s *Service) RefreshAccountSince(ctx context.Context, accountID string, since time.Time) (*model.AccountQuotaSnapshot, error) {
	if s == nil || s.accountStore == nil || s.Refresher == nil {
		return nil, fmt.Errorf("quota service not initialized")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	latest, err := s.accountStore.GetAccount(ctx, accountID)
	if err != nil || latest == nil {
		return nil, fmt.Errorf("account not found: %s", accountID)
	}
	if latest.Disabled {
		return nil, nil
	}
	return s.Refresher.RefreshAccountSince(ctx, *latest, since)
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
