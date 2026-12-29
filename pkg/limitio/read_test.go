package limitio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadFileBounds(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sample.bin")
	if err := os.WriteFile(p, []byte("123456"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, exceeded, err := ReadFile(p, 6)
	if err != nil || exceeded || string(data) != "123456" {
		t.Fatalf("exact limit failed: data=%q exceeded=%v err=%v", data, exceeded, err)
	}
	_, exceeded, err = ReadFile(p, 5)
	if err != nil || !exceeded {
		t.Fatalf("expected exceeded=true err=nil, got exceeded=%v err=%v", exceeded, err)
	}
	if _, _, err := ReadFile(dir, 10); err == nil {
		t.Fatal("expected non-regular file error on directory")
	}
}
