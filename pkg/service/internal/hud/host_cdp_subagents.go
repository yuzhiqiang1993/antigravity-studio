package hud

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	hudSubagentMaxItems    = 32
	hudSubagentMaxDiskScan = 64
	SubagentPendingStaleMs = 10 * 60 * 1000
)

type hudSubagentWorkState struct {
	item              model.ComposerHUDSubagentItem
	accountID         string
	reasonCode        string
	rawReason         string
	swarmWorking      bool
	summaryRunning    bool
	summaryModMs      int64
	killed            bool
	finishedOnDisk    bool
	hasPendingTurn    bool
	lastPendingTs     int64
	lastErrKind       string
	lastErrCode       int
	lastActivityTs    int64
	activityCount     int
	diskModMs         int64
	spawnStepIndex    int
	inFlightTokens    int64
	hasInFlightActive bool
	inFlightStartedMs int64
	modelStartedMs    int64
	reasoningProfile  *model.ActivityReasoningProfile
	subagentTaskHint  string
}

func (st *hudSubagentWorkState) applyModelEvidence(route model.ComposerHUDRoutingMetrics, profile *model.ActivityReasoningProfile) {
	st.item.RequestedModelID = route.RequestedModelID
	st.item.UpstreamModelID = route.UpstreamModelID
	st.item.ResponseModelID = route.ResponseModelID
	st.item.DisplayModel = route.DisplayModel
	st.reasoningProfile = profile
}

func TruncateSubagentRole(raw string, maxRunes int) string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return ""
	}
	if idx := strings.IndexAny(clean, "\r\n"); idx >= 0 {
		clean = strings.TrimSpace(clean[:idx])
	}
	clean = strings.Join(strings.Fields(clean), " ")
	if maxRunes <= 0 {
		maxRunes = 28
	}
	runes := []rune(clean)
	if len(runes) > maxRunes {
		return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
	}
	return clean
}

func ShortSubagentFallbackName(id, lang string) string {
	clean := strings.TrimSpace(id)
	if len(clean) > 8 {
		clean = clean[:8]
	}
	prefix := model.LocalizedText(lang, "子代理", "Subagent")
	if clean == "" {
		return prefix
	}
	return prefix + " · " + clean
}

type parsedHUDSubagentExtra struct {
	ParentSessionID string
	SubagentTask    string
	TypeName        string
	Role            string
	RoleBucket      string
	PolicyMatch     string
}

func ParseExtraSubagentMeta(extraJSON string) parsedHUDSubagentExtra {
	if strings.TrimSpace(extraJSON) == "" {
		return parsedHUDSubagentExtra{}
	}
	var meta struct {
		ParentSessionID string `json:"parent_session_id"`
		SubagentTask    string `json:"subagent_task"`
		TypeName        string `json:"subagent_type_name"`
		Role            string `json:"subagent_role"`
		RoleBucket      string `json:"subagent_role_bucket"`
		PolicyMatch     string `json:"subagent_policy_match"`
	}
	if json.Unmarshal([]byte(extraJSON), &meta) != nil {
		return parsedHUDSubagentExtra{}
	}
	return parsedHUDSubagentExtra{
		ParentSessionID: strings.TrimSpace(meta.ParentSessionID),
		SubagentTask:    strings.TrimSpace(meta.SubagentTask),
		TypeName:        strings.TrimSpace(meta.TypeName),
		Role:            strings.TrimSpace(meta.Role),
		RoleBucket:      strings.TrimSpace(meta.RoleBucket),
		PolicyMatch:     strings.TrimSpace(meta.PolicyMatch),
	}
}

func parseHUDExtraParentAndTask(extraJSON string) (parentID, taskHint string) {
	extra := ParseExtraSubagentMeta(extraJSON)
	return extra.ParentSessionID, extra.SubagentTask
}

