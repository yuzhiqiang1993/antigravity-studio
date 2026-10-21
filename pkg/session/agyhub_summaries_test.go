package session

import (
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"
)

// 极简 protobuf 编码辅助，用于构造 AgyHub 索引样本。
func pbVarint(value uint64) []byte {
	var out []byte
	for value > 0x7F {
		out = append(out, byte(value&0x7F)|0x80)
		value >>= 7
	}
	return append(out, byte(value))
}

func pbBytesField(field int, data []byte) []byte {
	out := pbVarint(uint64(field)<<3 | 2)
	out = append(out, pbVarint(uint64(len(data)))...)
	return append(out, data...)
}

func pbStringField(field int, value string) []byte {
	return pbBytesField(field, []byte(value))
}

func pbVarintField(field int, value uint64) []byte {
	out := pbVarint(uint64(field) << 3)
	return append(out, pbVarint(value)...)
}

type agyHubFixture struct {
	id         string
	title      string
	stepCount  uint64
	workspace  string
	seconds    uint64
	nano       uint64
	isSubagent bool
}

func buildAgyHubIndex(fixtures []agyHubFixture) []byte {
	var body []byte
	for _, fixture := range fixtures {
		var summary []byte
		summary = append(summary, pbStringField(1, fixture.title)...)
		summary = append(summary, pbVarintField(2, fixture.stepCount)...)
		summary = append(summary, pbBytesField(3, append(pbVarintField(1, fixture.seconds), pbVarintField(2, fixture.nano)...))...)
		if fixture.workspace != "" {
			summary = append(summary, pbBytesField(9, pbStringField(1, fixture.workspace))...)
		}
		if fixture.isSubagent {
			summary = append(summary, pbVarintField(23, 1)...)
		}

		var entry []byte
		entry = append(entry, pbStringField(1, fixture.id)...)
		entry = append(entry, pbBytesField(2, summary)...)
		body = append(body, pbBytesField(1, entry)...)
	}
	return body
}

func TestDecodeAgyHubSummaries(t *testing.T) {
	raw := buildAgyHubIndex([]agyHubFixture{
		{
			id:        "aaaaaaaa-1111-2222-3333-444444444444",
			title:     "优化连线布局与样式",
			stepCount: 177,
			workspace: "file:///Users/tester/workspace/proj%20a",
			seconds:   1_700_000_000,
			nano:      250_000_000,
		},
		{
			id:         "bbbbbbbb-1111-2222-3333-444444444444",
			title:      "Subagent work",
			stepCount:  12,
			workspace:  "file:///Users/tester/workspace/proj-a",
			isSubagent: true,
		},
	})

	items := decodeAgyHubSummaries(raw, 1234)
	if len(items) != 2 {
		t.Fatalf("decoded %d items, want 2", len(items))
	}

	main := items["aaaaaaaa-1111-2222-3333-444444444444"]
	if main.Title != "优化连线布局与样式" {
		t.Errorf("title = %q", main.Title)
	}
	if main.StepCount != 177 {
		t.Errorf("stepCount = %d, want 177", main.StepCount)
	}
	if main.IsSubagent {
		t.Error("main session flagged as subagent")
	}
	if main.WorkspacePath != "/Users/tester/workspace/proj a" {
		t.Errorf("workspacePath = %q, want percent-decoded path", main.WorkspacePath)
	}
	if main.TimestampMillis != 1_700_000_000_250 {
		t.Errorf("timestamp = %d, want 1700000000250", main.TimestampMillis)
	}

	sub := items["bbbbbbbb-1111-2222-3333-444444444444"]
	if !sub.IsSubagent {
		t.Error("field 23 entry should be flagged as subagent")
	}
}

