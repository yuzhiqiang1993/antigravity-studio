package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

const (
	// hudMaxLiveStepAgeMs 本地工具步骤最长有效活跃窗口（15 分钟），防止宿主异常强退遗留的未闭环步骤长期挂起。
	hudMaxLiveStepAgeMs = 15 * 60 * 1000
	// localCandidateCacheTTL 候选活跃会话元数据缓存有效期。
	localCandidateCacheTTL = 800 * time.Millisecond
)

type localSessionCandidate struct {
	convID           string
	clientSource     string
	modelID          string
	requestedModelID string
	runtimeModelID   string
	upstreamModelID  string
	responseModelID  string
	accountID        string
	accountEmail     string
	hostAccountEmail string
	routingStrategy  string
	decisionReason   string
	isRelayed        bool
	providerName     string
	isOfficial       bool
	isSubagent       bool
	lastTimestamp    int64
	lastDurationMs   int64
	lastToolCallName string
	contextTokens    int64
	tokenCount       int64
}

type localStepCandidateCache struct {
	updatedAt  time.Time
	candidates []localSessionCandidate
}

func (s *StudioService) readSessionDBLiveStep(convID string) (*session.SessionDBLiveStep, model.SessionSourceType, string, bool) {
	if s == nil || convID == "" {
		return nil, "", "", false
	}
	var (
		bestStep *session.SessionDBLiveStep
		bestSrc  model.SessionSourceType
		bestPath string
	)
	for _, root := range s.sessionRoots() {
		if root.rootDir == "" {
			continue
		}
		dbPath := conversationDBPath(root.rootDir, convID)
		step, ok := session.ReadSessionDBLiveStep(dbPath)
		if !ok || step == nil {
			continue
		}
		if bestStep == nil || step.StartedAtMs > bestStep.StartedAtMs || (step.StartedAtMs == bestStep.StartedAtMs && step.StepIndex > bestStep.StepIndex) {
			bestStep = step
			bestSrc = root.sourceType
			bestPath = dbPath
		}
	}
	if bestStep == nil {
		return nil, "", "", false
	}
	return bestStep, bestSrc, bestPath, true
}

func (s *StudioService) findValidLocalLiveStep(
	convID string,
	lastTurnTs int64,
	lastTurnEndMs int64,
	lastTurnHadToolCall bool,
	nowMs int64,
) (*session.SessionDBLiveStep, model.SessionSourceType, string, bool) {
	step, srcType, dbPath, ok := s.readSessionDBLiveStep(convID)
	if !ok || step == nil {
		return nil, "", "", false
	}
	if step.StartedAtMs <= 0 || nowMs-step.StartedAtMs > hudMaxLiveStepAgeMs || step.StartedAtMs > nowMs+10000 {
		return nil, "", "", false
	}
	if lastTurnTs > 0 {
		if lastTurnEndMs <= 0 {
			lastTurnEndMs = lastTurnTs
		}
		// 若在该步骤启动 3 秒之后已有更新一轮的主对话请求完成落库，说明该工具步骤早已执行完毕
		if lastTurnEndMs > step.StartedAtMs+3000 {
			return nil, "", "", false
		}
		// 若该步骤启动时间早于最新一轮模型请求开始前 10 秒以上，说明是旧轮次遗留步骤
		if step.StartedAtMs < lastTurnTs-10000 {
			return nil, "", "", false
		}
	}
	return step, srcType, dbPath, true
}

func resolveLocalStepAction(step *session.SessionDBLiveStep) (actionKind, toolName, actionLabel, actionTarget string) {
	return resolveLocalStepActionForLang(step, "zh-CN")
}

func resolveLocalStepActionForLang(step *session.SessionDBLiveStep, lang string) (actionKind, toolName, actionLabel, actionTarget string) {
	if step == nil {
		return "", "", "", ""
	}
	if step.Status == 4 {
		tn := strings.TrimSpace(step.ToolName)
		if tn == "" {
			tn = "ask_question"
		}
		return "local_tool", tn, hudLocalizedText(lang, "等待确认", "Wait Confirm"), step.Target
	}
	if step.StepType == 23 {
		return "compression_task", "", hudLocalizedText(lang, "上下文压缩", "Context Compression"), ""
	}
	if step.StepType == 15 {
		return "thinking", "", hudLocalizedText(lang, "模型思考", "Thinking"), ""
	}
	if tn := strings.TrimSpace(step.ToolName); tn != "" {
		return "local_tool", tn, model.ResolveToolActionLabelForLang(tn, lang), step.Target
	}
	return "local_tool", "run_command", hudLocalizedText(lang, "执行命令", "Run Command"), step.Target
}

