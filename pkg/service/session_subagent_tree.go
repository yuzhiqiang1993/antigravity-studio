package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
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
		norm, ok := hud.ChildConversationID(rawID, convID)
		if !ok {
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

	collectSubagentTreeDisk(s, convID, ensureNode)
	mergeSubagentTreeSummaryStates(s, convID, nodeMap, ensureNode)
	mergeSubagentTreeActivities(s, ctx, convID, tree, ensureNode)
	mergeSubagentTreeInFlight(s, convID, nowMs, lang, ensureNode)
	finalizeSubagentTree(s, convID, nowMs, lang, tree, nodeMap)
	return tree, nil
}

func mergeSubagentTreeSummaryStates(
	s *StudioService,
	convID string,
	nodeMap map[string]*subagentTreeWorkNode,
	ensureNode func(string) *subagentTreeWorkNode,
) {
	summaryStates := s.sessionMgr.Reader().LoadMergedSummarySubagentStates(sessionRootDirs(sessionRoots(s)))
	if len(summaryStates) == 0 {
		return
	}
	seedIDs := make([]string, 0, len(nodeMap))
	for cid := range nodeMap {
		seedIDs = append(seedIDs, cid)
	}
	descendants := session.CollectSummarySubagentDescendants(convID, seedIDs, summaryStates, 8)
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
		} else if session.IsSummaryRunStatusRunning(sumRow.Status) {
			wn.summaryRunning = true
		}
	}
}

func collectSubagentTreeDisk(s *StudioService, rootID string, ensureNode func(string) *subagentTreeWorkNode) {
	for _, n := range session.CollectSubagentTreeDisk(sessionRootDirs(sessionRoots(s)), rootID, 8) {
		wn := ensureNode(n.Entry.ChildID)
		if wn == nil {
			continue
		}
		applyTreeDiskEntry(wn, n.ParentID, n.Depth, n.Entry)
	}
}

func applyTreeDiskEntry(wn *subagentTreeWorkNode, parentID string, depth int, e session.SubagentDiskEntry) {
	if wn.node.ParentID == "" || depth > wn.node.Depth {
		wn.node.ParentID = parentID
		wn.node.Depth = depth
	}
	wn.node.UpdatedAtEpochMillis = max(wn.node.UpdatedAtEpochMillis, e.DiskModMs)
	wn.node.SpawnStepIndex = max(wn.node.SpawnStepIndex, e.SpawnStepIndex)
	if e.Role != "" && (wn.node.Role == "" || e.SourceKind == "swarm") {
		wn.node.Role = e.Role
	}
	if e.TypeName != "" && wn.node.TypeName == "" {
		wn.node.TypeName = e.TypeName
	}
	if e.ModelID != "" && wn.node.ModelID == "" {
		wn.node.ModelID = e.ModelID
	}
	if wn.node.SourceKind == "" {
		wn.node.SourceKind = e.SourceKind
	}
	if e.Killed {
		wn.killed = true
	} else if e.SwarmWorking {
		wn.node.Status = "streaming"
	}
	if e.FinishedOnDisk {
		wn.finishedDisk = true
	}
	if e.LastErrKind != "" {
		wn.lastErrKind = e.LastErrKind
	}
}

func mergeSubagentTreeActivities(
	s *StudioService,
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
			tree.MainCostUsd += hud.EstimateActivityCostWithIdentity(&s.pricing, r.ModelID, r.IsOfficialPassthrough, r.ModelIdentityJSON, r.ExtraMetadataJSON, r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens, r.ReasoningTokens)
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
		ident := parseActivityModelIdentityJSON(row.ModelIdentityJSON)
		wn.node.RequestedModelID = strings.TrimSpace(derefStr(ident.RequestedModelID))
		wn.node.DisplayModel = hud.CompactModelLabel(s.identities, "", row.ModelID, derefStr(ident.ProviderModelID), derefStr(ident.ResponseModelID), derefStr(ident.DisplayName), "")
		if profile := ident.ReasoningProfile; wn.node.DisplayModel != "" && profile != nil && profile.Level != nil {
			wn.node.DisplayModel = model.FormatActivityModelLabel(wn.node.DisplayModel, *profile.Level)
		}
		extra := hud.ParseExtraSubagentMeta(row.ExtraMetadataJSON)
		wn.node.PolicyMatch = extra.PolicyMatch
		if wn.node.Task == "" {
			wn.node.Task = extra.SubagentTask
		}
		if wn.node.TypeName == "" {
			wn.node.TypeName = extra.TypeName
		}
		if wn.node.Role == "" {
			wn.node.Role = extra.Role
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
			wn.lastErrKind = sessionrpc.ClassifyHUDErrorStatus(row.StatusCode, row.ErrorSource, row.ErrorMessage)
			wn.lastErrCode = row.StatusCode
			continue
		}
		wn.lastErrKind = ""
		wn.lastErrCode = 0
		inVal, outVal := row.InputTokens, row.OutputTokens
		crVal, cwVal, reasVal := row.CacheReadTokens, row.CacheWriteTokens, row.ReasoningTokens
		wn.node.InputTokens += int64(inVal)
		wn.node.OutputTokens += int64(outVal)
		wn.node.CacheReadTokens += int64(crVal)
		wn.node.CacheWriteTokens += int64(cwVal)
		wn.node.ReasoningTokens += int64(reasVal)
		wn.node.TotalTokens += int64(inVal) + int64(outVal) + int64(crVal) + int64(cwVal)
		wn.node.EstimatedCostUsd += hud.EstimateActivityCostWithIdentity(&s.pricing, row.ModelID, row.IsOfficialPassthrough, row.ModelIdentityJSON, row.ExtraMetadataJSON, inVal, outVal, crVal, cwVal, reasVal)
		if row.DurationMs > 0 {
			wn.node.DurationMs += row.DurationMs
		}
	}
}

