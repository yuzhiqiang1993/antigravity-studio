package auth

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type accountWakeCandidatesFn func(
	ctx context.Context,
	account *model.AccountInfo,
	token string,
	candidates []string,
	prompt string,
	registry *network.Registry,
	writeProject network.ProjectIDWriter,
) (*AccountWakeResult, error)

// 手动停止仅取消后续探测，保留已取得的结果。同号新任务还会阻止旧结果回写。
type singleWakeRun struct {
	stop      context.CancelFunc
	supersede context.CancelFunc
}

type AccountWakeRunner struct {
	identities        *store.OfficialIdentityRegistry
	mu                sync.Mutex
	account           *store.AccountStore
	registry          *network.Registry
	refresh           func(ctx context.Context, refreshToken string) (string, int64, error)
	getOfficialModels func() []model.OfficialCatalogModel
	wake              accountWakeCandidatesFn
	userAgentProvider func() string
	onProgress        func(model.AccountWakeProgress)
	onChanged         func()
	progress          model.AccountWakeProgress
	cancel            context.CancelFunc
	runID             uint64
	singleRuns        map[string]*singleWakeRun
	notifyMu          sync.Mutex
	progressSeq       uint64
	lastEmittedSeq    uint64
}

func NewAccountWakeRunner(
	identities *store.OfficialIdentityRegistry,
	accountStore *store.AccountStore,
	registry *network.Registry,
	refresh func(ctx context.Context, refreshToken string) (string, int64, error),
	getOfficialModels func() []model.OfficialCatalogModel,
	onProgress func(model.AccountWakeProgress),
	onChanged func(),
) *AccountWakeRunner {
	return &AccountWakeRunner{
		identities:        identities,
		account:           accountStore,
		registry:          registry,
		refresh:           refresh,
		getOfficialModels: getOfficialModels,
		wake:              WakeAccountWithCandidatesContext,
		onProgress:        onProgress,
		onChanged:         onChanged,
		progress: model.AccountWakeProgress{
			States: map[string]model.AccountWakeItemState{},
		},
		singleRuns: make(map[string]*singleWakeRun),
	}
}

// SetUserAgentProvider 注入可选宿主 User-Agent 解析器。
func (r *AccountWakeRunner) SetUserAgentProvider(fn func() string) {
	r.mu.Lock()
	r.userAgentProvider = fn
	r.mu.Unlock()
}

func (r *AccountWakeRunner) getUserAgentProvider() func() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.userAgentProvider
}

func (r *AccountWakeRunner) GetProgress() model.AccountWakeProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshotLocked()
}

func (r *AccountWakeRunner) Prepare(accounts []model.AccountInfo) model.AccountWakeProgress {
	r.mu.Lock()
	if r.progress.IsRunning {
		snap := r.snapshotLocked()
		r.mu.Unlock()
		return snap
	}
	states := make(map[string]model.AccountWakeItemState, len(accounts))
	selected := 0
	for _, account := range accounts {
		existing, has := r.progress.States[account.ID]
		isSelected := has && existing.IsSelected
		if !has {
			isSelected = hasWakeCredentials(account) &&
				!account.IsSuspended() &&
				!(account.Status == model.AccountStatusExpired && strings.TrimSpace(account.Tokens.RefreshToken) == "")
		}
		if account.Disabled {
			isSelected = false
		}
		if isSelected {
			selected++
		}
		states[account.ID] = model.AccountWakeItemState{
			AccountID:  account.ID,
			Email:      account.Profile.Email,
			Status:     model.AccountWakeStatusPending,
			IsSelected: isSelected,
		}
	}
	r.progress = model.AccountWakeProgress{
		IsRunning:  false,
		TotalCount: selected,
		States:     states,
	}
	snap, seq := r.takeProgressLocked()
	r.mu.Unlock()
	r.emitProgress(snap, seq)
	return snap
}

func (r *AccountWakeRunner) SetSelected(accountIDs []string, selected bool) model.AccountWakeProgress {
	r.mu.Lock()
	if r.progress.IsRunning {
		snap := r.snapshotLocked()
		r.mu.Unlock()
		return snap
	}
	if len(accountIDs) == 0 {
		for id, state := range r.progress.States {
			state.IsSelected = selected
			r.progress.States[id] = state
		}
	} else {
		targets := make(map[string]bool, len(accountIDs))
		for _, id := range accountIDs {
			targets[id] = true
		}
		for id, state := range r.progress.States {
			if targets[id] {
				state.IsSelected = selected
				r.progress.States[id] = state
			}
		}
	}
	r.recountLocked()
	snap, seq := r.takeProgressLocked()
	r.mu.Unlock()
	r.emitProgress(snap, seq)
	return snap
}

