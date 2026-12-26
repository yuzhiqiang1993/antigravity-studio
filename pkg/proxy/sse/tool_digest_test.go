package sse

import (
	"bytes"
	"log"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestExtractToolDigest(t *testing.T) {
	t.Run("run_command", func(t *testing.T) {
		args := jsonwire.Object{
			"CommandLine": jsonwire.Scalar("curl -H 'Authorization: Bearer example-secret' https://example.test"),
			"toolSummary": jsonwire.Scalar("Use example-secret to run tests"),
		}
		tc := ExtractToolDigest("run_command", args)
		if tc.Name != "run_command" {
			t.Errorf("expected run_command, got %s", tc.Name)
		}
		if tc.Target != "" || tc.Summary != "" {
			t.Errorf("command arguments leaked into activity digest: %+v", tc)
		}
	})

	t.Run("replace_file_content", func(t *testing.T) {
		args := jsonwire.Object{
			"TargetFile":  jsonwire.Scalar("/Users/alice/workspace/antigravity/frontend/src/ActivityScreen.tsx"),
			"toolSummary": jsonwire.Scalar("Fix activity padding"),
		}
		tc := ExtractToolDigest("replace_file_content", args)
		if tc.Target != "ActivityScreen.tsx" || tc.Summary != "" {
			t.Errorf("file digest must contain only the basename: %+v", tc)
		}
	})

	t.Run("edit_file with Path", func(t *testing.T) {
		args := jsonwire.Object{
			"Path": jsonwire.Scalar("/Users/alice/workspace/antigravity-studio/frontend/src/ActivityStreamRow.tsx"),
		}
		tc := ExtractToolDigest("edit_file", args)
		if tc.Target != "ActivityStreamRow.tsx" {
			t.Errorf("expected target 'ActivityStreamRow.tsx', got '%s'", tc.Target)
		}
	})

	t.Run("write_file with Path", func(t *testing.T) {
		args := jsonwire.Object{
			"Path": jsonwire.Scalar("/Users/alice/workspace/antigravity-studio/pkg/service/session_titles.go"),
		}
		tc := ExtractToolDigest("write_file", args)
		if tc.Target != "session_titles.go" {
			t.Errorf("expected target 'session_titles.go', got '%s'", tc.Target)
		}
	})

	t.Run("view_file with lines", func(t *testing.T) {
		args := jsonwire.Object{
			"AbsolutePath": jsonwire.Scalar("/Users/alice/workspace/ActivityDetail.kt"),
			"StartLine":    jsonwire.Scalar("1"),
			"EndLine":      jsonwire.Scalar("80"),
			"toolSummary":  jsonwire.Scalar("View ActivityDetail.kt lines 1-80"),
		}
		tc := ExtractToolDigest("view_file", args)
		if tc.Target != "ActivityDetail.kt (L1-80)" {
			t.Errorf("expected target 'ActivityDetail.kt (L1-80)', got '%s'", tc.Target)
		}
		if tc.Summary != "" {
			t.Errorf("expected empty boilerplate summary, got '%s'", tc.Summary)
		}
	})

	t.Run("invoke_subagent", func(t *testing.T) {
		args := jsonwire.Object{
			"Role": jsonwire.Scalar("Codebase Researcher"),
		}
		tc := ExtractToolDigest("invoke_subagent", args)
		if tc.Target != "" {
			t.Errorf("free-form role leaked into activity digest: %+v", tc)
		}
	})

	for _, tc := range []struct {
		name string
		args jsonwire.Object
	}{
		{"unknown command", jsonwire.Object{"CommandLine": jsonwire.Scalar("echo example-secret"), "toolSummary": jsonwire.Scalar("example-secret")}},
		{"search", jsonwire.Object{"Query": jsonwire.Scalar("example-secret"), "toolSummary": jsonwire.Scalar("example-secret")}},
		{"URL", jsonwire.Object{"Url": jsonwire.Scalar("https://example-secret@example.test/path"), "toolSummary": jsonwire.Scalar("example-secret")}},
		{"view_file", jsonwire.Object{"AbsolutePath": jsonwire.Scalar("https://example.test/path?token=example-secret"), "toolSummary": jsonwire.Scalar("example-secret")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractToolDigest(tc.name, tc.args)
			if got.Target != "" || got.Summary != "" {
				t.Errorf("free-form arguments leaked into activity digest: %+v", got)
			}
		})
	}
}

func TestStreamObserverToolCallDetection(t *testing.T) {
	geminiChunk := []byte("data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"functionCall\":{\"id\":\"call_1\",\"name\":\"run_command\",\"args\":{\"CommandLine\":\"task test\"}}}]}}]}}\n\n")
	obs := NewStreamObserver(nil)
	if err := obs.FeedBytes(geminiChunk); err != nil {
		t.Fatalf("unexpected FeedBytes error: %v", err)
	}
	if obs.toolCallName != "run_command" {
		t.Errorf("expected obs.toolCallName 'run_command', got '%s'", obs.toolCallName)
	}
	if len(obs.toolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(obs.toolCalls))
	}
	if obs.toolCalls[0].Target != "" {
		t.Errorf("command leaked into observed activity: %+v", obs.toolCalls[0])
	}

	openaiChunk := []byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"id\":\"call_2\",\"function\":{\"name\":\"replace_file_content\",\"arguments\":\"{\\\"TargetFile\\\":\\\"/path/to/main.go\\\"}\"}}]}}]}\n\n")
	obs2 := NewStreamObserver(nil)
	if err := obs2.FeedBytes(openaiChunk); err != nil {
		t.Fatalf("unexpected FeedBytes error: %v", err)
	}
	if obs2.toolCallName != "replace_file_content" {
		t.Errorf("expected obs2.toolCallName 'replace_file_content', got '%s'", obs2.toolCallName)
	}
	if len(obs2.toolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(obs2.toolCalls))
	}
	if obs2.toolCalls[0].Target != "main.go" {
		t.Errorf("expected target 'main.go', got '%s'", obs2.toolCalls[0].Target)
	}
}

