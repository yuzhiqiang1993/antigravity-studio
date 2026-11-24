package auth

import (
	"context"
	"strings"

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

func applyWakeTargetOutcome(
	spec wakeTargetStateBindings,
	result *AccountWakeResult,
	err error,
	hasSnapshotModels bool,
	successCount *int,
	rateLimited *bool,
	errs *[]string,
) {
	if err != nil {
		if result != nil && strings.TrimSpace(result.ExecutedModelID) != "" {
			*spec.model = ptr(result.ExecutedModelID)
		}
		*spec.success = ptr(false)
		*spec.message = ptr(err.Error())
		*errs = append(*errs, spec.errorPrefix+err.Error())
		return
	}
	if result.Success {
		*successCount++
		*spec.success = ptr(true)
		*spec.message = ptr(spec.successMessage)
		*spec.response = ptr(result.ResponseText)
		*spec.model = ptr(result.ExecutedModelID)
		*spec.assignedStatus = ptr(model.ProviderStatusAvailable)
		return
	}
	*rateLimited = *rateLimited || result.IsRateLimited
	*spec.success = ptr(false)
	*spec.message = ptr(result.ErrorMessage)
	*spec.model = ptr(result.ExecutedModelID)
	*errs = append(*errs, spec.errorPrefix+result.ErrorMessage)
	if spec.currentStatus != nil {
		*spec.assignedStatus = assignedWakeStatus(
			*spec.currentStatus,
			result.IsRateLimited,
			hasSnapshotModels,
			result.ExecutedModelID,
			result.ErrorMessage,
		)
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

	var snap *model.AccountQuotaSnapshot
	if r.account != nil {
		if s, ok := r.account.GetQuotaSnapshot(account.ID); ok {
			snap = &s
		}
	}
	hasSnapshotModels := snap != nil && !snap.IsForbidden && !snap.IsError && len(snap.Models) > 0
	confirmedSharedArgonPool := snap != nil && !snap.IsForbidden && !snap.IsError &&
		len(snap.Groups) > 0 && !snap.HasIndependentArgonQuota(nil)

	var (
		executedTargets int
		successCount    int
		rateLimited     bool
		geminiQueued    bool
		errs            []string
		tasks           []func()
	)

	for _, spec := range wakeTargetBindings(&state, &account) {
		if !targets[spec.target] {
			continue
		}
		candidates := r.resolveAccountWakeCandidates(account, spec.target)
		if len(candidates) == 0 {
			*spec.skipped = ptr(true)
			*spec.message = ptr(spec.skipMessage)
			continue
		}
		if spec.target == model.AccountWakeTargetArgon && geminiQueued && confirmedSharedArgonPool {
			*spec.skipped = ptr(true)
			*spec.message = ptr("与 Gemini 共用配额池，已随 Gemini 激活跳过")
			continue
		}
		if spec.target == model.AccountWakeTargetGemini {
			geminiQueued = true
		}
		executedTargets++
		*spec.model = ptr(candidates[0])
		spec := spec
		tasks = append(tasks, func() {
			if ctx.Err() != nil {
				return
			}
			targetCtx := WithWakeCandidateObserver(ctx, func(modelID string) {
				if *spec.model == nil || **spec.model != modelID {
					*spec.model = ptr(modelID)
					emitUpdate(state)
				}
			})
			targetCtx = WithWakeUserAgentProvider(targetCtx, r.getUserAgentProvider())
			result, err := r.wake(targetCtx, &account, token, candidates, prompt, r.registry, r.account.UpdateCloudCodeProjectID)
			applyWakeTargetOutcome(spec, result, err, hasSnapshotModels, &successCount, &rateLimited, &errs)
			emitUpdate(state)
		})
	}

	emitUpdate(state)
	for i, task := range tasks {
		if ctx.Err() != nil || (i > 0 && !waitAuthPacing(ctx, wakeTargetDelayFn)) {
			break
		}
		task()
	}
	finalizeAccountWakeItemState(ctx.Err(), executedTargets, successCount, rateLimited, errs, &state)
	return state
}
