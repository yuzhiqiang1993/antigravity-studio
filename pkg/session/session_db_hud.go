package session

import (
	"database/sql"
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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
	BackgroundTasks   []SessionDBBackgroundTask
}

// ReadSessionDBHUDDetail 在单一只读连接内读取会话物理库的生成明细、步数与文件更新时间戳，
// 结合 .db/.db-wal 签名、gen_metadata.idx 增量游标、大 WAL 冷却与并发合并避免重复冷开大 WAL，
// 供 Composer HUD 在没有 Gateway 活动日志时精准回放本会话真实用量与生成耗时。
func ReadSessionDBHUDDetail(dbFile string) (SessionDBHUDDetail, bool) {
	ConversationFilesMu.RLock()
	defer ConversationFilesMu.RUnlock()

	sig, updatedAtMs, dbSize, walSize, ok := sessionDBFileMetaWithSize(dbFile)
	if !ok {
		return SessionDBHUDDetail{}, false
	}
	now := sessionDBNowFunc()

	sessionDBHUDMu.Lock()
	cached, hasCached := sessionDBHUDCache[dbFile]
	// 活步骤轮询可以更新自己的缓存，但不能延长 HUD 用量快照的寿命。
	if hasCached && (cached.sig == sig || now.Sub(cached.checkedAt) < sessionDBCooldown(dbSize, walSize)) {
		detail := cloneSessionDBHUDDetail(cached.detail)
		detail.UpdatedAtMs = updatedAtMs
		if cached.sig != sig {
			if liveCached, hasLive := sessionDBLiveStepCache[dbFile]; hasLive && liveCached.checkedAt.After(cached.checkedAt) {
				detail.LiveStep = cloneSessionDBLiveStep(liveCached.liveStep)
				detail.BackgroundTasks = cloneSessionDBBackgroundTasks(liveCached.bgTasks)
			}
		}
		sessionDBHUDMu.Unlock()
		if !hasSessionDBHUDContent(detail) {
			return SessionDBHUDDetail{}, false
		}
		return detail, true
	}
	if flight := sessionDBHUDFlights[dbFile]; flight != nil {
		sessionDBHUDMu.Unlock()
		<-flight.done
		if !flight.ok {
			return SessionDBHUDDetail{}, false
		}
		return cloneSessionDBHUDDetail(flight.detail), true
	}
	flight := &sessionDBHUDFlight{done: make(chan struct{})}
	sessionDBHUDFlights[dbFile] = flight
	sessionDBHUDMu.Unlock()

	var (
		detail  SessionDBHUDDetail
		present bool
	)
	defer func() {
		sessionDBHUDMu.Lock()
		flight.detail = cloneSessionDBHUDDetail(detail)
		flight.ok = present
		if sessionDBHUDFlights[dbFile] == flight {
			delete(sessionDBHUDFlights, dbFile)
		}
		sessionDBHUDMu.Unlock()
		close(flight.done)
	}()

	detail, present = readSessionDBHUDDetailFromDisk(dbFile, sig, updatedAtMs, cached, hasCached)
	return detail, present
}

func readSessionDBHUDDetailFromDisk(
	dbFile string,
	sig int64,
	updatedAtMs int64,
	cached sessionDBHUDCacheEntry,
	hasCached bool,
) (SessionDBHUDDetail, bool) {
	cachedFallback := func() (SessionDBHUDDetail, bool) {
		if !hasCached {
			return SessionDBHUDDetail{}, false
		}
		return cloneSessionDBHUDDetail(cached.detail), hasSessionDBHUDContent(cached.detail)
	}

	db, err := OpenReadOnlySQLite(dbFile)
	if err != nil {
		return cachedFallback()
	}
	defer db.Close()

	var maxGenIdx int64 = -1
	// 仅查询主键 MAX(idx) 走 O(log N) B-Tree 尾端查找；避免混入 COUNT(*) 触发整表扫描。
	metaErr := db.QueryRow("SELECT COALESCE(MAX(idx), -1) FROM gen_metadata").Scan(&maxGenIdx)
	if metaErr != nil && hasCached {
		return cachedFallback()
	}

	incremental := hasCached && metaErr == nil && maxGenIdx >= cached.lastGenIdx
	var work sessionDBHUDCacheEntry
	if incremental {
		work = cached
		work.detail = cloneSessionDBHUDDetail(cached.detail)
		work.detail.UpdatedAtMs = updatedAtMs
	} else {
		work = sessionDBHUDCacheEntry{
			lastGenIdx:  -1,
			lastStepIdx: -1,
			detail: SessionDBHUDDetail{
				UpdatedAtMs: updatedAtMs,
			},
		}
	}

	var maxStepIdx int64 = -1
	stepMaxErr := db.QueryRow("SELECT COALESCE(MAX(idx), -1) FROM steps").Scan(&maxStepIdx)
	switch {
	case incremental && stepMaxErr == nil && cached.lastStepIdx >= 0 && maxStepIdx == cached.lastStepIdx:
		// steps 表未新增行，直接沿用已缓存步数。
	case incremental && stepMaxErr == nil && cached.lastStepIdx >= 0 && maxStepIdx > cached.lastStepIdx:
		var delta int
		if err := db.QueryRow("SELECT COUNT(*) FROM steps WHERE idx > ? AND +step_type = 14", cached.lastStepIdx).Scan(&delta); err == nil {
			work.detail.StepCount += delta
			work.lastStepIdx = maxStepIdx
		}
	default:
		var stepCount int
		if err := db.QueryRow("SELECT COUNT(*) FROM steps WHERE step_type = 14").Scan(&stepCount); err == nil {
			work.detail.StepCount = stepCount
			if stepMaxErr == nil {
				work.lastStepIdx = maxStepIdx
			}
		}
	}
	work.detail.LiveStep = querySessionDBLiveStep(db, updatedAtMs)
	work.detail.BackgroundTasks = querySessionDBBackgroundTasks(db, updatedAtMs)

	var (
		rows     *sql.Rows
		queryErr error
	)
	if incremental && maxGenIdx == work.lastGenIdx {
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
		work.readGenerationRows(rows)
		if rows.Err() != nil && hasCached {
			return cachedFallback()
		}
	}

	if metaErr == nil {
		work.lastGenIdx = max(work.lastGenIdx, maxGenIdx)
	}
	work.updateAverages()

	work.sig = sig
	storeSessionDBHUDCache(dbFile, work, sessionDBNowFunc(), true)

	if !hasSessionDBHUDContent(work.detail) {
		return SessionDBHUDDetail{}, false
	}
	return cloneSessionDBHUDDetail(work.detail), true
}