func TestStreamObserverLiveActivity(t *testing.T) {
	obs := NewStreamObserver(nil)
	var events []string
	obs.SetActivityCallback(func(kind, toolName, target string) {
		events = append(events, kind+":"+toolName+":"+target)
	})

	frames := "" +
		"data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"reasoning...\",\"thought\":true}]}}]}\n\n" +
		"data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"hello\"}]}}]}\n\n" +
		"data: {\"candidates\":[{\"content\":{\"parts\":[{\"functionCall\":{\"name\":\"view_file\",\"args\":{\"AbsolutePath\":\"/repo/composer_hud.js\",\"StartLine\":\"1\",\"EndLine\":\"20\"}}}]}}]}\n\n"
	if err := obs.FeedBytes([]byte(frames)); err != nil {
		t.Fatalf("FeedBytes failed: %v", err)
	}
	want := []string{
		"thinking::",
		"responding::",
		"tool_call:view_file:composer_hud.js (L1-20)",
	}
	if len(events) != len(want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events[%d] = %q, want %q", i, events[i], want[i])
		}
	}
}

func TestStreamObserverLiveActivityMultiProtocolAndEmptyThoughtGuard(t *testing.T) {
	t.Run("gemini empty thought placeholder does not trigger thinking", func(t *testing.T) {
		obs := NewStreamObserver(nil)
		var events []string
		obs.SetActivityCallback(func(kind, toolName, target string) {
			events = append(events, kind+":"+toolName+":"+target)
		})
		frames := "" +
			"data: {\"candidates\":[{\"content\":{\"parts\":[{\"thought\":true,\"text\":\"\"}]}}]}\n\n" +
			"data: {\"candidates\":[{\"content\":{\"parts\":[{\"thought\":true,\"text\":\"   \"}]}}]}\n\n" +
			"data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"done\"}]}}]}\n\n"
		if err := obs.FeedBytes([]byte(frames)); err != nil {
			t.Fatalf("FeedBytes failed: %v", err)
		}
		if len(events) != 1 || events[0] != "responding::" {
			t.Fatalf("events = %v, want [responding::]", events)
		}
	})

	t.Run("openai chat delta.reasoning and camelCase toolCalls", func(t *testing.T) {
		obs := NewStreamObserver(nil)
		var events []string
		obs.SetActivityCallback(func(kind, toolName, target string) {
			events = append(events, kind+":"+toolName+":"+target)
		})
		frames := "" +
			"data: {\"choices\":[{\"delta\":{\"reasoning\":\"step 1\"}}]}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"toolCalls\":[{\"id\":\"c1\",\"function\":{\"name\":\"edit_file\",\"arguments\":\"{\\\"file_path\\\":\\\"/repo/a.go\\\"}\"}}]}}]}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"toolCalls\":[{\"function\":{\"arguments\":\"more\"}}]}}]}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n"
		if err := obs.FeedBytes([]byte(frames)); err != nil {
			t.Fatalf("FeedBytes failed: %v", err)
		}
		want := []string{"thinking::", "tool_call:edit_file:a.go", "responding::"}
		if len(events) != len(want) {
			t.Fatalf("events = %v, want %v", events, want)
		}
		for i := range want {
			if events[i] != want[i] {
				t.Fatalf("events[%d] = %q, want %q", i, events[i], want[i])
			}
		}
	})

	t.Run("openai responses reasoning item and custom_tool_call", func(t *testing.T) {
		obs := NewStreamObserver(nil)
		var events []string
		obs.SetActivityCallback(func(kind, toolName, target string) {
			events = append(events, kind+":"+toolName+":"+target)
		})
		frames := "" +
			"data: {\"type\":\"response.output_item.added\",\"item\":{\"type\":\"reasoning\"}}\n\n" +
			"data: {\"type\":\"response.output_item.added\",\"item\":{\"type\":\"custom_tool_call\",\"name\":\"delete_file\"}}\n\n" +
			"data: {\"type\":\"response.custom_tool_call_input.delta\",\"delta\":\"{\\\"path\\\":\\\"/tmp/x.go\\\"}\"}\n\n" +
			"data: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"custom_tool_call\",\"status\":\"completed\",\"call_id\":\"c2\",\"name\":\"delete_file\",\"input\":\"{\\\"path\\\":\\\"/tmp/x.go\\\"}\"}}\n\n"
		if err := obs.FeedBytes([]byte(frames)); err != nil {
			t.Fatalf("FeedBytes failed: %v", err)
		}
		want := []string{"thinking::", "tool_call:delete_file:", "tool_call:delete_file:x.go"}
		if len(events) != len(want) {
			t.Fatalf("events = %v, want %v", events, want)
		}
		for i := range want {
			if events[i] != want[i] {
				t.Fatalf("events[%d] = %q, want %q", i, events[i], want[i])
			}
		}
	})

	t.Run("anthropic content_block_start text immediately enters responding", func(t *testing.T) {
		obs := NewStreamObserver(nil)
		var events []string
		obs.SetActivityCallback(func(kind, toolName, target string) {
			events = append(events, kind+":"+toolName+":"+target)
		})
		frames := "" +
			"data: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"thinking\"}}\n\n" +
			"data: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n" +
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"hi\"}}\n\n"
		if err := obs.FeedBytes([]byte(frames)); err != nil {
			t.Fatalf("FeedBytes failed: %v", err)
		}
		want := []string{"thinking::", "responding::"}
		if len(events) != len(want) {
			t.Fatalf("events = %v, want %v", events, want)
		}
		for i := range want {
			if events[i] != want[i] {
				t.Fatalf("events[%d] = %q, want %q", i, events[i], want[i])
			}
		}
	})
}

