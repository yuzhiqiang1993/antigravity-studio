package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadVsCodeExtensionVersion_FromPackageJson(t *testing.T) {
	tempDir := t.TempDir()
	extDir := filepath.Join(tempDir, "google.google-antigravity-1.8.0")
	if err := os.MkdirAll(extDir, 0755); err != nil {
		t.Fatal(err)
	}

	pkgJSON := `{"name": "google-antigravity", "version": "1.8.0"}`
	if err := os.WriteFile(filepath.Join(extDir, "package.json"), []byte(pkgJSON), 0644); err != nil {
		t.Fatal(err)
	}

	ver := readVsCodeExtensionVersion(tempDir)
	if ver != "1.8.0" {
		t.Fatalf("expected version 1.8.0, got %q", ver)
	}
}

func TestReadVsCodeExtensionVersion_FromDirectoryNameFallback(t *testing.T) {
	tempDir := t.TempDir()
	extDir := filepath.Join(tempDir, "google.google-antigravity-1.8.5")
	if err := os.MkdirAll(extDir, 0755); err != nil {
		t.Fatal(err)
	}

	ver := readVsCodeExtensionVersion(tempDir)
	if ver != "1.8.5" {
		t.Fatalf("expected version 1.8.5, got %q", ver)
	}
}

func TestReadVsCodeExtensionVersion_PicksLatest(t *testing.T) {
	tempDir := t.TempDir()
	ext1 := filepath.Join(tempDir, "google.google-antigravity-1.7.0")
	ext2 := filepath.Join(tempDir, "google.google-antigravity-1.8.0")
	_ = os.MkdirAll(ext1, 0755)
	_ = os.MkdirAll(ext2, 0755)

	_ = os.WriteFile(filepath.Join(ext1, "package.json"), []byte(`{"version": "1.7.0"}`), 0644)
	_ = os.WriteFile(filepath.Join(ext2, "package.json"), []byte(`{"version": "1.8.0"}`), 0644)

	ver := readVsCodeExtensionVersion(tempDir)
	if ver != "1.8.0" {
		t.Fatalf("expected latest version 1.8.0, got %q", ver)
	}
}

func TestReadInstalledAppVersion_PackageJsonFallback(t *testing.T) {
	tempApp := t.TempDir()
	resApp := filepath.Join(tempApp, "resources", "app")
	if err := os.MkdirAll(resApp, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resApp, "package.json"), []byte(`{"version": "2.24.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	ver := readInstalledAppVersion(tempApp)
	if ver != "2.24.0" {
		t.Fatalf("expected 2.24.0, got %q", ver)
	}
}
