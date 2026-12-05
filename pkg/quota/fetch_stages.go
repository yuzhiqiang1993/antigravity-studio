package quota

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

type backgroundTierReuseKey struct{}

// WithBackgroundTierReuse 标记当前调用来自后台自动轮询，允许复用近期有效的 projectID 与套餐元数据跳过阶段 1。
func WithBackgroundTierReuse(ctx context.Context, existing *model.AccountQuotaSnapshot) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if existing == nil {
		return ctx
	}
	cp := *existing
	return context.WithValue(ctx, backgroundTierReuseKey{}, &cp)
}

func backgroundTierReuseSnapshot(ctx context.Context) *model.AccountQuotaSnapshot {
	if ctx == nil {
		return nil
	}
	snap, _ := ctx.Value(backgroundTierReuseKey{}).(*model.AccountQuotaSnapshot)
	return snap
}

type quotaFetch struct {
	fetcher             *Fetcher
	account             model.AccountInfo
	client              *http.Client
	token               string
	projectID           string
	lead                loadCodeAssistResult
	tierName            *string
	groups              []model.QuotaGroup
	bankedResets        []model.BankedQuotaReset
	modelAvailabilities map[string]model.ModelAvailabilityState
	models              []model.ModelQuotaInfo
	lastErr             error // includes recoverable failures from earlier hosts or stages
	skippedLoadTier     bool
	projectInvalidErr   bool
}

func (q *quotaFetch) canSkipLoadTier(existing *model.AccountQuotaSnapshot) bool {
	if existing == nil || strings.TrimSpace(q.projectID) == "" {
		return false
	}
	if existing.IsError || existing.IsForbidden || strings.TrimSpace(existing.IneligibleReason) != "" {
		return false
	}
	hasTierEvidence := strings.TrimSpace(existing.CurrentTierID) != "" ||
		strings.TrimSpace(existing.PaidTierID) != "" ||
		(existing.TierName != nil && strings.TrimSpace(*existing.TierName) != "")
	if !hasTierEvidence {
		return false
	}
	return q.fetcher.tierRecentlySynced(q.account.ID, existing, time.Now())
}

func (q *quotaFetch) seedLeadFromSnapshot(existing *model.AccountQuotaSnapshot) {
	q.lead = loadCodeAssistResult{
		ProjectID:     q.projectID,
		CurrentTierID: existing.CurrentTierID,
		PaidTierID:    existing.PaidTierID,
		PaidTierName:  existing.PaidTierName,
		Tier:          existing.Tier,
		IsPro:         existing.IsPro,
	}
	if existing.TierName != nil {
		name := *existing.TierName
		q.lead.TierName = name
		q.tierName = &name
	}
	if existing.AICredits != nil {
		credits := *existing.AICredits
		q.lead.AICredits = &credits
	}
}

func (q *quotaFetch) runQuotaStages(ctx context.Context) (*model.AccountQuotaSnapshot, error) {
	if snapshot, err := q.loadGroups(ctx); snapshot != nil || err != nil {
		return snapshot, err
	}
	return q.loadModels(ctx)
}

func (q *quotaFetch) shouldFallbackToLoadTier(ctx context.Context, snap *model.AccountQuotaSnapshot, err error) bool {
	if !q.skippedLoadTier || !q.projectInvalidErr || snap != nil || ctx.Err() != nil {
		return false
	}
	if err != nil {
		msg := strings.ToUpper(err.Error())
		if strings.Contains(msg, "401") || strings.Contains(msg, "UNAUTHENTICATED") {
			return false
		}
	}
	return true
}

func (q *quotaFetch) resetForFullLoadTier() {
	q.skippedLoadTier = false
	q.projectInvalidErr = false
	q.projectID = ""
	q.lead = loadCodeAssistResult{Tier: model.TierFree}
	q.tierName = nil
	q.groups = nil
	q.bankedResets = nil
	q.modelAvailabilities = nil
	q.models = nil
	q.lastErr = nil
}