func (work *sessionDBHUDCacheEntry) readGenerationRows(rows *sql.Rows) {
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
	}
}

func (work *sessionDBHUDCacheEntry) updateAverages() {
	work.detail.AvgFirstTokenMs = model.MeanDurationMs(work.ttftSum, work.ttftCount)
	work.detail.AvgDurationMs = model.MeanDurationMs(work.durSum, work.durCount)
	var tpsSamples []float64
	for _, r := range work.detail.Rows {
		if r.TokensPerSecond > 0 {
			tpsSamples = append(tpsSamples, r.TokensPerSecond)
		}
	}
	work.detail.AvgTPS = model.SessionMedianTPS(tpsSamples)
}

// ReadSessionDBLiveStep 轻量读取会话物理库 steps 表尾部的实时活跃步骤（带 .db/.db-wal 签名缓存）。
func ReadSessionDBLiveStep(dbFile string) (*SessionDBLiveStep, bool) {
	return loadSessionDBLiveView(dbFile,
		func(entry sessionDBHUDCacheEntry) (*SessionDBLiveStep, bool) {
			step := cloneSessionDBLiveStep(entry.detail.LiveStep)
			return step, step != nil
		},
		func(entry sessionDBLiveStepCacheEntry) (*SessionDBLiveStep, bool) {
			step := cloneSessionDBLiveStep(entry.liveStep)
			return step, step != nil
		},
		func(liveStep *SessionDBLiveStep, _ []SessionDBBackgroundTask) (*SessionDBLiveStep, bool) {
			return liveStep, liveStep != nil
		},
	)
}

