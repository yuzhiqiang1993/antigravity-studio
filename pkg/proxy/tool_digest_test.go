package proxy

import (
	"testing"
)

func TestExtractToolDigest(t *testing.T) {
	t.Run("run_command", func(t *testing.T) {
		args := map[string]any{
			"CommandLine": "curl -H 'Authorization: Bearer example-secret' https://example.test",
			"toolSummary": "Use example-secret to run tests",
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
		args := map[string]any{
			"TargetFile":  "/Users/fixture/workspace/antigravity/frontend/src/ActivityScreen.tsx",
			"toolSummary": "Fix activity padding",
		}
		tc := ExtractToolDigest("replace_file_content", args)
		if tc.Target != "ActivityScreen.tsx" || tc.Summary != "" {
			t.Errorf("file digest must contain only the basename: %+v", tc)
		}
	})

	t.Run("edit_file with Path", func(t *testing.T) {
		args := map[string]any{
			"Path": "/Users/fixture/workspace/antigravity-studio-core/frontend/src/ActivityStreamRow.tsx",
		}
		tc := ExtractToolDigest("edit_file", args)
		if tc.Target != "ActivityStreamRow.tsx" {
			t.Errorf("expected target 'ActivityStreamRow.tsx', got '%s'", tc.Target)
		}
	})

	t.Run("write_file with Path", func(t *testing.T) {
		args := map[string]any{
			"Path": "/Users/fixture/workspace/antigravity-studio-core/pkg/service/session_titles.go",
		}
		tc := ExtractToolDigest("write_file", args)
		if tc.Target != "session_titles.go" {
			t.Errorf("expected target 'session_titles.go', got '%s'", tc.Target)
		}
	})

	t.Run("view_file with lines", func(t *testing.T) {
		args := map[string]any{
			"AbsolutePath": "/Users/fixture/workspace/ActivityDetail.kt",
			"StartLine":    "1",
			"EndLine":      "80",
			"toolSummary":  "View ActivityDetail.kt lines 1-80",
		}
		tc := ExtractToolDigest("view_file", args)
		if tc.Target != "ActivityDetail.kt (L1-80)" {
			t.Errorf("expected target 'ActivityDetail.kt (L1-80)', got '%s'", tc.Target)
		}
		// 自由文本摘要不进入常规日志。
		if tc.Summary != "" {
			t.Errorf("expected empty boilerplate summary, got '%s'", tc.Summary)
		}
	})

	t.Run("invoke_subagent", func(t *testing.T) {
		args := map[string]any{
			"Role": "Codebase Researcher",
		}
		tc := ExtractToolDigest("invoke_subagent", args)
		if tc.Target != "" {
			t.Errorf("free-form role leaked into activity digest: %+v", tc)
		}
	})

	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"unknown command", map[string]any{"CommandLine": "echo example-secret", "toolSummary": "example-secret"}},
		{"search", map[string]any{"Query": "example-secret", "toolSummary": "example-secret"}},
		{"URL", map[string]any{"Url": "https://example-secret@example.test/path", "toolSummary": "example-secret"}},
		{"view_file", map[string]any{"AbsolutePath": "https://example.test/path?token=example-secret", "toolSummary": "example-secret"}},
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
	// 验证 Gemini 格式的 functionCall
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

	// 验证 OpenAI 格式的 tool_calls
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

func TestStreamObserverLiveActivityAndAuxiliaryLock(t *testing.T) {
	obs := NewStreamObserver(nil)
	var events []string
	obs.SetActivityCallback(func(kind, toolName, target string) {
		events = append(events, kind+":"+toolName+":"+target)
	})

	// 1. 思考分片 -> 回复正文 -> 文件查看工具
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

	// 2. 辅助任务锁定（上下文压缩期间即使流式返回摘要也不覆盖为普通生成）
	reg := NewInFlightRegistry()
	reqComp := reg.RegisterSession(nil, "conv-lock", "app", "a@test.com", "gemini-3-flash", false, true)
	reg.SetLiveAction(reqComp, "compression_task", "", "", true)
	reg.SetLiveAction(reqComp, "responding", "", "", false)
	active := reg.GetActiveSessions()
	if len(active) != 1 || active[0].ActionKind != "compression_task" {
		t.Fatalf("expected locked compression_task action, got %+v", active)
	}
}
