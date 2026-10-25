package host

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// ParentSessionResolver 会话父子层级关系解析器（1:1 对齐 CMP ParentSessionResolver.kt）
// 负责高效识别子代理（Subagent）与其派生宿主主会话（Parent Session）的绑定关系。
type ParentSessionResolver struct {
	mu                  sync.RWMutex
	parentCache         map[string]string // child -> parent, or "" for sentinel
	negativeCacheStamps map[string]int64  // child -> epochMillis
	maxCacheSize        int
	homeDirOverride     string
}

const (
	noParentSentinel   = "__NO_PARENT__"
	maxCacheSizeDefault = 5000
	negativeCacheTTLMs = 10000 // 10秒负缓存
	parentAgentMarker  = "Message from Parent Agent"
)

var (
	senderRegex       = regexp.MustCompile(`"sender"\s*:\s*"([^"]+)"`)
	messageTitleRegex = regexp.MustCompile(`"messageTitle"\s*:\s*"([^"]+)"`)
	brainRoots        = []string{
		".gemini/antigravity/brain",
		".gemini/antigravity-ide/brain",
		".gemini/antigravity-cli/brain",
		".antigravity/brain",
	}

	defaultResolver     *ParentSessionResolver
	defaultResolverOnce sync.Once
)

func GetDefaultParentSessionResolver() *ParentSessionResolver {
	defaultResolverOnce.Do(func() {
		defaultResolver = NewParentSessionResolver("")
	})
	return defaultResolver
}

func NewParentSessionResolver(homeOverride string) *ParentSessionResolver {
	return &ParentSessionResolver{
		parentCache:         make(map[string]string),
		negativeCacheStamps: make(map[string]int64),
		maxCacheSize:        maxCacheSizeDefault,
		homeDirOverride:     homeOverride,
	}
}

// ResolveParentSessionID 解析指定会话的根父会话 ID（支持多级子代理链向上追溯）。若该会话本身是主会话或独立会话，则返回空字符串。
func (r *ParentSessionResolver) ResolveParentSessionID(sessionID string) string {
	cleanID := strings.TrimSpace(sessionID)
	if cleanID == "" {
		return ""
	}

	const maxParentDepth = 8
	curr := cleanID
	resolved := ""
	var seen [maxParentDepth]string
	for depth := 0; depth < maxParentDepth; depth++ {
		seen[depth] = curr
		parent := r.resolveDirectParent(curr)
		if parent == "" {
			break
		}
		cycle := false
		for i := 0; i <= depth; i++ {
			if seen[i] == parent {
				cycle = true
				break
			}
		}
		if cycle {
			break
		}
		resolved = parent
		curr = parent
	}
	return resolved
}

func (r *ParentSessionResolver) resolveDirectParent(cleanID string) string {
	if cleanID == "" {
		return ""
	}

	// 1. 优先查内存高速缓存
	r.mu.RLock()
	cached, exists := r.parentCache[cleanID]
	var stamp int64
	if exists && cached == noParentSentinel {
		stamp = r.negativeCacheStamps[cleanID]
	}
	r.mu.RUnlock()

	if exists {
		if cached != noParentSentinel {
			return cached
		}
		// 负缓存未超期时直接返回空，超期后重新查盘
		if time.Now().UnixMilli()-stamp <= negativeCacheTTLMs {
			return ""
		}
	}

	home := r.homeDirOverride
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "" {
		return ""
	}

	// 2. 极速通道 1：扫描父会话 subagents 元数据（原子同步，无时序延迟）
	if parent := r.resolveFromSubagents(cleanID, home); parent != "" {
		r.registerParent(cleanID, parent)
		return parent
	}

	// 3. 极速通道 2：扫描子代理首条消息，毫秒级取得父会话 ID（比 DB 早 8-33 秒）
	if parent := r.resolveFromMessages(cleanID, home); parent != "" {
		r.registerParent(cleanID, parent)
		return parent
	}

	// 4. 离线通道 3：查阅本地 conversation_summaries.db
	if parent := r.resolveFromDatabase(cleanID, home); parent != "" {
		r.registerParent(cleanID, parent)
		return parent
	}

	// 记录负样本缓存
	r.markNoParent(cleanID)
	return ""
}

