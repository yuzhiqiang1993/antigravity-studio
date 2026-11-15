package session

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestEstimateTextTokensMixedCJKAndASCII(t *testing.T) {
	cjkTok, cjkChars := EstimateTextTokens("一二三四五六七八九十")
	if cjkChars != 10 || cjkTok != 12 {
		t.Fatalf("pure CJK = (%d, %d), want (12, 10)", cjkTok, cjkChars)
	}

	asciiTok, asciiChars := EstimateTextTokens(strings.Repeat("a", 40))
	if asciiChars != 40 || asciiTok != 10 {
		t.Fatalf("pure ASCII = (%d, %d), want (10, 40)", asciiTok, asciiChars)
	}

	mixedTok, mixedChars := EstimateTextTokens("一二三四五六七八九十" + strings.Repeat("b", 40))
	if mixedChars != 50 || mixedTok != 22 {
		t.Fatalf("mixed = (%d, %d), want (22, 50)", mixedTok, mixedChars)
	}

	emptyTok, emptyChars := EstimateTextTokens("")
	if emptyTok != 0 || emptyChars != 0 {
		t.Fatalf("empty = (%d, %d), want (0, 0)", emptyTok, emptyChars)
	}
}

func TestAnalyzeSessionContextMissingAndInvalid(t *testing.T) {
	tempDir := t.TempDir()

	// 1. 不存在的会话应优雅返回空指标
	res, err := AnalyzeSessionContext(context.Background(), "non-existent-session", tempDir)
	if err != nil {
		t.Fatalf("expected nil error for missing file, got: %v", err)
	}
	if res.TotalTokens != 0 || res.StepsCount != 0 || res.BudgetLimit != 200_000 || res.UsagePercent != 0 {
		t.Fatalf("unexpected missing result: %+v", res)
	}

	// 2. 空字符串会话 ID 也应返回空指标
	emptyRes, err := AnalyzeSessionContext(context.Background(), "", tempDir)
	if err != nil || emptyRes.TotalTokens != 0 || emptyRes.BudgetLimit != 200_000 {
		t.Fatalf("unexpected empty id result: %+v, err=%v", emptyRes, err)
	}

	// 3. 路径穿越拦截
	if _, err := AnalyzeSessionContext(context.Background(), "../escape", tempDir); err == nil {
		t.Fatalf("expected path traversal error, got nil")
	}

	// 4. 空文件应优雅返回零值
	logsDir := filepath.Join(tempDir, "brain", "empty-session", ".system_generated", "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	zeroRes, err := AnalyzeSessionContext(context.Background(), "empty-session", tempDir)
	if err != nil {
		t.Fatalf("expected nil error for empty file, got: %v", err)
	}
	if zeroRes.TotalTokens != 0 || zeroRes.StepsCount != 0 {
		t.Fatalf("unexpected zero file result: %+v", zeroRes)
	}
}

func TestAnalyzeSessionContextBreakdownAndBudgets(t *testing.T) {
	baseDir := t.TempDir()
	appDir := filepath.Join(baseDir, "antigravity")
	convoID := "conv-breakdown-001"
	logsDir := filepath.Join(appDir, "brain", convoID, ".system_generated", "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	userMsg := "请帮我检查下代码"                                     // 8 CJK => 10 tok
	thinkingMsg := strings.Repeat("t", 40)                 // 40 ASCII => 10 tok
	assistantMsg := strings.Repeat("a", 80)                // 80 ASCII => 20 tok
	toolOutputMsg := "Created At: 2026\n" + strings.Repeat("o", 24) // 40 ASCII => 10 tok
	summaryMsg := "上下文检查点"                                 // 6 CJK => 7 tok

	toolCallsJSON := `[{"name":"read_file","args":{"Path":"main.go"}}]`
	expectedToolsTok, expectedToolsChars := EstimateTextTokens(toolCallsJSON + toolOutputMsg)

	lines := []string{
		fmt.Sprintf(`{"type":"SYSTEM_MESSAGE","source":"SYSTEM","content":%q}`, summaryMsg),
		fmt.Sprintf(`{"type":"USER_INPUT","source":"USER_EXPLICIT","content":%q,"media":[{"mime_type":"image/png","uri":"a.png"},{"mime_type":"image/jpeg","uri":"b.jpg"}]}`, userMsg),
		fmt.Sprintf(`{"type":"PLANNER_RESPONSE","source":"MODEL","model":"gemini-3-flash","thinking":%q,"tool_calls":%s,"content":%q,"input_tokens":1000,"cache_read_tokens":2000,"output_tokens":300}`, thinkingMsg, toolCallsJSON, assistantMsg),
		fmt.Sprintf(`{"type":"GENERIC","source":"MODEL","content":%q}`, toolOutputMsg),
	}
	if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), []byte("\ufeff"+strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := AnalyzeSessionContext(context.Background(), convoID, appDir)
	if err != nil {
		t.Fatalf("AnalyzeSessionContext failed: %v", err)
	}

	if res.StepsCount != 1 {
		t.Fatalf("StepsCount = %d, want 1", res.StepsCount)
	}
	if res.AttachmentCount != 2 || res.AttachmentsTokens != 2*attachmentTokensImage {
		t.Fatalf("attachments = (%d, %d), want (2, %d)", res.AttachmentCount, res.AttachmentsTokens, 2*attachmentTokensImage)
	}
	if res.ModelID != "gemini-3-flash" || res.BudgetLimit != 1_000_000 {
		t.Fatalf("model/budget = (%q, %d), want (gemini-3-flash, 1000000)", res.ModelID, res.BudgetLimit)
	}
	if res.ReportedContextTokens != 3300 {
		t.Fatalf("ReportedContextTokens = %d, want 3300", res.ReportedContextTokens)
	}
	if res.UserTokens != 10 {
		t.Fatalf("UserTokens = %d, want 10", res.UserTokens)
	}
	if res.ThinkingTokens != 10 {
		t.Fatalf("ThinkingTokens = %d, want 10", res.ThinkingTokens)
	}
	if res.AssistantTokens != 20 {
		t.Fatalf("AssistantTokens = %d, want 20", res.AssistantTokens)
	}
	if res.ToolsTokens != expectedToolsTok {
		t.Fatalf("ToolsTokens = %d, want %d", res.ToolsTokens, expectedToolsTok)
	}
	if res.SummariesTokens != 7 {
		t.Fatalf("SummariesTokens = %d, want 7", res.SummariesTokens)
	}

	wantTotal := res.UserTokens + res.AssistantTokens + res.ThinkingTokens + res.ToolsTokens + res.SummariesTokens + res.AttachmentsTokens
	if res.TotalTokens != wantTotal {
		t.Fatalf("TotalTokens = %d, want %d", res.TotalTokens, wantTotal)
	}
	wantChars := int64(8 + 40 + 80 + 6) + expectedToolsChars
	if res.TotalChars != wantChars {
		t.Fatalf("TotalChars = %d, want %d", res.TotalChars, wantChars)
	}
	if res.RemainingTokens != res.BudgetLimit-res.TotalTokens {
		t.Fatalf("RemainingTokens = %d, want %d", res.RemainingTokens, res.BudgetLimit-res.TotalTokens)
	}

	hud := res.ToHUDContextMetrics()
	if hud == nil || hud.UsedTokens != res.TotalTokens || hud.AttachmentCount != 2 || hud.StepsCount != 1 {
		t.Fatalf("ToHUDContextMetrics mismatch: %+v", hud)
	}

	// 验证同级 antigravity-ide 目录自动兼容 + transcript_full.jsonl 回退
	ideConvo := "ide-session-002"
	ideLogs := filepath.Join(baseDir, "antigravity-ide", "brain", ideConvo, ".system_generated", "logs")
	if err := os.MkdirAll(ideLogs, 0o755); err != nil {
		t.Fatal(err)
	}
	ideContent := `{"type":"USER_INPUT","model":"claude-sonnet-4-6","content":"hello world!"}` + "\n"
	if err := os.WriteFile(filepath.Join(ideLogs, "transcript_full.jsonl"), []byte(ideContent), 0o600); err != nil {
		t.Fatal(err)
	}
	ideRes, err := AnalyzeSessionContext(context.Background(), ideConvo, appDir)
	if err != nil {
		t.Fatalf("AnalyzeSessionContext(IDE) failed: %v", err)
	}
	if ideRes.ModelID != "claude-sonnet-4-6" || ideRes.BudgetLimit != 200_000 || ideRes.StepsCount != 1 {
		t.Fatalf("unexpected IDE result: %+v", ideRes)
	}
	if DefaultModelContextBudget("claude-sonnet-4-6[1m]") != 1_000_000 {
		t.Fatalf("expected 1M budget for [1m] suffix")
	}
}

func TestAnalyzeSessionContextLongLinesAndMalformedJSON(t *testing.T) {
	tempDir := t.TempDir()
	convoID := "long-line-session"
	logsDir := filepath.Join(tempDir, "brain", convoID, ".system_generated", "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 构造 256KB 超长单行（远超 bufio.Scanner 64KB 默认上限）+ 损坏 JSON 行 + 内联 Base64 图片行 + 后续正常行
	hugeText := strings.Repeat("x", 256*1024)
	hugeBase64 := "data:image/png;base64," + strings.Repeat("A", 128*1024)
	content := strings.Join([]string{
		fmt.Sprintf(`{"type":"USER_INPUT","content":%q}`, hugeText),
		`{"type":"USER_INPUT","content": broken json`,
		fmt.Sprintf(`{"type":"USER_INPUT","content":[{"type":"image_url","image_url":{"url":%q}},{"type":"text","text":%q}]}`, hugeBase64, hugeBase64),
		`{"type":"PLANNER_RESPONSE","content":[{"text":"done","image_url":null,"functionCall":null}]}`,
	}, "\n") + "\n"

	if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := AnalyzeSessionContext(context.Background(), convoID, tempDir)
	if err != nil {
		t.Fatalf("AnalyzeSessionContext failed on long lines: %v", err)
	}
	if res.StepsCount != 2 {
		t.Fatalf("StepsCount = %d, want 2 (broken line skipped, valid lines kept)", res.StepsCount)
	}
	wantUserTok := int64((256 * 1024) / 4)
	if res.UserTokens != wantUserTok {
		t.Fatalf("UserTokens = %d, want %d", res.UserTokens, wantUserTok)
	}
	if res.AttachmentCount != 2 || res.AttachmentsTokens != 2*attachmentTokensImage {
		t.Fatalf("inline base64 attachments = (%d, %d), want (2, %d)", res.AttachmentCount, res.AttachmentsTokens, 2*attachmentTokensImage)
	}
	if res.AssistantTokens != 1 {
		t.Fatalf("AssistantTokens = %d, want 1 (trailing line after huge lines)", res.AssistantTokens)
	}
}

func TestOptimizePromptAutoModelDiscoveryAndFlashPriority(t *testing.T) {
	var seenModels []string
	var seenPrompt string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer acc-token-1" {
			t.Fatalf("unexpected Authorization: %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-123"}`)
		case "/v1internal:fetchAvailableModels":
			_, _ = io.WriteString(w, `{
				"models":{
					"gemini-3-pro":{"displayName":"Gemini 3 Pro","quotaInfo":{"remainingFraction":0.9}},
					"gemini-3-flash":{"displayName":"Gemini 3 Flash","quotaInfo":{"remainingFraction":0.8}},
					"gemini-3.1-flash-image":{"displayName":"Gemini 3.1 Flash Image","quotaInfo":{"remainingFraction":1.0}},
					"gemini-exhausted-flash":{"displayName":"Exhausted Flash","quotaInfo":{"remainingFraction":0}},
					"tab_internal_flash":{"displayName":"Internal"}
				}
			}`)
		case "/v1internal:generateContent":
			var reqBody struct {
				Project string `json:"project"`
				Model   string `json:"model"`
				Request struct {
					SystemInstruction struct {
						Parts []struct {
							Text string `json:"text"`
						} `json:"parts"`
					} `json:"systemInstruction"`
					Contents []struct {
						Role  string `json:"role"`
						Parts []struct {
							Text string `json:"text"`
						} `json:"parts"`
					} `json:"contents"`
				} `json:"request"`
			}
			if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
				t.Fatalf("decode generateContent body: %v", err)
			}
			seenModels = append(seenModels, reqBody.Model)
			if reqBody.Project != "proj-123" {
				t.Fatalf("unexpected project: %q", reqBody.Project)
			}
			if len(reqBody.Request.Contents) != 1 || len(reqBody.Request.Contents[0].Parts) != 1 {
				t.Fatalf("expected single-turn contents, got %+v", reqBody.Request.Contents)
			}
			seenPrompt = reqBody.Request.SystemInstruction.Parts[0].Text

			_, _ = io.WriteString(w, `{"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"thought":true,"text":"先思考一下"},{"text":"好的，以下是优化后的提示词：\n\n`+"```markdown\\n请排查网关超时原因并输出修复方案。\\n```"+`"}]}}]}}`)
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	res, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text: "帮我看看网关为啥老超时",
		Accounts: []model.AccountInfo{
			{
				ID:     "acc-expired",
				Status: model.AccountStatusActive,
				Tokens: model.OAuthTokens{AccessToken: "expired", ExpiryTimestamp: 1},
			},
			{
				ID:       "acc-ok",
				IsActive: true,
				Tokens:   model.OAuthTokens{AccessToken: "acc-token-1", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
			},
		},
		HTTPClient:       server.Client(),
		OfficialEndpoint: server.URL + "/v1internal:generateContent",
	})
	if err != nil {
		t.Fatalf("OptimizePrompt failed: %v", err)
	}
	if len(seenModels) != 1 || seenModels[0] != "gemini-3-flash" {
		t.Fatalf("expected Flash model prioritized, got %v", seenModels)
	}
	if !strings.Contains(seenPrompt, "简洁明了") {
		t.Fatalf("expected default concise style prompt, got: %s", seenPrompt)
	}
	if res.ModelID != "gemini-3-flash" || res.Style != PromptOptimizeStyleConcise {
		t.Fatalf("unexpected result metadata: %+v", res)
	}
	if res.OptimizedText != "请排查网关超时原因并输出修复方案。" {
		t.Fatalf("OptimizedText = %q, want cleaned plain prompt", res.OptimizedText)
	}
}

func TestOptimizePromptStyleTemplatesAndFallback(t *testing.T) {
	styles := []struct {
		input    string
		want     string
		wantHint string
	}{
		{PromptOptimizeStyleConcise, PromptOptimizeStyleConcise, "简洁明了"},
		{"structured", PromptOptimizeStyleConcise, "简洁明了"},
		{"coding", PromptOptimizeStyleConcise, "简洁明了"},
		{"unknown", PromptOptimizeStyleConcise, "简洁明了"},
	}

	for _, tc := range styles {
		t.Run("style-"+tc.input, func(t *testing.T) {
			var calledModels []string
			var gotSystem string
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"proj-style-test"}`)),
						Request:    req,
					}, nil
				}
				var env struct {
					Model   string `json:"model"`
					Request struct {
						SystemInstruction struct {
							Parts []struct {
								Text string `json:"text"`
							} `json:"parts"`
						} `json:"systemInstruction"`
					} `json:"request"`
				}
				if err := json.NewDecoder(req.Body).Decode(&env); err != nil {
					t.Fatal(err)
				}
				calledModels = append(calledModels, env.Model)
				gotSystem = env.Request.SystemInstruction.Parts[0].Text

				if env.Model == "gemini-3-flash" {
					return &http.Response{
						StatusCode: http.StatusTooManyRequests,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader(`{"error":"rate limited"}`)),
						Request:    req,
					}, nil
				}
				respJSON := `{"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"优化结果：\n\"请严格验证输入边界并补充单元测试。\""}]}}]}}`
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(respJSON)),
					Request:    req,
				}, nil
			})}

			res, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
				Text:            "帮我加点单测",
				Style:           tc.input,
				Account:         &model.AccountInfo{ID: "a1", Tokens: model.OAuthTokens{AccessToken: "tok"}},
				CandidateModels: []string{"gemini-3-pro", "gemini-3-flash"},
				HTTPClient:      client,
			})
			if err != nil {
				t.Fatalf("OptimizePrompt(%s) failed: %v", tc.input, err)
			}
			if len(calledModels) != 2 || calledModels[0] != "gemini-3-flash" || calledModels[1] != "gemini-3-pro" {
				t.Fatalf("unexpected fallback call order: %v", calledModels)
			}
			if !strings.Contains(gotSystem, tc.wantHint) {
				t.Fatalf("system prompt missing %q: %s", tc.wantHint, gotSystem)
			}
			if res.Style != tc.want || res.ModelID != "gemini-3-pro" {
				t.Fatalf("unexpected result: %+v", res)
			}
			if res.OptimizedText != "请严格验证输入边界并补充单元测试。" {
				t.Fatalf("unexpected cleaned text: %q", res.OptimizedText)
			}
		})
	}
}

func TestOptimizePromptLocalProxyBYOKAndErrors(t *testing.T) {
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected proxy path: %s", r.URL.Path)
		}
		var body chatCompletionsRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Stream || body.Model != "deepseek-chat" {
			t.Fatalf("unexpected local proxy request: %+v", body)
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"`+"```text\\nImplement retry guard with unit tests.\\n```"+`"}}]}`)
	}))
	defer proxySrv.Close()

	res, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text:              "add retry guard with tests",
		Style:             "coding",
		ModelID:           "deepseek-chat",
		LocalProxyBaseURL: proxySrv.URL,
		HTTPClient:        proxySrv.Client(),
	})
	if err != nil {
		t.Fatalf("local proxy OptimizePrompt failed: %v", err)
	}
	if res.ModelID != "deepseek-chat" || res.OptimizedText != "Implement retry guard with unit tests." {
		t.Fatalf("unexpected local proxy result: %+v", res)
	}

	if _, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{Text: "   "}); err == nil {
		t.Fatalf("expected error on blank text")
	}
	if _, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{Text: "hello"}); err == nil {
		t.Fatalf("expected error when no account or local proxy exists")
	}
}

