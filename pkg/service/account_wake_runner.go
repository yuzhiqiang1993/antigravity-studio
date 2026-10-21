package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

type accountWakeFn func(
	account *model.AccountInfo,
	token string,
	targetModel string,
	prompt string,
	registry *network.Registry,
) (*auth.AccountWakeResult, error)

type accountWakeRunner struct {
	mu         sync.Mutex
	account    *store.AccountStore
	registry   *network.Registry
	refresh    func(refreshToken string) (string, int64, error)
	wake       accountWakeFn
	onProgress func(model.AccountWakeProgress)
	onChanged  func()
	progress   model.AccountWakeProgress
	cancel     context.CancelFunc
	runID      uint64
}

func newAccountWakeRunner(
	accountStore *store.AccountStore,
	registry *network.Registry,
	refresh func(refreshToken string) (string, int64, error),
	onProgress func(model.AccountWakeProgress),
	onChanged func(),
) *accountWakeRunner {
	return &accountWakeRunner{
		account:  accountStore,
		registry: registry,
		refresh:  refresh,
		wake: func(
			account *model.AccountInfo,
			token string,
			targetModel string,
			prompt string,
			registry *network.Registry,
		) (*auth.AccountWakeResult, error) {
			return auth.WakeAccount(account, token, targetModel, prompt, registry)
		},
		onProgress: onProgress,
		onChanged:  onChanged,
		progress: model.AccountWakeProgress{
			States: map[string]model.AccountWakeItemState{},
		},
	}
}

func (r *accountWakeRunner) GetProgress() model.AccountWakeProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshotLocked()
}

func (r *accountWakeRunner) Prepare(accounts []model.AccountInfo) model.AccountWakeProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.progress.IsRunning {
		return r.snapshotLocked()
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
	r.notifyLocked()
	return r.snapshotLocked()
}

func (r *accountWakeRunner) SetSelected(accountIDs []string, selected bool) model.AccountWakeProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.progress.IsRunning {
		return r.snapshotLocked()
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
	r.notifyLocked()
	return r.snapshotLocked()
}

func (r *accountWakeRunner) Start(req model.AccountWakeRequest) error {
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
	targets := make(map[model.AccountWakeTarget]bool, len(req.Targets))
	for _, target := range req.Targets {
		if target == model.AccountWakeTargetGemini || target == model.AccountWakeTargetClaude {
			targets[target] = true
		}
	}
	if len(targets) == 0 {
		return fmt.Errorf("至少选择一个唤醒目标")
	}
	accounts := r.account.GetAccounts()
	requested := make(map[string]bool, len(req.AccountIDs))
	for _, id := range req.AccountIDs {
		requested[id] = true
	}
	var targetAccounts []model.AccountInfo
	for _, account := range accounts {
		isSelected := r.progress.States[account.ID].IsSelected
		if len(requested) > 0 {
			isSelected = requested[account.ID]
		}
		if !isSelected {
			continue
		}
		if !hasWakeCredentials(account) {
			continue
		}
		targetAccounts = append(targetAccounts, account)
	}
	if len(targetAccounts) == 0 {
		return fmt.Errorf("没有可唤醒的账号")
	}
	concurrency := req.Concurrency
	if concurrency <= 0 {
		concurrency = 1
	}
	if concurrency > len(targetAccounts) {
		concurrency = len(targetAccounts)
	}
	states := make(map[string]model.AccountWakeItemState, len(r.progress.States))
	for id, state := range r.progress.States {
		states[id] = state
	}
	for _, account := range targetAccounts {
		state := states[account.ID]
		state.AccountID = account.ID
		state.Email = account.Profile.Email
		state.Status = model.AccountWakeStatusPending
		state.IsSelected = true
		states[account.ID] = state
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.runID++
	runID := r.runID
	r.progress = model.AccountWakeProgress{
		IsRunning:  true,
		TotalCount: len(targetAccounts),
		States:     states,
	}
	r.notifyLocked()
	deferredUnlock = false
	r.mu.Unlock()

	go r.run(ctx, runID, targetAccounts, targets, req, concurrency)
	return nil
}

func (r *accountWakeRunner) Stop() model.AccountWakeProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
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
	r.notifyLocked()
	return r.snapshotLocked()
}

