package service

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	_ "modernc.org/sqlite"
)

func TestSessionRPCsSyncHostIndexes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("HOME sandbox is not reliable on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)

	paths := store.NewAppDataPaths()
	sharedDir := paths.SharedRuntimeDir()
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		t.Fatalf("create shared dir: %v", err)
	}

	dbPath := filepath.Join(sharedDir, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open summaries db: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE conversation_summaries (
		conversation_id TEXT PRIMARY KEY,
		title TEXT,
		source TEXT,
		workspace_uris TEXT
	)`); err != nil {
		t.Fatalf("create summaries table: %v", err)
	}
	ideSessionID := "session-ide-service-1"
	if _, err := db.Exec(
		"INSERT INTO conversation_summaries (conversation_id, title, source, workspace_uris) VALUES (?, ?, ?, ?)",
		ideSessionID, "Old IDE", "ide", `["file:///old"]`,
	); err != nil {
		t.Fatalf("insert IDE session: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close summaries db: %v", err)
	}

	cliSessionID := "session-cli-service-1"
	historyPath := filepath.Join(home, ".gemini", "antigravity-cli", "history.jsonl")
	if err := os.MkdirAll(filepath.Dir(historyPath), 0o755); err != nil {
		t.Fatalf("create cli dir: %v", err)
	}
	historyLine, _ := json.Marshal(map[string]any{
		"conversationId": cliSessionID,
		"display":        "Old CLI",
		"workspace":      "/old",
	})
	if err := os.WriteFile(historyPath, append(historyLine, '\n'), 0o644); err != nil {
		t.Fatalf("write cli history: %v", err)
	}

	ideDBPath, err := host.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatalf("resolve IDE state db: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(ideDBPath), 0o755); err != nil {
		t.Fatalf("create IDE state dir: %v", err)
	}
	ideDB, err := sql.Open("sqlite", ideDBPath)
	if err != nil {
		t.Fatalf("open IDE state db: %v", err)
	}
	if _, err := ideDB.Exec(`CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)`); err != nil {
		t.Fatalf("create IDE ItemTable: %v", err)
	}
	codec := &host.ProtobufCodec{}
	inner := codec.EncodeStringField(1, "Old IDE")
	row := codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(inner))
	entry := append(codec.EncodeStringField(1, ideSessionID), codec.EncodeLengthDelimited(2, row)...)
	top := codec.EncodeLengthDelimited(1, entry)
	if _, err := ideDB.Exec(
		"INSERT INTO ItemTable (key, value) VALUES (?, ?)",
		"antigravityIdeUnifiedStateSync.trajectorySummaries",
		base64.StdEncoding.EncodeToString(top),
	); err != nil {
		t.Fatalf("insert IDE session: %v", err)
	}
	if err := ideDB.Close(); err != nil {
		t.Fatalf("close IDE state db: %v", err)
	}

	service := &StudioService{paths: paths}

	if err := service.RenameSession(cliSessionID, "New CLI"); err != nil {
		t.Fatalf("rename CLI session: %v", err)
	}
	if got := readCLIHistoryField(t, historyPath, cliSessionID, "display"); got != "New CLI" {
		t.Fatalf("CLI display = %q, want New CLI", got)
	}
	if err := service.MoveSessionWorkspace(cliSessionID, "/new"); err != nil {
		t.Fatalf("move CLI workspace: %v", err)
	}
	if got := readCLIHistoryField(t, historyPath, cliSessionID, "workspace"); got != "/new" {
		t.Fatalf("CLI workspace = %q, want /new", got)
	}
	if err := service.DeleteSession(cliSessionID); err != nil {
		t.Fatalf("delete CLI session: %v", err)
	}
	if data, err := os.ReadFile(historyPath); err != nil || strings.Contains(string(data), cliSessionID) {
		t.Fatalf("CLI session not purged: %s (err=%v)", data, err)
	}

	if err := service.RenameSession(ideSessionID, "New IDE"); err != nil {
		t.Fatalf("rename IDE session: %v", err)
	}
	if got := readSummaryTitle(t, dbPath, ideSessionID); got != "New IDE" {
		t.Fatalf("IDE summary title = %q, want New IDE", got)
	}
	if got := readIDEStateDBTitle(t, ideDBPath, ideSessionID); got != "New IDE" {
		t.Fatalf("IDE state.vscdb title = %q, want New IDE", got)
	}
	if err := service.MoveSessionWorkspace(ideSessionID, "/new-ide"); err != nil {
		t.Fatalf("move IDE workspace: %v", err)
	}
	if got := readSummaryWorkspace(t, dbPath, ideSessionID); got != `["/new-ide"]` {
		t.Fatalf("IDE summary workspace = %q, want [\"/new-ide\"]", got)
	}
}

func TestDeleteSessionsBatchIsDedupedAndSafe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("HOME sandbox is not reliable on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	paths := store.NewAppDataPaths()
	sharedDir := paths.SharedRuntimeDir()
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(sharedDir, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE conversation_summaries (
		conversation_id TEXT PRIMARY KEY,
		title TEXT,
		source TEXT,
		workspace_uris TEXT
	)`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"session-a", "session-b", "session-c"} {
		if _, err := db.Exec(
			"INSERT INTO conversation_summaries (conversation_id, title, source, workspace_uris) VALUES (?, ?, ?, ?)",
			id, id, "ide", "[]",
		); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	svc := &StudioService{paths: paths}
	deleted, err := svc.DeleteSessions([]string{"session-a", "session-a", "../outside", "session-b"})
	if err != nil {
		t.Fatalf("DeleteSessions: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("deleted = %d, want 2", deleted)
	}
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM conversation_summaries WHERE conversation_id IN ('session-a','session-b')").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("batch delete left %d rows", count)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM conversation_summaries WHERE conversation_id = 'session-c'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("unselected session count = %d", count)
	}
}

