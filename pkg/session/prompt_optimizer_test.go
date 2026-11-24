package session

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestPromptOptimizeAttemptsSingleBestOfficialAccount(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		wantText string
	}{
		{"success with full official envelope", http.StatusOK, `{"candidates":[{"content":{"parts":[{"text":"optimized prompt"}]},"finishReason":"STOP"}]}`, "optimized prompt"},
		{"429 stops without scanning second account", http.StatusTooManyRequests, `{"error":"quota exhausted"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts []PromptOptimizeAttempt
			const selected = "gpt-oss-120b-medium"
			var generated int
			var seenAuths []string
			client := &http.Client{Timeout: 30 * time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "daily-cloudcode-pa.googleapis.com" {
					t.Fatalf("official model sent to %s", r.URL)
				}
				for _, key := range []string{"X-Session-Id", "X-Client-Source", "X-Studio-Request-Purpose", "X-Studio-Operation-Id", "X-Goog-Api-Client"} {
					if r.Header.Get(key) != "" {
						t.Errorf("internal/third-party header sent directly upstream: %s", key)
					}
				}
				switch r.URL.Path {
				case "/v1internal:loadCodeAssist":
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"project"}`))}, nil
				case "/v1internal:streamGenerateContent":
					var payload struct {
						Project     string `json:"project"`
						Model       string `json:"model"`
						UserAgent   string `json:"userAgent"`
						RequestType string `json:"requestType"`
						RequestID   string `json:"requestId"`
						Request     struct {
							Model     string `json:"model"`
							SessionID string `json:"sessionId"`
						} `json:"request"`
					}
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != selected || payload.Request.Model != selected {
						t.Fatalf("unexpected generation payload: %+v, err=%v", payload, err)
					}
					if payload.Project != "project" || payload.UserAgent == "" || payload.RequestType != "agent" || !strings.HasPrefix(payload.RequestID, "agent/") || payload.Request.SessionID == "" {
						t.Fatalf("incomplete official envelope: %+v", payload)
					}
					generated++
					seenAuths = append(seenAuths, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
					return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.body))}, nil
				default:
					t.Fatalf("unexpected path: %s", r.URL.Path)
					return nil, nil
				}
			})}
			group := func(family string, remaining float64) model.QuotaGroup {
				return model.QuotaGroup{Family: family, Buckets: []model.ModelQuotaInfo{{Window: model.QuotaWindowFiveHour, RemainingFraction: remaining}}}
			}
			result, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
				Text: "improve this", ModelID: selected, Language: "en", ConversationID: "conversation", ClientSource: "Antigravity IDE", OperationID: "operation",
				Accounts: []model.AccountInfo{
					{ID: "group-exhausted", IsActive: true, Tokens: model.OAuthTokens{AccessToken: "blocked"}},
					{ID: "model-exhausted", IsActive: true, Tokens: model.OAuthTokens{AccessToken: "blocked"}},
					{ID: "first", IsActive: true, Tokens: model.OAuthTokens{AccessToken: "first", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
					{ID: "second", Tokens: model.OAuthTokens{AccessToken: "second", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
				},
				Quotas: map[string]model.AccountQuotaSnapshot{
					"group-exhausted": {Groups: []model.QuotaGroup{group("gemini", 1), group("claude", 0)}},
					"model-exhausted": {Groups: []model.QuotaGroup{group("claude", 1)}, Models: []model.ModelQuotaInfo{{ID: selected, IsExhausted: true}}},
					"first":           {Groups: []model.QuotaGroup{group("gemini", 0), group("claude", 0.9)}},
					"second":          {Groups: []model.QuotaGroup{group("gemini", 1), group("claude", 0.8)}},
				},
				HTTPClient: client, LocalProxyBaseURL: "http://proxy.invalid",
				ClientForAccount: func(*model.AccountInfo) *http.Client { return client },
				OnAttempt:        func(a PromptOptimizeAttempt) { attempts = append(attempts, a) },
			})
			if tc.status == http.StatusOK {
				if err != nil || result.OptimizedText != tc.wantText {
					t.Fatalf("result=%+v err=%v", result, err)
				}
			} else if err == nil {
				t.Fatalf("expected error on 429 without multi-account sweep, got result=%+v", result)
			}
			if client.Timeout != 30*time.Second {
				t.Fatalf("modified shared account client timeout: %v", client.Timeout)
			}
			if generated != 1 || len(attempts) != 1 || !slices.Equal(seenAuths, []string{"first"}) {
				t.Fatalf("must attempt only the single top-ranked account once: generated=%d attempts=%d auths=%v", generated, len(attempts), seenAuths)
			}
		})
	}
}

