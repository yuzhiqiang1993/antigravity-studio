package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionPhysicalSizeMatchesCMPSource(t *testing.T) {
	runtimeDir := t.TempDir()
	sessionID := "session-size"
	writeTestFile(t, filepath.Join(runtimeDir, "conversations", sessionID+".db"), 10)
	writeTestFile(t, filepath.Join(runtimeDir, "conversations", sessionID+".db-wal"), 20)
	writeTestFile(t, filepath.Join(runtimeDir, "conversations", sessionID+".pb"), 30)
	writeTestFile(t, filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript.jsonl"), 40)
	writeTestFile(t, filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript_full.jsonl"), 50)
	writeTestFile(t, filepath.Join(runtimeDir, "brain", sessionID, "other.bin"), 1000)

	if got := sessionPhysicalSize(runtimeDir, sessionID); got != 100 {
		t.Fatalf("sessionPhysicalSize = %d, want 100", got)
	}
}

func TestSessionPhysicalSizeFallsBackToFullTranscript(t *testing.T) {
	runtimeDir := t.TempDir()
	sessionID := "session-fallback"
	writeTestFile(t, filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript_full.jsonl"), 70)
	if got := sessionPhysicalSize(runtimeDir, sessionID); got != 70 {
		t.Fatalf("sessionPhysicalSize = %d, want 70", got)
	}
}

func TestSessionPhysicalSizeRejectsTraversal(t *testing.T) {
	if got := sessionPhysicalSize(t.TempDir(), "../secret"); got != 0 {
		t.Fatalf("traversal size = %d", got)
	}
}

func writeTestFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}
