package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteSessionAnnotationFileSymlinkGuards(t *testing.T) {
	sessionID := "33333333-3333-3333-3333-333333333333"

	t.Run("rejects symlinked annotations directory", func(t *testing.T) {
		base := t.TempDir()
		rootDir := filepath.Join(base, "root")
		outsideDir := filepath.Join(base, "outside")
		if err := os.MkdirAll(rootDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(outsideDir, 0o755); err != nil {
			t.Fatal(err)
		}
		outsideFile := filepath.Join(outsideDir, sessionID+".pbtxt")
		if err := os.WriteFile(outsideFile, []byte("keep-me"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outsideDir, filepath.Join(rootDir, "annotations")); err != nil {
			t.Fatal(err)
		}

		err := DeleteSessionAnnotationFile(rootDir, sessionID)
		if err == nil {
			t.Fatal("expected symlinked annotations directory to be rejected")
		}
		if _, statErr := os.Stat(outsideFile); statErr != nil {
			t.Fatalf("external file should not be deleted: %v", statErr)
		}
	})

	t.Run("rejects symlinked annotation file", func(t *testing.T) {
		base := t.TempDir()
		rootDir := filepath.Join(base, "root")
		annDir := filepath.Join(rootDir, "annotations")
		if err := os.MkdirAll(annDir, 0o755); err != nil {
			t.Fatal(err)
		}
		outsideFile := filepath.Join(base, "outside.pbtxt")
		if err := os.WriteFile(outsideFile, []byte("keep-me"), 0o644); err != nil {
			t.Fatal(err)
		}
		linkPath := filepath.Join(annDir, sessionID+".pbtxt")
		if err := os.Symlink(outsideFile, linkPath); err != nil {
			t.Fatal(err)
		}

		err := DeleteSessionAnnotationFile(rootDir, sessionID)
		if err == nil {
			t.Fatal("expected symlinked annotation file to be rejected")
		}
		if _, statErr := os.Lstat(linkPath); statErr != nil {
			t.Fatalf("symlink path should not be removed: %v", statErr)
		}
		if _, statErr := os.Stat(outsideFile); statErr != nil {
			t.Fatalf("external file should not be deleted: %v", statErr)
		}
	})

	t.Run("rejects symlinked root directory", func(t *testing.T) {
		base := t.TempDir()
		outsideRoot := filepath.Join(base, "outside-root")
		outsideFile := filepath.Join(outsideRoot, "annotations", sessionID+".pbtxt")
		if err := os.MkdirAll(filepath.Dir(outsideFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(outsideFile, []byte("keep-me"), 0o644); err != nil {
			t.Fatal(err)
		}
		rootLink := filepath.Join(base, "root-link")
		if err := os.Symlink(outsideRoot, rootLink); err != nil {
			t.Fatal(err)
		}

		err := DeleteSessionAnnotationFile(rootLink+string(filepath.Separator), sessionID)
		if err == nil {
			t.Fatal("expected symlinked rootDir to be rejected")
		}
		if _, statErr := os.Stat(outsideFile); statErr != nil {
			t.Fatalf("external file should not be deleted: %v", statErr)
		}
	})

	t.Run("deletes regular annotation file", func(t *testing.T) {
		rootDir := t.TempDir()
		target := filepath.Join(rootDir, "annotations", sessionID+".pbtxt")
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(`title:"ok"`), 0o644); err != nil {
			t.Fatal(err)
		}

		if err := DeleteSessionAnnotationFile(rootDir, sessionID); err != nil {
			t.Fatalf("DeleteSessionAnnotationFile failed: %v", err)
		}
		if _, statErr := os.Stat(target); !os.IsNotExist(statErr) {
			t.Fatalf("expected annotation file to be removed, stat err = %v", statErr)
		}
	})
}
