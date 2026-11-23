package host

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	_ "modernc.org/sqlite"
)

// ParentSessionResolver 会话父子层级关系与子代理身份解析器。
// 负责高效识别子代理（Subagent）与其派生宿主主会话的血缘绑定及角色类型。
type ParentSessionResolver struct {
	mu                  sync.RWMutex
	identityCache       map[string]model.SubagentIdentity // child -> cached direct identity
	negativeCacheStamps map[string]int64                  // child -> epochMillis
	maxCacheSize        int
	homeDirOverride     string
}

const (
	maxCacheSizeDefault = 5000
	negativeCacheTTLMs  = 10000 // 10秒负缓存
	parentAgentMarker   = "Message from Parent Agent"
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
		identityCache:       make(map[string]model.SubagentIdentity),
		negativeCacheStamps: make(map[string]int64),
		maxCacheSize:        maxCacheSizeDefault,
		homeDirOverride:     homeOverride,
	}
}

// ResolveParentSessionID 解析指定会话的根父会话 ID（支持多级子代理链向上追溯）。若该会话本身是主会话或独立会话，则返回空字符串。
func (r *ParentSessionResolver) ResolveParentSessionID(sessionID string) string {
	return r.ResolveSubagentIdentity(sessionID).ParentSessionID
}

// ResolveSubagentIdentity 解析指定会话的完整子代理身份（根父会话 ID、直系父会话 ID、TypeName、Role 与归类角色桶）。
func (r *ParentSessionResolver) ResolveSubagentIdentity(sessionID string) model.SubagentIdentity {
	cleanID := strings.TrimSpace(sessionID)
	if cleanID == "" {
		return model.SubagentIdentity{}
	}

	const maxParentDepth = 8
	curr := cleanID
	var firstHop model.SubagentIdentity
	hasFirstHop := false
	resolvedRoot := ""
	var seen [maxParentDepth]string
	for depth := 0; depth < maxParentDepth; depth++ {
		seen[depth] = curr
		direct := r.resolveDirectIdentity(curr)
		if !direct.IsSubagent || direct.DirectParentSessionID == "" {
			break
		}
		if !hasFirstHop {
			firstHop = direct
			hasFirstHop = true
		}
		parent := direct.DirectParentSessionID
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
		resolvedRoot = parent
		curr = parent
	}
	if resolvedRoot == "" {
		return model.SubagentIdentity{}
	}
	firstHop.IsSubagent = true
	firstHop.ParentSessionID = resolvedRoot
	if firstHop.DirectParentSessionID == "" {
		firstHop.DirectParentSessionID = resolvedRoot
	}
	if firstHop.RoleBucket == "" {
		firstHop.RoleBucket = model.ClassifySubagentRoleBucket(firstHop.TypeName, firstHop.Role)
	}
	return firstHop
}

func (r *ParentSessionResolver) resolveDirectIdentity(cleanID string) model.SubagentIdentity {
	if cleanID == "" {
		return model.SubagentIdentity{}
	}

	// 1. 优先查内存高速缓存
	r.mu.RLock()
	cached, exists := r.identityCache[cleanID]
	var stamp int64
	if exists && !cached.IsSubagent {
		stamp = r.negativeCacheStamps[cleanID]
	}
	r.mu.RUnlock()

	if exists {
		if cached.IsSubagent {
			return cached
		}
		if time.Now().UnixMilli()-stamp <= negativeCacheTTLMs {
			return model.SubagentIdentity{}
		}
	}

	home := r.homeDirOverride
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "" {
		return model.SubagentIdentity{}
	}

	// 2. 极速通道 1：扫描父会话 subagents/*.json 及 swarm/members.json（原子同步，同时读取角色/类型）
	if ident, ok := r.resolveFromSubagents(cleanID, home); ok {
		r.registerIdentity(cleanID, ident)
		return ident
	}

	// 3. 极速通道 2：扫描子代理首条消息，毫秒级取得父会话 ID
	if parent := r.resolveFromMessages(cleanID, home); parent != "" {
		ident := model.SubagentIdentity{
			IsSubagent:            true,
			DirectParentSessionID: parent,
			SourceKind:            "messages",
		}
		r.registerIdentity(cleanID, ident)
		return ident
	}

	// 4. 离线通道 3：查阅本地 conversation_summaries.db
	if parent := r.resolveFromDatabase(cleanID, home); parent != "" {
		ident := model.SubagentIdentity{
			IsSubagent:            true,
			DirectParentSessionID: parent,
			SourceKind:            "db",
		}
		r.registerIdentity(cleanID, ident)
		return ident
	}

	r.markNoParent(cleanID)
	return model.SubagentIdentity{}
}

