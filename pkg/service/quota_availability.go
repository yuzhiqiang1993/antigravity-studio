package service

import (
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
)

var availabilityBatchJitterFn = defaultAvailabilityBatchJitter

func defaultAvailabilityBatchJitter(ctx context.Context) bool {
	return network.SleepContext(ctx, time.Duration(600+rand.IntN(801))*time.Millisecond)
}

func waitAvailabilityBatchJitter(ctx context.Context) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	fn := availabilityBatchJitterFn
	if fn == nil {
		return true
	}
	return fn(ctx)
}

func applyProbeOutcomeToRefreshResult(result *model.QuotaRefreshResult, outcome quota.ProbeOutcome) {
	if result == nil || (!outcome.Executed && outcome.Status == "") {
		return
	}
	result.ProbeExecuted = outcome.Executed
	result.ProbeStatus = outcome.Status
	result.ProbeMessage = outcome.Message
}

// RefreshAllWithOptions 刷新全部可刷新账号配额，并按需串行执行轻量推理探针检测 TOS 服务可用性。
func (s *QuotaService) RefreshAllWithOptions(ctx context.Context, checkAvailability bool) (map[string]model.QuotaRefreshResult, error) {
	if s == nil || s.accountStore == nil || s.refresher == nil {
		return nil, fmt.Errorf("quota service not initialized")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var batch *quotaRefreshBatch
	for {
		s.refreshMu.Lock()
		existing := s.refreshAll
		if existing != nil && checkAvailability && !existing.probe {
			s.refreshMu.Unlock()
			select {
			case <-existing.done:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if existing != nil {
			batch = existing
			s.refreshMu.Unlock()
			break
		}

		accounts := s.accountStore.GetAccounts()
		quotas := s.accountStore.QuotasSnapshotReadOnly()
		pending := make([]model.AccountInfo, 0, len(accounts))
		results := make(map[string]model.QuotaRefreshResult, len(accounts))
		for _, account := range accounts {
			var snap *model.AccountQuotaSnapshot
			if q, ok := quotas[account.ID]; ok {
				snap = &q
			}
			if reason := batchSkipReason(account, snap); reason != "" {
				results[account.ID] = skippedQuotaRefreshWithReason(account, reason)
				continue
			}
			pending = append(pending, account)
		}
		if len(pending) == 0 {
			s.refreshMu.Unlock()
			return results, nil
		}

		batch = &quotaRefreshBatch{
			probe:   checkAvailability,
			done:    make(chan struct{}),
			calls:   make(map[string]*quotaRefreshCall, len(pending)),
			results: results,
		}
		s.refreshAll = batch
		calls := make([]*quotaRefreshCall, len(pending))
		owned := make([]bool, len(pending))
		for i, account := range pending {
			calls[i], owned[i] = s.quotaCallLocked(account.ID, checkAvailability, checkAvailability, false)
			batch.calls[account.ID] = calls[i]
		}
		batchTimeout := 3 * time.Minute
		if checkAvailability {
			batchTimeout = max(3*time.Minute, min(15*time.Minute, time.Duration(len(pending))*30*time.Second))
		}
		if !s.spawnSharedRefresh(func(parent context.Context) {
			batchCtx, batchCancel := context.WithTimeout(parent, batchTimeout)
			defer batchCancel()
			s.runQuotaBatch(batchCtx, batch, pending, calls, owned)
		}) {
			s.refreshAll = nil
			for i, account := range pending {
				if owned[i] {
					close(calls[i].done)
					delete(s.refreshCalls, account.ID)
				}
			}
			close(batch.done)
			s.refreshMu.Unlock()
			return nil, context.Canceled
		}
		s.refreshMu.Unlock()
		break
	}

	select {
	case <-batch.done:
		return maps.Clone(batch.results), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// RefreshAccountWithOptions 单独刷新指定账号配额，并严格按用户选择决定是否附带推理探针。
func (s *QuotaService) RefreshAccountWithOptions(ctx context.Context, accountID string, checkAvailability bool) (*model.QuotaRefreshResult, error) {
	return s.refreshAccount(ctx, accountID, true, &checkAvailability)
}

// CheckAccountAvailability 单独对指定账号发起反重力 TOS 服务可用性推理探针。
func (s *QuotaService) CheckAccountAvailability(ctx context.Context, accountID string) (*model.AccountAvailabilityCheckResult, error) {
	if s == nil || s.accountStore == nil || s.refresher == nil {
		return nil, fmt.Errorf("quota service not initialized")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	account, err := s.accountStore.GetAccount(ctx, accountID)
	if err != nil || account.ID != accountID {
		return nil, fmt.Errorf("account not found: %s", accountID)
	}

	slots := s.singleSlots
	if slots == nil {
		slots = make(chan struct{}, 2)
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	callCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	res, err := s.refresher.CheckAccountAvailability(callCtx, *account)
	if err != nil {
		return nil, err
	}
	if res != nil && s.onUpstreamOutcome != nil && res.Status == model.AvailabilityProbeAvailable && callCtx.Err() == nil {
		if latest, getErr := s.accountStore.GetAccount(callCtx, accountID); getErr == nil && latest != nil {
			s.onUpstreamOutcome(latest, nil)
		}
	}
	return res, nil
}
