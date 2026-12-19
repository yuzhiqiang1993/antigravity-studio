package sessions

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

// EnrichActivityLogs 为活动日志批量回填当前可读的会话标题（仅查页面内去重后的少量会话 ID）。
func (s *Service) EnrichActivityLogs(logs []model.ActivityLog) {
	if s == nil || len(logs) == 0 {
		return
	}
	requests := make(map[string]string, len(logs))
	rowLookupKeys := make([]string, len(logs))
	for i := range logs {
		sid := ""
		if logs[i].SessionID != nil {
			sid = strings.TrimSpace(*logs[i].SessionID)
		}
		parentID := extractParentSessionIDFromMetadataJSON(logs[i].ExtraMetadataJSON)
		lookupID := sid
		if lookupID == "" {
			lookupID = parentID
		}
		if lookupID == "" {
			continue
		}
		rowLookupKeys[i] = lookupID
		if prev, exists := requests[lookupID]; !exists || (prev == "" && parentID != "" && parentID != lookupID) {
			if parentID == lookupID {
				parentID = ""
			}
			requests[lookupID] = parentID
		}
	}
	if len(requests) == 0 {
		return
	}
	resolved := s.ResolveTitles(requests)
	for i := range logs {
		lookupID := rowLookupKeys[i]
		if lookupID == "" {
			continue
		}
		if title := strings.TrimSpace(resolved[lookupID]); title != "" {
			copied := title
			logs[i].SessionTitle = &copied
		}
	}
}

// EnrichActiveSessions 为在途拓扑节点批量回填所属会话标题。
func (s *Service) EnrichActiveSessions(sessions []model.ActiveSessionNodeState) {
	if s == nil || len(sessions) == 0 {
		return
	}
	requests := make(map[string]string, len(sessions))
	for i := range sessions {
		if sid := strings.TrimSpace(sessions[i].SessionID); sid != "" {
			if _, exists := requests[sid]; !exists {
				requests[sid] = ""
			}
		}
	}
	if len(requests) == 0 {
		return
	}
	resolved := s.ResolveTitles(requests)
	for i := range sessions {
		sid := strings.TrimSpace(sessions[i].SessionID)
		if sid == "" {
			continue
		}
		if title := strings.TrimSpace(resolved[sid]); title != "" {
			sessions[i].SessionTitle = title
		}
	}
}

func extractParentSessionIDFromMetadataJSON(raw *string) string {
	if raw == nil || !strings.Contains(*raw, "parent_session_id") {
		return ""
	}
	var payload struct {
		ParentSessionID string `json:"parent_session_id"`
	}
	if err := json.Unmarshal([]byte(*raw), &payload); err != nil {
		return ""
	}
	return strings.TrimSpace(payload.ParentSessionID)
}

func (s *Service) ResolveTitles(requests map[string]string) map[string]string {
	result := make(map[string]string, len(requests))
	if s == nil || len(requests) == 0 || (s.Paths == nil && len(s.RootsOverride) == 0) {
		return result
	}

	now := s.State.Now()
	uncached := s.State.CollectUncachedTitleIDs(requests, result, now)
	if len(uncached) == 0 {
		return result
	}

	directTitles := lookupSessionTitlesUncached(s, uncached)
	resolveMissingParentTitles(s, requests, uncached, result, directTitles, now)

	s.State.StoreCachedSessionTitles(uncached, directTitles, now)
	for _, id := range uncached {
		if title := directTitles[id]; title != "" {
			result[id] = title
		}
	}
	return result
}

func resolveMissingParentTitles(
	s *Service,
	requests map[string]string,
	uncached []string,
	result, directTitles map[string]string,
	now time.Time,
) {
	parentByChild := make(map[string]string)
	var parentQueries []string
	parentSeen := make(map[string]bool)
	for _, id := range uncached {
		if directTitles[id] != "" {
			continue
		}
		parentID := resolveTitleParentID(s.ParentSessionResolver, id, requests[id])
		if parentID == "" || parentID == id {
			continue
		}
		parentByChild[id] = parentID
		if directTitles[parentID] != "" || result[parentID] != "" || parentSeen[parentID] {
			continue
		}
		parentSeen[parentID] = true
		cachedParent, hit := s.State.GetCachedTitle(parentID, now)
		if hit {
			if cachedParent != "" {
				directTitles[parentID] = cachedParent
			}
		} else {
			parentQueries = append(parentQueries, parentID)
		}
	}

	if len(parentQueries) > 0 {
		extraParents := lookupSessionTitlesUncached(s, parentQueries)
		s.State.StoreCachedSessionTitles(parentQueries, extraParents, now)
		for pid, title := range extraParents {
			if title != "" {
				directTitles[pid] = title
			}
		}
	}

	for childID, parentID := range parentByChild {
		if directTitles[childID] == "" && directTitles[parentID] != "" {
			directTitles[childID] = directTitles[parentID]
		}
	}
}

