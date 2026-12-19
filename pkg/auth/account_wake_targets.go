package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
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

// 响应证据只来自官方 HTTP 响应，持久化与批次风控不反向解析展示文案。
type wakeOutcome struct {
	state          model.AccountWakeItemState
	suspended      *string
	challenge      bool
	projectLimited bool
}

func (o *wakeOutcome) observeResponse(status int, body, message string) {
	if body == "" {
		return
	}
	if o.suspended == nil && model.IsAccountSuspendedMessage(body) {
		o.suspended = ptr(message)
	}
	if status == http.StatusForbidden {
		lower := strings.ToLower(body)
		o.challenge = o.challenge || strings.Contains(lower, "validation") || strings.Contains(lower, "verify") || strings.Contains(lower, "challenge")
	}
}

func (o *wakeOutcome) applyWakeTargetOutcome(
	spec wakeTargetStateBindings,
	result *AccountWakeResult,
	err error,
	hasSnapshotModels bool,
	successCount *int,
	rateLimited *bool,
	errs *[]string,
) {
	if err != nil {
		if projectErr, ok := network.IsCloudCodeProjectHTTPError(err); ok {
			o.observeResponse(projectErr.StatusCode, projectErr.RawBody, err.Error())
			o.projectLimited = o.projectLimited || projectErr.StatusCode == http.StatusTooManyRequests
		}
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
	o.observeResponse(result.responseStatus, result.responseBody, result.ErrorMessage)
	*rateLimited = *rateLimited || result.IsRateLimited
	*spec.success = ptr(false)
	*spec.message = ptr(result.ErrorMessage)
	*spec.model = ptr(result.ExecutedModelID)
	*errs = append(*errs, spec.errorPrefix+result.ErrorMessage)
	if spec.currentStatus != nil {
		*spec.assignedStatus = assignedWakeStatus(*spec.currentStatus, hasSnapshotModels, result)
	}
}

func (r *AccountWakeRunner) executeSingleAccountWake(
	ctx context.Context,
	account model.AccountInfo,
	token string,
	targets map[model.AccountWakeTarget]bool,
	prompt string,
	onUpdate ...func(model.AccountWakeItemState),
) wakeOutcome {
	var outcome wakeOutcome
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		prompt = defaultWakePrompt()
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

	var (
		executedTargets int
		successCount    int
		rateLimited     bool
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
			outcome.applyWakeTargetOutcome(spec, result, err, hasSnapshotModels, &successCount, &rateLimited, &errs)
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
	outcome.state = state
	return outcome
}
