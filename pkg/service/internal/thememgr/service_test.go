package thememgr_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	if len(snap.Packs) != 2 {
		t.Fatalf("expected 2 packs (1 plugin + 1 local), got %d", len(snap.Packs))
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

	// 卸载本地包并关闭插件发现后应为空列表
	discoverOff := false
	if _, err := mgr.ApplyTheme(model.ApplyThemeRequest{DiscoverAppPlugins: &discoverOff}); err != nil {
		t.Fatalf("disable discover_app_plugins failed: %v", err)
	}
	remaining := mgr.ListThemes().Packs
	if remaining == nil || len(remaining) != 0 {
		t.Fatalf("expected empty theme list, got %#v", remaining)
	}
}

func TestThemeManagerLegacyStudioPreset(t *testing.T) {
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

	packID := "antigravity-studio"
	src := model.ThemeSourcePreset
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.ThemeProfile = model.ThemeProfileConfig{Source: src, PackID: packID, ThemeID: packID + "-dark"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if w := mgr.ListPresetWallpapers(); w == nil || len(w) != 0 {
		t.Fatalf("expected empty wallpaper list, got %#v", w)
	}
	if active := mgr.GetActiveTheme("dark"); active.Found || active.FallbackReason == "" {
		t.Fatalf("expected fallback without installed plugin: %+v", active)
	}
	for _, source := range []string{"", src} {
		if _, err := mgr.ExportToAntigravity(source, packID); err == nil {
			t.Fatal("unexpected export from removed preset")
		}
	}
	if _, err := mgr.ApplyTheme(model.ApplyThemeRequest{PackID: &packID}); err == nil {
		t.Fatal("unexpected implicit preset selection without an installed plugin")
	}
	palette := "green"
	if cfg, err := mgr.ApplyTheme(model.ApplyThemeRequest{ThemePalette: &palette}); err != nil || cfg.ThemePalette != palette {
		t.Fatalf("fallback blocked native palette: %+v, %v", cfg.ThemeProfile, err)
	}
	legacyDir := createThemeFolder(t, paths.AntigravityPluginsDir(), packID, "Antigravity Studio")
	if active := mgr.GetActiveTheme("dark"); active.Found {
		t.Fatal("matched another plugin by name alone")
	}
	manifest := `{"name":"antigravity-studio","displayName":"Antigravity Studio","author":{"name":"Antigravity Studio"}}`
	file := filepath.Join(legacyDir, "plugin.json")
	if err := os.WriteFile(file, []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if active := mgr.GetActiveTheme("dark"); !active.Found || active.Source != model.ThemeSourceAntigravityPlugin || active.PackID != packID {
		t.Fatalf("legacy Studio plugin not recognized: %+v", active)
	}
	if raw, err := os.ReadFile(file); err != nil || string(raw) != manifest || cfgStore.Get().ThemeProfile.Source != src {
		t.Fatal("reading the legacy preset changed the host manifest or Studio profile")
	}
	discover := false
	if _, err := mgr.ApplyTheme(model.ApplyThemeRequest{DiscoverAppPlugins: &discover}); err != nil || mgr.GetActiveTheme("dark").Found {
		t.Fatalf("disabling discovery did not suppress legacy preset: %v", err)
	}
	if _, err := mgr.GetEditablePack(src, packID); err == nil {
		t.Fatal("unexpected plugin lookup with discovery disabled")
	}
	uid, _, id := themes.BuildCanonicalThemeIdentity("yuzhiqiang1993", packID)
	dir := createThemeFolder(t, paths.AntigravityPluginsDir(), id, "Antigravity Studio")
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{"name":"`+id+`","studioUid":"`+uid+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	discover = true
	cfg, err := mgr.ApplyTheme(model.ApplyThemeRequest{Source: &src, PackID: &packID, DiscoverAppPlugins: &discover})
	if err != nil || cfg.ThemeProfile.Source != model.ThemeSourceAntigravityPlugin || cfg.ThemeProfile.PackID != id || cfg.ThemeProfile.ThemeID != id+"-dark" {
		t.Fatalf("expected canonical community plugin: %+v, %v", cfg.ThemeProfile, err)
	}
	if pack, err := mgr.GetEditablePack(src, packID); err != nil || !pack.ReadOnly || pack.PackID != id {
		t.Fatalf("legacy preset should open the installed plugin read-only: %+v, %v", pack, err)
	}
	archive := filepath.Join(t.TempDir(), "studio.agtheme")
	if _, err := mgr.ExportPackArchive(src, packID, archive); err != nil || !themes.ValidatePath(archive).Valid {
		t.Fatalf("expected archive from the installed plugin: %v", err)
	}
	// 升级已清理旧目录后，沿用旧插件 ID 的宿主激活请求仍能找到同源新包。
	if err := os.RemoveAll(legacyDir); err != nil {
		t.Fatal(err)
	}
	if res, err := mgr.ActivateHostTheme(model.ThemeSourceAntigravityPlugin, packID, "dark"); err != nil || res.PackID != id {
		t.Fatalf("failed to activate upgraded Studio plugin: %+v, %v", res, err)
	}
}

func TestThemeManagerCommunityCatalogInstallAndPreview(t *testing.T) {
	// 预览缓存跨实例按包内容和语言复用，每次测试用独立的临时目录名区分包内容。
	root := t.TempDir()
	srcDir := createThemeFolder(t, root, "cloud-garden", "Cloud Garden "+filepath.Base(filepath.Dir(root)))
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
	archiveHits := 0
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
			archiveHits++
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
	if archiveHits != 1 {
		t.Fatalf("expected first preview to download once, archiveHits=%d", archiveHits)
	}
	if _, err := mgr.PreviewCommunityTheme("cloud-garden"); err != nil {
		t.Fatalf("second PreviewCommunityTheme failed: %v", err)
	}
	if archiveHits != 1 {
		t.Fatalf("expected second preview to hit in-memory cache without re-downloading, archiveHits=%d", archiveHits)
	}

	if _, err := mgr.InstallCommunityTheme("cloud-garden"); err != nil {
		t.Fatalf("InstallCommunityTheme failed: %v", err)
	}
	hitsAfterInstall := archiveHits
	if hitsAfterInstall != 1 {
		t.Fatalf("安装未复用预览已校验的归档: %d 次下载", hitsAfterInstall)
	}
	if localPreview, err := mgr.PreviewCommunityTheme("cloud-garden"); err != nil || localPreview.Source != model.ThemeSourceCommunity || !localPreview.ReadOnly {
		t.Fatalf("installed local PreviewCommunityTheme failed: %+v err=%v", localPreview, err)
	}
	if archiveHits != hitsAfterInstall {
		t.Fatalf("expected installed same-version preview to read local dir directly, archiveHits=%d -> %d", hitsAfterInstall, archiveHits)
	}
	afterInstall := mgr.ListCommunityThemes(false)
	if len(afterInstall.Themes) != 1 || !afterInstall.Themes[0].InstalledInApp {
		t.Fatalf("expected cloud-garden marked InstalledInApp after install: %+v", afterInstall.Themes)
	}
}

func TestServiceCommunitySameNameMultiAuthorIsolation(t *testing.T) {
	tmp := t.TempDir()
	buildArchive := func(authorKey, authorName, gh string) (string, string, []byte, string) {
		uid, fp, installID := themes.BuildCanonicalThemeIdentity(authorKey, "sakura")
		packDir := filepath.Join(tmp, "src-"+authorKey)
		if err := os.MkdirAll(filepath.Join(packDir, "themes"), 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := `{"name":"` + installID + `","studioUid":"` + uid + `","studioSlug":"sakura","displayName":"Sakura","version":"1.0.0","author":{"name":"` + authorName + `","url":"https://github.com/` + gh + `"}}`
		if err := os.WriteFile(filepath.Join(packDir, "plugin.json"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		themeJSON := `{"id":"sakura-light-` + fp + `","label":"Sakura (@` + gh + `)","mode":"light","seeds":{"background":"#ffffff","foreground":"#111111","primary":"#0284c7"}}`
		if err := os.WriteFile(filepath.Join(packDir, "themes", "light.json"), []byte(themeJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		archivePath := filepath.Join(tmp, installID+".agtheme")
		if _, err := themes.PackDirectory(packDir, archivePath); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(archivePath)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		return uid, installID, raw, hex.EncodeToString(sum[:])
	}

	aliceUID, aliceID, aliceBytes, aliceHash := buildArchive("alice", "Alice", "alice")
	bobUID, bobID, bobBytes, bobHash := buildArchive("bob", "Bob", "bob")
	if aliceID == bobID || aliceUID == bobUID {
		t.Fatalf("expected distinct canonical identities, got alice=(%s,%s) bob=(%s,%s)", aliceUID, aliceID, bobUID, bobID)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"schema_version": 2,
				"repository": "https://github.com/yuzhiqiang1993/antigravity-themes",
				"themes": [
					{
						"id": "` + aliceID + `",
						"uid": "` + aliceUID + `",
						"slug": "sakura",
						"author_key": "alice",
						"name": "` + aliceID + `",
						"display_name": "Sakura",
						"version": "1.0.0",
						"author": {"name": "Alice", "url": "https://github.com/alice", "github": "alice"},
						"has_light": true,
						"archive_path": "dist/` + aliceID + `.agtheme",
						"sha256": "` + aliceHash + `",
						"downloads": 42,
						"variants": [{"id": "sakura-light", "label": "Sakura (@alice)", "mode": "light"}]
					},
					{
						"id": "` + bobID + `",
						"uid": "` + bobUID + `",
						"slug": "sakura",
						"author_key": "bob",
						"name": "` + bobID + `",
						"display_name": "Sakura",
						"version": "1.0.0",
						"author": {"name": "Bob", "url": "https://github.com/bob", "github": "bob"},
						"has_light": true,
						"archive_path": "dist/` + bobID + `.agtheme",
						"sha256": "` + bobHash + `",
						"downloads": 7,
						"variants": [{"id": "sakura-light", "label": "Sakura (@bob)", "mode": "light"}]
					}
				]
			}`))
		case "/dist/" + aliceID + ".agtheme":
			_, _ = w.Write(aliceBytes)
		case "/dist/" + bobID + ".agtheme":
			_, _ = w.Write(bobBytes)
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

	// 仅安装 Alice 的 sakura：Alice 标为已安装，Bob 必须保持未安装
	if _, err := mgr.InstallCommunityTheme(aliceUID); err != nil {
		t.Fatalf("install alice/sakura failed: %v", err)
	}
	cat1 := mgr.ListCommunityThemes(true)
	if len(cat1.Themes) != 2 || len(cat1.Contributors) != 2 {
		t.Fatalf("expected 2 themes and 2 distinct contributors, got themes=%d contributors=%d", len(cat1.Themes), len(cat1.Contributors))
	}
	if !cat1.Themes[0].InstalledInApp || cat1.Themes[1].InstalledInApp {
		t.Fatalf("expected only alice/sakura installed, got alice=%v bob=%v", cat1.Themes[0].InstalledInApp, cat1.Themes[1].InstalledInApp)
	}
	if cat1.Contributors[0].ID != "alice" || cat1.Contributors[0].Downloads != 42 || cat1.Contributors[1].ID != "bob" || cat1.Contributors[1].Downloads != 7 {
		t.Fatalf("unexpected contributor stats separation: %+v", cat1.Contributors)
	}

	// 再安装 Bob 的 sakura：两者独立落盘互不覆盖，且都标记为已安装
	if _, err := mgr.InstallCommunityTheme(bobID); err != nil {
		t.Fatalf("install bob/sakura failed: %v", err)
	}
	cat2 := mgr.ListCommunityThemes(false)
	if !cat2.Themes[0].InstalledInApp || !cat2.Themes[1].InstalledInApp {
		t.Fatalf("expected both themes installed independently, got %+v", cat2.Themes)
	}
	installed, _ := themes.ScanRoot(paths.AntigravityPluginsDir(), model.ThemeSourceAntigravityPlugin)
	if len(installed) != 2 {
		t.Fatalf("expected 2 coexisting plugin dirs, got %d", len(installed))
	}
}

func TestServiceCloudLiveStatsReportAndAnnouncements(t *testing.T) {
	tmp := t.TempDir()
	uid, fp, installID := themes.BuildCanonicalThemeIdentity("alice", "dawn")
	packDir := filepath.Join(tmp, "src-dawn")
	if err := os.MkdirAll(filepath.Join(packDir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + installID + `","studioUid":"` + uid + `","studioSlug":"dawn","displayName":"Dawn","version":"1.0.0","author":{"name":"Alice","url":"https://github.com/alice"}}`
	if err := os.WriteFile(filepath.Join(packDir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	themeJSON := `{"id":"dawn-light-` + fp + `","label":"Dawn","mode":"light","seeds":{"background":"#ffffff","foreground":"#111111","primary":"#0284c7"}}`
	if err := os.WriteFile(filepath.Join(packDir, "themes", "light.json"), []byte(themeJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(tmp, installID+".agtheme")
	if _, err := themes.PackDirectory(packDir, archivePath); err != nil {
		t.Fatal(err)
	}
	archiveBytes, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archiveBytes)
	hashHex := hex.EncodeToString(sum[:])

	reportedCh := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"schema_version": 2,
				"repository": "https://github.com/yuzhiqiang1993/antigravity-themes",
				"themes": [{
					"id": "` + installID + `",
					"uid": "` + uid + `",
					"slug": "dawn",
					"author_key": "alice",
					"name": "` + installID + `",
					"display_name": "Dawn",
					"version": "1.0.0",
					"author": {"name": "Alice", "url": "https://github.com/alice", "github": "alice"},
					"has_light": true,
					"has_animated_wallpaper": true,
					"has_composer_pet": true,
					"published_at": "2026-12-21T12:00:00Z",
					"updated_at": "2026-12-22T01:00:00Z",
					"archive_path": "dist/` + installID + `.agtheme",
					"sha256": "` + hashHex + `",
					"downloads": 500,
					"recent_downloads": 500,
					"variants": [{"id": "dawn-light", "label": "Dawn", "mode": "light"}]
				}]
			}`))
		case "/dist/" + installID + ".agtheme":
			_, _ = w.Write(archiveBytes)
		case "/api/v1/themes/stats":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"total_installs":128,"themes":{"` + uid + `":128},"recent_installs":{"` + uid + `":9},"reactions":{"` + uid + `":{"likes":4,"favorites":2,"revision":8}}}`))
		case "/api/v1/themes/reaction":
			var vote struct {
				UID       string `json:"uid"`
				InstallID string `json:"install_id"`
				Kind      string `json:"kind"`
				Active    *bool  `json:"active"`
			}
			if json.NewDecoder(r.Body).Decode(&vote) != nil || r.Method != http.MethodPost || vote.UID != uid ||
				!strings.HasPrefix(vote.InstallID, "st-") || vote.Active == nil {
				t.Error("invalid theme reaction request")
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			if vote.Kind == "favorite" {
				w.WriteHeader(http.StatusTooManyRequests)
			}
			_, _ = w.Write([]byte(`{"uid":"` + uid + `","reactions":{"likes":3,"favorites":2,"revision":9}}`))
		case "/api/v1/themes/install":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"uid":"` + uid + `","counted":true,"installs":129}`))
			select {
			case reportedCh <- uid:
			default:
			}
		case "/api/v1/announcements":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[{"id":"launch-1","kind":"notice","title":"Welcome","body":"Live stats enabled","level":"info","action_url":"studio://customize","dismissible":true,"updated_at":100},{"id":"x-1","kind":"x_post","title":"Author","body":"Hello #Studio","level":"info","action_url":"https://x.com/demo/status/12345","payload":{"author_name":"Author","author_handle":"@demo","media_urls":["https://pbs.twimg.com/a.jpg","javascript:alert(1)"]},"dismissible":true,"updated_at":101}],"reset_summary":{"event_id":"2136233307503525904","event_kind":"reset","avg_interval_days":11.5,"attribution_url":"https://gemini-resets.com/"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv(themes.EnvCommunityRegistryBaseURL, srv.URL)
	t.Setenv(themes.EnvStudioAPIBaseURL, srv.URL)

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

	cat := mgr.ListCommunityThemes(true)
	if len(cat.Themes) != 1 || cat.Themes[0].Downloads != 128 || cat.Themes[0].RecentDownloads != 9 ||
		!cat.Themes[0].HasAnimatedWallpaper || !cat.Themes[0].HasComposerPet || cat.Themes[0].PublishedAt != "2026-12-21T12:00:00Z" || cat.Themes[0].IsOfficial {
		t.Fatalf("expected live downloads, recent_downloads, pet & published_at merged into catalog, got %+v", cat.Themes)
	}
	if counts := cat.Themes[0].Reactions; counts == nil || counts.Likes != 4 || counts.Favorites != 2 {
		t.Fatalf("missing reactions: %+v", counts)
	}
	if _, err := mgr.SetCommunityThemeReaction("local/private", "like", true); err == nil {
		t.Fatal("unknown local theme must stay private")
	}
	if _, err := mgr.SetCommunityThemeReaction(uid, "favorite", true); err == nil {
		t.Fatal("HTTP 429 must not be accepted as a successful reaction")
	}
	counts, err := mgr.SetCommunityThemeReaction(uid, "like", false)
	if err != nil || counts.Likes != 3 || counts.Revision != 9 {
		t.Fatalf("cancel reaction: %+v %v", counts, err)
	}
	cachedAfterCancel := mgr.ListCommunityThemes(false)
	if len(cachedAfterCancel.Contributors) != 1 || cachedAfterCancel.Contributors[0].Likes != 3 || cachedAfterCancel.Contributors[0].Score != 276 {
		t.Fatalf("expected cached contributor score recomputed after reaction cancel (276), got %+v", cachedAfterCancel.Contributors)
	}
	for _, force := range []bool{false, true} {
		updated := mgr.ListCommunityThemes(force)
		if got := updated.Themes[0].Reactions; got == nil || *got != counts {
			t.Fatalf("stale stats after cancel (force=%t): %+v", force, got)
		}
	}
	// 1*100 + pet*35 + downloads(128) + likes(4)*3 + favorites(2)*2 = 279
	if len(cat.Contributors) != 1 || cat.Contributors[0].Downloads != 128 || cat.Contributors[0].Likes != 4 || cat.Contributors[0].Favorites != 2 || cat.Contributors[0].Score != 279 {
		t.Fatalf("expected contributor leaderboard recomputed from live stats, got %+v", cat.Contributors)
	}

	if _, err := mgr.InstallCommunityTheme(uid); err != nil {
		t.Fatalf("InstallCommunityTheme failed: %v", err)
	}
	select {
	case gotUID := <-reportedCh:
		if gotUID != uid {
			t.Fatalf("unexpected reported uid: %s", gotUID)
		}
	case <-t.Context().Done():
		t.Fatal("timed out waiting for theme install report")
	}

	announcements := mgr.GetStudioAnnouncements()
	if len(announcements) != 2 || announcements[0].ID != "launch-1" || announcements[0].ActionURL != "studio://customize" {
		t.Fatalf("unexpected announcements: %+v", announcements)
	}
	feed := mgr.GetStudioAnnouncementFeed(true)
	if len(feed.Items) != 2 || feed.Items[1].Kind != "x_post" || feed.Items[1].Payload == nil || len(feed.Items[1].Payload.MediaURLs) != 1 {
		t.Fatalf("unexpected rich announcement feed: %+v", feed)
	}
	if feed.ResetSummary == nil || feed.ResetSummary.AvgIntervalDays != 11.5 {
		t.Fatalf("expected reset summary in feed: %+v", feed.ResetSummary)
	}

	// 验证版本对比：已装 1.0.0 与远端 1.0.0 不提示更新；CompareThemeVersions 对 1.1.0 > 1.0.0 返回正值
	afterCat := mgr.ListCommunityThemes(true)
	if len(afterCat.Themes) != 1 || !afterCat.Themes[0].InstalledInApp || afterCat.Themes[0].InstalledVersion != "1.0.0" || afterCat.Themes[0].HasUpdate {
		t.Fatalf("expected installed v1.0.0 with no update, got %+v", afterCat.Themes)
	}
	if themes.CompareThemeVersions("1.1.0", afterCat.Themes[0].InstalledVersion) <= 0 {
		t.Fatalf("expected 1.1.0 > 1.0.0")
	}
}

func TestAnnouncementFeedUsesStudioLocaleAndSeparatesCachedLanguages(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		locale := r.URL.Query().Get("locale")
		_ = json.NewEncoder(w).Encode(model.StudioAnnouncementFeed{
			Items: []model.StudioAnnouncement{{ID: "latest", Title: locale, UpdatedAt: 100}},
		})
	}))
	defer srv.Close()
	t.Setenv(themes.EnvStudioAPIBaseURL, srv.URL)
	cfg, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	mgr := &thememgr.Service{Config: cfg, HTTPTransport: srv.Client().Transport}
	for i, tag := range model.StudioLanguages() {
		if err := cfg.Update(func(c *model.AppConfig) error { c.Language = tag; return nil }); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			items := mgr.GetStudioAnnouncementFeed(false).Items
			if len(items) != 1 || items[0].Title != tag || items[0].UpdatedAt != 100 || hits.Load() != int32(i+1) {
				t.Fatalf("%s: items=%+v requests=%d", tag, items, hits.Load())
			}
		}
	}
}

func TestAnnouncementFeedFailureDoesNotPoisonCacheOrClearExisting(t *testing.T) {
	var fail atomic.Bool
	var hits atomic.Int32
	fail.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if fail.Load() {
			http.Error(w, "upstream down", http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(model.StudioAnnouncementFeed{
			Items: []model.StudioAnnouncement{{ID: "live", Title: "Fresh", UpdatedAt: 200}},
		})
	}))
	defer srv.Close()
	t.Setenv(themes.EnvStudioAPIBaseURL, srv.URL)
	cfg, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *model.AppConfig) error { c.Language = "zh-CN"; return nil }); err != nil {
		t.Fatal(err)
	}
	mgr := &thememgr.Service{Config: cfg, HTTPTransport: srv.Client().Transport}

	// 首次拉取失败不应写入 5 分钟缓存，GetStudioAnnouncements 仍保底返回非 nil 空切片。
	if feed := mgr.GetStudioAnnouncementFeed(false); feed.Items != nil {
		t.Fatalf("首次失败应返回 nil 列表以区分空公告，实际: %+v", feed.Items)
	}
	if list := mgr.GetStudioAnnouncements(); list == nil || len(list) != 0 {
		t.Fatalf("离线调用 GetStudioAnnouncements 应返回非 nil 空列表，实际: %#v", list)
	}

	// 上游恢复后，未强制刷新的普通读取也应立即拿到最新公告。
	fail.Store(false)
	if feed := mgr.GetStudioAnnouncementFeed(false); len(feed.Items) != 1 || feed.Items[0].ID != "live" {
		t.Fatalf("上游恢复后未拉到最新公告: %+v", feed)
	}

	// 已有成功缓存后若强刷失败，不得覆盖缓存；force=true 返回 nil 告知调用方本次刷新失败。
	fail.Store(true)
	if feed := mgr.GetStudioAnnouncementFeed(true); feed.Items != nil {
		t.Fatalf("强刷失败应返回 nil，实际: %+v", feed)
	}
	if feed := mgr.GetStudioAnnouncementFeed(false); len(feed.Items) != 1 || feed.Items[0].ID != "live" {
		t.Fatalf("强刷失败不应覆盖已有缓存: %+v", feed)
	}
	if hits.Load() != 4 {
		t.Fatalf("请求次数异常: %d", hits.Load())
	}
}

func TestThemeManagerActivateHostThemeAutoExportsAndMarksActive(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	mgr := &thememgr.Service{
		Paths:  paths,
		Config: cfgStore,
	}

	createThemeFolder(t, paths.ThemesDir(), "local-ocean", "Local Ocean")
	res, err := mgr.ActivateHostTheme(model.ThemeSourcePack, "local-ocean", "dark")
	if err != nil {
		t.Fatalf("ActivateHostTheme failed: %v", err)
	}
	if res.PackID != "local-ocean" || res.AppliedDarkLabel == "" || res.AppliedThemeMode != "dark" {
		t.Fatalf("unexpected activate result: %+v", res)
	}

	snap := mgr.ListThemes()
	if snap.HostThemeMode != "dark" || snap.HostActiveDarkPreset != res.AppliedDarkLabel {
		t.Fatalf("expected snapshot host dark preset synced, got mode=%q dark=%q", snap.HostThemeMode, snap.HostActiveDarkPreset)
	}
	foundActivePlugin := false
	for _, p := range snap.Packs {
		if p.Source == model.ThemeSourceAntigravityPlugin && p.PackID == "local-ocean" && p.ActiveInHost && p.ActiveHostMode == "dark" {
			foundActivePlugin = true
		}
	}
	if !foundActivePlugin {
		t.Fatalf("expected installed local-ocean plugin marked active_in_host=true active_host_mode=dark")
	}
}

func TestHostThemeSelectionSurvivesRenameAndRespectsAppSwitch(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	mgr := &thememgr.Service{Paths: paths, Config: cfg}
	plugins := paths.AntigravityPluginsDir()
	const id = "antigravity-studio-4a215d63"
	dir := createThemeFolder(t, plugins, id, "Antigravity Studio")
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{"name":"`+id+`","studioUid":"yuzhiqiang1993/antigravity-studio","version":"1.2.3"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ActivateHostTheme(model.ThemeSourceAntigravityPlugin, id, "dark"); err != nil {
		t.Fatal(err)
	}
	createThemeFolder(t, plugins, "other", "Antigravity Studio")
	assertOnlyActive := func(want string) {
		t.Helper()
		var active []string
		for _, p := range mgr.ListThemes().Packs {
			if p.ActiveInHost {
				active = append(active, p.PackID)
			}
		}
		if len(active) != 1 || active[0] != want {
			t.Fatalf("active packs = %v, want only %s", active, want)
		}
	}
	assertOnlyActive(id)
	file := filepath.Join(dir, "themes", "dark.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, bytes.ReplaceAll(raw, []byte("Antigravity Studio"), []byte("小章爱划水")), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr = &thememgr.Service{Paths: paths, Config: cfg}
	assertOnlyActive(id)
	var pet thememgr.OctopusTheme
	if pet.Mode(paths) != "dark" {
		t.Fatal("主题改名后应保留对应的输入框宠物")
	}
	createThemeFolder(t, plugins, "another", "Another")
	if err := os.WriteFile(paths.AntigravityConfigFile(), []byte(`{"userSettings":{"themeMode":"dark","pluginThemeDark":{"preset":"Another"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	assertOnlyActive("another")
	if pet.Mode(paths) != "" {
		t.Fatal("在 App 内切换主题时不应沿用 Studio 上次应用的宠物")
	}

	// 删除选中的包后，失效的 ID 不能遮住宿主上仍在使用的同名预设。
	if _, err := mgr.ActivateHostTheme(model.ThemeSourceAntigravityPlugin, id, "dark"); err != nil {
		t.Fatal(err)
	}
	createThemeFolder(t, plugins, "other", "小章爱划水")
	if err := mgr.UninstallHostThemePlugin(id); err != nil {
		t.Fatal(err)
	}
	assertOnlyActive("other")
}

func TestThemeManagerCommunityLocalePatchAndLegacyPluginBackfill(t *testing.T) {
	tmp := t.TempDir()
	uid, fp, installID := themes.BuildCanonicalThemeIdentity("yuzhiqiang1993", "sakura-washi")
	srcDir := filepath.Join(tmp, "src-sakura")
	if err := os.MkdirAll(filepath.Join(srcDir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + installID + `","studioUid":"` + uid + `","studioSlug":"sakura-washi","displayName":"Sakura Washi","description":"Warm washi paper.","version":"1.0.1","author":{"name":"yuzhiqiang1993","url":"https://github.com/yuzhiqiang1993"}}`
	if err := os.WriteFile(filepath.Join(srcDir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	themeJSON := `{"id":"sakura-washi-light-` + fp + `","label":"Sakura Washi","mode":"light","seeds":{"background":"#faf5f2","foreground":"#3c2d31","primary":"#a83e58"}}`
	if err := os.WriteFile(filepath.Join(srcDir, "themes", "light.json"), []byte(themeJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(tmp, installID+".agtheme")
	if _, err := themes.PackDirectory(srcDir, archivePath); err != nil {
		t.Fatal(err)
	}
	archiveBytes, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archiveBytes)
	hashHex := hex.EncodeToString(sum[:])

	patchHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry.json":
			w.Header().Set("Content-Type", "application/json")
			// 模拟主索引仅含英文、中文拆在 i18n/zh-CN.json 的稀疏补丁场景
			_, _ = w.Write([]byte(`{
				"schema_version": 2,
				"repository": "https://github.com/yuzhiqiang1993/antigravity-themes",
				"available_locales": ["zh-CN"],
				"themes": [{
					"id": "` + installID + `",
					"uid": "` + uid + `",
					"slug": "sakura-washi",
					"legacy_id": "sakura-washi",
					"author_key": "yuzhiqiang1993",
					"name": "` + installID + `",
					"display_name": "Sakura Washi",
					"description": "Warm washi paper.",
					"version": "1.0.1",
					"author": {"name": "yuzhiqiang1993", "url": "https://github.com/yuzhiqiang1993", "github": "yuzhiqiang1993"},
					"has_light": true,
					"has_animated_wallpaper": true,
					"has_composer_pet": true,
					"published_at": "2026-12-21T12:00:00Z",
					"updated_at": "2026-12-22T01:00:00Z",
					"archive_path": "dist/` + installID + `.agtheme",
					"sha256": "` + hashHex + `",
					"variants": [{"id": "sakura-washi-light-` + fp + `", "label": "Sakura Washi", "mode": "light"}]
				}]
			}`))
		case "/i18n/zh-CN.json":
			patchHits++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"schema_version": 1,
				"locale": "zh-CN",
				"themes": {
					"` + uid + `": {
						"displayName": "樱雪和纸",
						"description": "暖白宣纸底色。",
						"labels": { "light": "樱雪和纸" }
					}
				}
			}`))
		case "/dist/" + installID + ".agtheme":
			_, _ = w.Write(archiveBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	t.Setenv(themes.EnvCommunityRegistryBaseURL, srv.URL)
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	// 放一个早期本机留存的旧版 local/sakura-washi 插件（无 i18n 字段，作者为 Antigravity Studio）
	legacyDir := filepath.Join(paths.AntigravityPluginsDir(), "sakura-washi")
	if err := os.MkdirAll(filepath.Join(legacyDir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "plugin.json"), []byte(`{"name":"sakura-washi","displayName":"樱雪和纸","description":"暖白宣纸底色。","version":"1.0.0","author":{"name":"Antigravity Studio"},"studioUid":"local/sakura-washi","studioSlug":"sakura-washi"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "themes", "light.json"), []byte(`{"id":"sakura-washi-light","label":"樱雪和纸","mode":"light","seeds":{"background":"#faf5f2","foreground":"#3c2d31","primary":"#a83e58"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := &thememgr.Service{
		Paths:         paths,
		Config:        cfgStore,
		HTTPTransport: srv.Client().Transport,
	}

	// 中文界面拉取广场应自动按需补拉 i18n/zh-CN.json 并为旧本地插件回填完整中英文 i18n
	catZH := mgr.ListCommunityThemes(true)
	if patchHits != 1 || len(catZH.Themes) != 1 || catZH.Themes[0].DisplayName != "樱雪和纸" {
		t.Fatalf("expected sparse locale patch applied, patchHits=%d themes=%+v", patchHits, catZH.Themes)
	}
	if !catZH.Themes[0].InstalledInApp || !catZH.Themes[0].HasUpdate {
		t.Fatalf("expected legacy local/sakura-washi matched as installed v1.0.0 with update to v1.0.1, got %+v", catZH.Themes[0])
	}

	// 切换为英文后，旧插件不依赖任何硬编码映射也应切换为英文名与英文简介
	if err := cfgStore.Update(func(c *model.AppConfig) error {
		c.Language = "en-US"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	snapEN := mgr.ListThemes()
	foundSakuraEN := false
	for _, p := range snapEN.Packs {
		if p.Source == model.ThemeSourceAntigravityPlugin && p.PackID == "sakura-washi" {
			foundSakuraEN = p.DisplayName == "Sakura Washi" && p.Description == "Warm washi paper."
		}
	}
	if !foundSakuraEN {
		t.Fatalf("expected backfilled legacy sakura-washi to render in English after switching language, got %+v", snapEN.Packs)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func packThemeArchiveVersion(t *testing.T, authorKey, slug, version string) (uid, id string, raw []byte, hash string) {
	t.Helper()
	uid, fp, id := themes.BuildCanonicalThemeIdentity(authorKey, slug)
	dir := filepath.Join(t.TempDir(), id+"-"+version)
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + id + `","studioUid":"` + uid + `","studioSlug":"` + slug + `","displayName":"` + slug + `","version":"` + version + `"}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	theme := `{"id":"` + slug + `-light-` + fp + `","label":"` + slug + `","mode":"light","seeds":{"background":"#ffffff","foreground":"#111111","primary":"#0284c7"}}`
	if err := os.WriteFile(filepath.Join(dir, "themes", "light.json"), []byte(theme), 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(t.TempDir(), id+"-"+version+".agtheme")
	if _, err := themes.PackDirectory(dir, archivePath); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return uid, id, raw, hex.EncodeToString(sum[:])
}

func TestThemeManagerBatchUpdateNoStaleCDNDowngrade(t *testing.T) {
	sakuraUID, sakuraID, sakuraV1, sakuraH1 := packThemeArchiveVersion(t, "yuzhiqiang1993", "sakura-washi", "1.0.1")
	_, _, sakuraV2, sakuraH2 := packThemeArchiveVersion(t, "yuzhiqiang1993", "sakura-washi", "1.1.0")
	latteUID, latteID, latteV1, latteH1 := packThemeArchiveVersion(t, "yuzhiqiang1993", "latte-cloud", "1.0.1")
	_, _, latteV2, latteH2 := packThemeArchiveVersion(t, "yuzhiqiang1993", "latte-cloud", "1.1.0")

	buildRegistry := func(genAt, verSakura, hashSakura, verLatte, hashLatte string) []byte {
		return []byte(`{
			"schema_version": 2,
			"generated_at": "` + genAt + `",
			"repository": "https://github.com/yuzhiqiang1993/antigravity-themes",
			"themes": [
				{
					"id": "` + sakuraID + `", "uid": "` + sakuraUID + `", "slug": "sakura-washi",
					"author_key": "yuzhiqiang1993", "name": "` + sakuraID + `", "display_name": "Sakura Washi",
					"version": "` + verSakura + `", "has_light": true,
					"archive_path": "dist/` + sakuraID + `.agtheme", "sha256": "` + hashSakura + `",
					"variants": [{"id": "sakura-light", "label": "Sakura Washi", "mode": "light"}]
				},
				{
					"id": "` + latteID + `", "uid": "` + latteUID + `", "slug": "latte-cloud",
					"author_key": "yuzhiqiang1993", "name": "` + latteID + `", "display_name": "Latte Cloud",
					"version": "` + verLatte + `", "has_light": true,
					"archive_path": "dist/` + latteID + `.agtheme", "sha256": "` + hashLatte + `",
					"variants": [{"id": "latte-light", "label": "Latte Cloud", "mode": "light"}]
				}
			]
		}`)
	}

	cdnBase := "https://cdn.jsdelivr.net/gh/batchtest/themes@main"
	rawBase := "https://raw.githubusercontent.com/batchtest/themes/main"
	apiBase := "https://studio-stats.local"
	t.Setenv(themes.EnvCommunityRegistryBaseURL, cdnBase+","+rawBase)
	t.Setenv(themes.EnvStudioAPIBaseURL, apiBase)

	rawDown := false
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "studio-stats.local":
			switch r.URL.Path {
			case "/api/v1/themes/stats":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"themes":{}}`)), Header: make(http.Header)}, nil
			case "/api/v1/themes/install":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"counted":true,"installs":99}`)), Header: make(http.Header)}, nil
			}
		case "cdn.jsdelivr.net":
			switch r.URL.Path {
			case "/gh/batchtest/themes@main/registry.json":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(buildRegistry("2026-12-21T01:25:34Z", "1.0.1", sakuraH1, "1.0.1", latteH1))), Header: make(http.Header)}, nil
			case "/gh/batchtest/themes@main/dist/" + sakuraID + ".agtheme":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(sakuraV1)), Header: make(http.Header)}, nil
			case "/gh/batchtest/themes@main/dist/" + latteID + ".agtheme":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(latteV1)), Header: make(http.Header)}, nil
			}
		case "raw.githubusercontent.com":
			if rawDown {
				return nil, errors.New("raw down")
			}
			switch r.URL.Path {
			case "/batchtest/themes/main/registry.json":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(buildRegistry("2026-12-21T02:38:11Z", "1.1.0", sakuraH2, "1.1.0", latteH2))), Header: make(http.Header)}, nil
			case "/batchtest/themes/main/dist/" + sakuraID + ".agtheme":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(sakuraV2)), Header: make(http.Header)}, nil
			case "/batchtest/themes/main/dist/" + latteID + ".agtheme":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(latteV2)), Header: make(http.Header)}, nil
			}
		}
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(bytes.NewReader(nil)), Header: make(http.Header)}, nil
	})

	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	// 先把两套旧版 1.0.1 装到本机插件目录
	tmpV1Sakura := filepath.Join(t.TempDir(), "s1.agtheme")
	tmpV1Latte := filepath.Join(t.TempDir(), "l1.agtheme")
	if err := os.WriteFile(tmpV1Sakura, sakuraV1, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmpV1Latte, latteV1, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := themes.InstallHostThemePluginWithIdentity(tmpV1Sakura, paths.AntigravityPluginsDir(), sakuraID, sakuraUID, "sakura-washi"); err != nil {
		t.Fatal(err)
	}
	if _, err := themes.InstallHostThemePluginWithIdentity(tmpV1Latte, paths.AntigravityPluginsDir(), latteID, latteUID, "latte-cloud"); err != nil {
		t.Fatal(err)
	}

	mgr := &thememgr.Service{
		Paths:         paths,
		Config:        cfgStore,
		HTTPTransport: transport,
	}

	before := mgr.ListCommunityThemes(true)
	if len(before.Themes) != 2 || !before.Themes[0].HasUpdate || !before.Themes[1].HasUpdate {
		t.Fatalf("expected both themes to report update 1.0.1 -> 1.1.0, got %+v", before.Themes)
	}

	// 连续批量更新两个主题：第 1 个安装上报后不得清空索引缓存导致第 2 个回退到 CDN 旧版
	if _, err := mgr.InstallCommunityTheme(sakuraUID); err != nil {
		t.Fatalf("install sakura failed: %v", err)
	}
	if _, err := mgr.InstallCommunityTheme(latteUID); err != nil {
		t.Fatalf("install latte failed: %v", err)
	}

	after := mgr.ListCommunityThemes(false)
	for _, item := range after.Themes {
		if item.InstalledVersion != "1.1.0" || item.HasUpdate {
			t.Fatalf("expected %s upgraded to 1.1.0 without pending update, got %+v", item.ID, item)
		}
		if item.Downloads < 99 {
			t.Fatalf("expected in-place install count updated to 99, got %+v", item)
		}
	}

	// 即使源站暂时不可达导致强刷拿到滞后 CDN，也不得用更旧的 generated_at 倒灌覆盖内存缓存
	rawDown = true
	staleAttempt := mgr.ListCommunityThemes(true)
	if len(staleAttempt.Themes) != 2 || staleAttempt.Themes[0].Version != "1.1.0" || staleAttempt.Themes[1].Version != "1.1.0" {
		t.Fatalf("expected monotonic cache guard to reject older CDN snapshot, got %+v", staleAttempt.Themes)
	}

	// 切换到只有滞后旧版（1.0.1）的新源键时，对本机已装的 1.1.0 必须拒绝静默降级覆盖
	t.Setenv(themes.EnvCommunityRegistryBaseURL, "https://cdn.jsdelivr.net/gh/batchtest/themes@main")
	if _, err := mgr.InstallCommunityTheme(latteUID); err == nil {
		t.Fatalf("expected downgrade from installed 1.1.0 to stale 1.0.1 to be rejected")
	}
}