func (r *ParentSessionResolver) registerIdentity(childID string, ident model.SubagentIdentity) {
	if childID == "" || ident.DirectParentSessionID == "" || childID == ident.DirectParentSessionID {
		return
	}
	ident.IsSubagent = true
	ident.RoleBucket = model.ClassifySubagentRoleBucket(ident.TypeName, ident.Role)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.identityCache) >= r.maxCacheSize {
		r.identityCache = make(map[string]model.SubagentIdentity)
		r.negativeCacheStamps = make(map[string]int64)
	}
	r.identityCache[childID] = ident
	delete(r.negativeCacheStamps, childID)
}

func (r *ParentSessionResolver) markNoParent(childID string) {
	if childID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.identityCache) >= r.maxCacheSize {
		r.identityCache = make(map[string]model.SubagentIdentity)
		r.negativeCacheStamps = make(map[string]int64)
	}
	r.identityCache[childID] = model.SubagentIdentity{}
	r.negativeCacheStamps[childID] = time.Now().UnixMilli()
}

func readSubagentDescriptorMetadata(path string) (typeName, role string, spawnStep int) {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return "", "", 0
	}
	var doc struct {
		SpawnStepIndex     int `json:"spawnStepIndex"`
		SubagentDescriptor struct {
			TypeName string `json:"typeName"`
			Role     string `json:"role"`
		} `json:"subagentDescriptor"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return "", "", 0
	}
	return strings.TrimSpace(doc.SubagentDescriptor.TypeName), strings.TrimSpace(doc.SubagentDescriptor.Role), doc.SpawnStepIndex
}

func readSwarmMemberMetadata(path, childID string) (typeName, role string, ok bool) {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return "", "", false
	}
	var doc struct {
		Members map[string]struct {
			ConversationID string `json:"conversation_id"`
			Role           string `json:"role"`
		} `json:"members"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return "", "", false
	}
	for memberKey, member := range doc.Members {
		if strings.TrimSpace(member.ConversationID) == childID {
			return strings.TrimSpace(member.Role), strings.TrimSpace(memberKey), true
		}
	}
	return "", "", false
}

func (r *ParentSessionResolver) resolveFromSubagents(childID, home string) (model.SubagentIdentity, bool) {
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
			sysDir := filepath.Join(brainDir, parentCandidate, ".system_generated")
			subagentFile := filepath.Join(sysDir, "subagents", childID+".json")
			if fi, err := os.Stat(subagentFile); err == nil && !fi.IsDir() {
				typeName, role, spawnStep := readSubagentDescriptorMetadata(subagentFile)
				return model.SubagentIdentity{
					IsSubagent:            true,
					DirectParentSessionID: parentCandidate,
					TypeName:              typeName,
					Role:                  role,
					RoleBucket:            model.ClassifySubagentRoleBucket(typeName, role),
					SourceKind:            "disk",
					SpawnStepIndex:        spawnStep,
				}, true
			}
			swarmFile := filepath.Join(sysDir, "swarm", "members.json")
			if typeName, role, ok := readSwarmMemberMetadata(swarmFile, childID); ok {
				return model.SubagentIdentity{
					IsSubagent:            true,
					DirectParentSessionID: parentCandidate,
					TypeName:              typeName,
					Role:                  role,
					RoleBucket:            model.ClassifySubagentRoleBucket(typeName, role),
					SourceKind:            "swarm",
				}, true
			}
		}
	}
	return model.SubagentIdentity{}, false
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
