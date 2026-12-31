package hud

import (
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

func readSessionDBLiveStep(s *Deps, convID string) (*session.SessionDBLiveStep, model.SessionSourceType, string, bool) {
	if s == nil || convID == "" {
		return nil, "", "", false
	}
	var (
		bestStep *session.SessionDBLiveStep
		bestSrc  model.SessionSourceType
		bestPath string
	)
	for _, root := range s.sessionRoots() {
		if root.RootDir == "" {
			continue
		}
		dbPath := session.ConversationDBPath(root.RootDir, convID)
		step, ok := s.Sessions.ReadSessionDBLiveStep(dbPath)
		if !ok || step == nil {
			continue
		}
		if bestStep == nil || step.StartedAtMs > bestStep.StartedAtMs || (step.StartedAtMs == bestStep.StartedAtMs && step.StepIndex > bestStep.StepIndex) {
			bestStep = step
			bestSrc = root.SourceType
			bestPath = dbPath
		}
	}
	if bestStep == nil {
		return nil, "", "", false
	}
	return bestStep, bestSrc, bestPath, true
}

func FindValidLocalLiveStep(
	s *Deps,
	convID string,
	lastTurnTs int64,
	lastTurnEndMs int64,
	lastTurnHadToolCall bool,
	nowMs int64,
) (*session.SessionDBLiveStep, model.SessionSourceType, string, bool) {
	step, srcType, dbPath, ok := readSessionDBLiveStep(s, convID)
	if !ok || step == nil {
		return nil, "", "", false
	}
	if step.StartedAtMs <= 0 || nowMs-step.StartedAtMs > MaxLiveStepAgeMs || step.StartedAtMs > nowMs+10000 {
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
	return ResolveLocalStepActionForLang(step, model.LanguageChinese)
}

func ResolveLocalStepActionForLang(step *session.SessionDBLiveStep, lang string) (actionKind, toolName, actionLabel, actionTarget string) {
	if step == nil {
		return "", "", "", ""
	}
	if step.Status == 4 {
		tn := model.FirstNonEmptyTrimmed(step.ToolName, "ask_question")
		return "wait_confirm", tn, model.ResolveToolActionLabelForLang("ask_question", lang), step.Target
	}
	if step.StepType == 23 {
		kind, label, _ := model.ResolveActionLabelForLang("", "compression_task", "", "", lang)
		return kind, "", label, ""
	}
	if step.StepType == 15 {
		kind, label, _ := model.ResolveActionLabelForLang(model.PhaseThinking, "", "", "", lang)
		return kind, "", label, ""
	}
	tn := model.FirstNonEmptyTrimmed(step.ToolName, "run_command")
	return "local_tool", tn, model.ResolveToolActionLabelForLang(tn, lang), step.Target
}

func applyLocalStepHUDMetrics(
	s *Deps,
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
		actionLabel = model.ResolveToolActionLabelForLang("run_command", lang)
	}
	if actionTarget == "" {
		actionTarget = sess.ActionTarget
	}

	startedAtMs := nowMs - int64(sess.ElapsedSeconds)*1000
	if strings.TrimSpace(sess.ActionKind) == "background_task" {
		if bg, ok := FindValidBackgroundTasksSummary(s, convID, nowMs); ok && bg.EarliestStartedAtMs > 0 {
			startedAtMs = bg.EarliestStartedAtMs
		}
	} else if step, _, _, ok := readSessionDBLiveStep(s, convID); ok && step != nil && step.StartedAtMs > 0 {
		startedAtMs = step.StartedAtMs
	}
	if startedAtMs <= 0 || startedAtMs > nowMs {
		startedAtMs = nowMs
	}
	elapsedMs := max(0, nowMs-startedAtMs)

	out := *base
	if out.SourceKind == "" || out.SourceKind == "empty" {
		if strings.TrimSpace(sess.RequestID) != "" {
			out.SourceKind = "gateway"
		} else {
			out.SourceKind = "session_db"
		}
	}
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
		perf.SourceKind = out.SourceKind
	}
	perf.SourceLabel = actionLabel
	perf.Status = "streaming"
	if actionKind == "" {
		actionKind = "tool_call"
	}
	perf.ActionKind = actionKind
	perf.ActionLabel = actionLabel
	perf.ActionStartedAtMs = startedAtMs
	perf.ActionTarget = actionTarget
	if actionKind == "background_task" {
		perf.BackgroundTaskCount = max(1, sess.BackgroundTaskCount)
	} else {
		perf.BackgroundTaskCount = 0
	}
	perf.ErrorHint = ""
	perf.StartedAtMs = startedAtMs
	perf.DurationMs = &elapsedMs
	perf.DurationFallbackUsed = false
	perf.Timestamp = nowMs
	if perf.ModelID == "" {
		perf.ModelID = model.FirstNonEmptyTrimmed(sess.RuntimeModelID, sess.RequestedModelID)
	}
	out.Performance = &perf
	return &out
}

