package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSubagentDiskParsingTreeAndLinks(t *testing.T) {
	rootDir := t.TempDir()
	rootID := "11111111-1111-1111-1111-111111111111"
	child1 := "22222222-2222-2222-2222-222222222222"
	child2 := "33333333-3333-3333-3333-333333333333"
	grandchild := "44444444-4444-4444-4444-444444444444"

	rootSys := filepath.Join(rootDir, "brain", rootID, ".system_generated")
	if err := os.MkdirAll(filepath.Join(rootSys, "swarm"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(rootSys, "subagents"), 0755); err != nil {
		t.Fatal(err)
	}
	swarmJSON := `{
		"members": {
			"lead": {"conversation_id": "` + rootID + `", "role": "coordinator", "wake_mode": "working"},
			"worker-a": {"conversation_id": "` + child1 + `", "role": "coder", "wake_mode": "working", "applied_model": "gemini-2.5-pro"}
		}
	}`
	if err := os.WriteFile(filepath.Join(rootSys, "swarm", "members.json"), []byte(swarmJSON), 0644); err != nil {
		t.Fatal(err)
	}
	subJSON := `{
		"conversationId": "` + child2 + `",
		"state": "SUBAGENT_STATE_FAILED",
		"spawnStepIndex": 7,
		"subagentDescriptor": {"typeName": "explorer", "role": "very long role description for truncation test"}
	}`
	if err := os.WriteFile(filepath.Join(rootSys, "subagents", child2+".json"), []byte(subJSON), 0644); err != nil {
		t.Fatal(err)
	}

	childSys := filepath.Join(rootDir, "brain", child2, ".system_generated", "subagents")
	if err := os.MkdirAll(childSys, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(childSys, grandchild+".json"), []byte(`{"conversationId":"`+grandchild+`","state":"COMPLETED"}`), 0644); err != nil {
		t.Fatal(err)
	}

	stamp := ComputeSubagentDiskStamp([]string{rootDir}, rootID, 64)
	if stamp == "" {
		t.Fatal("expected non-empty disk stamp")
	}

	entries := ScanSubagentDiskEntries([]string{rootDir}, rootID, 64, 12)
	if len(entries) != 2 {
		t.Fatalf("ScanSubagentDiskEntries len = %d, entries=%+v", len(entries), entries)
	}

	tree := CollectSubagentTreeDisk([]string{rootDir}, rootID, 8)
	if len(tree) != 3 {
		t.Fatalf("CollectSubagentTreeDisk len = %d, tree=%+v", len(tree), tree)
	}
	var foundGrandchild bool
	for _, n := range tree {
		if n.Entry.ChildID == grandchild && n.ParentID == child2 && n.Depth == 2 && n.Entry.FinishedOnDisk {
			foundGrandchild = true
		}
	}
	if !foundGrandchild {
		t.Fatalf("missing depth-2 grandchild in tree: %+v", tree)
	}

	links := ScanBrainSubagentLinks([]string{rootDir}, []string{"preseeded-child"})
	if !links.Children[child1] || !links.Children[child2] || !links.Children[grandchild] || !links.Children["preseeded-child"] {
		t.Fatalf("missing expected children in link scan: %+v", links.Children)
	}
	if parent := FindParentSessionInRoots([]string{rootDir}, grandchild); parent != child2 {
		t.Fatalf("FindParentSessionInRoots = %q, want %q", parent, child2)
	}
}
