package sessions

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readMessages(ctx context.Context, id, dir string, offset int64, query string) (messagePage, error) {
	return messageIndex{}.read(ctx, id, dir, offset, query)
}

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

func TestMessageBranchesBeforeSearchAndPagination(t *testing.T) {
	write := func(b *strings.Builder, i int, prefix string) {
		kind := "PLANNER_RESPONSE"
		if i%2 == 0 {
			kind = "USER_INPUT"
		}
		fmt.Fprintf(b, `{"step_index":%d,"type":"%s","content":"%s-%d"}`+"\n", i, kind, prefix, i)
	}
	for _, n := range []int{0, 4, 6, 40} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			var b strings.Builder
			for i := range n {
				write(&b, i, "old")
			}
			for _, i := range []int{0, 2, 1, 3} {
				write(&b, i, "current")
			}
			id, dir := transcriptFixture(t, "", b.String())
			page, err := readMessages(t.Context(), id, dir, 0, "")
			if err != nil || len(page.items) != 4 || page.next != 0 || page.items[0].text != "current-0" {
				t.Fatalf("page %+v: %v", page, err)
			}
			if hits, err := readMessages(t.Context(), id, dir, 0, "old"); err != nil || len(hits.items) > 0 {
				t.Fatal("旧分支参与搜索")
			}
		})
	}
	var b strings.Builder
	for i := range 42 {
		write(&b, i, "kept")
	}
	for i := 36; i < 38; i++ {
		write(&b, i, "replaced")
	}
	write(&b, 37, "another-part")
	id, dir := transcriptFixture(t, b.String(), "")
	p, err := readMessages(t.Context(), id, dir, 0, "")
	if err != nil || len(p.items) != messagesPerPage || p.next == 0 {
		t.Fatalf("first page %+v: %v", p, err)
	}
	p, err = p.index.read(t.Context(), id, dir, p.next, "")
	if err != nil || len(p.items) != 7 || p.items[4].text != "replaced-36" || p.items[6].text != "another-part-37" {
		t.Fatalf("second page %+v: %v", p, err)
	}
}

func TestMessageBranchesUseCurrentSteps(t *testing.T) {
	id, dir := transcriptFixture(t, "", `{"type":"USER_INPUT","step_index":0,"content":"start"}
{"type":"PLANNER_RESPONSE","step_index":1,"content":"current","created_at":"2026-12-01T13:00:00Z"}
{"type":"PLANNER_RESPONSE","step_index":1,"content":"old","created_at":"2026-12-01T12:00:00Z"}
{"type":"USER_INPUT","step_index":2,"content":"undone"}`)
	dbDir := filepath.Join(dir, "..", "..", "conversations")
	if err := os.MkdirAll(dbDir, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dbDir, id+".db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stamp := time.Date(2026, 12, 1, 13, 0, 0, 0, time.UTC).Unix()
	ts := binary.AppendUvarint([]byte{8}, uint64(stamp))
	if _, err := db.Exec(`CREATE TABLE steps(idx INTEGER PRIMARY KEY, step_type INTEGER, metadata BLOB);
		INSERT INTO steps VALUES(0,14,NULL),(1,15,?)`, append([]byte{10, byte(len(ts))}, ts...)); err != nil {
		t.Fatal(err)
	}
	p, err := readMessages(t.Context(), id, dir, 0, "")
	if err != nil || len(p.items) != 2 || p.items[1].text != "current" {
		t.Fatalf("steps %+v: %v", p, err)
	}
}

func TestMessageIndexRefresh(t *testing.T) {
	const compact = `{"step_index":0,"type":"USER_INPUT","content":"short","truncated_fields":["content"]}`
	const full = `{"step_index":0,"type":"USER_INPUT","content":"complete"}`
	id, dir := transcriptFixture(t, compact, full)
	first, err := readMessages(t.Context(), id, dir, 0, "")
	if err != nil || len(first.items) != 1 || first.items[0].text != "complete" {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		p, err := first.index.read(t.Context(), id, dir, 0, "")
		if err != nil || len(p.items) != 1 || p.items[0].text != want {
			t.Fatalf("read %v %v", p.items, err)
		}
	}
	check("complete")
	logs := filepath.Join(dir, ".system_generated", "logs")
	if err := os.WriteFile(filepath.Join(logs, "transcript_full.jsonl"), []byte(strings.ReplaceAll(full, "complete", "updated text")), 0600); err != nil {
		t.Fatal(err)
	}
	check("updated text")
	if err := os.WriteFile(filepath.Join(logs, "transcript.jsonl"), []byte(compact+"\n"+`{"step_index":0,"type":"USER_INPUT","created_at":"2026-11-11T10:11:12Z","content":"new turn"}`), 0600); err != nil {
		t.Fatal(err)
	}
	check("new turn")
}
