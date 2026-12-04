package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	// hudMaxLiveStepAgeMs 本地工具步骤最长有效活跃窗口（15 分钟），防止宿主异常强退遗留的未闭环步骤长期挂起。
	hudMaxLiveStepAgeMs = 15 * 60 * 1000
	// localCandidateCacheTTL 候选活跃会话元数据缓存有效期。
	localCandidateCacheTTL = 800 * time.Millisecond
)

type localSessionCandidate struct {
	convID             string
	clientSource       string
	modelID            string
	requestedModelID   string
	runtimeModelID     string
	upstreamModelID    string
	responseModelID    string
	accountID          string
	accountEmail       string
	hostAccountEmail   string
	routingStrategy    string
	decisionReasonCode model.SelectionReasonCode
	decisionReason     string
	isRelayed          bool
	providerName       string
	isOfficial         bool
	isSubagent         bool
	lastTimestamp      int64
	lastDurationMs     int64
	lastToolCallName   string
	contextTokens      int64
}

type localStepCandidateCache struct {
	updatedAt        time.Time
	activityVersion  uint64
	hasSnapshot      bool
	candidates       []localSessionCandidate
	extraActivityVer uint64
	extraSummaryKey  string
	extraCandidates  []localSessionCandidate
}

func readSessionDBLiveStep(s *StudioService, convID string) (*session.SessionDBLiveStep, model.SessionSourceType, string, bool) {
	if s == nil || convID == "" {
		return nil, "", "", false
	}
	var (
		bestStep *session.SessionDBLiveStep
		bestSrc  model.SessionSourceType
		bestPath string
	)
	for _, root := range sessionRoots(s) {
		if root.rootDir == "" {
			continue
		}
		dbPath := session.ConversationDBPath(root.rootDir, convID)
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

func findValidLocalLiveStep(
	s *StudioService,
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
		return "local_tool", tn, model.LocalizedText(lang, "等待确认", "Wait Confirm"), step.Target
	}
	if step.StepType == 23 {
		return "compression_task", "", model.LocalizedText(lang, "上下文压缩", "Context Compression"), ""
	}
	if step.StepType == 15 {
		return "thinking", "", model.LocalizedText(lang, "模型思考", "Thinking"), ""
	}
	if tn := strings.TrimSpace(step.ToolName); tn != "" {
		return "local_tool", tn, model.ResolveToolActionLabelForLang(tn, lang), step.Target
	}
	return "local_tool", "run_command", model.LocalizedText(lang, "执行命令", "Run Command"), step.Target
}

func applyLocalStepHUDMetrics(
	s *StudioService,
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
		actionLabel = model.LocalizedText(lang, "执行命令", "Run Command")
	}
	if actionTarget == "" {
		actionTarget = sess.ActionTarget
	}

	startedAtMs := nowMs - int64(sess.ElapsedSeconds)*1000
	if strings.TrimSpace(sess.ActionKind) == "background_task" {
		if bg, ok := findValidBackgroundTasksSummary(s, convID, nowMs); ok && bg.EarliestStartedAtMs > 0 {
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
	if perf.ModelID == "" && sess.ModelName != "" {
		perf.ModelID = sess.ModelName
	}
	out.Performance = &perf
	return &out
}

func collectLocalRunningTopologySessions(
	s *StudioService,
	now time.Time,
	inFlight []model.ActiveSessionNodeState,
) []model.ActiveSessionNodeState {
	if s == nil {
		return nil
	}
	nowMs := now.UnixMilli()

	activeInFlightBySession := activeTopologySessionIDs(inFlight)
	summaryStates, hasNotIdleCap := loadSummaryStatesForBackgroundTasks(s)

	candidates := mergeNotFullyIdleCandidates(s, getLocalSessionCandidates(s, now), summaryStates)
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
		if node, ok := matchLocalLiveStepNode(s, cand, lastTurnEndMs, nowMs); ok {
			result = append(result, node)
			continue
		}
		if node, ok := matchLocalBackgroundTaskNode(s, cand, lastTurnEndMs, nowMs, summaryStates, hasNotIdleCap); ok {
			result = append(result, node)
		}
	}
	return result
}

func matchLocalLiveStepNode(
	s *StudioService,
	cand *localSessionCandidate,
	lastTurnEndMs, nowMs int64,
) (model.ActiveSessionNodeState, bool) {
	step, srcType, dbPath, ok := findValidLocalLiveStep(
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
	sourceHost, clientName := resolveLocalCandidateHost(cand.clientSource, srcType)
	if s.hud.isObservedHostDisconnectedOrDirect(sourceHost, cand.lastTimestamp) {
		return model.ActiveSessionNodeState{}, false
	}
	return buildLocalRunningTopologyNode(s, cand, step, sourceHost, clientName, dbPath, nowMs), true
}

func matchLocalBackgroundTaskNode(
	s *StudioService,
	cand *localSessionCandidate,
	lastTurnEndMs, nowMs int64,
	summaryStates map[string]session.SummaryDBConversationState,
	hasNotIdleCap bool,
) (model.ActiveSessionNodeState, bool) {
	bgTasks, srcType, dbPath, ok := findValidBackgroundTasks(s, cand.convID, nowMs, summaryStates, hasNotIdleCap)
	if !ok || len(bgTasks) == 0 {
		return model.ActiveSessionNodeState{}, false
	}
	bgTasks = filterGatewayBackgroundTasks(bgTasks, lastTurnEndMs)
	if len(bgTasks) == 0 {
		return model.ActiveSessionNodeState{}, false
	}
	sourceHost, clientName := resolveLocalCandidateHost(cand.clientSource, srcType)
	if s.hud.isObservedHostDisconnectedOrDirect(sourceHost, cand.lastTimestamp) {
		return model.ActiveSessionNodeState{}, false
	}
	summary := summarizeBackgroundTasks(bgTasks, srcType, dbPath)
	return buildLocalBackgroundTopologyNode(s, cand, summary, sourceHost, clientName, nowMs), true
}

func resolveLocalCandidateNodeMeta(
	s *StudioService,
	cand *localSessionCandidate,
	dbPath string,
) (modelID string, ctxTokens int64, isSub bool, quotaBadge string) {
	modelID = model.FirstNonEmptyTrimmed(cand.runtimeModelID, cand.upstreamModelID, cand.responseModelID, cand.requestedModelID, cand.modelID)
	ctxTokens = cand.contextTokens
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

	isSub = cand.isSubagent
	if !isSub {
		if parentID, _ := resolveHUDParentSessionID(s, cand.convID, ""); parentID != "" && parentID != cand.convID {
			isSub = true
		}
	}
	quotaBadge = resolveHUDQuotaBadge(s.proxyServer, cand.accountID, cand.accountEmail, cand.isOfficial, modelID)
	return modelID, ctxTokens, isSub, quotaBadge
}

func buildLocalRunningTopologyNode(
	s *StudioService,
	cand *localSessionCandidate,
	step *session.SessionDBLiveStep,
	sourceHost, clientName, dbPath string,
	nowMs int64,
) model.ActiveSessionNodeState {
	actionKind, toolName, actionLabel, actionTarget := resolveLocalStepAction(step)
	modelID, ctxTokens, isSub, quotaBadge := resolveLocalCandidateNodeMeta(s, cand, dbPath)
	return localTopologyNode(cand, sourceHost, clientName, modelID, quotaBadge, ctxTokens, isSub, localTopologyAction{
		kind:       actionKind,
		label:      actionLabel,
		tool:       toolName,
		target:     actionTarget,
		elapsedSec: int(max(0, nowMs-step.StartedAtMs) / 1000),
		requestID:  fmt.Sprintf("local_step_%s_%d", cand.convID, step.StepIndex),
	})
}

type localTopologyAction struct {
	kind, label, tool, target, requestID string
	backgroundCount                      int
	elapsedSec                           int
}

func localTopologyNode(
	cand *localSessionCandidate,
	sourceHost, clientName, modelID, quotaBadge string,
	ctxTokens int64,
	isSub bool,
	action localTopologyAction,
) model.ActiveSessionNodeState {
	return model.ActiveSessionNodeState{
		SessionAttribution: model.SessionAttribution{
			RequestedModelID:   model.FirstNonEmptyTrimmed(cand.requestedModelID, modelID),
			RuntimeModelID:     model.FirstNonEmptyTrimmed(cand.runtimeModelID, modelID),
			UpstreamModelID:    model.FirstNonEmptyTrimmed(cand.upstreamModelID, modelID),
			ResponseModelID:    cand.responseModelID,
			RoutingStrategy:    cand.routingStrategy,
			DecisionReasonCode: cand.decisionReasonCode,
			DecisionReason:     cand.decisionReason,
			HostAccountEmail:   cand.hostAccountEmail,
			ProviderName:       cand.providerName,
			IsRelayed:          cand.isRelayed,
			StatusCode:         200,
		},
		SessionID:           cand.convID,
		SourceHost:          sourceHost,
		ClientSourceName:    clientName,
		AccountEmail:        cand.accountEmail,
		AccountID:           cand.accountID,
		IsOfficial:          cand.isOfficial,
		ModelName:           modelID,
		QuotaBadgeText:      quotaBadge,
		ElapsedSeconds:      action.elapsedSec,
		TokenCount:          0,
		ContextTokens:       ctxTokens,
		FlowPhase:           model.PhaseStreamingBack,
		ActionKind:          action.kind,
		ActionLabel:         action.label,
		ToolCallName:        action.tool,
		ActionTarget:        action.target,
		BackgroundTaskCount: action.backgroundCount,
		ExitAlpha:           1.0,
		IsRetiring:          false,
		IsSubagent:          isSub,
		RequestID:           action.requestID,
	}
}

func activeTopologySessionIDs(inFlight []model.ActiveSessionNodeState) map[string]bool {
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
	return activeInFlightBySession
}

func getLocalSessionCandidates(s *StudioService, now time.Time) []localSessionCandidate {
	nowMs := now.UnixMilli()
	cutoffMs := nowMs - hudMaxLiveStepAgeMs
	var currentVer uint64
	if s.activityStore != nil {
		currentVer = s.activityStore.Version()
	}

	s.hud.localStepMu.Lock()
	c := &s.hud.localStepCache
	if c.hasSnapshot && (c.activityVersion == currentVer || (!c.updatedAt.IsZero() && now.Sub(c.updatedAt) < localCandidateCacheTTL)) {
		out := make([]localSessionCandidate, 0, len(c.candidates))
		for i := range c.candidates {
			if c.candidates[i].lastTimestamp >= cutoffMs {
				out = append(out, c.candidates[i])
			}
		}
		s.hud.localStepMu.Unlock()
		return out
	}
	s.hud.localStepMu.Unlock()

	byConv := make(map[string]localSessionCandidate, 16)
	seen := make(map[string]bool, 16)
	var order []string

	if s.activityStore != nil {
		ctx, cancel := context.WithTimeout(s.operationContext(), 200*time.Millisecond)
		rows, err := s.activityStore.ListRecentLocalStepCandidates(ctx, cutoffMs, 64)
		cancel()
		if err == nil {
			for _, row := range rows {
				norm, isValidRow, cand := parseLocalStepCandidateRow(row)
				if norm == "" {
					continue
				}
				// 只看该会话时间最新的一条非辅助网关记录；若最新尝试本身是失败/限流（如 429）或异常中断，
				// 绝不能跨越失败记录去认领更早的成功记录。
				if seen[norm] {
					continue
				}
				seen[norm] = true
				if !isValidRow {
					continue
				}
				byConv[norm] = cand
				order = append(order, norm)
			}
		}
	}

	candidates := make([]localSessionCandidate, 0, len(order))
	for _, id := range order {
		candidates = append(candidates, byConv[id])
	}

	s.hud.localStepMu.Lock()
	s.hud.localStepCache.updatedAt = now
	s.hud.localStepCache.activityVersion = currentVer
	s.hud.localStepCache.hasSnapshot = true
	s.hud.localStepCache.candidates = candidates
	s.hud.localStepMu.Unlock()
	return candidates
}

func localCandidateFromActivityRow(row store.LocalStepActivityRow) (string, localSessionCandidate, bool) {
	norm, ok, cand := parseLocalStepCandidateRow(row)
	return norm, cand, ok
}

func parseLocalStepCandidateRow(row store.LocalStepActivityRow) (string, bool, localSessionCandidate) {
	cid := strings.TrimSpace(row.SessionID)
	isSub := row.IsSubagent
	if strings.Contains(cid, "::") {
		if _, child, found := strings.Cut(cid, "::"); found {
			cid = strings.TrimSpace(child)
			isSub = true
		}
	}
	norm, ok := normalizeHUDConversationID(cid)
	if !ok || norm == "" {
		return "", false, localSessionCandidate{}
	}
	if row.StatusCode < 200 || row.StatusCode >= 400 {
		return norm, false, localSessionCandidate{}
	}
	reqModel, runModel, upModel, respModel, reasonCode, reason := parseHUDCandidateIdentity(row.ModelIdentityJSON, row.ExtraMetadataJSON)
	return norm, true, localSessionCandidate{
		convID:             norm,
		clientSource:       row.ClientSource,
		modelID:            row.ModelID,
		requestedModelID:   reqModel,
		runtimeModelID:     runModel,
		upstreamModelID:    upModel,
		responseModelID:    respModel,
		accountID:          row.RoutedAccountID,
		accountEmail:       row.RoutedAccountEmail,
		hostAccountEmail:   row.HostAccountEmail,
		routingStrategy:    row.RoutingStrategy,
		decisionReasonCode: reasonCode,
		decisionReason:     reason,
		isRelayed:          row.IsRelayed,
		providerName:       row.ProviderName,
		isOfficial:         row.IsOfficialPassthrough,
		isSubagent:         isSub,
		lastTimestamp:      row.Timestamp,
		lastDurationMs:     row.DurationMs,
		lastToolCallName:   strings.TrimSpace(row.ToolCallName),
		contextTokens:      row.ContextTokens,
	}
}
