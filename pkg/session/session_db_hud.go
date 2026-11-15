package session

import (
	"database/sql"
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// SessionDBLiveStep 宿主会话库 steps 表尾部正在执行的活跃步骤快照。
type SessionDBLiveStep struct {
	StepIndex       int64
	StepType        int
	Status          int
	ToolName        string
	Target          string
	StartedAtMs     int64
	TurnStartedAtMs int64
}

// SessionDBHUDDetail 宿主会话物理库（conversations/<id>.db）的只读完整详情。
type SessionDBHUDDetail struct {
	Rows              []SessionDBGenRow
	TotalTokens       int64
	LastContextTokens int64
	LastModelID       string
	AvgFirstTokenMs   *int64
	AvgDurationMs     *int64
	AvgTPS            *float64
	StepCount         int
	UpdatedAtMs       int64
	LiveStep          *SessionDBLiveStep
}

type sessionDBLiveStepCacheEntry struct {
	sig      int64
	liveStep *SessionDBLiveStep
}

type sessionDBHUDCacheEntry struct {
	sig         int64
	lastGenIdx  int64
	genRowCount int
	detail      SessionDBHUDDetail
	ttftSum     int64
	ttftCount   int
	durSum      int64
	durCount    int
	tpsSum      float64
	tpsCount    int
}

var (
	sessionDBHUDMu         sync.Mutex
	sessionDBHUDCache      = make(map[string]sessionDBHUDCacheEntry)
	sessionDBLiveStepCache = make(map[string]sessionDBLiveStepCacheEntry)
)

const (
	maxSessionDBHUDCacheSize = 128
	minSessionDBStreamTPSMs  = 250
	maxSessionDBPlausibleTPS = 600.0
)

// ReadSessionDBHUDDetail 在单一只读事务连接内读取会话物理库的生成明细、步数与文件更新时间戳，
// 结合 .db/.db-wal 签名与 gen_metadata.idx 增量游标缓存实现近 O(1) 读取，
// 供 Composer HUD 在没有 Gateway 活动日志时精准回放本会话真实用量与生成耗时。
func ReadSessionDBHUDDetail(dbFile string) (SessionDBHUDDetail, bool) {
	ConversationFilesMu.RLock()
	defer ConversationFilesMu.RUnlock()

	updatedAtMs, ok := sessionDBModTimeMillis(dbFile)
	if !ok {
		return SessionDBHUDDetail{}, false
	}
	sig, hasSig := sessionDBFileSignature(dbFile)

	sessionDBHUDMu.Lock()
	cached, hasCached := sessionDBHUDCache[dbFile]
	sessionDBHUDMu.Unlock()

	cachedFallback := func() (SessionDBHUDDetail, bool) {
		if !hasCached {
			return SessionDBHUDDetail{}, false
		}
		return cloneSessionDBHUDDetail(cached.detail), len(cached.detail.Rows) > 0 || cached.detail.StepCount > 0
	}

	if hasSig && hasCached && cached.sig == sig {
		cached.detail.UpdatedAtMs = updatedAtMs
		if len(cached.detail.Rows) == 0 && cached.detail.StepCount == 0 && cached.detail.LiveStep == nil {
			return SessionDBHUDDetail{}, false
		}
		return cloneSessionDBHUDDetail(cached.detail), true
	}

	db, err := openSessionDBReadOnly(dbFile)
	if err != nil {
		return cachedFallback()
	}
	defer db.Close()

	var (
		maxGenIdx   int64 = -1
		genRowCount int
	)
	metaErr := db.QueryRow("SELECT COALESCE(MAX(idx), -1), COUNT(*) FROM gen_metadata").Scan(&maxGenIdx, &genRowCount)
	if metaErr != nil && hasCached {
		return cachedFallback()
	}

	incremental := hasCached && metaErr == nil && maxGenIdx >= cached.lastGenIdx && genRowCount >= cached.genRowCount
	var work sessionDBHUDCacheEntry
	if incremental {
		work = cached
		work.detail = cloneSessionDBHUDDetail(cached.detail)
		work.detail.UpdatedAtMs = updatedAtMs
	} else {
		work = sessionDBHUDCacheEntry{
			lastGenIdx: -1,
			detail: SessionDBHUDDetail{
				UpdatedAtMs: updatedAtMs,
			},
		}
	}

	var stepCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM steps WHERE step_type = 14").Scan(&stepCount); err == nil {
		work.detail.StepCount = stepCount
	}
	work.detail.LiveStep = querySessionDBLiveStep(db, updatedAtMs)

	var (
		rows     *sql.Rows
		queryErr error
	)
	if incremental && maxGenIdx == work.lastGenIdx {
		// 元数据行未新增（仅 steps 或其他表变动）
		queryErr = nil
	} else {
		if incremental {
			rows, queryErr = db.Query("SELECT idx, data FROM gen_metadata WHERE idx > ? AND data IS NOT NULL ORDER BY idx ASC", work.lastGenIdx)
		} else {
			rows, queryErr = db.Query("SELECT idx, data FROM gen_metadata WHERE data IS NOT NULL ORDER BY idx ASC")
		}
		if queryErr != nil {
			return cachedFallback()
		}
		defer rows.Close()
		for rows.Next() {
			var (
				rowIdx int64
				blob   []byte
			)
			if err := rows.Scan(&rowIdx, &blob); err != nil {
				continue
			}
			work.lastGenIdx = max(work.lastGenIdx, rowIdx)
			if len(blob) == 0 {
				continue
			}
			row := extractGenMetadataRow(blob)
			if row.ModelID != "" || row.TotalTokens > 0 || row.ContextTokens > 0 || row.FirstTokenMs > 0 || row.DurationMs > 0 {
				work.detail.Rows = append(work.detail.Rows, row)
			}
			if row.TotalTokens > 0 && row.TotalTokens <= math.MaxInt64-work.detail.TotalTokens {
				work.detail.TotalTokens += row.TotalTokens
			}
			if row.ContextTokens > 0 {
				work.detail.LastContextTokens = row.ContextTokens
			}
			if row.ModelID != "" {
				work.detail.LastModelID = row.ModelID
			}
			if row.FirstTokenMs > 0 {
				work.ttftSum += row.FirstTokenMs
				work.ttftCount++
			}
			if row.DurationMs > 0 && row.OutputTotal > 0 {
				work.durSum += row.DurationMs
				work.durCount++
			}
			if row.TokensPerSecond > 0 {
				work.tpsSum += row.TokensPerSecond
				work.tpsCount++
			}
		}
		if rows.Err() != nil && hasCached {
			return cachedFallback()
		}
	}

	if metaErr == nil {
		work.genRowCount = genRowCount
		work.lastGenIdx = max(work.lastGenIdx, maxGenIdx)
	}
	if work.ttftCount > 0 {
		avg := int64(math.Round(float64(work.ttftSum) / float64(work.ttftCount)))
		work.detail.AvgFirstTokenMs = &avg
	} else {
		work.detail.AvgFirstTokenMs = nil
	}
	if work.durCount > 0 {
		avg := int64(math.Round(float64(work.durSum) / float64(work.durCount)))
		work.detail.AvgDurationMs = &avg
	} else {
		work.detail.AvgDurationMs = nil
	}
	if work.tpsCount > 0 {
		avg := math.Round((work.tpsSum/float64(work.tpsCount))*10) / 10
		work.detail.AvgTPS = &avg
	} else {
		work.detail.AvgTPS = nil
	}

	if hasSig {
		work.sig = sig
		storeSessionDBHUDCache(dbFile, work)
	}

	if len(work.detail.Rows) == 0 && work.detail.StepCount == 0 && work.detail.LiveStep == nil {
		return SessionDBHUDDetail{}, false
	}
	return cloneSessionDBHUDDetail(work.detail), true
}

