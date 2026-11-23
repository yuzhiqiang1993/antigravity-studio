package service

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

// transcriptHasSubagentMarker checks only the first five lines. ReadString keeps
// arbitrarily long lines valid; the buffered reader may read ahead into the tail.
func transcriptHasSubagentMarker(transcript io.Reader) bool {
	reader := bufio.NewReader(transcript)
	for i := 0; i < 5; i++ {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return false
		}
		if i == 0 && (strings.Contains(line, `When you are done, call the finish tool with your result.\n</USER_REQUEST>`) ||
			strings.Contains(line, "When you are done, call the finish tool with your result.\n</USER_REQUEST>")) {
			return true
		}
		if strings.Contains(line, "reply to your parent") ||
			strings.Contains(line, "You are a specialized") ||
			strings.Contains(line, "You are an agent") ||
			strings.Contains(line, "pipeline coordinator") ||
			(strings.Contains(line, "**Task**:") && strings.Contains(line, "**Additional Context**:")) {
			return true
		}
		if err != nil {
			return false
		}
	}
	return false
}

type sessionSubagentLinkScan struct {
	children   map[string]bool
	byParent   map[string]map[string]struct{}
	incomplete bool
}

// scanSessionSubagentLinks 在同一次磁盘目录扫描中聚合子代理标记及直接父子邻接关系。
func (s *StudioService) scanSessionSubagentLinks(candidates []sessionCandidate) sessionSubagentLinkScan {
	scan := sessionSubagentLinkScan{
		children: make(map[string]bool),
		byParent: make(map[string]map[string]struct{}),
	}
	addEdge := func(parentID, childID string) {
		p := strings.TrimSpace(parentID)
		c := strings.TrimSpace(childID)
		if c == "" {
			return
		}
		scan.children[c] = true
		if p == "" || p == c {
			return
		}
		bucket := scan.byParent[p]
		if bucket == nil {
			bucket = make(map[string]struct{}, 4)
			scan.byParent[p] = bucket
		}
		bucket[c] = struct{}{}
	}

	for _, candidate := range candidates {
		if candidate.index != nil && candidate.index.IsSubagent {
			scan.children[candidate.id] = true
		}
	}
	for _, root := range s.sessionRoots() {
		brainDir := filepath.Join(root.rootDir, "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				scan.incomplete = true
			}
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			parentID := entry.Name()
			sysDir := filepath.Join(brainDir, parentID, ".system_generated")
			for _, member := range parseHUDSubagentSwarmMembers(filepath.Join(sysDir, "swarm", "members.json")) {
				addEdge(parentID, member.cid)
			}
			subagentDir := filepath.Join(sysDir, "subagents")
			files, err := os.ReadDir(subagentDir)
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					scan.incomplete = true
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

func countDescendantSubagents(rootID string, byParent map[string]map[string]struct{}) int {
	if rootID == "" || len(byParent[rootID]) == 0 {
		return 0
	}
	return len(collectDescendantSubagentIDs([]string{rootID}, byParent, nil))
}

func collectDescendantSubagentIDs(
	rootIDs []string,
	byParent map[string]map[string]struct{},
	protected map[string]bool,
) []string {
	if len(rootIDs) == 0 || len(byParent) == 0 {
		return nil
	}
	type queueItem struct {
		id    string
		depth int
	}
	visited := make(map[string]bool, len(rootIDs)*2)
	queue := make([]queueItem, 0, len(rootIDs))
	for _, raw := range rootIDs {
		id := strings.TrimSpace(raw)
		if id == "" || visited[id] {
			continue
		}
		visited[id] = true
		queue = append(queue, queueItem{id: id, depth: 0})
	}

	const maxCascadeDepth = 8
	var out []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= maxCascadeDepth {
			continue
		}
		for childID := range byParent[cur.id] {
			if childID == "" || visited[childID] {
				continue
			}
			visited[childID] = true
			if protected != nil && protected[childID] {
				continue
			}
			out = append(out, childID)
			queue = append(queue, queueItem{id: childID, depth: cur.depth + 1})
		}
	}
	return out
}

func (s *StudioService) collectCascadeDeleteSubagentIDs(
	deletingIDs []string,
	candidates []sessionCandidate,
	scan sessionSubagentLinkScan,
) map[string]bool {
	protected := make(map[string]bool, len(deletingIDs))
	deletingSet := make(map[string]bool, len(deletingIDs))
	for _, id := range deletingIDs {
		deletingSet[id] = true
		protected[id] = true
	}
	for _, cand := range candidates {
		if deletingSet[cand.id] || scan.children[cand.id] {
			continue
		}
		protected[cand.id] = true
	}
	descendants := collectDescendantSubagentIDs(deletingIDs, scan.byParent, protected)
	out := make(map[string]bool, len(descendants))
	for _, cid := range descendants {
		if session.IsValidSessionID(cid) {
			out[cid] = true
		}
	}
	return out
}

func parseActivityModelIdentityJSON(raw string) model.ActivityModelIdentity {
	if strings.TrimSpace(raw) == "" {
		return model.ActivityModelIdentity{}
	}
	var out model.ActivityModelIdentity
	if json.Unmarshal([]byte(raw), &out) != nil {
		return model.ActivityModelIdentity{}
	}
	return out
}

func hasSessionPresenceInRoot(rootDir, sessionID string) bool {
	if rootDir == "" || !session.IsValidSessionID(sessionID) {
		return false
	}
	if fileExists(conversationDBPath(rootDir, sessionID)) ||
		fileExists(conversationStoreFilePath(rootDir, sessionID, ".pb")) {
		return true
	}
	_, err := os.Stat(filepath.Join(rootDir, "brain", sessionID))
	return err == nil
}