func TestCleanOptimizedPrompt(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "preamble and markdown fence",
			raw:  "Here is the optimized prompt:\n```markdown\nBuild a fast JSONL parser.\n```",
			want: "Build a fast JSONL parser.",
		},
		{
			name: "preserve inner code block",
			raw:  "目标：修复配置解析。\n\n示例：\n```json\n{\"port\":8321}\n```\n\n要求：补充单测。",
			want: "目标：修复配置解析。\n\n示例：\n```json\n{\"port\":8321}\n```\n\n要求：补充单测。",
		},
		{
			name: "strip raw prompt tags and smart quotes",
			raw:  "优化后的提示词如下：<RAW_PROMPT>“重构调度队列并保持幂等”</RAW_PROMPT>",
			want: "重构调度队列并保持幂等",
		},
		{
			name: "do not corrupt multiple separate code blocks",
			raw:  "```go\nvar a = 1\n```\n中间说明\n```go\nvar b = 2\n```",
			want: "```go\nvar a = 1\n```\n中间说明\n```go\nvar b = 2\n```",
		},
		{
			name: "do not strip quotes containing inner quotes",
			raw:  `"foo" and "bar"`,
			want: `"foo" and "bar"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CleanOptimizedPrompt(tc.raw); got != tc.want {
				t.Fatalf("CleanOptimizedPrompt() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOptimizeModelFastFlashRankingAndBYOKForceProxy(t *testing.T) {
	ranked := SelectPromptOptimizeModels("", []string{
		"gemini-3-pro",
		"gemini-3-flash-high",
		"gemini-3-flash",
		"gemini-3-flash-low",
		"gemini-3-flash-minimal",
		"gemini-2.5-flash-lite",
	}, nil, "")
	wantOrder := []string{
		"gemini-3-flash-minimal",
		"gemini-3-flash-low",
		"gemini-3-flash",
		"gemini-2.5-flash-lite",
	}
	if len(ranked) != 6 {
		t.Fatalf("ranked = %v, want len 6 (max candidates 8)", ranked)
	}
	for i := range wantOrder {
		if ranked[i] != wantOrder[i] {
			t.Fatalf("ranked[%d] = %q, want %q (all=%v)", i, ranked[i], wantOrder[i], ranked)
		}
	}
	if ranked[4] != "gemini-3-flash-high" || ranked[5] != "gemini-3-pro" {
		t.Fatalf("expected high/pro variants ranked after flash-lite/low, got tail %v", ranked[4:])
	}

	if !IsExcludedOptimizeModel("gemini-3.8-flash-tiered") {
		t.Fatalf("expected -tiered model variant to be excluded from optimize candidates")
	}
	if !IsExcludedOptimizeModel("gemini-4-carbon-disabled") {
		t.Fatalf("expected -disabled model variant to be excluded from optimize candidates")
	}

	// 验证即使 BYOK 变体名称包含 "gemini"，ForceLocalProxy=true 时仍走本地代理 /v1/chat/completions，且空代理地址必须直接报错
	if _, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text:            "重构错误处理",
		ModelID:         "byok-gemini-flash",
		ForceLocalProxy: true,
	}); err == nil {
		t.Fatalf("expected ForceLocalProxy without LocalProxyBaseURL to fail")
	}

	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"已通过 BYOK Gemini 节点完成改写。"}}]}`)
	}))
	defer proxySrv.Close()

	res, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text:              "重构错误处理",
		ModelID:           "openrouter-gemini-flash",
		LocalProxyBaseURL: proxySrv.URL,
		ForceLocalProxy:   true,
		HTTPClient:        proxySrv.Client(),
	})
	if err != nil {
		t.Fatalf("OptimizePrompt(ForceLocalProxy) failed: %v", err)
	}
	if res.ModelID != "openrouter-gemini-flash" || res.OptimizedText != "已通过 BYOK Gemini 节点完成改写。" {
		t.Fatalf("unexpected ForceLocalProxy result: %+v", res)
	}
}

