package themes_test

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

const validMinimalSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect width="100" height="100" fill="#1a1b26"/></svg>`

func writeSampleThemePack(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		// JSONC 注释与尾随逗号测试
		"name": "tokyo-aurora",
		"displayName": "Tokyo Aurora",
		"description": "Paired dark and light theme with SVG backdrop.",
		"version": "1.0.0",
		"author": { "name": "Tester", "url": "https://example.com/tester" },
		"tags": ["dark", "light", "wallpaper"],
	}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	darkJSON := `{
		"id": "tokyo-aurora-dark",
		"label": "Tokyo Aurora",
		"mode": "dark",
		"seeds": {
			"background": "#1a1b26",
			"foreground": "#c0caf5",
			"primary": "#7aa2f7",
			"card": "#24283b",
			"border": "#41486880",
		},
		"wallpapers": {
			"home": { "src": "assets/bg.svg", "rendering": "auto", "opacity": 0.45 },
		},
	}`
	lightJSON := `{
		"id": "tokyo-aurora-light",
		"label": "Tokyo Aurora",
		"mode": "light",
		"seeds": {
			"background": "#e1e2e7",
			"foreground": "#3760bf",
			"primary": "#2e7de9",
		},
	}`
	if err := os.WriteFile(filepath.Join(dir, "themes", "dark.json"), []byte(darkJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "themes", "light.json"), []byte(lightJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "bg.svg"), []byte(validMinimalSVG), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStripJSONCPreservesURLsInStrings(t *testing.T) {
	raw := []byte(`{
		// top comment
		"url": "https://example.com/a//b/*c*/", /* inline */
		"arr": [1, 2,],
	}`)
	var parsed map[string]json.RawMessage
	if err := json.Unmarshal(themes.StripJSONC(raw), &parsed); err != nil {
		t.Fatalf("StripJSONC failed: %v", err)
	}
	var gotURL string
	if err := json.Unmarshal(parsed["url"], &gotURL); err != nil {
		t.Fatal(err)
	}
	if gotURL != "https://example.com/a//b/*c*/" {
		t.Fatalf("unexpected url: %q", gotURL)
	}
}

func TestValidateSVGSecurityBlocksPayloads(t *testing.T) {
	badCases := []struct {
		name string
		svg  string
	}{
		{"script", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`},
		{"doctype", `<!DOCTYPE svg [<!ENTITY x "1">]><svg xmlns="http://www.w3.org/2000/svg"/>`},
		{"event", `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`},
		{"external_href", `<svg xmlns="http://www.w3.org/2000/svg"><image href="https://evil.example/x.png"/></svg>`},
		{"foreign_object", `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject/></svg>`},
		{"wrong_root", `<html xmlns="http://www.w3.org/1999/xhtml"/>`},
	}
	for _, tc := range badCases {
		if err := themes.ValidateSVGBytes([]byte(tc.svg)); err == nil {
			t.Errorf("expected %s payload to be rejected", tc.name)
		}
	}
	if err := themes.ValidateSVGBytes([]byte(validMinimalSVG)); err != nil {
		t.Fatalf("expected valid SVG to pass, got: %v", err)
	}
}

func TestResolveContainedFileRejectsSymlinkEscape(t *testing.T) {
	outside := t.TempDir()
	secretFile := filepath.Join(outside, "secret.svg")
	if err := os.WriteFile(secretFile, []byte(validMinimalSVG), 0o600); err != nil {
		t.Fatal(err)
	}
	packDir := t.TempDir()
	assetsDir := filepath.Join(packDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(assetsDir, "escape.svg")
	if err := os.Symlink(secretFile, linkPath); err != nil {
		t.Skipf("symlink unsupported in current environment: %v", err)
	}
	if _, err := themes.ResolveContainedFile(packDir, "assets/escape.svg"); err == nil {
		t.Fatalf("expected symlink pointing outside pack dir to be rejected")
	}
}

func TestExtractArchiveBlocksZipSlip(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "evil.agtheme")
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("../escape.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("pwn")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	if err := themes.ExtractArchive(archivePath, dest); err == nil {
		t.Fatalf("expected Zip-Slip archive to fail")
	}
}

func TestPackInstallLoadAndExportRoundTrip(t *testing.T) {
	srcDir := filepath.Join(t.TempDir(), "tokyo-aurora")
	writeSampleThemePack(t, srcDir)

	archiveOut := filepath.Join(t.TempDir(), "tokyo-aurora.agtheme")
	packed, err := themes.PackDirectory(srcDir, archiveOut)
	if err != nil {
		t.Fatalf("PackDirectory failed: %v", err)
	}
	if packed.ThemeCount != 2 || !strings.HasSuffix(packed.OutputPath, ".agtheme") {
		t.Fatalf("unexpected pack result: %+v", packed)
	}

	studioThemesRoot := filepath.Join(t.TempDir(), "themes")
	installed, err := themes.InstallFromPath(archiveOut, studioThemesRoot)
	if err != nil {
		t.Fatalf("InstallFromPath failed: %v", err)
	}
	if installed.PackID != "tokyo-aurora" || installed.ThemeCount != 2 {
		t.Fatalf("unexpected install result: %+v", installed)
	}

	overrideOpacity := 0.35
	darkPayload := themes.LoadActivePayload(
		installed.Directory,
		model.ThemeSourcePack,
		installed.PackID,
		"Tokyo Aurora",
		"",
		"dark",
		true,
		&overrideOpacity,
	)
	if !darkPayload.Found || darkPayload.Variant.Mode != "dark" {
		t.Fatalf("expected dark paired variant, got: %+v", darkPayload)
	}
	if darkPayload.Wallpaper == nil || !strings.HasPrefix(darkPayload.Wallpaper.DataURL, "data:image/svg+xml;base64,") {
		t.Fatalf("expected SVG data URL wallpaper, got: %+v", darkPayload.Wallpaper)
	}
	if darkPayload.Wallpaper.Opacity != 0.35 {
		t.Fatalf("expected opacity override 0.35, got %v", darkPayload.Wallpaper.Opacity)
	}

	lightPayload := themes.LoadActivePayload(
		installed.Directory,
		model.ThemeSourcePack,
		installed.PackID,
		"Tokyo Aurora",
		"tokyo-aurora-dark",
		"light",
		true,
		nil,
	)
	if !lightPayload.Found || lightPayload.Variant.Mode != "light" {
		t.Fatalf("expected shared-label light variant, got: %+v", lightPayload)
	}

	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	exported, err := themes.ExportPackToDirectory(installed.Directory, pluginsDir, installed.PackID)
	if err != nil {
		t.Fatalf("ExportPackToDirectory failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(exported.TargetDir, "plugin.json")); err != nil {
		t.Fatalf("expected plugin.json in exported dir: %v", err)
	}
}