func (q *quotaFetch) forbidden(body string) *model.AccountQuotaSnapshot {
	raw := formatRawErrorResponse(body)
	hasAdvancedCohort := len(q.models) > 0 && (&model.AccountQuotaSnapshot{Models: q.models}).DetectAdvancedModelsCohort()
	snapshot := &model.AccountQuotaSnapshot{
		AccountID:               q.account.ID,
		Email:                   q.account.Profile.Email,
		FetchedAt:               time.Now().UnixMilli(),
		TierName:                q.tierName,
		Tier:                    q.lead.Tier,
		IsPro:                   q.lead.IsPro,
		ProChannelTier:          proChannelTierOf(q.lead.IsPro),
		HasAdvancedModelsCohort: hasAdvancedCohort,
		AICredits:               q.lead.AICredits,
		Models:                  []model.ModelQuotaInfo{},
		Groups:                  []model.QuotaGroup{},
		IsForbidden:             true,
		IsError:                 false,
		ErrorMessage:            &raw,
	}
	applyTierEvidence(snapshot, q.lead)
	if snapshot.ValidationURL == "" {
		snapshot.ValidationURL = extractValidationURLFromErrorBody(body)
	}
	if snapshot.IneligibleReason == "" {
		snapshot.IneligibleReason = extractErrorReasonFromErrorBody(body)
	}
	return snapshot
}

// checkForbidden 只处理有明确归因的 403；其他响应沿用各端点的失败或降级策略。
func (q *quotaFetch) checkForbidden(endpoint, body string, allowChallenge bool) (*model.AccountQuotaSnapshot, error) {
	if network.IsCloudCodeInsufficientScope(body) {
		return nil, fmt.Errorf("%s HTTP 403: %w", endpoint, network.ErrCloudCodeInsufficientScope)
	}
	if IsFatalAccountProbeError(body, http.StatusForbidden) || (allowChallenge && hasValidationChallengeMarker(body)) {
		return q.forbidden(body), nil
	}
	return nil, nil
}

func evictIdleConnections(client *http.Client) {
	if client != nil {
		client.CloseIdleConnections()
	}
}

func errQuotaUnauthorized() error {
	return fmt.Errorf("HTTP 401 Unauthorized: Access Token 已失效")
}

func (q *quotaFetch) noteTransportFailure(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	evictIdleConnections(q.client)
	q.lastErr = err
	return nil
}

