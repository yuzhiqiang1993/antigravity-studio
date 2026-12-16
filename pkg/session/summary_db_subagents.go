package session

import (
	"database/sql"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
	sig                int64
	checkedAt          time.Time
	version            uint64
	states             map[string]SummaryDBConversationState
	hasNotFullyIdleCol bool
}

type summaryDBSubagentFlight struct {
	done               chan struct{}
	states             map[string]SummaryDBConversationState
	hasNotFullyIdleCol bool
	version            uint64
	ok                 bool
}

// SummaryStatesSnapshot 多个物理根目录摘要库聚合后的只读不可变快照（附带父子邻接索引），
// 供高频 HUD / 本地步骤追踪路径零拷贝复用，避免每次轮询重复克隆上千条记录。
type SummaryStatesSnapshot struct {
	states        map[string]SummaryDBConversationState
	byParent      map[string][]string
	hasNotIdleCap bool
}

// Len 返回快照包含的会话条目数。
func (s *SummaryStatesSnapshot) Len() int {
	if s == nil {
		return 0
	}
	return len(s.states)
}

// HasNotIdleCap 返回是否探测到支持 not_fully_idle 列的摘要库。
func (s *SummaryStatesSnapshot) HasNotIdleCap() bool {
	return s != nil && s.hasNotIdleCap
}

// Lookup 只读查询单条会话运行态。
func (s *SummaryStatesSnapshot) Lookup(convID string) (SummaryDBConversationState, bool) {
	if s == nil || len(s.states) == 0 {
		return SummaryDBConversationState{}, false
	}
	row, ok := s.states[convID]
	return row, ok
}

// ForEachNotFullyIdle 遍历所有非完全空闲且未被终止的会话条目。
func (s *SummaryStatesSnapshot) ForEachNotFullyIdle(fn func(convID string, row SummaryDBConversationState)) {
	if s == nil || fn == nil || len(s.states) == 0 {
		return
	}
	for cid, row := range s.states {
		if row.NotFullyIdle && !row.Killed {
			fn(cid, row)
		}
	}
}

// Descendants 基于快照内预构建的父子邻接索引做 BFS，收集指定根会话的后代节点及深度。
func (s *SummaryStatesSnapshot) Descendants(rootID string, seedIDs []string, maxDepth int) map[string]int {
	if s == nil || len(s.states) == 0 || rootID == "" {
		return nil
	}
	return collectDescendantsFromIndex(rootID, seedIDs, s.byParent, maxDepth)
}

type summaryDBMergedCacheEntry struct {
	versions []uint64
	snapshot *SummaryStatesSnapshot
}

var (
	summaryDBSubagentMu      sync.Mutex
	summaryDBSubagentCache   = make(map[string]summaryDBSubagentCacheEntry)
	summaryDBSubagentFlights = make(map[string]*summaryDBSubagentFlight)
	summaryDBSubagentSeq     atomic.Uint64
	summaryDBNowFunc         = time.Now

	summaryDBMergedMu    sync.Mutex
	summaryDBMergedCache = make(map[string]summaryDBMergedCacheEntry)
)

const (
	maxSummaryDBSubagentCacheSize = 16
	maxSummaryDBMergedCacheSize   = 8
	summaryDBLargeBytes           = 4 << 20 // 4 MiB（.db + -wal）
	summaryDBLargeCooldown        = 2 * time.Second
)

// ReadSummaryDBSubagentStates 只读扫描宿主 conversation_summaries.db 中的子代理血缘与运行状态
// （带 .db/.db-wal 签名缓存、大库冷却与并发合并，兼容缺少扩展列的旧版表结构）。
func ReadSummaryDBSubagentStates(dbFile string) (map[string]SummaryDBConversationState, bool) {
	states, _, _, ok := readSummaryDBSubagentStatesWithCap(dbFile)
	return maps.Clone(states), ok
}

