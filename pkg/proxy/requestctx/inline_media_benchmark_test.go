package requestctx

import (
	"bytes"
	"strings"
	"testing"
)

// 413 恢复路径应略过二进制正文，不重新解码整段历史或误删最新媒体。
func BenchmarkStripHistoricalMedia(b *testing.B) {
	media := strings.Repeat("A", 256<<10)
	body := []byte(`{"request":{"contents":[{"role":"user","parts":[{"functionResponse":{"name":"read","response":{"document":{"type":"image","encoding":"base64","data":"` + media + `"}}}}]},{"role":"model","parts":[{"text":"ok"}]},{"role":"user","parts":[{"text":"next"},{"inlineData":{"data":"keep"}}]}]}}`)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for b.Loop() {
		raw, count := TryStripHistoricalInlineMedia(body)
		if count != 1 || bytes.Contains(raw, []byte("AAAAAAAA")) || !bytes.Contains(raw, []byte("keep")) {
			b.Fatalf("stripped %d", count)
		}
	}
}
