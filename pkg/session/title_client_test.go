package session

import (
	"strings"
	"testing"
)

func TestParseLlmTitleResponse_StandardJson(t *testing.T) {
	raw := `{"titles": ["制作介绍Studio用法的网页", "实现Studio新手引导", "排查400错误", "重构产品介绍页"]}`
	titles := ParseLlmTitleResponse(raw)
	if len(titles) != 4 {
		t.Fatalf("expected 4 titles, got %d: %v", len(titles), titles)
	}
	if titles[0] != "制作介绍Studio用法的网页" {
		t.Errorf("title[0] = %q", titles[0])
	}
}

func TestParseLlmTitleResponse_SseStream(t *testing.T) {
	sse := `data: {"candidates":[{"content":{"parts":[{"text":"{\"titles\":[\"标题一\",\"标题二\",\"标题三\",\"标题四\"]}"}]}}]}
data: [DONE]`
	titles := ParseLlmTitleResponse(sse)
	if len(titles) != 4 {
		t.Fatalf("expected 4 titles from SSE, got %d", len(titles))
	}
	if titles[0] != "标题一" {
		t.Errorf("title[0] = %q", titles[0])
	}
}

func TestLocalSemanticRefine(t *testing.T) {
	input := "请帮我实现用户注册与登录功能，支持邮箱验证码验证"
	titles := LocalSemanticRefine(input)
	if len(titles) == 0 || len(titles) > targetTitleCandidates {
		t.Fatalf("expected 1..%d titles, got %d: %v", targetTitleCandidates, len(titles), titles)
	}
	for _, title := range titles {
		if strings.Contains(title, "实现实现") || strings.Contains(title, "开发任务备选") {
			t.Fatalf("fallback should not fabricate titles: %q", title)
		}
	}
	for i, title := range titles {
		runeCount := len([]rune(title))
		// 兜底标题同样要能表达完整语义，不再压到十几个字
		if runeCount == 0 || runeCount > maxTitleRunesZh {
			t.Errorf("title[%d] %q has %d runes, want 1..%d", i, title, runeCount, maxTitleRunesZh)
		}
		if runeCount < 4 {
			t.Errorf("title[%d] %q too short", i, title)
		}
	}
}

// daily 端口把候选包在 response 里，且首帧常是 thought 分片。
func TestParseLlmTitleResponseHandlesWrappedResponse(t *testing.T) {
	sse := "data: {\"response\": {\"candidates\": [{\"content\": {\"role\": \"model\",\"parts\": [{\"thought\": true,\"text\": \"\"}]}}]}}\n\n" +
		"data: {\"response\": {\"candidates\": [{\"content\": {\"role\": \"model\",\"parts\": [{\"text\": \"{\\\"titles\\\":[\\\"甲标题\\\",\"}]}}]}}\n\n" +
		"data: {\"response\": {\"candidates\": [{\"content\": {\"role\": \"model\",\"parts\": [{\"text\": \"\\\"乙标题\\\"]}\"}]}}]}}\n\n" +
		"data: [DONE]\n"

	titles := ParseLlmTitleResponse(sse)
	if len(titles) != 2 || titles[0] != "甲标题" || titles[1] != "乙标题" {
		t.Fatalf("unexpected titles: %v", titles)
	}
}

func TestParseLlmTitleResponseIgnoresThoughtPartsOnly(t *testing.T) {
	sse := "data: {\"candidates\": [{\"content\": {\"parts\": [{\"thought\": true,\"text\": \"内部思考不应出现\"}]}}]}\n"
	if titles := ParseLlmTitleResponse(sse); len(titles) != 0 {
		t.Fatalf("thought-only chunk must not produce titles: %v", titles)
	}
}
