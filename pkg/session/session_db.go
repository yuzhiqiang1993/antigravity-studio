package session

import (
	"database/sql"
	"math"
	"os"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type sessionDBMetaCacheEntry struct {
	sig            int64
	stepCount      int
	modelCallCount int
	hasStepCount   bool
	workspace      string
	hasWorkspace   bool
	tokenStats     SessionDBTokenStats
	tokens         tokenScope
}

// 完整统计包含末轮信息，反过来不能用末轮读数代替累计用量。
type tokenScope uint8

const (
	latestContext tokenScope = 1 << iota
	latestModel
	totalTokens
	allTokens = latestContext | latestModel | totalTokens
)

// SessionDBTokenStats 会话级 sqlite gen_metadata 汇总结果
type SessionDBTokenStats struct {
	TotalTokens   int64
	ContextTokens int64
	LastModelID   string
}

// SessionDBGenRow 单条 gen_metadata 行的解码结果。
type SessionDBGenRow struct {
	ModelID             string
	InputTokens         int64
	CacheWrite          int64
	CacheRead           int64
	Reasoning           int64
	OutputText          int64
	OutputTotal         int64
	TotalTokens         int64
	ContextTokens       int64
	FirstTokenMs        int64
	StreamingDurationMs int64
	DurationMs          int64
	TokensPerSecond     float64
}

type sessionDBSigCacheEntry struct {
	dbMtimeNano  int64
	dbSize       int64
	walMtimeNano int64
	walSize      int64
	sig          int64
}

const (
	maxSessionDBMetaCacheSize     = 16384
	maxSessionDBLiveStepCacheSize = 2048
)

type sessionCacheEntry interface {
	sessionDBMetaCacheEntry | sessionDBSigCacheEntry | sessionDBLiveStepCacheEntry | time.Time | transcriptMetaCacheEntry
}

func evictCacheFraction[V sessionCacheEntry](cache map[string]V, maxEntries int) {
	if len(cache) < maxEntries {
		return
	}
	evictCount := max(1, len(cache)/8)
	for k := range cache {
		delete(cache, k)
		evictCount--
		if evictCount <= 0 {
			break
		}
	}
}

// 会话级 sqlite 读取。
//
// 每个会话的权威物理载体是 `conversations/<id>.db`：
//   - `trajectory_metadata_blob` 保存工作区 URI；
//   - `steps` 表按 `step_type = 14` 统计真实交互步数。

// SessionDBMetadata 单次连接聚合读取的会话数据库元数据。
type SessionDBMetadata struct {
	StepCount      int
	ModelCallCount int
	Workspace      string
	TokenStats     SessionDBTokenStats
}

// ReadSessionDBMetadata 使用单个只读数据库连接按需聚合读取步数、工作区与 Token 统计，
// 避免在目录扫描时对同一物理 .db 文件多次 open/close。
func (r *Reader) ReadSessionDBMetadata(dbFile string, needStepCount, needWorkspace, needTokens bool) SessionDBMetadata {
	var scope tokenScope
	if needTokens {
		scope = allTokens
	}
	return r.readSessionDBMetadata(dbFile, needStepCount, needWorkspace, scope)
}

// ReadSessionDBLatestUsage 只补读最近的上下文用量和型号，两者可能来自不同记录。
func (r *Reader) ReadSessionDBLatestUsage(dbFile string, needContext, needModel bool) (int64, string) {
	var scope tokenScope
	if needContext {
		scope |= latestContext
	}
	if needModel {
		scope |= latestModel
	}
	stats := r.readSessionDBMetadata(dbFile, false, false, scope).TokenStats
	return stats.ContextTokens, stats.LastModelID
}

func (r *Reader) readSessionDBMetadata(dbFile string, needStepCount, needWorkspace bool, scope tokenScope) SessionDBMetadata {
	var result SessionDBMetadata
	needTokens := scope != 0
	if !needStepCount && !needWorkspace && !needTokens {
		return result
	}

	r.Files.RLock()
	defer r.Files.RUnlock()

	info, err := os.Stat(dbFile)
	if err != nil || info.IsDir() {
		return result
	}

	sig, _, _, _, hasSig := r.sessionDBFileMetaFromInfo(dbFile, info)
	updated := sessionDBMetaCacheEntry{sig: sig}
	if hasSig {
		r.sessionDBMetaMu.Lock()
		entry, hit := r.sessionDBMetaCache[dbFile]
		r.sessionDBMetaMu.Unlock()
		if hit && entry.sig == sig {
			updated = entry
			if needStepCount && entry.hasStepCount {
				result.StepCount = entry.stepCount
				result.ModelCallCount = entry.modelCallCount
				needStepCount = false
			}
			if needWorkspace && entry.hasWorkspace {
				result.Workspace = entry.workspace
				needWorkspace = false
			}
			if needTokens && entry.tokens&scope == scope {
				result.TokenStats = entry.tokenStats
				needTokens = false
			}
		}
		if needTokens {
			if stats, ok := r.lookupSessionDBHUDTokenStats(dbFile, sig); ok {
				result.TokenStats = stats
				updated.tokenStats = stats
				updated.tokens = allTokens
				needTokens = false
			}
		}
	}

	if !needStepCount && !needWorkspace && !needTokens {
		return result
	}

	db, err := OpenReadOnlySQLite(dbFile)
	if err != nil {
		return result
	}
	defer db.Close()

	if needStepCount {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM steps WHERE step_type = 14").Scan(&count); err == nil {
			result.StepCount = count
			updated.stepCount = count
			updated.hasStepCount = true
		}
		var calls int
		if err := db.QueryRow("SELECT COUNT(*) FROM gen_metadata WHERE data IS NOT NULL").Scan(&calls); err == nil {
			result.ModelCallCount = calls
			updated.modelCallCount = calls
			updated.hasStepCount = true
		}
	}
	if needWorkspace {
		var blob []byte
		if err := db.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main' LIMIT 1").Scan(&blob); err == nil && len(blob) > 0 {
			result.Workspace = parseWorkspaceFromBlob(blob)
			updated.workspace = result.Workspace
			updated.hasWorkspace = true
		}
	}
	if needTokens && hasSig {
		if stats, ok := querySessionDBTokenStats(db, scope); ok {
			result.TokenStats = stats
			updated.tokenStats = stats
			updated.tokens = scope
		}
	}
	if hasSig && (updated.hasStepCount || updated.hasWorkspace || updated.tokens != 0) {
		r.storeSessionDBMetaCache(dbFile, updated)
	}
	return result
}