func (s *StudioService) applyLocalStepHUDMetrics(
	base *model.ComposerHUDMetrics,
	sess *model.ActiveSessionNodeState,
	convID string,
	lang string,
	nowMs int64,
) *model.ComposerHUDMetrics {
	if base == nil || sess == nil {
		return base
	}
	actionKind, actionLabel, actionTarget := model.ResolveSessionActionLabelForLang(sess, lang)
	if actionLabel == "" {
		actionLabel = hudLocalizedText(lang, "执行命令", "Run Command")
	}
	if actionTarget == "" {
		actionTarget = sess.ActionTarget
	}

	startedAtMs := nowMs - int64(sess.ElapsedSeconds)*1000
	if step, _, _, ok := s.readSessionDBLiveStep(convID); ok && step != nil && step.StartedAtMs > 0 {
		startedAtMs = step.StartedAtMs
	}
	if startedAtMs <= 0 || startedAtMs > nowMs {
		startedAtMs = nowMs
	}
	elapsedMs := max(0, nowMs-startedAtMs)

	out := *base
	out.Language = lang
	out.SourceLabel = actionLabel
	out.UpdatedAt = nowMs

	if out.Context != nil {
		ctxCopy := *out.Context
		ctxCopy.SourceLabel = actionLabel
		out.Context = &ctxCopy
	}

	var perf model.ComposerHUDPerfMetrics
	if out.Performance != nil {
		perf = *out.Performance
	} else {
		perf.Scope = "conversation"
		perf.SourceKind = "gateway"
	}
	perf.SourceLabel = actionLabel
	perf.Status = "streaming"
	if actionKind == "" {
		actionKind = "tool_call"
	}
	perf.ActionKind = actionKind
	perf.ActionLabel = actionLabel
	perf.ActionTarget = actionTarget
	perf.ErrorHint = ""
	perf.StartedAtMs = startedAtMs
	perf.DurationMs = &elapsedMs
	perf.DurationFallbackUsed = false
	perf.Timestamp = nowMs
	if perf.ModelID == "" && sess.ModelName != "" {
		perf.ModelID = sess.ModelName
	}
	out.Performance = &perf
	return &out
}

