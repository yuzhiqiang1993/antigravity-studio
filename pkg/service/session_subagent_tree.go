package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

type subagentTreeWorkNode struct {
	node           model.SessionSubagentNode
	lastErrKind    string
	lastErrCode    int
	hasPending     bool
	lastPendingMs  int64
	lastActivityMs int64
	summaryRunning bool
	summaryModMs   int64
	killed         bool
	finishedDisk   bool
}

// GetSessionSubagents 按需聚合指定主会话下的完整子代理谱系树（含多级子代理、策略模型改写痕迹及父子分摊统计）。
func (s *StudioService) GetSessionSubagents(sessionID string) (*model.SessionSubagentTree, error) {
	convID := strings.TrimSpace(sessionID)
	if !session.IsValidSessionID(convID) {
		return nil, fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	lang := ""
	if s.configStore != nil {
		lang = s.configStore.Get().Language
	}
	ctx := s.operationContext()
	nowMs := time.Now().UnixMilli()

	tree := &model.SessionSubagentTree{
		SessionID: convID,
		Nodes:     []model.SessionSubagentNode{},
	}
	nodeMap := make(map[string]*subagentTreeWorkNode)
	ensureNode := func(rawID string) *subagentTreeWorkNode {
		cid := strings.TrimSpace(rawID)
		if p, c, found := strings.Cut(cid, "::"); found && p == convID {
			cid = strings.TrimSpace(c)
		}
		norm, ok := normalizeHUDConversationID(cid)
		if !ok || norm == "" || norm == convID {
			return nil
		}
		if existing, exists := nodeMap[norm]; exists {
			return existing
		}
		wn := &subagentTreeWorkNode{
			node: model.SessionSubagentNode{
				ID:     norm,
				RootID: convID,
				Depth:  1,
				Status: "done",
			},
		}
		nodeMap[norm] = wn
		return wn
	}

	s.collectSubagentTreeDisk(convID, ensureNode)
	s.mergeSubagentTreeSummaryStates(convID, nodeMap, ensureNode)
	s.mergeSubagentTreeActivities(ctx, convID, tree, ensureNode)
	s.mergeSubagentTreeInFlight(convID, nowMs, lang, ensureNode)
	s.finalizeSubagentTree(convID, nowMs, lang, tree, nodeMap)
	return tree, nil
}

func (s *StudioService) mergeSubagentTreeSummaryStates(
	convID string,
	nodeMap map[string]*subagentTreeWorkNode,
	ensureNode func(string) *subagentTreeWorkNode,
) {
	summaryStates := s.loadMergedSummarySubagentStates()
	if len(summaryStates) == 0 {
		return
	}
	seedIDs := make([]string, 0, len(nodeMap))
	for cid := range nodeMap {
		seedIDs = append(seedIDs, cid)
	}
	descendants := collectSummarySubagentDescendants(convID, seedIDs, summaryStates)
	for cid, depth := range descendants {
		sumRow, ok := summaryStates[cid]
		if !ok {
			continue
		}
		wn := ensureNode(cid)
		if wn == nil {
			continue
		}
		if sumRow.ParentID != "" && (wn.node.ParentID == "" || depth > wn.node.Depth) {
			wn.node.ParentID = sumRow.ParentID
			wn.node.Depth = depth
		}
		wn.summaryModMs = max(wn.summaryModMs, sumRow.UpdatedAtMs)
		wn.node.UpdatedAtEpochMillis = max(wn.node.UpdatedAtEpochMillis, sumRow.UpdatedAtMs)
		if wn.node.TypeName == "" && sumRow.AgentName != "" {
			wn.node.TypeName = sumRow.AgentName
		}
		if wn.node.SourceKind == "" {
			wn.node.SourceKind = "disk"
		}
		if sumRow.Killed {
			wn.killed = true
			wn.summaryRunning = false
		} else if isSummaryRunStatusRunning(sumRow.Status) {
			wn.summaryRunning = true
		}
	}
}

func (s *StudioService) collectSubagentTreeDisk(rootID string, ensureNode func(string) *subagentTreeWorkNode) {
	roots := s.sessionRoots()
	type queueItem struct {
		id    string
		depth int
	}
	visited := map[string]bool{rootID: true}
	queue := []queueItem{{id: rootID, depth: 0}}

	const maxTreeDepth = 8
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= maxTreeDepth {
			continue
		}
		for _, root := range roots {
			if root.rootDir == "" {
				continue
			}
			sysDir := filepath.Join(root.rootDir, "brain", cur.id, ".system_generated")
			for _, member := range parseHUDSubagentSwarmMembers(filepath.Join(sysDir, "swarm", "members.json")) {
				wn := ensureNode(member.cid)
				if wn == nil {
					continue
				}
				applyTreeDiskEntry(wn, cur.id, cur.depth+1, member)
				if !visited[wn.node.ID] {
					visited[wn.node.ID] = true
					queue = append(queue, queueItem{id: wn.node.ID, depth: cur.depth + 1})
				}
			}
			entries, err := os.ReadDir(filepath.Join(sysDir, "subagents"))
			if err != nil {
				continue
			}
			for _, entry := range entries {
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
					continue
				}
				parsed, ok := parseSingleSubagentDiskJSON(filepath.Join(sysDir, "subagents", entry.Name()), entry.Name())
				if !ok {
					continue
				}
				wn := ensureNode(parsed.cid)
				if wn == nil {
					continue
				}
				applyTreeDiskEntry(wn, cur.id, cur.depth+1, parsed)
				if !visited[wn.node.ID] {
					visited[wn.node.ID] = true
					queue = append(queue, queueItem{id: wn.node.ID, depth: cur.depth + 1})
				}
			}
		}
	}
}

