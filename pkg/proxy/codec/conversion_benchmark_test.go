package codec

import (
	"bytes"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func BenchmarkGeminiToChatRequest(b *testing.B) {
	pair := `{"role":"user","parts":[{"text":"Review this function and suggest a smaller implementation."}]},{"role":"model","parts":[{"text":"Keep validation and persistence separate."}]},`
	raw := []byte(`{"systemInstruction":{"parts":[{"text":"You are a code reviewer."}]},"contents":[` + strings.Repeat(pair, 24) +
		`{"role":"user","parts":[{"text":"Which checks must stay?"}]}],"generationConfig":{"temperature":0.3,"maxOutputTokens":1024}}`)
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	for b.Loop() {
		req, err := ParseInboundRequestWithDiagnostics(raw, true, nil, DownstreamGemini)
		if err != nil || len(req.Messages) != 49 {
			b.Fatalf("history parse: %v", err)
		}
		req.TargetModelID = "chat-test"
		body, err := BuildOpenAIChatRequestBody(req, nil, nil)
		if err != nil || !bytes.Contains(body, []byte("Which checks must stay?")) {
			b.Fatalf("request conversion: %v", err)
		}
	}
}

func BenchmarkChatToGeminiResponse(b *testing.B) {
	text := strings.Repeat("Structured output with Unicode 文本. ", 64)
	body := []byte(`{"id":"c1","model":"chat-test","choices":[{"index":0,"message":{"role":"assistant","content":"` + text + `","tool_calls":[{"id":"call_abc","type":"function","function":{"name":"read","arguments":"{\"path\":\"main.go\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":2048,"completion_tokens":480,"total_tokens":2528}}`)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for b.Loop() {
		result, err := ConvertNonStreamRaw(body, model.ProtocolOpenAIChatCompletions, DownstreamGemini, true, "chat-test")
		if err != nil || result.Usage == nil || !bytes.Contains(result.Payload, []byte("functionCall")) || !bytes.Contains(result.Payload, []byte("main.go")) {
			b.Fatalf("response conversion: %v", err)
		}
	}
}

// 带事件名的两个协议会在结束时补充用量，并关闭或重放已发布的内容项。
func BenchmarkNamedStreamEvents(b *testing.B) {
	for _, protocol := range []DownstreamProtocol{DownstreamAnthropic, DownstreamOpenAIResponses} {
		b.Run(string(protocol), func(b *testing.B) {
			delta := NeutralChunk{Kind: NeutralChunkText, Text: "one reply segment "}
			end := NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: new("stop"), Usage: &NeutralUsage{InputTokens: new(int64(2048)), OutputTokens: new(int64(384))}}
			b.ReportAllocs()
			for b.Loop() {
				enc := NewDownstreamEncoder(protocol, false, "chat-test")
				for range 96 {
					if frames := enc.Encode(delta); len(frames) == 0 || !strings.Contains(frames[len(frames)-1], delta.Text) {
						b.Fatal("missing delta")
					}
				}
				enc.Encode(end)
				if frames := enc.Finish(); len(frames) == 0 || enc.Usage() == nil {
					b.Fatal("missing completion")
				}
			}
		})
	}
}
