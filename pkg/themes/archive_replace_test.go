package themes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestReplaceDirectoryFallsBackInPlaceWhenDirRenameDenied(t *testing.T) {
	parent := t.TempDir()
	targetDir := filepath.Join(parent, "dev-evolution-972f8faf")
	stagingDir := filepath.Join(parent, ".host-theme-123")

	// 旧版主题（含即将被新版移除的旧壁纸与多余子目录）
	writeTestFiles(t, targetDir, map[string]string{
		"plugin.json":             `{"name":"dev-evolution-972f8faf","version":"1.0.7"}`,
		"themes/dark.json":        `{"id":"dark","mode":"dark","label":"Old Dark"}`,
		"assets/old-only.svg":     `<svg xmlns="http://www.w3.org/2000/svg"/>`,
		"assets/obsolete/old.svg": `<svg xmlns="http://www.w3.org/2000/svg"/>`,
	})
	// 新版主题
	writeTestFiles(t, stagingDir, map[string]string{
		"plugin.json":       `{"name":"dev-evolution-972f8faf","version":"1.0.11"}`,
		"themes/dark.json":  `{"id":"dark","mode":"dark","label":"New Dark"}`,
		"themes/light.json": `{"id":"light","mode":"light","label":"New Light"}`,
		"assets/new.svg":    `<svg xmlns="http://www.w3.org/2000/svg"/>`,
	})

	origRename, origDelays := renameThemePathFn, dirRenameRetryDelays
	t.Cleanup(func() {
		renameThemePathFn = origRename
		dirRenameRetryDelays = origDelays
	})
	dirRenameRetryDelays = nil
	renameThemePathFn = func(oldpath, newpath string) error {
		return fmt.Errorf("rename %s %s: %w", oldpath, newpath, os.ErrPermission)
	}

	if err := replaceDirectoryAtomically(stagingDir, targetDir); err != nil {
		t.Fatalf("expected in-place fallback to succeed when dir rename is denied, got %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(targetDir, "plugin.json")); err != nil || !strings.Contains(string(data), "1.0.11") {
		t.Fatalf("plugin.json was not updated: %q err=%v", string(data), err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "themes", "light.json")); err != nil {
		t.Fatalf("new light.json missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "assets", "old-only.svg")); !os.IsNotExist(err) {
		t.Fatalf("stale file should be removed, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "assets", "obsolete")); !os.IsNotExist(err) {
		t.Fatalf("empty stale subdir should be removed, stat err=%v", err)
	}
	// 无残留备份目录
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".bak-") {
			t.Fatalf("unexpected leftover backup dir: %s", e.Name())
		}
	}
}

func TestReplaceDirectoryInPlaceRollsBackOnWriteFailure(t *testing.T) {
	parent := t.TempDir()
	targetDir := filepath.Join(parent, "forest-calico-c9be0801")
	stagingDir := filepath.Join(parent, ".host-theme-456")

	writeTestFiles(t, targetDir, map[string]string{
		"plugin.json":      `{"name":"forest-calico-c9be0801","version":"1.1.0"}`,
		"themes/dark.json": `{"id":"dark","mode":"dark","label":"Old Dark"}`,
	})
	writeTestFiles(t, stagingDir, map[string]string{
		"plugin.json":       `{"name":"forest-calico-c9be0801","version":"1.1.2"}`,
		"themes/dark.json":  `{"id":"dark","mode":"dark","label":"New Dark"}`,
		"themes/light.json": `{"id":"light","mode":"light","label":"New Light"}`,
	})

	origRename, origWrite, origDelays := renameThemePathFn, writeThemeFileFn, dirRenameRetryDelays
	t.Cleanup(func() {
		renameThemePathFn = origRename
		writeThemeFileFn = origWrite
		dirRenameRetryDelays = origDelays
	})
	dirRenameRetryDelays = nil
	renameThemePathFn = func(oldpath, newpath string) error {
		return fmt.Errorf("rename %s %s: Access is denied.", oldpath, newpath)
	}
	writeThemeFileFn = func(dst string, data []byte) error {
		if filepath.Base(dst) == "light.json" {
			return fmt.Errorf("open %s: %w", dst, os.ErrPermission)
		}
		return writeThemeFileWithFallback(dst, data)
	}

	err := replaceDirectoryAtomically(stagingDir, targetDir)
	if err == nil || !strings.Contains(err.Error(), "关闭宿主后重试") {
		t.Fatalf("expected locked-file error with close-host hint, got %v", err)
	}
	// 已写入的 plugin.json 必须回滚回 1.1.0，且不存在半成品 light.json
	if data, err := os.ReadFile(filepath.Join(targetDir, "plugin.json")); err != nil || !strings.Contains(string(data), "1.1.0") {
		t.Fatalf("expected rollback to version 1.1.0, got %q err=%v", string(data), err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "themes", "light.json")); !os.IsNotExist(err) {
		t.Fatalf("expected partial light.json to be cleaned on rollback, stat err=%v", err)
	}
}

func TestDownloadVerifiedCommunityArchiveFallsBackOn503(t *testing.T) {
	packSrc := t.TempDir()
	writeTestFiles(t, packSrc, map[string]string{
		"plugin.json": `{"name":"mirror-503-pack","displayName":"Mirror 503","version":"1.1.2","studioUid":"alice/mirror-503-pack"}`,
		"themes/dark.json": `{
			"id":"dark","mode":"dark","label":"Mirror 503 Dark",
			"seeds":{"background":"#0f172a","foreground":"#f8fafc","primary":"#38bdf8","primaryForeground":"#0f172a","codeForeground":"#e2e8f0"}
		}`,
		"themes/light.json": `{
			"id":"light","mode":"light","label":"Mirror 503 Light",
			"seeds":{"background":"#ffffff","foreground":"#0f172a","primary":"#0284c7","primaryForeground":"#ffffff","codeForeground":"#1e293b"}
		}`,
	})
	archiveOut := filepath.Join(t.TempDir(), "mirror-503-pack.agtheme")
	if _, err := PackDirectory(packSrc, archiveOut); err != nil {
		t.Fatal(err)
	}
	archiveBytes, err := os.ReadFile(archiveOut)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archiveBytes)

	primaryHits, fallbackHits := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/raw/pack.agtheme":
			primaryHits++
			http.Error(w, "Backend.max_conn reached", http.StatusServiceUnavailable)
		case "/cdn/pack.agtheme":
			fallbackHits++
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(archiveBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	rec := CommunityRegistryRecord{
		Item: model.CommunityThemeItem{
			ID:              "mirror-503-pack",
			UID:             "alice/mirror-503-pack",
			Slug:            "mirror-503-pack",
			Version:         "1.1.2",
			ArchiveURL:      srv.URL + "/raw/pack.agtheme",
			ArchiveFallback: srv.URL + "/cdn/pack.agtheme",
			SHA256:          hex.EncodeToString(sum[:]),
		},
	}
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	res, err := DownloadAndInstallCommunityTheme(context.Background(), srv.Client().Transport, pluginsDir, rec, "zh-CN")
	if err != nil {
		t.Fatalf("expected 503 on primary URL to fall back cleanly, got err=%v", err)
	}
	if primaryHits != 1 || fallbackHits != 1 || res.PackID != "mirror-503-pack" {
		t.Fatalf("unexpected mirror hits or result: primary=%d fallback=%d res=%+v", primaryHits, fallbackHits, res)
	}
}

func writeTestFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		dst := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
