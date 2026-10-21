package auth

import (
	"io"
	"strings"
	"testing"
)

// 验证唤醒流读取在拿到首个有效内容后提前返回，不等待整段生成。
func TestReadWakeStreamStopsAtFirstContent(t *testing.T) {
	body := "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"hello\"}]}}]}\n\n" +
		strings.Repeat("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"more\"}]}}]}\n\n", 500)
	reader := io.NopCloser(strings.NewReader(body))

	got, err := readWakeStream(reader)
	if err != nil {
		t.Fatalf("readWakeStream error: %v", err)
	}
	if len(got) >= len(body) {
		t.Errorf("expected early return before full stream, got %d of %d bytes", len(got), len(body))
	}
	if text := extractStreamResponseText(string(got)); text != "hello" {
		t.Errorf("extracted text = %q, want hello", text)
	}
}

func TestReadWakeStreamHandlesDoneMarker(t *testing.T) {
	body := "data: [DONE]\n\n"
	got, err := readWakeStream(strings.NewReader(body))
	if err != nil {
		t.Fatalf("readWakeStream error: %v", err)
	}
	if !strings.Contains(string(got), "[DONE]") {
		t.Errorf("expected DONE marker, got %q", string(got))
	}
}

func TestReadWakeStreamEmptyBody(t *testing.T) {
	got, err := readWakeStream(strings.NewReader(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty, got %q", string(got))
	}
}