func parseWorkspaceFromBlob(blob []byte) string {
	fields := readProtoFields(blob)
	if field := model.FindProtoField(fields, 7, model.WireLengthDelim); field != nil && field.Bytes != nil {
		return SanitizeWorkspacePath(string(field.Bytes))
	}
	if field := model.FindProtoField(fields, 1, model.WireLengthDelim); field != nil && field.Bytes != nil {
		subFields := readProtoFields(field.Bytes)
		for _, number := range []int{1, 2} {
			if sub := model.FindProtoField(subFields, number, model.WireLengthDelim); sub != nil && sub.Bytes != nil {
				return SanitizeWorkspacePath(string(sub.Bytes))
			}
		}
	}
	return ""
}

func querySessionDBTokenStats(db *sql.DB, scope tokenScope) (SessionDBTokenStats, bool) {
	rows, err := db.Query("SELECT data FROM gen_metadata WHERE data IS NOT NULL ORDER BY idx DESC")
	if err != nil {
		return SessionDBTokenStats{}, false
	}
	defer rows.Close()

	var total, lastContext int64
	var lastModel string
	for rows.Next() {
		var blob sql.RawBytes
		if err := rows.Scan(&blob); err != nil || len(blob) == 0 {
			continue
		}
		rowTokens, rowContext, rowModel := extractGenMetadataRowStats(blob)
		if scope&totalTokens != 0 && rowTokens > 0 && rowTokens <= math.MaxInt64-total {
			total += rowTokens
		}
		if scope&latestContext != 0 && rowContext > 0 {
			lastContext = rowContext
			scope &^= latestContext
		}
		if scope&latestModel != 0 && rowModel != "" {
			lastModel = rowModel
			scope &^= latestModel
		}
		if scope == 0 {
			break
		}
	}
	if rows.Err() != nil {
		return SessionDBTokenStats{}, false
	}
	return SessionDBTokenStats{
		TotalTokens:   total,
		ContextTokens: lastContext,
		LastModelID:   lastModel,
	}, true
}

func (r *Reader) storeSessionDBMetaCache(dbFile string, entry sessionDBMetaCacheEntry) {
	r.sessionDBMetaMu.Lock()
	defer r.sessionDBMetaMu.Unlock()
	if _, exists := r.sessionDBMetaCache[dbFile]; !exists {
		evictCacheFraction(r.sessionDBMetaCache, maxSessionDBMetaCacheSize)
	}
	r.sessionDBMetaCache[dbFile] = entry
}