func readCLIHistoryField(t *testing.T, path string, sessionID string, field string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read cli history: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var object map[string]any
		if err := json.Unmarshal([]byte(line), &object); err != nil {
			continue
		}
		if object["conversationId"] == sessionID {
			value, _ := object[field].(string)
			return value
		}
	}
	t.Fatalf("cli session %s not found", sessionID)
	return ""
}

func readSummaryTitle(t *testing.T, dbPath string, sessionID string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open summaries db: %v", err)
	}
	defer db.Close()
	var title string
	if err := db.QueryRow("SELECT title FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&title); err != nil {
		t.Fatalf("read summary title: %v", err)
	}
	return title
}

func readSummaryWorkspace(t *testing.T, dbPath string, sessionID string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open summaries db: %v", err)
	}
	defer db.Close()
	var workspace string
	if err := db.QueryRow("SELECT workspace_uris FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&workspace); err != nil {
		t.Fatalf("read summary workspace: %v", err)
	}
	return workspace
}

func readIDEStateDBTitle(t *testing.T, dbPath string, sessionID string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open IDE state db: %v", err)
	}
	defer db.Close()
	var raw string
	if err := db.QueryRow("SELECT value FROM ItemTable WHERE key = ?", "antigravityIdeUnifiedStateSync.trajectorySummaries").Scan(&raw); err != nil {
		t.Fatalf("read IDE state value: %v", err)
	}
	top, err := decodeBase64(raw)
	if err != nil {
		t.Fatalf("decode IDE state value: %v", err)
	}
	fields, err := (&host.ProtobufCodec{}).ReadFields(top)
	if err != nil {
		t.Fatalf("parse IDE state value: %v", err)
	}
	for _, field := range fields {
		if field.FieldNumber != 1 || field.WireType != 2 {
			continue
		}
		entryFields, err := (&host.ProtobufCodec{}).ReadFields(field.BytesValue)
		if err != nil {
			continue
		}
		id := ""
		for _, entryField := range entryFields {
			if entryField.FieldNumber == 1 && entryField.WireType == 2 {
				id = string(entryField.BytesValue)
			}
		}
		if id != sessionID {
			continue
		}
		for _, entryField := range entryFields {
			if entryField.FieldNumber != 2 || entryField.WireType != 2 {
				continue
			}
			rowFields, err := (&host.ProtobufCodec{}).ReadFields(entryField.BytesValue)
			if err != nil {
				continue
			}
			for _, rowField := range rowFields {
				if rowField.FieldNumber != 1 || rowField.WireType != 2 {
					continue
				}
				inner, err := base64.StdEncoding.DecodeString(string(rowField.BytesValue))
				if err != nil {
					continue
				}
				innerFields, err := (&host.ProtobufCodec{}).ReadFields(inner)
				if err != nil {
					continue
				}
				for _, innerField := range innerFields {
					if innerField.FieldNumber == 1 && innerField.WireType == 2 {
						return string(innerField.BytesValue)
					}
				}
			}
		}
	}
	t.Fatalf("IDE session %s not found", sessionID)
	return ""
}

func decodeBase64(raw string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
}