func (q *quotaFetch) loadTier(ctx context.Context) (*model.AccountQuotaSnapshot, error) {
	loadCodeAssistOK := false
	lastLoadBody := ""
	host := network.EffectiveCloudCodeBaseURL()

	// ===== 阶段 1：loadCodeAssist 获取项目 ID、订阅层级与 Google One AI 积分 =====
	for attempt := 0; attempt < 2; attempt++ {
		body, status, err := q.fetcher.postJSON(ctx, q.client, host+"/v1internal:loadCodeAssist", q.token, `{"metadata":{"ideType":"ANTIGRAVITY"}}`)
		if err != nil {
			if ctxErr := q.noteTransportFailure(ctx, err); ctxErr != nil {
				return nil, ctxErr
			}
			continue
		}
		if status == http.StatusUnauthorized {
			return nil, errQuotaUnauthorized()
		}
		if status == http.StatusForbidden {
			if snapshot, err := q.checkForbidden("loadCodeAssist", body, true); snapshot != nil || err != nil {
				return snapshot, err
			}
			q.lastErr = fmt.Errorf("loadCodeAssist HTTP 403 Forbidden: 非官方风控响应或代理网关拦截")
			break
		}
		if status < 200 || status >= 300 {
			q.lastErr = fmt.Errorf("loadCodeAssist HTTP %d", status)
			if status >= http.StatusInternalServerError {
				continue
			}
			break
		}

		parsed, validJSON := tryParseLoadCodeAssist(body)
		if !validJSON {
			q.lastErr = fmt.Errorf("loadCodeAssist 响应不是有效 JSON")
			continue
		}
		q.lead = parsed
		lastLoadBody = body
		loadCodeAssistOK = true
		if parsed.ProjectID != "" {
			if err := q.commitResolvedProjectID(ctx, parsed.ProjectID); err != nil {
				return nil, err
			}
		}
		if parsed.TierName != "" {
			name := parsed.TierName
			q.tierName = &name
		} else {
			q.tierName = nil
		}
		// 消费级账号（含 Google AI Pro）的 currentTier.id 恒为 free-tier，
		// 真实套餐由 paidTier 决定（Pro 为 g1-pro-tier，Free 为 free-tier）。
		// 已知 Free 账号不再双发 loadCodeAssist；历史付费或首次未知层级偶发漏返 paidTier 时才复查一次。
		if q.account.Profile.Tier != model.TierFree && attempt == 0 &&
			strings.EqualFold(parsed.CurrentTierID, "free-tier") &&
			parsed.PaidTierID == "" && parsed.PaidTierName == "" && len(parsed.IneligibleTiers) == 0 {
			continue
		}
		break
	}
	if !loadCodeAssistOK {
		if q.lastErr == nil {
			q.lastErr = fmt.Errorf("loadCodeAssist 未返回有效响应")
		}
		return nil, fmt.Errorf("拉取账号配额失败: %w", q.lastErr)
	}
	if strings.TrimSpace(q.projectID) == "" {
		snap, err := q.resolveMissingTierProject(ctx, host, lastLoadBody)
		if snap == nil && err == nil {
			q.fetcher.recordTierSynced(q.account.ID, time.Now())
		}
		return snap, err
	}
	q.fetcher.recordTierSynced(q.account.ID, time.Now())
	return nil, nil
}

func (q *quotaFetch) commitResolvedProjectID(ctx context.Context, projectID string) error {
	if write := q.fetcher.onProjectIDResolved; write != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := write(q.account, projectID); err != nil {
			return fmt.Errorf("%w: %w", errProjectWrite, err)
		}
	}
	q.projectID = projectID
	q.account.CloudCodeProjectID = projectID
	return nil
}

func (q *quotaFetch) resolveMissingTierProject(ctx context.Context, host, loadBody string) (*model.AccountQuotaSnapshot, error) {
	if len(q.lead.IneligibleTiers) > 0 && q.lead.CurrentTierID == "" && q.lead.PaidTierID == "" {
		return q.forbidden(q.lead.primaryIneligibleReason()), nil
	}
	ua, uaErr := network.ResolveCloudCodeUserAgentStrict(q.fetcher.userAgentProvider)
	if uaErr != nil {
		return nil, uaErr
	}
	pid, err := network.TryAutoOnboardFromLoadCodeAssist(ctx, q.client, host, q.token, ua, []byte(loadBody))
	if err != nil {
		if httpErr, ok := network.IsCloudCodeProjectHTTPError(err); ok {
			if httpErr.StatusCode == http.StatusUnauthorized {
				return nil, errQuotaUnauthorized()
			}
			if httpErr.StatusCode == http.StatusForbidden {
				rawBody := httpErr.RawBody
				if strings.TrimSpace(rawBody) == "" {
					rawBody = httpErr.Body
				}
				if snapshot, fErr := q.checkForbidden("onboardUser", rawBody, true); snapshot != nil || fErr != nil {
					return snapshot, fErr
				}
			}
		}
		return nil, fmt.Errorf("拉取账号配额失败: %w", err)
	}
	if err := q.commitResolvedProjectID(ctx, pid); err != nil {
		return nil, err
	}
	return nil, nil
}

