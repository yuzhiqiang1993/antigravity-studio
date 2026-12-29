package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
)

const maxSubagentJSONBytes = 4 << 20

// SubagentDiskEntry 表示从 brain/<id>/.system_generated/{swarm/members.json,subagents/*.json} 解析的子代理磁盘记录。
type SubagentDiskEntry struct {
	ChildID        string
	Role           string
	TypeName       string
	ModelID        string
	SourceKind     string
	DiskModMs      int64
	SpawnStepIndex int
	Killed         bool
	FinishedOnDisk bool
	SwarmWorking   bool
	LastErrKind    string
}

// SubagentTreeDiskNode 表示多级子代理磁盘树中的单个节点。
type SubagentTreeDiskNode struct {
	Entry    SubagentDiskEntry
	ParentID string
	Depth    int
}

// SubagentLinkScan 汇总所有物理根目录中发现的子代理标记与父子邻接表。
type SubagentLinkScan struct {
	Children   map[string]bool
	ByParent   map[string]map[string]struct{}
	Incomplete bool
}

// ComputeSubagentDiskQuickStamp 仅对 swarm/members.json 与 subagents 目录本身做 O(roots) stat，
// 供高频 HUD 轮询在子代理数量较多时的短节流窗口内快速探测新增/删除与 swarm 状态变更，避免展开 ReadDir + 64 次 stat。
func ComputeSubagentDiskQuickStamp(rootDirs []string, convID string) string {
	var b strings.Builder
	for _, rootDir := range rootDirs {
		if rootDir == "" {
			continue
		}
		sysDir := filepath.Join(rootDir, "brain", convID, ".system_generated")
		b.WriteString(rootDir)
		if info, err := os.Stat(filepath.Join(sysDir, "swarm", MembersFileName)); err == nil {
			fmt.Fprintf(&b, "|m:%d:%d", info.ModTime().UnixNano(), info.Size())
		}
		if info, err := os.Stat(filepath.Join(sysDir, "subagents")); err == nil && info.IsDir() {
			fmt.Fprintf(&b, "|d:%d", info.ModTime().UnixNano())
		}
		b.WriteByte(';')
	}
	return b.String()
}

// ComputeSubagentDiskStamp 生成指定主会话在多个根目录下的 swarm/subagents 变更指纹。
func ComputeSubagentDiskStamp(rootDirs []string, convID string, maxScan int) string {
	var b strings.Builder
	for _, rootDir := range rootDirs {
		if rootDir == "" {
			continue
		}
		sysDir := filepath.Join(rootDir, "brain", convID, ".system_generated")
		b.WriteString(rootDir)
		if info, err := os.Stat(filepath.Join(sysDir, "swarm", MembersFileName)); err == nil {
			fmt.Fprintf(&b, "|m:%d:%d", info.ModTime().UnixNano(), info.Size())
		}
		subDir := filepath.Join(sysDir, "subagents")
		if entries, err := os.ReadDir(subDir); err == nil {
			fmt.Fprintf(&b, "|s:%d", len(entries))
			scanned := 0
			for _, entry := range entries {
				if maxScan > 0 && scanned >= maxScan {
					break
				}
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
					continue
				}
				scanned++
				if info, iErr := entry.Info(); iErr == nil {
					fmt.Fprintf(&b, ",%s:%d:%d", entry.Name(), info.ModTime().UnixNano(), info.Size())
				}
			}
		}
		b.WriteByte(';')
	}
	return b.String()
}

// ParseSwarmMembers 解析 swarm/members.json 中的非 coordinator 成员。
func ParseSwarmMembers(swarmPath string) []SubagentDiskEntry {
	raw, exceeded, err := limitio.ReadFile(swarmPath, maxSubagentJSONBytes)
	if err != nil || exceeded || len(raw) == 0 {
		return nil
	}
	var doc struct {
		Members map[string]struct {
			ConversationID string `json:"conversation_id"`
			Role           string `json:"role"`
			DesiredState   string `json:"desired_state"`
			Phase          string `json:"phase"`
			WakeMode       string `json:"wake_mode"`
			Model          string `json:"model"`
			AppliedModel   string `json:"applied_model"`
			Killed         bool   `json:"killed"`
		} `json:"members"`
	}
	if json.Unmarshal(raw, &doc) != nil || len(doc.Members) == 0 {
		return nil
	}
	out := make([]SubagentDiskEntry, 0, len(doc.Members))
	for memberKey, m := range doc.Members {
		if strings.EqualFold(strings.TrimSpace(m.Role), "coordinator") {
			continue
		}
		killed := m.Killed ||
			strings.EqualFold(strings.TrimSpace(m.Phase), "KILLED") ||
			strings.EqualFold(strings.TrimSpace(m.DesiredState), "KILLED")
		stopped := strings.EqualFold(strings.TrimSpace(m.Phase), "STOPPED")
		modelID := strings.TrimSpace(m.AppliedModel)
		if modelID == "" {
			modelID = strings.TrimSpace(m.Model)
		}
		out = append(out, SubagentDiskEntry{
			ChildID:        m.ConversationID,
			Role:           strings.TrimSpace(memberKey),
			TypeName:       strings.TrimSpace(m.Role),
			ModelID:        modelID,
			SourceKind:     "swarm",
			Killed:         killed,
			FinishedOnDisk: stopped,
			SwarmWorking:   !killed && !stopped && strings.EqualFold(strings.TrimSpace(m.WakeMode), "working"),
		})
	}
	return out
}

