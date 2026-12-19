package sessionrpc

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

type sessionRPCTestTransport func(*http.Request) (*http.Response, error)

func (f sessionRPCTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestScopedSessionIndexes(t *testing.T) {
	reader := session.NewReader()
	base := t.TempDir()
	app, ide, cli := filepath.Join(base, "app"), filepath.Join(base, "ide"), filepath.Join(base, "cli")
	for _, root := range []string{app, ide, cli} {
		if err := os.MkdirAll(filepath.Join(root, "annotations"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	id := "session-1234"
	codec := &statedb.ProtobufCodec{}
	workspace := append(codec.EncodeStringField(1, "file:///old"), codec.EncodeStringField(33, "unknown-workspace")...)
	summary := append(codec.EncodeStringField(1, "old"), codec.EncodeLengthDelimited(9, workspace)...)
	summary = append(summary, codec.EncodeStringField(35, "unknown-summary")...)
	entry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, summary)...)
	appPB := filepath.Join(app, "agyhub_summaries_proto.pb")
	appRaw := append(codec.EncodeLengthDelimited(1, entry), codec.EncodeStringField(38, "unknown-top")...)
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	write(appPB, appRaw)
	// Exercise the same match and malformed-entry checks used by the scoped writer, without committing a rename.
	matchesAppSummary := func() (bool, error) {
		raw, err := scopedReadFile(appPB)
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		_, matched, err := scopedRewritePB(raw, id, "title", "", false)
		return matched, err
	}
	appScope := ScopedSessionIndex{Source: model.SessionSourceStandaloneApp, RootDir: app}
	if matched, err := matchesAppSummary(); !matched || err != nil {
		t.Fatalf("exact App summary = %v, %v", matched, err)
	}
	for _, weak := range [][]byte{
		codec.EncodeLengthDelimited(2, entry),
		codec.EncodeLengthDelimited(1, append(codec.EncodeStringField(1, " "+id+" "), codec.EncodeLengthDelimited(2, summary)...)),
	} {
		write(appPB, weak)
		if matched, err := matchesAppSummary(); matched || err != nil {
			t.Fatalf("weak App summary matched = %v, %v", matched, err)
		}
	}
	write(appPB, codec.EncodeLengthDelimited(1, append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, []byte{0x0a})...)))
	if matched, err := matchesAppSummary(); matched || err == nil {
		t.Fatalf("malformed App summary = %v, %v", matched, err)
	}
	if err := os.Remove(appPB); err != nil {
		t.Fatal(err)
	}
	if matched, err := matchesAppSummary(); matched || err != nil {
		t.Fatalf("missing App summary = %v, %v", matched, err)
	}
	write(appPB, appRaw)
	for _, root := range []string{app, ide} {
		write(filepath.Join(root, "annotations", id+".pbtxt"), []byte("title: \"old\"\nunknown: 1\n"))
	}
	history := filepath.Join(cli, "history.jsonl")
	original := "\ufeff{\"display\":\"no ID\"}\n{\"conversationId\":\"session-1234\",\"display\":\"first prompt\"}\n{\"conversationId\":\"session-1234\",\"display\":\"second prompt\"}\n{\"conversationId\":\"session-5678\",\"display\":\"other\"}\n"
	write(history, []byte(original))
	dbPath := filepath.Join(base, "ide # 中文.vscdb")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)"); err != nil {
		t.Fatal(err)
	}
	row := append(codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(summary)), codec.EncodeStringField(36, "unknown-row")...)
	ideEntry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, row)...)
	ideRaw := base64.StdEncoding.EncodeToString(codec.EncodeLengthDelimited(1, ideEntry))
	if _, err := db.Exec("INSERT INTO ItemTable VALUES (?, ?)", "custom.trajectorySummaries", ideRaw); err != nil {
		t.Fatal(err)
	}
	ideScope := ScopedSessionIndex{Source: model.SessionSourceIDE, RootDir: ide, IDEStateDB: dbPath}
	cliScope := ScopedSessionIndex{Source: model.SessionSourceCLI, RootDir: cli}
	if changed, err := RenameScopedSessionIndex(reader, cliScope, id, "title"); changed || err != nil || string(read(history)) != original {
		t.Fatalf("CLI rename: %v %v", changed, err)
	}
	for _, scope := range []ScopedSessionIndex{appScope, ideScope} {
		if changed, err := RenameScopedSessionIndex(reader, scope, id, "new $1"); !changed || err != nil {
			t.Fatalf("rename %s: %v %v", scope.Source, changed, err)
		}
		if changed, err := MoveScopedSessionIndexWorkspace(reader, scope, id, filepath.Join(base, "new")); !changed || err != nil {
			t.Fatalf("workspace %s: %v %v", scope.Source, changed, err)
		}
		if !strings.Contains(string(read(filepath.Join(scope.RootDir, "annotations", id+".pbtxt"))), "new $1") {
			t.Fatal("annotation title missing")
		}
	}
	if !bytes.Contains(read(appPB), []byte("unknown-summary")) || !bytes.Contains(read(appPB), []byte("unknown-top")) || !bytes.Contains(read(appPB), []byte("unknown-workspace")) {
		t.Fatal("unknown App fields lost")
	}
	var ideBefore string
	if err := db.QueryRow("SELECT value FROM ItemTable").Scan(&ideBefore); err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(ideBefore)
	if err != nil || !bytes.Contains(decoded, []byte("unknown-row")) {
		t.Fatal("unknown IDE row lost", err)
	}
	if changed, err := MoveScopedSessionIndexWorkspace(reader, cliScope, id, "/new"); !changed || err != nil {
		t.Fatalf("CLI workspace: %v %v", changed, err)
	}
	cliBefore := string(read(history))
	for _, marker := range []string{"no ID", "first prompt", "second prompt", "other"} {
		if !strings.Contains(cliBefore, marker) {
			t.Fatalf("history lost %s", marker)
		}
	}
	if changed, err := DeleteScopedSessionIndex(reader, appScope, id); !changed || err != nil {
		t.Fatalf("App delete: %v %v", changed, err)
	}
	if string(read(history)) != cliBefore {
		t.Fatal("App delete changed CLI")
	}
	var ideAfter string
	if err := db.QueryRow("SELECT value FROM ItemTable").Scan(&ideAfter); err != nil || ideBefore != ideAfter {
		t.Fatal("App delete changed IDE", err)
	}
	if _, err := os.Stat(filepath.Join(ide, "annotations", id+".pbtxt")); err != nil {
		t.Fatal("App delete removed IDE annotation", err)
	}
	if changed, err := DeleteScopedSessionIndex(reader, ideScope, id); !changed || err != nil {
		t.Fatalf("IDE delete: %v %v", changed, err)
	}
	if changed, err := DeleteScopedSessionIndex(reader, cliScope, id); !changed || err != nil {
		t.Fatalf("CLI delete: %v %v", changed, err)
	}
	if text := string(read(history)); strings.Contains(text, "first prompt") || !strings.Contains(text, "no ID") || !strings.Contains(text, "other") {
		t.Fatalf("CLI delete: %s", text)
	}
}

