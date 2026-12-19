package codec

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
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

func TestResponsesReplayIdentityAndGeneration(t *testing.T) {
	const args = `{"n":9007199254740993}`
	scope := [32]byte{1}
	var cache ResponsesReasoningCache
	generation := cache.Begin("s", scope, true)
	bundle := ResponsesReasoningBundle{CallID: "one", ToolName: "lookup", CanonicalArgs: args,
		PrefixItems: []jsonwire.Object{{"type": jsonwire.Scalar("reasoning"), "encrypted_content": jsonwire.Scalar("first")}}}
	store := func() { cache.Store("s", scope, []ResponsesReasoningBundle{bundle}, generation) }
	check := func(id, rawArgs string, synthetic, want bool) {
		t.Helper()
		req := &NeutralRequest{Messages: []NeutralMessage{{Role: NeutralRoleAssistant, Contents: []NeutralContent{{
			Kind: NeutralContentToolCall, ToolName: "lookup", ToolCallID: id, Arguments: rawArgs, syntheticCallID: synthetic,
		}}}}}
		cache.Attach(req, "s", scope, generation)
		if got := req.Messages[0].Contents[0].responsesReplay != nil; got != want {
			t.Fatalf("id=%q args=%q synthetic=%t replay=%t, want %t", id, rawArgs, synthetic, got, want)
		}
	}
	store()
	check("one", args, false, true)
	check("different", args, false, false)
	check("one", `{"n":9007199254740992}`, false, false)
	check("generated", args, true, true)
	bundle.CallID = "two"
	store()
	check("generated", args, true, false)
	check("two", args, false, true)
	cache.Clear()
	store()
	generation = cache.Begin("s", scope, true)
	check("two", args, false, false)
	store()
	cache.Begin("s", scope, false)
	check("two", args, false, false)
	store()
	cache.Begin("s", [32]byte{2}, true)
	check("two", args, false, false)
}

func TestResponsesReplayStaysWithCallAfterHistoryPruning(t *testing.T) {
	const raw = `{"contents":[{"role":"user","parts":[{"text":"run"}]},{"role":"model","parts":[{"text":"thought only","thought":true}]},{"role":"model","parts":[{"text":"discard this too","thought":true},{"functionCall":{"id":"call_a","name":"lookup","args":{"n":1}}},{"functionCall":{"id":"call_b","name":"lookup","args":{"n":2}}}]},{"role":"user","parts":[{"functionResponse":{"id":"call_a","name":"lookup","response":{}}},{"functionResponse":{"id":"call_b","name":"lookup","response":{}}}]}]}`
	req, err := ParseInboundRequestWithDiagnostics([]byte(raw), true, nil, DownstreamGemini)
	if err != nil {
		t.Fatal(err)
	}
	var cache ResponsesReasoningCache
	var scope [32]byte
	generation := cache.Begin("fixture", scope, true)
	cache.Store("fixture", scope, []ResponsesReasoningBundle{{
		CallID: "call_a", ToolName: "lookup", CanonicalArgs: `{"n":1}`,
		PrefixItems: []jsonwire.Object{{"type": jsonwire.Scalar("reasoning"), "encrypted_content": jsonwire.Scalar("fixture-for-a")}},
	}}, generation)
	cache.Attach(req, "fixture", scope, generation)

	encode := func() []jsonwire.Object {
		t.Helper()
		body, err := BuildUpstreamBody("openai_responses", req, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		var wire struct{ Input []jsonwire.Object }
		if err := json.Unmarshal(body, &wire); err != nil {
			t.Fatal(err)
		}
		return wire.Input
	}
	got := encode()
	if len(got) != 6 || got[1].Text("encrypted_content") != "fixture-for-a" || got[2].Text("call_id") != "call_a" || got[3].Text("call_id") != "call_b" {
		t.Fatalf("replay shifted after pruning: %+v", got)
	}
	if len(req.Messages) != 5 || len(req.Messages[2].Contents) != 3 {
		t.Fatalf("encoding changed original history: %+v", req.Messages)
	}
	req.Messages[2].Contents[1].ToolCallID = "replaced"
	for _, item := range encode() {
		if item.Text("type") == "reasoning" {
			t.Fatalf("reused replay for a replaced call: %+v", item)
		}
	}
	req.Messages[2].Contents[1].ToolCallID = "call_a"
	cache.Attach(req, "fixture", [32]byte{1}, generation)
	for _, item := range encode() {
		if item.Text("type") == "reasoning" {
			t.Fatalf("retained replay across scopes: %+v", item)
		}
	}
}

func TestResponsesReplayKeepsEachPrefixNextToItsCall(t *testing.T) {
	var cache ResponsesReasoningCache
	var scope [32]byte
	req := &NeutralRequest{Messages: []NeutralMessage{{Role: NeutralRoleAssistant}}}
	for _, id := range []string{"a", "b"} {
		cache.Store("session", scope, []ResponsesReasoningBundle{{CallID: id, ToolName: "lookup", CanonicalArgs: "{}",
			PrefixItems: []jsonwire.Object{{"type": jsonwire.Scalar("reasoning"), "encrypted_content": jsonwire.Scalar("for-" + id)}},
		}}, 0)
		req.Messages[0].Contents = append(req.Messages[0].Contents, NeutralContent{Kind: NeutralContentToolCall, ToolCallID: id, ToolName: "lookup", Arguments: "{}"})
	}
	cache.Attach(req, "session", scope, 0)
	body, err := BuildOpenAIResponsesRequestBody(req, nil, nil)
	var wire struct{ Input []jsonwire.Object }
	if err != nil || json.Unmarshal(body, &wire) != nil || len(wire.Input) != 4 || wire.Input[0].Text("encrypted_content") != "for-a" || wire.Input[1].Text("call_id") != "a" || wire.Input[2].Text("encrypted_content") != "for-b" || wire.Input[3].Text("call_id") != "b" {
		t.Fatalf("回放顺序被改变: %v %s", err, body)
	}
}

func TestResponsesObserverDropsOversizedTurn(t *testing.T) {
	obs := NewResponsesReasoningObserver()
	obs.Observe(NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: jsonwire.Object{"encrypted_content": jsonwire.Scalar("short")}})
	obs.Observe(NeutralChunk{Kind: NeutralChunkToolCall, ToolID: "call", ToolName: "lookup", ArgsText: strings.Repeat("a", maxResponsesObservationBytes), IsComplete: true})
	if bundles := obs.Bundles(); len(bundles) != 0 || !obs.disabled || len(obs.pendingPrefix) != 0 || obs.firstTool != nil {
		t.Fatal("超限调用仍保留加密推理状态")
	}
}

