package quota

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// EventBroadcaster 广播已成功提交的配额更新。
type EventBroadcaster interface {
	EmitQuotaUpdated(event model.QuotaUpdateEvent)
}

type refreshCall struct {
	done       chan struct{}
	snapshot   *model.AccountQuotaSnapshot
	err        error
	finishedAt time.Time
}

// Refresher 统一单账号抓取、提交与广播，手动和自动入口共享在途任务及完成时间。
type Refresher struct {
	fetcher      *Fetcher
	accountStore *store.AccountStore
	broadcaster  EventBroadcaster
	mu           sync.Mutex
	inFlight     map[string]*refreshCall
	completed    map[string]*refreshCall
}

func NewRefresher(fetcher *Fetcher, accountStore *store.AccountStore, broadcaster EventBroadcaster) *Refresher {
	return &Refresher{
		fetcher: fetcher, accountStore: accountStore, broadcaster: broadcaster,
		inFlight: make(map[string]*refreshCall), completed: make(map[string]*refreshCall),
	}
}

func (r *Refresher) RefreshAccount(ctx context.Context, account model.AccountInfo) (*model.AccountQuotaSnapshot, error) {
	return r.refresh(ctx, account, 0, time.Time{})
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

func (r *Refresher) refresh(ctx context.Context, account model.AccountInfo, interval time.Duration, since time.Time) (*model.AccountQuotaSnapshot, error) {
	if r == nil || r.fetcher == nil {
		return nil, fmt.Errorf("quota fetcher not initialized")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r.mu.Lock()
	if call := r.inFlight[account.ID]; call != nil {
		r.mu.Unlock()
		if interval > 0 {
			return nil, nil
		}
		// 等待者只取消自己的等待；实际请求仍由发起者的生命周期控制。
		select {
		case <-call.done:
			return call.snapshot, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if last := r.completed[account.ID]; last != nil && !since.IsZero() && !last.finishedAt.Before(since) {
		r.mu.Unlock()
		return last.snapshot, last.err
	}
	if interval > 0 && r.refreshDelayLocked(account.ID, interval, time.Now()) > 0 {
		r.mu.Unlock()
		return nil, nil
	}
	call := &refreshCall{done: make(chan struct{})}
	r.inFlight[account.ID] = call
	r.mu.Unlock()

	call.snapshot, call.err = r.fetchAndCommit(ctx, account)
	r.mu.Lock()
	// 失败同样计时，不能因快照未更新而在下一次检查时立即重试。
	call.finishedAt = time.Now()
	r.completed[account.ID] = call
	delete(r.inFlight, account.ID)
	close(call.done)
	r.mu.Unlock()
	return call.snapshot, call.err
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

func (r *Refresher) fetchAndCommit(ctx context.Context, account model.AccountInfo) (*model.AccountQuotaSnapshot, error) {
	snapshot, err := r.fetcher.FetchAccountQuotaContext(ctx, account)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return nil, fmt.Errorf("quota fetch returned an empty snapshot")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.accountStore == nil {
		return snapshot, fmt.Errorf("account store not initialized")
	}
	if existing, ok := r.accountStore.GetQuotaSnapshot(account.ID); ok {
		preserveAuthoritativeTierEvidence(snapshot, existing)
	}
	if err := r.accountStore.SaveQuotaSnapshot(account.ID, *snapshot); err != nil {
		return snapshot, err
	}
	if r.broadcaster != nil {
		r.broadcaster.EmitQuotaUpdated(model.QuotaUpdateEvent{
			AccountID: account.ID,
			Email:     account.Profile.Email,
			Quota:     *snapshot,
		})
	}
	return snapshot, nil
}

// preserveAuthoritativeTierEvidence 当上游 loadCodeAssist 偶发漏返 paidTier（仅返回 currentTier=free-tier）时，
// 保留本地已确认的付费计划证据；若上游显式返回 paidTier.id=free-tier（真实降级），则以最新快照为准。
func preserveAuthoritativeTierEvidence(snapshot *model.AccountQuotaSnapshot, existing model.AccountQuotaSnapshot) {
	if snapshot == nil {
		return
	}
	if snapshot.IsForbidden || snapshot.IsError || strings.TrimSpace(snapshot.IneligibleReason) != "" {
		return
	}
	if strings.TrimSpace(snapshot.PaidTierID) != "" || strings.TrimSpace(snapshot.PaidTierName) != "" {
		return
	}
	if snapshot.IsPro || (snapshot.Tier != "" && snapshot.Tier != model.TierFree) {
		return
	}
	currentTierID := strings.TrimSpace(snapshot.CurrentTierID)
	if currentTierID != "" && !strings.EqualFold(currentTierID, "free-tier") {
		return
	}
	if existing.IsForbidden || existing.IsError || strings.TrimSpace(existing.IneligibleReason) != "" {
		return
	}
	existingPaidID := strings.TrimSpace(existing.PaidTierID)
	hasExistingPaid := existing.IsPro ||
		existing.Tier == model.TierPro ||
		existing.Tier == model.TierUltra ||
		existing.Tier == model.TierEnterprise ||
		(existingPaidID != "" && !strings.EqualFold(existingPaidID, "free-tier"))
	if !hasExistingPaid {
		return
	}
	if existing.Tier != "" && existing.Tier != model.TierFree {
		snapshot.Tier = existing.Tier
	} else {
		snapshot.Tier = model.TierPro
	}
	snapshot.IsPro = existing.IsPro ||
		snapshot.Tier == model.TierPro ||
		snapshot.Tier == model.TierUltra ||
		snapshot.Tier == model.TierEnterprise
	if existing.ProChannelTier != "" {
		snapshot.ProChannelTier = existing.ProChannelTier
	} else {
		snapshot.ProChannelTier = snapshot.Tier
	}
	if existingPaidID != "" && !strings.EqualFold(existingPaidID, "free-tier") {
		snapshot.PaidTierID = existing.PaidTierID
		snapshot.PaidTierName = existing.PaidTierName
	}
	if strings.TrimSpace(snapshot.CurrentTierID) == "" {
		snapshot.CurrentTierID = existing.CurrentTierID
	}
	if (snapshot.TierName == nil || strings.TrimSpace(*snapshot.TierName) == "") && existing.TierName != nil {
		name := *existing.TierName
		snapshot.TierName = &name
	}
	if snapshot.AICredits == nil && existing.AICredits != nil {
		credits := *existing.AICredits
		snapshot.AICredits = &credits
	}
}
