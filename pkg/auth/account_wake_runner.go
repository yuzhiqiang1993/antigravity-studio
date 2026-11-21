package auth

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

type accountWakeCandidatesFn func(
	ctx context.Context,
	account *model.AccountInfo,
	token string,
	candidates []string,
	prompt string,
	registry *network.Registry,
) (*AccountWakeResult, error)

type AccountWakeRunner struct {
	mu                sync.Mutex
	account           *store.AccountStore
	registry          *network.Registry
	refresh           func(refreshToken string) (string, int64, error)
	getOfficialModels func() []model.OfficialCatalogModel
	wake              accountWakeCandidatesFn
	onProgress        func(model.AccountWakeProgress)
	onChanged         func()
	progress          model.AccountWakeProgress
	cancel            context.CancelFunc
	runID             uint64

	singleMu      sync.Mutex
	singleCancels map[string]context.CancelFunc
}

func NewAccountWakeRunner(
	accountStore *store.AccountStore,
	registry *network.Registry,
	refresh func(refreshToken string) (string, int64, error),
	getOfficialModels func() []model.OfficialCatalogModel,
	onProgress func(model.AccountWakeProgress),
	onChanged func(),
) *AccountWakeRunner {
	return &AccountWakeRunner{
		account:           accountStore,
		registry:          registry,
		refresh:           refresh,
		getOfficialModels: getOfficialModels,
		wake: func(
			ctx context.Context,
			account *model.AccountInfo,
			token string,
			candidates []string,
			prompt string,
			registry *network.Registry,
		) (*AccountWakeResult, error) {
			return WakeAccountWithCandidatesContext(ctx, account, token, candidates, prompt, registry)
		},
		onProgress: onProgress,
		onChanged:  onChanged,
		progress: model.AccountWakeProgress{
			States: map[string]model.AccountWakeItemState{},
		},
		singleCancels: make(map[string]context.CancelFunc),
	}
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
			isSelected = hasWakeCredentials(account)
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
	snap := r.snapshotLocked()
	r.mu.Unlock()
	r.emitProgress(snap)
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
	snap := r.snapshotLocked()
	r.mu.Unlock()
	r.emitProgress(snap)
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
	concurrency := min(max(req.Concurrency, 1), len(targetAccounts))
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
	snap := r.snapshotLocked()
	deferredUnlock = false
	r.mu.Unlock()
	r.emitProgress(snap)

	go r.run(ctx, runID, targetAccounts, targets, req, concurrency)
	return nil
}

func (r *AccountWakeRunner) Stop() model.AccountWakeProgress {
	r.mu.Lock()
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	r.runID++
	r.progress.IsRunning = false
	for id, state := range r.progress.States {
		if state.Status == model.AccountWakeStatusRunning {
			state.Status = model.AccountWakeStatusPending
			r.progress.States[id] = state
		}
	}
	snap := r.snapshotLocked()
	r.mu.Unlock()

	r.singleMu.Lock()
	for _, c := range r.singleCancels {
		if c != nil {
			c()
		}
	}
	r.singleCancels = make(map[string]context.CancelFunc)
	r.singleMu.Unlock()

	r.emitProgress(snap)
	return snap
}

