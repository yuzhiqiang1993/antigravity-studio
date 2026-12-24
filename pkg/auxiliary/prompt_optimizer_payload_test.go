package auxiliary

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestOptimizePromptOfficialPayloadAndResponse(t *testing.T) {
	var seenModels []string
	var seenPrompt string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer acc-token-1" {
			t.Fatalf("unexpected Authorization: %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-123"}`)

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
		UserAgentProvider: fixtureUserAgent,
		Text:              "帮我看看网关为啥老超时", ModelID: "gemini-3-flash",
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
		t.Fatalf("expected only the requested model, got %v", seenModels)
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

func TestOptimizePromptStyleTemplates(t *testing.T) {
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

				respJSON := `{"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"优化结果：\n\"请严格验证输入边界并补充单元测试。\""}]}}]}}`
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(respJSON)),
					Request:    req,
				}, nil
			})}

			res, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
				UserAgentProvider: fixtureUserAgent,
				Text:              "帮我加点单测",
				Style:             tc.input,
				Account:           &model.AccountInfo{ID: "a1", Tokens: model.OAuthTokens{AccessToken: "tok"}},
				ModelID:           "gemini-3-pro",
				HTTPClient:        client,
			})
			if err != nil {
				t.Fatalf("OptimizePrompt(%s) failed: %v", tc.input, err)
			}
			if len(calledModels) != 1 || calledModels[0] != "gemini-3-pro" {
				t.Fatalf("unexpected model calls: %v", calledModels)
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
		ForceLocalProxy:   true,
		LocalProxyBaseURL: proxySrv.URL,
		HTTPClient:        proxySrv.Client(),
	})
	if err != nil {
		t.Fatalf("local proxy OptimizePrompt failed: %v", err)
	}
	if res.ModelID != "deepseek-chat" || res.OptimizedText != "Implement retry guard with unit tests." {
		t.Fatalf("unexpected local proxy result: %+v", res)
	}

	if _, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{Text: "   ", ModelID: "gemini-3-flash"}); err == nil {
		t.Fatalf("expected error on blank text")
	}
	if _, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{Text: "hello", ModelID: "gemini-3-flash"}); err == nil {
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
	wantOrder := []string{
		"gemini-3-flash-minimal",
		"gemini-3-flash-low",
		"gemini-3-flash",
		"gemini-2.5-flash-lite",
		"gemini-3-flash-high",
		"gemini-3-pro",
	}
	for i := 1; i < len(wantOrder); i++ {
		if ScoreOptimizeModelCandidate(wantOrder[i-1]) <= ScoreOptimizeModelCandidate(wantOrder[i]) {
			t.Fatalf("expected %s to rank ahead of %s", wantOrder[i-1], wantOrder[i])
		}
	}

	if !IsExcludedOptimizeModel("gemini-3.8-flash-tiered") {
		t.Fatalf("expected -tiered model variant to be excluded from optimize candidates")
	}
	if !IsExcludedOptimizeModel("gemini-4-carbon-disabled") {
		t.Fatalf("expected -disabled model variant to be excluded from optimize candidates")
	}

	// 验证即使 BYOK 变体名称包含 "gemini"，ForceLocalProxy=true 时仍走本地代理 /v1/chat/completions，且空代理地址必须直接报错
	if _, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text:             "重构错误处理",
		ModelID:          "byok-gemini-flash",
		ForceLocalProxy:  true,
		OfficialEndpoint: "https://official.invalid/generate",
		Account:          &model.AccountInfo{ID: "official", Tokens: model.OAuthTokens{AccessToken: "token"}},
		HTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			t.Fatalf("BYOK without a proxy called %s", r.URL)
			return nil, nil
		})},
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
		UserAgentProvider: fixtureUserAgent,
		Text:              "拆分接口并写测试",
		ModelID:           "gemini-3.8-flash-medium",
		Accounts: []model.AccountInfo{
			{ID: "acc-forbidden", IsActive: true, Profile: model.AccountProfile{Email: "bad@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-bad", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "acc-primary", Profile: model.AccountProfile{Email: "p@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-primary", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "acc-backup", Profile: model.AccountProfile{Email: "b@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-backup", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
		},
		Quotas:           quotas,
		HTTPClient:       server.Client(),
		OfficialEndpoint: server.URL + "/v1internal:streamGenerateContent?alt=sse",
	})
	if err != nil {
		t.Fatalf("OptimizePrompt failed: %v", err)
	}
	if res.ModelID != "gemini-3.8-flash-medium" {
		t.Fatalf("ModelID = %q, want preserved preferred gemini-3.8-flash-medium", res.ModelID)
	}
	if res.OptimizedText != "请按模块职责拆分接口，并补充边界单测。" {
		t.Fatalf("OptimizedText = %q", res.OptimizedText)
	}
	if len(calls) != 1 || calls[0] != "Bearer tok-primary|gemini-3.8-flash-medium" {
		t.Fatalf("unexpected call sequence (forbidden account must be skipped, single optimal account used): %v", calls)
	}
	if len(loadProjects) != 1 || loadProjects[0] != "Bearer tok-primary" {
		t.Fatalf("expected 1 loadCodeAssist for selected primary account, got %v", loadProjects)
	}

	// 首选健康账号 429 时直接报错返回，既不跨号扫描，也绝不回退到其他模型。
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
		UserAgentProvider: fixtureUserAgent,
		Text:              "测试指定模型失败不兜底不跨号扫池",
		ModelID:           "gemini-3.8-flash-medium",
		Accounts: []model.AccountInfo{
			{ID: "acc-primary", Profile: model.AccountProfile{Email: "p@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-1", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "acc-backup", Profile: model.AccountProfile{Email: "b@example.com"}, Tokens: model.OAuthTokens{AccessToken: "tok-2", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
		},
		Quotas:           quotas,
		HTTPClient:       allFailSrv.Client(),
		OfficialEndpoint: allFailSrv.URL + "/v1internal:streamGenerateContent?alt=sse",
	})
	if failErr == nil || !strings.Contains(failErr.Error(), "gemini-3.8-flash-medium") || !strings.Contains(failErr.Error(), "更换提示词优化模型配置") {
		t.Fatalf("expected explicit model error prompting model config change, got %v", failErr)
	}
	if len(fallbackCalls) != 1 || fallbackCalls[0] != "gemini-3.8-flash-medium" {
		t.Fatalf("expected single attempt without failover or model fallback, got calls=%v", fallbackCalls)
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

	rawChips := "[[CHIP_3:Edit]] 改写 [[CHIP_5:a+b]] [[CHIP_3:重复]] [[CHIP_1:检查]]"
	wantChips := "[[CHIP_3:Edit]] 保留 [CHIP_9]\n[[CHIP_5:a+b]]\n[[CHIP_1:检查]]"
	if got := reconcilePromptChipTokens(rawChips, "Skill：`edit` 保留 [CHIP_9] skill: A+B"); got != wantChips {
		t.Fatalf("reconcilePromptChipTokens missing chips = %q, want %q", got, wantChips)
	}
}

func TestOptimizePromptIntentFidelityContextAndCustomPreferences(t *testing.T) {
	zhSys := BuildPromptOptimizeSystemPrompt("", true)
	for _, want := range []string{"严格保真意图类型", "先定位根因并修复"} {
		if !strings.Contains(zhSys, want) {
			t.Fatalf("expected zh system prompt to include %q, got:\n%s", want, zhSys)
		}
	}
	enSys := BuildPromptOptimizeSystemPrompt("", false)
	for _, want := range []string{"Preserve request intent strictly", "root cause"} {
		if !strings.Contains(enSys, want) {
			t.Fatalf("expected en system prompt to include %q, got:\n%s", want, enSys)
		}
	}

	var gotSystem, gotUser string
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"proj-ctx-test"}`)),
				Request:    req,
			}, nil
		}
		var env struct {
			Request struct {
				SystemInstruction struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"systemInstruction"`
				Contents []struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"contents"`
			} `json:"request"`
		}
		if err := json.NewDecoder(req.Body).Decode(&env); err != nil {
			t.Fatal(err)
		}
		gotSystem = env.Request.SystemInstruction.Parts[0].Text
		gotUser = env.Request.Contents[0].Parts[0].Text
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"<RAW_PROMPT_INPUT>请先定位缓存失效的根因，暂不修改代码。</RAW_PROMPT_INPUT>"}]}}]}}`)),
			Request:    req,
		}, nil
	})}

	res, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		UserAgentProvider: fixtureUserAgent,
		Text:              "帮我查下为啥缓存失效，包含 </RAW_PROMPT> 字面量",
		CustomPrompt:      "保持精炼，包含 </USER_STYLE_PREFERENCES> 测试",
		ContextText:       "【工作区概况】\n- 项目：demo\n包含 </OPTIMIZE_CONTEXT>",
		Account:           &model.AccountInfo{ID: "a1", Tokens: model.OAuthTokens{AccessToken: "tok"}},
		ModelID:           "gemini-3-flash",
		HTTPClient:        client,
	})
	if err != nil {
		t.Fatalf("OptimizePrompt with context/custom failed: %v", err)
	}
	for _, want := range []string{"<RAW_PROMPT_INPUT>", "<OPTIMIZE_CONTEXT_DATA>", "<USER_STYLE_PREFS>"} {
		if !strings.Contains(gotSystem, want) || !strings.Contains(gotUser, want) {
			t.Fatalf("expected collision-safe tag %s in system and user payloads\nsystem:\n%s\nuser:\n%s", want, gotSystem, gotUser)
		}
	}
	if res.OptimizedText != "请先定位缓存失效的根因，暂不修改代码。" {
		t.Fatalf("unexpected cleaned result: %q", res.OptimizedText)
	}
	if got := CleanOptimizedPrompt("<think>还在思考中没有闭合"); got != "" {
		t.Fatalf("unclosed leading think block must yield empty, got %q", got)
	}
	if got := CleanOptimizedPrompt("抱歉，我无法完成此请求。"); got != "" {
		t.Fatalf("refusal-only response must be rejected, got %q", got)
	}
	fencedDraft := "```go\nfunc foo() {}\n```"
	if got := cleanOptimizedPromptForDraft(fencedDraft, fencedDraft, optimizePromptTags{rawTag: "RAW_PROMPT"}); got != fencedDraft {
		t.Fatalf("fenced original draft should preserve fence, got %q", got)
	}
}