// ReadSessionDBLiveStep 轻量读取会话物理库 steps 表尾部的实时活跃步骤（带 .db/.db-wal 签名缓存）。
func ReadSessionDBLiveStep(dbFile string) (*SessionDBLiveStep, bool) {
	ConversationFilesMu.RLock()
	defer ConversationFilesMu.RUnlock()

	updatedAtMs, ok := sessionDBModTimeMillis(dbFile)
	if !ok {
		return nil, false
	}
	sig, hasSig := sessionDBFileSignature(dbFile)
	if hasSig {
		sessionDBHUDMu.Lock()
		if hudCached, hit := sessionDBHUDCache[dbFile]; hit && hudCached.sig == sig {
			step := cloneSessionDBLiveStep(hudCached.detail.LiveStep)
			sessionDBHUDMu.Unlock()
			return step, step != nil
		}
		if stepCached, hit := sessionDBLiveStepCache[dbFile]; hit && stepCached.sig == sig {
			step := cloneSessionDBLiveStep(stepCached.liveStep)
			sessionDBHUDMu.Unlock()
			return step, step != nil
		}
		sessionDBHUDMu.Unlock()
	}

	db, err := openSessionDBReadOnly(dbFile)
	if err != nil {
		return nil, false
	}
	defer db.Close()

	liveStep := querySessionDBLiveStep(db, updatedAtMs)
	if hasSig {
		sessionDBHUDMu.Lock()
		if _, exists := sessionDBLiveStepCache[dbFile]; !exists && len(sessionDBLiveStepCache) >= maxSessionDBMetaCacheSize {
			for k := range sessionDBLiveStepCache {
				delete(sessionDBLiveStepCache, k)
				break
			}
		}
		sessionDBLiveStepCache[dbFile] = sessionDBLiveStepCacheEntry{
			sig:      sig,
			liveStep: cloneSessionDBLiveStep(liveStep),
		}
		sessionDBHUDMu.Unlock()
	}
	return liveStep, liveStep != nil
}

