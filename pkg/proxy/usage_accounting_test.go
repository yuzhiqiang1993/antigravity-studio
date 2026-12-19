package proxy

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

func TestPromptOptimizeActivityUnknownUsage(t *testing.T) {
	state := string(requestctx.CompressionStatePromptOptimize)
	for _, body := range []string{`{}`, `{"usage":{"completion_tokens":0}}`} {
		for _, stream := range []bool{false, true} {
			metrics := sse.ObserveNonStreamUsage([]byte(body), nil)
			if stream {
				var err error
				metrics, err = sse.StreamSSEThrough(httptest.NewRecorder(), strings.NewReader("data: "+body+"\n\ndata: [DONE]\n\n"), nil)
				if err != nil {
					t.Fatal(err)
				}
			}
			row := &model.ActivityLog{CompressionState: &state}
			applyActivityMetrics(row, metrics)
			if row.InputTokens != nil || row.TotalTokens != nil || row.CacheReadTokens != nil || row.ReasoningTokens != nil {
				t.Fatalf("unknown usage filled: %+v", row)
			}
			if body == "{}" && row.OutputTokens != nil {
				t.Fatalf("unknown output filled: %+v", row)
			}
			if body != "{}" && (row.OutputTokens == nil || *row.OutputTokens != 0) {
				t.Fatal("explicit zero must be preserved")
			}
		}
	}
}

func TestGeminiPolicyRefusalNotTransportEOF(t *testing.T) {
	payload := `{"responseId":"blocked-upstream","promptFeedback":{"blockReason":"SAFETY"}}`
	chunks, err := codec.DecodeGeminiChunk([]byte(payload))
	if err != nil || len(chunks) != 1 || chunks[0].Kind != codec.NeutralChunkError || chunks[0].ErrStatus != 422 {
		t.Fatalf("neutral refusal contract: chunks=%+v err=%v", chunks, err)
	}
	for _, body := range []string{payload, `{"response":` + payload + `}`} {
		wire := "data: " + body + "\n\n"
		reader := &responseTransportReader{Reader: strings.NewReader(wire)}
		w := httptest.NewRecorder()
		m, err := sse.StreamSSEThrough(w, reader, nil)
		if err != nil || reader.readErr != nil || !m.ResponseError || m.UsageComplete || m.ResponseID != "blocked-upstream" || w.Body.String() != wire {
			t.Fatalf("refusal misclassified or wire changed: metrics=%+v err=%v", m, err)
		}
	}
}

func TestNonstreamResponseStatusActivityMetadata(t *testing.T) {
	for _, status := range []string{"completed", "in_progress", "queued", "cancelled", "incomplete", "failed", "", "unknown"} {
		for _, wrapped := range []bool{false, true} {
			body := fmt.Sprintf(`{"object":"response","id":"resp-upstream","status":%q,"usage":{"input_tokens":100,"output_tokens":40}}`, status)
			if wrapped {
				body = `{"response":` + body + `}`
			}
			m := sse.ObserveNonStreamUsage([]byte(body), nil)
			meta := (&Server{}).activityUsageMetadata("model", nil, m, true, false, requestctx.RequestPurposeInfo{})
			if m.UsageComplete != (status == "completed") || meta.UsageComplete != (status == "completed") || m.InputTokens != 100 || m.OutputTokens != 40 || m.ResponseID != "resp-upstream" {
				t.Fatalf("status=%q wrapped=%v: metrics=%+v metadata=%v", status, wrapped, m, meta)
			}
		}
	}
}

type usageErrorReader struct{}

func (usageErrorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// Compare with the unobserved converter, not the exclusive accounting view.
// This checks that logging leaves wire behavior alone without blessing legacy mappings.
func wireUsageSnapshots(t *testing.T, body string, stream bool) []jsonwire.Object {
	t.Helper()
	payloads := []string{body}
	if stream {
		payloads = nil
		reader := bufio.NewReader(strings.NewReader(body))
		for {
			payload, _, done, err := sse.ReadSSEEvent(reader)
			if errors.Is(err, io.EOF) || done {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if payload != "" {
				payloads = append(payloads, payload)
			}
		}
	}
	var snapshots []jsonwire.Object
	for _, payload := range payloads {
		var root jsonwire.Object
		if err := json.Unmarshal([]byte(payload), &root); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"response", "message"} {
			if nested, ok := root.LookupObject(key); ok {
				root = nested
			}
		}
		if usage, ok := root.LookupObject("usage", "usageMetadata"); ok {
			snapshots = append(snapshots, usage)
		}
	}
	return snapshots
}