// ParseSubagentDescriptor 解析单个 subagents/<childID>.json 描述文件。
func ParseSubagentDescriptor(fullPath, fileName string, maxRoleRunes int) (SubagentDiskEntry, bool) {
	raw, exceeded, err := limitio.ReadFile(fullPath, maxSubagentJSONBytes)
	if err != nil || exceeded || len(raw) == 0 {
		return SubagentDiskEntry{}, false
	}
	var subDoc struct {
		ConversationID     string `json:"conversationId"`
		State              string `json:"state"`
		SpawnStepIndex     int    `json:"spawnStepIndex"`
		SubagentDescriptor struct {
			TypeName string `json:"typeName"`
			Role     string `json:"role"`
		} `json:"subagentDescriptor"`
	}
	if json.Unmarshal(raw, &subDoc) != nil {
		return SubagentDiskEntry{}, false
	}
	var modMs int64
	if info, statErr := os.Stat(fullPath); statErr == nil {
		modMs = info.ModTime().UnixMilli()
	}
	upperState := strings.ToUpper(strings.TrimSpace(subDoc.State))
	isErr := strings.Contains(upperState, "FAILED") || strings.Contains(upperState, "ERROR")
	isKilled := strings.Contains(upperState, "KILLED")
	isDone := isErr || isKilled ||
		strings.Contains(upperState, "COMPLETED") ||
		strings.Contains(upperState, "DONE") ||
		strings.Contains(upperState, "FINISHED") ||
		strings.Contains(upperState, "CANCEL")
	errKind := ""
	if isErr {
		errKind = "execution_error"
	}
	cid := strings.TrimSpace(subDoc.ConversationID)
	if cid == "" {
		cid = strings.TrimSuffix(fileName, ".json")
	}
	role := strings.TrimSpace(subDoc.SubagentDescriptor.Role)
	if maxRoleRunes > 0 {
		role = TruncateSubagentRoleRunes(role, maxRoleRunes)
	}
	return SubagentDiskEntry{
		ChildID:        cid,
		Role:           role,
		TypeName:       strings.TrimSpace(subDoc.SubagentDescriptor.TypeName),
		SourceKind:     "disk",
		DiskModMs:      modMs,
		SpawnStepIndex: subDoc.SpawnStepIndex,
		Killed:         isKilled,
		FinishedOnDisk: isDone,
		LastErrKind:    errKind,
	}, true
}

