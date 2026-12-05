package quota

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

type directProbeOutcome struct {
	Status      model.AvailabilityProbeStatus
	RawError    string
	Message     string
	StaleTarget bool
}

func (f *Fetcher) probeAvailabilityDirect(ctx context.Context, account model.AccountInfo, projectID, modelID string) (directProbeOutcome, error) {
	if f == nil {
		return directProbeOutcome{}, fmt.Errorf("quota fetcher not initialized")
	}
	token, attemptedRefresh, preflightRefreshErr, err := f.resolveValidAccessToken(ctx, account)
	if err != nil {
		return directProbeOutcome{}, err
	}
	client := f.clientFor(&account)
	host := network.EffectiveCloudCodeBaseURL()
	for {
		outcome, unauthorized, retryErr := f.runDirectProbeAttempts(ctx, client, host, token, projectID, modelID)
		if !unauthorized {
			return outcome, retryErr
		}
		refreshErr := preflightRefreshErr
		if !attemptedRefresh && f.tokenRefresh != nil && strings.TrimSpace(account.Tokens.RefreshToken) != "" {
			attemptedRefresh = true
			var newToken string
			newToken, refreshErr = f.tokenRefresh(ctx, account.Tokens.RefreshToken)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return directProbeOutcome{}, ctxErr
			}
			if refreshErr == nil && strings.TrimSpace(newToken) != "" {
				token = newToken
				continue
			}
		}
		baseErr := errQuotaUnauthorized()
		if refreshErr != nil {
			if !model.IsPermanentTokenRefreshError(refreshErr) {
				return directProbeOutcome{}, model.MarkTransientTokenRefreshError(fmt.Errorf("Access Token 续签暂不可用: %w", refreshErr))
			}
			return directProbeOutcome{}, fmt.Errorf("%w；续签失败: %w", baseErr, refreshErr)
		}
		return directProbeOutcome{}, baseErr
	}
}

func (f *Fetcher) runDirectProbeAttempts(
	ctx context.Context,
	client *http.Client,
	host, token, projectID, modelID string,
) (outcome directProbeOutcome, unauthorized bool, err error) {
	var lastMsg string
	for attempt := 0; attempt < 2; attempt++ {
		probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		body, status, reqErr := f.probeAccountInference(probeCtx, client, host, token, projectID, modelID)
		cancel()
		if reqErr != nil {
			if ctx.Err() != nil {
				return directProbeOutcome{}, false, ctx.Err()
			}
			lastMsg = fmt.Sprintf("推理探针请求异常: %v", reqErr)
			evictIdleConnections(client)
			continue
		}
		if IsFatalAccountProbeError(body, status) {
			return directProbeOutcome{
				Status:   model.AvailabilityProbeSuspended,
				RawError: formatRawErrorResponse(body),
				Message:  defaultProbeMessage(model.AvailabilityProbeSuspended),
			}, false, nil
		}
		if status == http.StatusUnauthorized {
			return directProbeOutcome{}, true, nil
		}
		if status == http.StatusForbidden && !network.IsCloudCodeInsufficientScope(body) && hasValidationChallengeMarker(body) {
			st := classifyForbiddenProbeReason("", body)
			return directProbeOutcome{
				Status:   st,
				RawError: formatRawErrorResponse(body),
				Message:  defaultProbeMessage(st),
			}, false, nil
		}
		if status == http.StatusOK {
			if network.CompletedCloudCodeProbe(body) {
				return directProbeOutcome{
					Status:  model.AvailabilityProbeAvailable,
					Message: defaultProbeMessage(model.AvailabilityProbeAvailable),
				}, false, nil
			}
			return directProbeOutcome{
				Status:  model.AvailabilityProbeInconclusive,
				Message: "推理探针流式响应未正常完成",
			}, false, nil
		}
		if status == http.StatusBadRequest || status == http.StatusNotFound {
			return directProbeOutcome{StaleTarget: true}, false, nil
		}
		lastMsg = summarizeInconclusiveHTTPStatus(status, body)
		if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
			break
		}
	}
	if lastMsg == "" {
		lastMsg = defaultProbeMessage(model.AvailabilityProbeInconclusive)
	}
	return directProbeOutcome{
		Status:  model.AvailabilityProbeInconclusive,
		Message: lastMsg,
	}, false, nil
}

