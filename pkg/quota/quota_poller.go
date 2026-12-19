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
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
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
	activeSlots            chan struct{}
	backgroundSlots        chan struct{}
	isRunning              bool
	refreshingAccountIDs   map[string]bool
	refreshingMu           sync.RWMutex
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
		activeSlots: make(chan struct{}, maxActiveRefreshConcurrency), backgroundSlots: make(chan struct{}, maxBackgroundRefreshConcurrency),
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
	maxIdleWait                     = 60 * time.Second
	disabledIdleWait                = 5 * time.Minute
	lowQuotaActiveInterval          = 45 * time.Second
	lowQuotaHeadroomPercent         = 10
	backgroundJitterMinInterval     = 30 * time.Second
	maxBackgroundPollJitter         = 120 * time.Second
	idleBackgroundPollMinInterval   = 2 * time.Hour
	idleBackgroundPollMaxInterval   = 4 * time.Hour
	maxBackgroundRefreshConcurrency = 2
	maxActiveRefreshConcurrency     = 4
)

var pollerBgJitterFn = defaultPollerBgJitter

func defaultPollerBgJitter(ctx context.Context) bool {
	return network.SleepContext(ctx, time.Duration(500+rand.IntN(1001))*time.Millisecond)
}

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

func splitDueAccounts(due []model.AccountInfo, active map[string]bool) (activeDue, bgDue []model.AccountInfo) {
	for _, acc := range due {
		if active[acc.ID] {
			activeDue = append(activeDue, acc)
		} else {
			bgDue = append(bgDue, acc)
		}
	}
	return activeDue, bgDue
}

