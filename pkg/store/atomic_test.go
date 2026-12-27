package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteStreamAtomicallyKeepsPreviousOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache")
	if err := WriteFileAtomically(path, []byte("previous"), true); err != nil {
		t.Fatal(err)
	}
	failed := errors.New("encoding failed")
	err := WriteStreamAtomically(path, true, func(w io.Writer) error {
		if _, err := io.WriteString(w, "partial"); err != nil {
			return err
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatalf("写入错误未传递：%v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "previous" {
		t.Fatalf("旧快照损坏：%v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("临时文件未清理：%v", err)
	}
}
