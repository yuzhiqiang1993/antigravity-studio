package session

import (
	"database/sql"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

// ConversationFilesMu 协调 Studio 内的会话数据库访问与物理删除，不约束宿主进程。
var ConversationFilesMu sync.RWMutex

type sessionDBTokenCacheEntry struct {
	sig           int64
	tokens        int64
	contextTokens int64
	lastModelID   string
}

// SessionDBTokenStats 会话级 sqlite gen_metadata 汇总结果
type SessionDBTokenStats struct {
	TotalTokens   int64
	ContextTokens int64
	LastModelID   string
}

var (
	sessionDBTokensMu    sync.Mutex
	sessionDBTokensCache = make(map[string]sessionDBTokenCacheEntry)
)

const maxSessionDBTokensCacheSize = 256

// 会话级 sqlite 读取（1:1 对齐 CMP `IdeSessionStorageHelper`）。
//
// 每个会话的权威物理载体是 `conversations/<id>.db`：
//   - `trajectory_metadata_blob` 保存工作区 URI；
//   - `steps` 表按 `step_type = 14` 统计真实交互步数。

// SessionDBMetadata 单次连接聚合读取的会话数据库元数据。
type SessionDBMetadata struct {
	StepCount  int
	Workspace  string
	TokenStats SessionDBTokenStats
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

	if !sessionFileExists(dbFile) {
		return result
	}

	var sig int64
	var hasSig bool
	if needTokens {
		sig, hasSig = sessionDBFileSignature(dbFile)
		if hasSig {
			sessionDBTokensMu.Lock()
			if cached, hit := sessionDBTokensCache[dbFile]; hit && cached.sig == sig {
				result.TokenStats = SessionDBTokenStats{
					TotalTokens:   cached.tokens,
					ContextTokens: cached.contextTokens,
					LastModelID:   cached.lastModelID,
				}
				needTokens = false
			}
			sessionDBTokensMu.Unlock()
		} else {
			needTokens = false
		}
	}

	if !needStepCount && !needWorkspace && !needTokens {
		return result
	}

	db, err := openSessionDBReadOnly(dbFile)
	if err != nil {
		return result
	}
	defer db.Close()

	if needStepCount {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM steps WHERE step_type = 14").Scan(&count); err == nil {
			result.StepCount = count
		}
	}
	if needWorkspace {
		var blob []byte
		if err := db.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main' LIMIT 1").Scan(&blob); err == nil && len(blob) > 0 {
			result.Workspace = parseWorkspaceFromBlob(blob)
		}
	}
	if needTokens {
		if stats, ok := querySessionDBTokenStats(db); ok {
			result.TokenStats = stats
			storeSessionDBTokenCache(dbFile, sig, stats)
		}
	}
	return result
}