func resolveTitleParentID(resolver func(string) string, id, hint string) string {
	parentID := strings.TrimSpace(hint)
	if parentID == "" {
		if prefix, _, found := strings.Cut(id, "::"); found {
			parentID = strings.TrimSpace(prefix)
		}
	}
	if parentID == "" && resolver != nil {
		parentID = strings.TrimSpace(resolver(id))
	}
	return parentID
}

// lookupSessionTitlesUncached 定向查询指定会话 ID 的可读标题，不扫描全量历史会话目录。
func lookupSessionTitlesUncached(s *Service, ids []string) map[string]string {
	out := make(map[string]string, len(ids))
	validIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		if session.IsValidSessionID(id) {
			validIDs = append(validIDs, id)
		}
	}
	if len(validIDs) == 0 {
		return out
	}

	bestPhysical := make(map[string]bool, len(validIDs))
	for _, root := range s.roots() {
		if strings.TrimSpace(root.RootDir) == "" {
			continue
		}
		lookupSessionTitlesInRoot(s.State.Reader(), root, validIDs, out, bestPhysical)
	}
	return out
}

func lookupSessionTitlesInRoot(sessions *session.Reader, root session.Root, validIDs []string, out map[string]string, bestPhysical map[string]bool) {
	summaryRows, _ := session.QuerySummaryTitlesBatch(filepath.Join(root.RootDir, session.SummaryDBName), validIDs)

	var pbIndex map[string]session.AgyHubSummaryItem
	pbLoaded := false

	var cliHistory map[string]session.CliConversation
	cliLoaded := false

	for _, id := range validIDs {
		brainDir := filepath.Join(root.RootDir, "brain", id)
		hasPhysical := session.HasConversationStoreFile(root.RootDir, id) || session.DirExists(brainDir)
		if bestPhysical[id] && !hasPhysical {
			continue
		}

		custom, _ := session.ReadCustomMetaFromBrainDir(brainDir)
		annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.RootDir, id)
		row, hasRow := summaryRows[id]

		needIndex := strings.TrimSpace(custom.Title) == "" && strings.TrimSpace(annotationTitle) == "" && (!hasRow || strings.TrimSpace(row.Title) == "")
		var indexTitle string
		if needIndex {
			if !pbLoaded {
				pbPath := session.JetboxSummariesProtoPath(root.RootDir, root.SourceType)
				if session.FileExists(pbPath) {
					pbIndex = sessions.DecodeAgyHubSummaries(pbPath)
				}
				pbLoaded = true
			}
			if pbIndex != nil {
				indexTitle = pbIndex[id].Title
			}
		}

		rowTitle := ""
		if hasRow {
			rowTitle = row.Title
		}

		title := selectSessionAuthoritativeTitle(custom, annotationTitle, annotationModMs, indexTitle, rowTitle)
		if title == "" && root.SourceType == model.SessionSourceCLI {
			if !cliLoaded {
				cliHistory = sessions.ReadCliHistory(filepath.Join(root.RootDir, session.CLIHistoryName))
				cliLoaded = true
			}
			if cliHistory != nil {
				title = cliHistory[id].Title
			}
		}
		if title == "" && hasPhysical {
			if tp := session.ResolveTranscriptPath(brainDir); tp != "" {
				if meta := sessions.ReadTranscriptMeta(tp); meta != nil {
					title = meta.Title
				}
			}
		}
		if title == "" && hasRow {
			title = row.Preview
		}
		if title == "" && hasPhysical {
			title = session.ReadTaskMarkdownTitle(brainDir)
		}

		cleaned := cleanSessionDisplayTitle(title)
		if cleaned == "" {
			continue
		}
		if hasPhysical {
			out[id] = cleaned
			bestPhysical[id] = true
		} else if out[id] == "" {
			out[id] = cleaned
		}
	}
}