func (qp *QuotaPoller) runLoop(ctx context.Context) {
	var tasks sync.WaitGroup
	defer tasks.Wait()
	for {
		timer := time.NewTimer(qp.nextWait())
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-qp.wake:
			timer.Stop()
			qp.checkAndTrigger(ctx, &tasks)
		case <-timer.C:
			qp.checkAndTrigger(ctx, &tasks)
		}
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

// accountInterval 在活跃账号余量逼近换号阈值时自动加密刷新频率，减少长刷新空档内把 5h 或周额度打穿的幅度；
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
	if qp.accountStore == nil || base <= lowQuotaActiveInterval {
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
	if qp.accountStore == nil || qp.refresher == nil {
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
	state.AutoRefreshEnabled = cfg.QuotaAutoRefreshEnabled
	state.IsActive = active
	if !state.AutoRefreshEnabled || (account.ID != "" && qp.shouldSkipAutoPoll(account)) {
		state.NextRefreshAt = 0
	}
	return state
}

// shouldSkipAutoPoll 跳过已确认封禁（ToS/403）或需要重新登录的账号，避免后台持续向风控或失效账号发请求；
// 显式单刷仍可用于复核。
func (qp *QuotaPoller) shouldSkipAutoPoll(account model.AccountInfo) bool {
	var snap *model.AccountQuotaSnapshot
	if qp.accountStore != nil {
		if existing, ok := qp.accountStore.QuotasSnapshotReadOnly()[account.ID]; ok {
			snap = &existing
		}
	}
	if AccountNeedsReauth(account, snap) || account.IsSuspended() {
		return true
	}
	if IsConfirmedSuspensionSnapshot(snap) {
		return true
	}
	return false
}

func (qp *QuotaPoller) nextWait() time.Duration {
	if qp.accountStore == nil || qp.refresher == nil {
		return maxIdleWait
	}
	cfg := qp.pollConfig()
	if !cfg.QuotaAutoRefreshEnabled {
		return disabledIdleWait
	}
	// 即使当前没有活跃账号，也定期感知分类变化；不使用 1s 空转轮询。
	wait := min(maxIdleWait, quotaInterval(cfg, true))
	active := qp.activeIDs()
	refreshing := qp.refreshingSnapshot()
	now := time.Now()
	for _, account := range qp.accountStore.AccountsSnapshotReadOnly() {
		if !refreshing[account.ID] && !qp.shouldSkipAutoPoll(account) {
			wait = min(wait, qp.refresher.NextRefreshDelay(account.ID, qp.effectivePollInterval(cfg, account.ID, active[account.ID]), now))
		}
	}
	return max(time.Second, wait)
}

// refreshingSnapshot 复制在途账号集合，避免持 refreshingMu 调用 Refresher（其内部另有锁）。
func (qp *QuotaPoller) refreshingSnapshot() map[string]bool {
	qp.refreshingMu.RLock()
	defer qp.refreshingMu.RUnlock()
	return maps.Clone(qp.refreshingAccountIDs)
}

func (qp *QuotaPoller) checkAndTrigger(ctx context.Context, tasks *sync.WaitGroup) {
	if ctx.Err() != nil || qp.accountStore == nil || qp.refresher == nil {
		return
	}
	cfg := qp.pollConfig()
	if !cfg.QuotaAutoRefreshEnabled {
		return
	}
	active := qp.activeIDs()
	// 已在排队/执行的账号跳过：任务完成时的 Wake 不应为它们再派发空批次。
	refreshing := qp.refreshingSnapshot()
	now := time.Now()
	var due []model.AccountInfo
	for _, account := range qp.accountStore.AccountsSnapshotReadOnly() {
		if refreshing[account.ID] || qp.shouldSkipAutoPoll(account) {
			continue
		}
		if qp.refresher.NextRefreshDelay(account.ID, qp.effectivePollInterval(cfg, account.ID, active[account.ID]), now) <= 0 {
			due = append(due, store.SnapshotAccount(account))
		}
	}
	if len(due) == 0 {
		return
	}
	activeDue, bgDue := splitDueAccounts(due, active)
	if len(activeDue) > 0 {
		tasks.Add(1)
		go func() {
			defer tasks.Done()
			qp.refreshBatch(ctx, activeDue, true, false)
		}()
	}
	if len(bgDue) > 0 {
		useJitter := len(bgDue) > 1 && quotaInterval(cfg, false) >= backgroundJitterMinInterval
		tasks.Add(1)
		go func() {
			defer tasks.Done()
			qp.refreshBatch(ctx, bgDue, false, useJitter)
		}()
	}
}

func (qp *QuotaPoller) refreshBatch(ctx context.Context, accounts []model.AccountInfo, active, useJitter bool) {
	slots := qp.backgroundSlots
	if active {
		slots = qp.activeSlots
	}
	var wg sync.WaitGroup
	for i, account := range accounts {
		if ctx.Err() != nil {
			break
		}
		qp.refreshingMu.Lock()
		if qp.refreshingAccountIDs[account.ID] {
			qp.refreshingMu.Unlock()
			continue
		}
		qp.refreshingAccountIDs[account.ID] = true
		qp.refreshingMu.Unlock()
		wg.Add(1)
		go func(idx int, target model.AccountInfo) {
			defer wg.Done()
			defer func() {
				qp.refreshingMu.Lock()
				delete(qp.refreshingAccountIDs, target.ID)
				qp.refreshingMu.Unlock()
				qp.Wake()
			}()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			if useJitter && idx > 0 {
				if fn := pollerBgJitterFn; fn != nil && !fn(ctx) {
					return
				}
			}
			// 出队后重读开关、凭据和到期状态；等待期间可能已有手动刷新。
			cfg := qp.pollConfig()
			if !cfg.QuotaAutoRefreshEnabled || ctx.Err() != nil {
				return
			}
			if qp.accountStore != nil {
				latest, err := qp.accountStore.GetAccount(ctx, target.ID)
				if err != nil || latest == nil || qp.shouldSkipAutoPoll(*latest) {
					return
				}
				target = *latest
			}
			interval := qp.effectivePollInterval(cfg, target.ID, active)
			pollCtx := ctx
			if qp.accountStore != nil {
				if existing, ok := qp.accountStore.GetQuotaSnapshot(target.ID); ok {
					pollCtx = WithBackgroundTierReuse(ctx, &existing)
				}
			}
			if _, err := qp.refresher.RefreshAccountIfDue(pollCtx, target, interval); err != nil && ctx.Err() == nil {
				log.Printf("[QuotaPoller] account %s quota refresh failed: %v", target.ID, err)
			}
		}(i, account)
	}
	wg.Wait()
}