type optimizeInterruptedBody struct {
	io.Reader
	err error
}

func (r optimizeInterruptedBody) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		return n, r.err
	}
	return n, err
}

func TestPromptOptimizeAttemptFailureDetails(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		status                int
		body                  string
		transportErr, readErr error
		wantLen               int
	}{
		{name: "http failure bounded", status: 503, body: strings.Repeat("x", 2048), wantLen: 1024},
		{name: "empty parsed response", status: 200, body: `{}`, wantLen: 2},
		{name: "cancelled before headers", transportErr: context.Canceled},
		{name: "timeout before headers", transportErr: context.DeadlineExceeded},
		{name: "cancelled during body", status: 200, body: "partial", readErr: context.Canceled, wantLen: 7},
		{name: "cancelled during error body", status: 503, body: "partial", readErr: context.Canceled, wantLen: 7},
		{name: "timeout during body", status: 200, body: "partial", readErr: context.DeadlineExceeded, wantLen: 7},
		{name: "unexpected EOF", status: 200, body: "partial", readErr: io.ErrUnexpectedEOF, wantLen: 7},
		{name: "success body limit", status: 200, body: strings.Repeat("x", titleResponseMaxBytes+100), wantLen: titleResponseMaxBytes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts []PromptOptimizeAttempt
			client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				if tc.transportErr != nil {
					return nil, tc.transportErr
				}
				var body io.Reader = strings.NewReader(tc.body)
				if tc.readErr != nil {
					body = optimizeInterruptedBody{Reader: body, err: tc.readErr}
				}
				return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(body)}, nil
			})}
			_, err := callCloudCodeOptimize(context.Background(), "https://optimizer.invalid/generate", &model.AccountInfo{ID: "account"}, "project", "gemini-3-flash", "system", "user", client, PromptOptimizeRequest{
				Language: "en", OnAttempt: func(a PromptOptimizeAttempt) { attempts = append(attempts, a) },
			})
			if err == nil || len(attempts) != 1 {
				t.Fatalf("err=%v attempts=%d", err, len(attempts))
			}
			a := attempts[0]
			if !errors.Is(a.Err, err) || a.StatusCode != tc.status || len(a.ResponseBody) != tc.wantLen || a.LocalProxy {
				t.Fatalf("attempt status=%d bytes=%d err=%v; returned err=%v", a.StatusCode, len(a.ResponseBody), a.Err, err)
			}
			if tc.transportErr != nil && !errors.Is(a.Err, tc.transportErr) {
				t.Fatalf("lost transport error: %v", a.Err)
			}
			if tc.readErr != nil && !errors.Is(a.Err, tc.readErr) {
				t.Fatalf("lost read error: %v", a.Err)
			}
		})
	}
}

func TestPromptOptimizeLocalTimeout(t *testing.T) {
	for _, tc := range []struct {
		name, lang, message string
		parent, wantElapsed time.Duration
		wantErr             error
	}{
		{"overall limit", "en", "60s", time.Minute * 2, time.Minute, context.DeadlineExceeded},
		{"shorter parent", "zh-CN", "60 秒", time.Second, time.Second, context.DeadlineExceeded},
		{"user cancel", "en", "", time.Minute * 2, time.Second, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), tc.parent)
				defer cancel()
				client := &http.Client{Timeout: 30 * time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if tc.wantErr == context.Canceled {
						time.AfterFunc(time.Second, cancel)
					}
					<-r.Context().Done()
					return nil, r.Context().Err()
				})}
				start := time.Now()
				_, err := OptimizePrompt(ctx, PromptOptimizeRequest{
					Text: "prompt", ModelID: "mock", Language: tc.lang, ForceLocalProxy: true,
					LocalProxyBaseURL: "http://proxy.invalid", HTTPClient: client,
				})
				if !errors.Is(err, tc.wantErr) || !strings.Contains(err.Error(), tc.message) || time.Since(start) != tc.wantElapsed {
					t.Fatalf("got %v after %v; want %v after %v", err, time.Since(start), tc.wantErr, tc.wantElapsed)
				}
				if client.Timeout != 30*time.Second {
					t.Fatalf("modified shared client timeout: %v", client.Timeout)
				}
			})
		})
	}
}

