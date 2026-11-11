package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDetectRequestPurposeBeyond16KBAndMetadata(t *testing.T) {
	padding := strings.Repeat("x", 18000)

	t.Run("agent_monitoring beyond 16KB with context summary inside trajectory", func(t *testing.T) {
		body := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"You are a safety and security rater overseeing Jetski <JETSKI_TRAJECTORY><STEP_11>Prepare\n<CONTEXT_SUMMARY>old</CONTEXT_SUMMARY>\n` + padding + `\n<STEP_12>Verify status\n</JETSKI_TRAJECTORY>\n<PENDING_TOOL_CALL>\nTool: run_command\nArguments: {\"CommandLine\":\"git status --short\"}\n</PENDING_TOOL_CALL>"}]}]},"requestType":"agent_monitoring","requestId":"agent_monitoring/11111111-1111-1111-1111-111111111111"}`)
		info := DetectRequestPurpose(body, "/v1internal:streamGenerateContent", "gemini-3.8-flash-tiered")
		if info.CompressionState != CompressionStateAgentMonitoring {
			t.Fatalf("CompressionState = %s, want %s", info.CompressionState, CompressionStateAgentMonitoring)
		}
		if !IsAuxiliaryTask(info.CompressionState) {
			t.Fatalf("expected IsAuxiliaryTask(agent_monitoring) to be true")
		}
		if !info.IsSecondReview {
			t.Fatalf("expected tiered model to mark IsSecondReview=true")
		}
		if info.PendingTool != "run_command" || info.PendingTarget != "git status --short" {
			t.Fatalf("pending tool/target = %q / %q", info.PendingTool, info.PendingTarget)
		}
		if info.StepNumber == nil || *info.StepNumber != 12 {
			t.Fatalf("step_number = %v, want 12", info.StepNumber)
		}
		if !isBackgroundNonAgentRequest(body) {
			t.Fatalf("expected isBackgroundNonAgentRequest=true when keys move past 16KB")
		}

		meta := map[string]any{}
		ApplyPurposeToMetadata(meta, info)
		ExtractResponsePurpose("```json\n{\"severity\":0,\"confidence\":9,\"reason\":\"只读状态检查\"}\n```", info, meta)
		if meta["severity"] != float64(0) || meta["confidence"] != float64(9) || meta["reason"] != "只读状态检查" {
			t.Fatalf("unexpected response metadata: %+v", meta)
		}
	})

	t.Run("long checkpoint title and chapter title not downgraded to compression_task", func(t *testing.T) {
		convBody := []byte(`{"requestId":"checkpoint/22222222-2222-2222-2222-222222222222","request":{"contents":[{"role":"user","parts":[{"text":"` + padding + `"}]}],"systemInstruction":{"parts":[{"text":"You are a conversation title generator."}]}}}`)
		convInfo := DetectRequestPurpose(convBody, "/v1internal:streamGenerateContent", "gemini-3.5-flash-lite")
		if convInfo.CompressionState != CompressionStateTitleGeneration || convInfo.PurposeSubtype != "conversation_title" {
			t.Fatalf("convInfo = %+v, want title_generation / conversation_title", convInfo)
		}

		chapterBody := []byte(`{"requestId":"checkpoint/33333333-3333-3333-3333-333333333333","request":{"contents":[{"role":"user","parts":[{"text":"1. Ask\nAgent: Reply"}]}],"systemInstruction":{"parts":[{"text":"You title chapters of a conversation between a USER and an AI agent."}]}}}`)
		chapterInfo := DetectRequestPurpose(chapterBody, "/v1internal:streamGenerateContent", "gemini-3.5-flash-lite")
		if chapterInfo.CompressionState != CompressionStateChapterTitle || chapterInfo.PurposeSubtype != "chapter_title" {
			t.Fatalf("chapterInfo = %+v, want chapter_title", chapterInfo)
		}

		meta := map[string]any{}
		ExtractResponsePurpose(`  "排查网关 429 限流"  `, chapterInfo, meta)
		if meta["generated_title"] != "排查网关 429 限流" {
			t.Fatalf("generated_title = %v", meta["generated_title"])
		}
	})

	t.Run("extract session id skips 2-segment checkpoint task UUID but keeps 5-segment parent", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", nil)
		twoSeg := []byte(`{"requestId":"checkpoint/44444444-4444-4444-4444-444444444444","request":{"sessionId":"-3750763034362895579"}}`)
		if got := ExtractSessionID(req, twoSeg); got != "" {
			t.Fatalf("2-segment checkpoint ExtractSessionID = %q, want empty", got)
		}

		fiveSeg := []byte(`{"requestId":"checkpoint/55555555-5555-5555-5555-555555555555/1700000000/66666666-6666-6666-6666-666666666666/14","request":{"contents":[{"role":"user","parts":[{"text":"summarize"}]}]}}`)
		if got := ExtractSessionID(req, fiveSeg); got != "55555555-5555-5555-5555-555555555555" {
			t.Fatalf("5-segment checkpoint ExtractSessionID = %q", got)
		}
		compInfo := DetectRequestPurpose(fiveSeg, "/v1internal:streamGenerateContent", "gemini-3.8-flash-high")
		if compInfo.CompressionState != CompressionStateCompressionTask || compInfo.CheckpointIndex == nil || *compInfo.CheckpointIndex != 14 {
			t.Fatalf("compInfo = %+v, want compression_task checkpoint 14", compInfo)
		}
	})

	t.Run("web_search extracts query and triggers background non-agent guard", func(t *testing.T) {
		searchBody := []byte(`{"requestType":"web_search","request":{"contents":[{"role":"user","parts":[{"text":"macOS codesign timestamp error"}]}],"systemInstruction":{"parts":[{"text":"You are a search engine bot."}]}}}`)
		info := DetectRequestPurpose(searchBody, "/v1internal:generateContent", "gemini-3.5-flash-lite")
		if info.CompressionState != CompressionStateWebSearch || info.SearchQuery != "macOS codesign timestamp error" {
			t.Fatalf("web search info = %+v", info)
		}
		if DetectIsSubagent(nil, "", searchBody) {
			t.Fatalf("web_search request must not be misclassified as subagent")
		}
		raw, _ := json.Marshal(info)
		_ = raw
	})

	t.Run("stream observer collects non-thought response text for purpose extraction", func(t *testing.T) {
		chunk1 := "data: " + `{"candidates":[{"content":{"parts":[{"text":"thinking process...","thought":true}]}}]}` + "\n\n"
		chunk2 := "data: " + `{"candidates":[{"content":{"parts":[{"text":"{\"severity\":2,\"confidence\":8,"}]}}]}` + "\n\n"
		chunk3 := "data: " + `{"candidates":[{"content":{"parts":[{"text":"\"reason\":\"修改配置需留意\"}"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":12}}` + "\n\n"
		rec := httptest.NewRecorder()
		m, err := StreamSSEThroughWithContext(rec, strings.NewReader(chunk1+chunk2+chunk3), time.Now(), nil, nil)
		if err != nil {
			t.Fatalf("StreamSSEThroughWithContext err: %v", err)
		}
		if m.OutputText != `{"severity":2,"confidence":8,"reason":"修改配置需留意"}` {
			t.Fatalf("OutputText = %q", m.OutputText)
		}
		meta := map[string]any{}
		ExtractResponsePurpose(m.OutputText, RequestPurposeInfo{CompressionState: CompressionStateAgentMonitoring}, meta)
		if meta["severity"] != float64(2) || meta["confidence"] != float64(8) || meta["reason"] != "修改配置需留意" {
			t.Fatalf("extracted meta = %+v", meta)
		}
	})
}
