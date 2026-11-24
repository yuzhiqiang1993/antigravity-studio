package service

import (
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

type sessionSubagentLinkScan struct {
	children   map[string]bool
	byParent   map[string]map[string]struct{}
	incomplete bool
}

// scanSessionSubagentLinks 在同一次磁盘目录扫描中聚合子代理标记及直接父子邻接关系。
func scanSessionSubagentLinks(s *StudioService, candidates []sessionCandidate) sessionSubagentLinkScan {
	var preseeded []string
	for _, candidate := range candidates {
		if candidate.index != nil && candidate.index.IsSubagent {
			preseeded = append(preseeded, candidate.id)
		}
	}
	res := session.ScanBrainSubagentLinks(sessionRootDirs(sessionRoots(s)), preseeded)
	return sessionSubagentLinkScan{
		children:   res.Children,
		byParent:   res.ByParent,
		incomplete: res.Incomplete,
	}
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

func collectCascadeDeleteSubagentIDs(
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
