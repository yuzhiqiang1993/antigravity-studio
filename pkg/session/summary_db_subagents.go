package session

import (
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// SummaryDBConversationState 宿主 conversation_summaries.db 中单条会话/子代理的权威运行态与血缘信息。
type SummaryDBConversationState struct {
	ConversationID string
	ParentID       string
	Status         string
	NotFullyIdle   bool
	Killed         bool
	AgentName      string
	UpdatedAtMs    int64
}

type summaryDBSubagentCacheEntry struct {
	sig    int64
	states map[string]SummaryDBConversationState
}

var (
	summaryDBSubagentMu    sync.Mutex
	summaryDBSubagentCache = make(map[string]summaryDBSubagentCacheEntry)
)

const maxSummaryDBSubagentCacheSize = 16

// SessionDBModTimeMillis 返回会话物理库（含 -wal）的最新修改时间毫秒值。
func SessionDBModTimeMillis(dbFile string) (int64, bool) {
	return sessionDBModTimeMillis(dbFile)
}

// ReadSummaryDBSubagentStates 只读扫描宿主 conversation_summaries.db 中的子代理血缘与运行状态
// （带 .db/.db-wal 签名缓存，兼容缺少扩展列的旧版表结构）。
func ReadSummaryDBSubagentStates(dbFile string) (map[string]SummaryDBConversationState, bool) {
	ConversationFilesMu.RLock()
	defer ConversationFilesMu.RUnlock()

	sig, hasSig := sessionDBFileSignature(dbFile)
	if !hasSig {
		return nil, false
	}

	summaryDBSubagentMu.Lock()
	if cached, hit := summaryDBSubagentCache[dbFile]; hit && cached.sig == sig {
		cloned := cloneSummaryDBSubagentStates(cached.states)
		summaryDBSubagentMu.Unlock()
		return cloned, true
	}
	summaryDBSubagentMu.Unlock()

	db, err := openSessionDBReadOnly(dbFile)
	if err != nil {
		return nil, false
	}
	defer db.Close()

	states, ok := scanSummaryDBSubagentStates(db)
	if !ok {
		return nil, false
	}

	summaryDBSubagentMu.Lock()
	if _, exists := summaryDBSubagentCache[dbFile]; !exists && len(summaryDBSubagentCache) >= maxSummaryDBSubagentCacheSize {
		clear(summaryDBSubagentCache)
	}
	summaryDBSubagentCache[dbFile] = summaryDBSubagentCacheEntry{
		sig:    sig,
		states: cloneSummaryDBSubagentStates(states),
	}
	summaryDBSubagentMu.Unlock()
	return states, true
}

func scanSummaryDBSubagentStates(db *sql.DB) (map[string]SummaryDBConversationState, bool) {
	cols := querySummaryDBColumns(db)
	if !cols["conversation_id"] {
		return nil, false
	}
	hasParent := cols["parent_conversation_id"]
	hasStatus := cols["status"]
	hasNotIdle := cols["not_fully_idle"]
	hasKilled := cols["killed"]
	hasAgent := cols["agent_name"]
	hasLastMod := cols["last_modified_time"]
	if !hasParent && !hasStatus && !hasKilled {
		return nil, false
	}

	selectExpr := func(name, fallback string, present bool) string {
		if present {
			return name
		}
		return fallback
	}
	var whereParts []string
	if hasParent {
		whereParts = append(whereParts, "(parent_conversation_id IS NOT NULL AND parent_conversation_id != '')")
	}
	if hasStatus {
		whereParts = append(whereParts, "UPPER(COALESCE(status, '')) LIKE '%RUNNING%'")
	}
	if hasKilled {
		whereParts = append(whereParts, "COALESCE(killed, 0) != 0")
	}
	query := "SELECT conversation_id, " +
		selectExpr("COALESCE(parent_conversation_id, '')", "''", hasParent) + ", " +
		selectExpr("COALESCE(status, '')", "''", hasStatus) + ", " +
		selectExpr("COALESCE(not_fully_idle, 0)", "0", hasNotIdle) + ", " +
		selectExpr("COALESCE(killed, 0)", "0", hasKilled) + ", " +
		selectExpr("COALESCE(agent_name, '')", "''", hasAgent) + ", " +
		selectExpr("COALESCE(last_modified_time, '')", "''", hasLastMod) +
		" FROM conversation_summaries WHERE " + strings.Join(whereParts, " OR ")

	rows, err := db.Query(query)
	if err != nil {
		return nil, false
	}
	defer rows.Close()

	states := make(map[string]SummaryDBConversationState)
	for rows.Next() {
		var (
			id, parentID, status, agentName, lastMod string
			notFullyIdle, killed                     int64
		)
		if scanErr := rows.Scan(&id, &parentID, &status, &notFullyIdle, &killed, &agentName, &lastMod); scanErr != nil {
			continue
		}
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		states[id] = SummaryDBConversationState{
			ConversationID: id,
			ParentID:       strings.TrimSpace(parentID),
			Status:         strings.TrimSpace(status),
			NotFullyIdle:   notFullyIdle != 0,
			Killed:         killed != 0,
			AgentName:      strings.TrimSpace(agentName),
			UpdatedAtMs:    parseSummaryDBTimestampMs(lastMod),
		}
	}
	if rows.Err() != nil {
		return nil, false
	}
	return states, true
}

func querySummaryDBColumns(db *sql.DB) map[string]bool {
	cols, _ := querySummaryDBColumnsWithErr(db)
	return cols
}

// IsSummaryRunStatusRunning 判断 conversation_summaries.db 的 status 是否为运行中。
func IsSummaryRunStatusRunning(status string) bool {
	return strings.Contains(strings.ToUpper(strings.TrimSpace(status)), "RUNNING")
}

// LoadMergedSummarySubagentStates 聚合多个物理根目录 conversation_summaries.db 中的子代理运行态。
func LoadMergedSummarySubagentStates(rootDirs []string) map[string]SummaryDBConversationState {
	var merged map[string]SummaryDBConversationState
	for _, rootDir := range rootDirs {
		if rootDir == "" {
			continue
		}
		rows, ok := ReadSummaryDBSubagentStates(filepath.Join(rootDir, "conversation_summaries.db"))
		if !ok || len(rows) == 0 {
			continue
		}
		if merged == nil {
			merged = make(map[string]SummaryDBConversationState, len(rows))
		}
		for cid, row := range rows {
			prev, exists := merged[cid]
			if !exists || row.UpdatedAtMs > prev.UpdatedAtMs ||
				(!IsSummaryRunStatusRunning(prev.Status) && IsSummaryRunStatusRunning(row.Status)) ||
				(prev.ParentID == "" && row.ParentID != "") {
				merged[cid] = row
			}
		}
	}
	return merged
}

// LatestSessionDBModTimeMillis 返回多根目录下会话物理库（含 -wal）的最新修改时间毫秒值。
func LatestSessionDBModTimeMillis(rootDirs []string, convID string) int64 {
	if convID == "" {
		return 0
	}
	var latest int64
	for _, rootDir := range rootDirs {
		if rootDir == "" {
			continue
		}
		if modMs, ok := SessionDBModTimeMillis(ConversationDBPath(rootDir, convID)); ok && modMs > latest {
			latest = modMs
		}
	}
	return latest
}

// CollectSummarySubagentDescendants 从摘要库血缘图按 BFS 收集指定根会话的后代节点及深度。
func CollectSummarySubagentDescendants(
	rootID string,
	seedIDs []string,
	summaryStates map[string]SummaryDBConversationState,
	maxDepth int,
) map[string]int {
	if len(summaryStates) == 0 || rootID == "" {
		return nil
	}
	if maxDepth <= 0 {
		maxDepth = 8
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

func parseSummaryDBTimestampMs(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if ts, err := time.Parse(layout, s); err == nil {
			return ts.UnixMilli()
		}
	}
	return 0
}

func cloneSummaryDBSubagentStates(src map[string]SummaryDBConversationState) map[string]SummaryDBConversationState {
	out := make(map[string]SummaryDBConversationState, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
