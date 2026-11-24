package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

func computeHUDSubagentDiskStamp(roots []sessionRoot, convID string) string {
	var b strings.Builder
	for _, root := range roots {
		if root.rootDir == "" {
			continue
		}
		sysDir := filepath.Join(root.rootDir, "brain", convID, ".system_generated")
		b.WriteString(root.rootDir)
		if info, err := os.Stat(filepath.Join(sysDir, "swarm", "members.json")); err == nil {
			fmt.Fprintf(&b, "|m:%d:%d", info.ModTime().UnixNano(), info.Size())
		}
		subDir := filepath.Join(sysDir, "subagents")
		if entries, err := os.ReadDir(subDir); err == nil {
			fmt.Fprintf(&b, "|s:%d", len(entries))
			scanned := 0
			for _, entry := range entries {
				if scanned >= hudSubagentMaxDiskScan {
					break
				}
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
					continue
				}
				scanned++
				if info, iErr := entry.Info(); iErr == nil {
					fmt.Fprintf(&b, ",%s:%d:%d", entry.Name(), info.ModTime().UnixNano(), info.Size())
				}
			}
		}
		b.WriteByte(';')
	}
	return b.String()
}

func applyHUDSubagentDiskEntries(parsed []hudSubagentDiskParsedEntry, ensureState func(string) *hudSubagentWorkState) {
	for _, e := range parsed {
		st := ensureState(e.cid)
		if st == nil {
			continue
		}
		st.diskModMs = max(st.diskModMs, e.diskModMs)
		st.spawnStepIndex = max(st.spawnStepIndex, e.spawnStepIndex)
		if e.sourceKind == "swarm" {
			if e.role != "" {
				st.item.Role = e.role
			}
			if e.typeName != "" && st.item.TypeName == "" {
				st.item.TypeName = e.typeName
			}
			if e.modelID != "" && st.item.ModelID == "" {
				st.item.ModelID = e.modelID
			}
			if st.item.SourceKind == "" {
				st.item.SourceKind = "swarm"
			}
		} else {
			if e.typeName != "" && st.item.TypeName == "" {
				st.item.TypeName = e.typeName
			}
			if e.role != "" && st.item.Role == "" {
				st.item.Role = e.role
			}
			if st.item.SourceKind == "" {
				st.item.SourceKind = "disk"
			}
		}
		if e.killed {
			st.killed = true
			st.swarmWorking = false
		} else if e.swarmWorking {
			st.swarmWorking = true
		}
		if e.finishedOnDisk {
			st.finishedOnDisk = true
		}
		if e.lastErrKind != "" {
			st.lastErrKind = e.lastErrKind
			st.lastErrCode = 0
		}
	}
}

func parseHUDSubagentSwarmMembers(swarmPath string) []hudSubagentDiskParsedEntry {
	raw, err := os.ReadFile(swarmPath)
	if err != nil || len(raw) == 0 {
		return nil
	}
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
	if json.Unmarshal(raw, &doc) != nil || len(doc.Members) == 0 {
		return nil
	}
	out := make([]hudSubagentDiskParsedEntry, 0, len(doc.Members))
	for memberKey, m := range doc.Members {
		if strings.EqualFold(strings.TrimSpace(m.Role), "coordinator") {
			continue
		}
		killed := m.Killed ||
			strings.EqualFold(strings.TrimSpace(m.Phase), "KILLED") ||
			strings.EqualFold(strings.TrimSpace(m.DesiredState), "KILLED")
		stopped := strings.EqualFold(strings.TrimSpace(m.Phase), "STOPPED")
		out = append(out, hudSubagentDiskParsedEntry{
			cid:            m.ConversationID,
			role:           strings.TrimSpace(memberKey),
			typeName:       strings.TrimSpace(m.Role),
			modelID:        firstNonEmpty(m.AppliedModel, m.Model),
			sourceKind:     "swarm",
			killed:         killed,
			finishedOnDisk: stopped,
			swarmWorking:   !killed && !stopped && strings.EqualFold(strings.TrimSpace(m.WakeMode), "working"),
		})
	}
	return out
}

