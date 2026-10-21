package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatTitleCandidateCleansModelOutput(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		isZh bool
		want string
	}{
		{name: "numbered list marker", raw: "1. 制作介绍 Studio 用法的网页", isZh: true, want: "制作介绍 Studio 用法的网页"},
		{name: "bullet marker", raw: "- 排查登录回调返回 403 的原因", isZh: true, want: "排查登录回调返回 403 的原因"},
		{name: "quoted", raw: `“优化会话列表加载”`, isZh: true, want: "优化会话列表加载"},
		{name: "trailing sentence", raw: "排查代理连接超时。这条标题说明了目标。", isZh: true, want: "排查代理连接超时"},
		{name: "extra spaces", raw: "重构   会话   列表   卡片", isZh: true, want: "重构 会话 列表 卡片"},
		{name: "empty", raw: "   ", isZh: true, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatTitleCandidate(tt.raw, tt.isZh); got != tt.want {
				t.Fatalf("formatTitleCandidate(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

// 超长标题应优先在分句标点处收尾，而不是硬切到一半。
func TestFormatTitleCandidateTrimsAtClauseBoundary(t *testing.T) {
	raw := "重构会话列表卡片渲染路径，补齐加载骨架屏与刷新进度提示，并收敛重渲染开销以消除切换卡顿"
	got := formatTitleCandidate(raw, true)
	runes := []rune(got)
	if len(runes) > maxTitleRunesZh {
		t.Fatalf("title has %d runes, want <= %d: %q", len(runes), maxTitleRunesZh, got)
	}
	if !strings.HasPrefix(raw, got) {
		t.Fatalf("trimmed title should be a prefix of the original, got %q", got)
	}
	// 切点后一个字符应是分句标点，说明没有把句子切一半
	rest := []rune(raw)[len(runes):]
	if len(rest) > 0 && !strings.ContainsRune("，,；;：:", rest[0]) {
		t.Fatalf("title was cut mid-clause, next char = %q, title = %q", rest[0], got)
	}
}

func TestFormatTitleCandidateTrimsEnglishByWords(t *testing.T) {
	raw := "Refactor the session list card rendering path and remove redundant re-renders caused by selection updates"
	got := formatTitleCandidate(raw, false)
	if words := len(titleWordsRe.FindAllString(got, -1)); words > maxTitleWordsEn {
		t.Fatalf("title has %d words, want <= %d: %q", words, maxTitleWordsEn, got)
	}
	if strings.HasSuffix(got, "re-") {
		t.Fatalf("should cut on word boundary, got %q", got)
	}
}

func TestSanitizeTitleCandidatesDedupesAndExcludes(t *testing.T) {
	raw := []string{
		"排查登录回调返回 403 的原因",
		"1. 排查登录回调返回403的原因", // 归一化后与上一条相同
		"排查登录回调返回 403 的原因。",
		"当前标题",
		"已拒绝的标题",
		"",
	}
	got := sanitizeTitleCandidates(raw, true, "当前标题", []string{"已拒绝的标题"})
	if len(got) != 1 {
		t.Fatalf("expected 1 unique title, got %d: %v", len(got), got)
	}
	if got[0] != "排查登录回调返回 403 的原因" {
		t.Fatalf("unexpected title: %q", got[0])
	}
}

func TestParseLlmTitleResponseHandlesTrailingProse(t *testing.T) {
	raw := "这是结果：\n{\"titles\":[\"甲标题\",\"乙标题\"]}\n以上仅供参考。"
	got := ParseLlmTitleResponse(raw)
	if len(got) != 2 || got[0] != "甲标题" {
		t.Fatalf("unexpected parse result: %v", got)
	}
}

// 上下文必须按时间收集用户诉求，并带上工程、文件与提交等辅助信息。
func TestExtractTitleContextCollectsRequestsAndReferences(t *testing.T) {
	root := t.TempDir()
	transcript := filepath.Join(root, "transcript.jsonl")
	lines := []string{
		`{"step_index":1,"type":"USER_INPUT","content":"<USER_REQUEST>\n先熟悉一下这个项目的结构\n</USER_REQUEST>"}`,
		`{"step_index":2,"type":"PLANNER_RESPONSE","content":"这是对项目结构的说明，项目包含 host、data、ui 三层模块划分以及若干测试。","tool_calls":[{"name":"view_file","args":{"AbsolutePath":"\"/Users/tester/workspace/proj/session_list.tsx\"","CommandLine":"git commit -m \"refactor session list\""}}]}`,
		`{"step_index":3,"type":"USER_INPUT","content":"<USER_REQUEST>\n把会话列表的切换卡顿修掉\n</USER_REQUEST>"}`,
		`{"step_index":4,"type":"USER_INPUT","content":"继续"}`,
	}
	if err := os.WriteFile(transcript, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	context := ExtractTitleContext(TitleContextOptions{
		TranscriptPath: transcript,
		SessionID:      "session-1",
		WorkspaceName:  "antigravity-studio-core-go",
		IsZh:           true,
	})

	for _, want := range []string{
		"【用户诉求脉络】",
		"先熟悉一下这个项目的结构",
		"把会话列表的切换卡顿修掉",
		"【所属工程/模块】：antigravity-studio-core-go",
		"【涉及核心文件】：",
		"session_list.tsx",
		"【核心代码提交】：refactor session list",
		"【助手回复摘录】",
	} {
		if !strings.Contains(context, want) {
			t.Fatalf("context missing %q:\n%s", want, context)
		}
	}

	// 寒暄类输入不应进入上下文
	if strings.Contains(context, "继续\n---") || strings.HasSuffix(context, "继续") {
		t.Fatalf("trivial prompt leaked into context: %s", context)
	}

	if len([]rune(context)) > titleContextTotalBudget {
		t.Fatalf("context exceeded budget: %d runes", len([]rune(context)))
	}
}

// 没有用户诉求时不应拿工程名/助手回复硬造标题上下文。
func TestExtractTitleContextRequiresUserRequest(t *testing.T) {
	root := t.TempDir()
	transcript := filepath.Join(root, "transcript.jsonl")
	content := `{"step_index":1,"type":"PLANNER_RESPONSE","content":"助手自言自语的一大段说明，没有任何用户输入，但长度足够被当成摘要。"}`
	if err := os.WriteFile(transcript, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	context := ExtractTitleContext(TitleContextOptions{
		TranscriptPath: transcript,
		WorkspaceName:  "some-project",
		IsZh:           true,
	})
	if context != "" {
		t.Fatalf("expected empty context without user input, got: %s", context)
	}
}

// 被截断的用户输入应从 transcript_full 补读原文。
func TestExtractTitleContextBackfillsTruncatedInput(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, ".system_generated", "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	transcript := filepath.Join(logs, "transcript.jsonl")
	full := filepath.Join(logs, "transcript_full.jsonl")

	if err := os.WriteFile(transcript, []byte(
		`{"step_index":7,"type":"USER_INPUT","content":"把会话列表…","truncated_fields":["content"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(
		`{"step_index":7,"type":"USER_INPUT","content":"把会话列表切换时的卡顿优化掉，并补上加载骨架屏"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	context := ExtractTitleContext(TitleContextOptions{
		TranscriptPath:     transcript,
		TranscriptFullPath: full,
		IsZh:               true,
	})
	if !strings.Contains(context, "补上加载骨架屏") {
		t.Fatalf("truncated content was not backfilled:\n%s", context)
	}
}