func parseWorkspaceFromBlob(blob []byte) string {
	fields := readProtoFields(blob)
	if field := findProtoField(fields, 7, 2); field != nil && field.bytes != nil {
		return SanitizeWorkspacePath(string(field.bytes))
	}
	if field := findProtoField(fields, 1, 2); field != nil && field.bytes != nil {
		subFields := readProtoFields(field.bytes)
		for _, number := range []int{1, 2} {
			if sub := findProtoField(subFields, number, 2); sub != nil && sub.bytes != nil {
				return SanitizeWorkspacePath(string(sub.bytes))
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

func storeSessionDBTokenCache(dbFile string, sig int64, stats SessionDBTokenStats) {
	sessionDBTokensMu.Lock()
	defer sessionDBTokensMu.Unlock()
	if len(sessionDBTokensCache) >= maxSessionDBTokensCacheSize {
		for k := range sessionDBTokensCache {
			delete(sessionDBTokensCache, k)
			break
		}
	}
	sessionDBTokensCache[dbFile] = sessionDBTokenCacheEntry{
		sig:           sig,
		tokens:        stats.TotalTokens,
		contextTokens: stats.ContextTokens,
		lastModelID:   stats.LastModelID,
	}
}

// ReadSessionDBWorkspace 从会话级 sqlite 的 trajectory_metadata_blob 提取工作区路径。
func ReadSessionDBWorkspace(dbFile string) string {
	blob, ok := readSessionDBBlob(dbFile)
	if !ok {
		return ""
	}
	return parseWorkspaceFromBlob(blob)
}

// ReadSessionDBStepCount 统计会话级 sqlite 中的真实步数（step_type = 14）。
func ReadSessionDBStepCount(dbFile string) int {
	return ReadSessionDBMetadata(dbFile, true, false, false).StepCount
}

// ReadSessionDBTotalTokens 汇总会话级 sqlite gen_metadata 中的累计 Token（含 .db/.db-wal 签名缓存）。
func ReadSessionDBTotalTokens(dbFile string) int64 {
	return ReadSessionDBTokenStats(dbFile).TotalTokens
}

// ReadSessionDBTokenStats 汇总会话级 sqlite gen_metadata 中的累计 Token、末轮上下文 Token 水位与最近模型。
func ReadSessionDBTokenStats(dbFile string) SessionDBTokenStats {
	return ReadSessionDBMetadata(dbFile, false, false, true).TokenStats
}

func sessionDBFileSignature(dbFile string) (int64, bool) {
	info, err := os.Stat(dbFile)
	if err != nil || info.IsDir() || info.Size() <= 0 {
		return 0, false
	}
	sig := (int64(17)*31+info.ModTime().UnixMilli())*31 + info.Size()
	if walInfo, walErr := os.Stat(dbFile + "-wal"); walErr == nil && !walInfo.IsDir() {
		sig = (sig*31+walInfo.ModTime().UnixMilli())*31 + walInfo.Size()
	} else {
		sig = sig * 31 * 31
	}
	return sig, true
}

func extractGenMetadataRowStats(blob []byte) (totalTokens int64, contextTokens int64, modelID string) {
	topFields := readProtoFields(blob)
	chatField := findProtoField(topFields, 1, 2)
	if chatField == nil || len(chatField.bytes) == 0 {
		return 0, 0, ""
	}
	chatFields := readProtoFields(chatField.bytes)
	if rf := findProtoField(chatFields, 19, 2); rf != nil && len(rf.bytes) > 0 {
		modelID = strings.TrimSpace(string(rf.bytes))
	} else if df := findProtoField(chatFields, 21, 2); df != nil && len(df.bytes) > 0 {
		modelID = strings.TrimSpace(string(df.bytes))
	}
	usageField := findProtoField(chatFields, 4, 2)
	if usageField == nil || len(usageField.bytes) == 0 {
		return 0, 0, modelID
	}
	uFields := readProtoFields(usageField.bytes)
	readCount := func(num int) int64 {
		f := findProtoField(uFields, num, 0)
		if f == nil || f.varint > math.MaxInt64 {
			return 0
		}
		return int64(f.varint)
	}
	input := readCount(2)
	cacheWrite := readCount(4)
	cacheRead := readCount(5)
	reasoning := readCount(9)
	var outText, outTotal int64
	if findProtoField(uFields, 10, 0) != nil {
		outText = readCount(10)
		outTotal = outText + reasoning
	} else {
		outTotal = readCount(3)
		if outTotal >= reasoning {
			outText = outTotal - reasoning
		} else {
			outTotal = reasoning
		}
	}
	for _, v := range []int64{input, cacheWrite, cacheRead, outTotal} {
		if v > 0 && v <= math.MaxInt64-totalTokens {
			totalTokens += v
		}
	}
	for _, v := range []int64{input, cacheWrite, cacheRead, outText} {
		if v > 0 && v <= math.MaxInt64-contextTokens {
			contextTokens += v
		}
	}
	return totalTokens, contextTokens, modelID
}

func readSessionDBBlob(dbFile string) ([]byte, bool) {
	ConversationFilesMu.RLock()
	defer ConversationFilesMu.RUnlock()

	if !sessionFileExists(dbFile) {
		return nil, false
	}
	db, err := openSessionDBReadOnly(dbFile)
	if err != nil {
		return nil, false
	}
	defer db.Close()

	var blob []byte
	if err := db.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main' LIMIT 1").Scan(&blob); err != nil {
		return nil, false
	}
	if len(blob) == 0 {
		return nil, false
	}
	return blob, true
}

func openSessionDBReadOnly(dbFile string) (*sql.DB, error) {
	path, err := filepath.Abs(dbFile)
	if err != nil {
		return nil, err
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(2000)"}
	return sql.Open("sqlite", u.String())
}

func sessionFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
