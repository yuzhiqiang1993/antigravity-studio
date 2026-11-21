package auth

import (
	"context"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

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

func wakeTargetBindings(state *model.AccountWakeItemState, account *model.AccountInfo) []wakeTargetStateBindings {
	return []wakeTargetStateBindings{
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

	specs := wakeTargetBindings(&state, &account)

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