func CollectLocalRunningTopologySessions(
	s *Deps,
	now time.Time,
	inFlight []model.ActiveSessionNodeState,
) []model.ActiveSessionNodeState {
	if s == nil {
		return nil
	}
	nowMs := now.UnixMilli()

	activeInFlightBySession := activeTopologySessionIDs(inFlight)
	summarySnap := loadSummaryStatesForBackgroundTasks(s)

	candidates := mergeNotFullyIdleCandidates(s, getLocalSessionCandidates(s, now), summarySnap)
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
		if node, ok := matchLocalLiveStepNode(s, cand, lastTurnEndMs, nowMs, summarySnap); ok {
			result = append(result, node)
			continue
		}
		if node, ok := matchLocalBackgroundTaskNode(s, cand, lastTurnEndMs, nowMs, summarySnap); ok {
			result = append(result, node)
		}
	}
	return result
}

func matchLocalLiveStepNode(
	s *Deps,
	cand *localSessionCandidate,
	lastTurnEndMs, nowMs int64,
	summarySnap *session.SummaryStatesSnapshot,
) (model.ActiveSessionNodeState, bool) {
	if sumRow, ok := summarySnap.Lookup(cand.convID); ok && sumRow.Killed {
		return model.ActiveSessionNodeState{}, false
	}
	step, srcType, dbPath, ok := FindValidLocalLiveStep(
		s,
		cand.convID,
		cand.lastTimestamp,
		lastTurnEndMs,
		cand.lastToolCallName != "",
		nowMs,
	)
	if !ok || step == nil {
		return model.ActiveSessionNodeState{}, false
	}
	// Studio 本体 UI 仅展示经过网关代理的会话：
	// - step_type 14/15/23（用户输入/模型思考/上下文压缩）必然对应新发起的模型请求，未进入 InFlightRegistry 即表明未走代理；
	// - 若本地步骤所属轮次边界在上一条网关记录完成之后才发起，说明期间产生了绕过网关的新模型轮次；
	// - 若对应宿主在运行期已明确处于断开/直连状态，不延续旧网关流水在 Studio UI 上呈现活跃态。
	if step.StepType == 14 || step.StepType == 15 || step.StepType == 23 {
		return model.ActiveSessionNodeState{}, false
	}
	if step.TurnStartedAtMs > 0 && ((lastTurnEndMs > 0 && step.TurnStartedAtMs > lastTurnEndMs+1500) || (cand.lastTimestamp > 0 && step.TurnStartedAtMs > cand.lastTimestamp+3000)) {
		return model.ActiveSessionNodeState{}, false
	}
	sourceHost, clientName := ResolveLocalCandidateHost(cand.clientSource, srcType)
	if s.HUD.isObservedHostDisconnectedOrDirect(sourceHost, cand.lastTimestamp) {
		return model.ActiveSessionNodeState{}, false
	}
	return buildLocalRunningTopologyNode(s, cand, step, sourceHost, clientName, dbPath, nowMs), true
}

func matchLocalBackgroundTaskNode(
	s *Deps,
	cand *localSessionCandidate,
	lastTurnEndMs, nowMs int64,
	summarySnap *session.SummaryStatesSnapshot,
) (model.ActiveSessionNodeState, bool) {
	bgTasks, srcType, dbPath, ok := findValidBackgroundTasks(s, cand.convID, nowMs, summarySnap)
	if !ok || len(bgTasks) == 0 {
		return model.ActiveSessionNodeState{}, false
	}
	bgTasks = filterGatewayBackgroundTasks(bgTasks, lastTurnEndMs)
	if len(bgTasks) == 0 {
		return model.ActiveSessionNodeState{}, false
	}
	sourceHost, clientName := ResolveLocalCandidateHost(cand.clientSource, srcType)
	if s.HUD.isObservedHostDisconnectedOrDirect(sourceHost, cand.lastTimestamp) {
		return model.ActiveSessionNodeState{}, false
	}
	summary := summarizeBackgroundTasks(bgTasks, srcType, dbPath)
	return buildLocalBackgroundTopologyNode(s, cand, summary, sourceHost, clientName, nowMs), true
}