func parseSingleSubagentDiskJSON(fullPath, fileName string) (hudSubagentDiskParsedEntry, bool) {
	raw, err := os.ReadFile(fullPath)
	if err != nil || len(raw) == 0 {
		return hudSubagentDiskParsedEntry{}, false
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
		return hudSubagentDiskParsedEntry{}, false
	}
	var modMs int64
	if info, statErr := os.Stat(fullPath); statErr == nil {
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
	return hudSubagentDiskParsedEntry{
		cid:            firstNonEmpty(subDoc.ConversationID, strings.TrimSuffix(fileName, ".json")),
		role:           strings.TrimSpace(subDoc.SubagentDescriptor.Role),
		typeName:       strings.TrimSpace(subDoc.SubagentDescriptor.TypeName),
		sourceKind:     "disk",
		diskModMs:      modMs,
		spawnStepIndex: subDoc.SpawnStepIndex,
		killed:         isKilled,
		finishedOnDisk: isDone,
		lastErrKind:    errKind,
	}, true
}

func applyTreeDiskEntry(wn *subagentTreeWorkNode, parentID string, depth int, e hudSubagentDiskParsedEntry) {
	if wn.node.ParentID == "" || depth > wn.node.Depth {
		wn.node.ParentID = parentID
		wn.node.Depth = depth
	}
	wn.node.UpdatedAtEpochMillis = max(wn.node.UpdatedAtEpochMillis, e.diskModMs)
	wn.node.SpawnStepIndex = max(wn.node.SpawnStepIndex, e.spawnStepIndex)
	if e.role != "" && (wn.node.Role == "" || e.sourceKind == "swarm") {
		wn.node.Role = e.role
	}
	if e.typeName != "" && wn.node.TypeName == "" {
		wn.node.TypeName = e.typeName
	}
	if e.modelID != "" && wn.node.ModelID == "" {
		wn.node.ModelID = e.modelID
	}
	if wn.node.SourceKind == "" {
		wn.node.SourceKind = e.sourceKind
	}
	if e.killed {
		wn.killed = true
	} else if e.swarmWorking {
		wn.node.Status = "streaming"
	}
	if e.finishedOnDisk {
		wn.finishedDisk = true
	}
	if e.lastErrKind != "" {
		wn.lastErrKind = e.lastErrKind
	}
}

func (s *StudioService) mergeSubagentTreeActivities(
	ctx context.Context,
	convID string,
	tree *model.SessionSubagentTree,
	ensureNode func(string) *subagentTreeWorkNode,
) {
	if s.activityStore == nil {
		return
	}
	if mainRows, err := s.activityStore.ListConversationHUDActivityRows(ctx, convID); err == nil {
		for _, r := range mainRows {
			if r.IsSubagent {
				continue
			}
			tree.MainCalls++
			tok := int64(r.InputTokens) + int64(r.OutputTokens) + int64(r.CacheReadTokens) + int64(r.CacheWriteTokens)
			tree.MainTotalTokens += tok
			tree.MainCostUsd += s.estimateHUDActivityCostWithIdentity(r.ModelID, r.IsOfficialPassthrough, r.ModelIdentityJSON, r.ExtraMetadataJSON, r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens, r.ReasoningTokens)
		}
	}
	subRows, err := s.activityStore.ListSubagentActivities(ctx, convID, "")
	if err != nil {
		return
	}
	for _, row := range subRows {
		wn := ensureNode(row.SessionID)
		if wn == nil {
			continue
		}
		if wn.node.ParentID == "" {
			wn.node.ParentID = convID
		}
		wn.node.CallCount++
		wn.lastActivityMs = max(wn.lastActivityMs, row.Timestamp)
		wn.node.UpdatedAtEpochMillis = max(wn.node.UpdatedAtEpochMillis, row.Timestamp)
		if m := strings.TrimSpace(row.ModelID); m != "" {
			wn.node.ModelID = m
		}
		if ident := parseActivityModelIdentityJSON(row.ModelIdentityJSON); ident.RequestedModelID != nil && strings.TrimSpace(*ident.RequestedModelID) != "" {
			wn.node.RequestedModelID = strings.TrimSpace(*ident.RequestedModelID)
		}
		if extra := parseHUDExtraSubagentMeta(row.ExtraMetadataJSON); extra.SubagentTask != "" || extra.TypeName != "" || extra.Role != "" || extra.PolicyMatch != "" {
			if wn.node.Task == "" && extra.SubagentTask != "" {
				wn.node.Task = extra.SubagentTask
			}
			if wn.node.TypeName == "" && extra.TypeName != "" {
				wn.node.TypeName = extra.TypeName
			}
			if wn.node.Role == "" && extra.Role != "" {
				wn.node.Role = extra.Role
			}
			if extra.PolicyMatch != "" {
				wn.node.PolicyMatch = extra.PolicyMatch
			}
		}
		if wn.node.SourceKind == "" || wn.node.SourceKind == "disk" {
			wn.node.SourceKind = "gateway"
		}
		if row.StatusCode == 0 {
			wn.hasPending = true
			wn.lastPendingMs = row.Timestamp
			wn.lastErrKind = ""
			wn.lastErrCode = 0
			continue
		}
		wn.hasPending = false
		isOK := row.StatusCode >= 200 && row.StatusCode < 400 && strings.TrimSpace(row.ErrorSource) == "" && strings.TrimSpace(row.ErrorMessage) == ""
		if !isOK {
			wn.lastErrKind = host.ClassifyHUDErrorStatus(row.StatusCode, row.ErrorSource, row.ErrorMessage)
			wn.lastErrCode = row.StatusCode
			continue
		}
		wn.lastErrKind = ""
		wn.lastErrCode = 0
		_, inVal := nullInt64Ptr(row.InputTokens)
		_, outVal := nullInt64Ptr(row.OutputTokens)
		_, crVal := nullInt64Ptr(row.CacheReadTokens)
		_, cwVal := nullInt64Ptr(row.CacheWriteTokens)
		_, reasVal := nullInt64Ptr(row.ReasoningTokens)
		wn.node.InputTokens += int64(inVal)
		wn.node.OutputTokens += int64(outVal)
		wn.node.CacheReadTokens += int64(crVal)
		wn.node.CacheWriteTokens += int64(cwVal)
		wn.node.ReasoningTokens += int64(reasVal)
		wn.node.TotalTokens += int64(inVal) + int64(outVal) + int64(crVal) + int64(cwVal)
		wn.node.EstimatedCostUsd += s.estimateHUDActivityCostWithIdentity(row.ModelID, row.IsOfficialPassthrough, row.ModelIdentityJSON, row.ExtraMetadataJSON, inVal, outVal, crVal, cwVal, reasVal)
		if row.DurationMs > 0 {
			wn.node.DurationMs += row.DurationMs
		}
	}
}

func (s *StudioService) mergeSubagentTreeInFlight(
	convID string,
	nowMs int64,
	lang string,
	ensureNode func(string) *subagentTreeWorkNode,
) {
	if s.proxyServer == nil || s.proxyServer.GetInFlightRegistry() == nil {
		return
	}
	for _, sess := range s.proxyServer.GetInFlightRegistry().GetActiveSessions() {
		if !sess.IsSubagent && !strings.Contains(sess.SessionID, "::") {
			continue
		}
		if model.IsAuxiliaryActionKind(sess.ActionKind) || (sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted) {
			continue
		}
		parentID, childID := s.resolveHUDParentSessionID(sess.SessionID, "")
		if parentID != convID || childID == "" {
			continue
		}
		wn := ensureNode(childID)
		if wn == nil {
			continue
		}
		if wn.node.ParentID == "" {
			wn.node.ParentID = convID
		}
		if mid := firstNonEmpty(sess.RuntimeModelID, sess.UpstreamModelID, sess.ResponseModelID, sess.RequestedModelID, sess.ModelName); mid != "" {
			wn.node.ModelID = mid
		}
		if reqMid := strings.TrimSpace(sess.RequestedModelID); reqMid != "" && wn.node.RequestedModelID == "" {
			wn.node.RequestedModelID = reqMid
		}
		if wn.node.TypeName == "" && sess.SubagentTypeName != "" {
			wn.node.TypeName = sess.SubagentTypeName
		}
		if wn.node.Role == "" && sess.SubagentRole != "" {
			wn.node.Role = sess.SubagentRole
		}
		if sess.SubagentPolicyMatch != "" {
			wn.node.PolicyMatch = sess.SubagentPolicyMatch
		}
		if wn.node.Task == "" && sess.SubagentTask != "" {
			wn.node.Task = sess.SubagentTask
		}
		wn.node.SourceKind = "gateway"
		wn.node.UpdatedAtEpochMillis = max(wn.node.UpdatedAtEpochMillis, nowMs)
		if !sess.IsRetiring {
			wn.node.Status = "streaming"
			_, label, _ := model.ResolveSessionActionLabelForLang(&sess, lang)
			wn.node.ActionLabel = label
			if sess.TokenCount > 0 {
				wn.node.TotalTokens += sess.TokenCount
			}
		}
	}
}

func (s *StudioService) finalizeSubagentTree(
	convID string,
	nowMs int64,
	lang string,
	tree *model.SessionSubagentTree,
	nodeMap map[string]*subagentTreeWorkNode,
) {
	hasLiveRegistry := s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil
	nodes := make([]model.SessionSubagentNode, 0, len(nodeMap))
	for _, wn := range nodeMap {
		if wn.node.CallCount == 0 && wn.node.TotalTokens == 0 {
			if detail, ok := s.readSessionDBHUDDetail(wn.node.ID); ok {
				if wn.node.ModelID == "" && strings.TrimSpace(detail.LastModelID) != "" {
					wn.node.ModelID = strings.TrimSpace(detail.LastModelID)
				}
				if detail.TotalTokens > 0 {
					wn.node.TotalTokens = detail.TotalTokens
				}
				for i := range detail.Rows {
					r := detail.Rows[i]
					wn.node.InputTokens += int64(r.InputTokens)
					wn.node.OutputTokens += int64(r.OutputText)
					wn.node.CacheReadTokens += int64(r.CacheRead)
					wn.node.CacheWriteTokens += int64(r.CacheWrite)
					wn.node.ReasoningTokens += int64(r.Reasoning)
					wn.node.EstimatedCostUsd += s.estimateHUDActivityCost(
						r.ModelID, true, "", int(r.InputTokens), int(r.OutputText), int(r.CacheRead), int(r.CacheWrite), int(r.Reasoning),
					)
				}
				wn.node.UpdatedAtEpochMillis = max(wn.node.UpdatedAtEpochMillis, detail.UpdatedAtMs)
			}
		}
		if wn.node.Status != "streaming" {
			s.applySubagentTreeFallbackStatus(wn, nowMs, hasLiveRegistry, lang)
		}
		if wn.node.Role == "" {
			if wn.node.Task != "" {
				wn.node.Role = truncateHUDSubagentRole(wn.node.Task, 32)
			} else if wn.node.TypeName != "" {
				wn.node.Role = wn.node.TypeName
			} else {
				wn.node.Role = shortHUDSubagentFallbackName(wn.node.ID, lang)
			}
		}
		wn.node.RoleBucket = model.ClassifySubagentRoleBucket(wn.node.TypeName, wn.node.Role)
		wn.node.DisplayModel = stripHUDModelPrefix(compactHUDModelLabel("", wn.node.ModelID, wn.node.ModelID, "", "", wn.node.ModelID))
		if wn.node.ParentID == "" {
			wn.node.ParentID = convID
		}
		if wn.node.Status == "streaming" {
			tree.ActiveCount++
		}
		tree.SubagentCalls += wn.node.CallCount
		tree.SubagentTotalTokens += wn.node.TotalTokens
		tree.SubagentCostUsd += wn.node.EstimatedCostUsd
		nodes = append(nodes, wn.node)
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		li := nodes[i].Status == "streaming"
		lj := nodes[j].Status == "streaming"
		if li != lj {
			return li
		}
		if nodes[i].Depth != nodes[j].Depth {
			return nodes[i].Depth < nodes[j].Depth
		}
		if nodes[i].UpdatedAtEpochMillis != nodes[j].UpdatedAtEpochMillis {
			return nodes[i].UpdatedAtEpochMillis > nodes[j].UpdatedAtEpochMillis
		}
		if nodes[i].SpawnStepIndex != nodes[j].SpawnStepIndex {
			return nodes[i].SpawnStepIndex > nodes[j].SpawnStepIndex
		}
		return nodes[i].ID < nodes[j].ID
	})
	tree.Nodes = nodes
	tree.CombinedTotalTokens = tree.MainTotalTokens + tree.SubagentTotalTokens
	tree.CombinedCostUsd = tree.MainCostUsd + tree.SubagentCostUsd
}