// CheckAccountAvailability 对指定账号发起一次反重力 TOS 服务可用性检测：
// - 若非封禁态且已有 projectID 与候选模型，优先走单次直发推理探针快路径；
// - 若快路径目标失效（400/404）、缺少 project/模型或账号当前处于已封禁态，则走完整补查/解封复核路径。
func (r *Refresher) CheckAccountAvailability(ctx context.Context, account model.AccountInfo) (*model.AccountAvailabilityCheckResult, error) {
	if r == nil || r.fetcher == nil || r.accountStore == nil {
		return nil, fmt.Errorf("quota refresher not initialized")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := r.waitInFlightAccount(ctx, account.ID); err != nil {
		return nil, err
	}

	latest := account
	if stored, err := r.accountStore.GetAccount(ctx, account.ID); err == nil && stored != nil {
		latest = *stored
	}
	existing, hasExisting := r.accountStore.GetQuotaSnapshot(latest.ID)
	projectID := strings.TrimSpace(latest.CloudCodeProjectID)
	probeModel := ""
	if hasExisting && !existing.IsForbidden && !existing.IsError {
		probeModel = selectProbeModel(existing.Models)
	}

	canUseFastPath := !latest.IsSuspended() &&
		!(hasExisting && IsConfirmedSuspensionSnapshot(&existing)) &&
		projectID != "" &&
		probeModel != ""

	if canUseFastPath {
		outcome, err := r.fetcher.probeAvailabilityDirect(ctx, latest, projectID, probeModel)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			r.commitCredentialFailure(ctx, latest, err)
			return r.commitFastPathCredentialFailure(latest, err), nil
		}
		if !outcome.StaleTarget {
			return r.commitDirectAvailabilityOutcome(latest, existing, hasExisting, probeModel, outcome)
		}
	}

	snap, outcome, restored, err := r.RefreshAccountSinceWithProbe(WithInferenceProbe(ctx), latest, time.Now())
	return buildAvailabilityCheckResultFromRefresh(latest, snap, outcome, restored, err), nil
}