func (r *AccountWakeRunner) Start(parentCtx context.Context, req model.AccountWakeRequest) error {
	r.mu.Lock()
	deferredUnlock := true
	defer func() {
		if deferredUnlock {
			r.mu.Unlock()
		}
	}()
	if r.progress.IsRunning {
		return fmt.Errorf("唤醒任务正在进行中")
	}
	if r.account == nil {
		return fmt.Errorf("账号存储未初始化")
	}
	targets, err := parseWakeTargets(req.Targets)
	if err != nil {
		return err
	}
	targetAccounts, err := selectWakeTargetAccounts(r.account.GetAccounts(), r.progress.States, req.AccountIDs)
	if err != nil {
		return err
	}
	concurrency := min(max(req.Concurrency, 1), min(2, len(targetAccounts)))
	states := r.snapshotLocked().States
	for _, account := range targetAccounts {
		state := states[account.ID]
		state.AccountID = account.ID
		state.Email = account.Profile.Email
		state.Status = model.AccountWakeStatusPending
		state.IsSelected = true
		states[account.ID] = state
	}
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	r.cancel = cancel
	r.runID++
	runID := r.runID
	r.progress = model.AccountWakeProgress{
		IsRunning:  true,
		TotalCount: len(targetAccounts),
		States:     states,
	}
	snap, seq := r.takeProgressLocked()
	deferredUnlock = false
	r.mu.Unlock()
	r.emitProgress(snap, seq)

	go r.run(ctx, runID, targetAccounts, targets, req, concurrency)
	return nil
}

func (r *AccountWakeRunner) Stop() model.AccountWakeProgress {
	r.mu.Lock()
	cancel := r.cancel
	r.cancel = nil
	r.runID++
	r.progress.IsRunning = false
	for id, state := range r.progress.States {
		if state.Status == model.AccountWakeStatusRunning {
			state.Status = model.AccountWakeStatusPending
			r.progress.States[id] = state
		}
	}
	snap, seq := r.takeProgressLocked()
	r.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	r.emitProgress(snap, seq)
	return snap
}

// StopSingle 中止指定账号的快捷唤醒任务。
func (r *AccountWakeRunner) StopSingle(accountID string) {
	r.mu.Lock()
	run := r.singleRuns[accountID]
	r.mu.Unlock()
	if run != nil {
		run.stop()
	}
}

// WakeSingle 快捷唤醒指定单个账号（支持 targets 并发探测与独立生命周期）。
func (r *AccountWakeRunner) WakeSingle(
	ctx context.Context,
	accountID string,
	targets []model.AccountWakeTarget,
	prompt string,
) (*model.AccountWakeItemState, error) {
	if r.account == nil {
		return nil, fmt.Errorf("账号存储未初始化")
	}
	targetAccount, err := findWakeTargetAccount(r.account.GetAccounts(), accountID)
	if err != nil {
		return nil, err
	}
	targetMap, err := parseWakeTargets(targets)
	if err != nil {
		return nil, err
	}

	ownerCtx, supersede := context.WithCancel(ctx)
	defer supersede()
	subCtx, stop := context.WithCancel(ownerCtx)
	defer stop()
	run := &singleWakeRun{stop: stop, supersede: supersede}
	r.mu.Lock()
	if previous := r.singleRuns[accountID]; previous != nil {
		previous.supersede()
	}
	r.singleRuns[accountID] = run
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		if r.singleRuns[accountID] == run {
			delete(r.singleRuns, accountID)
		}
		r.mu.Unlock()
	}()

	token := r.accessToken(subCtx, *targetAccount)
	outcome := r.executeSingleAccountWake(subCtx, *targetAccount, token, targetMap, prompt, func(partial model.AccountWakeItemState) {
		r.mu.Lock()
		if r.progress.IsRunning || r.onProgress == nil || r.singleRuns[accountID] != run || subCtx.Err() != nil {
			r.mu.Unlock()
			return
		}
		out, seq := r.takeProgressLocked()
		r.mu.Unlock()
		out.States[accountID] = partial
		r.emitProgress(out, seq)
	})

	r.persistWakeAccountStatuses(ownerCtx, accountID, outcome)
	return &outcome.state, nil
}

func (r *AccountWakeRunner) run(
	ctx context.Context,
	runID uint64,
	accounts []model.AccountInfo,
	targets map[model.AccountWakeTarget]bool,
	req model.AccountWakeRequest,
	concurrency int,
) {
	sem := make(chan struct{}, concurrency)
	breaker := newBatchRiskBreaker()
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Add(1)
		go func(idx int, account model.AccountInfo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			routeKey := accountRouteKey(account)
			if reason := breaker.TrippedReason(routeKey); reason != "" {
				r.markWakeTripped(runID, account.ID, reason)
				return
			}
			if idx > 0 && len(accounts) > 1 && !waitAccountJitter(ctx) {
				return
			}
			if ctx.Err() != nil {
				return
			}
			if reason := breaker.TrippedReason(routeKey); reason != "" {
				r.markWakeTripped(runID, account.ID, reason)
				return
			}
			r.wakeOne(ctx, runID, account, targets, req, breaker, routeKey)
		}(i, account)
	}
	wg.Wait()
	r.mu.Lock()
	if r.runID != runID {
		r.mu.Unlock()
		return
	}
	r.progress.IsRunning = false
	for id, state := range r.progress.States {
		if state.Status == model.AccountWakeStatusRunning {
			state.Status = model.AccountWakeStatusPending
			r.progress.States[id] = state
		}
	}
	cancel := r.cancel
	r.cancel = nil
	snap, seq := r.takeProgressLocked()
	r.mu.Unlock()
	cancel()
	r.emitProgress(snap, seq)
}

