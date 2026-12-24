package auxiliary

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestTitleGenerationContract(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || !strings.HasSuffix(req.URL.Path, ":streamGenerateContent") {
			t.Fatalf("unexpected title request: %s %s", req.Method, req.URL)
		}
		if req.Header.Get("Authorization") != "Bearer access-token" || req.Header.Get("Accept") != "text/event-stream" {
			t.Fatalf("missing title request headers: %v", req.Header)
		}

		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			Project     string `json:"project"`
			Model       string `json:"model"`
			UserAgent   string `json:"userAgent"`
			RequestType string `json:"requestType"`
			RequestID   string `json:"requestId"`
			Request     struct {
				SessionID string `json:"sessionId"`
				Contents  []struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"contents"`
			} `json:"request"`
		}
		if err := json.Unmarshal(body, &envelope); err != nil {
			t.Fatalf("decode title request: %v", err)
		}
		if envelope.Project != "proj-title-test" || envelope.RequestType != "agent" ||
			envelope.UserAgent == "" || !strings.HasPrefix(envelope.RequestID, "agent/") ||
			envelope.Request.SessionID == "" {
			t.Fatalf("incomplete official envelope: %+v", envelope)
		}
		if envelope.Model != "gemini-test" || len(envelope.Request.Contents) != 1 || len(envelope.Request.Contents[0].Parts) != 1 {
			t.Fatalf("unexpected title request envelope: %+v", envelope)
		}
		var sent TitleRequest
		if err := json.Unmarshal([]byte(envelope.Request.Contents[0].Parts[0].Text), &sent); err != nil {
			t.Fatalf("decode embedded title request: %v", err)
		}
		if sent.Conversation != "排查代理超时" || sent.CurrentTitle != "旧标题" || sent.RequestedCount != 2 ||
			len(sent.RejectedTitles) != 1 || sent.RejectedTitles[0] != "被拒绝" {
			t.Fatalf("unexpected embedded title request: %+v", sent)
		}

		response := "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"thought\":true,\"text\":\"内部思考\"},{\"text\":\"{\\\"titles\\\":[\\\"旧标题\\\",\\\"被拒绝\\\",\\\"排查代理超时原因\\\",\\\"修复登录回调错误\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(response)),
			Request:    req,
		}, nil
	})}

	titles, err := GenerateTitles(context.Background(), SessionTitleGenerationRequest{
		TitleRequest: TitleRequest{
			Conversation:   "排查代理超时",
			CurrentTitle:   "旧标题",
			RejectedTitles: []string{"被拒绝"},
			RequestedCount: 2,
		},
		ModelID: "gemini-test",
		IsZh:    true,
		AuxiliaryExecution: AuxiliaryExecution{
			UserAgentProvider: fixtureUserAgent,
			Account:           &model.AccountInfo{ID: "acc-title", CloudCodeProjectID: "proj-title-test", Tokens: model.OAuthTokens{AccessToken: "access-token"}},
			HTTPClient:        client,
		},
	})
	if err != nil {
		t.Fatalf("generate titles: %v", err)
	}
	if len(titles) != 2 || titles[0] != "排查代理超时原因" || titles[1] != "修复登录回调错误" {
		t.Fatalf("titles = %v", titles)
	}
}

func TestTitleResponseSizeLimit(t *testing.T) {
	const maxBytes = 1 << 20
	const title = "排查代理超时原因"
	const geminiBody = "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查代理超时原因\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
	const chatBody = `{"choices":[{"message":{"content":"{\"titles\":[\"排查代理超时原因\"]}"}}]}`

	for _, protocol := range []struct {
		name string
		body string
		call func(*http.Client) ([]string, error)
	}{
		{"gemini", geminiBody, func(client *http.Client) ([]string, error) {
			return GenerateTitles(context.Background(), SessionTitleGenerationRequest{
				TitleRequest: TitleRequest{Conversation: "排查代理超时", RequestedCount: 1},
				ModelID:      "gemini-test",
				IsZh:         true,
				AuxiliaryExecution: AuxiliaryExecution{
					UserAgentProvider: fixtureUserAgent,
					Account:           &model.AccountInfo{ID: "acc-title", CloudCodeProjectID: "proj-title-test", Tokens: model.OAuthTokens{AccessToken: "test-token"}},
					HTTPClient:        client,
				},
			})
		}},
		{"chat-completions", chatBody, func(client *http.Client) ([]string, error) {
			return GenerateTitles(context.Background(), SessionTitleGenerationRequest{
				TitleRequest: TitleRequest{Conversation: "排查代理超时", RequestedCount: 1},
				ModelID:      "test-model",
				IsZh:         true,
				AuxiliaryExecution: AuxiliaryExecution{
					UserAgentProvider: fixtureUserAgent,
					ForceLocalProxy:   true,
					LocalProxyBaseURL: "http://127.0.0.1:1",
					HTTPClient:        client,
				},
			})
		}},
	} {
		for _, size := range []int{maxBytes, maxBytes + 1, maxBytes + 4096} {
			t.Run(fmt.Sprintf("%s/%d", protocol.name, size), func(t *testing.T) {
				body := &countedTitleResponse{Reader: strings.NewReader(protocol.body + strings.Repeat(" ", size-len(protocol.body)))}
				client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body, Request: req}, nil
				})}
				titles, err := protocol.call(client)
				if size == maxBytes {
					if err != nil || len(titles) != 1 || titles[0] != title {
						t.Fatalf("response at limit: titles=%v err=%v", titles, err)
					}
				} else if err == nil || !strings.Contains(err.Error(), "响应超过") || len(titles) != 0 {
					t.Fatalf("oversized response: titles=%v err=%v", titles, err)
				}
				wantRead := size
				if wantRead > maxBytes+1 {
					wantRead = maxBytes + 1
				}
				if body.read != wantRead || !body.closed {
					t.Fatalf("response read=%d, want %d, closed=%v", body.read, wantRead, body.closed)
				}
			})
		}
	}
}

type countedTitleResponse struct {
	io.Reader
	read   int
	closed bool
}

func (body *countedTitleResponse) Read(p []byte) (int, error) {
	n, err := body.Reader.Read(p)
	body.read += n
	return n, err
}

func (body *countedTitleResponse) Close() error {
	body.closed = true
	return nil
}

func TestTitleResponseErrorLimits(t *testing.T) {
	for _, tc := range []struct {
		name        string
		wantRead    int
		wantMessage string
		call        func(*http.Client) ([]string, error)
	}{
		{"gemini", 1024, "HTTP 429", func(client *http.Client) ([]string, error) {
			return GenerateTitles(context.Background(), SessionTitleGenerationRequest{
				TitleRequest: TitleRequest{Conversation: "排查代理超时"},
				ModelID:      "gemini-test",
				IsZh:         true,
				AuxiliaryExecution: AuxiliaryExecution{
					UserAgentProvider: fixtureUserAgent,
					Account:           &model.AccountInfo{ID: "acc-title", CloudCodeProjectID: "proj-title-test", Tokens: model.OAuthTokens{AccessToken: "test-token"}},
					HTTPClient:        client,
				},
			})
		}},
		{"chat-completions", (1 << 20) + 1, "响应超过 1048576 字节上限", func(client *http.Client) ([]string, error) {
			return GenerateTitles(context.Background(), SessionTitleGenerationRequest{
				TitleRequest: TitleRequest{Conversation: "排查代理超时"},
				ModelID:      "test-model",
				IsZh:         true,
				AuxiliaryExecution: AuxiliaryExecution{
					UserAgentProvider: fixtureUserAgent,
					ForceLocalProxy:   true,
					LocalProxyBaseURL: "http://127.0.0.1:1",
					HTTPClient:        client,
				},
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &countedTitleResponse{Reader: strings.NewReader(strings.Repeat("x", (1<<20)+4096))}
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusTooManyRequests, Header: make(http.Header), Body: body, Request: req}, nil
			})}
			_, err := tc.call(client)
			if err == nil || !strings.Contains(err.Error(), tc.wantMessage) {
				t.Fatalf("unexpected error: %v", err)
			}
			if body.read != tc.wantRead || !body.closed {
				t.Fatalf("response read=%d, want %d, closed=%v", body.read, tc.wantRead, body.closed)
			}
		})
	}
}

func TestExtractGeminiResponseFinishReasonPolicy(t *testing.T) {
	makePayload := func(reason, text string) string {
		return fmt.Sprintf(`{"response":{"candidates":[{"finishReason":%q,"content":{"parts":[{"text":%q}]}}]}}`, reason, text)
	}

	// 标题生成仅接受 "", "STOP", "FINISH_REASON_UNSPECIFIED"；其余原因不提取候选正文（返回原文）。
	for _, reason := range []string{"", "STOP", "FINISH_REASON_UNSPECIFIED"} {
		payload := makePayload(reason, `{"titles":["标题A"]}`)
		if got := extractResponseText(payload); got != `{"titles":["标题A"]}` {
			t.Fatalf("extractResponseText(%q) = %q, want extracted JSON", reason, got)
		}
	}
	for _, reason := range []string{"MAX_TOKENS", "SAFETY"} {
		payload := makePayload(reason, `{"titles":["标题A"]}`)
		if got := extractResponseText(payload); got != payload {
			t.Fatalf("extractResponseText(%q) should reject candidate and return raw payload, got %q", reason, got)
		}
	}

	// 提示词优化接受 "MAX_TOKENS" 等，仅拦截 5 类安全/合规终止原因。
	if got := extractOptimizeResponseText([]byte(makePayload("MAX_TOKENS", "优化结果"))); got != "优化结果" {
		t.Fatalf("extractOptimizeResponseText(MAX_TOKENS) = %q, want 优化结果", got)
	}
	for _, blocked := range []string{"SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII"} {
		payload := makePayload(blocked, "不应输出")
		if got := extractOptimizeResponseText([]byte(payload)); got != "" {
			t.Fatalf("extractOptimizeResponseText(%q) = %q, want empty", blocked, got)
		}
	}
}

func TestBuildTitlePromptAndSanitizeCandidatesQuality(t *testing.T) {
	zhPrompt := BuildTitlePrompt(true, 4)
	if !strings.Contains(zhPrompt, "28 个字符") || !strings.Contains(zhPrompt, "看全局重心") || strings.Contains(zhPrompt, "{{") {
		t.Fatalf("unexpected zh prompt: %s", zhPrompt)
	}
	enPrompt := BuildTitlePrompt(false, 4)
	if !strings.Contains(enPrompt, "16 words") || !strings.Contains(enPrompt, "Synthesize the full arc") || strings.Contains(enPrompt, "{{") {
		t.Fatalf("unexpected en prompt: %s", enPrompt)
	}

	// 空泛粗浅标题在有具体候选时应被降权过滤，仅有空泛候选时兜底保留
	sanitized := sanitizeTitleCandidates(
		[]string{
			"查看仓库 Issue",
			"优化项目",
			"增强 HUD 提示词优化自定义预设与 Alt+P 快捷键",
			"支持提示词优化默认回落与多场景快捷模板",
		},
		true,
		"查看仓库 Issue",
		nil,
	)
	if len(sanitized) != 2 || sanitized[0] != "增强 HUD 提示词优化自定义预设与 Alt+P 快捷键" {
		t.Fatalf("expected specific titles preferred over shallow ones, got %v", sanitized)
	}

	onlyShallow := sanitizeTitleCandidates([]string{"优化界面"}, true, "", nil)
	if len(onlyShallow) != 1 || onlyShallow[0] != "优化界面" {
		t.Fatalf("expected shallow fallback when no specific title exists, got %v", onlyShallow)
	}

	// compactConversationContext 超长时同时保留首部开场与尾部辅助证据
	head := "【初始核心诉求】重构主题广场与创作者榜"
	tail := "【辅助证据】feat(themes): 重构创作者榜"
	longRaw := head + "\n" + strings.Repeat("中间讨论内容。", 1500) + "\n" + tail
	compacted := compactConversationContext(longRaw, true)
	if !strings.Contains(compacted, head) || !strings.Contains(compacted, tail) {
		t.Fatalf("compactConversationContext dropped head or tail:\nhead? %v, tail? %v",
			strings.Contains(compacted, head), strings.Contains(compacted, tail))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
