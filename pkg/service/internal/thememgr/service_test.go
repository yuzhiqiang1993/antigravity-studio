package thememgr_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/thememgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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
	if len(snap.Packs) != 2 {
		t.Fatalf("expected 2 packs (1 local + 1 plugin), got %d", len(snap.Packs))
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

	// 关闭插件发现开关后列表不再返回 Antigravity 插件主题
	discoverOff := false
	if _, err := mgr.ApplyTheme(model.ApplyThemeRequest{DiscoverAppPlugins: &discoverOff}); err != nil {
		t.Fatalf("disable discover_app_plugins failed: %v", err)
	}
	if len(mgr.ListThemes().Packs) != 0 {
		t.Fatalf("expected 0 packs when plugin discovery is disabled")
	}
}
