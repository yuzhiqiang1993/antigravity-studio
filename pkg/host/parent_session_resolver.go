package host

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

type brainRootIndex struct {
	dirMtimeNano int64
	parents      map[string]*parentSubagentIndex
}

type parentSubagentIndex struct {
	subagentsMtimeNano int64
	swarmMtimeNano     int64
	children           map[string]model.SubagentIdentity
}

// ParentSessionResolver 会话父子层级关系与子代理身份解析器。
// 负责高效识别子代理（Subagent）与其派生宿主主会话的血缘绑定及角色类型。
type ParentSessionResolver struct {
	mu                  sync.RWMutex
	identityCache       map[string]model.SubagentIdentity // child -> cached direct identity
	negativeCacheStamps map[string]int64                  // child -> epochMillis
	maxCacheSize        int
	homeDirOverride     string

	inflightMu sync.Mutex
	inflight   map[string]chan struct{}

	indexMu   sync.Mutex
	rootIndex map[string]*brainRootIndex
}

const (
	maxCacheSizeDefault = 5000
	negativeCacheTTLMs  = 60000 // 60秒负缓存，避免已知主会话高频重扫全部 brain 目录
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
)

func NewParentSessionResolver(homeOverride string) *ParentSessionResolver {
	return &ParentSessionResolver{
		identityCache:       make(map[string]model.SubagentIdentity),
		negativeCacheStamps: make(map[string]int64),
		maxCacheSize:        maxCacheSizeDefault,
		homeDirOverride:     homeOverride,
		inflight:            make(map[string]chan struct{}),
		rootIndex:           make(map[string]*brainRootIndex),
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

func (r *ParentSessionResolver) cachedDirectIdentity(cleanID string) (model.SubagentIdentity, bool) {
	r.mu.RLock()
	cached, exists := r.identityCache[cleanID]
	var stamp int64
	if exists && !cached.IsSubagent {
		stamp = r.negativeCacheStamps[cleanID]
	}
	r.mu.RUnlock()
	if !exists {
		return model.SubagentIdentity{}, false
	}
	if cached.IsSubagent {
		return cached, true
	}
	if time.Now().UnixMilli()-stamp <= negativeCacheTTLMs {
		return model.SubagentIdentity{}, true
	}
	return model.SubagentIdentity{}, false
}

func (r *ParentSessionResolver) resolveDirectIdentity(cleanID string) model.SubagentIdentity {
	if cleanID == "" {
		return model.SubagentIdentity{}
	}

	// 1. 优先查内存高速缓存
	if cached, hit := r.cachedDirectIdentity(cleanID); hit {
		return cached
	}

	// 2. 同 childID 并发解析去重，避免高并发冷启动穿透扫盘
	for {
		r.inflightMu.Lock()
		if r.inflight == nil {
			r.inflight = make(map[string]chan struct{})
		}
		if ch, busy := r.inflight[cleanID]; busy {
			r.inflightMu.Unlock()
			<-ch
			if cached, hit := r.cachedDirectIdentity(cleanID); hit {
				return cached
			}
			continue
		}
		done := make(chan struct{})
		r.inflight[cleanID] = done
		r.inflightMu.Unlock()
		defer func() {
			r.inflightMu.Lock()
			delete(r.inflight, cleanID)
			r.inflightMu.Unlock()
			close(done)
		}()
		break
	}

	home := r.homeDirOverride
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "" {
		return model.SubagentIdentity{}
	}

	// 3. 通道 1：基于目录 mtime 增量索引的 subagents/*.json 及 swarm/members.json（含角色/类型元数据）
	if ident, ok := r.resolveFromSubagents(cleanID, home); ok {
		r.registerIdentity(cleanID, ident)
		return ident
	}

	// 4. 通道 2：扫描子代理首条消息，O(1) 取得父会话 ID
	if parent := r.resolveFromMessages(cleanID, home); parent != "" {
		ident := model.SubagentIdentity{
			IsSubagent:            true,
			DirectParentSessionID: parent,
			SourceKind:            "messages",
		}
		r.registerIdentity(cleanID, ident)
		return ident
	}

	// 5. 离线通道 3：只读查询各宿主根目录 conversation_summaries.db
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
	entry, ok := session.ParseSubagentDescriptor(path, filepath.Base(path), 0)
	if !ok {
		return "", "", 0
	}
	return entry.TypeName, entry.Role, entry.SpawnStepIndex
}

func fileMtimeNano(path string, expectDir bool) (int64, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() != expectDir {
		return 0, false
	}
	return info.ModTime().UnixNano(), true
}

func scanParentSubagentChildren(parentDir, parentCandidate string) (int64, int64, map[string]model.SubagentIdentity) {
	subagentsDir := filepath.Join(parentDir, ".system_generated", "subagents")
	swarmFile := filepath.Join(parentDir, ".system_generated", "swarm", session.MembersFileName)
	subMtime, hasSub := fileMtimeNano(subagentsDir, true)
	swarmMtime, hasSwarm := fileMtimeNano(swarmFile, false)
	if !hasSub && !hasSwarm {
		return 0, 0, nil
	}

	children := make(map[string]model.SubagentIdentity)
	if hasSub {
		if entries, err := os.ReadDir(subagentsDir); err == nil {
			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				childID, ok := strings.CutSuffix(entry.Name(), ".json")
				if !ok || childID == "" || childID == parentCandidate {
					continue
				}
				typeName, role, spawnStep := readSubagentDescriptorMetadata(filepath.Join(subagentsDir, entry.Name()))
				children[childID] = model.SubagentIdentity{
					IsSubagent:            true,
					DirectParentSessionID: parentCandidate,
					TypeName:              typeName,
					Role:                  role,
					RoleBucket:            model.ClassifySubagentRoleBucket(typeName, role),
					SourceKind:            "disk",
					SpawnStepIndex:        spawnStep,
				}
			}
		}
	}
	if hasSwarm {
		for _, member := range session.ParseSwarmMembers(swarmFile) {
			cid := strings.TrimSpace(member.ChildID)
			if cid == "" || cid == parentCandidate {
				continue
			}
			if _, exists := children[cid]; exists {
				continue
			}
			children[cid] = model.SubagentIdentity{
				IsSubagent:            true,
				DirectParentSessionID: parentCandidate,
				TypeName:              member.TypeName,
				Role:                  member.Role,
				RoleBucket:            model.ClassifySubagentRoleBucket(member.TypeName, member.Role),
				SourceKind:            "swarm",
			}
		}
	}
	return subMtime, swarmMtime, children
}

func (r *ParentSessionResolver) refreshBrainRootParents(brainDir string, dirMtime int64) map[string]*parentSubagentIndex {
	r.indexMu.Lock()
	if r.rootIndex == nil {
		r.rootIndex = make(map[string]*brainRootIndex)
	}
	rootEntry := r.rootIndex[brainDir]
	if rootEntry != nil && rootEntry.dirMtimeNano == dirMtime {
		snapshot := make(map[string]*parentSubagentIndex, len(rootEntry.parents))
		for k, v := range rootEntry.parents {
			snapshot[k] = v
		}
		r.indexMu.Unlock()
		return snapshot
	}
	r.indexMu.Unlock()

	entries, err := os.ReadDir(brainDir)
	if err != nil {
		return nil
	}
	parents := make(map[string]*parentSubagentIndex, len(entries))
	r.indexMu.Lock()
	prev := r.rootIndex[brainDir]
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if prev != nil {
			if existing, ok := prev.parents[name]; ok {
				parents[name] = existing
				continue
			}
		}
		parents[name] = &parentSubagentIndex{subagentsMtimeNano: -1, swarmMtimeNano: -1}
	}
	r.rootIndex[brainDir] = &brainRootIndex{dirMtimeNano: dirMtime, parents: parents}
	snapshot := make(map[string]*parentSubagentIndex, len(parents))
	for k, v := range parents {
		snapshot[k] = v
	}
	r.indexMu.Unlock()
	return snapshot
}