func TestScopedSessionRenameCreatesAnnotation(t *testing.T) {
	reader := session.NewReader()
	root := t.TempDir()
	scope := ScopedSessionIndex{Source: model.SessionSourceStandaloneApp, RootDir: root}
	id := "session-1234"
	if changed, err := RenameScopedSessionIndex(reader, scope, id, "new $1\nquoted\""); !changed || err != nil {
		t.Fatalf("create annotation: %v, %v", changed, err)
	}
	path := filepath.Join(root, "annotations", id+".pbtxt")
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "title: \"new $1\\nquoted\\\"\"\n" {
		t.Fatalf("annotation = %q, %v", raw, err)
	}
	if changed, err := RenameScopedSessionIndex(reader, scope, id, "new $1\nquoted\""); changed || err != nil {
		t.Fatalf("unchanged annotation: %v, %v", changed, err)
	}
}

func TestScopedCLILargeHistory(t *testing.T) {
	reader := session.NewReader()
	root := t.TempDir()
	path := filepath.Join(root, "history.jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := bufio.NewWriter(f)
	if _, err := writer.WriteString("\ufeff{\"conversationId\":\"session-1234\",\"display\":\"first\"}\r\n"); err != nil {
		t.Fatal(err)
	}
	line := `{"conversationId":"another","display":"` + strings.Repeat("x", 8192) + `"}` + "\n"
	for i := 0; i < 4096; i++ {
		if _, err := writer.WriteString(line); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := writer.WriteString(`{"display":"last"}`); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() <= scopedSessionMaxFile {
		t.Fatalf("history is not large enough: %v, %v", info, err)
	}
	scope := ScopedSessionIndex{Source: model.SessionSourceCLI, RootDir: root}
	if changed, err := MoveScopedSessionIndexWorkspace(reader, scope, "session-1234", "/new space"); !changed || err != nil {
		t.Fatalf("large history workspace: %v, %v", changed, err)
	}
	f, err = os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := bufio.NewReader(f).ReadString('\n')
	f.Close()
	if err != nil || !strings.HasPrefix(first, "\ufeff") || !strings.HasSuffix(first, "\r\n") || !strings.Contains(first, `"workspace":"/new space"`) {
		t.Fatalf("first entry = %q, %v", first, err)
	}
	if changed, err := DeleteScopedSessionIndex(reader, scope, "session-1234"); !changed || err != nil {
		t.Fatalf("large history delete: %v, %v", changed, err)
	}
	f, err = os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err = bufio.NewReader(f).ReadString('\n')
	if err != nil || first != line {
		t.Fatalf("remaining first line = %q, %v", first, err)
	}
	if _, err := f.Seek(-int64(len(`{"display":"last"}`)), io.SeekEnd); err != nil {
		t.Fatal(err)
	}
	last, err := io.ReadAll(f)
	f.Close()
	if err != nil || string(last) != `{"display":"last"}` {
		t.Fatalf("last entry = %q, %v", last, err)
	}
}

func TestScopedCLIHistorySessionIDFallback(t *testing.T) {
	reader := session.NewReader()
	root := t.TempDir()
	path := filepath.Join(root, "history.jsonl")
	original := "\ufeff{\"sessionId\":\"session-1234\",\"display\":\"fallback\"}\r\n" +
		`{"conversationId":"","sessionId":"session-1234","display":"empty primary"}` + "\n" +
		`{"conversationId":null,"sessionId":"session-1234","display":"null primary"}` + "\n" +
		`{"conversationId":"another-session","sessionId":"session-1234","display":"primary wins"}` + "\n" +
		`{"conversationId":"session-1234","sessionId":"another-session","display":"primary target"}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	scope := ScopedSessionIndex{Source: model.SessionSourceCLI, RootDir: root}
	if changed, err := MoveScopedSessionIndexWorkspace(reader, scope, "session-1234", "/new"); !changed || err != nil {
		t.Fatalf("move fallback entries: %v, %v", changed, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) != 5 || !strings.HasPrefix(lines[0], "\ufeff") || !strings.HasSuffix(lines[0], "\r") {
		t.Fatalf("history framing changed: %q", raw)
	}
	for _, i := range []int{0, 1, 2, 4} {
		if !strings.Contains(lines[i], `"workspace":"/new"`) {
			t.Fatalf("matching entry not migrated: %s", lines[i])
		}
	}
	if lines[3] != `{"conversationId":"another-session","sessionId":"session-1234","display":"primary wins"}` {
		t.Fatalf("fallback overrode conversationId: %s", lines[3])
	}
	if changed, err := DeleteScopedSessionIndex(reader, scope, "session-1234"); !changed || err != nil {
		t.Fatalf("delete fallback entries: %v, %v", changed, err)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != lines[3]+"\n" {
		t.Fatalf("unexpected remaining history: %q, %v", raw, err)
	}
}

func TestScopedDeleteNotificationTargetsHostAndReportsFailures(t *testing.T) {
	rpc := host.NewConnectRPCHandler()
	var mu sync.Mutex
	var calls []string
	rpc.SetTestTransportHooks(
		func(context.Context) ([]host.ProcessSnapshot, error) {
			return []host.ProcessSnapshot{
				{PID: 11, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=fixture`},
				{PID: 12, CommandLine: `/opt/ide1/extensions/antigravity/bin/language_server --csrf_token=fixture`},
				{PID: 13, CommandLine: `/opt/ide2/extensions/antigravity/bin/language_server --csrf_token=fixture`},
			}, nil
		},
		func(_ context.Context, pid int) ([]int, error) { return []int{10000 + pid}, nil },
		&http.Client{Transport: sessionRPCTestTransport(func(r *http.Request) (*http.Response, error) {
			status := http.StatusOK
			if strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") || strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
				mu.Lock()
				calls = append(calls, r.URL.Port()+":"+filepath.Base(r.URL.Path))
				mu.Unlock()
				if r.URL.Port() == "10013" && strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") {
					status = http.StatusInternalServerError
				}
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})},
	)
	h := NewClient(rpc)
	count, err := h.BroadcastDeleteCascadeForHost(context.Background(), "session-1234", model.HostTypeIDE)
	if count != 1 || err == nil || !strings.Contains(err.Error(), "annotation fallback sent") {
		t.Fatalf("partial delete notification = %d, %v", count, err)
	}
	joined := strings.Join(calls, ",")
	for _, expected := range []string{"10012:DeleteCascadeTrajectory", "10013:DeleteCascadeTrajectory", "10013:UpdateConversationAnnotations"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("missing %s in %s", expected, joined)
		}
	}
	if strings.Contains(joined, "10011:") {
		t.Fatalf("notification crossed hosts: %s", joined)
	}
	if count, err := h.BroadcastDeleteCascadeForHost(context.Background(), "session-1234", model.HostTypeVSCode); count != 0 || err != nil {
		t.Fatalf("unrelated host = %d, %v", count, err)
	}
	if _, err := h.BroadcastDeleteCascadeForHost(context.Background(), "session-1234", ""); err == nil {
		t.Fatal("accepted broadcast to an unspecified host")
	}

	calls = nil
	if count, err := h.BroadcastConversationAnnotationsForHost(context.Background(), "session-1234", "new title", model.HostTypeIDE); count != 2 || err != nil {
		t.Fatalf("scoped title notification = %d, %v", count, err)
	}
	joined = strings.Join(calls, ",")
	if !strings.Contains(joined, "10012:UpdateConversationAnnotations") || !strings.Contains(joined, "10013:UpdateConversationAnnotations") || strings.Contains(joined, "10011:") {
		t.Fatalf("title notification crossed hosts or missed IDE endpoints: %s", joined)
	}
	if _, err := h.BroadcastConversationAnnotationsForHost(context.Background(), "session-1234", "new title", ""); err == nil {
		t.Fatal("accepted title broadcast to an unspecified host")
	}

	calls = nil
	if count, err := h.BroadcastConversationAnnotationsForHost(context.Background(), "session-1234", "app title", model.HostTypeApp); count != 1 || err != nil {
		t.Fatalf("App title notification = %d, %v", count, err)
	}
	if count, err := h.BroadcastDeleteCascadeForHost(context.Background(), "session-1234", model.HostTypeApp); count != 1 || err != nil {
		t.Fatalf("App delete notification = %d, %v", count, err)
	}
	joined = strings.Join(calls, ",")
	if !strings.Contains(joined, "10011:UpdateConversationAnnotations") || !strings.Contains(joined, "10011:DeleteCascadeTrajectory") || strings.Contains(joined, "10012:") || strings.Contains(joined, "10013:") {
		t.Fatalf("App notifications crossed hosts: %s", joined)
	}
}

