package session

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func createSummaryDBFixture(t testing.TB, rootDir string, schema string, inserts ...string) string {
	t.Helper()
	if err := os.MkdirAll(rootDir, 0755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(rootDir, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range inserts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	return dbPath
}

func TestSummaryDBReadWriteAndProjectResolution(t *testing.T) {
	rootDir := t.TempDir()
	wsDir := filepath.Join(rootDir, "workspace-a")
	if err := os.MkdirAll(wsDir, 0755); err != nil {
		t.Fatal(err)
	}
	norm := func(raw string) (string, error) {
		p := SanitizeWorkspacePath(raw)
		if p == "" {
			return "", os.ErrInvalid
		}
		return p, nil
	}
	toURI := func(dir string) string {
		return "file://" + dir
	}

	dbPath := createSummaryDBFixture(t, rootDir, `
		CREATE TABLE conversation_summaries (
			conversation_id TEXT PRIMARY KEY,
			title TEXT,
			preview TEXT,
			step_count INTEGER,
			last_modified_time TEXT,
			workspace_uris TEXT,
			source TEXT,
			project_id TEXT,
			raw_summary BLOB
		)
	`,
		`INSERT INTO conversation_summaries VALUES ('11111111-1111-1111-1111-111111111111', 'Initial', 'Preview 1', 3, '2026-11-24T10:00:00Z', '["file://`+wsDir+`"]', 'ide', 'proj-1', X'0102')`,
		`INSERT INTO conversation_summaries VALUES ('22222222-2222-2222-2222-222222222222', '', 'Fallback preview', 1, '2026-11-24T09:00:00Z', '["file://`+wsDir+`","file:///other"]', 'ide', 'proj-multi', X'')`,
	)

	rows, err := LoadSummaryRows(dbPath)
	if err != nil || len(rows) != 2 || rows["11111111-1111-1111-1111-111111111111"].Title != "Initial" {
		t.Fatalf("LoadSummaryRows = %+v, %v", rows, err)
	}
	// 超过 SQLite 常见的 32766 个变量上限，重复 ID 也不应影响单次批量读取。
	ids := make([]string, 33000)
	for i := range ids {
		ids[i] = "missing"
	}
	ids[len(ids)-1] = "11111111-1111-1111-1111-111111111111"
	batch, _ := QuerySummaryTitlesBatch(dbPath, ids)
	if batch["11111111-1111-1111-1111-111111111111"].Title != "Initial" {
		t.Fatalf("QuerySummaryTitlesBatch = %+v", batch)
	}
	if title, _ := QuerySummaryTitle(dbPath, "11111111-1111-1111-1111-111111111111"); title != "Initial" {
		t.Fatalf("QuerySummaryTitle = %q", title)
	}
	if prompt := QuerySummaryFallbackPrompt(rootDir, "22222222-2222-2222-2222-222222222222"); prompt != "Fallback preview" {
		t.Fatalf("QuerySummaryFallbackPrompt = %q", prompt)
	}
	if !HasSummaryRow(rootDir, "11111111-1111-1111-1111-111111111111") {
		t.Fatal("HasSummaryRow expected true")
	}

	single, multi := ResolveProjectFromSummaryDB(rootDir, "99999999-9999-9999-9999-999999999999", wsDir, norm)
	if single != "proj-1" || multi != "" {
		t.Fatalf("ResolveProjectFromSummaryDB = (%q, %q)", single, multi)
	}

	err = UpdateSummaryTitle(rootDir, "11111111-1111-1111-1111-111111111111", "Renamed", func(raw []byte, title string) ([]byte, error) {
		return []byte("rewritten:" + title), nil
	})
	if err != nil {
		t.Fatalf("UpdateSummaryTitle failed: %v", err)
	}
	if title, _ := QuerySummaryTitle(dbPath, "11111111-1111-1111-1111-111111111111"); title != "Renamed" {
		t.Fatalf("title after rename = %q", title)
	}

	updatedRaw, err := UpdateSummaryWorkspace(rootDir, "11111111-1111-1111-1111-111111111111", `["file:///new-ws"]`, "proj-new", func(raw []byte) ([]byte, error) {
		return []byte("ws-rewritten"), nil
	})
	if err != nil || string(updatedRaw) != "ws-rewritten" {
		t.Fatalf("UpdateSummaryWorkspace = %q, %v", updatedRaw, err)
	}

	wsStates, err := QuerySummaryTitleWorkspaces([]Root{{SourceType: model.SessionSourceIDE, RootDir: rootDir}}, "11111111-1111-1111-1111-111111111111", norm, toURI)
	if err != nil || len(wsStates) != 1 || wsStates[0].ProjectID != "proj-new" {
		t.Fatalf("QuerySummaryTitleWorkspaces = %+v, %v", wsStates, err)
	}

	// Config dir resolution
	cfgDir := filepath.Join(rootDir, "config", "projects")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "p1.json"), []byte(`{"id":"cfg-proj","projectResources":{"resources":[{"folderUri":"file:///cfg-ws"}]}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if got := ResolveProjectFromConfigDir(rootDir, "/cfg-ws", norm); got != "cfg-proj" {
		t.Fatalf("ResolveProjectFromConfigDir = %q", got)
	}
}

func TestSummaryDBLegacySchemaAndDeleteRoot(t *testing.T) {
	rootDir := t.TempDir()
	dbPath := createSummaryDBFixture(t, rootDir, `
		CREATE TABLE conversation_summaries (
			conversation_id TEXT PRIMARY KEY,
			preview TEXT
		)
	`, `INSERT INTO conversation_summaries VALUES ('33333333-3333-3333-3333-333333333333', 'Legacy')`)

	if err := UpdateSummaryTitle(rootDir, "33333333-3333-3333-3333-333333333333", "X", nil); err == nil || !strings.Contains(err.Error(), "缺少标题字段") {
		t.Fatalf("expected missing title column error, got %v", err)
	}

	convDB := ConversationDBPath(rootDir, "33333333-3333-3333-3333-333333333333")
	if err := os.MkdirAll(filepath.Dir(convDB), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(convDB, []byte("db"), 0644); err != nil {
		t.Fatal(err)
	}

	writeAtomic := func(target string, data []byte, _ bool) error {
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0644)
	}
	res, err := NewReader().DeleteSessionsFromRoot(rootDir, []string{"33333333-3333-3333-3333-333333333333"}, writeAtomic)
	if err != nil || !res["33333333-3333-3333-3333-333333333333"].Found {
		t.Fatalf("DeleteSessionsFromRoot = %+v, %v", res, err)
	}
	if FileExists(convDB) || HasSummaryRow(rootDir, "33333333-3333-3333-3333-333333333333") {
		t.Fatalf("expected conversation db and summary row deleted (%s)", dbPath)
	}
	if !LoadDeletedSessionIDs(rootDir)["33333333-3333-3333-3333-333333333333"] {
		t.Fatal("expected tombstone recorded")
	}
}

func TestSessionDBCacheRetainsMoreThan2048SessionsAndEvictsFractionally(t *testing.T) {
	r := NewReader()
	for i := 0; i < 4000; i++ {
		key := fmt.Sprintf("/tmp/conv-%04d.db", i)
		r.storeSessionDBMetaCache(key, sessionDBMetaCacheEntry{sig: int64(i + 1), stepCount: i, hasStepCount: true})
	}
	r.sessionDBMetaMu.Lock()
	gotLen := len(r.sessionDBMetaCache)
	_, firstKept := r.sessionDBMetaCache["/tmp/conv-0000.db"]
	r.sessionDBMetaMu.Unlock()
	if gotLen != 4000 || !firstKept {
		t.Fatalf("expected all 4000 session cache entries retained (got=%d, firstKept=%v)", gotLen, firstKept)
	}

	m := make(map[string]sessionDBMetaCacheEntry, 16)
	for i := 0; i < 16; i++ {
		m[fmt.Sprintf("k-%d", i)] = sessionDBMetaCacheEntry{stepCount: i}
	}
	evictCacheFraction(m, 16)
	if len(m) != 14 {
		t.Fatalf("expected 1/8 fractional eviction leaving 14 entries, got %d", len(m))
	}
}

func BenchmarkSummaryTitleBatch(b *testing.B) {
	path := createSummaryDBFixture(b, b.TempDir(), `CREATE TABLE conversation_summaries(conversation_id TEXT PRIMARY KEY,title TEXT, preview TEXT, last_modified_time TEXT)`,
		`INSERT INTO conversation_summaries VALUES ('saved-id','saved title','','2026-01-01')`)
	ids := make([]string, 2048)
	for i := range ids {
		ids[i] = fmt.Sprintf("missing-%d", i)
	}
	ids[len(ids)-1] = "saved-id"
	b.ReportAllocs()
	for b.Loop() {
		rows, _ := QuerySummaryTitlesBatch(path, ids)
		if len(rows) != 1 || rows["saved-id"].Title != "saved title" {
			b.Fatal("batch missed the only matching row")
		}
	}
}

func TestHandoffAndWorkspaceAcrossSummaryVersions(t *testing.T) {
	for _, extra := range []string{"", ",project_id TEXT", ",raw_summary BLOB", ",project_id TEXT,raw_summary BLOB"} {
		t.Run("base"+extra, func(t *testing.T) {
			root := t.TempDir()
			path := createSummaryDBFixture(t, root, "CREATE TABLE conversation_summaries(conversation_id TEXT PRIMARY KEY,title TEXT,workspace_uris TEXT,step_count INTEGER"+extra+")")
			const id = "11111111-1111-1111-1111-111111111111"
			err := UpsertHandoffSummaryRow(root, HandoffSummaryWrite{SessionID: id, Title: "first", StepCount: 17, WorkspaceURIs: []string{"old"}, ProjectID: "p1", RawSummary: []byte{0, 1}})
			if err != nil {
				t.Fatal(err)
			}
			rewrite := func(raw []byte) ([]byte, error) { return append(raw, 2), nil }
			if _, err := UpdateSummaryWorkspace(root, id, `["new"]`, "p2", rewrite); err != nil {
				t.Fatal(err)
			}
			if err := UpdateSummaryTitle(root, id, "second", nil); err != nil {
				t.Fatal(err)
			}
			db, err := OpenReadOnlySQLite(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var title, uris string
			var count int
			if err := db.QueryRow("SELECT title,workspace_uris,step_count FROM conversation_summaries WHERE conversation_id=?", id).Scan(&title, &uris, &count); err != nil || title != "second" || uris != `["new"]` || count != 17 {
				t.Fatalf("summary %q %q %d, %v", title, uris, count, err)
			}
			if strings.Contains(extra, "project_id") {
				var project string
				if err := db.QueryRow("SELECT project_id FROM conversation_summaries").Scan(&project); err != nil || project != "p2" {
					t.Fatalf("project %q: %v", project, err)
				}
			}
			if strings.Contains(extra, "raw_summary") {
				var blob string
				if err := db.QueryRow("SELECT hex(raw_summary) FROM conversation_summaries").Scan(&blob); err != nil || blob != "000102" {
					t.Fatalf("summary blob %s: %v", blob, err)
				}
			}
		})
	}
}
