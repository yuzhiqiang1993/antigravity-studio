package service

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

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
	likePattern := escapeHUDLikePattern(convID) + "::%"
	rows, err := s.activityStore.ListSubagentActivities(ctx, convID, likePattern)
	if err != nil {
		return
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
		if st.subagentTaskHint == "" {
			if _, hint := parseHUDExtraParentAndTask(row.ExtraMetadataJSON); hint != "" {
				st.subagentTaskHint = hint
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