func cloneSessionDBLiveStep(src *SessionDBLiveStep) *SessionDBLiveStep {
	if src == nil {
		return nil
	}
	cp := *src
	return &cp
}

func cloneSessionDBHUDDetail(src SessionDBHUDDetail) SessionDBHUDDetail {
	out := src
	out.Rows = slices.Clone(src.Rows)
	if src.AvgFirstTokenMs != nil {
		v := *src.AvgFirstTokenMs
		out.AvgFirstTokenMs = &v
	}
	if src.AvgDurationMs != nil {
		v := *src.AvgDurationMs
		out.AvgDurationMs = &v
	}
	if src.AvgTPS != nil {
		v := *src.AvgTPS
		out.AvgTPS = &v
	}
	out.LiveStep = cloneSessionDBLiveStep(src.LiveStep)
	return out
}

func querySessionDBLiveStep(db *sql.DB, fallbackUpdatedMs int64) *SessionDBLiveStep {
	rows, err := db.Query("SELECT idx, step_type, status, metadata FROM steps ORDER BY idx DESC LIMIT 32")
	if err != nil {
		return nil
	}
	defer rows.Close()

	var candidate *SessionDBLiveStep
	sawLatestTurnBoundary := false
	for rows.Next() {
		var (
			idx      int64
			stepType int
			status   int
			meta     []byte
		)
		if err := rows.Scan(&idx, &stepType, &status, &meta); err != nil {
			continue
		}
		// 遇到用户输入(14)、模型生成(15)或上下文压缩(23)本轮边界
		if stepType == 14 || stepType == 15 || stepType == 23 {
			if !sawLatestTurnBoundary && (status == 1 || status == 2) && candidate == nil {
				toolName, target, startedMs, completedMs := extractStepMetadataLiveInfo(meta)
				if completedMs == 0 {
					if startedMs <= 0 {
						startedMs = fallbackUpdatedMs
					}
					turnStartedMs := extractStepMetadataCreatedMs(meta)
					if turnStartedMs <= 0 {
						turnStartedMs = startedMs
					}
					return &SessionDBLiveStep{
						StepIndex:       idx,
						StepType:        stepType,
						Status:          status,
						ToolName:        toolName,
						Target:          target,
						StartedAtMs:     startedMs,
						TurnStartedAtMs: turnStartedMs,
					}
				}
			}
			if candidate != nil && candidate.TurnStartedAtMs <= 0 {
				candidate.TurnStartedAtMs = extractStepMetadataCreatedMs(meta)
			}
			break
		}
		sawLatestTurnBoundary = true
		// 已经选中最高优先级 running/waiting(2/4) 步骤后，仅继续回溯寻找所属轮次边界的时间戳。
		if candidate != nil && (candidate.Status == 2 || candidate.Status == 4) {
			continue
		}
		if status != 1 && status != 2 && status != 4 {
			continue
		}
		toolName, target, startedMs, completedMs := extractStepMetadataLiveInfo(meta)
		if completedMs > 0 {
			continue
		}
		if startedMs <= 0 {
			startedMs = fallbackUpdatedMs
		}
		step := &SessionDBLiveStep{
			StepIndex:   idx,
			StepType:    stepType,
			Status:      status,
			ToolName:    toolName,
			Target:      target,
			StartedAtMs: startedMs,
		}
		if status == 2 || status == 4 || candidate == nil {
			candidate = step
		}
	}
	return candidate
}

