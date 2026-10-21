package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUsageRefreshDetectsWALOnlyChanges(t *testing.T) {
	root := filepath.Join(t.TempDir(), "host", "conversations")
	repo := newUsageRefreshRepo(t, root)
	database := filepath.Join(root, "session.db")
	mainMtime := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeUsageRefreshConversation(t, root, "session", 100, mainMtime)
	requireUsageRefreshTokens(t, repo, 100, 1)

	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		t.Fatal(err)
	}
	metadata := appendLengthDelim(nil, 1, encodeTimestampMsg(time.Now().Add(-time.Minute).Unix(), 0))
	metadata = appendLengthDelim(metadata, 9, encodeUsageMsg(700, 0, 0, 0, 0, "response-session"))
	if _, err := db.Exec(`UPDATE steps SET metadata = ? WHERE idx = 1`, metadata); err != nil {
		t.Fatal(err)
	}
	walPath := database + "-wal"
	if info, err := os.Stat(walPath); err != nil || info.Size() == 0 {
		t.Fatalf("WAL was not written: info=%v err=%v", info, err)
	}
	// Keep the main database mtime fixed while the committed update remains in WAL.
	if err := os.Chtimes(database, mainMtime, mainMtime); err != nil {
		t.Fatal(err)
	}
	if got := conversationChangeSignature(database); got == repo.scannedMtimes[database] {
		t.Fatal("change signature did not change when only the WAL changed")
	}
	requireUsageRefreshTokens(t, repo, 700, 1)
}

func TestUsageConversationSignatureIncludesSharedTranscript(t *testing.T) {
	root := filepath.Join(t.TempDir(), "host")
	database := filepath.Join(root, "conversations", "session.db")
	transcript := filepath.Join(root, "brain", "session", ".system_generated", "logs", "transcript.jsonl")
	if err := os.MkdirAll(filepath.Dir(database), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(transcript), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(database, []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcript, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := conversationChangeSignature(database)
	if err := os.WriteFile(transcript, []byte("updated transcript"), 0o600); err != nil {
		t.Fatal(err)
	}
	if after := conversationChangeSignature(database); after == before {
		t.Fatal("change signature did not include the shared transcript")
	}
}