func (s *StudioService) collectLocalRunningTopologySessions(
	now time.Time,
	inFlight []model.ActiveSessionNodeState,
) []model.ActiveSessionNodeState {
	if s == nil {
		return nil
	}
	nowMs := now.UnixMilli()

	activeInFlightBySession := make(map[string]bool, len(inFlight))
	for i := range inFlight {
		sess := &inFlight[i]
		if sess.IsRetiring || sess.ActionKind == "terminal_classifier" {
			continue
		}
		if norm, ok := normalizeHUDConversationID(sess.SessionID); ok && norm != "" {
			activeInFlightBySession[norm] = true
		}
		if strings.Contains(sess.SessionID, "::") {
			if _, child, found := strings.Cut(sess.SessionID, "::"); found {
				if norm, ok := normalizeHUDConversationID(child); ok && norm != "" {
					activeInFlightBySession[norm] = true
				}
			}
		}
	}

	candidates := s.getLocalSessionCandidates(now)
	if len(candidates) == 0 {
		return nil
	}

	var result []model.ActiveSessionNodeState
	for i := range candidates {
		cand := &candidates[i]
		if cand.convID == "" || activeInFlightBySession[cand.convID] {
			continue
		}
		lastTurnEndMs := cand.lastTimestamp + cand.lastDurationMs
		if lastTurnEndMs <= 0 {
			lastTurnEndMs = cand.lastTimestamp
		}
		step, srcType, dbPath, ok := s.findValidLocalLiveStep(
			cand.convID,
			cand.lastTimestamp,
			lastTurnEndMs,
			cand.lastToolCallName != "",
			nowMs,
		)
		if !ok || step == nil {
			continue
		}
		// Studio 本体 UI 仅展示经过网关代理的会话：
		// - step_type 14/15/23（用户输入/模型思考/上下文压缩）必然对应新发起的模型请求，未进入 InFlightRegistry 即表明未走代理；
		// - 若本地步骤所属轮次边界在上一条网关记录完成之后才发起，说明期间产生了绕过网关的新模型轮次；
		// - 若对应宿主在运行期已明确处于断开/直连状态，不延续旧网关流水在 Studio UI 上呈现活跃态。
		if step.StepType == 14 || step.StepType == 15 || step.StepType == 23 {
			continue
		}
		if step.TurnStartedAtMs > 0 && ((lastTurnEndMs > 0 && step.TurnStartedAtMs > lastTurnEndMs+1500) || (cand.lastTimestamp > 0 && step.TurnStartedAtMs > cand.lastTimestamp+3000)) {
			continue
		}
		sourceHost, clientName := resolveLocalCandidateHost(cand.clientSource, srcType)
		if s.isObservedHostDisconnectedOrDirect(sourceHost, cand.lastTimestamp) {
			continue
		}

		actionKind, toolName, actionLabel, actionTarget := resolveLocalStepAction(step)
		modelID := firstNonEmpty(cand.runtimeModelID, cand.upstreamModelID, cand.responseModelID, cand.requestedModelID, cand.modelID)
		ctxTokens := cand.contextTokens
		if (modelID == "" || ctxTokens <= 0) && dbPath != "" {
			dbStats := session.ReadSessionDBTokenStats(dbPath)
			if modelID == "" && dbStats.LastModelID != "" {
				modelID = dbStats.LastModelID
			}
			if ctxTokens <= 0 && dbStats.ContextTokens > 0 {
				ctxTokens = dbStats.ContextTokens
			}
		}
		if modelID == "" {
			modelID = "gemini-4-hydrogen"
		}

		isSub := cand.isSubagent
		if !isSub {
			if parentID, _ := s.resolveHUDParentSessionID(cand.convID, ""); parentID != "" && parentID != cand.convID {
				isSub = true
			}
		}

		elapsedSec := int(max(0, nowMs-step.StartedAtMs) / 1000)
		quotaBadge := s.resolveHUDQuotaBadge(cand.accountID, cand.accountEmail, cand.isOfficial, modelID)

		result = append(result, model.ActiveSessionNodeState{
			SessionAttribution: model.SessionAttribution{
				RequestedModelID: firstNonEmpty(cand.requestedModelID, modelID),
				RuntimeModelID:   firstNonEmpty(cand.runtimeModelID, modelID),
				UpstreamModelID:  firstNonEmpty(cand.upstreamModelID, modelID),
				ResponseModelID:  cand.responseModelID,
				RoutingStrategy:  cand.routingStrategy,
				DecisionReason:   cand.decisionReason,
				HostAccountEmail: cand.hostAccountEmail,
				ProviderName:     cand.providerName,
				IsRelayed:        cand.isRelayed,
				StatusCode:       200,
			},
			SessionID:        cand.convID,
			SourceHost:       sourceHost,
			ClientSourceName: clientName,
			AccountEmail:     cand.accountEmail,
			AccountID:        cand.accountID,
			IsOfficial:       cand.isOfficial,
			ModelName:        modelID,
			QuotaBadgeText:   quotaBadge,
			ElapsedSeconds:   elapsedSec,
			TokenCount:       0,
			ContextTokens:    ctxTokens,
			FlowPhase:        model.PhaseStreamingBack,
			ActionKind:       actionKind,
			ActionLabel:      actionLabel,
			ToolCallName:     toolName,
			ActionTarget:     actionTarget,
			ExitAlpha:        1.0,
			IsRetiring:       false,
			IsSubagent:       isSub,
			RequestID:        fmt.Sprintf("local_step_%s_%d", cand.convID, step.StepIndex),
		})
	}
	return result
}

