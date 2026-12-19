package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionSourceLifecycle(t *testing.T) {
	r := NewReader()
	file := filepath.Join(t.TempDir(), "agyhub_summaries_proto.pb")
	writeSummary := func(title string, steps uint64) {
		t.Helper()
		if err := os.WriteFile(file, buildSummaryIndex("session-123", title, steps, "file:///tmp/project%20one"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeSummary("初始标题", 1)
	initial := r.DecodeAgyHubSummaries(file)["session-123"]
	if initial.Title != "初始标题" || initial.StepCount != 1 || initial.WorkspacePath != "/tmp/project one" {
		t.Fatalf("initial production read = %+v", initial)
	}

	writeSummary("修改后的标题", 2)
	modified := r.DecodeAgyHubSummaries(file)["session-123"]
	if modified.Title != "修改后的标题" || modified.StepCount != 2 {
		t.Fatalf("production reader did not observe source update: %+v", modified)
	}

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if sessions := r.DecodeAgyHubSummaries(file); len(sessions) != 0 {
		t.Fatalf("deleted source still returned %d sessions", len(sessions))
	}

	t.Run("CLI history accepts BOM-prefixed JSONL", func(t *testing.T) {
		historyFile := filepath.Join(t.TempDir(), "history.jsonl")
		content := "\ufeff{\"conversationId\":\"session-123\",\"display\":\"BOM title\",\"timestamp\":1}\n"
		if err := os.WriteFile(historyFile, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		conversation, ok := r.ReadCliHistory(historyFile)["session-123"]
		if !ok || conversation.Title != "BOM title" || conversation.StepCount != 1 {
			t.Fatalf("BOM CLI conversation = %+v, exists=%v", conversation, ok)
		}
	})

	t.Run("workflow agent_name in field 17.4.1 marks summary as subagent without field 23", func(t *testing.T) {
		protoFile := filepath.Join(t.TempDir(), "agyhub_summaries_proto.pb")
		buildAgentSummary := func(id, agentName string) []byte {
			summary := append(protoStringField(1, "只读审查仓库"), protoVarintField(2, 72)...)
			if agentName != "" {
				f4 := protoStringField(1, agentName)
				summary = append(summary, protoBytesField(17, protoBytesField(4, f4))...)
			}
			entry := append(protoStringField(1, id), protoBytesField(2, summary)...)
			return protoBytesField(1, entry)
		}
		payload := append(
			buildAgentSummary("workflow-child", "research"),
			append(buildAgentSummary("swarm-coord", "coordinator"), buildAgentSummary("main-chat", "")...)...,
		)
		if err := os.WriteFile(protoFile, payload, 0o600); err != nil {
			t.Fatal(err)
		}
		items := r.DecodeAgyHubSummaries(protoFile)
		if !items["workflow-child"].IsSubagent {
			t.Fatalf("workflow child with agent_name=research must be marked IsSubagent: %+v", items["workflow-child"])
		}
		if items["swarm-coord"].IsSubagent || items["main-chat"].IsSubagent {
			t.Fatalf("coordinator or main chat must remain primary: coord=%+v main=%+v", items["swarm-coord"], items["main-chat"])
		}
	})
}

func buildSummaryIndex(id, title string, steps uint64, workspace string) []byte {
	summary := append(protoStringField(1, title), protoVarintField(2, steps)...)
	summary = append(summary, protoBytesField(9, protoStringField(1, workspace))...)
	entry := append(protoStringField(1, id), protoBytesField(2, summary)...)
	return protoBytesField(1, entry)
}

func protoStringField(field int, value string) []byte {
	return protoBytesField(field, []byte(value))
}

func protoBytesField(field int, value []byte) []byte {
	encoded := protoVarint(uint64(field)<<3 | 2)
	encoded = append(encoded, protoVarint(uint64(len(value)))...)
	return append(encoded, value...)
}

func protoVarintField(field int, value uint64) []byte {
	return append(protoVarint(uint64(field)<<3), protoVarint(value)...)
}

func protoVarint(value uint64) []byte {
	var encoded []byte
	for value > 0x7f {
		encoded = append(encoded, byte(value&0x7f)|0x80)
		value >>= 7
	}
	return append(encoded, byte(value))
}