func TestInstallHostThemeFromPathLocalizesBeforeActivate(t *testing.T) {
	t.Setenv("LANG", "zh_CN.UTF-8")
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.Language = "zh-CN"
		cfg.HostExperiments.Enabled = true
		cfg.HostExperiments.Overrides = map[string]bool{"enable-i18n": true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	srcDir := filepath.Join(t.TempDir(), "dev-evolution")
	if err := os.MkdirAll(filepath.Join(srcDir, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srcDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	miniSVG := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="#16181d"/></svg>`
	for _, f := range []string{"home-dark.en.svg", "home-dark.svg"} {
		if err := os.WriteFile(filepath.Join(srcDir, "assets", f), []byte(miniSVG), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{
		"name": "dev-evolution",
		"displayName": "Dev Evolution",
		"version": "1.0.9",
		"i18n": {
			"en": {"displayName": "Dev Evolution", "labels": {"light": "Dev Evolution", "dark": "Dev Evolution"}, "wallpapers": {"dark": {"home": "assets/home-dark.en.svg"}}},
			"zh-CN": {"displayName": "码农进化论", "labels": {"light": "码农进化论", "dark": "码农进化论"}, "wallpapers": {"dark": {"home": "assets/home-dark.svg"}}}
		}
	}`
	darkTheme := `{"id":"dev-evolution-dark","label":"Dev Evolution","mode":"dark","seeds":{"background":"#1f232a","foreground":"#c2c7cf","primary":"#6eb3a6"},"wallpapers":{"home":{"src":"assets/home-dark.en.svg","rendering":"auto","opacity":1}}}`
	if err := os.WriteFile(filepath.Join(srcDir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "themes", "dark.json"), []byte(darkTheme), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := &thememgr.Service{
		Paths:  paths,
		Config: cfgStore,
	}
	installed, err := mgr.InstallHostThemeFromPath(srcDir)
	if err != nil {
		t.Fatalf("InstallHostThemeFromPath failed: %v", err)
	}
	activated, err := mgr.ActivateHostTheme(model.ThemeSourceAntigravityPlugin, installed.PackID, "dark")
	if err != nil {
		t.Fatalf("ActivateHostTheme failed: %v", err)
	}
	if activated.AppliedDarkLabel != "码农进化论" {
		t.Fatalf("expected localized dark preset label 码农进化论, got %q", activated.AppliedDarkLabel)
	}
	state := themes.ReadHostActiveThemeState(paths.AntigravityConfigFile())
	if state.ActiveDarkPreset != "码农进化论" {
		t.Fatalf("expected config.json pluginThemeDark.preset to match localized label 码农进化论, got %q", state.ActiveDarkPreset)
	}

	// Studio 切到英文后同步：壁纸、磁盘 label 与 config.json 激活预设名应全部随 Studio 切回英文
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.Language = "en-US"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	mgr.SyncInstalledHostThemeLabels()
	stateEN := themes.ReadHostActiveThemeState(paths.AntigravityConfigFile())
	if stateEN.ActiveDarkPreset != "Dev Evolution" {
		t.Fatalf("expected config.json preset synced to Dev Evolution after Studio switched to en-US, got %q", stateEN.ActiveDarkPreset)
	}
	enPack, err := themes.LoadEditableDirectory(filepath.Join(paths.AntigravityPluginsDir(), installed.PackID), model.ThemeSourceAntigravityPlugin, installed.PackID)
	if err != nil || len(enPack.Variants) != 1 || enPack.Variants[0].Wallpapers.Home == nil || enPack.Variants[0].Wallpapers.Home.Src != "assets/home-dark.en.svg" {
		t.Fatalf("expected dark home wallpaper synced to assets/home-dark.en.svg, got %+v err=%v", enPack.Variants, err)
	}
}

func TestCommunityThemesSingleflightCoalescesConcurrentRefresh(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/registry.json" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		time.Sleep(45 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"schema_version": 2,
			"generated_at": "2026-12-22T12:00:00Z",
			"themes": [{
				"id": "fast-theme",
				"uid": "alice/fast-theme",
				"name": "fast-theme",
				"display_name": "Fast Theme",
				"version": "1.0.0",
				"has_light": true,
				"archive_path": "dist/fast-theme.agtheme",
				"sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				"variants": [{"id": "fast-light", "label": "Fast Theme", "mode": "light"}]
			}]
		}`))
	}))
	defer srv.Close()

	t.Setenv(themes.EnvCommunityRegistryBaseURL, srv.URL)
	t.Setenv(themes.EnvStudioAPIBaseURL, "off")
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

	var wg sync.WaitGroup
	results := make([]model.CommunityThemeCatalog, 2)
	for i := range results {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx] = mgr.ListCommunityThemes(true)
		}(i)
	}
	wg.Wait()

	if got := hits.Load(); got != 1 {
		t.Fatalf("expected concurrent force refreshes to coalesce into 1 upstream fetch, got %d", got)
	}
	for i, cat := range results {
		if len(cat.Themes) != 1 || cat.Themes[0].ID != "fast-theme" {
			t.Fatalf("unexpected concurrent result[%d]: %+v", i, cat)
		}
	}
}

func TestOctopusThemeResolveSyncsHostContrastOpacity(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	srcDir := t.TempDir()
	for _, sub := range []string{"themes", "assets"} {
		if err := os.MkdirAll(filepath.Join(srcDir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(srcDir, "assets", "chat.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100%" height="100%"><style>:root{--ag-col-half:384px}</style></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "plugin.json"), []byte(`{"name":"contrast-pack","displayName":"Contrast Pack","version":"1.0.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	themeJSON := `{"id":"cp-light","label":"Contrast Pack","mode":"light","seeds":{"background":"#ffffff","foreground":"#1a1d24","primary":"#2e6be6"},"wallpapers":{"chat":{"src":"assets/chat.svg","rendering":"auto","opacity":0.8,"opacityDefault":0.8,"opacityStrong":1}}}`
	if err := os.WriteFile(filepath.Join(srcDir, "themes", "light.json"), []byte(themeJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	cfgPath := paths.AntigravityConfigFile()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"themeMode":"THEME_MODE_LIGHT","contrast":"CONTRAST_LEVEL_DEFAULT","conversationWidth":"CONVERSATION_WIDTH_DEFAULT"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := &thememgr.Service{Paths: paths, Config: cfgStore}
	installed, err := mgr.InstallHostThemeFromPath(srcDir)
	if err != nil {
		t.Fatalf("InstallHostThemeFromPath failed: %v", err)
	}

	checkState := func(wantOpacity float64, wantColHalf string) {
		t.Helper()
		pack, err := themes.LoadEditableDirectory(installed.Directory, model.ThemeSourceAntigravityPlugin, installed.PackID)
		if err != nil || len(pack.Variants) != 1 || pack.Variants[0].Wallpapers.Chat == nil {
			t.Fatalf("LoadEditableDirectory failed: %+v err=%v", pack.Variants, err)
		}
		if got := pack.Variants[0].Wallpapers.Chat.Opacity; got != wantOpacity {
			t.Fatalf("expected chat opacity=%v, got %v", wantOpacity, got)
		}
		svgBytes, err := os.ReadFile(filepath.Join(installed.Directory, "assets", "chat.svg"))
		if err != nil || !strings.Contains(string(svgBytes), wantColHalf) {
			t.Fatalf("expected chat.svg to contain %q, got %s err=%v", wantColHalf, string(svgBytes), err)
		}
	}

	var octopus thememgr.OctopusTheme
	octopus.Resolve(paths, "")
	checkState(0.8, "--ag-col-half:384px")

	// 模拟宿主切换为「增强」对比度 + 「宽」对话宽度
	time.Sleep(15 * time.Millisecond)
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"themeMode":"THEME_MODE_LIGHT","contrast":"CONTRAST_LEVEL_STRONG","conversationWidth":"CONVERSATION_WIDTH_WIDE"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	octopus.Resolve(paths, "")
	checkState(1.0, "--ag-col-half:512px")

	// 模拟宿主切回「默认」对比度 + 「常规」对话宽度
	time.Sleep(15 * time.Millisecond)
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"themeMode":"THEME_MODE_LIGHT","contrast":"CONTRAST_LEVEL_DEFAULT","conversationWidth":"CONVERSATION_WIDTH_DEFAULT"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	octopus.Resolve(paths, "")
	checkState(0.8, "--ag-col-half:384px")
}

func TestCommunityCoversReuseAndUpdate(t *testing.T) {
	var version, hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry.json":
			hash := strings.Repeat("a", 64)
			if version.Load() != 0 {
				hash = strings.Repeat("b", 64)
			}
			_, _ = w.Write([]byte(`{"schema_version":2,"themes":[
				{"id":"dawn","name":"dawn","has_wallpaper":true,"cover_path":"dawn.svg","archive_path":"dawn.agtheme","sha256":"` + hash + `"},
				{"id":"dusk","name":"dusk","has_wallpaper":true,"cover_path":"dusk.svg","archive_path":"dusk.agtheme","sha256":"` + strings.Repeat("c", 64) + `"}]}`))
		case "/dawn.svg", "/dusk.svg":
			hits.Add(1)
			if version.Load() == 2 {
				t.Error("离线目录不应下载已缓存的封面")
			}
			fill := "red"
			if r.URL.Path == "/dawn.svg" && version.Load() == 1 {
				fill = "blue"
			}
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><rect fill="` + fill + `" width="20" height="20"/></svg>`))
		default:
			t.Errorf("浏览封面不应请求 %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv(themes.EnvCommunityRegistryBaseURL, srv.URL)
	t.Setenv(themes.EnvStudioAPIBaseURL, "off")
	mgr := &thememgr.Service{Paths: store.NewAppDataPaths(t.TempDir()), HTTPTransport: srv.Client().Transport}
	read := func(cat model.CommunityThemeCatalog) []string {
		t.Helper()
		if len(cat.Themes) != 2 {
			t.Fatalf("目录错误 %v", cat.Error)
		}
		var pics []string
		for _, it := range cat.Themes {
			data, err := mgr.CommunityThemeCover(t.Context(), it.ID, it.SHA256)
			if err != nil || !strings.HasPrefix(data, "data:image/svg+xml;base64,") {
				t.Fatalf("加载封面失败 %v", err)
			}
			pics = append(pics, data)
		}
		return pics
	}
	first := read(mgr.ListCommunityThemes(false))
	read(mgr.ListCommunityThemes(true))
	if hits.Load() != 2 {
		t.Fatalf("刷新未变化的目录不应重下封面：%d", hits.Load())
	}
	version.Store(1)
	cat := mgr.ListCommunityThemes(true)
	next := read(cat)
	if hits.Load() != 3 || first[0] == next[0] || first[1] != next[1] {
		t.Fatalf("只应更新已变化的封面：%d", hits.Load())
	}
	version.Store(2)
	for i := range cat.Themes {
		cat.Themes[i].CoverURL = ""
	}
	read(cat)
	if hits.Load() != 3 {
		t.Fatalf("离线复用失败：%d", hits.Load())
	}
}
