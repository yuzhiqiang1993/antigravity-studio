package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// BankedQuotaResetOutcome 表示调用 claimBankedQuotaReset 后返回的汇总增量结果。
type BankedQuotaResetOutcome struct {
	HasSummary          bool
	Groups              []model.QuotaGroup
	BankedResets        []model.BankedQuotaReset
	ModelAvailabilities map[string]model.ModelAvailabilityState
}

func parseBankedQuotaResets(root jsonwire.Object) []model.BankedQuotaReset {
	items := root.Array("bankedResets")
	if items == nil {
		items = root.Array("banked_resets")
	}
	if len(items) == 0 {
		return nil
	}
	out := make([]model.BankedQuotaReset, 0, len(items))
	for _, raw := range items {
		obj := jsonwire.ViewObject(raw)
		resetID := obj.FirstString("resetId", "reset_id")
		if resetID == "" {
			continue
		}
		expireIso := obj.FirstString("expireTime", "expire_time")
		expireEpoch := parseRFC3339Unix(expireIso)
		claimable, _ := obj.Bool("claimable")
		out = append(out, model.BankedQuotaReset{
			ResetID:                resetID,
			DisplayLabel:           obj.FirstString("displayLabel", "display_label"),
			ExpireTimeIso:          expireIso,
			ExpireTimeEpochSeconds: expireEpoch,
			Claimable:              claimable,
			IneligibleReason:       normalizeIneligibleReason(obj),
			RemainingCount:         remainingResetCount(obj),
			BucketIDs:              resetBucketIDs(obj),
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseModelAvailabilities(root jsonwire.Object) map[string]model.ModelAvailabilityState {
	key := "modelAvailabilities"
	if !root.Present(key) {
		key = "model_availabilities"
	}
	out := make(map[string]model.ModelAvailabilityState)
	add := func(rawID string, rawState json.RawMessage) {
		id := model.NormalizeModelID(rawID)
		if state := normalizeModelAvailabilityState(rawState); id != "" && state != "" {
			out[id] = state
		}
	}
	for id, state := range root.Object(key) {
		add(id, state)
	}
	for _, obj := range root.Objects(key) {
		id := obj.FirstString("model", "modelId", "model_id", "key")
		for _, field := range []string{"state", "availability", "value"} {
			if obj.Present(field) {
				add(id, obj[field])
				break
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeIneligibleReason(obj jsonwire.Object) string {
	for _, key := range []string{"ineligibleReason", "ineligible_reason"} {
		if v, ok := obj.String(key); ok {
			reason := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(v)), "QUOTA_SUMMARY_BANKED_RESET_INELIGIBLE_REASON_")
			if reason != "" && reason != "UNSPECIFIED" {
				return reason
			}
		}
		if v, ok := obj.Float(key); ok {
			switch int(v) {
			case 1:
				return "USAGE_BELOW_THRESHOLD"
			case 2:
				return "PLAN_MANAGER_ONLY"
			}
		}
	}
	return ""
}

func normalizeModelAvailabilityState(raw json.RawMessage) model.ModelAvailabilityState {
	if v, ok := jsonwire.String(raw); ok {
		upper := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(v)), "MODEL_AVAILABILITY_STATE_")
		switch upper {
		case model.ModelAvailabilityOperational, model.ModelAvailabilityHighTraffic, model.ModelAvailabilityCongested:
			return upper
		}
	}
	if n, ok := jsonwire.Number(raw); ok {
		if v, err := n.Float64(); err == nil {
			switch int(v) {
			case 1:
				return model.ModelAvailabilityOperational
			case 2:
				return model.ModelAvailabilityHighTraffic
			case 3:
				return model.ModelAvailabilityCongested
			}
		}
	}
	if obj := jsonwire.ViewObject(raw); obj != nil {
		for _, key := range []string{"state", "availability", "status"} {
			if state := normalizeModelAvailabilityState(obj[key]); state != "" {
				return state
			}
		}
	}
	return ""
}

func parseRFC3339Unix(raw string) int64 {
	if raw == "" {
		return 0
	}
	if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return ts.Unix()
	}
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts.Unix()
	}
	return 0
}

func remainingResetCount(obj jsonwire.Object) int {
	for _, key := range []string{"remainingCount", "remaining_count"} {
		if v, ok := obj.Float(key); ok {
			return int(v)
		}
		if s, ok := obj.String(key); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
				return n
			}
		}
	}
	return 0
}

