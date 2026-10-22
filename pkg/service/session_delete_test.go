package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestSessionCatalogDeleteLifecycle(t *testing.T) {
	sandbox := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, sandbox)
	}

	root := filepath.Join(sandbox, "runtime")
	sessionID := "11111111-2222-3333-4444-555555555555"
	conversation := filepath.Join(root, "conversations", sessionID+".db")
	transcript := filepath.Join(root, "brain", sessionID, ".system_generated", "logs", "transcript.jsonl")
	writeSessionFixture(t, conversation, "")
	writeSessionFixture(t, transcript, `{"type":"USER_INPUT","content":"hello"}`+"\n")

	svc := &StudioService{
		paths: store.NewAppDataPaths(sandbox),
		sessionRootsOverride: []sessionRoot{{
			sourceType: model.SessionSourceStandaloneApp,
			rootDir:    root,
		}},
	}

	sessions, err := svc.GetSessions(model.SessionFilter{SortOrder: model.SessionSortOrderRecent})
	if err != nil {
		t.Fatalf("GetSessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != sessionID || sessions[0].SourceType != model.SessionSourceStandaloneApp || sessions[0].StepCount != 1 {
		t.Fatalf("unexpected session catalog: %+v", sessions)
	}

	deleted, err := svc.DeleteSessions([]string{sessionID, sessionID, "../escape"})
	if err != nil {
		t.Fatalf("DeleteSessions: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}
	for _, path := range []string{conversation, filepath.Join(root, "brain", sessionID)} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("session path still exists: %s", path)
		}
	}
	marker, err := os.ReadFile(filepath.Join(root, ".trash", "deleted_sessions.txt"))
	if err != nil || !strings.Contains(string(marker), sessionID) {
		t.Fatalf("missing deletion tombstone: %q, %v", marker, err)
	}

	sessions, err = svc.GetSessions(model.SessionFilter{})
	if err != nil || len(sessions) != 0 {
		t.Fatalf("deleted session returned to catalog: %+v, %v", sessions, err)
	}
}

func writeSessionFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
