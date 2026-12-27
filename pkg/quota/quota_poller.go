package quota

import (
	"context"
	"hash/fnv"
	"log"
	"maps"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// QuotaPoller 是唯一的额度自动调度者，按实时活跃会话分类，逐账号判断到期。
type QuotaPoller struct {
	mu                     sync.Mutex
	refresher              *Refresher
	accountStore           *store.AccountStore
	configStore            *store.ConfigStore
	activeAccountsProvider func() []model.AccountInfo
	idleMu                 sync.RWMutex
	idleDetector           func() bool
	cancel                 context.CancelFunc
	done                   chan struct{}
	wake                   chan struct{}
	isRunning              bool
	catalogSince           map[string]time.Time // 目录补查按账号合并，只保留最近一次要求的刷新时间下限。
	refreshingMu           sync.Mutex
	refreshingAccountIDs   map[string]bool // 仅记录执行中的账号，值为派发时是否活跃。
	nextBackgroundAt       time.Time
	backgroundCursor       int
}

func NewQuotaPoller(
	fetcher *Fetcher,
	accountStore *store.AccountStore,
	configStore *store.ConfigStore,
	broadcaster EventBroadcaster,
	activeAccountsProvider func() []model.AccountInfo,
) *QuotaPoller {
	return NewQuotaPollerWithRefresher(
		NewRefresher(fetcher, accountStore, broadcaster), accountStore, configStore, activeAccountsProvider,
	)
}

// NewQuotaPollerWithRefresher 使用共享 Refresher 创建轮询器。
func NewQuotaPollerWithRefresher(
	refresher *Refresher,
	accountStore *store.AccountStore,
	configStore *store.ConfigStore,
	activeAccountsProvider func() []model.AccountInfo,
) *QuotaPoller {
	return &QuotaPoller{
		refresher: refresher, accountStore: accountStore, configStore: configStore,
		activeAccountsProvider: activeAccountsProvider,
		refreshingAccountIDs:   make(map[string]bool), wake: make(chan struct{}, 1),
	}
}

func (qp *QuotaPoller) Start(parent context.Context) {
	if qp.accountStore != nil && qp.refresher != nil && qp.refresher.fetcher != nil {
		quotas := qp.accountStore.QuotasSnapshotReadOnly()
		for _, account := range qp.accountStore.AccountsSnapshotReadOnly() {
			if snap, ok := quotas[account.ID]; ok {
				qp.refresher.fetcher.identities.LearnFromQuotaSnapshot(snap)
			}
		}
	}
	qp.mu.Lock()
	defer qp.mu.Unlock()
	if qp.isRunning {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	qp.cancel, qp.done, qp.isRunning = cancel, done, true
	go func() {
		defer close(done)
		qp.runLoop(ctx)
	}()
}

// Stop 取消并等待所有自动任务，禁止关闭后提交快照或广播。
func (qp *QuotaPoller) Stop() {
	qp.mu.Lock()
	if !qp.isRunning {
		qp.mu.Unlock()
		return
	}
	cancel := qp.cancel
	done := qp.done
	qp.cancel, qp.done, qp.isRunning = nil, nil, false
	qp.catalogSince = nil
	qp.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// Restart 仅用于生命周期重建；配置变更使用 Wake，不取消共享在途任务。
func (qp *QuotaPoller) Restart(parent context.Context) {
	qp.Stop()
	qp.Start(parent)
}

// Wake 合并连续配置通知，只重新计算等待时间，不重置刷新基准或强制抓取。
func (qp *QuotaPoller) Wake() {
	select {
	case qp.wake <- struct{}{}:
	default:
	}
}

// QueueCatalogRefresh 请求一次目录补查，和定时刷新共用活跃分类、并发上限和闲置错峰。
func (qp *QuotaPoller) QueueCatalogRefresh(ids []string, since time.Time) {
	cfg := qp.pollConfig()
	if !cfg.QuotaAutoRefreshEnabled {
		return
	}
	var active map[string]bool
	if !autoPollEnabled(cfg, false) {
		active = qp.activeIDs()
		if len(active) == 0 {
			return
		}
	}
	qp.mu.Lock()
	defer qp.mu.Unlock()
	if !qp.isRunning {
		return
	}
	for _, id := range ids {
		if autoPollEnabled(cfg, active[id]) && qp.accountStore != nil && !qp.accountStore.IsAccountDisabled(id) {
			qp.queueCatalogLocked(id, since)
		}
	}
	qp.Wake()
}

func (qp *QuotaPoller) queueCatalogLocked(id string, since time.Time) {
	if qp.catalogSince == nil {
		qp.catalogSince = make(map[string]time.Time)
	}
	if since.After(qp.catalogSince[id]) {
		qp.catalogSince[id] = since
	}
}

// SetIdleDetector 注入挂机闲置检测回调；闲置时自动放大非活跃后台巡检间隔，不影响活跃账号。
func (qp *QuotaPoller) SetIdleDetector(fn func() bool) {
	if qp == nil {
		return
	}
	qp.idleMu.Lock()
	qp.idleDetector = fn
	qp.idleMu.Unlock()
	qp.Wake()
}

func (qp *QuotaPoller) isBackgroundIdle() bool {
	if qp == nil {
		return false
	}
	qp.idleMu.RLock()
	fn := qp.idleDetector
	qp.idleMu.RUnlock()
	return fn != nil && fn()
}

const (
	maxIdleWait                   = 60 * time.Second
	disabledIdleWait              = 5 * time.Minute
	lowQuotaActiveInterval        = 45 * time.Second
	lowQuotaHeadroomPercent       = 10
	backgroundJitterMinInterval   = 30 * time.Second
	maxBackgroundPollJitter       = 120 * time.Second
	minBackgroundGap              = 3 * time.Second
	maxBackgroundGap              = 8 * time.Second
	idleBackgroundPollMinInterval = 2 * time.Hour
	idleBackgroundPollMaxInterval = 4 * time.Hour
	maxActiveRefreshConcurrency   = 4
)

// effectivePollInterval 为非活跃后台账号引入确定性正偏移抖动（0 ~ min(base/10, 120s)），
// 错开批量账号在同一秒集中触发拉取；RefreshState 仍展示基准配置间隔，保持状态视图一致。
func (qp *QuotaPoller) effectivePollInterval(cfg model.AppConfig, accountID string, active bool) time.Duration {
	base := qp.accountInterval(cfg, accountID, active)
	if active || base < backgroundJitterMinInterval || accountID == "" {
		return base
	}
	maxJitter := min(base/10, maxBackgroundPollJitter)
	if maxJitter <= time.Second {
		return base
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(accountID))
	offset := time.Duration(h.Sum64()%uint64(maxJitter/time.Second)) * time.Second
	return base + offset
}

func autoPollEnabled(cfg model.AppConfig, active bool) bool {
	return cfg.QuotaAutoRefreshEnabled && (active || cfg.QuotaBackgroundAutoRefreshEnabled == nil || *cfg.QuotaBackgroundAutoRefreshEnabled)
}

func (qp *QuotaPoller) runLoop(ctx context.Context) {
	var tasks sync.WaitGroup
	defer tasks.Wait()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-qp.wake:
		case <-timer.C:
		}
		timer.Reset(qp.checkAndTrigger(ctx, &tasks))
	}
}

func (qp *QuotaPoller) pollConfig() model.AppConfig {
	if qp.configStore != nil {
		if snap := qp.configStore.ReadOnlySnapshot(); snap != nil {
			return *snap
		}
		return qp.configStore.Get()
	}
	return store.DefaultAppConfig()
}

func (qp *QuotaPoller) activeIDs() map[string]bool {
	ids := make(map[string]bool)
	if qp.activeAccountsProvider != nil {
		for _, account := range qp.activeAccountsProvider() {
			ids[account.ID] = true
		}
	}
	return ids
}

func quotaInterval(cfg model.AppConfig, active bool) time.Duration {
	seconds := cfg.QuotaBackgroundIntervalSeconds
	fallback := model.DefaultQuotaBackgroundIntervalSeconds
	if active {
		seconds, fallback = cfg.QuotaActiveIntervalSeconds, model.DefaultQuotaActiveIntervalSeconds
	}
	if seconds <= 0 {
		seconds = fallback
	}
	return time.Duration(seconds) * time.Second
}

// accountInterval 仅在开启账号池调度时加快接近换号阈值的活跃账号刷新。
// 当主窗口与托盘均隐藏且长时间无代理流量时，自动放大非活跃后台账号巡检间隔，减少无效挂机请求。
func (qp *QuotaPoller) accountInterval(cfg model.AppConfig, accountID string, active bool) time.Duration {
	base := quotaInterval(cfg, active)
	if !active {
		if qp.isBackgroundIdle() {
			if scaled := min(max(base*4, idleBackgroundPollMinInterval), idleBackgroundPollMaxInterval); scaled > base {
				return scaled
			}
		}
		return base
	}
	if !cfg.AccountPoolRelayConfig.Enabled || qp.accountStore == nil || base <= lowQuotaActiveInterval {
		return base
	}
	snap, ok := qp.accountStore.QuotasSnapshotReadOnly()[accountID]
	if !ok {
		return base
	}
	if isNearRelayThreshold(&snap, cfg.AccountPoolRelayConfig.CandidateMinPercent) {
		return lowQuotaActiveInterval
	}
	return base
}

func isNearRelayThreshold(snap *model.AccountQuotaSnapshot, candidateMinPercent int) bool {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	threshold := model.EffectiveCandidateMinPercent(candidateMinPercent)
	ceiling := float64(min(threshold+lowQuotaHeadroomPercent, 100)) / 100.0
	near := func(q model.ModelQuotaInfo) bool {
		return !q.Disabled && !q.IsExhausted && q.RemainingFraction > 0 && q.RemainingFraction <= ceiling
	}
	isTrackedWindow := func(w model.QuotaWindow) bool {
		return w == model.QuotaWindowFiveHour || w == model.QuotaWindowWeekly
	}
	if len(snap.Groups) > 0 {
		for _, g := range snap.Groups {
			for _, b := range g.Buckets {
				if isTrackedWindow(b.Window) && near(b) {
					return true
				}
			}
		}
		return false
	}
	for _, m := range snap.Models {
		if isTrackedWindow(m.Window) && near(m) {
			return true
		}
	}
	return false
}

// RefreshState 与实际调度共用分类及计时，只读取内存和已加载的快照。
func (qp *QuotaPoller) RefreshState(accountID string) model.QuotaRefreshState {
	cfg := qp.pollConfig()
	var acc model.AccountInfo
	if qp.accountStore != nil {
		if found, err := qp.accountStore.GetAccount(context.Background(), accountID); err == nil && found != nil {
			acc = *found
		}
	}
	return qp.refreshState(acc, accountID, cfg, qp.activeIDs()[accountID], time.Now())
}

func (qp *QuotaPoller) RefreshStates() map[string]model.QuotaRefreshState {
	states := make(map[string]model.QuotaRefreshState)
	if qp == nil || qp.accountStore == nil || qp.refresher == nil {
		return states
	}
	cfg, active, now := qp.pollConfig(), qp.activeIDs(), time.Now()
	for _, account := range qp.accountStore.AccountsSnapshotReadOnly() {
		states[account.ID] = qp.refreshState(account, account.ID, cfg, active[account.ID], now)
	}
	return states
}

func (qp *QuotaPoller) refreshState(account model.AccountInfo, accountID string, cfg model.AppConfig, active bool, now time.Time) model.QuotaRefreshState {
	state := qp.refresher.RefreshState(accountID, qp.accountInterval(cfg, accountID, active), now)
	state.AutoRefreshEnabled = !account.Disabled && autoPollEnabled(cfg, active)
	state.IsActive = active
	if !state.AutoRefreshEnabled || (account.ID != "" && qp.shouldSkipAutoPoll(account)) {
		state.NextRefreshAt = 0
	}
	return state
}

// shouldSkipAutoPoll 跳过手动禁用、已确认封禁（ToS/403）或需要重新登录的账号，避免后台持续向风控或失效账号发请求；
// 显式单刷仍可用于复核。
func (qp *QuotaPoller) shouldSkipAutoPoll(account model.AccountInfo) bool {
	var snap *model.AccountQuotaSnapshot
	if qp.accountStore != nil {
		if existing, ok := qp.accountStore.QuotasSnapshotReadOnly()[account.ID]; ok {
			snap = &existing
		}
	}
	if account.Disabled || AccountNeedsReauth(account, snap) || account.IsSuspended() {
		return true
	}
	if IsConfirmedSuspensionSnapshot(snap) {
		return true
	}
	return false
}

// checkAndTrigger 由轮询循环串行调用。只派发当前有空位的账号，任务完成后由 Wake 重新判定。
// 闲置账号轮流取一个，避免短周期大号池反复刷新队首，也不让转为活跃的账号等在闲置队列里。
func (qp *QuotaPoller) checkAndTrigger(ctx context.Context, tasks *sync.WaitGroup) time.Duration {
	if ctx.Err() != nil || qp.accountStore == nil || qp.refresher == nil {
		return maxIdleWait
	}
	// 只把仍在等空位或错峰的补查放回队列，账号移除或关闭刷新后丢弃。
	qp.mu.Lock()
	catalog := qp.catalogSince
	qp.catalogSince = nil
	qp.mu.Unlock()
	cfg := qp.pollConfig()
	if !cfg.QuotaAutoRefreshEnabled {
		return disabledIdleWait
	}
	qp.refreshingMu.Lock()
	running := maps.Clone(qp.refreshingAccountIDs)
	start, nextBackground := qp.backgroundCursor, qp.nextBackgroundAt
	qp.refreshingMu.Unlock()
	activeSlots, backgroundFree := maxActiveRefreshConcurrency, true
	for _, active := range running {
		if active {
			activeSlots--
		} else {
			backgroundFree = false
		}
	}

	wait := min(maxIdleWait, quotaInterval(cfg, true))
	accounts, active, now := qp.accountStore.AccountsSnapshotReadOnly(), qp.activeIDs(), time.Now()
	for i := range accounts {
		index := (start + i) % len(accounts)
		account := accounts[index]
		id := account.ID
		isActive := active[id]
		if !autoPollEnabled(cfg, isActive) {
			continue
		}
		since := catalog[id]
		_, busy := running[id]
		blocked := busy || (isActive && activeSlots == 0) || (!isActive && !backgroundFree)
		if (blocked && since.IsZero()) || qp.shouldSkipAutoPoll(account) {
			continue
		}
		var delay time.Duration
		if since.IsZero() {
			delay = qp.refresher.NextRefreshDelay(id, qp.effectivePollInterval(cfg, id, isActive), now)
		}
		if !isActive {
			delay = max(delay, nextBackground.Sub(now))
		}
		if delay > 0 {
			wait = min(wait, delay)
		}
		if blocked || delay > 0 {
			if !since.IsZero() {
				qp.mu.Lock()
				if qp.isRunning {
					qp.queueCatalogLocked(id, since)
				}
				qp.mu.Unlock()
			}
			continue
		}
		qp.refreshingMu.Lock()
		if isActive {
			activeSlots--
		} else {
			backgroundFree = false
			qp.backgroundCursor = index + 1
		}
		qp.refreshingAccountIDs[id] = isActive
		qp.refreshingMu.Unlock()
		tasks.Go(func() {
			attempted := qp.refreshDueAccount(ctx, id, isActive, since)
			qp.refreshingMu.Lock()
			delete(qp.refreshingAccountIDs, id)
			if !isActive && attempted && ctx.Err() == nil {
				qp.nextBackgroundAt = time.Now().Add(minBackgroundGap + rand.N(maxBackgroundGap-minBackgroundGap))
			}
			qp.refreshingMu.Unlock()
			qp.Wake()
		})
	}
	// 只有尚未到期的正延迟参与计时，重复唤醒也不把剩余的零点几秒延长到整秒。
	return wait
}

// 发出请求前重新确认配置、活跃分类和凭据。分类变化时交给下一轮按新间隔派发。
func (qp *QuotaPoller) refreshDueAccount(ctx context.Context, id string, active bool, since time.Time) bool {
	if ctx.Err() != nil {
		return false
	}
	if qp.activeIDs()[id] != active {
		if !since.IsZero() {
			qp.QueueCatalogRefresh([]string{id}, since)
		}
		return false
	}
	cfg := qp.pollConfig()
	if !autoPollEnabled(cfg, active) {
		return false
	}
	account, err := qp.accountStore.GetAccount(ctx, id)
	if err != nil || account == nil || account.ID != id || qp.shouldSkipAutoPoll(*account) {
		return false
	}
	existing, ok := qp.accountStore.GetQuotaSnapshot(id)
	if !since.IsZero() && (account.Status == model.AccountStatusError || existing.IsForbidden || existing.IsError) {
		return false
	}
	if ok && since.IsZero() {
		ctx = WithBackgroundTierReuse(ctx, &existing)
	}
	interval := qp.effectivePollInterval(cfg, id, active)
	var snapshot *model.AccountQuotaSnapshot
	if since.IsZero() {
		snapshot, err = qp.refresher.RefreshAccountIfDue(ctx, *account, interval)
	} else {
		snapshot, err = qp.refresher.refresh(ctx, *account, interval, since)
	}
	if err != nil && ctx.Err() == nil {
		log.Printf("[QuotaPoller] account %s quota refresh failed: %v", id, err)
	}
	return snapshot != nil || err != nil
}