func extractStepMetadataCreatedMs(meta []byte) int64 {
	if len(meta) == 0 {
		return 0
	}
	fields := readProtoFields(meta)
	if f1 := findProtoField(fields, 1, 2); f1 != nil && len(f1.bytes) > 0 {
		return parseProtoDurationMillis(f1.bytes)
	}
	return 0
}

func extractStepMetadataLiveInfo(meta []byte) (toolName, target string, startedMs, completedMs int64) {
	if len(meta) == 0 {
		return "", "", 0, 0
	}
	fields := readProtoFields(meta)
	var createdMs, queuedMs, execStartedMs int64
	if f1 := findProtoField(fields, 1, 2); f1 != nil && len(f1.bytes) > 0 {
		createdMs = parseProtoDurationMillis(f1.bytes)
	}
	if f6 := findProtoField(fields, 6, 2); f6 != nil && len(f6.bytes) > 0 {
		queuedMs = parseProtoDurationMillis(f6.bytes)
	}
	if f8 := findProtoField(fields, 8, 2); f8 != nil && len(f8.bytes) > 0 {
		completedMs = parseProtoDurationMillis(f8.bytes)
	}
	if f32 := findProtoField(fields, 32, 2); f32 != nil && len(f32.bytes) > 0 {
		execStartedMs = parseProtoDurationMillis(f32.bytes)
	}
	if f4 := findProtoField(fields, 4, 2); f4 != nil && len(f4.bytes) > 0 {
		subFields := readProtoFields(f4.bytes)
		if tf := findProtoField(subFields, 2, 2); tf != nil && len(tf.bytes) > 0 {
			toolName = strings.TrimSpace(string(tf.bytes))
		}
		if af := findProtoField(subFields, 3, 2); af != nil && len(af.bytes) > 0 && toolName != "" {
			target = extractLiveStepTarget(toolName, string(af.bytes))
		}
	}
	switch {
	case execStartedMs > 0:
		startedMs = execStartedMs
	case queuedMs > 0:
		startedMs = queuedMs
	default:
		startedMs = createdMs
	}
	return toolName, target, startedMs, completedMs
}

