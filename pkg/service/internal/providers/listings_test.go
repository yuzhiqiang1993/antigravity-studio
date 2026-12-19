package providers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestPromptOptimizeBYOKCredentialsFileRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	p := model.Provider{ID: "file-backed", CredentialsFile: &path}
	if err := os.WriteFile(path, []byte("fixture-a"), 0600); err != nil {
		t.Fatal(err)
	}
	before, ok := providerListingSource(p)
	if !ok {
		t.Fatal("missing initial source")
	}
	if err := os.WriteFile(path, []byte("fixture-b"), 0600); err != nil {
		t.Fatal(err)
	}
	if after, ok := providerListingSource(p); !ok || after == before {
		t.Fatal("in-place credential replacement reused the original source")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := providerListingSource(p); ok {
		t.Fatal("unreadable credentials should not produce a usable source")
	}
}