func resetBucketIDs(obj jsonwire.Object) []string {
	for _, key := range []string{"bucketIds", "bucket_ids"} {
		rawList := obj.Array(key)
		if len(rawList) == 0 {
			continue
		}
		seen := make(map[string]struct{}, len(rawList))
		out := make([]string, 0, len(rawList))
		for _, elem := range rawList {
			str, ok := jsonwire.String(elem)
			if !ok {
				continue
			}
			trimmed := strings.TrimSpace(str)
			if trimmed == "" {
				continue
			}
			if _, exists := seen[trimmed]; exists {
				continue
			}
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// ClaimBankedQuotaResetContext 调用上游 /v1internal:claimBankedQuotaReset 核销指定重置券，
// 支持基于同一 requestId 的 401 自动续签重试，避免重复扣券。
func (f *Fetcher) ClaimBankedQuotaResetContext(
	ctx context.Context,
	account model.AccountInfo,
	resetID string,
	requestID string,
) (BankedQuotaResetOutcome, error) {
	if f == nil {
		return BankedQuotaResetOutcome{}, fmt.Errorf("配额抓取器未初始化")
	}
	if err := ctx.Err(); err != nil {
		return BankedQuotaResetOutcome{}, err
	}
	projectID := strings.TrimSpace(account.CloudCodeProjectID)
	if projectID == "" {
		return BankedQuotaResetOutcome{}, fmt.Errorf("账号缺少项目标识: %w", network.ErrMissingCloudCodeProjectID)
	}
	cleanResetID := strings.TrimSpace(resetID)
	if cleanResetID == "" {
		return BankedQuotaResetOutcome{}, fmt.Errorf("重置券标识不能为空")
	}
	cleanRequestID := strings.TrimSpace(requestID)
	if cleanRequestID == "" {
		cleanRequestID = uuid.NewString()
	}

	token, attemptedRefresh, _, err := f.resolveValidAccessToken(ctx, account)
	if err != nil {
		return BankedQuotaResetOutcome{}, err
	}

	payloadBytes, err := json.Marshal(map[string]string{
		"project":   projectID,
		"resetId":   cleanResetID,
		"requestId": cleanRequestID,
	})
	if err != nil {
		return BankedQuotaResetOutcome{}, err
	}

	return f.executeClaimBankedReset(ctx, account, token, attemptedRefresh, string(payloadBytes))
}

func (f *Fetcher) resolveValidAccessToken(ctx context.Context, account model.AccountInfo) (token string, attemptedRefresh bool, preflightErr error, err error) {
	if strings.TrimSpace(account.Tokens.AccessToken) == "" && strings.TrimSpace(account.Tokens.RefreshToken) == "" {
		return "", false, nil, model.MarkPermanentTokenRefreshError(errors.New("账号暂无可用凭据"))
	}
	token = account.Tokens.AccessToken
	if account.Tokens.IsExpiringSoon(model.TokenRefreshSkewSeconds) && account.Tokens.RefreshToken != "" && f.tokenRefresh != nil {
		attemptedRefresh = true
		newToken, refreshErr := f.tokenRefresh(ctx, account.Tokens.RefreshToken)
		if refreshErr == nil && newToken != "" {
			token = newToken
		} else {
			preflightErr = refreshErr
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", attemptedRefresh, preflightErr, ctxErr
		}
	}
	if strings.TrimSpace(token) == "" {
		if preflightErr != nil {
			if !model.IsPermanentTokenRefreshError(preflightErr) {
				return "", attemptedRefresh, preflightErr, model.MarkTransientTokenRefreshError(fmt.Errorf("Access Token 续签暂不可用: %w", preflightErr))
			}
			return "", attemptedRefresh, preflightErr, fmt.Errorf("Access Token 续签失败: %w", preflightErr)
		}
		return "", attemptedRefresh, nil, fmt.Errorf("无法获取有效的 Access Token")
	}
	return token, attemptedRefresh, preflightErr, nil
}

func (f *Fetcher) executeClaimBankedReset(
	ctx context.Context,
	account model.AccountInfo,
	token string,
	attemptedRefresh bool,
	reqBody string,
) (BankedQuotaResetOutcome, error) {
	client := f.clientFor(&account)
	endpoint := network.EffectiveCloudCodeBaseURL() + network.CloudCodeClaimResetPath

	for {
		body, status, err := f.postJSON(ctx, client, endpoint, token, reqBody)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return BankedQuotaResetOutcome{}, ctxErr
			}
			evictIdleConnections(client)
			return BankedQuotaResetOutcome{}, fmt.Errorf("核销配额重置券请求失败: %w", err)
		}
		if status == http.StatusUnauthorized {
			if !attemptedRefresh && f.tokenRefresh != nil && account.Tokens.RefreshToken != "" {
				attemptedRefresh = true
				newToken, refreshErr := f.tokenRefresh(ctx, account.Tokens.RefreshToken)
				if ctxErr := ctx.Err(); ctxErr != nil {
					return BankedQuotaResetOutcome{}, ctxErr
				}
				if refreshErr == nil && newToken != "" {
					token = newToken
					continue
				}
				if refreshErr != nil {
					return BankedQuotaResetOutcome{}, fmt.Errorf("Access Token 已失效且续签失败: %w", refreshErr)
				}
			}
			return BankedQuotaResetOutcome{}, errQuotaUnauthorized()
		}
		if status < 200 || status >= 300 {
			summary := network.SummarizeCloudCodeErrorBody(body, 200)
			if summary != "" {
				return BankedQuotaResetOutcome{}, fmt.Errorf("核销配额重置券失败 (HTTP %d): %s", status, summary)
			}
			return BankedQuotaResetOutcome{}, fmt.Errorf("核销配额重置券失败: HTTP %d", status)
		}
		return parseClaimBankedResetOutcome(body), nil
	}
}

func parseClaimBankedResetOutcome(body string) BankedQuotaResetOutcome {
	_, summary := nestedQuotaSummary(quotaResponseObject(jsonwire.ParseObject([]byte(body))))
	if summary == nil {
		return BankedQuotaResetOutcome{}
	}
	parsed := parseQuotaSummaryObject(summary)
	return BankedQuotaResetOutcome{
		HasSummary:          true,
		Groups:              parsed.Groups,
		BankedResets:        parsed.BankedResets,
		ModelAvailabilities: parsed.ModelAvailabilities,
	}
}

// ApplyQuotaSummaryUpdate 把核销重置券返回的新汇总信息无损合入账号既有配额快照中。
func ApplyQuotaSummaryUpdate(existing model.AccountQuotaSnapshot, update BankedQuotaResetOutcome) model.AccountQuotaSnapshot {
	next := existing
	next.FetchedAt = time.Now().UnixMilli()
	next.IsError = false
	next.ErrorMessage = nil
	if update.BankedResets != nil {
		resets := make([]model.BankedQuotaReset, len(update.BankedResets))
		for i, r := range update.BankedResets {
			r.BucketIDs = slices.Clone(r.BucketIDs)
			resets[i] = r
		}
		next.BankedResets = resets
	} else {
		next.BankedResets = nil
	}
	next.ModelAvailabilities = maps.Clone(update.ModelAvailabilities)
	if len(update.Groups) > 0 {
		groups := make([]model.QuotaGroup, len(update.Groups))
		copy(groups, update.Groups)
		reconcileSummaryGroupsWithModels(groups, next.Models)
		sortQuotaBuckets(groups)
		next.Groups = groups
	}
	return next
}

// ClaimBankedQuotaReset 调用上游核销指定重置券并立即合入最新配额汇总，
// 返回更新后的快照以及是否由调用方广播配额更新事件。
func (r *Refresher) ClaimBankedQuotaReset(
	ctx context.Context,
	account model.AccountInfo,
	resetID string,
	requestID string,
) (*model.AccountQuotaSnapshot, bool, error) {
	if r == nil || r.fetcher == nil {
		return nil, false, fmt.Errorf("配额刷新器未初始化")
	}
	if account.ID == "" {
		return nil, false, fmt.Errorf("账号 ID 不能为空")
	}
	if !r.acquireClaimSlot(account.ID) {
		return nil, false, fmt.Errorf("该账号正在核销重置券，请稍候")
	}
	defer r.releaseClaimSlot(account.ID)

	outcome, err := r.fetcher.ClaimBankedQuotaResetContext(ctx, account, resetID, requestID)
	if err != nil {
		return nil, false, err
	}
	if outcome.HasSummary && r.accountStore != nil {
		if existing, hasExisting := r.accountStore.GetQuotaSnapshot(account.ID); hasExisting {
			updated := ApplyQuotaSummaryUpdate(existing, outcome)
			if saveErr := r.accountStore.SaveQuotaSnapshot(account.ID, updated); saveErr != nil {
				return nil, false, saveErr
			}
			return &updated, true, nil
		}
	}
	snapshot, err := r.RefreshAccount(ctx, account)
	return snapshot, false, err
}

func (r *Refresher) acquireClaimSlot(accountID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.claiming == nil {
		r.claiming = make(map[string]bool)
	}
	if r.claiming[accountID] {
		return false
	}
	r.claiming[accountID] = true
	return true
}

func (r *Refresher) releaseClaimSlot(accountID string) {
	r.mu.Lock()
	delete(r.claiming, accountID)
	r.mu.Unlock()
}