// ReadSessionDBWorkspace 从会话级 sqlite 的 trajectory_metadata_blob 提取工作区路径（复用元数据签名缓存）。
func (r *Reader) ReadSessionDBWorkspace(dbFile string) string {
	return r.ReadSessionDBMetadata(dbFile, false, true, false).Workspace
}

// ReadSessionDBTokenStats 汇总会话级 sqlite gen_metadata 中的累计 Token、末轮上下文 Token 水位与最近模型。
func (r *Reader) ReadSessionDBTokenStats(dbFile string) SessionDBTokenStats {
	return r.ReadSessionDBMetadata(dbFile, false, false, true).TokenStats
}

// SessionDBModTimeMillis 返回会话物理库（含 -wal）的最新修改时间毫秒值。
func SessionDBModTimeMillis(dbFile string) (int64, bool) {
	info, err := os.Stat(dbFile)
	if err != nil || info.IsDir() || info.Size() <= 0 {
		return 0, false
	}
	updatedAtMs, _, _ := sessionDBWALMeta(dbFile, info)
	return updatedAtMs, true
}

func sessionDBWALMeta(dbFile string, info os.FileInfo) (updatedAtMs, walMtime, walSize int64) {
	updatedAtMs = info.ModTime().UnixMilli()
	if walInfo, err := os.Stat(dbFile + "-wal"); err == nil && !walInfo.IsDir() {
		updatedAtMs = max(updatedAtMs, walInfo.ModTime().UnixMilli())
		walMtime = walInfo.ModTime().UnixNano()
		walSize = walInfo.Size()
	}
	return updatedAtMs, walMtime, walSize
}

// sessionDBFileMetaWithSize 一次取得主库与 WAL 的签名、修改时间和体积，供 HUD 与步骤缓存判断冷却。
func (r *Reader) sessionDBFileMetaWithSize(dbFile string) (sig, updatedAtMs, dbSize, walSize int64, ok bool) {
	info, err := os.Stat(dbFile)
	if err != nil || info.IsDir() {
		return 0, 0, 0, 0, false
	}
	return r.sessionDBFileMetaFromInfo(dbFile, info)
}

func (r *Reader) sessionDBFileMetaFromInfo(dbFile string, info os.FileInfo) (sig, updatedAtMs, dbSize, walSize int64, ok bool) {
	if info.Size() <= 0 {
		return 0, 0, 0, 0, false
	}
	dbMtime := info.ModTime().UnixNano()
	dbSize = info.Size()
	updatedAtMs, walMtime, walSize := sessionDBWALMeta(dbFile, info)

	r.sessionDBSigMu.Lock()
	if cached, hit := r.sessionDBSigCache[dbFile]; hit &&
		cached.dbMtimeNano == dbMtime && cached.dbSize == dbSize &&
		cached.walMtimeNano == walMtime && cached.walSize == walSize {
		r.sessionDBSigMu.Unlock()
		return cached.sig, updatedAtMs, dbSize, walSize, true
	}
	r.sessionDBSigMu.Unlock()

	sig = (int64(17)*31+dbMtime)*31 + dbSize
	if f, openErr := os.Open(dbFile); openErr == nil {
		var hdr [4]byte
		if n, readErr := f.ReadAt(hdr[:], 24); readErr == nil && n == 4 {
			changeCounter := int64(uint32(hdr[0])<<24 | uint32(hdr[1])<<16 | uint32(hdr[2])<<8 | uint32(hdr[3]))
			sig = sig*31 + changeCounter
		}
		_ = f.Close()
	}
	if walMtime != 0 || walSize != 0 {
		sig = (sig*31+walMtime)*31 + walSize
	} else {
		sig = sig * 31 * 31
	}

	r.sessionDBSigMu.Lock()
	if _, exists := r.sessionDBSigCache[dbFile]; !exists {
		evictCacheFraction(r.sessionDBSigCache, maxSessionDBMetaCacheSize)
	}
	r.sessionDBSigCache[dbFile] = sessionDBSigCacheEntry{
		dbMtimeNano: dbMtime, dbSize: dbSize,
		walMtimeNano: walMtime, walSize: walSize,
		sig: sig,
	}
	r.sessionDBSigMu.Unlock()
	return sig, updatedAtMs, dbSize, walSize, true
}