func (q *quotaFetch) loadGroups(ctx context.Context) (*model.AccountQuotaSnapshot, error) {
	if strings.TrimSpace(q.projectID) == "" {
		return nil, fmt.Errorf("拉取账号配额失败: %w", network.ErrMissingCloudCodeProjectID)
	}
	// ===== 阶段 2：retrieveUserQuotaSummary 拉取模型族配额分组 =====
	host := network.EffectiveCloudCodeBaseURL()
	reqBody := fmt.Sprintf(`{"project":%s}`, jsonString(q.projectID))
	for attempt := 0; attempt < 2; attempt++ {
		body, status, err := q.fetcher.postJSON(ctx, q.client, host+"/v1internal:retrieveUserQuotaSummary", q.token, reqBody)
		if err != nil {
			if ctxErr := q.noteTransportFailure(ctx, err); ctxErr != nil {
				return nil, ctxErr
			}
			continue
		}
		if status == http.StatusUnauthorized {
			return nil, errQuotaUnauthorized()
		}
		if status == http.StatusForbidden {
			if snapshot, err := q.checkForbidden("retrieveUserQuotaSummary", body, true); snapshot != nil || err != nil {
				return snapshot, err
			}
			q.lastErr = fmt.Errorf("retrieveUserQuotaSummary HTTP 403 Forbidden: 非官方风控响应或代理网关拦截")
			break
		}
		if status < 200 || status >= 300 {
			if status == http.StatusBadRequest || status == http.StatusNotFound {
				q.projectInvalidErr = true
			}
			q.lastErr = fmt.Errorf("retrieveUserQuotaSummary HTTP %d", status)
			if status >= http.StatusInternalServerError {
				continue
			}
			break
		}

		summary := parseQuotaSummaryResponse(body)
		q.groups = append(q.groups, summary.Groups...)
		q.bankedResets = summary.BankedResets
		q.modelAvailabilities = summary.ModelAvailabilities
		break
	}

	return nil, nil
}

func (q *quotaFetch) loadModels(ctx context.Context) (*model.AccountQuotaSnapshot, error) {
	if strings.TrimSpace(q.projectID) == "" {
		return nil, fmt.Errorf("拉取账号可用模型列表失败: %w", network.ErrMissingCloudCodeProjectID)
	}
	// ===== 阶段 3：fetchAvailableModels 获取细分模型池列表 =====
	var stage3Err error
	stage3OK := false
	host := network.EffectiveCloudCodeBaseURL()
	reqBody := network.BuildFetchAvailableModelsRequestBody(q.projectID)
	for attempt := 0; attempt < 2; attempt++ {
		body, status, err := q.fetcher.postJSON(ctx, q.client, host+"/v1internal:fetchAvailableModels", q.token, reqBody)
		if err != nil {
			if ctxErr := q.noteTransportFailure(ctx, err); ctxErr != nil {
				return nil, ctxErr
			}
			stage3Err = err
			log.Printf("[Quota] %s (%s) fetchAvailableModels 请求异常 (%s, attempt=%d): %v",
				q.account.Profile.Email, q.account.ID, host, attempt+1, err)
			continue
		}
		if status == http.StatusUnauthorized {
			return nil, errQuotaUnauthorized()
		}
		if status == http.StatusForbidden {
			// 局部非核心端点 403 隔离：阶段 2 已成功且非致命封禁时不把整个快照标记为 forbidden
			if snapshot, err := q.checkForbidden("fetchAvailableModels", body, len(q.groups) == 0); snapshot != nil || err != nil {
				return snapshot, err
			}
			stage3Err = fmt.Errorf("fetchAvailableModels HTTP 403 Forbidden: 非官方风控或局部模型限制")
			q.lastErr = stage3Err
			log.Printf("[Quota] %s (%s) fetchAvailableModels HTTP 403 (%s): %s",
				q.account.Profile.Email, q.account.ID, host, network.SummarizeCloudCodeErrorBody(body, 200))
			break
		}
		if status < 200 || status >= 300 {
			if status == http.StatusBadRequest || status == http.StatusNotFound {
				q.projectInvalidErr = true
			}
			stage3Err = fmt.Errorf("fetchAvailableModels HTTP %d", status)
			q.lastErr = stage3Err
			log.Printf("[Quota] %s (%s) fetchAvailableModels HTTP %d (%s, attempt=%d): %s",
				q.account.Profile.Email, q.account.ID, status, host, attempt+1, network.SummarizeCloudCodeErrorBody(body, 200))
			if status >= http.StatusInternalServerError {
				continue
			}
			break
		}

		parsedModels := parseModelQuotas(body)
		if parsedModels == nil {
			stage3Err = fmt.Errorf("fetchAvailableModels 响应格式异常，缺少有效的 models 字段")
			q.lastErr = stage3Err
			log.Printf("[Quota] %s (%s) fetchAvailableModels 响应缺少 models (%s, attempt=%d): %s",
				q.account.Profile.Email, q.account.ID, host, attempt+1, network.SummarizeCloudCodeErrorBody(body, 200))
			continue
		}
		q.models = parsedModels
		stage3OK = true
		break
	}

	if !stage3OK {
		if len(q.lead.IneligibleTiers) > 0 && len(q.groups) == 0 {
			return q.forbidden(q.lead.primaryIneligibleReason()), nil
		}
		if stage3Err == nil {
			stage3Err = q.lastErr
		}
		if stage3Err == nil {
			stage3Err = fmt.Errorf("fetchAvailableModels 未返回有效模型列表")
		}
		return nil, fmt.Errorf("拉取账号可用模型列表失败: %w", stage3Err)
	}

	if len(q.groups) == 0 && len(q.models) == 0 && q.lastErr != nil {
		return nil, fmt.Errorf("拉取账号配额失败: %w", q.lastErr)
	}
	return nil, nil
}

