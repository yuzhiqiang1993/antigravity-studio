package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

func transcriptFixture(t *testing.T, compact, full string) (string, string) {
	t.Helper()
	const id = "local-branch"
	dir := filepath.Join(t.TempDir(), "brain", id)
	logs := filepath.Join(dir, ".system_generated", "logs")
	if err := os.MkdirAll(logs, 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"transcript.jsonl": compact, "transcript_full.jsonl": full} {
		if data != "" {
			if err := os.WriteFile(filepath.Join(logs, name), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return id, dir
}

func TestTruncatedMessageIdentity(t *testing.T) {
	const compact = `{"step_index":2,"type":"MODEL","source":"MODEL","created_at":"2026-12-01T13:00:00Z","content":"short","truncated_fields":["content"]}`
	const old = `{"step_index":2,"type":"MODEL","source":"MODEL","created_at":"2026-12-01T12:00:00Z","content":"superseded"}` + "\n"
	const current = `{"step_index":2,"type":"MODEL","source":"MODEL","created_at":"2026-12-01T13:00:00Z","content":"current complete"}` + "\n"
	for _, tt := range []struct{ name, full, want string }{
		{"reused", old + current, "current complete"},
		{"reordered", current + old, "current complete"},
		{"missing", old, "short"},
		{"ambiguous", current + current, "short"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			id, dir := transcriptFixture(t, compact, tt.full)
			page, err := readMessages(t.Context(), id, dir, 0, "")
			if err != nil || len(page.items) != 1 || page.items[0].text != tt.want || page.skipped != (tt.want == "short") {
				t.Fatalf("restored %+v, err %v", page, err)
			}
			if hits, err := readMessages(t.Context(), id, dir, 0, "superseded"); err != nil || len(hits.items) != 0 {
				t.Fatal("旧正文进入搜索结果")
			}
		})
	}
}
