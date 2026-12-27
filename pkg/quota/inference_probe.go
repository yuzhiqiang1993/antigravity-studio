package quota

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	maxInferenceProbeAttempts = 2
	inferenceProbeTimeout     = 15 * time.Second
)

type inferenceProbeContextKey struct{}

// ProbeOutcome 记录单次可用性推理探针的执行状态与归因结论。
type ProbeOutcome struct {
	Executed bool
	Status   model.AvailabilityProbeStatus
	ModelID  string
	Message  string
	RawError string
}

type inferenceProbeState struct {
	skip       func() bool
	skipped    bool
	verifiedOK bool
	outcome    ProbeOutcome
}

// WithInferenceProbe 为显式手动刷新启用 Stage 4 推理可用性探测（后台自动轮询不启用）。
func WithInferenceProbe(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, inferenceProbeContextKey{}, &inferenceProbeState{})
}

func shouldProbeInference(ctx context.Context) bool {
	return ctx != nil && ctx.Value(inferenceProbeContextKey{}) != nil
}

func markInferenceProbeVerified(ctx context.Context) {
	if ctx == nil {
		return
	}
	if st, ok := ctx.Value(inferenceProbeContextKey{}).(*inferenceProbeState); ok && st != nil {
		st.verifiedOK = true
	}
}

func isInferenceProbeVerified(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	if st, ok := ctx.Value(inferenceProbeContextKey{}).(*inferenceProbeState); ok && st != nil {
		return st.verifiedOK
	}
	return false
}

func recordInferenceProbeOutcome(ctx context.Context, outcome ProbeOutcome) {
	if ctx == nil {
		return
	}
	if st, ok := ctx.Value(inferenceProbeContextKey{}).(*inferenceProbeState); ok && st != nil {
		st.outcome = outcome
	}
}

func readInferenceProbeOutcome(ctx context.Context) ProbeOutcome {
	if ctx == nil {
		return ProbeOutcome{}
	}
	if st, ok := ctx.Value(inferenceProbeContextKey{}).(*inferenceProbeState); ok && st != nil {
		return st.outcome
	}
	return ProbeOutcome{}
}

// classifyForbiddenProbeReason 对 403 响应进行账号级别归因：
// 区分 ToS 封禁、账号安全验证（VALIDATION_REQUIRED）与地区/订阅许可限制。
func classifyForbiddenProbeReason(ineligibleReason, body string) model.AvailabilityProbeStatus {
	if model.IsAccountSuspendedMessage(body) || model.IsAccountSuspendedMessage(ineligibleReason) {
		return model.AvailabilityProbeSuspended
	}
	reasonUpper := strings.ToUpper(strings.TrimSpace(ineligibleReason))
	lower := strings.ToLower(body)
	switch reasonUpper {
	case "UNSUPPORTED_LOCATION", "USER_LOCATION_NOT_SUPPORTED", "LOCATION_NOT_SUPPORTED",
		"SUBSCRIPTION_REQUIRED", "AGE_VERIFICATION_REQUIRED", "UNDER_AGE",
		"WORKSPACE_ADMIN_DISABLED", "ENTERPRISE_NOT_SUPPORTED",
		"INELIGIBLE_ACCOUNT", "ACCOUNT_NOT_ELIGIBLE", "CONSUMER_TERMS_NOT_ACCEPTED":
		return model.AvailabilityProbeRestricted
	}
	if isUnsupportedLocationText(lower) ||
		strings.Contains(lower, "subscription_required") ||
		strings.Contains(lower, "does not have a valid license") ||
		strings.Contains(lower, "age_verification_required") ||
		strings.Contains(lower, "workspace_admin_disabled") ||
		strings.Contains(lower, "enterprise_not_supported") {
		return model.AvailabilityProbeRestricted
	}
	if reasonUpper == "VALIDATION_REQUIRED" ||
		strings.Contains(lower, "validation_required") ||
		strings.Contains(lower, "verify your account") ||
		strings.Contains(lower, "g.co/verify/") ||
		extractValidationURLFromErrorBody(body) != "" ||
		hasValidationChallengeMarker(body) {
		return model.AvailabilityProbeVerificationRequired
	}
	return model.AvailabilityProbeRestricted
}

