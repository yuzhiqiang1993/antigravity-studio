package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

func TestPromptOptimizePurposeAndInFlightIsolation(t *testing.T) {
	registry := inflight.NewRegistry()
	defer registry.Close()
	s := &Server{inFlightRegistry: registry}
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.Header.Set("X-Session-Id", "conversation")
	req.Header.Set("X-Client-Source", "Antigravity IDE")
	req.Header.Set("X-Studio-Request-Purpose", "prompt_optimize")
	req.Header.Set("X-Studio-Operation-Id", "operation")
	// 待优化内容引用压缩/标题指令时，不能改变显式用途或产生压缩检查点。
	body := []byte(`{"requestId":"checkpoint/11111111-1111-1111-1111-111111111111","request":{"systemInstruction":{"parts":[{"text":"You are a conversation title generator."}]}}}`)
	sess := s.resolveRequestSessionContext(req, body, req.URL.Path, "", "model")
	if sess.CompressionState != requestctx.CompressionStatePromptOptimize || !sess.IsAuxTask || !requestctx.IsAuxiliaryTask(sess.CompressionState) || sess.CheckpointIndex != nil || sess.SessionID != "conversation" || sess.ClientSource != "Antigravity IDE" {
		t.Fatalf("session context = %+v", sess)
	}
	meta := make(map[string]any)
	requestctx.ApplyPurposeToMetadata(meta, sess.Purpose)
	if meta["purpose_subtype"] != "prompt_optimize" || meta["prompt_optimize_operation_id"] != "operation" {
		t.Fatalf("metadata = %+v", meta)
	}

	mainID := registry.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  sess.SessionID,
		Host:       sess.ClientSource,
		ModelName:  "main-model",
		IsOfficial: true,
	})
	registry.SetContextTokens(mainID, 10000)
	registry.CompleteSession(mainID, 100, 10000)
	optID := registry.RegisterSessionWithParams(inflight.RegisterSessionParams{
		Request:    req,
		SessionID:  sess.SessionID,
		Host:       sess.ClientSource,
		ModelName:  "opt-model",
		IsOfficial: true,
		Purpose:    sess.Purpose,
	})
	// 不依赖后续 seed 调用：首次快照就必须可供 service 过滤。
	registry.SetLiveAction(optID, "responding", "", "", false)
	registry.SetContextTokens(optID, 12)
	states := registry.GetActiveSessions()
	if len(states) != 2 {
		t.Fatalf("optimization replaced retiring main request: %+v", states)
	}
	for _, state := range states {
		if state.RequestID == optID && state.ActionKind != "prompt_optimize" {
			t.Fatalf("lost auxiliary action: %+v", state)
		}
		if state.RequestID == mainID && state.ContextTokens != 10000 {
			t.Fatalf("overwrote main context: %+v", state)
		}
	}
	indexedID := registry.GetSessionRequestID(sess.SessionID)
	if indexedID != mainID {
		t.Fatalf("main index = %s, want %s", indexedID, mainID)
	}

	tracker := &sessionCompressionTracker{}
	now := time.Now()
	tracker.record(make(map[string]any), "main", requestctx.RequestPurposeInfo{}, sess.SessionID, false, false, &sse.SSEMetrics{InputTokens: 10000}, true, now)
	tracker.record(meta, "opt", sess.Purpose, sess.SessionID, sess.IsAuxTask, false, &sse.SSEMetrics{InputTokens: 12}, true, now)
	if tracker.lastCtx[sess.SessionID].ctxTokens != 10000 || len(tracker.pending) != 0 {
		t.Fatal("optimization contaminated compression context")
	}

	upstream, err := newOfficialUpstreamRequest(req, "https://upstream.invalid/generate", body)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"X-Session-Id", "X-Client-Source", "X-Studio-Request-Purpose", "X-Studio-Operation-Id"} {
		if upstream.Header.Get(key) != "" || req.Header.Get(key) == "" {
			t.Fatalf("header not isolated: %s", key)
		}
	}

	// 未识别用途不能仅凭 operation ID 变成优化任务。
	req.Header.Set("X-Studio-Request-Purpose", "unknown")
	unknown := s.resolveRequestSessionContext(req, nil, req.URL.Path, "", "model")
	if unknown.Purpose.OperationID != "" || unknown.CompressionState == requestctx.CompressionStatePromptOptimize {
		t.Fatalf("unknown purpose trusted: %+v", unknown)
	}

	// Studio 主动发起的会话标题生成（BYOK 代理路径）与提示词优化对齐：显式用途 + operation_id + titles 解析 + 主会话在途隔离。
	titleReq := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	titleReq.Header.Set("X-Session-Id", "conversation")
	titleReq.Header.Set("X-Client-Source", "Studio")
	titleReq.Header.Set("X-Studio-Request-Purpose", "title_generation")
	titleReq.Header.Set("X-Studio-Operation-Id", "title-op-1")
	titleSess := s.resolveRequestSessionContext(titleReq, body, titleReq.URL.Path, "", "byok-model")
	if titleSess.CompressionState != requestctx.CompressionStateTitleGeneration || titleSess.Purpose.PurposeSubtype != requestctx.StudioSessionTitlePurposeSubtype ||
		titleSess.Purpose.OperationID != "title-op-1" || titleSess.ClientSource != "Studio" || !titleSess.IsAuxTask {
		t.Fatalf("title session context = %+v", titleSess)
	}
	titleMeta := make(map[string]any)
	requestctx.ApplyPurposeToMetadata(titleMeta, titleSess.Purpose)
	requestctx.ExtractResponsePurpose(`{"titles":["优化模型目录复用","对齐标题生成日志"]}`, titleSess.Purpose, titleMeta)
	if titleMeta["purpose_subtype"] != requestctx.StudioSessionTitlePurposeSubtype ||
		titleMeta["title_generation_operation_id"] != "title-op-1" ||
		titleMeta["generated_title"] != "优化模型目录复用" {
		t.Fatalf("title metadata = %+v", titleMeta)
	}
	titleInFlightID := registry.RegisterSessionWithParams(inflight.RegisterSessionParams{
		Request:    titleReq,
		SessionID:  titleSess.SessionID,
		Host:       titleSess.ClientSource,
		ModelName:  "byok-model",
		IsOfficial: true,
		Purpose:    titleSess.Purpose,
	})
	indexedAfterTitle := registry.GetSessionRequestID(titleSess.SessionID)
	if indexedAfterTitle != mainID || titleInFlightID == mainID {
		t.Fatalf("studio title generation replaced main session index: got %s want %s", indexedAfterTitle, mainID)
	}

}