// ResolveParentSessionID 将子代理会话标识（原始 UUID 或 "parent::child" 复合格式）解析为其归属的根父会话 ID，
// 并返回规范化后的子会话 ID；若无法解析或会话 ID 非法，返回空 parentConvID。
func ResolveParentSessionID(s *Deps, rawSessionID, extraJSON string) (parentConvID, cleanChildID string) {
	trimmed := strings.TrimSpace(rawSessionID)
	if trimmed == "" {
		return "", ""
	}

	var directParent string
	if p, c, found := strings.Cut(trimmed, "::"); found {
		directParent = strings.TrimSpace(p)
		cleanChildID = strings.TrimSpace(c)
	} else {
		cleanChildID = trimmed
	}

	if extraParent, _ := parseHUDExtraParentAndTask(extraJSON); extraParent != "" && directParent == "" {
		directParent = extraParent
	}

	resolvedParent := ""
	if s != nil {
		if s.ParentSessionResolver != nil && cleanChildID != "" {
			resolvedParent = strings.TrimSpace(s.ParentSessionResolver(cleanChildID))
		}
		if resolvedParent == "" && s.HasSessionRootsOverride && cleanChildID != "" {
			resolvedParent = resolveHUDParentFromSessionRoots(s, cleanChildID)
		}
		if resolvedParent == "" && directParent != "" && s.ParentSessionResolver != nil {
			if ancestor := strings.TrimSpace(s.ParentSessionResolver(directParent)); ancestor != "" {
				resolvedParent = ancestor
			}
		}
	}
	if resolvedParent == "" {
		resolvedParent = directParent
	}
	if resolvedParent == "" || resolvedParent == cleanChildID {
		return "", cleanChildID
	}

	normParent, ok := NormalizeConversationID(resolvedParent)
	if !ok || normParent == "" || normParent == cleanChildID {
		return "", cleanChildID
	}
	if normChild, childOK := NormalizeConversationID(cleanChildID); childOK && normChild != "" {
		cleanChildID = normChild
	}
	return normParent, cleanChildID
}

func resolveHUDParentFromSessionRoots(s *Deps, childID string) string {
	if s == nil || childID == "" {
		return ""
	}
	return session.FindParentSessionInRoots(SessionRootDirs(s.sessionRoots()), childID)
}

// buildHUDInFlightSubagentDigest 为 NotifyInFlightHUD 生成父会话下在途子代理的稳定变化指纹与累计流式计量，
// 确保子代理启停、切工具或退场能第一时间唤醒父会话 HUD，而流式分块增量受节流保护。
func buildHUDInFlightSubagentDigest(children []*model.ActiveSessionNodeState) (sig string, tokenSum int64, tpsDeciSum int64) {
	if len(children) == 0 {
		return "", 0, 0
	}
	parts := make([]string, 0, len(children))
	for _, sess := range children {
		if sess == nil {
			continue
		}
		tokenSum += sess.TokenCount
		tpsDeciSum += int64(math.Round(sess.TokensPerSecond * 10))
		kind, label, target := model.ResolveSessionActionLabel(sess)
		retireMark := "0"
		if sess.IsRetiring {
			retireMark = "1"
		}
		parts = append(parts, strings.Join([]string{
			sess.SessionID,
			sess.RequestID,
			string(sess.FlowPhase),
			kind,
			label,
			target,
			sess.ModelName, sess.RequestedModelID, sess.RuntimeModelID, sess.UpstreamModelID, sess.ResponseModelID,
			sess.AccountEmail,
			sess.RoutingStrategy,
			sess.QuotaBadgeText,
			retireMark,
		}, "|"))
	}
	sort.Strings(parts)
	return strings.Join(parts, ";"), tokenSum, tpsDeciSum
}

// collectHUDSubagentsSummary 汇聚当前父会话下所有关联子代理（Swarm 成员、磁盘 subagent 描述、活动日志、在途请求与离线 DB），
// collectHUDSubagentsSummary 仅汇总当前会话正在活跃运行中的子代理摘要及各子代理在途 Token 总量。
// 若当前没有任何活跃子代理，返回 (nil, 0)，避免顶栏暴露已结束的历史子代理信息。
// 注意不轻信静态文件里的 SUBAGENT_STATE_ALIVE，而是严格基于网关在途流与 Swarm working 态判定活跃状态。
func collectHUDSubagentsSummary(
	s *Deps,
	ctx context.Context,
	convID string,
	nowMs int64,
	lang string,
	activeSessions []model.ActiveSessionNodeState,
) (*model.ComposerHUDSubagentSummary, int64) {
	if s == nil || convID == "" {
		return nil, 0
	}

	states := make(map[string]*hudSubagentWorkState)
	ensureState := func(rawID string) *hudSubagentWorkState {
		norm, ok := ChildConversationID(rawID, convID)
		if !ok {
			return nil
		}
		st, exists := states[norm]
		if !exists {
			st = &hudSubagentWorkState{
				item: model.ComposerHUDSubagentItem{
					ID:     norm,
					Status: "done",
				},
			}
			states[norm] = st
		}
		return st
	}

	// 1. 磁盘 Swarm 成员、常规 Subagent 描述文件与宿主摘要库只读快照（一次读取同时供血缘合并与后台任务复用）
	summarySnap := loadSummaryStatesForBackgroundTasks(s)
	scanHUDSubagentDiskMetadata(s, convID, nowMs, ensureState)
	mergeHUDSubagentSummaryStates(convID, summarySnap, ensureState, states)

	// 2. 网关 SQLite activity_logs 活跃子代理上下文、最新模型与实时单次消耗
	mergeHUDSubagentActivityLogs(s, ctx, convID, ensureState)

	// 3. 实时网关 InFlightRegistry 叠加（复用 BuildMetrics 单次快照，避免二次触发本地步骤全量采集）
	inFlightTokensSum := mergeHUDSubagentInFlight(s, convID, nowMs, lang, activeSessions, ensureState)

	if len(states) == 0 {
		return nil, 0
	}

	activeList := activeHUDSubagents(s, states, summarySnap, nowMs, lang)
	if len(activeList) == 0 {
		return nil, 0
	}

	return summarizeActiveHUDSubagents(s, activeList, lang), inFlightTokensSum
}