func deriveProbeOutcomeFromSnapshot(snap *model.AccountQuotaSnapshot) ProbeOutcome {
	if snap == nil {
		return ProbeOutcome{Status: model.AvailabilityProbeInconclusive}
	}
	rawErr := ""
	if snap.ErrorMessage != nil {
		rawErr = *snap.ErrorMessage
	}
	if snap.IsForbidden {
		status := classifyForbiddenProbeReason(snap.IneligibleReason, rawErr)
		return ProbeOutcome{
			Executed: false,
			Status:   status,
			Message:  defaultProbeMessage(status),
			RawError: rawErr,
		}
	}
	if snap.IsError {
		if model.IsAccountSuspendedMessage(rawErr) {
			return ProbeOutcome{
				Executed: false,
				Status:   model.AvailabilityProbeSuspended,
				Message:  defaultProbeMessage(model.AvailabilityProbeSuspended),
				RawError: rawErr,
			}
		}
		return ProbeOutcome{
			Executed: false,
			Status:   model.AvailabilityProbeInconclusive,
			Message:  rawErr,
			RawError: rawErr,
		}
	}
	return ProbeOutcome{}
}

func defaultProbeMessage(status model.AvailabilityProbeStatus) string {
	switch status {
	case model.AvailabilityProbeAvailable:
		return "Antigravity 推理服务可用"
	case model.AvailabilityProbeSuspended:
		return "Antigravity 服务已被封禁或停用"
	case model.AvailabilityProbeVerificationRequired:
		return "账号需要完成 Antigravity 安全验证"
	case model.AvailabilityProbeRestricted:
		return "账号当前受地区或订阅许可限制"
	case model.AvailabilityProbeExpired:
		return "账号登录凭据已失效，请重新登录"
	case model.AvailabilityProbeInconclusive:
		return "本次探针未得到明确结论，原账号状态未变更"
	default:
		return ""
	}
}

func summarizeInconclusiveHTTPStatus(statusCode int, body string) string {
	summary := network.SummarizeCloudCodeErrorBody(body, 160)
	if summary == "" {
		return fmt.Sprintf("推理探针返回 HTTP %d，暂不能判定封禁状态", statusCode)
	}
	return fmt.Sprintf("推理探针返回 HTTP %d: %s", statusCode, summary)
}

// probeAccountInference 使用与官方客户端一致的 SSE 请求信封执行轻量短流解封复核，
// 并完整读取响应体至 EOF，避免半途断流触发服务端 RST_STREAM 统计。
func (f *Fetcher) probeAccountInference(ctx context.Context, client *http.Client, host, token, projectID, modelID string) (string, int, error) {
	ctx, cancel := context.WithTimeout(ctx, inferenceProbeTimeout)
	defer cancel()

	ua, err := network.ResolveCloudCodeUserAgentStrict(f.userAgentProvider, f.clientRegistry.Hosts().UserAgent)
	if err != nil {
		return "", 0, err
	}
	payloadBytes, err := network.BuildOfficialProbePayload(projectID, modelID, "", ua)
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+network.CloudCodeStreamGeneratePath, bytes.NewReader(payloadBytes))
	if err != nil {
		return "", 0, err
	}
	network.SetCloudCodeHeaders(req, token, ua)
	req.Header.Set(model.HeaderAccept, model.ContentTypeEventStream)

	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusOK {
		data, drainErr := network.DrainStreamResponse(ctx, resp.Body, maxQuotaResponseBytes)
		if drainErr != nil {
			return string(data), resp.StatusCode, drainErr
		}
		body := string(data)
		if strings.Contains(body, `"error"`) {
			if raw, code := probeStreamError(body); code != 0 {
				return raw, code, nil
			}
		}
		return body, resp.StatusCode, nil
	}

	// 非 2xx 只保留有界的原始错误片段，保留用于判别超限的额外字节。
	data, _, err := limitio.Read(resp.Body, maxQuotaResponseBytes)
	if err != nil {
		return "", resp.StatusCode, err
	}
	return string(data), resp.StatusCode, nil
}