func (q *quotaFetch) finish(ctx context.Context) (*model.AccountQuotaSnapshot, error) {
	if shouldProbeInference(ctx) {
		if snap, err := q.runStage4InferenceProbe(ctx); snap != nil || err != nil {
			return snap, err
		}
	}

	if len(q.groups) == 0 {
		log.Printf("[Quota] retrieveUserQuotaSummary: no parsed summary buckets; retaining %d model quota slots without complete summary evidence", len(q.models))
	}
	for _, group := range q.groups {
		hasWeekly, hasFiveHour := false, false
		for _, bucket := range group.Buckets {
			hasWeekly = hasWeekly || bucket.Window == model.QuotaWindowWeekly
			hasFiveHour = hasFiveHour || bucket.Window == model.QuotaWindowFiveHour
		}
		if !hasWeekly || !hasFiveHour {
			log.Printf("[Quota] retrieveUserQuotaSummary: incomplete %s summary (weekly=%t, fiveHour=%t); retaining available quota slots", group.ID, hasWeekly, hasFiveHour)
		}
	}

	// 校验修正无重置时间的默认满额汇总桶，并归一化窗口顺序：5h 在前，weekly 在后
	reconcileSummaryGroupsWithModels(q.groups, q.models)
	sortQuotaBuckets(q.groups)
	sortModelQuotaWindows(q.models)

	snapshot := &model.AccountQuotaSnapshot{
		AccountID:           q.account.ID,
		Email:               q.account.Profile.Email,
		FetchedAt:           time.Now().UnixMilli(),
		TierName:            q.tierName,
		Tier:                q.lead.Tier,
		IsPro:               q.lead.IsPro,
		ProChannelTier:      proChannelTierOf(q.lead.IsPro),
		AICredits:           q.lead.AICredits,
		Models:              q.models,
		Groups:              q.groups,
		BankedResets:        q.bankedResets,
		ModelAvailabilities: q.modelAvailabilities,
	}
	applyTierEvidence(snapshot, q.lead)
	snapshot.HasAdvancedModelsCohort = snapshot.DetectAdvancedModelsCohort()
	// 模型身份来自上游观测，不依赖账号额度快照是否随后提交。
	store.DefaultOfficialIdentityRegistry().LearnFromQuotaSnapshot(*snapshot)
	return snapshot, nil
}

