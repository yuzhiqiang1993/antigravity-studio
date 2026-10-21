package host

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	_ "modernc.org/sqlite"
)

func TestSyncAppSessionTitleAndWorkspace(t *testing.T) {
	home := t.TempDir()
	sessionID := "session-app-1234"
	codec := &ProtobufCodec{}

	summary := codec.EncodeStringField(1, "Old Title")
	summary = append(summary, codec.EncodeVarintField(5, 42)...)
	entry := append(codec.EncodeStringField(1, sessionID), codec.EncodeLengthDelimited(2, summary)...)
	top := codec.EncodeLengthDelimited(1, entry)

	pbPath := appPBPath(home)
	if err := os.MkdirAll(filepath.Dir(pbPath), 0o755); err != nil {
		t.Fatalf("create app dir: %v", err)
	}
	if err := os.WriteFile(pbPath, top, 0o644); err != nil {
		t.Fatalf("write app pb: %v", err)
	}

	if !SyncHostSessionRename(model.SessionSourceStandaloneApp, sessionID, "New Title", home, "") {
		t.Fatal("SyncHostSessionRename returned false")
	}
	fields := readAppSummaryFields(t, pbPath, sessionID)
	assertStringField(t, fields, 1, "New Title")
	if field := findSessionField(fields, 5, 0); field == nil || field.varint != 42 {
		t.Fatalf("unknown varint field 5 was not preserved: %+v", field)
	}

	pbtxtPath := filepath.Join(appAnnotationsDir(home), sessionID+".pbtxt")
	pbtxt, err := os.ReadFile(pbtxtPath)
	if err != nil {
		t.Fatalf("read app pbtxt: %v", err)
	}
	if !strings.Contains(string(pbtxt), `title: "New Title"`) {
		t.Fatalf("pbtxt title not updated: %s", pbtxt)
	}

	workspace := filepath.Join(home, "project")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(workspace, ".git"), 0o755); err != nil {
		t.Fatalf("create git dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatalf("write git HEAD: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(workspace, ".git", "config"),
		[]byte("[remote \"origin\"]\n\turl = git@github.com:foo/bar.git\n"),
		0o644,
	); err != nil {
		t.Fatalf("write git config: %v", err)
	}
	if !SyncHostSessionWorkspace(model.SessionSourceStandaloneApp, sessionID, workspace, home, "") {
		t.Fatal("SyncHostSessionWorkspace returned false")
	}
	fields = readAppSummaryFields(t, pbPath, sessionID)
	workspaceField := findSessionField(fields, 9, 2)
	if workspaceField == nil {
		t.Fatal("workspace info field 9 missing")
	}
	workspaceInfo, err := readSessionProtoFields(workspaceField.bytes)
	if err != nil {
		t.Fatalf("parse workspace info: %v", err)
	}
	assertStringField(t, workspaceInfo, 1, toWorkspaceFileURI(workspace))
	assertStringField(t, workspaceInfo, 4, "main")
	gitField := findSessionField(workspaceInfo, 3, 2)
	if gitField == nil {
		t.Fatal("workspace git info field 3 missing")
	}
	gitFields, err := readSessionProtoFields(gitField.bytes)
	if err != nil {
		t.Fatalf("parse workspace git info: %v", err)
	}
	assertStringField(t, gitFields, 1, "foo/bar")
	assertStringField(t, gitFields, 2, "git@github.com:foo/bar.git")
	if findSessionField(fields, 17, 2) == nil {
		t.Fatal("trajectory metadata field 17 missing")
	}
	assertStringField(t, fields, 1, "New Title")

	if !PurgeHostSession(sessionID, home, "") {
		t.Fatal("PurgeHostSession returned false")
	}
	data, err := os.ReadFile(pbPath)
	if err != nil {
		t.Fatalf("read app pb after purge: %v", err)
	}
	if strings.Contains(string(data), sessionID) {
		t.Fatal("app session entry was not removed")
	}
	if _, err := os.Stat(pbtxtPath); !os.IsNotExist(err) {
		t.Fatalf("app annotation still exists: %v", err)
	}
}