func isHUDSubagentSummaryFresh(s *Deps, st *hudSubagentWorkState, nowMs int64) bool {
	if st == nil || !st.summaryRunning {
		return false
	}
	freshMs := max(session.LatestSessionDBModTimeMillis(SessionRootDirs(s.sessionRoots()), st.item.ID), st.summaryModMs, st.diskModMs, st.lastActivityTs)
	if freshMs <= 0 {
		return false
	}
	return nowMs-freshMs <= MaxLiveStepAgeMs && freshMs <= nowMs+60_000
}

func activeHUDSubagents(
	s *Deps,
	states map[string]*hudSubagentWorkState,
	summarySnap *session.SummaryStatesSnapshot,
	nowMs int64,
	lang string,
) []*hudSubagentWorkState {
	hasLiveRegistry := s.ProxyServer != nil && s.ProxyServer.GetInFlightRegistry() != nil
	activeList := make([]*hudSubagentWorkState, 0, len(states))
	for _, st := range states {
		if !st.hasInFlightActive && !st.swarmWorking && !st.killed && !st.finishedOnDisk {
			if step, _, _, ok := FindValidLocalLiveStep(s, st.item.ID, st.lastActivityTs, st.lastActivityTs, true, nowMs); ok && step != nil {
				actionKind, _, actionLabel, actionTarget := ResolveLocalStepActionForLang(step, lang)
				st.hasInFlightActive = true
				if actionKind == "" {
					actionKind = "tool_call"
				}
				st.item.ActionKind = actionKind
				st.item.ActionLabel = actionLabel
				st.item.ActionTarget = actionTarget
				if step.StartedAtMs > 0 {
					st.inFlightStartedMs = step.StartedAtMs
					st.item.StartedAtMs = step.StartedAtMs
					if nowMs > step.StartedAtMs {
						d := nowMs - step.StartedAtMs
						st.item.DurationMs = &d
					}
				}
			} else if bg, ok := findValidBackgroundTasksSummaryWithSnap(s, st.item.ID, nowMs, summarySnap); ok && bg.Count > 0 {
				st.hasInFlightActive = true
				st.item.ActionKind = "background_task"
				st.item.ActionLabel = model.FormatBackgroundTaskLabelForLang(bg.Count, lang)
				st.item.ActionTarget = bg.ActionTarget
				if bg.EarliestStartedAtMs > 0 {
					st.inFlightStartedMs = bg.EarliestStartedAtMs
					st.item.StartedAtMs = bg.EarliestStartedAtMs
					if nowMs > bg.EarliestStartedAtMs {
						d := nowMs - bg.EarliestStartedAtMs
						st.item.DurationMs = &d
					}
				}
			} else if st.summaryRunning && isHUDSubagentSummaryFresh(s, st, nowMs) {
				st.hasInFlightActive = true
				if st.item.ActionLabel == "" {
					st.item.ActionLabel = model.LocalizedText(lang, "运行中", "Running")
				}
			}
		}
		finalizeHUDSubagentItem(st, nowMs, hasLiveRegistry, lang)
		if st.item.Status != "streaming" {
			continue
		}
		activeList = append(activeList, st)
	}
	return activeList
}