func (s *StudioService) applySubagentTreeFallbackStatus(wn *subagentTreeWorkNode, nowMs int64, hasLiveRegistry bool, lang string) {
	if wn == nil {
		return
	}
	if !wn.killed && !wn.finishedDisk {
		if step, _, _, ok := s.findValidLocalLiveStep(wn.node.ID, wn.lastActivityMs, wn.lastActivityMs, true, nowMs); ok && step != nil {
			_, _, actionLabel, _ := resolveLocalStepActionForLang(step, lang)
			wn.node.Status = "streaming"
			wn.node.ActionLabel = actionLabel
			return
		}
		if wn.summaryRunning {
			freshMs := max(s.readSessionDBModTimeMillis(wn.node.ID), wn.summaryModMs, wn.node.UpdatedAtEpochMillis, wn.lastActivityMs)
			if freshMs > 0 && nowMs-freshMs <= hudMaxLiveStepAgeMs && freshMs <= nowMs+60_000 {
				wn.node.Status = "streaming"
				wn.node.ActionLabel = hudLocalizedText(lang, "运行中", "Running")
				return
			}
		}
	}
	switch {
	case wn.killed:
		wn.node.Status = "killed"
		wn.node.ActionLabel = hudLocalizedText(lang, "已终止", "Terminated")
	case !hasLiveRegistry && wn.hasPending && wn.lastPendingMs > 0 && nowMs-wn.lastPendingMs <= hudSubagentPendingStaleMs:
		wn.node.Status = "streaming"
		wn.node.ActionLabel = hudLocalizedText(lang, "等待响应", "Waiting")
	case wn.lastErrKind != "":
		wn.node.Status = "error"
		wn.node.ActionLabel = formatHUDSubagentErrorShort(wn.lastErrKind, wn.lastErrCode, lang)
	default:
		wn.node.Status = "done"
		wn.node.ActionLabel = hudLocalizedText(lang, "已完成", "Done")
	}
}
