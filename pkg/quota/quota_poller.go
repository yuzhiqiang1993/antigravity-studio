package quota

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// EventBroadcaster 广播配额更新事件的抽象接口
type EventBroadcaster interface {
	EmitQuotaUpdated(event model.QuotaUpdateEvent)
}

// QuotaPoller 多线程/高并发配额智能轮询器 (1:1 对齐 CMP QuotaPoller.kt)
//
// 核心机制：
//  1. 双频调度：活跃账号（IDE/App 当前登录、接力池 serving 账号）按高频间隔轮询（默认 60s）；
//     后台非活跃账号按低频间隔轮询（默认 600s）；
//  2. 自适应并发：根据账号总数自适应限制并发数（8 ~ 32），防止瞬间打满网络；
//  3. 汇聚持久化：抓取结果写入 quotas.v1.json 并通过 EventBus 广播实时事件；
//  4. 动态配置响应：支持在配置更新后无缝热重启轮询调度。
type QuotaPoller struct {
	mu                      sync.Mutex
	fetcher                 *Fetcher
	accountStore            *store.AccountStore
	configStore             *store.ConfigStore
	broadcaster             EventBroadcaster
	activeAccountsProvider  func() []model.AccountInfo
	ctx                     context.Context
	cancel                  context.CancelFunc
	isRunning               bool
	lastActiveFetchTime     int64
	lastBackgroundFetchTime int64
	refreshingAccountIDs    map[string]bool
	refreshingMu            sync.RWMutex
}

// NewQuotaPoller 创建 QuotaPoller 实例
func NewQuotaPoller(
	fetcher *Fetcher,
	accountStore *store.AccountStore,
	configStore *store.ConfigStore,
	broadcaster EventBroadcaster,
	activeAccountsProvider func() []model.AccountInfo,
) *QuotaPoller {
	return &QuotaPoller{
		fetcher:                fetcher,
		accountStore:           accountStore,
		configStore:            configStore,
		broadcaster:            broadcaster,
		activeAccountsProvider: activeAccountsProvider,
		refreshingAccountIDs:   make(map[string]bool),
	}
}

// Start 启动后台智能轮询定时器
func (qp *QuotaPoller) Start() {
	qp.mu.Lock()
	defer qp.mu.Unlock()

	if qp.isRunning {
		return
	}

	qp.ctx, qp.cancel = context.WithCancel(context.Background())
	qp.isRunning = true

	go qp.runLoop(qp.ctx)
}

// Stop 优雅停止定时器
func (qp *QuotaPoller) Stop() {
	qp.mu.Lock()
	defer qp.mu.Unlock()

	if !qp.isRunning {
		return
	}

	if qp.cancel != nil {
		qp.cancel()
	}
	qp.isRunning = false
}

// Restart 热重启轮询定时器
func (qp *QuotaPoller) Restart() {
	qp.Stop()
	qp.Start()
}

// CalculateConcurrency 1:1 对齐 CMP 根据账号总数自适应计算并发度
func CalculateConcurrency(accountsCount int) int {
	dynamic := (accountsCount + 1) / 2
	if dynamic < 8 {
		return 8
	}
	if dynamic > 32 {
		return 32
	}
	return dynamic
}

func (qp *QuotaPoller) runLoop(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			qp.checkAndTrigger(ctx)
		}
	}
}

func (qp *QuotaPoller) checkAndTrigger(ctx context.Context) {
	if qp.configStore == nil || qp.accountStore == nil || qp.fetcher == nil {
		return
	}

	cfg := qp.configStore.Get()
	if !cfg.QuotaAutoRefreshEnabled {
		return
	}

	activeIntervalSec := cfg.QuotaActiveIntervalSeconds
	if activeIntervalSec <= 0 {
		activeIntervalSec = 60
	}
	bgIntervalSec := cfg.QuotaBackgroundIntervalSeconds
	if bgIntervalSec <= 0 {
		bgIntervalSec = 600
	}

	activeIntervalMs := int64(activeIntervalSec) * 1000
	bgIntervalMs := int64(bgIntervalSec) * 1000

	now := time.Now().UnixMilli()
	shouldFetchActive := (now - qp.lastActiveFetchTime) >= activeIntervalMs
	shouldFetchBg := (now - qp.lastBackgroundFetchTime) >= bgIntervalMs

	if !shouldFetchActive && !shouldFetchBg {
		return
	}

	accounts := qp.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return
	}

	var activeAccounts []model.AccountInfo
	if qp.activeAccountsProvider != nil {
		activeAccounts = qp.activeAccountsProvider()
	}

	// 1. 高频刷新活跃账号
	if shouldFetchActive {
		qp.lastActiveFetchTime = now
		if len(activeAccounts) > 0 {
			go qp.refreshBatch(ctx, activeAccounts, 8)
		}
	}

	// 2. 低频刷新后台账号
	if shouldFetchBg {
		qp.lastBackgroundFetchTime = now
		activeMap := make(map[string]bool)
		for _, a := range activeAccounts {
			activeMap[a.ID] = true
		}

		var bgAccounts []model.AccountInfo
		for _, a := range accounts {
			if !activeMap[a.ID] {
				bgAccounts = append(bgAccounts, a)
			}
		}

		if len(bgAccounts) > 0 {
			concurrency := CalculateConcurrency(len(bgAccounts))
			go qp.refreshBatch(ctx, bgAccounts, concurrency)
		}
	}
}

func (qp *QuotaPoller) refreshBatch(ctx context.Context, accounts []model.AccountInfo, concurrency int) {
	if len(accounts) == 0 || concurrency <= 0 {
		return
	}

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for _, acc := range accounts {
		select {
		case <-ctx.Done():
			return
		default:
		}

		qp.refreshingMu.Lock()
		if qp.refreshingAccountIDs[acc.ID] {
			qp.refreshingMu.Unlock()
			continue
		}
		qp.refreshingAccountIDs[acc.ID] = true
		qp.refreshingMu.Unlock()

		wg.Add(1)
		go func(target model.AccountInfo) {
			defer wg.Done()
			defer func() {
				qp.refreshingMu.Lock()
				delete(qp.refreshingAccountIDs, target.ID)
				qp.refreshingMu.Unlock()
			}()

			sem <- struct{}{}
			defer func() { <-sem }()

			snapshot, err := qp.fetcher.FetchAccountQuota(target)
			if err != nil || snapshot == nil {
				return
			}

			// 保存快照并广播
			_ = qp.accountStore.SaveQuotaSnapshot(target.ID, *snapshot)
			if qp.broadcaster != nil {
				qp.broadcaster.EmitQuotaUpdated(model.QuotaUpdateEvent{
					AccountID: target.ID,
					Email:     target.Profile.Email,
					Quota:     *snapshot,
				})
			}
		}(acc)
	}

	wg.Wait()
}

// RefreshSingle 手动立即刷新单个账号并落盘
func (qp *QuotaPoller) RefreshSingle(account model.AccountInfo) (*model.AccountQuotaSnapshot, error) {
	if qp.fetcher == nil {
		return nil, fmt.Errorf("quota fetcher not initialized")
	}

	snapshot, err := qp.fetcher.FetchAccountQuota(account)
	if err != nil {
		return nil, err
	}
	if snapshot != nil && qp.accountStore != nil {
		_ = qp.accountStore.SaveQuotaSnapshot(account.ID, *snapshot)
		if qp.broadcaster != nil {
			qp.broadcaster.EmitQuotaUpdated(model.QuotaUpdateEvent{
				AccountID: account.ID,
				Email:     account.Profile.Email,
				Quota:     *snapshot,
			})
		}
	}
	return snapshot, nil
}