// HTTP 200 可能在流内返回结构化错误。只解析完整事件的错误对象，避免把模型生成的文本判为封禁。
func probeStreamError(body string) (string, int) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	for {
		frame, rest, complete := strings.Cut(body, "\n\n")
		if !complete {
			return "", 0
		}
		body = rest
		if !strings.Contains(frame, `"error"`) {
			continue
		}
		var data []string
		for line := range strings.SplitSeq(frame, "\n") {
			if value, ok := strings.CutPrefix(line, "data:"); ok {
				data = append(data, strings.TrimSpace(value))
			}
		}
		raw := network.DecodeTextChunk([]byte(strings.Join(data, "\n"))).Error
		var detail struct {
			Code int `json:"code"`
		}
		if len(raw) > 0 && json.Unmarshal(raw, &detail) == nil &&
			(detail.Code == http.StatusForbidden || detail.Code == http.StatusBadRequest) {
			return `{"error":` + string(raw) + `}`, detail.Code
		}
	}
}

func (q *quotaFetch) runStage4InferenceProbe(ctx context.Context) (*model.AccountQuotaSnapshot, error) {
	probeModel := selectProbeModel(q.fetcher.identities, q.models)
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
	state, _ := ctx.Value(inferenceProbeContextKey{}).(*inferenceProbeState)
	for attempt := range maxInferenceProbeAttempts {
		// 额度抓取可以收尾，但禁用后不能再开始批量推理或它的重试。
		if state != nil && state.skip != nil && state.skip() {
			state.skipped = true
			return nil, nil
		}
		body, status, err := q.fetcher.probeAccountInference(ctx, q.client, host, q.token, q.projectID, probeModel)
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
		suspended := IsFatalAccountProbeError(body, status)
		if !suspended && status == http.StatusUnauthorized {
			return nil, errQuotaUnauthorized()
		}
		if suspended || isInferenceProbeChallenge(status, body) {
			snap := q.forbidden(body)
			st := model.AvailabilityProbeSuspended
			if !suspended {
				st = classifyForbiddenProbeReason(snap.IneligibleReason, body)
			}
			recordInferenceProbeOutcome(ctx, ProbeOutcome{
				Executed: true,
				Status:   st,
				ModelID:  probeModel,
				Message:  defaultProbeMessage(st),
				RawError: *snap.ErrorMessage,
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

func isInferenceProbeChallenge(status int, body string) bool {
	return status == http.StatusForbidden && !network.IsCloudCodeInsufficientScope(body) && hasValidationChallengeMarker(body)
}

// IsFatalAccountProbeError 判定响应是否属于账号级封号/禁用（如 ToS Violation / Project Suspended）。
func IsFatalAccountProbeError(body string, statusCode int) bool {
	return model.IsAccountSuspensionResponse(body, statusCode)
}

// IsConfirmedSuspensionSnapshot 判定快照是否属于已确认的 ToS 封禁/停用状态
// （含仅标记 IsForbidden=true 但缺失错误原文的遗留快照）。
// 非封禁的 403（如 UNSUPPORTED_LOCATION、VALIDATION_REQUIRED、SUBSCRIPTION_REQUIRED）
// 属于控制面实时可观测的限制，控制面恢复 200 后允许直接解除。
func IsConfirmedSuspensionSnapshot(snap *model.AccountQuotaSnapshot) bool {
	if snap == nil || !snap.IsForbidden {
		return false
	}
	if model.IsAccountSuspendedMessage(snap.IneligibleReason) {
		return true
	}
	if snap.ErrorMessage != nil {
		return model.IsAccountSuspendedMessage(*snap.ErrorMessage)
	}
	return strings.TrimSpace(snap.IneligibleReason) == "" && strings.TrimSpace(snap.ValidationURL) == ""
}

var probeVersionRegex = regexp.MustCompile(`(?i)(\d+)(?:[._-](\d+))?([bkm])?`)

// selectProbeModel 从抓取到的模型列表中动态挑选最优轻量活跃文本模型作为探针：
// 剔除 Disabled、内部专用模型与非纯文本媒体模型；无可用模型时返回 ""。
func selectProbeModel(identities *store.OfficialIdentityRegistry, modelQuotas []model.ModelQuotaInfo) string {
	hasAgentSortOrder := false
	for _, m := range modelQuotas {
		if m.AgentSortOrder != nil {
			hasAgentSortOrder = true
			break
		}
	}
	bestModel := ""
	bestScore := -1 << 30
	for _, m := range modelQuotas {
		rawID := strings.TrimSpace(m.ID)
		if m.Disabled || m.IsInternal || m.IsDeprecated || rawID == "" {
			continue
		}
		if m.IsRecommended != nil && !*m.IsRecommended {
			continue
		}
		if hasAgentSortOrder && m.AgentSortOrder == nil {
			continue
		}
		lowerRaw := strings.ToLower(rawID)
		if strings.HasSuffix(lowerRaw, "-disabled") {
			continue
		}
		scoreTarget := rawID
		isUnresolvedPlaceholder := false
		if strings.HasPrefix(lowerRaw, "model_placeholder_") {
			if canon, ok := identities.LookupPlaceholder(rawID); ok {
				scoreTarget = canon
			} else {
				isUnresolvedPlaceholder = true
			}
		}
		if isProbeExcludedModel(lowerRaw) || isProbeExcludedModel(strings.ToLower(scoreTarget)) {
			continue
		}
		score := probeModelScore(scoreTarget)
		if !m.IsExhausted {
			score += 10
		}
		if isUnresolvedPlaceholder {
			score -= 500
		} else if scoreTarget != rawID {
			score -= 50
		}
		if score > bestScore || (score == bestScore && (bestModel == "" || rawID < bestModel)) {
			bestScore = score
			bestModel = rawID
		}
	}
	return bestModel
}

func isProbeExcludedModel(lower string) bool {
	for _, prefix := range []string{"tab_", "chat_", "internal_"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	for _, keyword := range []string{"checkpointer", "summarizer", "image", "imagen", "audio", "tts", "embedding", "veo", "live"} {
		if strings.Contains(lower, keyword) {
			return true
		}
	}
	return false
}

func probeModelScore(id string) int {
	lower := strings.ToLower(strings.TrimSpace(id))
	score := 0
	if strings.Contains(lower, "flash") {
		score += 1000
	} else if strings.Contains(lower, "pro") {
		score += 400
	}
	if strings.Contains(lower, "lite") {
		score += 20
	}
	if strings.Contains(lower, "gemini") {
		score += 200
	}
	if strings.Contains(lower, "thinking") || strings.Contains(lower, "max") || strings.Contains(lower, "ultra") {
		score -= 100
	} else if strings.Contains(lower, "-high") || strings.Contains(lower, "_high") || strings.Contains(lower, "-xhigh") {
		score -= 30
	}
	if !strings.HasPrefix(lower, "model_placeholder_") {
		score += probeVersionBonus(lower)
	}
	return score
}

func probeVersionBonus(lower string) int {
	for _, match := range probeVersionRegex.FindAllStringSubmatch(lower, -1) {
		if len(match) < 4 || match[3] != "" || len(match[1]) >= 8 {
			continue
		}
		major, err := strconv.Atoi(match[1])
		if err != nil || major <= 0 || major >= 20 {
			continue
		}
		minor := 0
		if match[2] != "" && len(match[2]) < 8 {
			if parsedMinor, err := strconv.Atoi(match[2]); err == nil && parsedMinor >= 0 && parsedMinor < 100 {
				minor = parsedMinor
			}
		}
		return major*100 + minor*10
	}
	return 0
}