func (s *StudioService) scanHUDSubagentDiskMetadata(convID string, ensureState func(string) *hudSubagentWorkState) {
	roots := s.sessionRoots()
	stamp := computeHUDSubagentDiskStamp(roots, convID)
	if cached, ok := s.hud.loadSubagentDiskCache(convID, stamp); ok {
		applyHUDSubagentDiskEntries(cached, ensureState)
		return
	}

	var parsed []hudSubagentDiskParsedEntry
	for _, root := range roots {
		if root.rootDir == "" {
			continue
		}
		sysDir := filepath.Join(root.rootDir, "brain", convID, ".system_generated")
		parsed = append(parsed, parseHUDSubagentSwarmMembers(filepath.Join(sysDir, "swarm", "members.json"))...)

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
			var modMs int64
			if info, statErr := entry.Info(); statErr == nil {
				modMs = info.ModTime().UnixMilli()
			}
			upperState := strings.ToUpper(strings.TrimSpace(subDoc.State))
			isErr := strings.Contains(upperState, "FAILED") || strings.Contains(upperState, "ERROR")
			isKilled := strings.Contains(upperState, "KILLED")
			isDone := isErr || isKilled ||
				strings.Contains(upperState, "COMPLETED") ||
				strings.Contains(upperState, "DONE") ||
				strings.Contains(upperState, "FINISHED") ||
				strings.Contains(upperState, "CANCEL")
			errKind := ""
			if isErr {
				errKind = "execution_error"
			}
			parsed = append(parsed, hudSubagentDiskParsedEntry{
				cid:            firstNonEmpty(subDoc.ConversationID, strings.TrimSuffix(entry.Name(), ".json")),
				role:           truncateHUDSubagentRole(strings.TrimSpace(subDoc.SubagentDescriptor.Role), 32),
				typeName:       strings.TrimSpace(subDoc.SubagentDescriptor.TypeName),
				sourceKind:     "disk",
				diskModMs:      modMs,
				spawnStepIndex: subDoc.SpawnStepIndex,
				killed:         isKilled,
				finishedOnDisk: isDone,
				lastErrKind:    errKind,
			})
		}
	}
	s.hud.storeSubagentDiskCache(convID, stamp, parsed)
	applyHUDSubagentDiskEntries(parsed, ensureState)
}

func isSummaryRunStatusRunning(status string) bool {
	return strings.Contains(strings.ToUpper(strings.TrimSpace(status)), "RUNNING")
}

func (s *StudioService) loadMergedSummarySubagentStates() map[string]session.SummaryDBConversationState {
	if s == nil {
		return nil
	}
	var merged map[string]session.SummaryDBConversationState
	for _, root := range s.sessionRoots() {
		if root.rootDir == "" {
			continue
		}
		rows, ok := session.ReadSummaryDBSubagentStates(filepath.Join(root.rootDir, "conversation_summaries.db"))
		if !ok || len(rows) == 0 {
			continue
		}
		if merged == nil {
			merged = make(map[string]session.SummaryDBConversationState, len(rows))
		}
		for cid, row := range rows {
			prev, exists := merged[cid]
			if !exists || row.UpdatedAtMs > prev.UpdatedAtMs ||
				(!isSummaryRunStatusRunning(prev.Status) && isSummaryRunStatusRunning(row.Status)) ||
				(prev.ParentID == "" && row.ParentID != "") {
				merged[cid] = row
			}
		}
	}
	return merged
}

func (s *StudioService) readSessionDBModTimeMillis(convID string) int64 {
	if s == nil || convID == "" {
		return 0
	}
	var latest int64
	for _, root := range s.sessionRoots() {
		if root.rootDir == "" {
			continue
		}
		if modMs, ok := session.SessionDBModTimeMillis(conversationDBPath(root.rootDir, convID)); ok && modMs > latest {
			latest = modMs
		}
	}
	return latest
}

func collectSummarySubagentDescendants(
	rootID string,
	seedIDs []string,
	summaryStates map[string]session.SummaryDBConversationState,
) map[string]int {
	if len(summaryStates) == 0 || rootID == "" {
		return nil
	}
	byParent := make(map[string][]string)
	for cid, row := range summaryStates {
		if row.ParentID == "" || row.ParentID == cid {
			continue
		}
		byParent[row.ParentID] = append(byParent[row.ParentID], cid)
	}
	type item struct {
		id    string
		depth int
	}
	visited := map[string]bool{rootID: true}
	depths := make(map[string]int)
	queue := []item{{id: rootID, depth: 0}}
	for _, sid := range seedIDs {
		if sid == "" || sid == rootID || visited[sid] {
			continue
		}
		visited[sid] = true
		depths[sid] = 1
		queue = append(queue, item{id: sid, depth: 1})
	}
	const maxDepth = 8
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= maxDepth {
			continue
		}
		for _, childID := range byParent[cur.id] {
			if childID == "" || visited[childID] {
				continue
			}
			visited[childID] = true
			depths[childID] = cur.depth + 1
			queue = append(queue, item{id: childID, depth: cur.depth + 1})
		}
	}
	return depths
}

