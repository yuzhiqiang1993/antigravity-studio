package sse

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

func TestToolGuardBufferLimits(t *testing.T) {
	if newToolCallScreener(nil) != nil {
		t.Fatal("nil whitelist should disable screening")
	}
	gate := newToolCallScreener(map[string]struct{}{})
	if gate == nil {
		t.Fatal("empty whitelist must reject every call")
	}
	observe := func(c codec.NeutralChunk) error { _, err := gate.ObserveChunk(c); return err }
	if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkText, Text: strings.Repeat("x", maxGuardTextBytes)}); err != nil || gate.emittedText.Len() != maxGuardTextBytes {
		t.Fatal("text limit should be inclusive")
	}
	for range 2 {
		if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkText, Text: "more"}); err != nil || gate.emittedText.Len() != 0 || !gate.textOverflow {
			t.Fatal("long ordinary text must stream without retaining correction history")
		}
	}
	if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ArgsText: strings.Repeat("x", maxGuardToolBytes)}); err != nil {
		t.Fatal(err)
	}
	if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolIndex: 1, ArgsText: "x"}); err == nil {
		t.Fatal("tool byte budget must cover all calls")
	}
	recorder := httptest.NewRecorder()
	c := conversionStream{w: recorder, completed: true, metrics: &SSEMetrics{}, screener: gate, encoder: codec.NewDownstreamEncoder(codec.DownstreamGemini, false, "model"), hooks: ConvertStreamHooks{DeferFinish: true}}
	if _, err := c.finish(); err == nil || !strings.Contains(recorder.Body.String(), "工具纠偏需要的文本超过") {
		t.Fatalf("oversized correction must produce an error frame: %v", err)
	}
}