func TestDecodeAgyHubSummariesFallsBackToMtime(t *testing.T) {
	raw := buildAgyHubIndex([]agyHubFixture{{id: "cccccccc-1111-2222-3333-444444444444", title: "no ts"}})
	items := decodeAgyHubSummaries(raw, 9876)
	if got := items["cccccccc-1111-2222-3333-444444444444"].TimestampMillis; got != 9876 {
		t.Fatalf("timestamp = %d, want fallback 9876", got)
	}
}

func TestDecodeAgyHubSummariesHandlesMissingFile(t *testing.T) {
	items := DecodeAgyHubSummaries(filepath.Join(t.TempDir(), "absent.pb"))
	if len(items) != 0 {
		t.Fatalf("want empty map, got %d", len(items))
	}
}

func TestReadTranscriptMeta(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "transcript.jsonl")
	content := `{"type":"USER_INPUT","content":"<USER_REQUEST>仔细分析一下账号模块的代码</USER_REQUEST>"}` + "\n" +
		`{"type":"PLANNER_RESPONSE","content":"正在分析","usage":{"input_tokens":120,"output_tokens":30}}` + "\n" +
		`{"type":"USER_INPUT","content":"继续"}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	meta := ReadTranscriptMeta(path)
	if meta == nil {
		t.Fatal("meta is nil")
	}
	if meta.StepCount != 2 {
		t.Errorf("stepCount = %d, want 2", meta.StepCount)
	}
	if meta.Title != "仔细分析一下账号模块的代码" {
		t.Errorf("title = %q", meta.Title)
	}
	if meta.TotalTokens != 150 {
		t.Errorf("totalTokens = %d, want 150", meta.TotalTokens)
	}
}

func TestReadTranscriptMetaSkipsMissingFile(t *testing.T) {
	if meta := ReadTranscriptMeta(filepath.Join(t.TempDir(), "nope.jsonl")); meta != nil {
		t.Fatalf("want nil, got %+v", meta)
	}
}

func TestSanitizeUTF8DropsInvalidBytes(t *testing.T) {
	raw := "ok " + string([]byte{0xff, 0xfe}) + " title"
	cleaned := SanitizeUTF8(raw)
	if !utf8.ValidString(cleaned) {
		t.Fatalf("SanitizeUTF8 returned invalid UTF-8: %q", cleaned)
	}
	if cleaned != "ok  title" {
		t.Fatalf("SanitizeUTF8 = %q", cleaned)
	}
	if got := SanitizeUTF8("正常中文"); got != "正常中文" {
		t.Fatalf("valid UTF-8 should pass through, got %q", got)
	}
}

// 非法 UTF-8 标题曾导致整份会话列表无法 JSON 编码（前端拿到空数组），此处锁定回归。
func TestDecodeAgyHubSummariesSanitizesInvalidUTF8(t *testing.T) {
	raw := buildAgyHubIndex([]agyHubFixture{
		{
			id:        "dddddddd-1111-2222-3333-444444444444",
			title:     "bad " + string([]byte{0xff, 0xfe}) + " title",
			stepCount: 3,
			workspace: "file:///tmp/badÿ",
		},
	})
	items := decodeAgyHubSummaries(raw, 1)
	item, ok := items["dddddddd-1111-2222-3333-444444444444"]
	if !ok {
		t.Fatal("entry not decoded")
	}
	if !utf8.ValidString(item.Title) {
		t.Fatalf("title still invalid UTF-8: %q", item.Title)
	}
	if !utf8.ValidString(item.WorkspacePath) {
		t.Fatalf("workspace still invalid UTF-8: %q", item.WorkspacePath)
	}
}

func TestTruncateRunesKeepsUTF8(t *testing.T) {
	value := "中文标题超长需要按字符截断"
	truncated := TruncateRunes(value, 4)
	if !utf8.ValidString(truncated) {
		t.Fatalf("truncate produced invalid UTF-8: %q", truncated)
	}
	if truncated != "中文标题" {
		t.Fatalf("truncate = %q, want 中文标题", truncated)
	}
}