func (s *StudioService) getLocalSessionCandidates(now time.Time) []localSessionCandidate {
	s.localStepMu.Lock()
	if !s.localStepCache.updatedAt.IsZero() && now.Sub(s.localStepCache.updatedAt) < localCandidateCacheTTL {
		out := slices.Clone(s.localStepCache.candidates)
		s.localStepMu.Unlock()
		return out
	}
	s.localStepMu.Unlock()

	nowMs := now.UnixMilli()
	cutoffMs := nowMs - hudMaxLiveStepAgeMs
	byConv := make(map[string]localSessionCandidate, 16)
	seen := make(map[string]bool, 16)
	var order []string

	if s.activityStore != nil && s.activityStore.DB() != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		rows, err := s.activityStore.DB().QueryContext(ctx, `
			SELECT coalesce(session_id, ''), status_code, timestamp, duration_ms,
			       coalesce(model_id, ''), coalesce(routed_account_id, ''), coalesce(routed_account_email, ''),
			       coalesce(host_account_email, ''), coalesce(routing_strategy, ''), is_relayed,
			       coalesce(provider_name, ''), is_official_passthrough, coalesce(client_source, ''),
			       is_subagent, coalesce(tool_call_name, ''),
			       coalesce(input_tokens, 0) + coalesce(cache_read_tokens, 0) + coalesce(cache_write_tokens, 0),
			       coalesce(output_tokens, 0), coalesce(model_identity_json, ''), coalesce(extra_metadata_json, '')
			FROM activity_logs
			WHERE timestamp >= ?
			  AND coalesce(session_id, '') != ''
			  AND lower(coalesce(compression_state, '')) NOT IN (
			      'terminal_classifier',
			      'title_generation',
			      'chapter_title',
			      'agent_monitoring',
			      'web_search',
			      'compression_task'
			  )
			ORDER BY timestamp DESC, rowid DESC
			LIMIT 64
		`, cutoffMs)
		if err == nil {
			for rows.Next() {
				var (
					rawSID, modelID, accID, accEmail, hostEmail string
					strategy, provider, clientSrc, toolName     string
					identJSON, extraJSON                        string
					statusCode                                  int
					ts, durMs, ctxTok, outTok                   int64
					isRelayed, isOfficial, isSub                bool
				)
				if scanErr := rows.Scan(
					&rawSID, &statusCode, &ts, &durMs,
					&modelID, &accID, &accEmail,
					&hostEmail, &strategy, &isRelayed,
					&provider, &isOfficial, &clientSrc,
					&isSub, &toolName,
					&ctxTok, &outTok, &identJSON, &extraJSON,
				); scanErr != nil {
					continue
				}
				cid := strings.TrimSpace(rawSID)
				if strings.Contains(cid, "::") {
					if _, child, found := strings.Cut(cid, "::"); found {
						cid = strings.TrimSpace(child)
						isSub = true
					}
				}
				norm, ok := normalizeHUDConversationID(cid)
				if !ok || norm == "" {
					continue
				}
				// 只看该会话时间最新的一条非辅助网关记录；若最新尝试本身是失败/限流（如 429）或异常中断，
				// 绝不能跨越失败记录去认领更早的成功记录。
				if seen[norm] {
					continue
				}
				seen[norm] = true
				if statusCode < 200 || statusCode >= 400 {
					continue
				}
				reqModel, runModel, upModel, respModel, reason := parseHUDCandidateIdentity(identJSON, extraJSON)
				byConv[norm] = localSessionCandidate{
					convID:           norm,
					clientSource:     clientSrc,
					modelID:          modelID,
					requestedModelID: reqModel,
					runtimeModelID:   runModel,
					upstreamModelID:  upModel,
					responseModelID:  respModel,
					accountID:        accID,
					accountEmail:     accEmail,
					hostAccountEmail: hostEmail,
					routingStrategy:  strategy,
					decisionReason:   reason,
					isRelayed:        isRelayed,
					providerName:     provider,
					isOfficial:       isOfficial,
					isSubagent:       isSub,
					lastTimestamp:    ts,
					lastDurationMs:   durMs,
					lastToolCallName: strings.TrimSpace(toolName),
					contextTokens:    ctxTok,
					tokenCount:       outTok,
				}
				order = append(order, norm)
			}
			rows.Close()
		}
		cancel()
	}

	candidates := make([]localSessionCandidate, 0, len(order))
	for _, id := range order {
		candidates = append(candidates, byConv[id])
	}

	s.localStepMu.Lock()
	s.localStepCache = localStepCandidateCache{
		updatedAt:  now,
		candidates: candidates,
	}
	s.localStepMu.Unlock()
	return candidates
}

func normalizeObservedHostType(hostType model.HostType) model.HostType {
	switch strings.ToLower(strings.TrimSpace(string(hostType))) {
	case string(model.HostTypeApp):
		return model.HostTypeApp
	case string(model.HostTypeIDE):
		return model.HostTypeIDE
	case string(model.HostTypeCLI):
		return model.HostTypeCLI
	case string(model.HostTypeExtension), string(model.HostTypeVSCode):
		return model.HostTypeExtension
	default:
		return ""
	}
}

func (s *StudioService) recordObservedHostStatuses(hosts []model.HostDetailedStatus) {
	if s == nil || len(hosts) == 0 {
		return
	}
	nowMs := time.Now().UnixMilli()
	becameDirect := false

	s.localStepMu.Lock()
	if s.observedHostStates == nil {
		s.observedHostStates = make(map[model.HostType]model.ClientIntegrationState, 4)
	}
	if s.hostRestoredAtMs == nil {
		s.hostRestoredAtMs = make(map[model.HostType]int64, 4)
	}
	for _, item := range hosts {
		norm := normalizeObservedHostType(item.Type)
		if norm == "" {
			continue
		}
		prev, hadPrev := s.observedHostStates[norm]
		s.observedHostStates[norm] = item.IntegrationState
		if hadPrev && prev == model.IntegrationManaged && item.IntegrationState != model.IntegrationManaged {
			s.hostRestoredAtMs[norm] = nowMs
			becameDirect = true
		} else if hadPrev && prev != model.IntegrationManaged && item.IntegrationState == model.IntegrationManaged {
			delete(s.hostRestoredAtMs, norm)
		}
	}
	if becameDirect {
		s.localStepCache.updatedAt = time.Time{}
	}
	s.localStepMu.Unlock()

	if becameDirect && s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil {
		s.proxyServer.GetInFlightRegistry().BroadcastActiveSessions()
	}
}