func TestScopedSessionIndexInvalidAndMalformed(t *testing.T) {
	reader := session.NewReader()
	root := t.TempDir()
	scope := ScopedSessionIndex{Source: model.SessionSourceCLI, RootDir: root}
	path := filepath.Join(root, "history.jsonl")
	original := "{\"conversationId\":\"session-1234\"}\n{broken}\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if changed, err := DeleteScopedSessionIndex(reader, scope, "session-1234"); changed || err == nil {
		t.Fatalf("malformed history: %v %v", changed, err)
	}
	if data, _ := os.ReadFile(path); string(data) != original {
		t.Fatal("malformed history changed")
	}
	for _, invalidFallback := range []string{
		"{\"sessionId\":\"session-1234\"}\n{\"conversationId\":\"\",\"sessionId\":42}\n",
		"{\"conversationId\":\"session-1234\",\"sessionId\":42}\n",
	} {
		if err := os.WriteFile(path, []byte(invalidFallback), 0600); err != nil {
			t.Fatal(err)
		}
		if changed, err := DeleteScopedSessionIndex(reader, scope, "session-1234"); changed || err == nil || !strings.Contains(err.Error(), "sessionId") {
			t.Fatalf("invalid fallback ID accepted: %v, %v", changed, err)
		}
		if data, _ := os.ReadFile(path); string(data) != invalidFallback {
			t.Fatal("invalid fallback history changed")
		}
	}
	if _, err := DeleteScopedSessionIndex(reader, scope, "../escape"); err == nil {
		t.Fatal("accepted invalid ID")
	}
	if _, err := DeleteScopedSessionIndex(reader, ScopedSessionIndex{Source: model.SessionSourceIDE, RootDir: root}, "session-1234"); err == nil {
		t.Fatal("accepted missing IDE DB path")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "outside"), path); err != nil {
		t.Fatal(err)
	}
	if _, err := DeleteScopedSessionIndex(reader, scope, "session-1234"); err == nil {
		t.Fatal("accepted symlink")
	}
}

// 模拟批量删除时共享根没有其他宿主归属证据的场景。
func BenchmarkAppSummaryMembership(b *testing.B) {
	root := b.TempDir()
	var codec statedb.ProtobufCodec
	var file []byte
	wanted := make(map[string]struct{})
	for i := 0; i < 256; i++ {
		id := fmt.Sprintf("session-%04d", i)
		summary := codec.EncodeStringField(1, strings.Repeat("x", 96))
		entry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, summary)...)
		file = append(file, codec.EncodeLengthDelimited(1, entry)...)
		if i%16 == 0 {
			wanted[id] = struct{}{}
		}
	}
	if err := os.WriteFile(filepath.Join(root, session.AppSummaryName), file, 0600); err != nil {
		b.Fatal(err)
	}
	reader := session.NewReader()
	b.ReportAllocs()
	for b.Loop() {
		if got := AppSummaryIDs(reader, root, wanted); len(got) != len(wanted) {
			b.Fatal(len(got))
		}
	}
}
