package session

import (
	"database/sql"
	"math"
	"os"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	_ "modernc.org/sqlite"
)

// ConversationFilesMu 协调 Studio 内的会话数据库访问与物理删除，不约束宿主进程。
var ConversationFilesMu sync.RWMutex

type sessionDBMetaCacheEntry struct {
	sig            int64
	stepCount      int
	modelCallCount int
	hasStepCount   bool
	workspace      string
	hasWorkspace   bool
	tokenStats     SessionDBTokenStats
	hasTokenStats  bool
}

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

var (
	sessionDBMetaMu    sync.Mutex
	sessionDBMetaCache = make(map[string]sessionDBMetaCacheEntry)
	sessionDBSigMu     sync.Mutex
	sessionDBSigCache  = make(map[string]sessionDBSigCacheEntry)
)

const (
	maxSessionDBMetaCacheSize     = 16384
	maxSessionDBLiveStepCacheSize = 2048
)

func evictCacheFraction[K comparable, V any](cache map[K]V, maxEntries int) {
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
func ReadSessionDBMetadata(dbFile string, needStepCount, needWorkspace, needTokens bool) SessionDBMetadata {
	var result SessionDBMetadata
	if !needStepCount && !needWorkspace && !needTokens {
		return result
	}

	ConversationFilesMu.RLock()
	defer ConversationFilesMu.RUnlock()

	info, err := os.Stat(dbFile)
	if err != nil || info.IsDir() {
		return result
	}

	sig, _, _, _, hasSig := sessionDBFileMetaFromInfo(dbFile, info)
	updated := sessionDBMetaCacheEntry{sig: sig}
	if hasSig {
		sessionDBMetaMu.Lock()
		entry, hit := sessionDBMetaCache[dbFile]
		sessionDBMetaMu.Unlock()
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
			if needTokens && entry.hasTokenStats {
				result.TokenStats = entry.tokenStats
				needTokens = false
			}
		}
		if needTokens {
			if stats, ok := lookupSessionDBHUDTokenStats(dbFile, sig); ok {
				result.TokenStats = stats
				updated.tokenStats = stats
				updated.hasTokenStats = true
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
		if stats, ok := querySessionDBTokenStats(db); ok {
			result.TokenStats = stats
			updated.tokenStats = stats
			updated.hasTokenStats = true
		}
	}
	if hasSig && (updated.hasStepCount || updated.hasWorkspace || updated.hasTokenStats) {
		storeSessionDBMetaCache(dbFile, updated)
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

func querySessionDBTokenStats(db *sql.DB) (SessionDBTokenStats, bool) {
	rows, err := db.Query("SELECT data FROM gen_metadata WHERE data IS NOT NULL ORDER BY idx ASC")
	if err != nil {
		return SessionDBTokenStats{}, false
	}
	defer rows.Close()

	var total, lastContext int64
	var lastModel string
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil || len(blob) == 0 {
			continue
		}
		rowTokens, rowContext, rowModel := extractGenMetadataRowStats(blob)
		if rowTokens > 0 && rowTokens <= math.MaxInt64-total {
			total += rowTokens
		}
		if rowContext > 0 {
			lastContext = rowContext
		}
		if rowModel != "" {
			lastModel = rowModel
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

func storeSessionDBMetaCache(dbFile string, entry sessionDBMetaCacheEntry) {
	sessionDBMetaMu.Lock()
	defer sessionDBMetaMu.Unlock()
	if _, exists := sessionDBMetaCache[dbFile]; !exists {
		evictCacheFraction(sessionDBMetaCache, maxSessionDBMetaCacheSize)
	}
	sessionDBMetaCache[dbFile] = entry
}

// ReadSessionDBWorkspace 从会话级 sqlite 的 trajectory_metadata_blob 提取工作区路径（复用元数据签名缓存）。
func ReadSessionDBWorkspace(dbFile string) string {
	return ReadSessionDBMetadata(dbFile, false, true, false).Workspace
}

// ReadSessionDBTotalTokens 汇总会话级 sqlite gen_metadata 中的累计 Token（含 .db/.db-wal 签名缓存）。
func ReadSessionDBTotalTokens(dbFile string) int64 {
	return ReadSessionDBTokenStats(dbFile).TotalTokens
}

// ReadSessionDBTokenStats 汇总会话级 sqlite gen_metadata 中的累计 Token、末轮上下文 Token 水位与最近模型。
func ReadSessionDBTokenStats(dbFile string) SessionDBTokenStats {
	return ReadSessionDBMetadata(dbFile, false, false, true).TokenStats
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

// sessionDBFileMeta 单次 stat 同时返回 .db/.db-wal 的内容签名、最新修改时间毫秒值与 WAL 体积，
// 供会话 HUD 与活步骤缓存避免重复 stat 及按 WAL 体积实施冷却节流。
func sessionDBFileMeta(dbFile string) (sig int64, updatedAtMs int64, walSize int64, ok bool) {
	sig, updatedAtMs, _, walSize, ok = sessionDBFileMetaWithSize(dbFile)
	return sig, updatedAtMs, walSize, ok
}

// sessionDBFileMetaWithSize 在 sessionDBFileMeta 基础上额外返回主 .db 文件体积，供大库体积感知冷却使用。
func sessionDBFileMetaWithSize(dbFile string) (sig, updatedAtMs, dbSize, walSize int64, ok bool) {
	info, err := os.Stat(dbFile)
	if err != nil || info.IsDir() {
		return 0, 0, 0, 0, false
	}
	return sessionDBFileMetaFromInfo(dbFile, info)
}

func sessionDBFileMetaFromInfo(dbFile string, info os.FileInfo) (sig, updatedAtMs, dbSize, walSize int64, ok bool) {
	if info.Size() <= 0 {
		return 0, 0, 0, 0, false
	}
	dbMtime := info.ModTime().UnixNano()
	dbSize = info.Size()
	updatedAtMs, walMtime, walSize := sessionDBWALMeta(dbFile, info)

	sessionDBSigMu.Lock()
	if cached, hit := sessionDBSigCache[dbFile]; hit &&
		cached.dbMtimeNano == dbMtime && cached.dbSize == dbSize &&
		cached.walMtimeNano == walMtime && cached.walSize == walSize {
		sessionDBSigMu.Unlock()
		return cached.sig, updatedAtMs, dbSize, walSize, true
	}
	sessionDBSigMu.Unlock()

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

	sessionDBSigMu.Lock()
	if _, exists := sessionDBSigCache[dbFile]; !exists {
		evictCacheFraction(sessionDBSigCache, maxSessionDBMetaCacheSize)
	}
	sessionDBSigCache[dbFile] = sessionDBSigCacheEntry{
		dbMtimeNano: dbMtime, dbSize: dbSize,
		walMtimeNano: walMtime, walSize: walSize,
		sig: sig,
	}
	sessionDBSigMu.Unlock()
	return sig, updatedAtMs, dbSize, walSize, true
}
