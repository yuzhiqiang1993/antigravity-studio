package host

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

var uuidRegex = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

const vsCodeScanThrottle = 3 * time.Second

// VsCodeSessionStorageHelper 通过读取 VS Code canonical 状态数据库 (state.vscdb) 的
// 'google.google-antigravity' 状态键，内存快速判定 session_id 是否发自 VS Code 官方扩展。
type VsCodeSessionStorageHelper struct {
	mu            sync.RWMutex
	lastScan      time.Time
	cachedSession map[string]bool
}

var defaultVsCodeSessionHelper = NewVsCodeSessionStorageHelper()

// NewVsCodeSessionStorageHelper 创建独立的 VS Code 会话探测助手。
func NewVsCodeSessionStorageHelper() *VsCodeSessionStorageHelper {
	return &VsCodeSessionStorageHelper{
		cachedSession: make(map[string]bool),
	}
}

// GetDefaultVsCodeSessionHelper 获取全局单例
func GetDefaultVsCodeSessionHelper() *VsCodeSessionStorageHelper {
	return defaultVsCodeSessionHelper
}

// IsKnownVsCodeSession 判定指定会话 ID 是否属于 VS Code 扩展
func (h *VsCodeSessionStorageHelper) IsKnownVsCodeSession(sessionID string) bool {
	cleanID := strings.ToLower(strings.TrimSpace(sessionID))
	if cleanID == "" {
		return false
	}

	h.mu.RLock()
	if time.Since(h.lastScan) < vsCodeScanThrottle && len(h.cachedSession) > 0 {
		known := h.cachedSession[cleanID]
		h.mu.RUnlock()
		return known
	}
	h.mu.RUnlock()

	h.mu.Lock()
	defer h.mu.Unlock()

	// 双重检查锁定
	if time.Since(h.lastScan) < vsCodeScanThrottle && len(h.cachedSession) > 0 {
		return h.cachedSession[cleanID]
	}

	h.scanVsCodeSessionsLocked()
	h.lastScan = time.Now()
	return h.cachedSession[cleanID]
}

func (h *VsCodeSessionStorageHelper) scanVsCodeSessionsLocked() {
	dbFiles := getCandidateVsCodeStateDbFiles()
	newMap := make(map[string]bool)

	for _, dbPath := range dbFiles {
		if fi, err := os.Stat(dbPath); err != nil || fi.IsDir() {
			continue
		}

		// 用 url.URL 拼 DSN：Windows 盘符路径必须先转成正斜杠并补前导斜杠，
		// 否则盘符会被当成 URI authority，驱动直接报 invalid uri authority。
		uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/")}
		uri.RawQuery = "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)"
		db, err := sql.Open("sqlite", uri.String())
		if err != nil {
			continue
		}

		var rawValue string
		row := db.QueryRow("SELECT value FROM ItemTable WHERE key = 'google.google-antigravity'")
		if err := row.Scan(&rawValue); err == nil && rawValue != "" {
			matches := uuidRegex.FindAllString(rawValue, -1)
			for _, m := range matches {
				// ToLower 对已小写的 UUID 返回原子串，Clone 避免缓存持有整个 rawValue。
				newMap[strings.Clone(strings.ToLower(m))] = true
			}
		}
		_ = db.Close()
	}

	h.cachedSession = newMap
}

func getCandidateVsCodeStateDbFiles() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}

	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			filepath.Join(home, "Library/Application Support/Code/User/globalStorage/state.vscdb"),
			filepath.Join(home, "Library/Application Support/Code - Insiders/User/globalStorage/state.vscdb"),
		}
	case "windows":
		appData := os.Getenv("APPDATA")
		if appData == "" {
			appData = filepath.Join(home, "AppData/Roaming")
		}
		candidates = []string{
			filepath.Join(appData, "Code/User/globalStorage/state.vscdb"),
			filepath.Join(appData, "Code - Insiders/User/globalStorage/state.vscdb"),
		}
	default:
		candidates = []string{
			filepath.Join(home, ".config/Code/User/globalStorage/state.vscdb"),
			filepath.Join(home, ".config/Code - Insiders/User/globalStorage/state.vscdb"),
		}
	}
	return candidates
}