// loadSessionDBLiveView 共用活步骤与后台任务的签名缓存、大 WAL 冷却、并发合并、只读打开和回填。
// 缓存命中时由调用方决定克隆哪一份；未命中时一次查询同时回填两份。
func loadSessionDBLiveView[T any](
	dbFile string,
	fromHUD func(sessionDBHUDCacheEntry) (T, bool),
	fromStep func(sessionDBLiveStepCacheEntry) (T, bool),
	fromQuery func(*SessionDBLiveStep, []SessionDBBackgroundTask) (T, bool),
) (T, bool) {
	var zero T
	ConversationFilesMu.RLock()
	defer ConversationFilesMu.RUnlock()

	sig, updatedAtMs, dbSize, walSize, ok := sessionDBFileMetaWithSize(dbFile)
	if !ok {
		return zero, false
	}
	now := sessionDBNowFunc()

	sessionDBHUDMu.Lock()
	hudCached, hasHUD := sessionDBHUDCache[dbFile]
	if hasHUD && hudCached.sig == sig {
		value, present := fromHUD(hudCached)
		sessionDBHUDMu.Unlock()
		return value, present
	}
	stepCached, hasStep := sessionDBLiveStepCache[dbFile]
	if hasStep && stepCached.sig == sig {
		value, present := fromStep(stepCached)
		sessionDBHUDMu.Unlock()
		return value, present
	}
	if isWithinSessionDBCooldownLocked(dbFile, dbSize, walSize, now) {
		switch {
		case hasStep && (!hasHUD || !hudCached.checkedAt.After(stepCached.checkedAt)):
			value, present := fromStep(stepCached)
			sessionDBHUDMu.Unlock()
			return value, present
		case hasHUD:
			value, present := fromHUD(hudCached)
			sessionDBHUDMu.Unlock()
			return value, present
		}
	}
	if flight := sessionDBLiveFlights[dbFile]; flight != nil {
		sessionDBHUDMu.Unlock()
		<-flight.done
		if !flight.ok {
			return zero, false
		}
		return fromQuery(cloneSessionDBLiveStep(flight.liveStep), cloneSessionDBBackgroundTasks(flight.bgTasks))
	}
	flight := &sessionDBLiveFlight{done: make(chan struct{})}
	sessionDBLiveFlights[dbFile] = flight
	sessionDBHUDMu.Unlock()

	var (
		liveStep *SessionDBLiveStep
		bgTasks  []SessionDBBackgroundTask
		opened   bool
	)
	defer func() {
		sessionDBHUDMu.Lock()
		flight.liveStep = cloneSessionDBLiveStep(liveStep)
		flight.bgTasks = cloneSessionDBBackgroundTasks(bgTasks)
		flight.ok = opened
		if sessionDBLiveFlights[dbFile] == flight {
			delete(sessionDBLiveFlights, dbFile)
		}
		sessionDBHUDMu.Unlock()
		close(flight.done)
	}()

	if db, err := OpenReadOnlySQLite(dbFile); err == nil {
		liveStep = querySessionDBLiveStep(db, updatedAtMs)
		bgTasks = querySessionDBBackgroundTasks(db, updatedAtMs)
		_ = db.Close()
		opened = true
		storeSessionDBLiveStepCache(dbFile, sig, sessionDBNowFunc(), true, liveStep, bgTasks)
	}

	if !opened {
		return zero, false
	}
	return fromQuery(liveStep, bgTasks)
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
	out.BackgroundTasks = cloneSessionDBBackgroundTasks(src.BackgroundTasks)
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
		// 遇到用户输入(14)、模型生成(15)或上下文压缩(23)本轮边界；
		// 宿主模型流式生成(15)运行期写入 status=8 (GENERATING)，工具/排队步骤写入 1/2。
		if stepType == 14 || stepType == 15 || stepType == 23 {
			isActiveBoundary := status == 1 || status == 2 || (stepType == 15 && status == 8)
			if !sawLatestTurnBoundary && isActiveBoundary && candidate == nil {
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
	if f1 := model.FindProtoField(fields, 1, model.WireLengthDelim); f1 != nil && len(f1.Bytes) > 0 {
		return parseProtoDurationMillis(f1.Bytes)
	}
	return 0
}

func extractStepMetadataLiveInfo(meta []byte) (toolName, target string, startedMs, completedMs int64) {
	if len(meta) == 0 {
		return "", "", 0, 0
	}
	fields := readProtoFields(meta)
	var createdMs, queuedMs, execStartedMs int64
	if f1 := model.FindProtoField(fields, 1, model.WireLengthDelim); f1 != nil && len(f1.Bytes) > 0 {
		createdMs = parseProtoDurationMillis(f1.Bytes)
	}
	if f6 := model.FindProtoField(fields, 6, model.WireLengthDelim); f6 != nil && len(f6.Bytes) > 0 {
		queuedMs = parseProtoDurationMillis(f6.Bytes)
	}
	if f8 := model.FindProtoField(fields, 8, model.WireLengthDelim); f8 != nil && len(f8.Bytes) > 0 {
		completedMs = parseProtoDurationMillis(f8.Bytes)
	}
	if f32 := model.FindProtoField(fields, 32, model.WireLengthDelim); f32 != nil && len(f32.Bytes) > 0 {
		execStartedMs = parseProtoDurationMillis(f32.Bytes)
	}
	if f4 := model.FindProtoField(fields, 4, model.WireLengthDelim); f4 != nil && len(f4.Bytes) > 0 {
		subFields := readProtoFields(f4.Bytes)
		if tf := model.FindProtoField(subFields, 2, model.WireLengthDelim); tf != nil && len(tf.Bytes) > 0 {
			toolName = strings.TrimSpace(string(tf.Bytes))
		}
		if af := model.FindProtoField(subFields, 3, model.WireLengthDelim); af != nil && len(af.Bytes) > 0 && toolName != "" {
			target = extractLiveStepTarget(toolName, string(af.Bytes))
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

func parseProtoDurationMillis(blob []byte) int64 {
	fields := readProtoFields(blob)
	var secs, nanos int64
	if sf := model.FindProtoField(fields, 1, model.WireVarint); sf != nil && sf.Varint <= math.MaxInt64 {
		secs = int64(sf.Varint)
	}
	if nf := model.FindProtoField(fields, 2, model.WireVarint); nf != nil && nf.Varint <= math.MaxInt64 {
		nanos = int64(nf.Varint)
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
