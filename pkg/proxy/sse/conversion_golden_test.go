package sse

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func readConversionGolden(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/golden/" + name + ".golden")
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "<TIMESTAMP>", "1")
}

// Preserve SSE event names, frame order, and every payload field; JSON object key order is not part of the protocol.
func goldenFrames(t *testing.T, wire string) []string {
	t.Helper()
	var frames []string
	for line := range strings.SplitSeq(strings.TrimSpace(wire), "\n") {
		if payload, ok := strings.CutPrefix(line, "data: "); ok {
			raw, err := jsonwire.Canonical([]byte(payload))
			if err != nil {
				t.Fatal(err)
			}
			line = "data: " + raw
		}
		frames = append(frames, line)
	}
	return frames
}

func TestChatToMessagesStreamGolden(t *testing.T) {
	for _, kind := range []string{"stream", "tool_stream"} {
		t.Run(kind, func(t *testing.T) {
			w := httptest.NewRecorder()
			input := readConversionGolden(t, "openai_chat_"+kind)
			_, err := ConvertStream(w, strings.NewReader(input), model.ProtocolOpenAIChatCompletions, codec.DownstreamAnthropic, false, "test-model", nil)
			if err != nil {
				t.Fatal(err)
			}
			wire := regexp.MustCompile(`"msg_[0-9]+"`).ReplaceAllString(w.Body.String(), `"msg_<ID>"`)
			got, want := goldenFrames(t, wire), goldenFrames(t, readConversionGolden(t, "claude_messages_"+kind))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("frames:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

func TestGeminiToChatNonstreamGolden(t *testing.T) {
	raw, _, err := ConvertNonStream([]byte(readConversionGolden(t, "gemini_non_stream")), model.ProtocolGeminiGenerateContent, codec.DownstreamOpenAIChat, false, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	var got, want jsonwire.Object
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(readConversionGolden(t, "openai_chat_non_stream")), &want); err != nil {
		t.Fatal(err)
	}
	id := got.Text("id")
	created, _ := got.Float("created")
	if !strings.HasPrefix(id, "chatcmpl-") || created <= 0 {
		t.Fatalf("invalid generated response identity: %v", got)
	}
	got["id"], got["created"] = want["id"], want["created"]
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if jsonwire.CompactValue(gotJSON) != jsonwire.CompactValue(wantJSON) {
		t.Fatalf("got %s, want %s", gotJSON, wantJSON)
	}
}

func TestConvertStreamPayloadHooksOnDecodeError(t *testing.T) {
	const valid = `{"choices":[{"delta":{"content":"ok"}}]}`
	const invalid = `{invalid}`
	const input = "data: " + valid + "\n\ndata: " + invalid + "\n\n"
	for _, tc := range []struct {
		name          string
		raw, verified bool
		want          []string
	}{
		{"both", true, true, []string{"verified:" + valid, "raw:" + invalid}},
		{"raw only", true, false, []string{"raw:" + valid, "raw:" + invalid}},
		{"verified only", false, true, []string{"verified:" + valid}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			var hooks ConvertStreamHooks
			if tc.raw {
				hooks.OnPayloadBytes = func(p []byte) { got = append(got, "raw:"+string(p)) }
			}
			if tc.verified {
				hooks.OnVerifiedPayload = func(p []byte) { got = append(got, "verified:"+string(p)) }
			}
			metrics, err := ConvertStreamWithHooks(httptest.NewRecorder(), strings.NewReader(input),
				model.ProtocolOpenAIChatCompletions, codec.DownstreamGemini, false, "test-model", time.Time{}, hooks)
			if codec.ConversionFailureSource(err) != model.ErrorSourceUpstreamProtocol || !metrics.ResponseError {
				t.Fatalf("expected upstream protocol failure, got metrics=%+v err=%v", metrics, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("payload callbacks = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestConvertStreamTerminatesWithoutTrailingBlankLine(t *testing.T) {
	w := httptest.NewRecorder()
	input := `data: {"type":"response.completed","response":{"status":"completed"}}` + "\n"
	_, err := ConvertStream(w, strings.NewReader(input), model.ProtocolOpenAIResponses, codec.DownstreamGemini, false, "test-model", nil)
	if err != nil || !strings.Contains(w.Body.String(), "[DONE]") {
		t.Fatalf("trailing event did not finish: %v, body=%s", err, w.Body.String())
	}
}
