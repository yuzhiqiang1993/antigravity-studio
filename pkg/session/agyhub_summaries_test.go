package session

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestSessionSourceLifecycle(t *testing.T) {
	file := filepath.Join(t.TempDir(), "agyhub_summaries_proto.pb")
	writeSummary := func(title string, steps uint64) {
		t.Helper()
		if err := os.WriteFile(file, buildSummaryIndex("session-123", title, steps, "file:///tmp/project%20one"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeSummary("初始标题", 1)
	initial := DecodeAgyHubSummaries(file)["session-123"]
	if initial.Title != "初始标题" || initial.StepCount != 1 || initial.WorkspacePath != "/tmp/project one" {
		t.Fatalf("initial production read = %+v", initial)
	}

	writeSummary("修改后的标题", 2)
	modified := DecodeAgyHubSummaries(file)["session-123"]
	if modified.Title != "修改后的标题" || modified.StepCount != 2 {
		t.Fatalf("production reader did not observe source update: %+v", modified)
	}

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if sessions := DecodeAgyHubSummaries(file); len(sessions) != 0 {
		t.Fatalf("deleted source still returned %d sessions", len(sessions))
	}

	t.Run("CLI history accepts BOM-prefixed JSONL", func(t *testing.T) {
		historyFile := filepath.Join(t.TempDir(), "history.jsonl")
		content := "\ufeff{\"conversationId\":\"session-123\",\"display\":\"BOM title\",\"timestamp\":1}\n"
		if err := os.WriteFile(historyFile, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		conversation, ok := ReadCliHistory(historyFile)["session-123"]
		if !ok || conversation.Title != "BOM title" || conversation.StepCount != 1 {
			t.Fatalf("BOM CLI conversation = %+v, exists=%v", conversation, ok)
		}
	})

	t.Run("workflow agent_name in field 17.4.1 marks summary as subagent without field 23", func(t *testing.T) {
		protoFile := filepath.Join(t.TempDir(), "agyhub_summaries_proto.pb")
		buildAgentSummary := func(id, agentName string) []byte {
			summary := append(protoStringField(1, "只读审查仓库"), protoVarintField(2, 72)...)
			if agentName != "" {
				f4 := protoStringField(1, agentName)
				summary = append(summary, protoBytesField(17, protoBytesField(4, f4))...)
			}
			entry := append(protoStringField(1, id), protoBytesField(2, summary)...)
			return protoBytesField(1, entry)
		}
		payload := append(
			buildAgentSummary("workflow-child", "research"),
			append(buildAgentSummary("swarm-coord", "coordinator"), buildAgentSummary("main-chat", "")...)...,
		)
		if err := os.WriteFile(protoFile, payload, 0o600); err != nil {
			t.Fatal(err)
		}
		items := DecodeAgyHubSummaries(protoFile)
		if !items["workflow-child"].IsSubagent {
			t.Fatalf("workflow child with agent_name=research must be marked IsSubagent: %+v", items["workflow-child"])
		}
		if items["swarm-coord"].IsSubagent || items["main-chat"].IsSubagent {
			t.Fatalf("coordinator or main chat must remain primary: coord=%+v main=%+v", items["swarm-coord"], items["main-chat"])
		}
	})
}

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
			Account:    &model.AccountInfo{ID: "acc-title", CloudCodeProjectID: "proj-title-test", Tokens: model.OAuthTokens{AccessToken: "access-token"}},
			HTTPClient: client,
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
					Account:    &model.AccountInfo{ID: "acc-title", CloudCodeProjectID: "proj-title-test", Tokens: model.OAuthTokens{AccessToken: "test-token"}},
					HTTPClient: client,
				},
			})
		}},
		{"chat-completions", chatBody, func(client *http.Client) ([]string, error) {
			return GenerateTitles(context.Background(), SessionTitleGenerationRequest{
				TitleRequest: TitleRequest{Conversation: "排查代理超时", RequestedCount: 1},
				ModelID:      "test-model",
				IsZh:         true,
				AuxiliaryExecution: AuxiliaryExecution{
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
					Account:    &model.AccountInfo{ID: "acc-title", CloudCodeProjectID: "proj-title-test", Tokens: model.OAuthTokens{AccessToken: "test-token"}},
					HTTPClient: client,
				},
			})
		}},
		{"chat-completions", (1 << 20) + 1, "响应超过 1048576 字节上限", func(client *http.Client) ([]string, error) {
			return GenerateTitles(context.Background(), SessionTitleGenerationRequest{
				TitleRequest: TitleRequest{Conversation: "排查代理超时"},
				ModelID:      "test-model",
				IsZh:         true,
				AuxiliaryExecution: AuxiliaryExecution{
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func buildSummaryIndex(id, title string, steps uint64, workspace string) []byte {
	summary := append(protoStringField(1, title), protoVarintField(2, steps)...)
	summary = append(summary, protoBytesField(9, protoStringField(1, workspace))...)
	entry := append(protoStringField(1, id), protoBytesField(2, summary)...)
	return protoBytesField(1, entry)
}

func protoStringField(field int, value string) []byte {
	return protoBytesField(field, []byte(value))
}

func protoBytesField(field int, value []byte) []byte {
	encoded := protoVarint(uint64(field)<<3 | 2)
	encoded = append(encoded, protoVarint(uint64(len(value)))...)
	return append(encoded, value...)
}

func protoVarintField(field int, value uint64) []byte {
	return append(protoVarint(uint64(field)<<3), protoVarint(value)...)
}

func protoVarint(value uint64) []byte {
	var encoded []byte
	for value > 0x7f {
		encoded = append(encoded, byte(value&0x7f)|0x80)
		value >>= 7
	}
	return append(encoded, byte(value))
}