// readSummaryDBSubagentStatesWithCap 返回只读快照；缓存发布后不再修改 map。
func readSummaryDBSubagentStatesWithCap(dbFile string) (map[string]SummaryDBConversationState, bool, uint64, bool) {
	ConversationFilesMu.RLock()
	defer ConversationFilesMu.RUnlock()

	sig, _, dbSize, walSize, hasSig := sessionDBFileMetaWithSize(dbFile)
	if !hasSig {
		return nil, false, 0, false
	}
	now := summaryDBNowFunc()
	isLarge := dbSize+walSize >= summaryDBLargeBytes

	summaryDBSubagentMu.Lock()
	if cached, hit := summaryDBSubagentCache[dbFile]; hit {
		if cached.sig == sig || (isLarge && now.Sub(cached.checkedAt) < summaryDBLargeCooldown) {
			summaryDBSubagentMu.Unlock()
			return cached.states, cached.hasNotFullyIdleCol, cached.version, true
		}
	}
	if flight := summaryDBSubagentFlights[dbFile]; flight != nil {
		summaryDBSubagentMu.Unlock()
		<-flight.done
		return flight.states, flight.hasNotFullyIdleCol, flight.version, flight.ok
	}
	flight := &summaryDBSubagentFlight{done: make(chan struct{})}
	summaryDBSubagentFlights[dbFile] = flight
	summaryDBSubagentMu.Unlock()

	var (
		states        map[string]SummaryDBConversationState
		hasNotIdleCol bool
		ver           uint64
		ok            bool
	)
	defer func() {
		summaryDBSubagentMu.Lock()
		flight.states = states
		flight.hasNotFullyIdleCol = hasNotIdleCol
		flight.version = ver
		flight.ok = ok
		if summaryDBSubagentFlights[dbFile] == flight {
			delete(summaryDBSubagentFlights, dbFile)
		}
		summaryDBSubagentMu.Unlock()
		close(flight.done)
	}()

	db, err := OpenReadOnlySQLite(dbFile)
	if err != nil {
		return nil, false, 0, false
	}
	defer db.Close()

	states, hasNotIdleCol, ok = scanSummaryDBSubagentStates(db)
	if !ok {
		return nil, false, 0, false
	}
	ver = summaryDBSubagentSeq.Add(1)
	checkedAt := summaryDBNowFunc()

	summaryDBSubagentMu.Lock()
	if _, exists := summaryDBSubagentCache[dbFile]; !exists && len(summaryDBSubagentCache) >= maxSummaryDBSubagentCacheSize {
		clear(summaryDBSubagentCache)
	}
	summaryDBSubagentCache[dbFile] = summaryDBSubagentCacheEntry{
		sig:                sig,
		checkedAt:          checkedAt,
		version:            ver,
		states:             states,
		hasNotFullyIdleCol: hasNotIdleCol,
	}
	summaryDBSubagentMu.Unlock()
	return states, hasNotIdleCol, ver, true
}