func (r *accountWakeRunner) run(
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
	defer r.mu.Unlock()
	if r.runID != runID {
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
	r.notifyLocked()
}

func (r *accountWakeRunner) wakeOne(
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
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		prompt = "hi，你是什么模型"
	}
	state := model.AccountWakeItemState{
		AccountID:  account.ID,
		Email:      account.Profile.Email,
		Status:     model.AccountWakeStatusRunning,
		IsSelected: true,
		Prompt:     stringPtr(prompt),
	}
	successCount := 0
	failed := 0
	rateLimited := false
	var errors []string
	if targets[model.AccountWakeTargetGemini] {
		modelID := req.GeminiModel
		if strings.TrimSpace(modelID) == "" {
			modelID = "gemini-3.8-flash-high"
		}
		state.GeminiModel = stringPtr(modelID)
		result, err := r.wake(&account, token, modelID, prompt, r.registry)
		if err != nil {
			failed++
			state.GeminiSuccess = boolPtr(false)
			state.GeminiMessage = stringPtr(err.Error())
			errors = append(errors, err.Error())
		} else if result.Success {
			successCount++
			state.GeminiSuccess = boolPtr(true)
			state.GeminiMessage = stringPtr("Gemini 额度窗口已激活")
			state.GeminiResponse = stringPtr(result.ResponseText)
			state.GeminiAssignedStatus = providerStatusPtr(model.ProviderStatusAvailable)
		} else {
			failed++
			rateLimited = rateLimited || result.IsRateLimited
			state.GeminiSuccess = boolPtr(false)
			state.GeminiMessage = stringPtr(result.ErrorMessage)
			errors = append(errors, "GEMINI: "+result.ErrorMessage)
			state.GeminiAssignedStatus = providerStatusPtr(
				assignedWakeStatus(account.GeminiStatus, result.IsRateLimited, result.ErrorMessage),
			)
		}
	}
	if targets[model.AccountWakeTargetClaude] {
		modelID := req.ClaudeModel
		if strings.TrimSpace(modelID) == "" {
			modelID = "claude-sonnet-4-6"
		}
		state.ClaudeModel = stringPtr(modelID)
		result, err := r.wake(&account, token, modelID, prompt, r.registry)
		if err != nil {
			failed++
			state.ClaudeSuccess = boolPtr(false)
			state.ClaudeMessage = stringPtr(err.Error())
			errors = append(errors, err.Error())
		} else if result.Success {
			successCount++
			state.ClaudeSuccess = boolPtr(true)
			state.ClaudeMessage = stringPtr("Claude 额度窗口已激活")
			state.ClaudeResponse = stringPtr(result.ResponseText)
			state.ClaudeAssignedStatus = providerStatusPtr(model.ProviderStatusAvailable)
		} else {
			failed++
			rateLimited = rateLimited || result.IsRateLimited
			state.ClaudeSuccess = boolPtr(false)
			state.ClaudeMessage = stringPtr(result.ErrorMessage)
			errors = append(errors, "CLAUDE: "+result.ErrorMessage)
			state.ClaudeAssignedStatus = providerStatusPtr(
				assignedWakeStatus(account.ClaudeStatus, result.IsRateLimited, result.ErrorMessage),
			)
		}
	}
	if successCount == len(targets) {
		state.Status = model.AccountWakeStatusSuccess
	} else if successCount > 0 {
		state.Status = model.AccountWakeStatusPartialSuccess
	} else if rateLimited {
		state.Status = model.AccountWakeStatusRateLimited
	} else {
		state.Status = model.AccountWakeStatusFailed
	}
	if len(errors) > 0 {
		state.ErrorMessage = stringPtr(strings.Join(errors, "; "))
	}
	r.applyState(runID, account.ID, state, successCount > 0)
}

func assignedWakeStatus(current model.ProviderStatus, rateLimited bool, message string) model.ProviderStatus {
	if rateLimited || strings.Contains(message, "429") || strings.Contains(strings.ToLower(message), "toomanyrequests") {
		if current == model.ProviderStatusAvailable {
			return model.ProviderStatusAvailable
		}
		return model.ProviderStatusRateLimited
	}
	return model.ProviderStatusRestricted
}

func (r *accountWakeRunner) accessToken(account model.AccountInfo, req model.AccountWakeRequest) string {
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

func hasWakeCredentials(account model.AccountInfo) bool {
	return strings.TrimSpace(account.Tokens.RefreshToken) != "" ||
		strings.TrimSpace(account.Tokens.AccessToken) != ""
}

func (r *accountWakeRunner) updateState(
	runID uint64,
	accountID string,
	status model.AccountWakeStatus,
	update func(*model.AccountWakeItemState),
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.runID != runID || !r.progress.IsRunning {
		return false
	}
	state := r.progress.States[accountID]
	state.Status = status
	if update != nil {
		update(&state)
	}
	r.progress.States[accountID] = state
	r.notifyLocked()
	return true
}

func (r *accountWakeRunner) applyState(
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
	r.notifyLocked()
	r.mu.Unlock()

	if r.account != nil {
		changed := false
		if state.GeminiAssignedStatus != nil {
			if err := r.account.UpdateGeminiStatus(accountID, *state.GeminiAssignedStatus); err == nil {
				changed = true
			}
		}
		if state.ClaudeAssignedStatus != nil {
			if err := r.account.UpdateClaudeStatus(accountID, *state.ClaudeAssignedStatus); err == nil {
				changed = true
			}
		}
		if changed && r.onChanged != nil {
			r.onChanged()
		}
	}
}

func (r *accountWakeRunner) recountLocked() {
	selected := 0
	for _, state := range r.progress.States {
		if state.IsSelected {
			selected++
		}
	}
	r.progress.TotalCount = selected
}

func (r *accountWakeRunner) snapshotLocked() model.AccountWakeProgress {
	states := make(map[string]model.AccountWakeItemState, len(r.progress.States))
	for id, state := range r.progress.States {
		states[id] = state
	}
	out := r.progress
	out.States = states
	return out
}

func (r *accountWakeRunner) notifyLocked() {
	if r.onProgress != nil {
		r.onProgress(r.snapshotLocked())
	}
}

func stringPtr(value string) *string                                     { return &value }
func boolPtr(value bool) *bool                                           { return &value }
func providerStatusPtr(value model.ProviderStatus) *model.ProviderStatus { return &value }
