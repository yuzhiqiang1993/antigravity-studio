package session

import (
	"os"
	"path/filepath"
	"testing"
)

// 验证 CLI 历史解析：按会话聚合、跳过斜杠命令、标题取最近输入、时间戳归一。
func TestReadCliHistory(t *testing.T) {
	dir := t.TempDir()
	historyFile := filepath.Join(dir, "history.jsonl")
	content := "" +
		`{"conversationId":"conv-aaaa-1111","display":"/help","type":"slash_command","workspace":"file:///tmp/proj"}` + "\n" +
		`{"conversationId":"conv-aaaa-1111","display":"第一个问题","workspace":"file:///tmp/proj","timestamp":1700000000}` + "\n" +
		`{"conversationId":"conv-aaaa-1111","display":"第二个问题","timestamp":1700000100000}` + "\n" +
		`{"conversationId":"bad id with spaces","display":"忽略","timestamp":1700000000}` + "\n" +
		`not-json-line` + "\n"
	if err := os.WriteFile(historyFile, []byte(content), 0o644); err != nil {
		t.Fatalf("写入历史失败: %v", err)
	}

	history := ReadCliHistory(historyFile)
	if len(history) != 1 {
		t.Fatalf("会话数 = %d, want 1（非法 ID 与坏行应被忽略）", len(history))
	}
	conv, ok := history["conv-aaaa-1111"]
	if !ok {
		t.Fatal("缺少目标会话")
	}
	if conv.StepCount != 2 {
		t.Errorf("stepCount = %d, want 2（斜杠命令不计数）", conv.StepCount)
	}
	if conv.Title != "第二个问题" {
		t.Errorf("title = %q, want 最近一次真实输入", conv.Title)
	}
	if conv.WorkspacePath != "/tmp/proj" {
		t.Errorf("workspace = %q, want 去 file:// 前缀", conv.WorkspacePath)
	}
	if conv.TimestampMillis != 1700000100000 {
		t.Errorf("timestamp = %d, want 取最大值", conv.TimestampMillis)
	}
}

// 文件不存在时返回空集合而非报错。
func TestReadCliHistoryMissingFile(t *testing.T) {
	if history := ReadCliHistory(filepath.Join(t.TempDir(), "nope.jsonl")); len(history) != 0 {
		t.Errorf("缺失文件应返回空集合，实际 %d 条", len(history))
	}
}

// 路径约定：CLI 历史位于 SharedRuntimeDir 的同级 antigravity-cli 目录。
func TestCliHistoryPath(t *testing.T) {
	got := CliHistoryPath("/Users/x/.gemini/antigravity")
	want := "/Users/x/.gemini/antigravity-cli/history.jsonl"
	if got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
}