func (r *ParentSessionResolver) resolveFromSubagents(childID, home string) (model.SubagentIdentity, bool) {
	for _, root := range brainRoots {
		brainDir := filepath.Join(home, root)
		dirMtime, ok := fileMtimeNano(brainDir, true)
		if !ok {
			r.indexMu.Lock()
			delete(r.rootIndex, brainDir)
			r.indexMu.Unlock()
			continue
		}
		parents := r.refreshBrainRootParents(brainDir, dirMtime)
		for parentCandidate, idxEntry := range parents {
			if parentCandidate == childID {
				continue
			}
			parentDir := filepath.Join(brainDir, parentCandidate)
			subMtime, _ := fileMtimeNano(filepath.Join(parentDir, ".system_generated", "subagents"), true)
			swarmMtime, _ := fileMtimeNano(filepath.Join(parentDir, ".system_generated", "swarm", session.MembersFileName), false)

			r.indexMu.Lock()
			upToDate := idxEntry.subagentsMtimeNano == subMtime && idxEntry.swarmMtimeNano == swarmMtime
			var found model.SubagentIdentity
			var hit bool
			if upToDate {
				found, hit = idxEntry.children[childID]
			}
			r.indexMu.Unlock()
			if hit {
				return found, true
			}
			if upToDate {
				continue
			}

			nextSubMtime, nextSwarmMtime, children := scanParentSubagentChildren(parentDir, parentCandidate)
			r.indexMu.Lock()
			idxEntry.subagentsMtimeNano = nextSubMtime
			idxEntry.swarmMtimeNano = nextSwarmMtime
			idxEntry.children = children
			found, hit = children[childID]
			r.indexMu.Unlock()
			if hit {
				return found, true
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

			data, exceeded, err := limitio.ReadFile(filepath.Join(messagesDir, entry.Name()), 4<<20)
			if err != nil || exceeded {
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
	for _, root := range brainRoots {
		dbPath := filepath.Join(home, filepath.Dir(root), session.SummaryDBName)
		if !session.FileExists(dbPath) {
			continue
		}
		db, err := session.OpenReadOnlySQLite(dbPath)
		if err != nil {
			continue
		}
		var parentID string
		err = db.QueryRow("SELECT parent_conversation_id FROM conversation_summaries WHERE conversation_id = ? LIMIT 1", childID).Scan(&parentID)
		_ = db.Close()
		if err == nil {
			parentID = strings.TrimSpace(parentID)
			if parentID != "" && parentID != childID {
				return parentID
			}
		}
	}
	return ""
}