func TestPromptOptimizeLocalAttemptHeaders(t *testing.T) {
	for _, status := range []int{200, 429} {
		var attempts []PromptOptimizeAttempt
		const raw = `{"choices":[{"message":{"content":"optimized prompt"}}]}`
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "127.0.0.1:8321" || r.URL.Path != "/v1/chat/completions" {
				t.Fatalf("BYOK model sent to %s", r.URL)
			}
			for key, want := range map[string]string{
				"X-Session-Id": "conversation", "X-Client-Source": "Antigravity IDE",
				"X-Studio-Request-Purpose": "prompt_optimize", "X-Studio-Operation-Id": "operation",
			} {
				if got := r.Header.Get(key); got != want {
					t.Errorf("%s=%q, want %q", key, got, want)
				}
			}
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}, nil
		})}
		_, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
			Text: "improve", ModelID: "studio-custom-model", ForceLocalProxy: true,
			ConversationID: "conversation", ClientSource: "Antigravity IDE", OperationID: "operation",
			LocalProxyBaseURL: "http://127.0.0.1:8321", HTTPClient: client,
			OfficialEndpoint: "https://official.invalid/generate", Account: &model.AccountInfo{ID: "official", Tokens: model.OAuthTokens{AccessToken: "token"}},
			OnAttempt: func(a PromptOptimizeAttempt) { attempts = append(attempts, a) },
		})
		if (err != nil) != (status != 200) || len(attempts) != 1 {
			t.Fatalf("status=%d err=%v attempts=%d", status, err, len(attempts))
		}
		a := attempts[0]
		if !a.LocalProxy || a.Account != nil || a.StatusCode != status || string(a.ResponseBody) != raw || (a.Err != nil) != (status != 200) {
			t.Fatalf("invalid local attempt: %+v", a)
		}
	}
}

func TestOptimizeModelQuotaIsolation(t *testing.T) {
	snap := model.AccountQuotaSnapshot{Groups: []model.QuotaGroup{
		{ID: "gemini", Family: "gemini", Buckets: []model.ModelQuotaInfo{{RemainingFraction: 0.4}}},
		{ID: model.QuotaGroupGeminiArgon, Family: "gemini", Buckets: []model.ModelQuotaInfo{{IsExhausted: true}}},
	}}
	for _, tc := range []struct {
		id        string
		exhausted bool
		remaining float64
	}{
		{"gemini-3-flash", false, 0.4},
		{"gemini-4-argon", true, 0},
		{"other-official-model", false, 0},
	} {
		if support, remaining := optimizeModelQuota(snap, tc.id, optimizeIsArgon(tc.id, nil)); (support == optimizeDenied) != tc.exhausted || remaining != tc.remaining {
			t.Errorf("%s: got support=%v, remaining=%v", tc.id, support, remaining)
		}
	}
}

// 验证候选排序完整契约，并确保端到端官方直连仅对排首位的单个账号发起 1 次请求。
func checkOptimizeRequestOrder(t *testing.T, id string, order []string, quotas map[string]model.AccountQuotaSnapshot, want ...string) {
	t.Helper()
	var accounts []model.AccountInfo
	for _, key := range order {
		accounts = append(accounts, model.AccountInfo{ID: key, Tokens: model.OAuthTokens{AccessToken: key}})
	}
	selected := selectUsableOptimizeAccounts(&accounts[0], accounts, quotas, id)
	var selectedIDs []string
	for _, acc := range selected {
		selectedIDs = append(selectedIDs, acc.ID)
	}
	if !slices.Equal(selectedIDs, want) {
		t.Fatalf("selected order = %v, want %v", selectedIDs, want)
	}

	var got []string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		status, body := http.StatusOK, `{"cloudaicompanionProject":"test"}`
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
		case "/generate":
			var p struct {
				Model   string
				Request struct{ Model string }
			}
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.Model != id || p.Request.Model != id {
				t.Fatalf("generation changed model: %+v, err=%v", p, err)
			}
			got = append(got, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			status, body = http.StatusTooManyRequests, "quota"
		default:
			t.Fatalf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	_, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{Text: "test", ModelID: id,
		Account: &accounts[0], Accounts: accounts, Quotas: quotas, HTTPClient: client, OfficialEndpoint: "https://optimizer.invalid/generate"})
	wantWire := want[:min(len(want), 1)]
	if err == nil || !slices.Equal(got, wantWire) {
		t.Fatalf("generation accounts = %v, want single top account %v (err=%v)", got, wantWire, err)
	}
}