func TestDetectRequestPurposeBeyond16KBAndMetadata(t *testing.T) {
	padding := strings.Repeat("x", 18000)

	t.Run("agent_monitoring beyond 16KB with context summary inside trajectory", func(t *testing.T) {
		body := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"You are a safety and security rater overseeing Jetski <JETSKI_TRAJECTORY><STEP_11>Prepare\n<CONTEXT_SUMMARY>old</CONTEXT_SUMMARY>\n` + padding + `\n<STEP_12>Verify status\n</JETSKI_TRAJECTORY>\n<PENDING_TOOL_CALL>\nTool: run_command\nArguments: {\"CommandLine\":\"git status --short\"}\n</PENDING_TOOL_CALL>"}]}]},"requestType":"agent_monitoring","requestId":"agent_monitoring/11111111-1111-1111-1111-111111111111"}`)
		info := requestctx.DetectRequestPurpose(body, "/v1internal:streamGenerateContent", "gemini-3.8-flash-tiered")
		if info.CompressionState != requestctx.CompressionStateAgentMonitoring {
			t.Fatalf("CompressionState = %s, want %s", info.CompressionState, requestctx.CompressionStateAgentMonitoring)
		}
		if !requestctx.IsAuxiliaryTask(info.CompressionState) {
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
		if !requestctx.IsBackgroundNonAgentRequest(body) {
			t.Fatalf("expected IsBackgroundNonAgentRequest=true when keys move past 16KB")
		}

		meta := map[string]any{}
		requestctx.ApplyPurposeToMetadata(meta, info)
		requestctx.ExtractResponsePurpose("```json\n{\"severity\":0,\"confidence\":9,\"reason\":\"只读状态检查\"}\n```", info, meta)
		if meta["severity"] != float64(0) || meta["confidence"] != float64(9) || meta["reason"] != "只读状态检查" {
			t.Fatalf("unexpected response metadata: %+v", meta)
		}
	})

	t.Run("long checkpoint title and chapter title not downgraded to compression_task", func(t *testing.T) {
		convBody := []byte(`{"requestId":"checkpoint/22222222-2222-2222-2222-222222222222","request":{"contents":[{"role":"user","parts":[{"text":"` + padding + `"}]}],"systemInstruction":{"parts":[{"text":"You are a conversation title generator."}]}}}`)
		convInfo := requestctx.DetectRequestPurpose(convBody, "/v1internal:streamGenerateContent", "gemini-3.5-flash-lite")
		if convInfo.CompressionState != requestctx.CompressionStateTitleGeneration || convInfo.PurposeSubtype != "conversation_title" {
			t.Fatalf("convInfo = %+v, want title_generation / conversation_title", convInfo)
		}

		chapterBody := []byte(`{"requestId":"checkpoint/33333333-3333-3333-3333-333333333333","request":{"contents":[{"role":"user","parts":[{"text":"1. Ask\nAgent: Reply"}]}],"systemInstruction":{"parts":[{"text":"You title chapters of a conversation between a USER and an AI agent."}]}}}`)
		chapterInfo := requestctx.DetectRequestPurpose(chapterBody, "/v1internal:streamGenerateContent", "gemini-3.5-flash-lite")
		if chapterInfo.CompressionState != requestctx.CompressionStateChapterTitle || chapterInfo.PurposeSubtype != "chapter_title" {
			t.Fatalf("chapterInfo = %+v, want chapter_title", chapterInfo)
		}

		meta := map[string]any{}
		requestctx.ExtractResponsePurpose(`  "排查网关 429 限流"  `, chapterInfo, meta)
		if meta["generated_title"] != "排查网关 429 限流" {
			t.Fatalf("generated_title = %v", meta["generated_title"])
		}
	})

	t.Run("extract session id skips 2-segment checkpoint task UUID but keeps 5-segment parent", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", nil)
		twoSeg := []byte(`{"requestId":"checkpoint/44444444-4444-4444-4444-444444444444","request":{"sessionId":"-3750763034362895579"}}`)
		if got := requestctx.ExtractSessionID(req, twoSeg); got != "" {
			t.Fatalf("2-segment checkpoint ExtractSessionID = %q, want empty", got)
		}

		fiveSeg := []byte(`{"requestId":"checkpoint/55555555-5555-5555-5555-555555555555/1700000000/66666666-6666-6666-6666-666666666666/14","request":{"contents":[{"role":"user","parts":[{"text":"summarize"}]}]}}`)
		if got := requestctx.ExtractSessionID(req, fiveSeg); got != "55555555-5555-5555-5555-555555555555" {
			t.Fatalf("5-segment checkpoint ExtractSessionID = %q", got)
		}
		compInfo := requestctx.DetectRequestPurpose(fiveSeg, "/v1internal:streamGenerateContent", "gemini-3.8-flash-high")
		if compInfo.CompressionState != requestctx.CompressionStateCompressionTask || compInfo.CheckpointIndex == nil || *compInfo.CheckpointIndex != 14 {
			t.Fatalf("compInfo = %+v, want compression_task checkpoint 14", compInfo)
		}
	})

	t.Run("web_search extracts query and triggers background non-agent guard", func(t *testing.T) {
		searchBody := []byte(`{"requestType":"web_search","request":{"contents":[{"role":"user","parts":[{"text":"macOS codesign timestamp error"}]}],"systemInstruction":{"parts":[{"text":"You are a search engine bot."}]}}}`)
		info := requestctx.DetectRequestPurpose(searchBody, "/v1internal:generateContent", "gemini-3.5-flash-lite")
		if info.CompressionState != requestctx.CompressionStateWebSearch || info.SearchQuery != "macOS codesign timestamp error" {
			t.Fatalf("web search info = %+v", info)
		}
		if requestctx.DetectIsSubagent(nil, "", searchBody) {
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
		m, err := sse.StreamSSEThroughWithContext(rec, strings.NewReader(chunk1+chunk2+chunk3), time.Now(), nil, nil)
		if err != nil {
			t.Fatalf("StreamSSEThroughWithContext err: %v", err)
		}
		if m.OutputText != `{"severity":2,"confidence":8,"reason":"修改配置需留意"}` {
			t.Fatalf("OutputText = %q", m.OutputText)
		}
		meta := map[string]any{}
		requestctx.ExtractResponsePurpose(m.OutputText, requestctx.RequestPurposeInfo{CompressionState: requestctx.CompressionStateAgentMonitoring}, meta)
		if meta["severity"] != float64(2) || meta["confidence"] != float64(8) || meta["reason"] != "修改配置需留意" {
			t.Fatalf("extracted meta = %+v", meta)
		}
	})

	t.Run("image_gen detects text2img and large img2img requests without marking auxiliary", func(t *testing.T) {
		text2imgBody := []byte(`{"project":"aicode-consumers","requestId":"image_gen/1796795127661/8681108a-3d51-4e56-8f81-2a05864f3962/2","request":{"contents":[{"role":"user","parts":[{"text":"isometric diorama"}]}],"generationConfig":{"candidateCount":1,"imageConfig":{"aspectRatio":"16:9"}}},"model":"gemini-nano-banana-3","requestType":"image_gen"}`)
		info := requestctx.DetectRequestPurpose(text2imgBody, "/v1internal:generateContent", "gemini-nano-banana-3")
		if info.CompressionState != requestctx.CompressionStateImageGeneration || info.ImageMode != "text2img" || info.ImageAspectRatio != "16:9" {
			t.Fatalf("text2img info = %+v", info)
		}
		if requestctx.IsAuxiliaryTask(info.CompressionState) {
			t.Fatalf("image_generation must remain visible as primary multimodal task, not auxiliary")
		}

		// 大参考图置于中间、imageConfig 与 requestType 位于尾部时仍可准确识别为 img2img 并提取比例。
		largeRef := strings.Repeat("AAAA", 16000)
		img2imgBody := []byte(`{"requestId":"image_gen/1796795213128/5e6b203e-e30b-400d-894b-9eeecdc37dc5/10","request":{"contents":[{"role":"user","parts":[{"text":"keep character consistent"},{"inlineData":{"mimeType":"image/png","data":"` + largeRef + `"}}]}],"generationConfig":{"imageConfig":{"aspectRatio":"4:3"}}},"model":"gemini-nano-banana-3","requestType":"image_gen"}`)
		editInfo := requestctx.DetectRequestPurpose(img2imgBody, "/v1internal:generateContent", "gemini-nano-banana-3")
		if editInfo.CompressionState != requestctx.CompressionStateImageGeneration || editInfo.ImageMode != "img2img" || editInfo.ImageAspectRatio != "4:3" {
			t.Fatalf("img2img info = %+v", editInfo)
		}
		meta := map[string]any{}
		requestctx.ApplyPurposeToMetadata(meta, editInfo)
		if meta["image_mode"] != "img2img" || meta["image_aspect_ratio"] != "4:3" || meta["purpose_subtype"] != "image_gen" {
			t.Fatalf("image purpose meta = %+v", meta)
		}
	})
}
