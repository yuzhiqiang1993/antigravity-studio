package usage

import (
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestTranscriptUsageSourcesAndLegacyNumbers(t *testing.T) {
	repo := &UsageRepository{identities: store.NewOfficialIdentityRegistry("")}
	line := []byte(`{"metadata":{"created_at":"2026-03-13T23:00:00Z","usage":{"id":9007199254740993,"input_tokens":0,"output_tokens":"0"}},"usage":{"input_tokens":1},"toolCalls":[null,{"chatModel":{"usageMetadata":{"id":"tool","promptTokenCount":"15","candidatesTokenCount":1}}}]} appended`)
	entries := repo.parseTranscriptUsageLine(line, "session", "standalone", 1000, 1)
	if len(entries) != 2 || entries[0].ResponseID != "9007199254740993" || entries[0].Input != 0 || entries[0].UsageIncomplete ||
		entries[1].Input != 15 || entries[1].ResponseID != "tool" || entries[1].TimeEstimated || entries[1].EpochMillis != entries[0].EpochMillis {
		t.Fatalf("lost transcript field precedence or precision: %+v", entries)
	}
}

// 大段生成文本和工具输入无需解码。根事件与工具调用各记录一次独立用量。
func BenchmarkTranscriptUsage(b *testing.B) {
	repo := &UsageRepository{identities: store.NewOfficialIdentityRegistry("")}
	content := strings.Repeat("generated TEXT ", 4096)
	line := []byte(`{"content":"` + content + `","metadata":{"model":"gemini-3-pro","created_at":"2026-03-13T23:00:00Z","usage":{"response_id":"main","promptTokenCount":7821,"candidatesTokenCount":200}},"tool_calls":[{"arguments":"` + content + `","usage":{"response_id":"tool","input_tokens":"15","output_tokens":1}}]}`)
	b.SetBytes(int64(len(line)))
	b.ReportAllocs()
	for b.Loop() {
		if !containsTranscriptUsageKeyword(line) {
			b.Fatal("skipped usage")
		}
		entries := repo.parseTranscriptUsageLine(line, "session", "standalone", 1000, 1)
		if len(entries) != 2 || entries[0].Input != 7821 || entries[1].Input != 15 {
			b.Fatalf("entries=%+v", entries)
		}
	}
}