func (s *StudioService) markHostIntegrationState(hostType model.HostType, state model.ClientIntegrationState) {
	if s == nil {
		return
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" {
		return
	}
	nowMs := time.Now().UnixMilli()

	s.localStepMu.Lock()
	if s.observedHostStates == nil {
		s.observedHostStates = make(map[model.HostType]model.ClientIntegrationState, 4)
	}
	if s.hostRestoredAtMs == nil {
		s.hostRestoredAtMs = make(map[model.HostType]int64, 4)
	}
	s.observedHostStates[norm] = state
	if state != model.IntegrationManaged {
		s.hostRestoredAtMs[norm] = nowMs
	} else {
		delete(s.hostRestoredAtMs, norm)
	}
	s.localStepCache.updatedAt = time.Time{}
	s.localStepMu.Unlock()

	if state != model.IntegrationManaged && s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil {
		s.proxyServer.GetInFlightRegistry().BroadcastActiveSessions()
	}
}

func (s *StudioService) isObservedHostDisconnectedOrDirect(sourceHost string, turnTimestamp int64) bool {
	if s == nil {
		return false
	}
	norm := normalizeObservedHostType(model.HostType(sourceHost))
	if norm == "" {
		return false
	}

	s.localStepMu.Lock()
	defer s.localStepMu.Unlock()
	if restoredAt := s.hostRestoredAtMs[norm]; restoredAt > 0 && turnTimestamp <= restoredAt {
		return true
	}
	if state, known := s.observedHostStates[norm]; known && state != model.IntegrationManaged {
		return true
	}
	return false
}

func (s *StudioService) invalidateLocalStepCandidates() {
	if s == nil {
		return
	}
	s.localStepMu.Lock()
	s.localStepCache.updatedAt = time.Time{}
	s.localStepMu.Unlock()
}

func parseHUDCandidateIdentity(identJSON, extraJSON string) (reqModel, runModel, upModel, respModel, reason string) {
	if identJSON != "" {
		var idDoc struct {
			RequestedModelID string `json:"requested_model_id"`
			RuntimeModelID   string `json:"runtime_model_id"`
			UpstreamModelID  string `json:"upstream_model_id"`
			ResponseModelID  string `json:"response_model_id"`
		}
		if err := json.Unmarshal([]byte(identJSON), &idDoc); err == nil {
			reqModel = strings.TrimSpace(idDoc.RequestedModelID)
			runModel = strings.TrimSpace(idDoc.RuntimeModelID)
			upModel = strings.TrimSpace(idDoc.UpstreamModelID)
			respModel = strings.TrimSpace(idDoc.ResponseModelID)
		}
	}
	if extraJSON != "" {
		var exDoc struct {
			DecisionReason string `json:"decision_reason"`
		}
		if err := json.Unmarshal([]byte(extraJSON), &exDoc); err == nil {
			reason = strings.TrimSpace(exDoc.DecisionReason)
		}
	}
	return reqModel, runModel, upModel, respModel, reason
}

func resolveLocalCandidateHost(clientSource string, srcType model.SessionSourceType) (sourceHost, clientName string) {
	lower := strings.ToLower(strings.TrimSpace(clientSource))
	switch {
	case strings.Contains(lower, "ide"):
		return "ide", "Antigravity IDE"
	case strings.Contains(lower, "vscode") || strings.Contains(lower, "vs code") || strings.Contains(lower, "extension") || strings.Contains(lower, "cockpit"):
		return "vscode", "VS Code"
	case strings.Contains(lower, "cli") || strings.Contains(lower, "agy"):
		return "cli", "Antigravity CLI"
	case strings.Contains(lower, "app"):
		return "app", "Antigravity App"
	}
	switch srcType {
	case model.SessionSourceIDE:
		return "ide", "Antigravity IDE"
	case model.SessionSourceVSCode:
		return "vscode", "VS Code"
	case model.SessionSourceCLI:
		return "cli", "Antigravity CLI"
	default:
		return "app", "Antigravity App"
	}
}