func (s *StudioService) mergeHUDSubagentSummaryStates(
	convID string,
	states map[string]*hudSubagentWorkState,
	ensureState func(string) *hudSubagentWorkState,
) {
	summaryStates := s.loadMergedSummarySubagentStates()
	if len(summaryStates) == 0 {
		return
	}
	seedIDs := make([]string, 0, len(states))
	for cid := range states {
		seedIDs = append(seedIDs, cid)
	}
	descendants := collectSummarySubagentDescendants(convID, seedIDs, summaryStates)
	for cid := range descendants {
		sumRow, ok := summaryStates[cid]
		if !ok {
			continue
		}
		st := ensureState(cid)
		if st == nil {
			continue
		}
		st.summaryModMs = max(st.summaryModMs, sumRow.UpdatedAtMs)
		if st.item.TypeName == "" && sumRow.AgentName != "" {
			st.item.TypeName = sumRow.AgentName
		}
		if st.item.SourceKind == "" {
			st.item.SourceKind = "disk"
		}
		if sumRow.Killed {
			st.killed = true
			st.summaryRunning = false
			st.swarmWorking = false
		} else if isSummaryRunStatusRunning(sumRow.Status) {
			st.summaryRunning = true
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
	actVer := s.activityStore.Version()
	rows, hit := s.hud.loadSubagentActivityCache(convID, actVer)
	if !hit {
		var err error
		rows, err = s.activityStore.ListSubagentActivities(ctx, convID, "")
		if err != nil {
			return
		}
		s.hud.storeSubagentActivityCache(convID, actVer, rows)
	}

	for _, row := range rows {
		st := ensureState(row.SessionID)
		if st == nil {
			continue
		}
		st.activityCount++
		st.lastActivityTs = max(st.lastActivityTs, row.Timestamp)
		if m := strings.TrimSpace(row.ModelID); m != "" {
			st.item.ModelID = m
		}
		if extra := parseHUDExtraSubagentMeta(row.ExtraMetadataJSON); extra.SubagentTask != "" || extra.TypeName != "" || extra.Role != "" || extra.PolicyMatch != "" {
			if st.subagentTaskHint == "" && extra.SubagentTask != "" {
				st.subagentTaskHint = extra.SubagentTask
			}
			if st.item.TypeName == "" && extra.TypeName != "" {
				st.item.TypeName = extra.TypeName
			}
			if st.item.Role == "" && extra.Role != "" {
				st.item.Role = extra.Role
			}
			if st.item.RoleBucket == "" && extra.RoleBucket != "" {
				st.item.RoleBucket = extra.RoleBucket
			}
			if extra.PolicyMatch != "" {
				st.item.PolicyMatch = extra.PolicyMatch
			}
		}
		if st.item.SourceKind == "" || st.item.SourceKind == "disk" {
			st.item.SourceKind = "gateway"
		}

		if row.StatusCode == 0 {
			st.hasPendingTurn = true
			st.lastPendingTs = row.Timestamp
			st.lastErrKind = ""
			st.lastErrCode = 0
			continue
		}

		st.hasPendingTurn = false
		isOK := row.StatusCode >= 200 && row.StatusCode < 400 && strings.TrimSpace(row.ErrorSource) == "" && strings.TrimSpace(row.ErrorMessage) == ""
		if !isOK {
			st.lastErrKind = host.ClassifyHUDErrorStatus(row.StatusCode, row.ErrorSource, row.ErrorMessage)
			st.lastErrCode = row.StatusCode
			continue
		}

		st.lastErrKind = ""
		st.lastErrCode = 0
		_, inVal := nullInt64Ptr(row.InputTokens)
		_, outVal := nullInt64Ptr(row.OutputTokens)
		_, crVal := nullInt64Ptr(row.CacheReadTokens)
		_, cwVal := nullInt64Ptr(row.CacheWriteTokens)
		_, reasVal := nullInt64Ptr(row.ReasoningTokens)

		st.item.TotalTokens += int64(inVal) + int64(outVal) + int64(crVal) + int64(cwVal)
		st.item.EstimatedCostUsd += s.estimateHUDActivityCostWithIdentity(row.ModelID, row.IsOfficialPassthrough, row.ModelIdentityJSON, row.ExtraMetadataJSON, inVal, outVal, crVal, cwVal, reasVal)
		if row.DurationMs > 0 {
			d := row.DurationMs
			st.item.DurationMs = &d
		}
		if row.TokensPerSecond.Valid && row.TokensPerSecond.Float64 > 0 {
			v := math.Round(row.TokensPerSecond.Float64*10) / 10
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
		if st.item.TypeName == "" && strings.TrimSpace(sess.SubagentTypeName) != "" {
			st.item.TypeName = strings.TrimSpace(sess.SubagentTypeName)
		}
		if st.item.Role == "" && strings.TrimSpace(sess.SubagentRole) != "" {
			st.item.Role = strings.TrimSpace(sess.SubagentRole)
		}
		if st.item.RoleBucket == "" && strings.TrimSpace(sess.SubagentRoleBucket) != "" {
			st.item.RoleBucket = strings.TrimSpace(sess.SubagentRoleBucket)
		}
		if strings.TrimSpace(sess.SubagentPolicyMatch) != "" {
			st.item.PolicyMatch = strings.TrimSpace(sess.SubagentPolicyMatch)
		}
		if st.subagentTaskHint == "" && strings.TrimSpace(sess.SubagentTask) != "" {
			st.subagentTaskHint = strings.TrimSpace(sess.SubagentTask)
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