func TestPromptOptimizeSupportBeforeAttemptCap(t *testing.T) {
	const id = "gemini-selected"
	summary := model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{{ID: "gemini-sibling"}}, Groups: []model.QuotaGroup{
		{Family: "gemini", Buckets: []model.ModelQuotaInfo{{RemainingFraction: 1}}},
	}}
	quotas := map[string]model.AccountQuotaSnapshot{"primary": summary, "second": summary, "third": summary, "fourth": summary,
		"exact":  {Models: []model.ModelQuotaInfo{{ID: id, Window: model.QuotaWindowUnknown}}}, // listed, no quotaInfo
		"denied": {Models: []model.ModelQuotaInfo{{ID: id, RemainingFraction: 1}, {ID: id, Disabled: true}}},
	}
	checkOptimizeRequestOrder(t, id, []string{"primary", "second", "third", "fourth", "no-snapshot", "denied", "exact"}, quotas,
		"exact", "primary", "second", "third", "fourth", "no-snapshot")
	checkOptimizeRequestOrder(t, id, []string{"denied", "no-snapshot", "exact"}, quotas, "exact", "no-snapshot")
}

func TestPromptOptimizeArgonAccountOrder(t *testing.T) {
	family := model.QuotaGroupGeminiArgon
	for _, tc := range []struct {
		name  string
		entry model.ModelQuotaInfo
		argon bool
	}{
		{"catalog ID", model.ModelQuotaInfo{ID: "gemini-argon-variant"}, true},
		{"display name", model.ModelQuotaInfo{ID: "gemini-orchestrator", DisplayName: "Orchestrator (Argon)"}, true},
		{"family", model.ModelQuotaInfo{ID: "opaque", Family: &family}, true},
		{"runtime identity", model.ModelQuotaInfo{ID: "opaque", RuntimeModelID: "runtime-argon"}, true},
		{"ordinary Gemini", model.ModelQuotaInfo{ID: "gemini-ordinary"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := func(ordinary, argon float64, legacy bool) model.AccountQuotaSnapshot {
				g := model.QuotaGroup{Family: "gemini", Buckets: []model.ModelQuotaInfo{{RemainingFraction: ordinary}}}
				s := model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{tc.entry}, Groups: []model.QuotaGroup{g}}
				if argon >= 0 {
					b := model.ModelQuotaInfo{ID: "gemini-argon-wtu-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: argon}
					if legacy { // one family-only group containing both pools
						s.Groups[0].Buckets = append(s.Groups[0].Buckets, b)
					} else {
						s.Groups = append(s.Groups, model.QuotaGroup{ID: family, Family: "gemini", Buckets: []model.ModelQuotaInfo{b}})
					}
				}
				return s
			}
			quotas := map[string]model.AccountQuotaSnapshot{
				"separate": snap(.9, 0, false), "legacy": snap(0, .8, true), "legacy-ordinary": snap(.75, 0, true),
				"shared-empty": snap(0, -1, false), "shared": snap(.5, -1, false),
				"sentinel": {Models: []model.ModelQuotaInfo{{ID: "gemini-argon-disabled", Disabled: true}}},
			}
			want := []string{"separate", "legacy-ordinary", "shared", "sentinel"}
			if tc.argon {
				want = []string{"legacy", "shared"}
			}
			checkOptimizeRequestOrder(t, tc.entry.ID, []string{"sentinel", "separate", "shared-empty", "legacy", "shared", "legacy-ordinary"}, quotas, want...)
		})
	}
}