func TestSyncIdeStateDbTitleWorkspaceAndPurge(t *testing.T) {
	home := t.TempDir()
	sessionID := "session-ide-1234"
	dbPath := filepath.Join(home, "state.vscdb")
	codec := &ProtobufCodec{}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)`); err != nil {
		t.Fatalf("create ItemTable: %v", err)
	}
	inner := codec.EncodeStringField(1, "Old IDE Title")
	row := codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(inner))
	entry := append(codec.EncodeStringField(1, sessionID), codec.EncodeLengthDelimited(2, row)...)
	top := codec.EncodeLengthDelimited(1, entry)
	key := ideTrajectorySummariesKeys[0]
	if _, err := db.Exec("INSERT INTO ItemTable (key, value) VALUES (?, ?)", key, base64.StdEncoding.EncodeToString(top)); err != nil {
		t.Fatalf("insert item: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite: %v", err)
	}

	if !SyncHostSessionRename(model.SessionSourceIDE, sessionID, "New IDE Title", home, dbPath) {
		t.Fatal("SyncHostSessionRename returned false")
	}
	fields := readIdeSummaryFields(t, dbPath, key, sessionID)
	assertStringField(t, fields, 1, "New IDE Title")

	workspace := filepath.Join(home, "ide-project")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if !SyncHostSessionWorkspace(model.SessionSourceIDE, sessionID, workspace, home, dbPath) {
		t.Fatal("SyncHostSessionWorkspace returned false")
	}
	fields = readIdeSummaryFields(t, dbPath, key, sessionID)
	workspaceField := findSessionField(fields, 9, 2)
	if workspaceField == nil {
		t.Fatal("IDE workspace info field 9 missing")
	}
	workspaceInfo, err := readSessionProtoFields(workspaceField.bytes)
	if err != nil {
		t.Fatalf("parse IDE workspace info: %v", err)
	}
	assertStringField(t, workspaceInfo, 1, toWorkspaceFileURI(workspace))

	if err := os.MkdirAll(appAnnotationsDir(home), 0o755); err != nil {
		t.Fatalf("create app annotations dir: %v", err)
	}
	if err := os.MkdirAll(ideAnnotationsDir(home), 0o755); err != nil {
		t.Fatalf("create ide annotations dir: %v", err)
	}
	appAnno := filepath.Join(appAnnotationsDir(home), sessionID+".pbtxt")
	ideAnno := filepath.Join(ideAnnotationsDir(home), sessionID+".pbtxt")
	_ = os.WriteFile(appAnno, []byte("title: \"x\"\n"), 0o644)
	_ = os.WriteFile(ideAnno, []byte("title: \"x\"\n"), 0o644)

	if !PurgeHostSession(sessionID, home, dbPath) {
		t.Fatal("PurgeHostSession returned false")
	}
	if readIdeSummaryFieldsOrNil(t, dbPath, key, sessionID) != nil {
		t.Fatal("IDE session entry was not removed")
	}
	if _, err := os.Stat(appAnno); !os.IsNotExist(err) {
		t.Fatalf("app annotation still exists: %v", err)
	}
	if _, err := os.Stat(ideAnno); !os.IsNotExist(err) {
		t.Fatalf("ide annotation still exists: %v", err)
	}
}

func TestSyncCliHistoryTitleWorkspaceAndPurge(t *testing.T) {
	home := t.TempDir()
	sessionID := "session-cli-1234"
	otherID := "session-other-9999"
	historyPath := cliHistoryPath(home)
	if err := os.MkdirAll(filepath.Dir(historyPath), 0o755); err != nil {
		t.Fatalf("create cli dir: %v", err)
	}
	lines := []map[string]any{
		{"conversationId": sessionID, "display": "Old CLI", "workspace": "/old", "type": "user"},
		{"conversationId": otherID, "display": "Other", "workspace": "/other", "type": "user"},
	}
	content := ""
	for _, line := range lines {
		encoded, _ := json.Marshal(line)
		content += string(encoded) + "\n"
	}
	if err := os.WriteFile(historyPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write cli history: %v", err)
	}

	if !SyncHostSessionRename(model.SessionSourceCLI, sessionID, "New CLI", home, "") {
		t.Fatal("SyncHostSessionRename returned false")
	}
	if !SyncHostSessionWorkspace(model.SessionSourceCLI, sessionID, "/new", home, "") {
		t.Fatal("SyncHostSessionWorkspace returned false")
	}

	entries := readCliHistory(t, historyPath)
	if entries[0]["display"] != "New CLI" {
		t.Fatalf("cli display = %v, want New CLI", entries[0]["display"])
	}
	if entries[0]["workspace"] != "/new" {
		t.Fatalf("cli workspace = %v, want /new", entries[0]["workspace"])
	}
	if entries[1]["display"] != "Other" || entries[1]["workspace"] != "/other" {
		t.Fatalf("unrelated cli entry changed: %+v", entries[1])
	}

	if !PurgeHostSession(sessionID, home, "") {
		t.Fatal("PurgeHostSession returned false")
	}
	entries = readCliHistory(t, historyPath)
	if len(entries) != 1 || entries[0]["conversationId"] != otherID {
		t.Fatalf("cli purge result = %+v", entries)
	}
}

func TestSessionSourceNoopReturnsTrue(t *testing.T) {
	if !SyncHostSessionRename(model.SessionSourceIntelliJ, "session-jetbrains-1", "Title", t.TempDir(), "") {
		t.Fatal("IntelliJ rename should be a no-op success")
	}
	if !SyncHostSessionWorkspace(model.SessionSourceZed, "session-zed-1", "/tmp/project", t.TempDir(), "") {
		t.Fatal("Zed workspace should be a no-op success")
	}
}

func readAppSummaryFields(t *testing.T, path string, sessionID string) []sessionProtoField {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read app pb: %v", err)
	}
	topFields, err := readSessionProtoFields(data)
	if err != nil {
		t.Fatalf("parse app pb: %v", err)
	}
	for _, field := range topFields {
		if field.number != 1 || field.wireType != 2 {
			continue
		}
		entryFields, err := readSessionProtoFields(field.bytes)
		if err != nil {
			continue
		}
		idField := findSessionField(entryFields, 1, 2)
		if idField == nil || string(idField.bytes) != sessionID {
			continue
		}
		summaryField := findSessionField(entryFields, 2, 2)
		if summaryField == nil {
			t.Fatal("app summary field 2 missing")
		}
		fields, err := readSessionProtoFields(summaryField.bytes)
		if err != nil {
			t.Fatalf("parse app summary: %v", err)
		}
		return fields
	}
	t.Fatalf("app session %s not found", sessionID)
	return nil
}

func readIdeSummaryFields(t *testing.T, dbPath string, key string, sessionID string) []sessionProtoField {
	t.Helper()
	fields := readIdeSummaryFieldsOrNil(t, dbPath, key, sessionID)
	if fields == nil {
		t.Fatalf("IDE session %s not found", sessionID)
	}
	return fields
}

func readIdeSummaryFieldsOrNil(t *testing.T, dbPath string, key string, sessionID string) []sessionProtoField {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(3000)")
	if err != nil {
		t.Fatalf("open state db: %v", err)
	}
	defer db.Close()

	raw, ok := readItemTableValue(db, key)
	if !ok || strings.TrimSpace(raw) == "" {
		return nil
	}
	top, err := decodeSessionBase64Lenient(raw)
	if err != nil {
		t.Fatalf("decode state db value: %v", err)
	}
	topFields, err := readSessionProtoFields(top)
	if err != nil {
		t.Fatalf("parse state db value: %v", err)
	}
	for _, field := range topFields {
		if field.number != 1 || field.wireType != 2 {
			continue
		}
		entryFields, err := readSessionProtoFields(field.bytes)
		if err != nil {
			continue
		}
		idField := findSessionField(entryFields, 1, 2)
		if idField == nil || string(idField.bytes) != sessionID {
			continue
		}
		rowField := findSessionField(entryFields, 2, 2)
		if rowField == nil {
			return nil
		}
		rowFields, err := readSessionProtoFields(rowField.bytes)
		if err != nil {
			return nil
		}
		base64Field := findSessionField(rowFields, 1, 2)
		if base64Field == nil {
			return nil
		}
		inner, err := decodeSessionBase64Lenient(string(base64Field.bytes))
		if err != nil {
			return nil
		}
		innerFields, err := readSessionProtoFields(inner)
		if err != nil {
			return nil
		}
		return innerFields
	}
	return nil
}

func readCliHistory(t *testing.T, path string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read cli history: %v", err)
	}
	var entries []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("parse cli history line: %v", err)
		}
		entries = append(entries, entry)
	}
	return entries
}

func assertStringField(t *testing.T, fields []sessionProtoField, number int, want string) {
	t.Helper()
	field := findSessionField(fields, number, 2)
	if field == nil {
		t.Fatalf("field %d missing", number)
	}
	if string(field.bytes) != want {
		t.Fatalf("field %d = %q, want %q", number, field.bytes, want)
	}
}
