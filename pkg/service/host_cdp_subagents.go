package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	hudSubagentMaxItems       = 32
	hudSubagentMaxDiskScan    = 64
	hudSubagentPendingStaleMs = 10 * 60 * 1000
)

type hudSubagentWorkState struct {
	item              model.ComposerHUDSubagentItem
	swarmWorking      bool
	killed            bool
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
	subagentTaskHint  string
}

func escapeHUDLikePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func truncateHUDSubagentRole(raw string, maxRunes int) string {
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

func shortHUDSubagentFallbackName(id, lang string) string {
	clean := strings.TrimSpace(id)
	if len(clean) > 8 {
		clean = clean[:8]
	}
	prefix := hudLocalizedText(lang, "子代理", "Subagent")
	if clean == "" {
		return prefix
	}
	return prefix + " · " + clean
}

func parseHUDExtraParentAndTask(extraJSON string) (parentID, taskHint string) {
	if strings.TrimSpace(extraJSON) == "" {
		return "", ""
	}
	var meta struct {
		ParentSessionID string `json:"parent_session_id"`
		SubagentTask    string `json:"subagent_task"`
	}
	if json.Unmarshal([]byte(extraJSON), &meta) != nil {
		return "", ""
	}
	return strings.TrimSpace(meta.ParentSessionID), strings.TrimSpace(meta.SubagentTask)
}

// resolveHUDParentSessionID 将子代理会话标识（原始 UUID 或 "parent::child" 复合格式）解析为其归属的根父会话 ID，
// 并返回规范化后的子会话 ID；若无法解析或会话 ID 非法，返回空 parentConvID。
func (s *StudioService) resolveHUDParentSessionID(rawSessionID, extraJSON string) (parentConvID, cleanChildID string) {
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
		if s.parentSessionResolver != nil && cleanChildID != "" {
			resolvedParent = strings.TrimSpace(s.parentSessionResolver(cleanChildID))
		}
		if resolvedParent == "" && len(s.sessionRootsOverride) > 0 && cleanChildID != "" {
			resolvedParent = s.resolveHUDParentFromSessionRoots(cleanChildID)
		}
		if resolvedParent == "" && directParent != "" && s.parentSessionResolver != nil {
			if ancestor := strings.TrimSpace(s.parentSessionResolver(directParent)); ancestor != "" {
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

	normParent, ok := normalizeHUDConversationID(resolvedParent)
	if !ok || normParent == "" || normParent == cleanChildID {
		return "", cleanChildID
	}
	if normChild, childOK := normalizeHUDConversationID(cleanChildID); childOK && normChild != "" {
		cleanChildID = normChild
	}
	return normParent, cleanChildID
}

func (s *StudioService) resolveHUDParentFromSessionRoots(childID string) string {
	if s == nil || childID == "" {
		return ""
	}
	for _, root := range s.sessionRoots() {
		if root.rootDir == "" {
			continue
		}
		brainDir := filepath.Join(root.rootDir, "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || entry.Name() == childID {
				continue
			}
			subFile := filepath.Join(brainDir, entry.Name(), ".system_generated", "subagents", childID+".json")
			if fileExists(subFile) {
				return entry.Name()
			}
		}
	}
	return ""
}

// buildHUDInFlightSubagentDigest 为 notifyInFlightHUD 生成父会话下在途子代理的稳定变化指纹与累计流式计量，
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
		modelID := firstNonEmpty(
			sess.RuntimeModelID,
			sess.UpstreamModelID,
			sess.ResponseModelID,
			sess.RequestedModelID,
			sess.ModelName,
		)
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
			modelID,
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
func (s *StudioService) collectHUDSubagentsSummary(
	ctx context.Context,
	convID string,
	nowMs int64,
	lang string,
) (*model.ComposerHUDSubagentSummary, int64) {
	if s == nil || convID == "" {
		return nil, 0
	}

	states := make(map[string]*hudSubagentWorkState)
	ensureState := func(rawID string) *hudSubagentWorkState {
		cid := strings.TrimSpace(rawID)
		if p, c, found := strings.Cut(cid, "::"); found && p == convID {
			cid = strings.TrimSpace(c)
		}
		norm, ok := normalizeHUDConversationID(cid)
		if !ok || norm == "" || norm == convID {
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

	// 1. 磁盘 Swarm 成员与常规 Subagent 描述文件
	s.scanHUDSubagentDiskMetadata(convID, ensureState)

	// 2. 网关 SQLite activity_logs 活跃子代理上下文、最新模型与实时单次消耗
	s.mergeHUDSubagentActivityLogs(ctx, convID, ensureState)

	// 3. 实时网关 InFlightRegistry 叠加（精确捕获当前 LLM 流式阶段与工具调用动作）
	inFlightTokensSum := s.mergeHUDSubagentInFlight(convID, nowMs, lang, ensureState)

	if len(states) == 0 {
		return nil, 0
	}

	hasLiveRegistry := s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil
	activeList := make([]*hudSubagentWorkState, 0, len(states))
	for _, st := range states {
		if !st.hasInFlightActive && !st.swarmWorking && !st.killed {
			if step, _, _, ok := s.findValidLocalLiveStep(st.item.ID, st.lastActivityTs, st.lastActivityTs, true, nowMs); ok && step != nil {
				_, _, actionLabel, actionTarget := resolveLocalStepActionForLang(step, lang)
				st.hasInFlightActive = true
				st.item.ActionKind = "tool_call"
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
			}
		}
		finalizeHUDSubagentItem(st, nowMs, hasLiveRegistry, lang)
		if st.item.Status != "streaming" {
			continue
		}
		activeList = append(activeList, st)
	}
	if len(activeList) == 0 {
		return nil, 0
	}

	// 4. 仅对活跃子代理补充回退本地 conversations/<childID>.db（避免读取大量已结束子代理磁盘库）
	var summaryTokens int64
	var summaryCost float64
	for _, st := range activeList {
		if st.activityCount == 0 && st.item.TotalTokens == 0 {
			if detail, ok := s.readSessionDBHUDDetail(st.item.ID); ok {
				if st.item.ModelID == "" && strings.TrimSpace(detail.LastModelID) != "" {
					st.item.ModelID = strings.TrimSpace(detail.LastModelID)
					st.item.DisplayModel = stripHUDModelPrefix(compactHUDModelLabel("", st.item.ModelID, st.item.ModelID, "", "", st.item.ModelID))
				}
				if detail.TotalTokens > 0 {
					st.item.TotalTokens = detail.TotalTokens
				}
				for i := range detail.Rows {
					r := detail.Rows[i]
					st.item.EstimatedCostUsd += s.estimateHUDActivityCost(
						r.ModelID,
						true,
						"",
						int(r.InputTokens),
						int(r.OutputText),
						int(r.CacheRead),
						int(r.CacheWrite),
						int(r.Reasoning),
					)
				}
				st.lastActivityTs = max(st.lastActivityTs, detail.UpdatedAtMs)
			}
		}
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
	}, inFlightTokensSum
}

func finalizeHUDSubagentItem(st *hudSubagentWorkState, nowMs int64, hasLiveRegistry bool, lang string) {
	if st == nil {
		return
	}
	if st.item.Role == "" {
		if st.subagentTaskHint != "" {
			st.item.Role = truncateHUDSubagentRole(st.subagentTaskHint, 28)
		} else if st.item.TypeName != "" {
			st.item.Role = st.item.TypeName
		} else {
			st.item.Role = shortHUDSubagentFallbackName(st.item.ID, lang)
		}
	}
	st.item.DisplayModel = stripHUDModelPrefix(compactHUDModelLabel("", st.item.ModelID, st.item.ModelID, "", "", st.item.ModelID))

	if st.hasInFlightActive {
		st.item.Status = "streaming"
		return
	}
	if st.swarmWorking {
		st.item.Status = "streaming"
		st.item.SourceKind = "swarm"
		if st.item.ActionLabel == "" {
			st.item.ActionLabel = hudLocalizedText(lang, "运行中", "Running")
		}
		return
	}
	// 当网关运行且具备实时 InFlightRegistry 时，不将 SQLite 遗留的 status_code=0 孤立记录误判为运行中
	if !hasLiveRegistry && st.hasPendingTurn && st.lastPendingTs > 0 && nowMs-st.lastPendingTs <= hudSubagentPendingStaleMs {
		st.item.Status = "streaming"
		if st.item.SourceKind == "" {
			st.item.SourceKind = "gateway"
		}
		if st.item.ActionLabel == "" {
			st.item.ActionLabel = hudLocalizedText(lang, "等待响应", "Waiting")
		}
		return
	}
	if st.lastErrKind != "" && !st.killed {
		st.item.Status = "error"
		if st.item.ActionLabel == "" {
			st.item.ActionLabel = formatHUDSubagentErrorShort(st.lastErrKind, st.lastErrCode, lang)
		}
		return
	}

	st.item.Status = "done"
	if st.killed {
		st.item.ActionLabel = hudLocalizedText(lang, "已终止", "Terminated")
	} else {
		st.item.ActionLabel = hudLocalizedText(lang, "待命 / 已完成", "Standby / Done")
	}
	st.item.ActionKind = ""
	st.item.ActionTarget = ""
	st.item.TokensPerSecond = nil
	st.item.StartedAtMs = 0
}

func (s *StudioService) scanHUDSubagentDiskMetadata(convID string, ensureState func(string) *hudSubagentWorkState) {
	for _, root := range s.sessionRoots() {
		if root.rootDir == "" {
			continue
		}
		sysDir := filepath.Join(root.rootDir, "brain", convID, ".system_generated")

		// 1a. Swarm 成员清单（提供可读花名与实时 wake_mode 活跃状态）
		swarmPath := filepath.Join(sysDir, "swarm", "members.json")
		if raw, err := os.ReadFile(swarmPath); err == nil && len(raw) > 0 {
			var doc struct {
				Members map[string]struct {
					ConversationID string `json:"conversation_id"`
					Role           string `json:"role"`
					DesiredState   string `json:"desired_state"`
					Phase          string `json:"phase"`
					WakeMode       string `json:"wake_mode"`
					Model          string `json:"model"`
					AppliedModel   string `json:"applied_model"`
					Killed         bool   `json:"killed"`
				} `json:"members"`
			}
			if json.Unmarshal(raw, &doc) == nil {
				for memberKey, m := range doc.Members {
					if strings.EqualFold(strings.TrimSpace(m.Role), "coordinator") {
						continue
					}
					st := ensureState(m.ConversationID)
					if st == nil {
						continue
					}
					if name := strings.TrimSpace(memberKey); name != "" {
						st.item.Role = name
					}
					if t := strings.TrimSpace(m.Role); t != "" && st.item.TypeName == "" {
						st.item.TypeName = t
					}
					if modelID := firstNonEmpty(m.AppliedModel, m.Model); modelID != "" && st.item.ModelID == "" {
						st.item.ModelID = modelID
					}
					if st.item.SourceKind == "" {
						st.item.SourceKind = "swarm"
					}
					killed := m.Killed ||
						strings.EqualFold(strings.TrimSpace(m.Phase), "KILLED") ||
						strings.EqualFold(strings.TrimSpace(m.DesiredState), "KILLED")
					stopped := strings.EqualFold(strings.TrimSpace(m.Phase), "STOPPED")
					if killed {
						st.killed = true
						st.swarmWorking = false
					} else if !stopped && strings.EqualFold(strings.TrimSpace(m.WakeMode), "working") {
						st.swarmWorking = true
					}
				}
			}
		}

		// 1b. 常规子代理描述文件 subagents/<childID>.json
		subDir := filepath.Join(sysDir, "subagents")
		entries, err := os.ReadDir(subDir)
		if err != nil {
			continue
		}
		scanned := 0
		for _, entry := range entries {
			if scanned >= hudSubagentMaxDiskScan {
				break
			}
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			scanned++
			fullPath := filepath.Join(subDir, entry.Name())
			raw, readErr := os.ReadFile(fullPath)
			if readErr != nil || len(raw) == 0 {
				continue
			}
			var subDoc struct {
				ConversationID     string `json:"conversationId"`
				State              string `json:"state"`
				SpawnStepIndex     int    `json:"spawnStepIndex"`
				SubagentDescriptor struct {
					TypeName string `json:"typeName"`
					Role     string `json:"role"`
				} `json:"subagentDescriptor"`
			}
			if json.Unmarshal(raw, &subDoc) != nil {
				continue
			}
			cid := firstNonEmpty(subDoc.ConversationID, strings.TrimSuffix(entry.Name(), ".json"))
			st := ensureState(cid)
			if st == nil {
				continue
			}
			if info, statErr := entry.Info(); statErr == nil {
				st.diskModMs = max(st.diskModMs, info.ModTime().UnixMilli())
			}
			st.spawnStepIndex = max(st.spawnStepIndex, subDoc.SpawnStepIndex)
			if t := strings.TrimSpace(subDoc.SubagentDescriptor.TypeName); t != "" && st.item.TypeName == "" {
				st.item.TypeName = t
			}
			// 若已被 Swarm 花名（如 cdp-engine）命名，保留紧凑花名；常规子代理采用 descriptor.role
			if r := strings.TrimSpace(subDoc.SubagentDescriptor.Role); r != "" && st.item.Role == "" {
				st.item.Role = truncateHUDSubagentRole(r, 32)
			}
			if st.item.SourceKind == "" {
				st.item.SourceKind = "disk"
			}
			upperState := strings.ToUpper(strings.TrimSpace(subDoc.State))
			if strings.Contains(upperState, "FAILED") || strings.Contains(upperState, "ERROR") {
				st.lastErrKind = "execution_error"
				st.lastErrCode = 0
			} else if strings.Contains(upperState, "KILLED") {
				st.killed = true
			}
		}
	}
}

func (s *StudioService) mergeHUDSubagentActivityLogs(
	ctx context.Context,
	convID string,
	ensureState func(string) *hudSubagentWorkState,
) {
	if s.activityStore == nil {
		return
	}
	db := s.activityStore.DB()
	if db == nil {
		return
	}

	likePattern := escapeHUDLikePattern(convID) + "::%"
	rows, err := db.QueryContext(ctx, `
		SELECT coalesce(session_id, ''), status_code, timestamp, duration_ms,
		       tokens_per_second, input_tokens, output_tokens, cache_read_tokens,
		       cache_write_tokens, reasoning_tokens, coalesce(model_id, ''),
		       is_official_passthrough, coalesce(model_identity_json, ''),
		       coalesce(error_source, ''), coalesce(error_message, ''), coalesce(extra_metadata_json, '')
		FROM activity_logs
		WHERE (
			(json_valid(extra_metadata_json) AND json_extract(extra_metadata_json, '$.parent_session_id') = ?)
			OR (is_subagent = 1 AND session_id LIKE ? ESCAPE '\')
		)
		AND lower(coalesce(compression_state, '')) NOT IN (
			'terminal_classifier',
			'title_generation',
			'chapter_title',
			'agent_monitoring',
			'web_search',
			'compression_task'
		)
		ORDER BY timestamp ASC, rowid ASC
	`, convID, likePattern)
	if err != nil {
		return
	}
	defer rows.Close()

	for rows.Next() {
		var (
			rawSID, modelID, identityJSON, errSrc, errMsg, extraJSON string
			statusCode                                               int
			ts, durMs                                                int64
			tps                                                      sql.NullFloat64
			inTok, outTok, crTok, cwTok, reasTok                     sql.NullInt64
			isOfficial                                               bool
		)
		if scanErr := rows.Scan(
			&rawSID, &statusCode, &ts, &durMs,
			&tps, &inTok, &outTok, &crTok,
			&cwTok, &reasTok, &modelID,
			&isOfficial, &identityJSON, &errSrc, &errMsg, &extraJSON,
		); scanErr != nil {
			continue
		}
		st := ensureState(rawSID)
		if st == nil {
			continue
		}
		st.activityCount++
		st.lastActivityTs = max(st.lastActivityTs, ts)
		if m := strings.TrimSpace(modelID); m != "" {
			st.item.ModelID = m
		}
		if st.subagentTaskHint == "" {
			if _, hint := parseHUDExtraParentAndTask(extraJSON); hint != "" {
				st.subagentTaskHint = hint
			}
		}
		if st.item.SourceKind == "" || st.item.SourceKind == "disk" {
			st.item.SourceKind = "gateway"
		}

		if statusCode == 0 {
			st.hasPendingTurn = true
			st.lastPendingTs = ts
			st.lastErrKind = ""
			st.lastErrCode = 0
			continue
		}

		st.hasPendingTurn = false
		isOK := statusCode >= 200 && statusCode < 400 && strings.TrimSpace(errSrc) == "" && strings.TrimSpace(errMsg) == ""
		if !isOK {
			st.lastErrKind = host.ClassifyHUDErrorStatus(statusCode, errSrc, errMsg)
			st.lastErrCode = statusCode
			continue
		}

		st.lastErrKind = ""
		st.lastErrCode = 0
		_, inVal := nullInt64Ptr(inTok)
		_, outVal := nullInt64Ptr(outTok)
		_, crVal := nullInt64Ptr(crTok)
		_, cwVal := nullInt64Ptr(cwTok)
		_, reasVal := nullInt64Ptr(reasTok)

		st.item.TotalTokens += int64(inVal) + int64(outVal) + int64(crVal) + int64(cwVal)
		st.item.EstimatedCostUsd += s.estimateHUDActivityCostWithIdentity(modelID, isOfficial, identityJSON, extraJSON, inVal, outVal, crVal, cwVal, reasVal)
		if durMs > 0 {
			d := durMs
			st.item.DurationMs = &d
		}
		if tps.Valid && tps.Float64 > 0 {
			v := math.Round(tps.Float64*10) / 10
			st.item.TokensPerSecond = &v
		}
	}
}

func (s *StudioService) mergeHUDSubagentInFlight(
	convID string,
	nowMs int64,
	lang string,
	ensureState func(string) *hudSubagentWorkState,
) int64 {
	if s.proxyServer == nil {
		return 0
	}
	reg := s.proxyServer.GetInFlightRegistry()
	if reg == nil {
		return 0
	}
	sessions := reg.GetActiveSessions()
	var totalInFlightTokens int64
	for i := range sessions {
		sess := &sessions[i]
		if !sess.IsSubagent && !strings.Contains(sess.SessionID, "::") {
			continue
		}
		if model.IsAuxiliaryActionKind(sess.ActionKind) {
			continue
		}
		if sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted {
			continue
		}
		parentID, childID := s.resolveHUDParentSessionID(sess.SessionID, "")
		if parentID != convID || childID == "" {
			continue
		}
		st := ensureState(childID)
		if st == nil {
			continue
		}

		modelID := firstNonEmpty(
			sess.RuntimeModelID,
			sess.UpstreamModelID,
			sess.ResponseModelID,
			sess.RequestedModelID,
			sess.ModelName,
		)
		if modelID != "" {
			st.item.ModelID = modelID
		}
		st.item.SourceKind = "gateway"
		st.killed = false

		if !sess.IsRetiring {
			st.hasInFlightActive = true
			kind, label, target := model.ResolveSessionActionLabelForLang(sess, lang)
			st.item.ActionKind = kind
			st.item.ActionLabel = label
			st.item.ActionTarget = target
			if sess.TokensPerSecond > 0 {
				tps := math.Round(sess.TokensPerSecond*10) / 10
				st.item.TokensPerSecond = &tps
			}
			var startedMs int64
			if sess.RequestID != "" {
				if start, _, ok := reg.GetSessionTimingMillis(sess.RequestID); ok && start > 0 {
					startedMs = start
				}
			}
			if startedMs == 0 && sess.ElapsedSeconds > 0 {
				startedMs = nowMs - int64(sess.ElapsedSeconds)*1000
			}
			if startedMs > 0 {
				st.inFlightStartedMs = startedMs
				st.item.StartedAtMs = startedMs
				if nowMs > startedMs {
					d := nowMs - startedMs
					st.item.DurationMs = &d
				}
			}
			if sess.TokenCount > 0 {
				st.inFlightTokens += sess.TokenCount
				st.item.TotalTokens += sess.TokenCount
				totalInFlightTokens += sess.TokenCount
			}
		} else {
			if sess.TokensPerSecond > 0 {
				tps := math.Round(sess.TokensPerSecond*10) / 10
				st.item.TokensPerSecond = &tps
			}
			if sess.RequestID != "" {
				if start, end, ok := reg.GetSessionTimingMillis(sess.RequestID); ok && start > 0 && end >= start {
					d := end - start
					st.item.DurationMs = &d
				}
			}
		}
	}
	return totalInFlightTokens
}

func formatHUDSubagentErrorShort(classified string, statusCode int, lang string) string {
	switch classified {
	case "rate_limited":
		return hudLocalizedText(lang, "限流 (429)", "Rate Limited (429)")
	case "quota_exhausted":
		return hudLocalizedText(lang, "配额耗尽", "Quota Exhausted")
	case "context_overflow":
		return hudLocalizedText(lang, "上下文超限", "Context Limit")
	case "auth_error":
		return hudLocalizedText(lang, "鉴权失败", "Auth Failed")
	case "service_unavailable":
		return hudLocalizedText(lang, "上游繁忙", "Upstream Busy")
	case "network_error":
		return hudLocalizedText(lang, "网络中断", "Network Error")
	case "canceled":
		return hudLocalizedText(lang, "已取消", "Canceled")
	default:
		if statusCode >= 400 {
			return hudLocalizedText(lang, "请求异常", "Request Error")
		}
		return hudLocalizedText(lang, "运行异常", "Run Error")
	}
}
