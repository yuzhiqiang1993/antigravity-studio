package proxy

import (
	"net/http"
	"testing"
)

// 测试 Google Cloud Code 官方包在 {"response": {"usageMetadata": ...}} 结构下的解析。
func TestStreamObserver_UnwrapsResponseUsageMetadata(t *testing.T) {
	observer := NewStreamObserver(nil)

	// 第一个 chunk：携带 candidates 文本
	chunk1 := []byte("data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hello, world!\"}]}}]}}\n\n")
	if err := observer.FeedBytes(chunk1); err != nil {
		t.Fatalf("feed chunk 1: %v", err)
	}

	// 第二个 chunk：携带 usageMetadata 与 modelVersion
	chunk2 := []byte("data: {\"response\":{\"modelVersion\":\"gemini-2.5-flash\",\"usageMetadata\":{\"promptTokenCount\":1500,\"cachedContentTokenCount\":500,\"candidatesTokenCount\":200,\"thoughtsTokenCount\":80,\"totalTokenCount\":1780}}}\n\n")
	if err := observer.FeedBytes(chunk2); err != nil {
		t.Fatalf("feed chunk 2: %v", err)
	}

	m := observer.Finalize(100, http.StatusOK)
	if m.TotalTokens != 1780 {
		t.Fatalf("TotalTokens = %d, want 1780", m.TotalTokens)
	}
	// 纯输入应扣减缓存：1500 - 500 = 1000
	if observer.inputTokens != 1000 {
		t.Fatalf("InputTokens = %d, want 1000", observer.inputTokens)
	}
	if observer.outputTokens != 200 {
		t.Fatalf("OutputTokens = %d, want 200", observer.outputTokens)
	}
	if observer.cacheReadTokens != 500 {
		t.Fatalf("CacheReadTokens = %d, want 500", observer.cacheReadTokens)
	}
	if observer.reasoningTokens != 80 {
		t.Fatalf("ReasoningTokens = %d, want 80", observer.reasoningTokens)
	}
	if observer.responseModelID != "gemini-2.5-flash" {
		t.Fatalf("responseModelID = %q, want 'gemini-2.5-flash'", observer.responseModelID)
	}
}

// 测试 JSON 数组格式（如 [{...}]）的解析。
func TestStreamObserver_HandlesJsonArrayChunk(t *testing.T) {
	observer := NewStreamObserver(nil)
	chunk := []byte("data: [{\"response\":{\"usageMetadata\":{\"promptTokenCount\":10,\"candidatesTokenCount\":5,\"totalTokenCount\":15}}}]\n\n")
	if err := observer.FeedBytes(chunk); err != nil {
		t.Fatalf("feed array chunk: %v", err)
	}

	m := observer.Finalize(50, http.StatusOK)
	if m.TotalTokens != 15 || observer.inputTokens != 10 || observer.outputTokens != 5 {
		t.Fatalf("Metrics = %+v (in=%d, out=%d), want total 15, in 10, out 5", m, observer.inputTokens, observer.outputTokens)
	}
}