func TestOptimizePromptMultiAccountPreferredFailoverAndSSE(t *testing.T) {
	var calls []string
	var loadProjects []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			loadProjects = append(loadProjects, auth)
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-sse-failover"}`)
		case "/v1internal:streamGenerateContent":
			if r.URL.Query().Get("alt") != "sse" {
				t.Fatalf("expected ?alt=sse query on streamGenerateContent, got %q", r.URL.RawQuery)
			}
			var body struct {
				Project string `json:"project"`
				Model   string `json:"model"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Project != "proj-sse-failover" {
				t.Fatalf("expected resolved project proj-sse-failover, got %q", body.Project)
			}
			calls = append(calls, auth+"|"+body.Model)
			if auth == "Bearer tok-429" {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = io.WriteString(w, `{"error":"RESOURCE_EXHAUSTED"}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"thought\":true,\"text\":\"思考过程\"},{\"text\":\"请按模块职责拆分接口，\"}]}}]}}\n\n")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"MAX_TOKENS\",\"content\":{\"parts\":[{\"text\":\"并补充边界单测。\"}]}}]}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	quotas := map[string]model.AccountQuotaSnapshot{
		"acc-forbidden": {AccountID: "acc-forbidden", IsForbidden: true},
		"acc-primary": {
			AccountID: "acc-primary",
			Models:    []model.ModelQuotaInfo{{ID: "gemini-3.8-flash-medium", RemainingFraction: 0.9}},
		},
		"acc-backup": {
			AccountID: "acc-backup",
			Models:    []model.ModelQuotaInfo{{ID: "gemini-3.8-flash-medium", RemainingFraction: 0.8}},
		},
	}

	res, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text:    "拆分接口并写测试",
		ModelID: "gemini-3.8-flash-medium",
		Accounts: []model.AccountInfo{
			{ID: "acc-forbidden", IsActive: true, Profile: model.AccountProfile{Email: "bad@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-bad", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "acc-primary", Profile: model.AccountProfile{Email: "p@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-429", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "acc-backup", Profile: model.AccountProfile{Email: "b@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-ok", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
		},
		CandidateModels:  []string{"gemini-3.8-flash-low", "gemini-3.8-flash-medium"},
		Quotas:           quotas,
		HTTPClient:       server.Client(),
		OfficialEndpoint: server.URL + "/v1internal:streamGenerateContent?alt=sse",
	})
	if err != nil {
		t.Fatalf("OptimizePrompt failover failed: %v", err)
	}
	if res.ModelID != "gemini-3.8-flash-medium" {
		t.Fatalf("ModelID = %q, want preserved preferred gemini-3.8-flash-medium", res.ModelID)
	}
	if res.OptimizedText != "请按模块职责拆分接口，并补充边界单测。" {
		t.Fatalf("OptimizedText = %q", res.OptimizedText)
	}
	if len(calls) != 2 || calls[0] != "Bearer tok-429|gemini-3.8-flash-medium" || calls[1] != "Bearer tok-ok|gemini-3.8-flash-medium" {
		t.Fatalf("unexpected failover call sequence (forbidden account must be skipped, preferred preserved across healthy accounts): %v", calls)
	}
	if len(loadProjects) != 2 {
		t.Fatalf("expected loadCodeAssist per healthy account, got %v", loadProjects)
	}

	// 验证指定模型在可用账号均失败时直接报错并提示更换配置，绝不回退到其他兜底模型（且非 Gemini 配额模型不入候选池）。
	if rankedNonGemini := SelectPromptOptimizeModels("", []string{"gemini-3-flash"}, map[string]model.AccountQuotaSnapshot{
		"acc-1": {AccountID: "acc-1", Models: []model.ModelQuotaInfo{{ID: "gpt-oss-120b-medium", RemainingFraction: 1}, {ID: "gemini-3.8-flash-medium", RemainingFraction: 0.9}}},
	}, "acc-1"); slicesContains(rankedNonGemini, "gpt-oss-120b-medium") {
		t.Fatalf("expected non-Gemini quota model gpt-oss-120b-medium to be excluded from optimize candidates, got %v", rankedNonGemini)
	}

	var fallbackCalls []string
	allFailSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-fail"}`)
			return
		}
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		fallbackCalls = append(fallbackCalls, body.Model)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":"RESOURCE_EXHAUSTED"}`)
	}))
	defer allFailSrv.Close()

	_, failErr := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text:    "测试指定模型失败不兜底",
		ModelID: "gemini-3.8-flash-medium",
		Accounts: []model.AccountInfo{
			{ID: "acc-primary", Profile: model.AccountProfile{Email: "p@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-1", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "acc-backup", Profile: model.AccountProfile{Email: "b@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-2", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
		},
		CandidateModels:  []string{"gemini-3-flash", "gpt-oss-120b-medium"},
		Quotas:           quotas,
		HTTPClient:       allFailSrv.Client(),
		OfficialEndpoint: allFailSrv.URL + "/v1internal:streamGenerateContent?alt=sse",
	})
	if failErr == nil || !strings.Contains(failErr.Error(), "gemini-3.8-flash-medium") || !strings.Contains(failErr.Error(), "更换提示词优化模型配置") {
		t.Fatalf("expected explicit model error prompting model config change, got %v", failErr)
	}
	if len(fallbackCalls) != 2 || fallbackCalls[0] != "gemini-3.8-flash-medium" || fallbackCalls[1] != "gemini-3.8-flash-medium" {
		t.Fatalf("expected no fallback to other models when preferred fails, got calls=%v", fallbackCalls)
	}
}