func buildLocalRunningTopologyNode(
	s *Deps,
	cand *localSessionCandidate,
	step *session.SessionDBLiveStep,
	sourceHost, clientName, dbPath string,
	nowMs int64,
) model.ActiveSessionNodeState {
	node := localTopologyNode(s, cand, sourceHost, clientName, dbPath)
	node.ActionKind, node.ToolCallName, node.ActionLabel, node.ActionTarget = resolveLocalStepAction(step)
	node.ElapsedSeconds = int(max(0, nowMs-step.StartedAtMs) / 1000)
	node.RequestID = fmt.Sprintf("local_step_%s_%d", cand.convID, step.StepIndex)
	return node
}

func localTopologyNode(s *Deps, cand *localSessionCandidate, sourceHost, clientName, dbPath string) model.ActiveSessionNodeState {
	id := &cand.identity
	modelID := model.FirstNonEmptyTrimmed(id.RuntimeModelID, cand.modelID, id.CatalogModelID, id.RequestedModelID)
	// BYOK 的宿主库只记录服务商返回的型号，不能拿它补请求编号。
	needModel := cand.isOfficial && modelID == "" && id.UpstreamModelID == "" && id.ResponseModelID == ""
	ctxTokens := cand.contextTokens
	if (needModel || ctxTokens <= 0) && dbPath != "" && s != nil && s.Sessions != nil {
		// 宿主库可能还停留在上一轮。缺少用量时，只补用量，保留本轮的模型。
		lastContext, lastModel := s.Sessions.ReadSessionDBLatestUsage(dbPath, ctxTokens <= 0, needModel)
		if needModel {
			modelID = strings.TrimSpace(lastModel)
		}
		if ctxTokens <= 0 && lastContext > 0 {
			ctxTokens = lastContext
		}
	}

	isSub := cand.isSubagent
	if !isSub {
		parentID, _ := ResolveParentSessionID(s, cand.convID, "")
		isSub = parentID != "" && parentID != cand.convID
	}
	modelName := modelID
	var quotaBadge string
	if s != nil {
		var officialID string
		if cand.isOfficial {
			officialID = officialHUDModelID(s.Identities, id.UpstreamModelID, modelID, cand.modelID, id.RequestedModelID, id.ResponseModelID)
			modelName = model.FirstNonEmptyTrimmed(officialID, modelID)
		} else {
			modelName = id.calledModelName(s, cand.modelID, false)
			if modelName == "" {
				modelName = s.Identities.FirstNonInternalModelCandidate(id.UpstreamModelID)
			}
		}
		quotaBadge = resolveHUDQuotaBadge(s.ProxyServer, cand.accountID, cand.accountEmail, cand.isOfficial, officialID)
	}
	return model.ActiveSessionNodeState{
		SessionAttribution: model.SessionAttribution{
			RequestedModelID:   model.FirstNonEmptyTrimmed(id.RequestedModelID, modelID),
			RuntimeModelID:     modelID,
			UpstreamModelID:    id.UpstreamModelID,
			ResponseModelID:    id.ResponseModelID,
			RoutingStrategy:    cand.routingStrategy,
			DecisionReasonCode: cand.decisionReasonCode,
			DecisionReason:     cand.decisionReason,
			HostAccountEmail:   cand.hostAccountEmail,
			ProviderName:       cand.providerName,
			IsRelayed:          cand.isRelayed,
			StatusCode:         200,
		},
		SessionID:        cand.convID,
		SourceHost:       sourceHost,
		ClientSourceName: clientName,
		AccountEmail:     cand.accountEmail,
		AccountID:        cand.accountID,
		IsOfficial:       cand.isOfficial,
		ModelName:        modelName,
		QuotaBadgeText:   quotaBadge,
		ContextTokens:    ctxTokens,
		FlowPhase:        model.PhaseStreamingBack,
		ExitAlpha:        1.0,
		IsSubagent:       isSub,
	}
}

func activeTopologySessionIDs(inFlight []model.ActiveSessionNodeState) map[string]bool {
	activeInFlightBySession := make(map[string]bool, len(inFlight))
	for i := range inFlight {
		sess := &inFlight[i]
		if sess.IsRetiring || sess.ActionKind == "terminal_classifier" {
			continue
		}
		if norm, ok := model.NormalizeConversationID(sess.SessionID); ok && norm != "" {
			activeInFlightBySession[norm] = true
		}
		if _, child, found := strings.Cut(sess.SessionID, "::"); found {
			if norm, ok := model.NormalizeConversationID(child); ok && norm != "" {
				activeInFlightBySession[norm] = true
			}
		}
	}
	return activeInFlightBySession
}