func (q *quotaFetch) runStage4InferenceProbe(ctx context.Context) (*model.AccountQuotaSnapshot, error) {
	probeModel := selectProbeModel(q.models)
	if probeModel == "" {
		recordInferenceProbeOutcome(ctx, ProbeOutcome{
			Executed: false,
			Status:   model.AvailabilityProbeInconclusive,
			Message:  "未找到可用于探测的轻量文本模型",
		})
		return nil, nil
	}
	host := network.EffectiveCloudCodeBaseURL()
	var lastMsg string
	for attempt := 0; attempt < 2; attempt++ {
		probeCtx, probeCancel := context.WithTimeout(ctx, 15*time.Second)
		body, status, err := q.fetcher.probeAccountInference(probeCtx, q.client, host, q.token, q.projectID, probeModel)
		probeCancel()
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastMsg = fmt.Sprintf("推理探针请求异常: %v", err)
			log.Printf("[Quota] %s (%s) streamGenerateContent 探针异常 (%s, model=%s, attempt=%d): %v",
				q.account.Profile.Email, q.account.ID, host, probeModel, attempt+1, err)
			evictIdleConnections(q.client)
			continue
		}
		if IsFatalAccountProbeError(body, status) {
			snap := q.forbidden(body)
			recordInferenceProbeOutcome(ctx, ProbeOutcome{
				Executed: true,
				Status:   model.AvailabilityProbeSuspended,
				ModelID:  probeModel,
				Message:  defaultProbeMessage(model.AvailabilityProbeSuspended),
				RawError: derefString(snap.ErrorMessage),
			})
			return snap, nil
		}
		if status == http.StatusUnauthorized {
			return nil, errQuotaUnauthorized()
		}
		if status == http.StatusForbidden && !network.IsCloudCodeInsufficientScope(body) && hasValidationChallengeMarker(body) {
			snap := q.forbidden(body)
			st := classifyForbiddenProbeReason(snap.IneligibleReason, body)
			recordInferenceProbeOutcome(ctx, ProbeOutcome{
				Executed: true,
				Status:   st,
				ModelID:  probeModel,
				Message:  defaultProbeMessage(st),
				RawError: derefString(snap.ErrorMessage),
			})
			return snap, nil
		}
		if status == http.StatusOK {
			if network.CompletedCloudCodeProbe(body) {
				markInferenceProbeVerified(ctx)
				recordInferenceProbeOutcome(ctx, ProbeOutcome{
					Executed: true,
					Status:   model.AvailabilityProbeAvailable,
					ModelID:  probeModel,
					Message:  defaultProbeMessage(model.AvailabilityProbeAvailable),
				})
			} else {
				lastMsg = "推理探针流式响应未正常完成"
				log.Printf("[Quota] %s (%s) streamGenerateContent 探针响应未完成 (%s, model=%s): %s",
					q.account.Profile.Email, q.account.ID, host, probeModel, network.SummarizeCloudCodeErrorBody(body, 200))
			}
			break
		}
		lastMsg = summarizeInconclusiveHTTPStatus(status, body)
		log.Printf("[Quota] %s (%s) streamGenerateContent 探针 HTTP %d (%s, model=%s, attempt=%d): %s",
			q.account.Profile.Email, q.account.ID, status, host, probeModel, attempt+1, network.SummarizeCloudCodeErrorBody(body, 200))
		if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
			break
		}
	}
	if !isInferenceProbeVerified(ctx) {
		if lastMsg == "" {
			lastMsg = defaultProbeMessage(model.AvailabilityProbeInconclusive)
		}
		recordInferenceProbeOutcome(ctx, ProbeOutcome{
			Executed: true,
			Status:   model.AvailabilityProbeInconclusive,
			ModelID:  probeModel,
			Message:  lastMsg,
		})
	}
	return nil, nil
}

func derefString(ptr *string) string {
	if ptr == nil {
		return ""
	}
	return *ptr
}
