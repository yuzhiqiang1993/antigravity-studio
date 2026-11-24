package service

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

const (
	sessionTitlePositiveCacheTTL = 5 * time.Second
	sessionTitleNegativeCacheTTL = 2 * time.Second
	sessionTitleMaxCacheEntries  = 2048
)

type cachedSessionTitle struct {
	title     string
	expiresAt time.Time
}

// EnrichActivityLogsSessionTitles 由应用组合根调用，为单条或批量日志回填可读会话标题（不暴露为 MyGo RPC）。
func EnrichActivityLogsSessionTitles(s *StudioService, logs []model.ActivityLog) {
	enrichActivityLogsSessionTitles(s, logs)
}

// enrichActivityLogsSessionTitles 为活动日志批量回填当前可读的会话标题（仅查页面内去重后的少量会话 ID）。
func enrichActivityLogsSessionTitles(s *StudioService, logs []model.ActivityLog) {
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
	resolved := resolveSessionTitleMap(s, requests)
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

// enrichActiveSessionsTitles 为在途拓扑节点批量回填所属会话标题。
func enrichActiveSessionsTitles(s *StudioService, sessions []model.ActiveSessionNodeState) {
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
	resolved := resolveSessionTitleMap(s, requests)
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

func resolveSessionTitleMap(s *StudioService, requests map[string]string) map[string]string {
	result := make(map[string]string, len(requests))
	if s == nil || len(requests) == 0 || (s.paths == nil && len(s.sessionRootsOverride) == 0) {
		return result
	}

	now := s.sessionMgr.now()
	uncached := s.sessionMgr.collectUncachedTitleIDs(requests, result, now)
	if len(uncached) == 0 {
		return result
	}

	directTitles := lookupSessionTitlesUncached(s, uncached)
	resolveMissingParentTitles(s, requests, uncached, result, directTitles, now)

	s.sessionMgr.storeCachedSessionTitles(uncached, directTitles, now)
	for _, id := range uncached {
		if title := directTitles[id]; title != "" {
			result[id] = title
		}
	}
	return result
}

func (c *sessionCoordinator) collectUncachedTitleIDs(requests, result map[string]string, now time.Time) []string {
	uncached := make([]string, 0, len(requests))
	seen := make(map[string]bool, len(requests))

	c.titleCacheMu.Lock()
	defer c.titleCacheMu.Unlock()
	if c.titleCache == nil {
		c.titleCache = make(map[string]cachedSessionTitle)
	}
	for id := range requests {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if entry, ok := c.titleCache[id]; ok && now.Before(entry.expiresAt) {
			if entry.title != "" {
				result[id] = entry.title
			}
			continue
		}
		uncached = append(uncached, id)
	}
	return uncached
}

func resolveMissingParentTitles(
	s *StudioService,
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
		parentID := resolveTitleParentID(s.parentSessionResolver, id, requests[id])
		if parentID == "" || parentID == id {
			continue
		}
		parentByChild[id] = parentID
		if directTitles[parentID] != "" || result[parentID] != "" || parentSeen[parentID] {
			continue
		}
		parentSeen[parentID] = true
		cachedParent, hit := s.sessionMgr.getCachedTitle(parentID, now)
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
		s.sessionMgr.storeCachedSessionTitles(parentQueries, extraParents, now)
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

func (c *sessionCoordinator) getCachedTitle(id string, now time.Time) (string, bool) {
	c.titleCacheMu.Lock()
	defer c.titleCacheMu.Unlock()
	if entry, ok := c.titleCache[id]; ok && now.Before(entry.expiresAt) {
		return entry.title, true
	}
	return "", false
}

func (c *sessionCoordinator) storeCachedSessionTitles(ids []string, titles map[string]string, now time.Time) {
	c.titleCacheMu.Lock()
	defer c.titleCacheMu.Unlock()
	if c.titleCache == nil {
		c.titleCache = make(map[string]cachedSessionTitle)
	}
	if len(c.titleCache) > sessionTitleMaxCacheEntries {
		for k, entry := range c.titleCache {
			if !now.Before(entry.expiresAt) {
				delete(c.titleCache, k)
			}
		}
		if len(c.titleCache) > sessionTitleMaxCacheEntries {
			clear(c.titleCache)
		}
	}
	for _, id := range ids {
		title := strings.TrimSpace(titles[id])
		ttl := sessionTitleNegativeCacheTTL
		if title != "" {
			ttl = sessionTitlePositiveCacheTTL
		}
		c.titleCache[id] = cachedSessionTitle{
			title:     title,
			expiresAt: now.Add(ttl),
		}
	}
}

// lookupSessionTitlesUncached 定向查询指定会话 ID 的可读标题，不扫描全量历史会话目录。
func lookupSessionTitlesUncached(s *StudioService, ids []string) map[string]string {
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
	for _, root := range sessionRoots(s) {
		if strings.TrimSpace(root.rootDir) == "" {
			continue
		}
		lookupSessionTitlesInRoot(root, validIDs, out, bestPhysical)
	}
	return out
}

func lookupSessionTitlesInRoot(root sessionRoot, validIDs []string, out map[string]string, bestPhysical map[string]bool) {
	summaryRows, rowModMs := session.QuerySummaryTitlesBatch(filepath.Join(root.rootDir, "conversation_summaries.db"), validIDs)

	var pbIndex map[string]session.AgyHubSummaryItem
	var pbModMs int64
	pbLoaded := false

	var cliHistory map[string]session.CliConversation
	cliLoaded := false

	for _, id := range validIDs {
		brainDir := filepath.Join(root.rootDir, "brain", id)
		hasPhysical := session.HasConversationStoreFile(root.rootDir, id) || session.DirExists(brainDir)
		if bestPhysical[id] && !hasPhysical {
			continue
		}

		custom, _ := session.ReadCustomMetaFromBrainDir(brainDir)
		annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.rootDir, id)
		row, hasRow := summaryRows[id]

		needIndex := !hasRow || strings.TrimSpace(row.Title) == "" || custom.TitleUpdatedAt > 0
		var indexTitle string
		if needIndex {
			if !pbLoaded {
				pbPath := session.JetboxSummariesProtoPath(root.rootDir, root.sourceType)
				if session.FileExists(pbPath) {
					pbModMs = session.LatestFileModTimeMillis(pbPath)
					pbIndex = session.DecodeAgyHubSummaries(pbPath)
				}
				pbLoaded = true
			}
			if pbIndex != nil {
				indexTitle = pbIndex[id].Title
			}
		}

		rowTitle := ""
		thisRowModMs := rowModMs
		if hasRow {
			rowTitle = row.Title
			if ts := parseSessionTimestampMillis(row.LastModTime); ts > thisRowModMs {
				thisRowModMs = ts
			}
		}

		title := selectSessionAuthoritativeTitle(custom, annotationTitle, annotationModMs, indexTitle, pbModMs, rowTitle, thisRowModMs)
		if title == "" && root.sourceType == model.SessionSourceCLI {
			if !cliLoaded {
				cliHistory = session.ReadCliHistory(filepath.Join(root.rootDir, "history.jsonl"))
				cliLoaded = true
			}
			if cliHistory != nil {
				title = cliHistory[id].Title
			}
		}
		if title == "" && hasPhysical {
			if tp := session.ResolveTranscriptPath(brainDir); tp != "" {
				if meta := session.ReadTranscriptMeta(tp); meta != nil {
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