func (r *ParentSessionResolver) registerParent(childID, parentID string) {
	if childID == "" || parentID == "" || childID == parentID {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.parentCache) >= r.maxCacheSize {
		r.parentCache = make(map[string]string)
		r.negativeCacheStamps = make(map[string]int64)
	}
	r.parentCache[childID] = parentID
	delete(r.negativeCacheStamps, childID)
}

func (r *ParentSessionResolver) markNoParent(childID string) {
	if childID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.parentCache) >= r.maxCacheSize {
		r.parentCache = make(map[string]string)
		r.negativeCacheStamps = make(map[string]int64)
	}
	r.parentCache[childID] = noParentSentinel
	r.negativeCacheStamps[childID] = time.Now().UnixMilli()
}

func (r *ParentSessionResolver) resolveFromSubagents(childID, home string) string {
	for _, root := range brainRoots {
		brainDir := filepath.Join(home, root)
		if info, err := os.Stat(brainDir); err != nil || !info.IsDir() {
			continue
		}

		entries, err := os.ReadDir(brainDir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if !entry.IsDir() || entry.Name() == childID {
				continue
			}
			parentCandidate := entry.Name()
			subagentFile := filepath.Join(brainDir, parentCandidate, ".system_generated", "subagents", childID+".json")
			if fi, err := os.Stat(subagentFile); err == nil && !fi.IsDir() {
				return parentCandidate
			}
		}
	}
	return ""
}

func (r *ParentSessionResolver) resolveFromMessages(childID, home string) string {
	for _, root := range brainRoots {
		messagesDir := filepath.Join(home, root, childID, ".system_generated", "messages")
		if info, err := os.Stat(messagesDir); err != nil || !info.IsDir() {
			continue
		}

		entries, err := os.ReadDir(messagesDir)
		if err != nil {
			continue
		}

		scanned := 0
		for _, entry := range entries {
			if scanned >= 12 {
				break
			}
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || entry.Name() == "read.json" {
				continue
			}
			scanned++

			data, err := os.ReadFile(filepath.Join(messagesDir, entry.Name()))
			if err != nil {
				continue
			}

			raw := string(data)
			if !strings.Contains(raw, parentAgentMarker) {
				continue
			}
			// 若消息结构包含 messageTitle（如子代理向父代理汇报结果），必须严格匹配 "Message from Parent Agent"，
			// 防止子代理汇报正文中引用该常量字符串时反向把子代理误判为父会话。
			if titleMatch := messageTitleRegex.FindStringSubmatch(raw); len(titleMatch) >= 2 {
				if strings.TrimSpace(titleMatch[1]) != parentAgentMarker {
					continue
				}
			}
			matches := senderRegex.FindStringSubmatch(raw)
			if len(matches) >= 2 {
				sender := strings.TrimSpace(matches[1])
				if sender == "" || sender == childID {
					continue
				}
				// 防御反向环路：若 sender 实际是当前会话名下的子代理，则绝不是当前会话的父会话
				ownSubagentFile := filepath.Join(home, root, childID, ".system_generated", "subagents", sender+".json")
				if fi, err := os.Stat(ownSubagentFile); err == nil && !fi.IsDir() {
					continue
				}
				return sender
			}
		}
	}
	return ""
}

func (r *ParentSessionResolver) resolveFromDatabase(childID, home string) string {
	dbPath := filepath.Join(home, ".gemini", "antigravity", "conversation_summaries.db")
	if fi, err := os.Stat(dbPath); err != nil || fi.IsDir() {
		return ""
	}

	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(2000)&_pragma=query_only(true)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return ""
	}
	defer db.Close()

	var parentID string
	query := "SELECT parent_conversation_id FROM conversation_summaries WHERE conversation_id = ? LIMIT 1"
	err = db.QueryRow(query, childID).Scan(&parentID)
	if err == nil {
		parentID = strings.TrimSpace(parentID)
		if parentID != "" && parentID != childID {
			return parentID
		}
	}
	return ""
}
