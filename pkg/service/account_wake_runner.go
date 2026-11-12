package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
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
) (*auth.AccountWakeResult, error)

type accountWakeRunner struct {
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

func newAccountWakeRunner(
	accountStore *store.AccountStore,
	registry *network.Registry,
	refresh func(refreshToken string) (string, int64, error),
	getOfficialModels func() []model.OfficialCatalogModel,
	onProgress func(model.AccountWakeProgress),
	onChanged func(),
) *accountWakeRunner {
	return &accountWakeRunner{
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
		) (*auth.AccountWakeResult, error) {
			return auth.WakeAccountWithCandidatesContext(ctx, account, token, candidates, prompt, registry)
		},
		onProgress: onProgress,
		onChanged:  onChanged,
		progress: model.AccountWakeProgress{
			States: map[string]model.AccountWakeItemState{},
		},
		singleCancels: make(map[string]context.CancelFunc),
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

func (r *accountWakeRunner) Start(parentCtx context.Context, req model.AccountWakeRequest) error {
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
		if target == model.AccountWakeTargetGemini || target == model.AccountWakeTargetArgon || target == model.AccountWakeTargetClaude {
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

	r.singleMu.Lock()
	for _, c := range r.singleCancels {
		if c != nil {
			c()
		}
	}
	r.singleCancels = make(map[string]context.CancelFunc)
	r.singleMu.Unlock()

	return r.snapshotLocked()
}

// StopSingle 中止指定账号的快捷唤醒任务。
func (r *accountWakeRunner) StopSingle(accountID string) {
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
func (r *accountWakeRunner) WakeSingle(
	ctx context.Context,
	accountID string,
	targets []model.AccountWakeTarget,
	prompt string,
) (*model.AccountWakeItemState, error) {
	if r.account == nil {
		return nil, fmt.Errorf("账号存储未初始化")
	}
	accounts := r.account.GetAccounts()
	var targetAccount *model.AccountInfo
	for i := range accounts {
		if accounts[i].ID == accountID {
			targetAccount = &accounts[i]
			break
		}
	}
	if targetAccount == nil {
		return nil, fmt.Errorf("未找到目标账号: %s", accountID)
	}
	if !hasWakeCredentials(*targetAccount) {
		return nil, fmt.Errorf("账号未配置有效凭据")
	}

	targetMap := make(map[model.AccountWakeTarget]bool, len(targets))
	for _, t := range targets {
		if t == model.AccountWakeTargetGemini || t == model.AccountWakeTargetArgon || t == model.AccountWakeTargetClaude {
			targetMap[t] = true
		}
	}
	if len(targetMap) == 0 {
		return nil, fmt.Errorf("至少选择一个唤醒目标")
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

	if r.account != nil {
		changed := false
		if fatalErr, isFatal := fatalAccountWakeError(state); isFatal {
			if err := r.account.MarkAccountStatus(accountID, model.AccountStatusError, &fatalErr); err == nil {
				changed = true
			}
		}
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

	return &state, nil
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
	state := r.executeSingleAccountWake(ctx, account, token, targets, req.Prompt, func(partial model.AccountWakeItemState) {
		r.updateState(runID, account.ID, model.AccountWakeStatusRunning, func(st *model.AccountWakeItemState) {
			*st = partial
			st.Status = model.AccountWakeStatusRunning
		})
	})
	r.applyState(runID, account.ID, state, state.Status == model.AccountWakeStatusSuccess || state.Status == model.AccountWakeStatusPartialSuccess)
}

func (r *accountWakeRunner) executeSingleAccountWake(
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
		Prompt:     stringPtr(prompt),
	}

	emitUpdate := func(snapshot model.AccountWakeItemState) {
		for _, fn := range onUpdate {
			if fn != nil {
				fn(snapshot)
			}
		}
	}

	var (
		mu              sync.Mutex
		executedTargets int
		successCount    int
		rateLimited     bool
		errors          []string
		wg              sync.WaitGroup
		tasks           []func()
	)

	// 1. Gemini 目标
	if targets[model.AccountWakeTargetGemini] {
		candidates := r.resolveAccountWakeCandidates(account, model.AccountWakeTargetGemini)
		if len(candidates) == 0 {
			state.GeminiSkipped = boolPtr(true)
			state.GeminiMessage = stringPtr("未检测到可用的 Gemini 模型，已跳过")
		} else {
			executedTargets++
			state.GeminiModel = stringPtr(candidates[0])
			tasks = append(tasks, func() {
				defer wg.Done()
				if ctx.Err() != nil {
					return
				}
				targetCtx := auth.WithWakeCandidateObserver(ctx, func(modelID string) {
					mu.Lock()
					if state.GeminiModel == nil || *state.GeminiModel != modelID {
						state.GeminiModel = stringPtr(modelID)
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
						state.GeminiModel = stringPtr(result.ExecutedModelID)
					}
					state.GeminiSuccess = boolPtr(false)
					state.GeminiMessage = stringPtr(err.Error())
					errors = append(errors, "GEMINI: "+err.Error())
				} else if result.Success {
					successCount++
					state.GeminiSuccess = boolPtr(true)
					state.GeminiMessage = stringPtr("Gemini 额度窗口已激活")
					state.GeminiResponse = stringPtr(result.ResponseText)
					state.GeminiModel = stringPtr(result.ExecutedModelID)
					state.GeminiAssignedStatus = providerStatusPtr(model.ProviderStatusAvailable)
				} else {
					rateLimited = rateLimited || result.IsRateLimited
					state.GeminiSuccess = boolPtr(false)
					state.GeminiMessage = stringPtr(result.ErrorMessage)
					state.GeminiModel = stringPtr(result.ExecutedModelID)
					errors = append(errors, "GEMINI: "+result.ErrorMessage)
					state.GeminiAssignedStatus = assignedWakeStatus(
						account.GeminiStatus,
						result.IsRateLimited,
						result.ErrorMessage,
					)
				}
				snap := state
				mu.Unlock()
				emitUpdate(snap)
			})
		}
	}

	// 2. Argon 目标
	if targets[model.AccountWakeTargetArgon] {
		candidates := r.resolveAccountWakeCandidates(account, model.AccountWakeTargetArgon)
		if len(candidates) == 0 {
			state.ArgonSkipped = boolPtr(true)
			state.ArgonMessage = stringPtr("该账号未开放 Argon 权限，已跳过")
		} else {
			executedTargets++
			state.ArgonModel = stringPtr(candidates[0])
			tasks = append(tasks, func() {
				defer wg.Done()
				if ctx.Err() != nil {
					return
				}
				targetCtx := auth.WithWakeCandidateObserver(ctx, func(modelID string) {
					mu.Lock()
					if state.ArgonModel == nil || *state.ArgonModel != modelID {
						state.ArgonModel = stringPtr(modelID)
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
						state.ArgonModel = stringPtr(result.ExecutedModelID)
					}
					state.ArgonSuccess = boolPtr(false)
					state.ArgonMessage = stringPtr(err.Error())
					errors = append(errors, "ARGON: "+err.Error())
				} else if result.Success {
					successCount++
					state.ArgonSuccess = boolPtr(true)
					state.ArgonMessage = stringPtr("Argon 额度窗口已激活")
					state.ArgonResponse = stringPtr(result.ResponseText)
					state.ArgonModel = stringPtr(result.ExecutedModelID)
					state.ArgonAssignedStatus = providerStatusPtr(model.ProviderStatusAvailable)
				} else {
					rateLimited = rateLimited || result.IsRateLimited
					state.ArgonSuccess = boolPtr(false)
					state.ArgonMessage = stringPtr(result.ErrorMessage)
					state.ArgonModel = stringPtr(result.ExecutedModelID)
					errors = append(errors, "ARGON: "+result.ErrorMessage)
				}
				snap := state
				mu.Unlock()
				emitUpdate(snap)
			})
		}
	}

	// 3. Claude 目标
	if targets[model.AccountWakeTargetClaude] {
		candidates := r.resolveAccountWakeCandidates(account, model.AccountWakeTargetClaude)
		if len(candidates) == 0 {
			state.ClaudeSkipped = boolPtr(true)
			state.ClaudeMessage = stringPtr("该账号无 Claude 访问权限，已跳过")
		} else {
			executedTargets++
			state.ClaudeModel = stringPtr(candidates[0])
			tasks = append(tasks, func() {
				defer wg.Done()
				if ctx.Err() != nil {
					return
				}
				targetCtx := auth.WithWakeCandidateObserver(ctx, func(modelID string) {
					mu.Lock()
					if state.ClaudeModel == nil || *state.ClaudeModel != modelID {
						state.ClaudeModel = stringPtr(modelID)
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
						state.ClaudeModel = stringPtr(result.ExecutedModelID)
					}
					state.ClaudeSuccess = boolPtr(false)
					state.ClaudeMessage = stringPtr(err.Error())
					errors = append(errors, "CLAUDE: "+err.Error())
				} else if result.Success {
					successCount++
					state.ClaudeSuccess = boolPtr(true)
					state.ClaudeMessage = stringPtr("Claude 额度窗口已激活")
					state.ClaudeResponse = stringPtr(result.ResponseText)
					state.ClaudeModel = stringPtr(result.ExecutedModelID)
					state.ClaudeAssignedStatus = providerStatusPtr(model.ProviderStatusAvailable)
				} else {
					rateLimited = rateLimited || result.IsRateLimited
					state.ClaudeSuccess = boolPtr(false)
					state.ClaudeMessage = stringPtr(result.ErrorMessage)
					state.ClaudeModel = stringPtr(result.ExecutedModelID)
					errors = append(errors, "CLAUDE: "+result.ErrorMessage)
					state.ClaudeAssignedStatus = assignedWakeStatus(
						account.ClaudeStatus,
						result.IsRateLimited,
						result.ErrorMessage,
					)
				}
				snap := state
				mu.Unlock()
				emitUpdate(snap)
			})
		}
	}

	// 启动前立即广播初始候选模型与已跳过目标，使前端 0ms 显示具体模型与跳过状态
	emitUpdate(state)

	for _, task := range tasks {
		wg.Add(1)
		go task()
	}

	wg.Wait()

	if ctx.Err() != nil && executedTargets > 0 && successCount == 0 && !rateLimited {
		state.Status = model.AccountWakeStatusFailed
		state.ErrorMessage = stringPtr("唤醒任务已中止")
		return state
	}

	if executedTargets == 0 {
		state.Status = model.AccountWakeStatusSuccess
	} else if successCount == executedTargets {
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
	return state
}

func isArgonModelName(id string) bool {
	return store.DefaultOfficialIdentityRegistry().IsArgonIdentifier(id)
}

func isClaudeModelName(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	if canon, ok := store.DefaultOfficialIdentityRegistry().LookupPlaceholder(lower); ok {
		lower = canon
	}
	return strings.Contains(lower, "claude") ||
		strings.Contains(lower, "anthropic") ||
		strings.Contains(lower, "sonnet") ||
		strings.Contains(lower, "opus") ||
		strings.Contains(lower, "haiku")
}

func isGeminiModelName(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	if isArgonModelName(lower) || isClaudeModelName(lower) {
		return false
	}
	if canon, ok := store.DefaultOfficialIdentityRegistry().LookupPlaceholder(lower); ok {
		lower = canon
	}
	if !strings.Contains(lower, "gemini") {
		return false
	}
	for _, nonChat := range []string{"image", "imagen", "audio", "tts", "embedding", "veo", "live"} {
		if strings.Contains(lower, nonChat) {
			return false
		}
	}
	return true
}

func isWakeEligibleOfficialModel(m model.OfficialCatalogModel) bool {
	if len(m.Roles) == 0 {
		return true
	}
	for _, r := range m.Roles {
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "agent", "chat", "command":
			return true
		}
	}
	return false
}

func hasAgentRole(m model.OfficialCatalogModel) bool {
	for _, r := range m.Roles {
		if strings.EqualFold(r, "agent") {
			return true
		}
	}
	return false
}

// resolveAccountWakeCandidates 动态获取账号在特定目标族下实际可用的候选模型链（拒绝硬编码模型）
func (r *accountWakeRunner) resolveAccountWakeCandidates(
	account model.AccountInfo,
	target model.AccountWakeTarget,
) []string {
	var snap *model.AccountQuotaSnapshot
	if r.account != nil {
		if s, ok := r.account.GetQuotaSnapshot(account.ID); ok {
			snap = &s
		}
	}
	var official []model.OfficialCatalogModel
	if r.getOfficialModels != nil {
		official = r.getOfficialModels()
	}

	// 1. 权限准入前置检查
	switch target {
		case model.AccountWakeTargetArgon:
			if snap != nil && !snap.IsForbidden && !snap.IsError {
				hasEnabledArgon := false
				for _, m := range snap.Models {
					if (isArgonModelName(m.ID) || (m.RuntimeModelID != "" && isArgonModelName(m.RuntimeModelID))) && !m.Disabled && !strings.HasSuffix(strings.ToLower(m.ID), "-disabled") {
						hasEnabledArgon = true
						break
					}
				}
			if !hasEnabledArgon {
				for _, g := range snap.Groups {
					if strings.EqualFold(g.ID, model.QuotaGroupGeminiArgon) {
						hasEnabledArgon = true
						break
					}
				}
			}
			if !hasEnabledArgon {
				return nil
			}
		}
	case model.AccountWakeTargetClaude:
		if account.ClaudeStatus == model.ProviderStatusRestricted {
			return nil
		}
		if snap != nil && !snap.IsForbidden && !snap.IsError {
			hasClaude := false
			for _, m := range snap.Models {
				if isClaudeModelName(m.ID) && !m.Disabled {
					hasClaude = true
					break
				}
			}
			if !hasClaude {
				for _, g := range snap.Groups {
					if strings.EqualFold(g.Family, "claude") {
						hasClaude = true
						break
					}
				}
			}
			if !hasClaude {
				return nil
			}
		} else {
			isPro := strings.EqualFold(account.Profile.Tier, "PRO")
			for _, tag := range account.Tags {
				if strings.EqualFold(tag, "jio") {
					isPro = false
					break
				}
			}
			if !isPro {
				return nil
			}
		}
	}

	// 2. 收集官方目录中符合该族的模型并排序
	knownOfficial := make(map[string]bool, len(official))
	var familyOfficial []model.OfficialCatalogModel
	for _, m := range official {
		if norm := strings.ToLower(model.NormalizeModelID(m.CatalogModelID)); norm != "" {
			knownOfficial[norm] = true
		}
		if normRuntime := strings.ToLower(model.NormalizeModelID(m.RuntimeModelID)); normRuntime != "" {
			knownOfficial[normRuntime] = true
		}
		if m.IsDeprecated || !isWakeEligibleOfficialModel(m) {
			continue
		}
		match := false
		switch target {
		case model.AccountWakeTargetGemini:
			match = isGeminiModelName(m.CatalogModelID)
		case model.AccountWakeTargetArgon:
			match = isArgonModelName(m.CatalogModelID) || isArgonModelName(m.CanonicalModelID) || isArgonModelName(m.RuntimeModelID)
		case model.AccountWakeTargetClaude:
			match = isClaudeModelName(m.CatalogModelID)
		}
		if match {
			familyOfficial = append(familyOfficial, m)
		}
	}

	sort.SliceStable(familyOfficial, func(i, j int) bool {
		ai := hasAgentRole(familyOfficial[i])
		aj := hasAgentRole(familyOfficial[j])
		if ai != aj {
			return ai
		}
		oi := familyOfficial[i].AgentSortOrder
		oj := familyOfficial[j].AgentSortOrder
		vi, vj := int64(999999), int64(999999)
		if oi != nil {
			vi = *oi
		}
		if oj != nil {
			vj = *oj
		}
		if vi != vj {
			return vi < vj
		}
		return familyOfficial[i].CatalogModelID < familyOfficial[j].CatalogModelID
	})

	accountAllowed := make(map[string]bool)
	hasSnapshotModels := false
	if snap != nil && !snap.IsForbidden && !snap.IsError && len(snap.Models) > 0 {
		hasSnapshotModels = true
		for _, q := range snap.Models {
			if q.Disabled || strings.HasSuffix(strings.ToLower(q.ID), "-disabled") {
				continue
			}
			accountAllowed[strings.ToLower(model.NormalizeModelID(q.ID))] = true
			if q.RuntimeModelID != "" {
				accountAllowed[strings.ToLower(model.NormalizeModelID(q.RuntimeModelID))] = true
			}
		}
	}

	var candidates []string
	seen := make(map[string]bool)

	for _, om := range familyOfficial {
		norm := strings.ToLower(model.NormalizeModelID(om.CatalogModelID))
		if hasSnapshotModels && !accountAllowed[norm] {
			continue
		}
		if !seen[om.CatalogModelID] {
			seen[om.CatalogModelID] = true
			candidates = append(candidates, om.CatalogModelID)
		}
	}

	// 补入快照中有但官方目录未收录的可用模型（新发布模型）
	if snap != nil {
		for _, q := range snap.Models {
			if q.Disabled || strings.HasSuffix(strings.ToLower(q.ID), "-disabled") {
				continue
			}
			if knownOfficial[strings.ToLower(model.NormalizeModelID(q.ID))] {
				continue
			}
			match := false
			switch target {
			case model.AccountWakeTargetGemini:
				match = isGeminiModelName(q.ID)
			case model.AccountWakeTargetArgon:
				match = isArgonModelName(q.ID) || (q.RuntimeModelID != "" && isArgonModelName(q.RuntimeModelID))
			case model.AccountWakeTargetClaude:
				match = isClaudeModelName(q.ID)
			}
			if match && !seen[q.ID] {
				seen[q.ID] = true
				candidates = append(candidates, q.ID)
			}
		}
	}

	if len(candidates) == 0 && !hasSnapshotModels {
		for _, om := range familyOfficial {
			if !seen[om.CatalogModelID] {
				seen[om.CatalogModelID] = true
				candidates = append(candidates, om.CatalogModelID)
			}
		}
	}

	return candidates
}

func assignedWakeStatus(current model.ProviderStatus, rateLimited bool, message string) *model.ProviderStatus {
	lower := strings.ToLower(strings.TrimSpace(message))
	if rateLimited || strings.Contains(lower, "429") || strings.Contains(lower, "toomanyrequests") || strings.Contains(lower, "too many requests") {
		if current == model.ProviderStatusAvailable {
			return providerStatusPtr(model.ProviderStatusAvailable)
		}
		return providerStatusPtr(model.ProviderStatusRateLimited)
	}
	if strings.Contains(lower, "http 403") ||
		strings.HasPrefix(lower, "403") ||
		strings.Contains(lower, "permission_denied") ||
		strings.Contains(lower, "permission denied") ||
		strings.Contains(lower, "forbidden") {
		return providerStatusPtr(model.ProviderStatusRestricted)
	}
	return nil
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
		if fatalErr, isFatal := fatalAccountWakeError(state); isFatal {
			if err := r.account.MarkAccountStatus(accountID, model.AccountStatusError, &fatalErr); err == nil {
				changed = true
			}
		}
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

func fatalAccountWakeError(state model.AccountWakeItemState) (string, bool) {
	candidates := []string{}
	if state.GeminiMessage != nil {
		candidates = append(candidates, *state.GeminiMessage)
	}
	if state.ArgonMessage != nil {
		candidates = append(candidates, *state.ArgonMessage)
	}
	if state.ClaudeMessage != nil {
		candidates = append(candidates, *state.ClaudeMessage)
	}
	if state.ErrorMessage != nil {
		candidates = append(candidates, *state.ErrorMessage)
	}
	for _, raw := range candidates {
		lower := strings.ToLower(raw)
		if strings.Contains(lower, "tos_violation") ||
			strings.Contains(lower, "violation of terms of service") ||
			strings.Contains(lower, "service has been disabled in this account") ||
			strings.Contains(lower, "account has been suspended") ||
			strings.Contains(lower, "project has been suspended") ||
			strings.Contains(lower, "consumer_suspended") {
			return raw, true
		}
	}
	return "", false
}
