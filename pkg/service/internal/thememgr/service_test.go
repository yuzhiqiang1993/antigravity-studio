package thememgr_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/thememgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

func createThemeFolder(t *testing.T, root, id, label string) string {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + id + `","displayName":"` + label + `"}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	theme := `{"id":"` + id + `-dark","label":"` + label + `","mode":"dark","seeds":{"background":"#111827","foreground":"#f8fafc","primary":"#38bdf8"}}`
	if err := os.WriteFile(filepath.Join(dir, "themes", "dark.json"), []byte(theme), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestThemeManagerDiscoveryApplyAndUninstallReset(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	mgr := &thememgr.Service{
		Paths:  paths,
		Config: cfgStore,
		UpdateConfig: func(mutator func(*model.AppConfig) error) (model.AppConfig, error) {
			if err := cfgStore.Update(mutator); err != nil {
				return model.AppConfig{}, err
			}
			return cfgStore.Get(), nil
		},
	}

	// 在隔离的 Antigravity 插件目录放一个只读发现主题
	createThemeFolder(t, paths.AntigravityPluginsDir(), "app-vesper-custom", "Vesper Custom")
	// 从临时目录安装一个本地主题包到 Studio themes 目录
	srcDir := createThemeFolder(t, t.TempDir(), "nordic-frost", "Nordic Frost")
	if _, err := mgr.InstallFromPath(srcDir); err != nil {
		t.Fatalf("InstallFromPath failed: %v", err)
	}

	snap := mgr.ListThemes()
	if len(snap.Packs) != 3 {
		t.Fatalf("expected 3 packs (1 curated + 1 local + 1 plugin), got %d", len(snap.Packs))
	}

	srcPack := model.ThemeSourcePack
	packID := "nordic-frost"
	if _, err := mgr.ApplyTheme(model.ApplyThemeRequest{Source: &srcPack, PackID: &packID}); err != nil {
		t.Fatalf("ApplyTheme failed: %v", err)
	}
	active := mgr.GetActiveTheme("dark")
	if !active.Found || active.PackID != "nordic-frost" {
		t.Fatalf("expected active pack nordic-frost, got: %+v", active)
	}

	// 卸载当前激活主题应自动回退至 builtin
	if err := mgr.UninstallPack("nordic-frost"); err != nil {
		t.Fatalf("UninstallPack failed: %v", err)
	}
	if got := cfgStore.Get().ThemeProfile.Source; got != model.ThemeSourceBuiltin {
		t.Fatalf("expected theme profile reset to builtin after uninstall, got %q", got)
	}

	// 卸载只读插件主题必须拒绝（只操作 Studio ThemesDir）
	if err := mgr.UninstallPack("app-vesper-custom"); err == nil {
		t.Fatalf("expected uninstall of non-local plugin theme to fail")
	}

	// 关闭插件发现开关后仅保留内置精选主题，不再返回 Antigravity 插件主题
	discoverOff := false
	if _, err := mgr.ApplyTheme(model.ApplyThemeRequest{DiscoverAppPlugins: &discoverOff}); err != nil {
		t.Fatalf("disable discover_app_plugins failed: %v", err)
	}
	remaining := mgr.ListThemes().Packs
	if len(remaining) != 1 {
		t.Fatalf("expected 1 curated preset pack remaining, got %d", len(remaining))
	}
	for _, p := range remaining {
		if p.Source != model.ThemeSourcePreset {
			t.Fatalf("unexpected non-preset pack %q (%s) after disabling plugin discovery", p.PackID, p.Source)
		}
	}
}

func TestThemeManagerCuratedPresetsApplyAndExport(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	mgr := &thememgr.Service{
		Paths:  paths,
		Config: cfgStore,
		UpdateConfig: func(mutator func(*model.AppConfig) error) (model.AppConfig, error) {
			if err := cfgStore.Update(mutator); err != nil {
				return model.AppConfig{}, err
			}
			return cfgStore.Get(), nil
		},
	}

	// 不显式传 source 时应自动匹配内置精选主题
	packID := "antigravity-studio"
	cfg, err := mgr.ApplyTheme(model.ApplyThemeRequest{PackID: &packID})
	if err != nil {
		t.Fatalf("ApplyTheme curated preset failed: %v", err)
	}
	if cfg.ThemeProfile.Source != model.ThemeSourcePreset {
		t.Fatalf("expected resolved source preset, got %q", cfg.ThemeProfile.Source)
	}

	light := mgr.GetActiveTheme("light")
	dark := mgr.GetActiveTheme("dark")
	if !light.Found || light.Variant.Mode != "light" || light.Wallpaper == nil {
		t.Fatalf("expected antigravity-studio light wallpaper, got: %+v", light)
	}
	if !dark.Found || dark.Variant.Mode != "dark" || dark.Wallpaper == nil {
		t.Fatalf("expected antigravity-studio dark wallpaper, got: %+v", dark)
	}

	exported, err := mgr.ExportToAntigravity("", "antigravity-studio")
	if err != nil {
		t.Fatalf("ExportToAntigravity preset failed: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(exported.TargetDir, "themes", "dark.json")); statErr != nil {
		t.Fatalf("expected exported preset theme file: %v", statErr)
	}

	archivePath := filepath.Join(t.TempDir(), "antigravity-studio.agtheme")
	packed, err := mgr.ExportPackArchive(model.ThemeSourcePreset, "antigravity-studio", archivePath)
	if err != nil {
		t.Fatalf("ExportPackArchive preset failed: %v", err)
	}
	if packed.ThemeCount != 2 {
		t.Fatalf("expected 2 variants in antigravity-studio archive, got %d", packed.ThemeCount)
	}
}

func TestThemeManagerCommunityCatalogInstallAndPreview(t *testing.T) {
	srcDir := createThemeFolder(t, t.TempDir(), "cloud-garden", "Cloud Garden")
	archivePath := filepath.Join(t.TempDir(), "cloud-garden.agtheme")
	if _, err := themes.PackDirectory(srcDir, archivePath); err != nil {
		t.Fatalf("PackDirectory failed: %v", err)
	}
	archiveBytes, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(archiveBytes)
	hashHex := hex.EncodeToString(digest[:])

	registryHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry.json":
			registryHits++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"schema_version": 1,
				"repository": "https://github.com/yuzhiqiang1993/antigravity-themes",
				"themes": [{
					"id": "cloud-garden",
					"name": "cloud-garden",
					"display_name": "Cloud Garden",
					"display_name_zh": "云端花园",
					"description": "Soft theme.",
					"description_zh": "柔和主题。",
					"version": "1.0.0",
					"has_dark": true,
					"archive_path": "dist/cloud-garden.agtheme",
					"sha256": "` + hashHex + `",
					"variants": [{"id": "cloud-garden-dark", "label": "Cloud Garden", "label_zh": "云端花园", "mode": "dark"}]
				}]
			}`))
		case "/dist/cloud-garden.agtheme":
			_, _ = w.Write(archiveBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv(themes.EnvCommunityRegistryBaseURL, srv.URL)
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	mgr := &thememgr.Service{
		Paths:         paths,
		Config:        cfgStore,
		HTTPTransport: srv.Client().Transport,
	}

	first := mgr.ListCommunityThemes(false)
	if first.Error != "" || len(first.Themes) != 1 || first.Themes[0].InstalledInApp {
		t.Fatalf("unexpected initial community catalog: %+v", first)
	}
	cached := mgr.ListCommunityThemes(false)
	if !cached.FromCache || registryHits != 1 {
		t.Fatalf("expected cached community catalog on second call, hits=%d fromCache=%v", registryHits, cached.FromCache)
	}

	preview, err := mgr.PreviewCommunityTheme("cloud-garden")
	if err != nil || preview.Source != model.ThemeSourceCommunity || !preview.ReadOnly {
		t.Fatalf("PreviewCommunityTheme failed: %+v err=%v", preview, err)
	}

	if _, err := mgr.InstallCommunityTheme("cloud-garden"); err != nil {
		t.Fatalf("InstallCommunityTheme failed: %v", err)
	}
	afterInstall := mgr.ListCommunityThemes(false)
	if len(afterInstall.Themes) != 1 || !afterInstall.Themes[0].InstalledInApp {
		t.Fatalf("expected cloud-garden marked InstalledInApp after install: %+v", afterInstall.Themes)
	}
}