func TestResponsesReasoningCacheFIFOEvictionAndGlobalByteBudget(t *testing.T) {
	var cache ResponsesReasoningCache
	scope := [32]byte{9}
	gen := cache.Begin("sess", scope, true)

	// 单会话存入 maxResponsesBundlesPerSession + 5 个束：淘汰最旧 5 个，保留最近 128 个。
	for i := 0; i < maxResponsesBundlesPerSession+5; i++ {
		cache.Store("sess", scope, []ResponsesReasoningBundle{{
			CallID:        fmt.Sprintf("call_%d", i),
			ToolName:      "lookup",
			CanonicalArgs: fmt.Sprintf(`{"i":%d}`, i),
			PrefixItems:   []jsonwire.Object{{"type": jsonwire.Scalar("reasoning"), "encrypted_content": jsonwire.Scalar("blob")}},
		}}, gen)
	}
	hasCall := func(sessionID string, i int) bool {
		req := &NeutralRequest{Messages: []NeutralMessage{{Role: NeutralRoleAssistant, Contents: []NeutralContent{{
			Kind: NeutralContentToolCall, ToolCallID: fmt.Sprintf("call_%d", i), ToolName: "lookup", Arguments: fmt.Sprintf(`{"i":%d}`, i),
		}}}}}
		cache.Attach(req, sessionID, scope, gen)
		return req.Messages[0].Contents[0].responsesReplay != nil
	}
	if hasCall("sess", 0) || hasCall("sess", 4) {
		t.Fatal("expected oldest 5 bundles to be evicted in FIFO order")
	}
	if !hasCall("sess", 5) || !hasCall("sess", maxResponsesBundlesPerSession+4) {
		t.Fatal("expected recent 128 bundles to be preserved instead of wiping session cache")
	}

	// 全局字节预算：写入超过 32 MiB 后按 LRU 淘汰最旧会话，且总字节不超过预算。
	cache.Clear()
	bigPayload := strings.Repeat("x", 1<<20) // ~1 MiB per bundle
	gen = cache.Begin("s0", scope, true)
	for s := 0; s < 40; s++ {
		sid := fmt.Sprintf("s%d", s)
		cache.Store(sid, scope, []ResponsesReasoningBundle{{
			CallID:        "c",
			ToolName:      "lookup",
			CanonicalArgs: `{}`,
			PrefixItems:   []jsonwire.Object{{"type": jsonwire.Scalar("reasoning"), "encrypted_content": jsonwire.Scalar(bigPayload)}},
		}}, gen)
	}
	if cache.totalBytes > maxResponsesCacheTotalBytes {
		t.Fatalf("totalBytes = %d exceeds budget %d", cache.totalBytes, maxResponsesCacheTotalBytes)
	}
	if _, exists := cache.entries["s0"]; exists {
		t.Fatal("expected oldest session s0 to be evicted by global byte budget")
	}
	if _, exists := cache.entries["s39"]; !exists {
		t.Fatal("expected most recent session s39 to be retained")
	}
}
