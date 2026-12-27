package quota

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// EventBroadcaster 广播已成功提交的配额更新。
type EventBroadcaster interface {
	EmitQuotaUpdated(event model.QuotaUpdateEvent)
}

type refreshCall struct {
	directOnly             bool // 独立探测不产生完整额度快照，刷新调用方须等待后再抓取。
	probe                  bool
	batchProbe             bool
	done                   chan struct{}
	snapshot               *model.AccountQuotaSnapshot
	probeOutcome           ProbeOutcome
	restoredFromSuspension bool
	err                    error
	finishedAt             time.Time
}

// Refresher 统一单账号抓取、提交与广播，手动和自动入口共享在途任务及完成时间。
type Refresher struct {
	fetcher      *Fetcher
	accountStore *store.AccountStore
	broadcaster  EventBroadcaster
	mu           sync.Mutex
	inFlight     map[string]*refreshCall
	completed    map[string]*refreshCall
	claiming     map[string]bool
}

func NewRefresher(fetcher *Fetcher, accountStore *store.AccountStore, broadcaster EventBroadcaster) *Refresher {
	return &Refresher{
		fetcher: fetcher, accountStore: accountStore, broadcaster: broadcaster,
		inFlight: make(map[string]*refreshCall), completed: make(map[string]*refreshCall),
	}
}

func (r *Refresher) RefreshAccount(ctx context.Context, account model.AccountInfo) (*model.AccountQuotaSnapshot, error) {
	snap, _, _, err := r.RefreshSingleSince(ctx, account, time.Time{})
	return snap, err
}

// RefreshAccountSince 复用手动任务入队之后已完成的抓取，避免排队期间自动刷新后再补刷。
func (r *Refresher) RefreshAccountSince(ctx context.Context, account model.AccountInfo, since time.Time) (*model.AccountQuotaSnapshot, error) {
	return r.refresh(ctx, account, 0, since)
}

// RefreshAccountIfDue 在同一把锁内检查到期并占用任务，防止排队期间的手动刷新被重复执行。
// 未到期或已有在途任务时返回 (nil, nil)。
func (r *Refresher) RefreshAccountIfDue(ctx context.Context, account model.AccountInfo, interval time.Duration) (*model.AccountQuotaSnapshot, error) {
	if interval <= 0 {
		return nil, nil
	}
	return r.refresh(ctx, account, interval, time.Time{})
}

// RefreshAccountSinceWithProbe 在执行带/不带推理探针的刷新后，返回快照、探针结论及解封恢复标记。
func (r *Refresher) RefreshAccountSinceWithProbe(ctx context.Context, account model.AccountInfo, since time.Time) (*model.AccountQuotaSnapshot, ProbeOutcome, bool, error) {
	return r.refreshWithOutcome(ctx, account, 0, since, false)
}

// RefreshSingleSince 只有用户明确发起的单号操作才可以刷新已禁用的账号。
func (r *Refresher) RefreshSingleSince(ctx context.Context, account model.AccountInfo, since time.Time) (*model.AccountQuotaSnapshot, ProbeOutcome, bool, error) {
	return r.refreshWithOutcome(ctx, account, 0, since, true)
}

func (r *Refresher) refresh(ctx context.Context, account model.AccountInfo, interval time.Duration, since time.Time) (*model.AccountQuotaSnapshot, error) {
	snap, _, _, err := r.refreshWithOutcome(ctx, account, interval, since, false)
	return snap, err
}

func (r *Refresher) refreshWithOutcome(ctx context.Context, account model.AccountInfo, interval time.Duration, since time.Time, explicit bool) (*model.AccountQuotaSnapshot, ProbeOutcome, bool, error) {
	if r == nil || r.fetcher == nil {
		return nil, ProbeOutcome{}, false, fmt.Errorf("quota fetcher not initialized")
	}
	probe := shouldProbeInference(ctx)
	for {
		if err := ctx.Err(); err != nil {
			return nil, ProbeOutcome{}, false, err
		}
		// 同号探针可能在等待普通刷新结束。每次重新竞争都要检查，跳过不更新刷新时钟。
		if !explicit && (account.Disabled || r.accountStore != nil && r.accountStore.IsAccountDisabled(account.ID)) {
			return nil, ProbeOutcome{}, false, nil
		}
		r.mu.Lock()
		call := r.inFlight[account.ID]
		if call == nil {
			break // 持锁认领下一次抓取
		}
		r.mu.Unlock()
		if interval > 0 {
			return nil, ProbeOutcome{}, false, nil
		}
		select {
		case <-call.done:
			if !call.directOnly && (!probe || call.probe) {
				return call.snapshot, call.probeOutcome, call.restoredFromSuspension, call.err
			}
			// 控制面刷新不替代显式复核；等它提交后再竞争同号任务。
		case <-ctx.Done():
			return nil, ProbeOutcome{}, false, ctx.Err()
		}
	}
	last := r.completed[account.ID]
	fresh := !since.IsZero() && last != nil && (!probe || last.probe) && !last.finishedAt.Before(since)
	if interval > 0 {
		// 目录补查可提前触发一次。排队期间已经刷过的账号沿用正常周期，不占用下一次错峰。
		if (since.IsZero() || fresh) && r.refreshDelayLocked(account.ID, interval, time.Now()) > 0 {
			r.mu.Unlock()
			return nil, ProbeOutcome{}, false, nil
		}
	} else if fresh {
		r.mu.Unlock()
		return last.snapshot, last.probeOutcome, last.restoredFromSuspension, last.err
	}
	call := &refreshCall{probe: probe, batchProbe: probe && !explicit, done: make(chan struct{})}
	r.inFlight[account.ID] = call
	r.mu.Unlock()
	return r.runRefreshCall(ctx, account, call)
}