func (r *Refresher) waitInFlightAccount(ctx context.Context, accountID string) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		r.mu.Lock()
		call := r.inFlight[accountID]
		r.mu.Unlock()
		if call == nil {
			return nil
		}
		select {
		case <-call.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (r *Refresher) commitFastPathCredentialFailure(account model.AccountInfo, err error) *model.AccountAvailabilityCheckResult {
	status := model.AvailabilityProbeInconclusive
	msg := err.Error()
	if IsCredentialFailure(err) {
		status = model.AvailabilityProbeExpired
		msg = defaultProbeMessage(model.AvailabilityProbeExpired)
	}
	return &model.AccountAvailabilityCheckResult{
		AccountID: account.ID,
		Email:     account.Profile.Email,
		Status:    status,
		Message:   msg,
		RawError:  err.Error(),
		CheckedAt: time.Now().UnixMilli(),
	}
}

func (r *Refresher) commitDirectAvailabilityOutcome(
	account model.AccountInfo,
	existing model.AccountQuotaSnapshot,
	hasExisting bool,
	modelID string,
	outcome directProbeOutcome,
) (*model.AccountAvailabilityCheckResult, error) {
	nowMs := time.Now().UnixMilli()
	res := &model.AccountAvailabilityCheckResult{
		AccountID: account.ID,
		Email:     account.Profile.Email,
		Status:    outcome.Status,
		ModelID:   modelID,
		Message:   outcome.Message,
		RawError:  outcome.RawError,
		CheckedAt: nowMs,
	}
	switch outcome.Status {
	case model.AvailabilityProbeSuspended:
		raw := outcome.RawError
		if err := r.accountStore.MarkAccountStatus(account.ID, model.AccountStatusError, &raw); err != nil {
			return nil, err
		}
		if r.broadcaster != nil {
			if snap, ok := r.accountStore.GetQuotaSnapshot(account.ID); ok {
				r.broadcaster.EmitQuotaUpdated(model.QuotaUpdateEvent{
					AccountID: account.ID,
					Email:     account.Profile.Email,
					Quota:     snap,
				})
			}
			if b, ok := r.broadcaster.(interface{ EmitAccountStatusChanged() }); ok {
				b.EmitAccountStatusChanged()
			}
		}
	case model.AvailabilityProbeVerificationRequired, model.AvailabilityProbeRestricted:
		raw := outcome.RawError
		snap := model.AccountQuotaSnapshot{
			AccountID:        account.ID,
			Email:            account.Profile.Email,
			FetchedAt:        nowMs,
			Tier:             account.Profile.Tier,
			IsPro:            account.Profile.Tier != "" && account.Profile.Tier != model.TierFree,
			ProChannelTier:   proChannelTierOf(account.Profile.Tier != "" && account.Profile.Tier != model.TierFree),
			Models:           []model.ModelQuotaInfo{},
			Groups:           []model.QuotaGroup{},
			IsForbidden:      true,
			IsError:          false,
			ErrorMessage:     &raw,
			ValidationURL:    extractValidationURLFromErrorBody(raw),
			IneligibleReason: extractErrorReasonFromErrorBody(raw),
		}
		if snap.IneligibleReason == "" && outcome.Status == model.AvailabilityProbeVerificationRequired {
			snap.IneligibleReason = "VALIDATION_REQUIRED"
		}
		if hasExisting {
			snap.InheritTierMetadata(existing, true)
		}
		if err := r.accountStore.SaveQuotaSnapshot(account.ID, snap); err != nil {
			return nil, err
		}
		if r.broadcaster != nil {
			r.broadcaster.EmitQuotaUpdated(model.QuotaUpdateEvent{
				AccountID: account.ID,
				Email:     account.Profile.Email,
				Quota:     snap,
			})
		}
	case model.AvailabilityProbeAvailable:
		if account.Status == model.AccountStatusExpired &&
			(account.LastErrorMessage == nil || IsCredentialFailure(fmt.Errorf("%s", *account.LastErrorMessage))) {
			if r.accountStore.MarkAccountStatus(account.ID, model.AccountStatusActive, nil) == nil && r.broadcaster != nil {
				if b, ok := r.broadcaster.(interface{ EmitAccountStatusChanged() }); ok {
					b.EmitAccountStatusChanged()
				}
			}
		}
	}
	return res, nil
}

func buildAvailabilityCheckResultFromRefresh(
	account model.AccountInfo,
	snap *model.AccountQuotaSnapshot,
	outcome ProbeOutcome,
	restored bool,
	err error,
) *model.AccountAvailabilityCheckResult {
	status := outcome.Status
	msg := outcome.Message
	rawErr := outcome.RawError
	if status == "" {
		if err != nil {
			if IsCredentialFailure(err) {
				status = model.AvailabilityProbeExpired
				msg = defaultProbeMessage(status)
			} else {
				status = model.AvailabilityProbeInconclusive
				msg = err.Error()
			}
			rawErr = err.Error()
		} else if snap != nil && snap.IsForbidden {
			derived := deriveProbeOutcomeFromSnapshot(snap)
			status, msg, rawErr = derived.Status, derived.Message, derived.RawError
		} else {
			status = model.AvailabilityProbeInconclusive
			msg = defaultProbeMessage(status)
		}
	}
	return &model.AccountAvailabilityCheckResult{
		AccountID:              account.ID,
		Email:                  account.Profile.Email,
		Status:                 status,
		ModelID:                outcome.ModelID,
		Message:                msg,
		RawError:               rawErr,
		RestoredFromSuspension: restored,
		CheckedAt:              time.Now().UnixMilli(),
	}
}