func slicesContains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func makeTestPNGDataURI(t *testing.T, w, h int) string {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode test png: %v", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestAnalyzeTranscriptImageDimensionsAndTileCalculation(t *testing.T) {
	smallURI := makeTestPNGDataURI(t, 300, 200)
	largeURI := makeTestPNGDataURI(t, 1600, 900) // ceil(1600/768)*ceil(900/768) = 3*2 = 6 tiles -> 6*258 = 1548

	localImgPath := filepath.Join(t.TempDir(), "shot.png")
	rawLarge, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(largeURI, "data:image/png;base64,"))
	if err != nil {
		t.Fatalf("decode large png: %v", err)
	}
	if err := os.WriteFile(localImgPath, rawLarge, 0o600); err != nil {
		t.Fatalf("write local img: %v", err)
	}

	transcriptPath := filepath.Join(t.TempDir(), "transcript.jsonl")
	lines := []string{
		fmt.Sprintf(`{"type":"USER_INPUT","content":[{"type":"image_url","image_url":{"url":%q}},{"type":"image_url","image_url":{"url":%q}}],"media":[{"mime_type":"image/png","uri":%q}]}`, smallURI, largeURI, localImgPath),
	}
	if err := os.WriteFile(transcriptPath, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	res, err := AnalyzeTranscriptFile(context.Background(), "conv-img-tiles", transcriptPath)
	if err != nil {
		t.Fatalf("AnalyzeTranscriptFile: %v", err)
	}
	wantTokens := int64(258 + 1548 + 1548)
	if res.AttachmentCount != 3 || res.AttachmentsTokens != wantTokens {
		t.Fatalf("AttachmentCount=%d Tokens=%d, want (3, %d)", res.AttachmentCount, res.AttachmentsTokens, wantTokens)
	}

	// 验证 WebP VP8X 头部位运算优先级（奇数低字节 + 多字节位移）
	webp := make([]byte, 30)
	copy(webp[0:4], "RIFF")
	copy(webp[8:12], "WEBP")
	copy(webp[12:16], "VP8X")
	// 1201 x 901 -> width-1 = 1200 (0x04b0), height-1 = 900 (0x0384)
	webp[24], webp[25], webp[26] = 0xb0, 0x04, 0x00
	webp[27], webp[28], webp[29] = 0x84, 0x03, 0x00
	w, h, ok := parseWebPDimensions(webp)
	if !ok || w != 1201 || h != 901 {
		t.Fatalf("parseWebPDimensions = (%d, %d, %v), want (1201, 901, true)", w, h, ok)
	}
}

func TestOptimizePromptSystemInstructionsAndChipBacktickCleaning(t *testing.T) {
	zhSys := BuildPromptOptimizeSystemPrompt("", true)
	for _, want := range []string{"[[CHIP_N:...]]", "原样保留", "单独占行"} {
		if !strings.Contains(zhSys, want) {
			t.Fatalf("expected zh system prompt to contain %q, got:\n%s", want, zhSys)
		}
	}
	enSys := BuildPromptOptimizeSystemPrompt("", false)
	for _, want := range []string{"[[CHIP_N:...]]", "verbatim", "one item per line"} {
		if !strings.Contains(enSys, want) {
			t.Fatalf("expected en system prompt to contain %q, got:\n%s", want, enSys)
		}
	}

	cleaned := CleanOptimizedPrompt("优化当前提示词：\n1. 排版清晰合理\n2. 保留 `[[CHIP_0:humanizer-zh]]`")
	wantCleaned := "优化当前提示词：\n1. 排版清晰合理\n2. 保留 [[CHIP_0:humanizer-zh]]"
	if cleaned != wantCleaned {
		t.Fatalf("CleanOptimizedPrompt = %q, want %q", cleaned, wantCleaned)
	}
}