func extractLiveStepTarget(toolName, argsJSON string) string {
	cleanName := strings.ToLower(strings.TrimSpace(toolName))
	switch cleanName {
	case "replace_file_content", "write_to_file", "edit_file", "write_file", "view_file", "read_resource", "read_file":
	default:
		return ""
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil || len(args) == 0 {
		return ""
	}
	for _, key := range []string{"TargetFile", "target_file", "AbsolutePath", "absolute_path", "file_path", "path", "Path", "Uri", "uri", "file"} {
		raw, ok := args[key]
		if !ok || raw == nil {
			continue
		}
		s, ok := raw.(string)
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(strings.ReplaceAll(s, "\\", "/"))
		if trimmed == "" || strings.Contains(trimmed, "://") || strings.ContainsAny(trimmed, "?#") {
			continue
		}
		if base := filepath.Base(trimmed); base != "" && base != "." && base != "/" {
			return base
		}
	}
	return ""
}

func storeSessionDBHUDCache(dbFile string, entry sessionDBHUDCacheEntry) {
	sessionDBHUDMu.Lock()
	defer sessionDBHUDMu.Unlock()
	if _, exists := sessionDBHUDCache[dbFile]; !exists && len(sessionDBHUDCache) >= maxSessionDBHUDCacheSize {
		for k := range sessionDBHUDCache {
			delete(sessionDBHUDCache, k)
			break
		}
	}
	sessionDBHUDCache[dbFile] = entry
}

func extractGenMetadataRowStats(blob []byte) (totalTokens int64, contextTokens int64, modelID string) {
	row := extractGenMetadataRow(blob)
	return row.TotalTokens, row.ContextTokens, row.ModelID
}

func extractGenMetadataRow(blob []byte) SessionDBGenRow {
	var row SessionDBGenRow
	topFields := readProtoFields(blob)
	chatField := findProtoField(topFields, 1, 2)
	if chatField == nil || len(chatField.bytes) == 0 {
		return row
	}
	chatFields := readProtoFields(chatField.bytes)
	if rf := findProtoField(chatFields, 19, 2); rf != nil && len(rf.bytes) > 0 {
		row.ModelID = strings.TrimSpace(string(rf.bytes))
	} else if df := findProtoField(chatFields, 21, 2); df != nil && len(df.bytes) > 0 {
		row.ModelID = strings.TrimSpace(string(df.bytes))
	}
	if ttftField := findProtoField(chatFields, 11, 2); ttftField != nil && len(ttftField.bytes) > 0 {
		row.FirstTokenMs = parseProtoDurationMillis(ttftField.bytes)
	}
	if streamField := findProtoField(chatFields, 12, 2); streamField != nil && len(streamField.bytes) > 0 {
		row.StreamingDurationMs = parseProtoDurationMillis(streamField.bytes)
	}
	if row.FirstTokenMs > 0 || row.StreamingDurationMs > 0 {
		row.DurationMs = row.FirstTokenMs + row.StreamingDurationMs
	}
	usageField := findProtoField(chatFields, 4, 2)
	if usageField == nil || len(usageField.bytes) == 0 {
		return row
	}
	uFields := readProtoFields(usageField.bytes)
	readCount := func(num int) int64 {
		f := findProtoField(uFields, num, 0)
		if f == nil || f.varint > math.MaxInt64 {
			return 0
		}
		return int64(f.varint)
	}
	row.InputTokens = readCount(2)
	row.CacheWrite = readCount(4)
	row.CacheRead = readCount(5)
	row.Reasoning = readCount(9)
	if findProtoField(uFields, 10, 0) != nil {
		row.OutputText = readCount(10)
		row.OutputTotal = row.OutputText + row.Reasoning
	} else {
		row.OutputTotal = readCount(3)
		if row.OutputTotal >= row.Reasoning {
			row.OutputText = row.OutputTotal - row.Reasoning
		} else {
			row.OutputTotal = row.Reasoning
		}
	}
	for _, v := range []int64{row.InputTokens, row.CacheWrite, row.CacheRead, row.OutputTotal} {
		if v > 0 && v <= math.MaxInt64-row.TotalTokens {
			row.TotalTokens += v
		}
	}
	for _, v := range []int64{row.InputTokens, row.CacheWrite, row.CacheRead, row.OutputText} {
		if v > 0 && v <= math.MaxInt64-row.ContextTokens {
			row.ContextTokens += v
		}
	}
	if row.StreamingDurationMs >= minSessionDBStreamTPSMs && row.OutputTotal > 0 {
		tps := float64(row.OutputTotal) / (float64(row.StreamingDurationMs) / 1000.0)
		if !math.IsNaN(tps) && !math.IsInf(tps, 0) && tps > 0 && tps <= maxSessionDBPlausibleTPS {
			row.TokensPerSecond = math.Round(tps*10) / 10
		}
	}
	return row
}

func parseProtoDurationMillis(blob []byte) int64 {
	fields := readProtoFields(blob)
	var secs, nanos int64
	if sf := findProtoField(fields, 1, 0); sf != nil && sf.varint <= math.MaxInt64 {
		secs = int64(sf.varint)
	}
	if nf := findProtoField(fields, 2, 0); nf != nil && nf.varint <= math.MaxInt64 {
		nanos = int64(nf.varint)
	}
	if secs < 0 || nanos < 0 || secs > math.MaxInt64/1000 {
		return 0
	}
	ms := secs*1000 + nanos/1_000_000
	if ms < 0 {
		return 0
	}
	return ms
}