func (r *Refresher) runRefreshCall(ctx context.Context, account model.AccountInfo, call *refreshCall) (*model.AccountQuotaSnapshot, ProbeOutcome, bool, error) {
	r.emitRefreshState(account.ID)

	var state *inferenceProbeState
	if call.probe {
		state = &inferenceProbeState{}
		if call.batchProbe && r.accountStore != nil {
			state.skip = func() bool { return r.accountStore.IsAccountDisabled(account.ID) }
		}
		ctx = context.WithValue(ctx, inferenceProbeContextKey{}, state)
	}
	snap, restored, err := r.fetchAndCommitWithOutcome(ctx, account)
	if state != nil && state.skipped {
		call.probe = false // 不用仅有额度的结果替代显式单号探针。
	}
	call.snapshot = snap
	call.restoredFromSuspension = restored
	call.err = err
	if call.probe {
		call.probeOutcome = resolveFinalProbeOutcome(ctx, snap, err)
	}
	r.mu.Lock()
	// 失败同样计时，不能因快照未更新而在下一次检查时立即重试。
	call.finishedAt = time.Now()
	r.completed[account.ID] = call
	delete(r.inFlight, account.ID)
	close(call.done)
	r.mu.Unlock()
	// 探测超时也要结束前端的刷新态，不能等下一轮刷新才释放按钮。
	if ctx.Err() == nil || call.probe {
		r.emitRefreshState(account.ID)
	}
	return call.snapshot, call.probeOutcome, call.restoredFromSuspension, call.err
}

func resolveFinalProbeOutcome(ctx context.Context, snap *model.AccountQuotaSnapshot, fetchErr error) ProbeOutcome {
	outcome := readInferenceProbeOutcome(ctx)
	if fetchErr == nil && outcome.Status != "" {
		return outcome
	}
	if fetchErr != nil {
		if IsCredentialFailure(fetchErr) {
			return ProbeOutcome{
				Executed: false,
				Status:   model.AvailabilityProbeExpired,
				Message:  defaultProbeMessage(model.AvailabilityProbeExpired),
				RawError: fetchErr.Error(),
			}
		}
		return ProbeOutcome{
			Executed: false,
			Status:   model.AvailabilityProbeInconclusive,
			Message:  fetchErr.Error(),
			RawError: fetchErr.Error(),
		}
	}
	return deriveProbeOutcomeFromSnapshot(snap)
}

// emitRefreshState 在锁外通知，接收方可安全回读最新调度状态。
func (r *Refresher) emitRefreshState(accountID string) {
	if broadcaster, ok := r.broadcaster.(interface{ EmitQuotaRefreshState(string) }); ok {
		broadcaster.EmitQuotaRefreshState(accountID)
	}
}

// RefreshState 返回真实在途任务及最近尝试的计时，失败也遵守配置间隔。
func (r *Refresher) RefreshState(accountID string, interval time.Duration, now time.Time) model.QuotaRefreshState {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := model.QuotaRefreshState{
		AccountID: accountID, IsRefreshing: r.inFlight[accountID] != nil,
		IntervalSeconds: int(interval / time.Second),
	}
	if last := r.completed[accountID]; last != nil {
		state.LastAttemptAt = last.finishedAt.UnixMilli()
		if last.err != nil {
			state.LastError = last.err.Error()
		}
	} else if r.accountStore != nil {
		if snapshot, ok := r.accountStore.GetQuotaSnapshot(accountID); ok {
			state.LastAttemptAt = snapshot.FetchedAt
		}
	}
	if !state.IsRefreshing {
		if state.LastAttemptAt > 0 {
			state.NextRefreshAt = state.LastAttemptAt + interval.Milliseconds()
		} else {
			state.NextRefreshAt = now.UnixMilli()
		}
	}
	return state
}

// NextRefreshDelay 以最近完成的尝试为准；进程首次启动时参考持久化快照。
func (r *Refresher) NextRefreshDelay(accountID string, interval time.Duration, now time.Time) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.inFlight[accountID] != nil {
		return maxIdleWait
	}
	return r.refreshDelayLocked(accountID, interval, now)
}

func (r *Refresher) refreshDelayLocked(accountID string, interval time.Duration, now time.Time) time.Duration {
	var last time.Time
	if call := r.completed[accountID]; call != nil {
		last = call.finishedAt
	}
	if last.IsZero() && r.accountStore != nil {
		if snapshot, ok := r.accountStore.GetQuotaSnapshot(accountID); ok && snapshot.FetchedAt > 0 {
			last = time.UnixMilli(snapshot.FetchedAt)
		}
	}
	if last.IsZero() {
		return 0
	}
	return last.Add(interval).Sub(now)
}