func summarizeActiveHUDSubagents(s *Deps, activeList []*hudSubagentWorkState, lang string) *model.ComposerHUDSubagentSummary {
	// 4. 仅对活跃子代理补充回退本地 conversations/<childID>.db（避免读取大量已结束子代理磁盘库）
	var summaryTokens int64
	var summaryCost float64
	for _, st := range activeList {
		if st.activityCount == 0 && st.item.TotalTokens == 0 {
			if detail, ok := ReadSessionDBHUDDetail(s, st.item.ID); ok {
				if st.modelStartedMs == 0 && st.item.ModelID == "" && strings.TrimSpace(detail.LastModelID) != "" {
					st.item.ModelID = strings.TrimSpace(detail.LastModelID)
				}
				if detail.TotalTokens > 0 {
					st.item.TotalTokens = detail.TotalTokens
				}
				for i := range detail.Rows {
					r := detail.Rows[i]
					st.item.EstimatedCostUsd += EstimateSessionDBRowCost(s.Pricing, r)
				}
				st.lastActivityTs = max(st.lastActivityTs, detail.UpdatedAtMs)
			}
		}
		if st.item.DisplayModel == "" {
			cfg := s.ConfigStore.ReadOnlySnapshot()
			st.item.DisplayModel = store.FirstNonInternalModelCandidate(hudContextModelName(st.item.ModelID, cfg), st.item.ModelID)
			if profile := st.reasoningProfile; st.item.DisplayModel != "" && profile != nil && profile.Level != nil {
				st.item.DisplayModel = model.FormatActivityModelLabel(st.item.DisplayModel, *profile.Level)
			}
		}
		enrichHUDSubagentRoutingAndQuota(s, st, lang)
		summaryTokens += st.item.TotalTokens
		summaryCost += st.item.EstimatedCostUsd
	}

	sort.SliceStable(activeList, func(i, j int) bool {
		ti := max(activeList[i].inFlightStartedMs, activeList[i].lastActivityTs, activeList[i].diskModMs)
		tj := max(activeList[j].inFlightStartedMs, activeList[j].lastActivityTs, activeList[j].diskModMs)
		if ti != tj {
			return ti > tj
		}
		if activeList[i].spawnStepIndex != activeList[j].spawnStepIndex {
			return activeList[i].spawnStepIndex > activeList[j].spawnStepIndex
		}
		if activeList[i].item.Role != activeList[j].item.Role {
			return activeList[i].item.Role < activeList[j].item.Role
		}
		return activeList[i].item.ID < activeList[j].item.ID
	})

	limit := min(len(activeList), hudSubagentMaxItems)
	items := make([]model.ComposerHUDSubagentItem, 0, limit)
	for i := 0; i < limit; i++ {
		items = append(items, activeList[i].item)
	}

	return &model.ComposerHUDSubagentSummary{
		TotalCount:       len(activeList),
		ActiveCount:      len(activeList),
		DoneCount:        0,
		TotalTokens:      summaryTokens,
		EstimatedCostUsd: summaryCost,
		Items:            items,
	}
}

func finalizeHUDSubagentItem(st *hudSubagentWorkState, nowMs int64, hasLiveRegistry bool, lang string) {
	if st == nil {
		return
	}
	if st.item.Role == "" {
		if st.subagentTaskHint != "" {
			st.item.Role = TruncateSubagentRole(st.subagentTaskHint, 28)
		} else if st.item.TypeName != "" {
			st.item.Role = st.item.TypeName
		} else {
			st.item.Role = ShortSubagentFallbackName(st.item.ID, lang)
		}
	}
	if st.item.RoleBucket == "" {
		st.item.RoleBucket = model.ClassifySubagentRoleBucket(st.item.TypeName, st.item.Role)
	}

	if st.hasInFlightActive {
		st.item.Status = "streaming"
		return
	}
	if st.swarmWorking {
		st.item.Status = "streaming"
		st.item.SourceKind = "swarm"
		if st.item.ActionLabel == "" {
			st.item.ActionLabel = model.LocalizedText(lang, "运行中", "Running")
		}
		return
	}
	// 当网关运行且具备实时 InFlightRegistry 时，不将 SQLite 遗留的 status_code=0 孤立记录误判为运行中
	if !hasLiveRegistry && st.hasPendingTurn && st.lastPendingTs > 0 && nowMs-st.lastPendingTs <= SubagentPendingStaleMs {
		st.item.Status = "streaming"
		if st.item.SourceKind == "" {
			st.item.SourceKind = "gateway"
		}
		if st.item.ActionLabel == "" {
			st.item.ActionLabel = model.LocalizedText(lang, "等待响应", "Waiting")
		}
		return
	}
	if st.lastErrKind != "" && !st.killed {
		st.item.Status = "error"
		if st.item.ActionLabel == "" {
			st.item.ActionLabel = FormatSubagentErrorShort(st.lastErrKind, st.lastErrCode, lang)
		}
		return
	}

	st.item.Status = "done"
	if st.killed {
		st.item.ActionLabel = model.LocalizedText(lang, "已终止", "Terminated")
	} else {
		st.item.ActionLabel = model.LocalizedText(lang, "待命 / 已完成", "Standby / Done")
	}
	st.item.ActionKind = ""
	st.item.ActionTarget = ""
	st.item.TokensPerSecond = nil
	st.item.StartedAtMs = 0
}
