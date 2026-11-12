package service

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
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

func (s *StudioService) titleNow() time.Time {
	if s != nil && s.titleNowFunc != nil {
		return s.titleNowFunc()
	}
	return time.Now()
}

// invalidateSessionTitleCache 清除指定会话的标题缓存（重命名或删除会话时调用）。
func (s *StudioService) invalidateSessionTitleCache(sessionIDs ...string) {
	if s == nil {
		return
	}
	s.titleCacheMu.Lock()
	defer s.titleCacheMu.Unlock()
	if s.titleCache == nil {
		return
	}
	if len(sessionIDs) == 0 {
		clear(s.titleCache)
		return
	}
	for _, id := range sessionIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			delete(s.titleCache, trimmed)
		}
	}
}

// EnrichActivityLogsSessionTitles 由应用组合根调用，为单条或批量日志回填可读会话标题（不暴露为 MyGo RPC）。
func EnrichActivityLogsSessionTitles(s *StudioService, logs []model.ActivityLog) {
	s.enrichActivityLogsSessionTitles(logs)
}

// enrichActivityLogsSessionTitles 为活动日志批量回填当前可读的会话标题（仅查页面内去重后的少量会话 ID）。
func (s *StudioService) enrichActivityLogsSessionTitles(logs []model.ActivityLog) {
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
	resolved := s.resolveSessionTitleMap(requests)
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
func (s *StudioService) enrichActiveSessionsTitles(sessions []model.ActiveSessionNodeState) {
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
	resolved := s.resolveSessionTitleMap(requests)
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

func (s *StudioService) resolveSessionTitleMap(requests map[string]string) map[string]string {
	result := make(map[string]string, len(requests))
	if s == nil || len(requests) == 0 {
		return result
	}
	if s.paths == nil && len(s.sessionRootsOverride) == 0 {
		return result
	}

	now := s.titleNow()
	uncached := make([]string, 0, len(requests))
	seen := make(map[string]bool, len(requests))

	s.titleCacheMu.Lock()
	if s.titleCache == nil {
		s.titleCache = make(map[string]cachedSessionTitle)
	}
	for id := range requests {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if entry, ok := s.titleCache[id]; ok && now.Before(entry.expiresAt) {
			if entry.title != "" {
				result[id] = entry.title
			}
			continue
		}
		uncached = append(uncached, id)
	}
	s.titleCacheMu.Unlock()

	if len(uncached) == 0 {
		return result
	}

	directTitles := s.lookupSessionTitlesUncached(uncached)

	// 对直接命空（通常是子代理会话 ID 或 compound "parent::child"）做一次父会话兜底解析。
	parentByChild := make(map[string]string)
	parentQueries := make([]string, 0)
	parentSeen := make(map[string]bool)
	for _, id := range uncached {
		if directTitles[id] != "" {
			continue
		}
		parentID := strings.TrimSpace(requests[id])
		if parentID == "" {
			if prefix, _, found := strings.Cut(id, "::"); found {
				parentID = strings.TrimSpace(prefix)
			}
		}
		if parentID == "" && s.parentSessionResolver != nil {
			parentID = strings.TrimSpace(s.parentSessionResolver(id))
		}
		if parentID == "" || parentID == id {
			continue
		}
		parentByChild[id] = parentID
		if title, ok := directTitles[parentID]; ok && title != "" {
			continue
		}
		if title, ok := result[parentID]; ok && title != "" {
			continue
		}
		if !parentSeen[parentID] {
			parentSeen[parentID] = true
			// 先查父会话缓存是否仍然有效
			var cachedParent string
			var cacheHit bool
			s.titleCacheMu.Lock()
			if entry, ok := s.titleCache[parentID]; ok && now.Before(entry.expiresAt) {
				cachedParent = entry.title
				cacheHit = true
			}
			s.titleCacheMu.Unlock()
			if cacheHit {
				if cachedParent != "" {
					directTitles[parentID] = cachedParent
				}
			} else {
				parentQueries = append(parentQueries, parentID)
			}
		}
	}

	if len(parentQueries) > 0 {
		extraParents := s.lookupSessionTitlesUncached(parentQueries)
		s.storeCachedSessionTitles(parentQueries, extraParents, now)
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

	s.storeCachedSessionTitles(uncached, directTitles, now)
	for _, id := range uncached {
		if title := directTitles[id]; title != "" {
			result[id] = title
		}
	}
	return result
}

func (s *StudioService) storeCachedSessionTitles(ids []string, titles map[string]string, now time.Time) {
	s.titleCacheMu.Lock()
	defer s.titleCacheMu.Unlock()
	if s.titleCache == nil {
		s.titleCache = make(map[string]cachedSessionTitle)
	}
	if len(s.titleCache) > sessionTitleMaxCacheEntries {
		for k, entry := range s.titleCache {
			if !now.Before(entry.expiresAt) {
				delete(s.titleCache, k)
			}
		}
		if len(s.titleCache) > sessionTitleMaxCacheEntries {
			clear(s.titleCache)
		}
	}
	for _, id := range ids {
		title := strings.TrimSpace(titles[id])
		ttl := sessionTitleNegativeCacheTTL
		if title != "" {
			ttl = sessionTitlePositiveCacheTTL
		}
		s.titleCache[id] = cachedSessionTitle{
			title:     title,
			expiresAt: now.Add(ttl),
		}
	}
}

// lookupSessionTitlesUncached 定向查询指定会话 ID 的可读标题，不扫描全量历史会话目录。
func (s *StudioService) lookupSessionTitlesUncached(ids []string) map[string]string {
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
	for _, root := range s.sessionRoots() {
		if strings.TrimSpace(root.rootDir) == "" {
			continue
		}
		// 1. 仅按需要定向读取 SQLite 汇总表
		summaryRows, rowModMs := querySessionSummaryTitlesBatch(filepath.Join(root.rootDir, "conversation_summaries.db"), validIDs)

		var pbIndex map[string]session.AgyHubSummaryItem
		var pbModMs int64
		pbLoaded := false

		var cliHistory map[string]session.CliConversation
		cliLoaded := false

		for _, id := range validIDs {
			brainDir := filepath.Join(root.rootDir, "brain", id)
			conversationsDir := filepath.Join(root.rootDir, "conversations")
			hasPhysical := fileExists(filepath.Join(conversationsDir, id+".db")) ||
				fileExists(filepath.Join(conversationsDir, id+".pb")) ||
				dirExists(brainDir)

			// 如果已有物理根命中标题，低优先级镜像根不再覆盖它。
			if bestPhysical[id] && !hasPhysical {
				continue
			}

			custom, _ := readSessionCustomMetaFromBrainDir(brainDir)
			annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.rootDir, id)
			row, hasRow := summaryRows[id]

			// 仅当汇总库没有明确标题，或用户曾经手动重命名（需对比时间决定谁更新）时才解 protobuf 索引
			needIndex := !hasRow || strings.TrimSpace(row.title) == "" || custom.TitleUpdatedAt > 0
			var indexTitle string
			if needIndex {
				if !pbLoaded {
					pbPath := filepath.Join(root.rootDir, "agyhub_summaries_proto.pb")
					if root.sourceType == model.SessionSourceCLI {
						if jetbox := filepath.Join(root.rootDir, "jetbox_summaries_proto.pb"); fileExists(jetbox) {
							pbPath = jetbox
						}
					}
					if fileExists(pbPath) {
						pbModMs = latestFileModTimeMillis(pbPath)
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
				rowTitle = row.title
				if ts := parseSessionTimestampMillis(row.lastModTime); ts > thisRowModMs {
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
				if tp := resolveTranscriptPath(brainDir); tp != "" {
					if meta := session.ReadTranscriptMeta(tp); meta != nil {
						title = meta.Title
					}
				}
			}

			if title == "" && hasRow {
				title = row.preview
			}

			if title == "" && hasPhysical {
				title = readTaskMarkdownTitle(brainDir)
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
	return out
}

func querySessionSummaryTitlesBatch(dbPath string, ids []string) (map[string]appSessionRow, int64) {
	rowsMap := make(map[string]appSessionRow)
	if len(ids) == 0 || !fileExists(dbPath) {
		return rowsMap, 0
	}
	info, err := os.Stat(dbPath)
	if err != nil || !info.Mode().IsRegular() {
		return rowsMap, 0
	}
	modMs := latestFileModTimeMillis(dbPath, dbPath+"-wal")
	uri := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"),
		RawQuery: "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)",
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return rowsMap, modMs
	}
	defer db.Close()

	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	query := "SELECT conversation_id, title, preview, last_modified_time FROM conversation_summaries WHERE conversation_id IN (" + strings.Join(placeholders, ",") + ")"
	res, err := db.Query(query, args...)
	if err != nil {
		return rowsMap, modMs
	}
	defer res.Close()

	for res.Next() {
		var id string
		var title, preview, lastMod sql.NullString
		if err := res.Scan(&id, &title, &preview, &lastMod); err != nil {
			continue
		}
		rowsMap[id] = appSessionRow{
			title:       title.String,
			preview:     preview.String,
			lastModTime: lastMod.String,
		}
	}
	return rowsMap, modMs
}
