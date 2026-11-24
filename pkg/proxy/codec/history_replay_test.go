package codec

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"
	"time"
)

func TestHistoryReplayCommitOrdering(t *testing.T) {
	var cache HistoryReplayCache
	release, generation, err := cache.Acquire(context.Background(), "s")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, _, err := cache.Acquire(ctx, "s"); err != context.DeadlineExceeded {
		t.Fatalf("continuation did not wait for commit: %v", err)
	}
	cache.Clear()
	cache.Store("s", [32]byte{}, &HistoryReplayReceipt{}, generation)
	if len(cache.entries) != 0 {
		t.Fatal("old handler repopulated cleared cache")
	}
	release()
	release, generation, err = cache.Acquire(context.Background(), "s")
	if err != nil {
		t.Fatal(err)
	}
	cache.Store("s", [32]byte{}, &HistoryReplayReceipt{}, generation)
	release()
	if len(cache.gates) != 0 || len(cache.entries) != 1 {
		t.Fatal("gate leaked or new generation failed")
	}
}

func TestHistoryReplayBoundsAndInvalidation(t *testing.T) {
	var cache HistoryReplayCache
	var scope [32]byte
	receipt := &HistoryReplayReceipt{}
	for i := 0; i < 1100; i++ {
		cache.Store(fmt.Sprint(i), scope, receipt)
	}
	if len(cache.entries) != 1024 {
		t.Fatalf("unbounded cache: %d", len(cache.entries))
	}
	if _, exists := cache.entries["0"]; exists {
		t.Fatal("oldest receipt not evicted")
	}
	cache.Store("1099", scope, nil)
	if _, exists := cache.entries["1099"]; exists {
		t.Fatal("nil receipt did not invalidate")
	}
	cache.Clear()
	if len(cache.entries) != 0 {
		t.Fatal("cache did not clear")
	}
	observer := NewHistoryReplayObserver()
	observer.Observe(NeutralChunk{Kind: NeutralChunkReasoning, Text: "think"})
	for i := 0; i < 129; i++ {
		observer.Observe(NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: i, ToolID: fmt.Sprint(i), ToolName: "lookup"})
	}
	if observer.Receipt() != nil || len(observer.tools) > 128 {
		t.Fatal("oversized turn retained a receipt")
	}
}

func TestHistoryReplayScopeAndToolTurn(t *testing.T) {
	observer := NewHistoryReplayObserver()
	observer.Observe(NeutralChunk{Kind: NeutralChunkReasoning, Text: "think"})
	observer.Observe(NeutralChunk{Kind: NeutralChunkReasoning, Text: " carefully"})
	observer.Observe(NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: 0, ToolID: "A"})
	observer.Observe(NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: 0, ToolName: "lookup"})
	scope := sha256.Sum256([]byte("provider/model/credentials"))
	for _, tc := range []struct {
		name, session, reasoning, id string
		newUser, otherScope          bool
	}{
		{name: "own tool continuation", session: "s", reasoning: "think carefully", id: "A"},
		{name: "other session", session: "other", reasoning: "think carefully", id: "A"},
		{name: "other model", session: "s", reasoning: "think carefully", id: "A", otherScope: true},
		{name: "changed reasoning", session: "s", reasoning: "foreign", id: "A"},
		{name: "changed tool", session: "s", reasoning: "think carefully", id: "B"},
		{name: "new user turn", session: "s", reasoning: "think carefully", id: "A", newUser: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cache HistoryReplayCache
			cache.Store("s", scope, observer.Receipt())
			req := &NeutralRequest{Messages: []NeutralMessage{
				{Role: NeutralRoleAssistant, Contents: []NeutralContent{{Kind: NeutralContentThinking, Text: "older"}}},
				{Role: NeutralRoleUser, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "run"}}},
				{Role: NeutralRoleAssistant, Contents: []NeutralContent{{Kind: NeutralContentThinking, Text: tc.reasoning}, {Kind: NeutralContentToolCall, ToolCallID: tc.id, ToolName: "lookup"}}},
				{Role: NeutralRoleTool, Contents: []NeutralContent{{Kind: NeutralContentToolResult, ToolCallID: tc.id}}},
			}}
			if tc.newUser {
				req.Messages = append(req.Messages, NeutralMessage{Role: NeutralRoleUser})
			}
			requestScope := scope
			if tc.otherScope {
				requestScope = sha256.Sum256([]byte("other"))
			}
			cache.Allow(req, tc.session, requestScope)
			want := tc.name == "own tool continuation"
			if req.Messages[2].Contents[0].replayable != want || req.Messages[0].Contents[0].replayable {
				t.Fatalf("reasoning provenance: %+v", req.Messages)
			}
		})
	}
}
