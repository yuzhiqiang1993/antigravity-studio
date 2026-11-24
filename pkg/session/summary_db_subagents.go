package session

import (
	"database/sql"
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

func querySummaryDBColumns(db *sql.DB) map[string]bool {
	cols := make(map[string]bool, 16)
	rows, err := db.Query("PRAGMA table_info(conversation_summaries)")
	if err != nil {
		return cols
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid      int
			name     string
			colType  string
			notNull  int
			dflt     sql.NullString
			pk       int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err == nil {
			cols[strings.ToLower(strings.TrimSpace(name))] = true
		}
	}
	return cols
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