func (r *AccountWakeRunner) markWakeTripped(runID uint64, accountID, reason string) {
	r.updateState(runID, accountID, model.AccountWakeStatusPending, func(st *model.AccountWakeItemState) {
		msg := reason
		st.ErrorMessage = &msg
	})
}

func (r *AccountWakeRunner) wakeOne(
	ctx context.Context,
	runID uint64,
	account model.AccountInfo,
	targets map[model.AccountWakeTarget]bool,
	req model.AccountWakeRequest,
	breaker *batchRiskBreaker,
	routeKey string,
) {
	if ctx.Err() != nil {
		return
	}
	if !r.updateState(runID, account.ID, model.AccountWakeStatusRunning, nil) {
		return
	}
	token := r.accessToken(ctx, account)
	outcome := r.executeSingleAccountWake(ctx, account, token, targets, req.Prompt, func(partial model.AccountWakeItemState) {
		r.updateState(runID, account.ID, model.AccountWakeStatusRunning, func(st *model.AccountWakeItemState) {
			*st = partial
			st.Status = model.AccountWakeStatusRunning
		})
	})
	state := outcome.state
	succeeded := state.Status == model.AccountWakeStatusSuccess || state.Status == model.AccountWakeStatusPartialSuccess
	switch {
	case succeeded:
		breaker.RecordSuccess(routeKey)
	case outcome.suspended != nil || outcome.challenge:
		breaker.RecordRisk(routeKey)
	case state.Status == model.AccountWakeStatusFailed && outcome.projectLimited:
		breaker.RecordRateLimit(routeKey)
	}
	r.applyState(ctx, runID, account.ID, outcome, succeeded)
}

func (r *AccountWakeRunner) accessToken(ctx context.Context, account model.AccountInfo) string {
	if strings.TrimSpace(account.Tokens.AccessToken) != "" && !account.Tokens.IsExpiringSoon(model.TokenRefreshSkewSeconds) {
		return account.Tokens.AccessToken
	}
	if ctx != nil && ctx.Err() != nil {
		return account.Tokens.AccessToken
	}
	r.mu.Lock()
	refresh := r.refresh
	r.mu.Unlock()
	if strings.TrimSpace(account.Tokens.RefreshToken) != "" && refresh != nil {
		if token, _, err := refresh(ctx, account.Tokens.RefreshToken); err == nil && token != "" {
			return token
		}
	}
	return account.Tokens.AccessToken
}

func (r *AccountWakeRunner) updateState(
	runID uint64,
	accountID string,
	status model.AccountWakeStatus,
	update func(*model.AccountWakeItemState),
) bool {
	r.mu.Lock()
	if r.runID != runID || !r.progress.IsRunning {
		r.mu.Unlock()
		return false
	}
	state := r.progress.States[accountID]
	state.Status = status
	if update != nil {
		update(&state)
	}
	r.progress.States[accountID] = state
	snap, seq := r.takeProgressLocked()
	r.mu.Unlock()
	r.emitProgress(snap, seq)
	return true
}

func (r *AccountWakeRunner) applyState(
	ctx context.Context,
	runID uint64,
	accountID string,
	outcome wakeOutcome,
	success bool,
) {
	r.mu.Lock()
	if r.runID != runID || !r.progress.IsRunning {
		r.mu.Unlock()
		return
	}
	r.progress.States[accountID] = outcome.state
	r.progress.FinishedCount++
	if success {
		r.progress.SuccessCount++
	} else {
		r.progress.FailedCount++
	}
	snap, seq := r.takeProgressLocked()
	r.mu.Unlock()

	r.emitProgress(snap, seq)
	r.persistWakeAccountStatuses(ctx, accountID, outcome)
}

func (r *AccountWakeRunner) recountLocked() {
	selected := 0
	for _, state := range r.progress.States {
		if state.IsSelected {
			selected++
		}
	}
	r.progress.TotalCount = selected
}

func (r *AccountWakeRunner) takeProgressLocked() (model.AccountWakeProgress, uint64) {
	r.progressSeq++
	return r.snapshotLocked(), r.progressSeq
}

func (r *AccountWakeRunner) snapshotLocked() model.AccountWakeProgress {
	states := maps.Clone(r.progress.States)
	if states == nil {
		states = map[string]model.AccountWakeItemState{}
	}
	out := r.progress
	out.States = states
	return out
}

func (r *AccountWakeRunner) emitProgress(snap model.AccountWakeProgress, seq uint64) {
	if r.onProgress == nil {
		return
	}
	r.notifyMu.Lock()
	defer r.notifyMu.Unlock()
	if seq <= r.lastEmittedSeq {
		return
	}
	r.lastEmittedSeq = seq
	r.onProgress(snap)
}