// TruncateSubagentRoleRunes 将过长的子代理角色描述截断至指定字符上限。
func TruncateSubagentRoleRunes(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if s == "" || maxRunes <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

// ScanSubagentDiskEntries 扫描多个根目录下指定会话的 Swarm 成员与 subagents/*.json 描述记录。
func ScanSubagentDiskEntries(rootDirs []string, convID string, maxScan, maxRoleRunes int) []SubagentDiskEntry {
	var parsed []SubagentDiskEntry
	for _, rootDir := range rootDirs {
		if rootDir == "" {
			continue
		}
		sysDir := filepath.Join(rootDir, "brain", convID, ".system_generated")
		parsed = append(parsed, ParseSwarmMembers(filepath.Join(sysDir, "swarm", MembersFileName))...)
		subDir := filepath.Join(sysDir, "subagents")
		entries, err := os.ReadDir(subDir)
		if err != nil {
			continue
		}
		scanned := 0
		for _, entry := range entries {
			if maxScan > 0 && scanned >= maxScan {
				break
			}
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			scanned++
			if item, ok := ParseSubagentDescriptor(filepath.Join(subDir, entry.Name()), entry.Name(), maxRoleRunes); ok {
				parsed = append(parsed, item)
			}
		}
	}
	return parsed
}

// CollectSubagentTreeDisk 按 BFS 扫描多级子代理磁盘目录树（最多 maxDepth 层）。
func CollectSubagentTreeDisk(rootDirs []string, rootID string, maxDepth int) []SubagentTreeDiskNode {
	if rootID == "" {
		return nil
	}
	if maxDepth <= 0 {
		maxDepth = 8
	}
	type queueItem struct {
		id    string
		depth int
	}
	visited := map[string]bool{rootID: true}
	queue := []queueItem{{id: rootID, depth: 0}}
	var nodes []SubagentTreeDiskNode

	enqueue := func(parentID string, depth int, entry SubagentDiskEntry) {
		nodes = append(nodes, SubagentTreeDiskNode{Entry: entry, ParentID: parentID, Depth: depth})
		if cid := strings.TrimSpace(entry.ChildID); cid != "" && !visited[cid] {
			visited[cid] = true
			queue = append(queue, queueItem{id: cid, depth: depth})
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= maxDepth {
			continue
		}
		for _, rootDir := range rootDirs {
			if rootDir == "" {
				continue
			}
			sysDir := filepath.Join(rootDir, "brain", cur.id, ".system_generated")
			for _, member := range ParseSwarmMembers(filepath.Join(sysDir, "swarm", MembersFileName)) {
				enqueue(cur.id, cur.depth+1, member)
			}
			entries, err := os.ReadDir(filepath.Join(sysDir, "subagents"))
			if err != nil {
				continue
			}
			for _, entry := range entries {
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
					continue
				}
				if parsed, ok := ParseSubagentDescriptor(filepath.Join(sysDir, "subagents", entry.Name()), entry.Name(), 0); ok {
					enqueue(cur.id, cur.depth+1, parsed)
				}
			}
		}
	}
	return nodes
}

// ScanBrainSubagentLinks 在多个根目录下聚合所有子代理标记及直接父子邻接关系。
func ScanBrainSubagentLinks(rootDirs []string, preseededChildren []string) SubagentLinkScan {
	scan := SubagentLinkScan{
		Children: make(map[string]bool),
		ByParent: make(map[string]map[string]struct{}),
	}
	addEdge := func(parentID, childID string) {
		p := strings.TrimSpace(parentID)
		c := strings.TrimSpace(childID)
		if c == "" {
			return
		}
		scan.Children[c] = true
		if p == "" || p == c {
			return
		}
		bucket := scan.byParentBucket(p)
		bucket[c] = struct{}{}
	}
	for _, cid := range preseededChildren {
		if trimmed := strings.TrimSpace(cid); trimmed != "" {
			scan.Children[trimmed] = true
		}
	}
	for _, rootDir := range rootDirs {
		brainDir := filepath.Join(rootDir, "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				scan.Incomplete = true
			}
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			parentID := entry.Name()
			sysDir := filepath.Join(brainDir, parentID, ".system_generated")
			for _, member := range ParseSwarmMembers(filepath.Join(sysDir, "swarm", MembersFileName)) {
				addEdge(parentID, member.ChildID)
			}
			files, err := os.ReadDir(filepath.Join(sysDir, "subagents"))
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					scan.Incomplete = true
				}
				continue
			}
			for _, file := range files {
				if file.IsDir() {
					continue
				}
				if id, ok := strings.CutSuffix(file.Name(), ".json"); ok {
					addEdge(parentID, id)
				}
			}
		}
	}
	return scan
}

func (s *SubagentLinkScan) byParentBucket(parentID string) map[string]struct{} {
	bucket := s.ByParent[parentID]
	if bucket == nil {
		bucket = make(map[string]struct{}, 4)
		s.ByParent[parentID] = bucket
	}
	return bucket
}

// FindParentSessionInRoots 通过子代理描述文件在物理根目录中反查直接父会话 ID。
func FindParentSessionInRoots(rootDirs []string, childID string) string {
	if childID == "" {
		return ""
	}
	for _, rootDir := range rootDirs {
		if rootDir == "" {
			continue
		}
		brainDir := filepath.Join(rootDir, "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || entry.Name() == childID {
				continue
			}
			subFile := filepath.Join(brainDir, entry.Name(), ".system_generated", "subagents", childID+".json")
			if FileExists(subFile) {
				return entry.Name()
			}
		}
	}
	return ""
}