func TestToolSummaryIndexKeepsNameAndIDSeparate(t *testing.T) {
	var tools observedTools
	for i := range 32 {
		tools.recordToolCall(model.ActivityToolCall{Name: "read", ID: strconv.Itoa(i)})
	}
	tools.recordToolCall(model.ActivityToolCall{Name: "other", ID: "2"})
	tools.recordToolCall(model.ActivityToolCall{Name: "2", ID: "other"})
	tools.recordToolCall(model.ActivityToolCall{Name: "other", ID: "2", Target: "a.go"})
	tools.recordToolCall(model.ActivityToolCall{Name: "2", Target: "b.go"})
	if len(tools.toolCalls) != 34 || tools.toolCalls[2].Target != "" || tools.toolCalls[32].Target != "a.go" || tools.toolCalls[33].Target != "b.go" {
		t.Fatal("同名或同 ID 的工具摘要合并到了错误的调用")
	}
}

func TestObservedToolBoundsAndContinuation(t *testing.T) {
	o := NewStreamObserver(nil)
	for i := range maxGuardCalls {
		o.recordToolCall(model.ActivityToolCall{Name: "read_file", ID: strconv.Itoa(i)})
	}
	// 无 ID 的分片补给第一条同名调用，显式 ID 仅更新匹配项。
	o.recordToolCall(model.ActivityToolCall{Name: "read_file", Target: "a.go"})
	o.recordToolCall(model.ActivityToolCall{Name: "read_file", ID: "1", Target: "b.go"})
	if o.truncated || len(o.toolCalls) != maxGuardCalls || o.toolCalls[0].ID != "0" || o.toolCalls[0].Target != "a.go" || o.toolCalls[1].Target != "b.go" {
		t.Fatal("摘要在上限内重复或错配")
	}
	o.BeginContinuation()
	if len(o.previousTurns.ToolCalls) != 0 || o.index != nil || o.bytes != 0 || o.truncated {
		t.Fatal("跨轮保留了旧索引或摘要")
	}
	o.recordToolCall(model.ActivityToolCall{Name: "a", ID: "0", Target: strings.Repeat("x", maxGuardToolBytes-2)})
	if o.truncated || o.bytes != maxGuardToolBytes {
		t.Fatal("未达到单轮字节上限就省略摘要")
	}
	o.recordToolCall(model.ActivityToolCall{Name: "a", Summary: "!"})
	if !o.truncated || o.toolCalls[0].Summary != "" || o.bytes != maxGuardToolBytes {
		t.Fatal("更新已有摘要突破了字节上限")
	}
	o.recordToolCall(model.ActivityToolCall{Name: "a", Target: "x"})
	if o.bytes != 3 || o.toolCalls[0].ID != "0" {
		t.Fatal("替换短摘要未释放旧字节或覆盖了 ID")
	}
}

func TestToolDigestOverflowDoesNotAffectPassthrough(t *testing.T) {
	var warning bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&warning)
	var stream strings.Builder
	for i := range maxGuardCalls + 2 {
		stream.WriteString(`data: {"choices":[{"delta":{"tool_calls":[{"id":"` + strconv.Itoa(i) + `","function":{"name":"private_tool"}}]}}]}` + "\n\n")
	}
	stream.WriteString(`data: {"choices":[{"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}` + "\n\ndata: [DONE]\n\n")
	w := httptest.NewRecorder()
	metrics, err := StreamSSEThrough(w, strings.NewReader(stream.String()), nil)
	if err != nil || w.Body.String() != stream.String() || metrics.ResponseError || !metrics.UsageComplete || metrics.TotalTokens != 8 {
		t.Fatalf("工具摘要溢出改变了转发或计费: %v", err)
	}
	if len(metrics.ToolCalls) != maxGuardCalls || strings.Count(warning.String(), "部分摘要已省略") != 1 || strings.Contains(warning.String(), "private_tool") {
		t.Fatalf("摘要上限或无敏感信息的单次告警失效: count=%d", len(metrics.ToolCalls))
	}
}
