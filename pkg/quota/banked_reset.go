package quota

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

type quotaSummaryPayload struct {
	Groups              []model.QuotaGroup
	BankedResets        []model.BankedQuotaReset
	ModelAvailabilities map[string]model.ModelAvailabilityState
}

// BankedQuotaResetOutcome 表示调用 claimBankedQuotaReset 后返回的汇总增量结果。
type BankedQuotaResetOutcome struct {
	HasSummary          bool
	Groups              []model.QuotaGroup
	BankedResets        []model.BankedQuotaReset
	ModelAvailabilities map[string]model.ModelAvailabilityState
}

func parseQuotaSummaryResponse(body string) quotaSummaryPayload {
	groups := parseQuotaSummaryGroups(body)
	root := unwrapQuotaSummaryObject(body)
	if root == nil {
		return quotaSummaryPayload{Groups: groups}
	}
	return quotaSummaryPayload{
		Groups:              groups,
		BankedResets:        parseBankedQuotaResets(root),
		ModelAvailabilities: parseModelAvailabilities(root),
	}
}

func unwrapQuotaSummaryObject(body string) map[string]any {
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil || root == nil {
		return nil
	}
	if nested, ok := root["response"].(map[string]any); ok && nested != nil {
		root = nested
	}
	for _, key := range []string{"quotaSummary", "quota_summary"} {
		if nested, ok := root[key].(map[string]any); ok && nested != nil {
			return nested
		}
	}
	return root
}

func parseBankedQuotaResets(root map[string]any) []model.BankedQuotaReset {
	var rawList []any
	for _, key := range []string{"bankedResets", "banked_resets"} {
		if list, ok := root[key].([]any); ok {
			rawList = list
			break
		}
	}
	if len(rawList) == 0 {
		return nil
	}
	out := make([]model.BankedQuotaReset, 0, len(rawList))
	for _, item := range rawList {
		obj, ok := item.(map[string]any)
		if !ok || obj == nil {
			continue
		}
		resetID := model.FirstTrimmedMapString(obj, "resetId", "reset_id")
		if resetID == "" {
			continue
		}
		expireIso := model.FirstTrimmedMapString(obj, "expireTime", "expire_time")
		expireEpoch := parseRFC3339Unix(expireIso)
		claimable, _ := obj["claimable"].(bool)
		out = append(out, model.BankedQuotaReset{
			ResetID:                resetID,
			DisplayLabel:           model.FirstTrimmedMapString(obj, "displayLabel", "display_label"),
			ExpireTimeIso:          expireIso,
			ExpireTimeEpochSeconds: expireEpoch,
			Claimable:              claimable,
			IneligibleReason:       normalizeIneligibleReason(obj["ineligibleReason"], obj["ineligible_reason"]),
			RemainingCount:         parseIntValue(obj["remainingCount"], obj["remaining_count"]),
			BucketIDs:              parseUniqueStringSlice(obj["bucketIds"], obj["bucket_ids"]),
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseModelAvailabilities(root map[string]any) map[string]model.ModelAvailabilityState {
	var raw any
	for _, key := range []string{"modelAvailabilities", "model_availabilities"} {
		if v, exists := root[key]; exists && v != nil {
			raw = v
			break
		}
	}
	if raw == nil {
		return nil
	}
	out := make(map[string]model.ModelAvailabilityState)
	switch typed := raw.(type) {
	case map[string]any:
		for rawModel, rawState := range typed {
			modelID := model.NormalizeModelID(rawModel)
			state := normalizeModelAvailabilityState(rawState)
			if modelID != "" && state != "" {
				out[modelID] = state
			}
		}
	case []any:
		for _, item := range typed {
			obj, ok := item.(map[string]any)
			if !ok || obj == nil {
				continue
			}
			modelID := model.NormalizeModelID(model.FirstTrimmedMapString(obj, "model", "modelId", "model_id", "key"))
			rawState := obj["state"]
			if rawState == nil {
				rawState = obj["availability"]
			}
			if rawState == nil {
				rawState = obj["value"]
			}
			state := normalizeModelAvailabilityState(rawState)
			if modelID != "" && state != "" {
				out[modelID] = state
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeIneligibleReason(values ...any) string {
	for _, val := range values {
		switch v := val.(type) {
		case string:
			trimmed := strings.TrimSpace(v)
			if trimmed == "" {
				continue
			}
			upper := strings.ToUpper(trimmed)
			upper = strings.TrimPrefix(upper, "QUOTA_SUMMARY_BANKED_RESET_INELIGIBLE_REASON_")
			if upper == "UNSPECIFIED" || upper == "" {
				continue
			}
			return upper
		case float64:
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

func normalizeModelAvailabilityState(raw any) model.ModelAvailabilityState {
	switch v := raw.(type) {
	case string:
		upper := strings.ToUpper(strings.TrimSpace(v))
		upper = strings.TrimPrefix(upper, "MODEL_AVAILABILITY_STATE_")
		switch upper {
		case model.ModelAvailabilityOperational,
			model.ModelAvailabilityHighTraffic,
			model.ModelAvailabilityCongested:
			return upper
		}
	case float64:
		switch int(v) {
		case 1:
			return model.ModelAvailabilityOperational
		case 2:
			return model.ModelAvailabilityHighTraffic
		case 3:
			return model.ModelAvailabilityCongested
		}
	case map[string]any:
		for _, key := range []string{"state", "availability", "status"} {
			if state := normalizeModelAvailabilityState(v[key]); state != "" {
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

func parseIntValue(values ...any) int {
	for _, val := range values {
		switch v := val.(type) {
		case float64:
			return int(v)
		case int:
			return v
		case int64:
			return int(v)
		case string:
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				return n
			}
		}
	}
	return 0
}

func parseUniqueStringSlice(values ...any) []string {
	for _, val := range values {
		rawList, ok := val.([]any)
		if !ok {
			continue
		}
		seen := make(map[string]struct{}, len(rawList))
		out := make([]string, 0, len(rawList))
		for _, elem := range rawList {
			str, ok := elem.(string)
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
		return "", false, nil, fmt.Errorf("账号暂无可用凭据")
	}
	token = account.Tokens.AccessToken
	if account.Tokens.IsExpiringSoon(60) && account.Tokens.RefreshToken != "" && f.tokenRefresh != nil {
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
	endpoint := cloudCodeBaseURL() + "/v1internal:claimBankedQuotaReset"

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
			return BankedQuotaResetOutcome{}, fmt.Errorf("HTTP 401 Unauthorized: Access Token 已失效")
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
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil || raw == nil {
		return BankedQuotaResetOutcome{}
	}
	if nested, ok := raw["response"].(map[string]any); ok && nested != nil {
		raw = nested
	}
	var summaryMap map[string]any
	for _, key := range []string{"quotaSummary", "quota_summary"} {
		if m, ok := raw[key].(map[string]any); ok && m != nil {
			summaryMap = m
			break
		}
	}
	if summaryMap == nil {
		return BankedQuotaResetOutcome{}
	}
	encoded, err := json.Marshal(summaryMap)
	if err != nil {
		return BankedQuotaResetOutcome{}
	}
	parsed := parseQuotaSummaryResponse(string(encoded))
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