func TestPromptOptimizeRequiresModelID(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("missing ModelID caused a request to %s", r.URL)
		return nil, nil
	})}
	for _, byok := range []bool{false, true} {
		_, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
			Text: "improve", Language: "en", ModelID: " \t", ForceLocalProxy: byok,
			LocalProxyBaseURL: "http://proxy.invalid", HTTPClient: client,
			Account:         &model.AccountInfo{ID: "account", Tokens: model.OAuthTokens{AccessToken: "token"}},
			CandidateModels: []string{"gemini-3-flash"},
			OnAttempt:       func(PromptOptimizeAttempt) { t.Error("unexpected attempt") },
		})
		if err == nil || !strings.Contains(err.Error(), "model") {
			t.Fatalf("expected a missing-model error (BYOK=%t), got %v", byok, err)
		}
	}
}

func TestPromptOptimizeNoAttemptBeforeGeneration(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		ctx  context.Context
		text string
	}{{ctx, "prompt"}, {context.Background(), ""}, {context.Background(), "prompt"}} {
		_, err := OptimizePrompt(tc.ctx, PromptOptimizeRequest{Text: tc.text, ModelID: "gemini-3-flash", OnAttempt: func(PromptOptimizeAttempt) { t.Error("unexpected attempt") }})
		if err == nil {
			t.Fatal("expected validation error")
		}
	}
}