func scanSummaryDBSubagentStates(db *sql.DB) (map[string]SummaryDBConversationState, bool, bool) {
	cols := querySummaryDBColumns(db)
	if !cols["conversation_id"] {
		return nil, false, false
	}
	hasParent := cols["parent_conversation_id"]
	hasStatus := cols["status"]
	hasNotIdle := cols["not_fully_idle"]
	hasKilled := cols["killed"]
	hasAgent := cols["agent_name"]
	hasLastMod := cols["last_modified_time"]
	if !hasParent && !hasStatus && !hasKilled && !hasNotIdle {
		return nil, false, false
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
	if hasNotIdle {
		whereParts = append(whereParts, "COALESCE(not_fully_idle, 0) != 0")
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
		return nil, false, false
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
		return nil, false, false
	}
	return states, hasNotIdle, true
}

func querySummaryDBColumns(db *sql.DB) map[string]bool {
	cols, _ := querySummaryDBColumnsWithErr(db)
	return cols
}

// IsSummaryRunStatusRunning 判断 conversation_summaries.db 的 status 是否为运行中。
func IsSummaryRunStatusRunning(status string) bool {
	return strings.Contains(strings.ToUpper(strings.TrimSpace(status)), "RUNNING")
}

// LoadMergedSummaryStatesSnapshot 聚合多个物理根目录摘要库的运行态，返回可零拷贝复用的只读快照。
// 当底层各摘要库版本均未变化时直接命中合并缓存，避免高频轮询重复复制上千条记录与重建邻接表。
func LoadMergedSummaryStatesSnapshot(rootDirs []string) *SummaryStatesSnapshot {
	type loadedRoot struct {
		rows map[string]SummaryDBConversationState
	}
	cleanRoots := make([]string, 0, len(rootDirs))
	loaded := make([]loadedRoot, 0, len(rootDirs))
	versions := make([]uint64, 0, len(rootDirs))
	hasNotIdleColumn := false

	for _, rootDir := range rootDirs {
		if rootDir == "" {
			continue
		}
		cleanRoots = append(cleanRoots, rootDir)
		rows, colPresent, ver, ok := readSummaryDBSubagentStatesWithCap(filepath.Join(rootDir, summaryDBName))
		if !ok {
			versions = append(versions, 0)
			continue
		}
		if colPresent {
			hasNotIdleColumn = true
		}
		versions = append(versions, ver)
		if len(rows) > 0 {
			loaded = append(loaded, loadedRoot{rows: rows})
		}
	}
	if len(cleanRoots) == 0 {
		return &SummaryStatesSnapshot{}
	}

	cacheKey := strings.Join(cleanRoots, "\x00")
	summaryDBMergedMu.Lock()
	if cached, hit := summaryDBMergedCache[cacheKey]; hit &&
		cached.snapshot != nil &&
		cached.snapshot.hasNotIdleCap == hasNotIdleColumn &&
		slices.Equal(cached.versions, versions) {
		summaryDBMergedMu.Unlock()
		return cached.snapshot
	}
	summaryDBMergedMu.Unlock()

	var merged map[string]SummaryDBConversationState
	if len(loaded) == 1 {
		// 单根场景直接复用只读缓存 map（后续绝不修改），零复制。
		merged = loaded[0].rows
	} else if len(loaded) > 1 {
		for _, item := range loaded {
			if merged == nil {
				merged = make(map[string]SummaryDBConversationState, len(item.rows))
			}
			for cid, row := range item.rows {
				prev, exists := merged[cid]
				if !exists || row.UpdatedAtMs > prev.UpdatedAtMs ||
					(!IsSummaryRunStatusRunning(prev.Status) && IsSummaryRunStatusRunning(row.Status)) ||
					(row.UpdatedAtMs >= prev.UpdatedAtMs && !prev.NotFullyIdle && row.NotFullyIdle) ||
					(prev.ParentID == "" && row.ParentID != "") {
					merged[cid] = row
				}
			}
		}
	}

	var byParent map[string][]string
	if len(merged) > 0 {
		byParent = make(map[string][]string, len(merged)/4+1)
		for cid, row := range merged {
			if row.ParentID == "" || row.ParentID == cid {
				continue
			}
			byParent[row.ParentID] = append(byParent[row.ParentID], cid)
		}
	}

	snap := &SummaryStatesSnapshot{
		states:        merged,
		byParent:      byParent,
		hasNotIdleCap: hasNotIdleColumn,
	}
	summaryDBMergedMu.Lock()
	if _, exists := summaryDBMergedCache[cacheKey]; !exists && len(summaryDBMergedCache) >= maxSummaryDBMergedCacheSize {
		clear(summaryDBMergedCache)
	}
	summaryDBMergedCache[cacheKey] = summaryDBMergedCacheEntry{
		versions: versions,
		snapshot: snap,
	}
	summaryDBMergedMu.Unlock()
	return snap
}

// LoadMergedSummarySubagentStates 聚合多个物理根目录 conversation_summaries.db 中的子代理与活跃会话运行态。
func LoadMergedSummarySubagentStates(rootDirs []string) map[string]SummaryDBConversationState {
	states, _ := LoadMergedSummaryStatesWithCapabilities(rootDirs)
	return states
}

// LoadMergedSummaryStatesWithCapabilities 聚合多个物理根目录摘要库的运行态，并返回是否探测到具备 not_fully_idle 列的摘要库。
// 返回独立拷贝，调用方可安全修改而不影响只读缓存。
func LoadMergedSummaryStatesWithCapabilities(rootDirs []string) (map[string]SummaryDBConversationState, bool) {
	snap := LoadMergedSummaryStatesSnapshot(rootDirs)
	if snap == nil || len(snap.states) == 0 {
		return nil, snap.HasNotIdleCap()
	}
	return maps.Clone(snap.states), snap.hasNotIdleCap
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
	byParent := make(map[string][]string)
	for cid, row := range summaryStates {
		if row.ParentID == "" || row.ParentID == cid {
			continue
		}
		byParent[row.ParentID] = append(byParent[row.ParentID], cid)
	}
	return collectDescendantsFromIndex(rootID, seedIDs, byParent, maxDepth)
}

func collectDescendantsFromIndex(
	rootID string,
	seedIDs []string,
	byParent map[string][]string,
	maxDepth int,
) map[string]int {
	if rootID == "" {
		return nil
	}
	if maxDepth <= 0 {
		maxDepth = 8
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