// StopSingle 中止指定账号的快捷唤醒任务。
func (r *AccountWakeRunner) StopSingle(accountID string) {
	r.singleMu.Lock()
	cancel, ok := r.singleCancels[accountID]
	if ok {
		delete(r.singleCancels, accountID)
	}
	r.singleMu.Unlock()
	if ok && cancel != nil {
		cancel()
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

	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	r.singleMu.Lock()
	if oldCancel, exists := r.singleCancels[accountID]; exists && oldCancel != nil {
		oldCancel()
	}
	r.singleCancels[accountID] = cancel
	r.singleMu.Unlock()

	defer func() {
		r.singleMu.Lock()
		delete(r.singleCancels, accountID)
		r.singleMu.Unlock()
	}()

	token := r.accessToken(*targetAccount, model.AccountWakeRequest{})
	state := r.executeSingleAccountWake(subCtx, *targetAccount, token, targetMap, prompt, func(partial model.AccountWakeItemState) {
		r.mu.Lock()
		if !r.progress.IsRunning && r.onProgress != nil {
			out := r.snapshotLocked()
			out.States[accountID] = partial
			r.onProgress(out)
		}
		r.mu.Unlock()
	})

	r.persistWakeAccountStatuses(accountID, state)
	return &state, nil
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
	var wg sync.WaitGroup
	for _, account := range accounts {
		wg.Add(1)
		go func(account model.AccountInfo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			r.wakeOne(ctx, runID, account, targets, req)
		}(account)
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
	r.cancel = nil
	snap := r.snapshotLocked()
	r.mu.Unlock()
	r.emitProgress(snap)
}

func (r *AccountWakeRunner) wakeOne(
	ctx context.Context,
	runID uint64,
	account model.AccountInfo,
	targets map[model.AccountWakeTarget]bool,
	req model.AccountWakeRequest,
) {
	if ctx.Err() != nil {
		return
	}
	if !r.updateState(runID, account.ID, model.AccountWakeStatusRunning, nil) {
		return
	}
	token := r.accessToken(account, req)
	state := r.executeSingleAccountWake(ctx, account, token, targets, req.Prompt, func(partial model.AccountWakeItemState) {
		r.updateState(runID, account.ID, model.AccountWakeStatusRunning, func(st *model.AccountWakeItemState) {
			*st = partial
			st.Status = model.AccountWakeStatusRunning
		})
	})
	r.applyState(runID, account.ID, state, state.Status == model.AccountWakeStatusSuccess || state.Status == model.AccountWakeStatusPartialSuccess)
}

type wakeTargetStateBindings struct {
	target         model.AccountWakeTarget
	skipMessage    string
	successMessage string
	errorPrefix    string
	skipped        **bool
	model          **string
	success        **bool
	message        **string
	response       **string
	assignedStatus **model.ProviderStatus
	currentStatus  *model.ProviderStatus
}

func (r *AccountWakeRunner) executeSingleAccountWake(
	ctx context.Context,
	account model.AccountInfo,
	token string,
	targets map[model.AccountWakeTarget]bool,
	prompt string,
	onUpdate ...func(model.AccountWakeItemState),
) model.AccountWakeItemState {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		prompt = "hi，你是什么模型"
	}
	state := model.AccountWakeItemState{
		AccountID:  account.ID,
		Email:      account.Profile.Email,
		Status:     model.AccountWakeStatusRunning,
		IsSelected: true,
		Prompt:     ptr(prompt),
	}

	emitUpdate := func(snapshot model.AccountWakeItemState) {
		for _, fn := range onUpdate {
			if fn != nil {
				fn(snapshot)
			}
		}
	}

	specs := []wakeTargetStateBindings{
		{
			target:         model.AccountWakeTargetGemini,
			skipMessage:    "未检测到可用的 Gemini 模型，已跳过",
			successMessage: "Gemini 额度窗口已激活",
			errorPrefix:    "GEMINI: ",
			skipped:        &state.GeminiSkipped,
			model:          &state.GeminiModel,
			success:        &state.GeminiSuccess,
			message:        &state.GeminiMessage,
			response:       &state.GeminiResponse,
			assignedStatus: &state.GeminiAssignedStatus,
			currentStatus:  &account.GeminiStatus,
		},
		{
			target:         model.AccountWakeTargetArgon,
			skipMessage:    "该账号未开放 Argon 权限，已跳过",
			successMessage: "Argon 额度窗口已激活",
			errorPrefix:    "ARGON: ",
			skipped:        &state.ArgonSkipped,
			model:          &state.ArgonModel,
			success:        &state.ArgonSuccess,
			message:        &state.ArgonMessage,
			response:       &state.ArgonResponse,
			assignedStatus: &state.ArgonAssignedStatus,
		},
		{
			target:         model.AccountWakeTargetClaude,
			skipMessage:    "该账号无 Claude 访问权限，已跳过",
			successMessage: "Claude 额度窗口已激活",
			errorPrefix:    "CLAUDE: ",
			skipped:        &state.ClaudeSkipped,
			model:          &state.ClaudeModel,
			success:        &state.ClaudeSuccess,
			message:        &state.ClaudeMessage,
			response:       &state.ClaudeResponse,
			assignedStatus: &state.ClaudeAssignedStatus,
			currentStatus:  &account.ClaudeStatus,
		},
	}

	var (
		mu              sync.Mutex
		executedTargets int
		successCount    int
		rateLimited     bool
		errs            []string
		wg              sync.WaitGroup
		tasks           []func()
	)

	for _, spec := range specs {
		if !targets[spec.target] {
			continue
		}
		candidates := r.resolveAccountWakeCandidates(account, spec.target)
		if len(candidates) == 0 {
			*spec.skipped = ptr(true)
			*spec.message = ptr(spec.skipMessage)
			continue
		}
		executedTargets++
		*spec.model = ptr(candidates[0])
		spec := spec
		tasks = append(tasks, func() {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			targetCtx := WithWakeCandidateObserver(ctx, func(modelID string) {
				mu.Lock()
				if *spec.model == nil || **spec.model != modelID {
					*spec.model = ptr(modelID)
					snap := state
					mu.Unlock()
					emitUpdate(snap)
					return
				}
				mu.Unlock()
			})
			result, err := r.wake(targetCtx, &account, token, candidates, prompt, r.registry)
			mu.Lock()
			if err != nil {
				if result != nil && strings.TrimSpace(result.ExecutedModelID) != "" {
					*spec.model = ptr(result.ExecutedModelID)
				}
				*spec.success = ptr(false)
				*spec.message = ptr(err.Error())
				errs = append(errs, spec.errorPrefix+err.Error())
			} else if result.Success {
				successCount++
				*spec.success = ptr(true)
				*spec.message = ptr(spec.successMessage)
				*spec.response = ptr(result.ResponseText)
				*spec.model = ptr(result.ExecutedModelID)
				*spec.assignedStatus = ptr(model.ProviderStatusAvailable)
			} else {
				rateLimited = rateLimited || result.IsRateLimited
				*spec.success = ptr(false)
				*spec.message = ptr(result.ErrorMessage)
				*spec.model = ptr(result.ExecutedModelID)
				errs = append(errs, spec.errorPrefix+result.ErrorMessage)
				if spec.currentStatus != nil {
					*spec.assignedStatus = assignedWakeStatus(*spec.currentStatus, result.IsRateLimited, result.ErrorMessage)
				}
			}
			snap := state
			mu.Unlock()
			emitUpdate(snap)
		})
	}

	// 启动前立即广播初始候选模型与已跳过目标，使前端 0ms 显示具体模型与跳过状态
	emitUpdate(state)

	for _, task := range tasks {
		wg.Add(1)
		go task()
	}

	wg.Wait()

	finalizeAccountWakeItemState(ctx.Err(), executedTargets, successCount, rateLimited, errs, &state)
	return state
}

func (r *AccountWakeRunner) accessToken(account model.AccountInfo, _ model.AccountWakeRequest) string {
	if strings.TrimSpace(account.Tokens.AccessToken) != "" &&
		(account.Tokens.ExpiryTimestamp == 0 || account.Tokens.ExpiryTimestamp > time.Now().Unix()+60) {
		return account.Tokens.AccessToken
	}
	if r.refresh != nil && strings.TrimSpace(account.Tokens.RefreshToken) != "" {
		if token, _, err := r.refresh(account.Tokens.RefreshToken); err == nil && token != "" {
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
	snap := r.snapshotLocked()
	r.mu.Unlock()
	r.emitProgress(snap)
	return true
}

func (r *AccountWakeRunner) applyState(
	runID uint64,
	accountID string,
	state model.AccountWakeItemState,
	success bool,
) {
	r.mu.Lock()
	if r.runID != runID || !r.progress.IsRunning {
		r.mu.Unlock()
		return
	}
	r.progress.States[accountID] = state
	r.progress.FinishedCount++
	if success {
		r.progress.SuccessCount++
	} else {
		r.progress.FailedCount++
	}
	snap := r.snapshotLocked()
	r.mu.Unlock()

	r.emitProgress(snap)
	r.persistWakeAccountStatuses(accountID, state)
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

func (r *AccountWakeRunner) snapshotLocked() model.AccountWakeProgress {
	states := maps.Clone(r.progress.States)
	if states == nil {
		states = map[string]model.AccountWakeItemState{}
	}
	out := r.progress
	out.States = states
	return out
}

func (r *AccountWakeRunner) emitProgress(snap model.AccountWakeProgress) {
	if r.onProgress != nil {
		r.onProgress(snap)
	}
}