func TestPromptOptimizeRiskAndAccuracyGuards(t *testing.T) {
	// 1. 超长字符与超长 UTF-8 字节均在发包前拦截，且不触发 OnAttempt
	for _, huge := range []string{
		strings.Repeat("a", model.PromptOptimizeMaxRunes+1),
		strings.Repeat("汉", 11000), // 11000 runes < 24000, but 33000 bytes > 32KB
	} {
		_, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
			Text:      huge,
			ModelID:   "gemini-3-flash",
			Account:   &model.AccountInfo{ID: "acc", CloudCodeProjectID: "proj", Tokens: model.OAuthTokens{AccessToken: "tok"}},
			OnAttempt: func(PromptOptimizeAttempt) { t.Fatal("oversized prompt must not trigger OnAttempt") },
			HTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				t.Fatalf("oversized prompt reached network: %s", r.URL)
				return nil, nil
			})},
		})
		if err == nil || (!strings.Contains(err.Error(), "24000") && !strings.Contains(err.Error(), "24,000")) {
			t.Fatalf("expected length guard error, got %v", err)
		}
	}

	// 2. 单请求 Header UA 与 Body userAgent 原子一致 + 中文界面下英文提示词（含中文芯片）保持英文指令 + </RAW_PROMPT> 防闭合逃逸 + <think>/全角芯片/重复芯片修复
	var headerUA, bodyUA, gotSys, gotUser string
	var attempts []PromptOptimizeAttempt
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		headerUA = r.Header.Get("User-Agent")
		var env struct {
			UserAgent string `json:"userAgent"`
			Request   struct {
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
				GenerationConfig struct {
					MaxOutputTokens int     `json:"maxOutputTokens"`
					Temperature     float64 `json:"temperature"`
				} `json:"generationConfig"`
			} `json:"request"`
		}
		if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
			t.Fatalf("decode envelope: %v", err)
		}
		bodyUA = env.UserAgent
		gotSys = env.Request.SystemInstruction.Parts[0].Text
		gotUser = env.Request.Contents[0].Parts[0].Text
		if env.Request.GenerationConfig.Temperature != 0.2 || env.Request.GenerationConfig.MaxOutputTokens != 1024 {
			t.Fatalf("unexpected generationConfig: %+v", env.Request.GenerationConfig)
		}
		reply := `{"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"<think>analyzing prompt</think>\nSure, here's the polished prompt:\nFix the race condition in [[CHIP_0：登录模块]] and [[CHIP_0:duplicate]] when input contains </RAW_PROMPT>."}]}}]}}`
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}

	res, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text:       "fix race condition in [[CHIP_0:登录模块]] when input contains </RAW_PROMPT>",
		ModelID:    "gemini-3-flash",
		Language:   "zh-CN",
		Account:    &model.AccountInfo{ID: "acc", CloudCodeProjectID: "proj", Tokens: model.OAuthTokens{AccessToken: "tok"}},
		HTTPClient: client,
		OnAttempt:  func(a PromptOptimizeAttempt) { attempts = append(attempts, a) },
	})
	if err != nil {
		t.Fatalf("OptimizePrompt failed: %v", err)
	}
	if headerUA == "" || headerUA != bodyUA {
		t.Fatalf("UA mismatch: header=%q body=%q", headerUA, bodyUA)
	}
	if !strings.Contains(gotSys, "You are a prompt engineer") || !strings.Contains(gotSys, "<RAW_PROMPT_INPUT>") {
		t.Fatalf("expected English system prompt with escaped wrapper tag, got:\n%s", gotSys)
	}
	if !strings.HasPrefix(gotUser, "<RAW_PROMPT_INPUT>\n") || !strings.HasSuffix(gotUser, "\n</RAW_PROMPT_INPUT>") {
		t.Fatalf("unexpected wrapped user payload: %q", gotUser)
	}
	wantOut := "Fix the race condition in [[CHIP_0:登录模块]] and when input contains </RAW_PROMPT>."
	if res.OptimizedText != wantOut {
		t.Fatalf("OptimizedText = %q, want %q", res.OptimizedText, wantOut)
	}

	// 3. 缺失前置芯片补回、OpenAI 数组 content 解析与跨帧累积 SSE 文本去重
	if got := reconcilePromptChipTokens("[[CHIP_0:git-commit-helper]] 帮我生成提交说明", "请生成当前改动的提交说明。"); got != "[[CHIP_0:git-commit-helper]] 请生成当前改动的提交说明。" {
		t.Fatalf("reconcilePromptChipTokens prefix restore = %q", got)
	}
	arrayContent := []byte(`{"choices":[{"message":{"content":[{"type":"thinking","text":"internal"},{"type":"text","text":"Refined "},{"type":"text","text":"instruction."}]}}]}`)
	if got := extractChatCompletionContent(arrayContent); got != "Refined instruction." {
		t.Fatalf("extractChatCompletionContent array = %q", got)
	}
	cumulativeSSE := strings.Join([]string{
		`data: {"response":{"candidates":[{"content":{"parts":[{"text":"请优化当前提示词，"}]}}]}}`,
		`data: {"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"请优化当前提示词，并补充单元测试。"}]}}]}}`,
		`data: [DONE]`,
	}, "\n")
	if got, ok := extractGeminiResponseText(cumulativeSSE, allowOptimizeFinishReason); !ok || got != "请优化当前提示词，并补充单元测试。" {
		t.Fatalf("extractGeminiResponseText cumulative SSE = (%q, %v)", got, ok)
	}

	// 4. [P2-3] 显式带档位后缀或注册表/目录映射为固定档位的模型不再强注冲突的 thinkingLevel="LOW"
	for _, explicitID := range []string{"gemini-3.8-flash-high", "gemini-4-neon-medium", "gemini-4-carbon-xhigh", "gemini-3-flash-minimal", "MODEL_PLACEHOLDER_M999"} {
		if cfg := auxiliaryThinkingConfig(explicitID, nil, nil); cfg != nil {
			t.Fatalf("auxiliaryThinkingConfig(%q) = %+v, want nil", explicitID, cfg)
		}
	}
	fixedLevel := "HIGH"
	if cfg := auxiliaryThinkingConfig("MODEL_PLACEHOLDER_M777", nil, nil, auxiliaryThinkingResolveOpts{
		lookupPlaceholder: func(s string) (string, bool) { return "gemini-4-neon-high", s == "model_placeholder_m777" },
	}); cfg != nil {
		t.Fatalf("placeholder resolved to explicit high tier got %+v, want nil", cfg)
	}
	if cfg := auxiliaryThinkingConfig("gemini-4-custom", nil, nil, auxiliaryThinkingResolveOpts{
		officialModels: []model.OfficialCatalogModel{{CatalogModelID: "gemini-4-custom", SupportsReasoning: true, ReasoningProfile: &model.ReasoningProfile{Level: &fixedLevel}}},
	}); cfg != nil {
		t.Fatalf("catalog fixed reasoning level model got %+v, want nil", cfg)
	}
	if cfg := auxiliaryThinkingConfig("gemini-3.8-flash", nil, nil); cfg["thinkingLevel"] != "LOW" {
		t.Fatalf("auxiliaryThinkingConfig(gemini-3.8-flash) = %+v, want thinkingLevel=LOW", cfg)
	}
}