func mergeSubagentTreeInFlight(
	s *StudioService,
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
		parentID, childID := hud.ResolveParentSessionID(s.hudDeps(), sess.SessionID, "")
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
		if mid := model.FirstNonEmptyTrimmed(sess.RuntimeModelID, sess.UpstreamModelID, sess.ResponseModelID, sess.RequestedModelID, sess.ModelName); mid != "" {
			wn.node.ModelID = mid
		}
		wn.node.DisplayModel = hud.BuildRoutingFromSession(s.identities, &sess, "", lang).DisplayModel
		wn.node.RequestedModelID = strings.TrimSpace(sess.RequestedModelID)
		if wn.node.TypeName == "" && sess.SubagentTypeName != "" {
			wn.node.TypeName = sess.SubagentTypeName
		}
		if wn.node.Role == "" && sess.SubagentRole != "" {
			wn.node.Role = sess.SubagentRole
		}
		wn.node.PolicyMatch = sess.SubagentPolicyMatch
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

func finalizeSubagentTree(
	s *StudioService,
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
			if detail, ok := hud.ReadSessionDBHUDDetail(s.hudDeps(), wn.node.ID); ok {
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
					wn.node.EstimatedCostUsd += hud.EstimateSessionDBRowCost(&s.pricing, r)
				}
				wn.node.UpdatedAtEpochMillis = max(wn.node.UpdatedAtEpochMillis, detail.UpdatedAtMs)
			}
		}
		if wn.node.Status != "streaming" {
			applySubagentTreeFallbackStatus(s, wn, nowMs, hasLiveRegistry, lang)
		}
		if wn.node.Role == "" {
			if wn.node.Task != "" {
				wn.node.Role = hud.TruncateSubagentRole(wn.node.Task, 32)
			} else if wn.node.TypeName != "" {
				wn.node.Role = wn.node.TypeName
			} else {
				wn.node.Role = hud.ShortSubagentFallbackName(wn.node.ID, lang)
			}
		}
		wn.node.RoleBucket = model.ClassifySubagentRoleBucket(wn.node.TypeName, wn.node.Role)
		if wn.node.DisplayModel == "" {
			wn.node.DisplayModel = hud.CompactModelLabel(s.identities, "", "", "", "", "", wn.node.ModelID)
		}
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

func applySubagentTreeFallbackStatus(s *StudioService, wn *subagentTreeWorkNode, nowMs int64, hasLiveRegistry bool, lang string) {
	if wn == nil {
		return
	}
	if !wn.killed && !wn.finishedDisk {
		if step, _, _, ok := hud.FindValidLocalLiveStep(s.hudDeps(), wn.node.ID, wn.lastActivityMs, wn.lastActivityMs, true, nowMs); ok && step != nil {
			_, _, actionLabel, _ := hud.ResolveLocalStepActionForLang(step, lang)
			wn.node.Status = "streaming"
			wn.node.ActionLabel = actionLabel
			return
		}
		if bg, ok := hud.FindValidBackgroundTasksSummary(s.hudDeps(), wn.node.ID, nowMs); ok && bg.Count > 0 {
			wn.node.Status = "streaming"
			wn.node.ActionLabel = model.FormatBackgroundTaskLabelForLang(bg.Count, lang)
			return
		}
		if wn.summaryRunning {
			freshMs := max(session.LatestSessionDBModTimeMillis(sessionRootDirs(sessionRoots(s)), wn.node.ID), wn.summaryModMs, wn.node.UpdatedAtEpochMillis, wn.lastActivityMs)
			if freshMs > 0 && nowMs-freshMs <= hud.MaxLiveStepAgeMs && freshMs <= nowMs+60_000 {
				wn.node.Status = "streaming"
				wn.node.ActionLabel = model.LocalizedText(lang, "运行中", "Running")
				return
			}
		}
	}
	switch {
	case wn.killed:
		wn.node.Status = "killed"
		wn.node.ActionLabel = model.LocalizedText(lang, "已终止", "Terminated")
	case !hasLiveRegistry && wn.hasPending && wn.lastPendingMs > 0 && nowMs-wn.lastPendingMs <= hud.SubagentPendingStaleMs:
		wn.node.Status = "streaming"
		wn.node.ActionLabel = model.LocalizedText(lang, "等待响应", "Waiting")
	case wn.lastErrKind != "":
		wn.node.Status = "error"
		wn.node.ActionLabel = hud.FormatSubagentErrorShort(wn.lastErrKind, wn.lastErrCode, lang)
	default:
		wn.node.Status = "done"
		wn.node.ActionLabel = model.LocalizedText(lang, "已完成", "Done")
	}
}
