package themes_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
		{"relative_host", `<svg xmlns="http://www.w3.org/2000/svg"><image href="//evil.example/x.png"/></svg>`},
		{"fake_bitmap", `<svg xmlns="http://www.w3.org/2000/svg"><image href="data:image/webp;base64,AAAA//AA"/></svg>`},
		{"bad_data", `<svg xmlns="http://www.w3.org/2000/svg"><image href="data:image/png;base64,iVBORw0KGgo//https://evil.example"/></svg>`},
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
	const embedded = `<svg xmlns="http://www.w3.org/2000/svg"><image href="data:image/webp;base64,UklGRiQAAABXRUJQVlA4TBcAAAAvf8ATEAfQrZIUtLRhABLC//1SRP9TfwA="/></svg>`
	if err := themes.ValidateSVGBytes([]byte(embedded)); err != nil {
		t.Fatalf("合法内嵌位图的 Base64 被误判为外链: %v", err)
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

func TestOversizedThemeDirectoryIsNotInstalled(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	writeSampleThemePack(t, src)
	if err := os.Truncate(filepath.Join(src, "plugin.json"), themes.MaxArchiveTotalBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := themes.InstallFromPath(src, dest); err == nil || !strings.Contains(err.Error(), "总大小") {
		t.Fatalf("应在读取时拒绝超限文件，得到 %v", err)
	}
	if files, err := os.ReadDir(dest); err != nil || len(files) != 0 {
		t.Fatalf("导入失败留下了文件 %v (%v)", files, err)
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

	packs, warnings := themes.ScanRoot(studioThemesRoot, model.ThemeSourcePack)
	if len(warnings) != 0 || len(packs) != 1 || !packs[0].HasDark || !packs[0].HasLight || !packs[0].HasWallpaper || packs[0].CoverDataURL == "" {
		t.Fatalf("unexpected installed themes: %+v, warnings=%v", packs, warnings)
	}
	for _, variant := range packs[0].Themes {
		if themes.IsReservedAntigravityLabel(variant.Label, variant.Mode) {
			t.Fatalf("variant %q collides with reserved Antigravity label", variant.Label)
		}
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
	if report := themes.ValidateDirectory(exported.TargetDir); !report.Valid || report.ThemeCount != 2 {
		t.Fatalf("exported directory invalid: %+v", report)
	}
	if _, err := os.Stat(filepath.Join(exported.TargetDir, "plugin.json")); err != nil {
		t.Fatalf("expected plugin.json in exported dir: %v", err)
	}
}

func TestThemeExportRejectsConflictingPlugins(t *testing.T) {
	const id = "ocean"
	source := filepath.Join(t.TempDir(), id)
	writeSampleThemePack(t, source)
	manifest := []byte(`{"name":"ocean","studioUid":"alice/ocean","version":"1.1.0"}`)
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, uid    string
		mixed, allow bool
	}{
		{"mixed plugin", "alice/ocean", true, false},
		{"different author", "bob/ocean", false, false},
		{"unknown origin", "", false, false},
		{"same origin", "alice/ocean", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, id)
			writeSampleThemePack(t, target)
			file := filepath.Join(target, "plugin.json")
			before := []byte(`{"name":"ocean","studioUid":"` + tc.uid + `","version":"1.0.0"}`)
			if err := os.WriteFile(file, before, 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.mixed {
				if err := os.Mkdir(filepath.Join(target, "skills"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			res, err := themes.ExportPackToDirectory(source, root, id)
			if (err == nil) != tc.allow || res.Overwritten != tc.allow {
				t.Errorf("unexpected overwrite=%v, err=%v", res.Overwritten, err)
			}
			want := before
			if tc.allow {
				want = manifest
			}
			if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, want) {
				t.Error("导出后目标清单不符")
			}
			if tc.mixed {
				if _, err := os.Stat(filepath.Join(target, "skills")); err != nil {
					t.Fatal("原有功能插件被覆盖")
				}
			}
		})
	}
}

func TestNewHostDraftCannotReplacePersonalTheme(t *testing.T) {
	root := t.TempDir()
	const id = "personal-blue"
	dir := filepath.Join(root, id)
	writeSampleThemePack(t, dir)
	before := []byte(`{"name":"personal-blue","studioUid":"local/personal-blue"}`)
	file := filepath.Join(dir, "plugin.json")
	if err := os.WriteFile(file, before, 0o600); err != nil {
		t.Fatal(err)
	}
	pack, err := themes.LoadEditableDirectory(dir, model.ThemeSourceAntigravityPlugin, id)
	if err != nil {
		t.Fatal(err)
	}
	original := map[string][]byte{"plugin.json": before, "assets/bg.svg": []byte(validMinimalSVG)}
	for _, name := range []string{"themes/light.json", "themes/dark.json"} {
		original[name], err = os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
	}
	req := model.SaveThemePackDraftRequest{Target: pack.Source, PackID: id, Manifest: pack.Manifest, Variants: pack.Variants}
	req.Manifest.DisplayName = "新配色"
	if _, err := themes.SaveDraftPack(root, "", req); err == nil {
		t.Error("新建主题不应覆盖手填目录中已有的个人主题")
	}
	req.SourceType, req.SourcePackID = pack.Source, pack.PackID
	other := filepath.Join(t.TempDir(), id)
	writeSampleThemePack(t, other)
	if _, err := themes.SaveDraftPack(root, other, req); err == nil {
		t.Error("其他目录的同名主题不应覆盖已有个人主题")
	}
	for name, want := range original {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !bytes.Equal(got, want) {
			t.Errorf("冲突后 %s 发生了变化", name)
		}
	}
	if _, err := themes.SaveDraftPack(root, dir, req); err != nil {
		t.Fatalf("原地编辑个人主题应成功: %v", err)
	}
	if got, err := themes.LoadEditableDirectory(dir, pack.Source, id); err != nil || got.Manifest.DisplayName != "新配色" {
		t.Fatalf("未保留编辑结果: %v", err)
	}
}

func TestStudioCommunityUpgradeOnlyReplacesSameOrigin(t *testing.T) {
	const slug = "antigravity-studio"
	uid, _, id := themes.BuildCanonicalThemeIdentity("yuzhiqiang1993", slug)
	if id != "antigravity-studio-4a215d63" {
		t.Fatalf("unexpected Studio install ID %q", id)
	}
	src := filepath.Join(t.TempDir(), id)
	writeSampleThemePack(t, src)
	manifest := `{"name":"` + id + `","studioUid":"` + uid + `","displayName":"Antigravity Studio","version":"1.0.1"}`
	if err := os.WriteFile(filepath.Join(src, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	archive, err := themes.PackDirectory(src, filepath.Join(t.TempDir(), id+".agtheme"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(archive.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	rec := themes.CommunityRegistryRecord{Item: model.CommunityThemeItem{
		ID: id, UID: uid, LegacyID: slug, Slug: slug, AuthorKey: "yuzhiqiang1993", AuthorName: "yuzhiqiang1993",
		ArchiveURL: srv.URL + "/" + id + ".agtheme", SHA256: hex.EncodeToString(digest[:]),
	}}
	install := func(dir string) error {
		_, err := themes.DownloadAndInstallCommunityTheme(t.Context(), srv.Client().Transport, dir, rec, "en")
		return err
	}
	for _, tc := range []struct {
		name, metadata string
		match          bool
	}{
		{"legacy", `"author":{"name":"Antigravity Studio"}`, true},
		{"official", `"studioUid":"` + uid + `"`, true},
		{"local", `"studioUid":"local/antigravity-studio","author":{"name":"Antigravity Studio"}`, true},
		{"unknown", `"author":""`, false},
		{"other-author", `"author":"Another Author"`, false},
		{"other-account", `"author":{"name":"Antigravity Studio","url":"https://github.com/someone"}`, false},
		{"other-uid", `"author":"Antigravity Studio","studioUid":"other/antigravity-studio"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			legacy := filepath.Join(root, slug)
			writeSampleThemePack(t, legacy)
			old := `{"name":"antigravity-studio","displayName":"Antigravity Studio",` + tc.metadata + `}`
			file := filepath.Join(legacy, "plugin.json")
			if err := os.WriteFile(file, []byte(old), 0o600); err != nil {
				t.Fatal(err)
			}
			packs, warnings := themes.ScanRoot(root, model.ThemeSourceAntigravityPlugin)
			if len(packs) != 1 {
				t.Fatalf("expected one legacy plugin, got %d, warnings=%v", len(packs), warnings)
			}
			if _, ok := themes.FindInstalledCommunityPack(rec.Item, nil, map[string]model.ThemePackSummary{slug: packs[0]}); ok != tc.match {
				t.Fatalf("unexpected legacy match: %v", ok)
			}
			if err := install(root); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(file)
			if (tc.match && !os.IsNotExist(err)) || (!tc.match && string(raw) != old) {
				t.Fatalf("unexpected legacy plugin after upgrade: %s, err=%v", raw, err)
			}
			if got, ok := themes.FindStudioPluginID(root); !ok || got != id {
				t.Fatalf("expected community Studio plugin, got %q", got)
			}
		})
	}
	root := t.TempDir()
	writeSampleThemePack(t, filepath.Join(root, id))
	if err := install(root); err == nil {
		t.Fatal("overwrote an unrelated plugin in the destination directory")
	}
}

func TestEditableDraftSaveAndDirectoryWatch(t *testing.T) {
	src := filepath.Join(t.TempDir(), "tokyo-aurora")
	writeSampleThemePack(t, src)
	editable, err := themes.LoadEditableDirectory(src, model.ThemeSourcePack, "tokyo-aurora")
	if err != nil {
		t.Fatalf("LoadEditableDirectory failed: %v", err)
	}
	if editable.ReadOnly || len(editable.Variants) != 2 || editable.WallpaperURLs["assets/bg.svg"] == "" {
		t.Fatalf("unexpected editable pack: readOnly=%v variants=%d urls=%d", editable.ReadOnly, len(editable.Variants), len(editable.WallpaperURLs))
	}

	localSVG := filepath.Join(t.TempDir(), "custom-chat.svg")
	if err := os.WriteFile(localSVG, []byte(validMinimalSVG), 0o600); err != nil {
		t.Fatal(err)
	}
	picked, err := themes.ReadLocalWallpaperPreview(localSVG)
	if err != nil || !strings.HasPrefix(picked.DataURL, "data:image/svg+xml;base64,") {
		t.Fatalf("ReadLocalWallpaperPreview failed: %+v err=%v", picked, err)
	}

	draftVariant := editable.Variants[0]
	draftVariant.ID = "studio-remix-dark"
	draftVariant.Label = "Studio Remix"
	draftVariant.Wallpapers.Chat = &model.ThemeWallpaperSpec{Src: "assets/chat-bg.svg", Rendering: "auto", Opacity: 0.5}
	draftVariant.Wallpapers.ChatColumn = &model.ThemeWallpaperSpec{Src: "assets/processed-col.svg", Rendering: "auto", Opacity: 0.85}

	destRoot := filepath.Join(t.TempDir(), "themes")
	saved, err := themes.SaveDraftPack(destRoot, src, model.SaveThemePackDraftRequest{
		PackID:              "studio-remix",
		SourcePackID:        editable.PackID,
		SourceType:          editable.Source,
		Manifest:            model.ThemePackManifest{Name: "studio-remix", DisplayName: "Studio Remix", Version: "1.0.0"},
		Variants:            []model.EditableThemeVariant{draftVariant},
		LocalWallpaperFiles: map[string]string{"assets/chat-bg.svg": localSVG},
		InlineWallpapers:    map[string]string{"assets/processed-col.svg": picked.DataURL},
	})
	if err != nil {
		t.Fatalf("SaveDraftPack failed: %v", err)
	}
	if report := themes.ValidateDirectory(saved.Directory); !report.Valid {
		t.Fatalf("saved draft directory failed validation: %+v", report)
	}
	remix, err := themes.LoadEditableDirectory(saved.Directory, saved.Source, saved.PackID)
	if err != nil || len(remix.WallpaperURLs) != 3 {
		t.Fatalf("expected copied, local and inline wallpapers: %v, %v", remix.WallpaperURLs, err)
	}
	if _, err := themes.SaveDraftPack(destRoot, "", model.SaveThemePackDraftRequest{
		PackID: "old-wallpaper", Variants: []model.EditableThemeVariant{draftVariant},
		PresetWallpapers: map[string]string{"assets/bg.svg": "antigravity-studio/assets/bg.svg"},
	}); err == nil {
		t.Fatal("expected retired preset wallpaper reference to be rejected")
	}
	// 验证内联壁纸拒绝伪造魔数的非法图片载荷
	if _, badErr := themes.SaveDraftPack(destRoot, "", model.SaveThemePackDraftRequest{
		PackID:           "bad-inline",
		Manifest:         model.ThemePackManifest{Name: "bad-inline", DisplayName: "Bad Inline"},
		Variants:         []model.EditableThemeVariant{draftVariant},
		InlineWallpapers: map[string]string{"assets/bad.webp": "data:image/webp;base64,bm90LWEtd2VicA=="},
	}); badErr == nil {
		t.Fatalf("expected invalid inline webp magic bytes to be rejected")
	}

	// 验证纯主题插件安全安装与卸载，同时保护含 skills/ 的功能插件不被误删
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	installedPlugin, err := themes.InstallHostThemePlugin(saved.Directory, pluginsDir)
	if err != nil || !themes.IsPureThemePluginDir(installedPlugin.Directory) {
		t.Fatalf("InstallHostThemePlugin failed: %+v err=%v", installedPlugin, err)
	}
	if err := themes.UninstallPureThemePlugin(pluginsDir, installedPlugin.PackID); err != nil {
		t.Fatalf("UninstallPureThemePlugin failed: %v", err)
	}
	mixedDir := filepath.Join(pluginsDir, "mixed-plugin")
	writeSampleThemePack(t, mixedDir)
	if err := os.MkdirAll(filepath.Join(mixedDir, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	if themes.IsPureThemePluginDir(mixedDir) {
		t.Fatalf("expected mixed plugin with skills/ not to be treated as pure theme plugin")
	}
	if err := themes.UninstallPureThemePlugin(pluginsDir, "mixed-plugin"); err == nil {
		t.Fatalf("expected UninstallPureThemePlugin to reject mixed plugin")
	}
}

func TestStudioLanguageThemeSupport(t *testing.T) {
	for _, tag := range append(model.StudioLanguages(), "id-ID", "vi_VN.UTF-8") {
		locale := themes.NormalizeLocaleTag(tag)
		if locale == "" || (locale == "en" && tag != "en-US") {
			t.Errorf("no theme support for %s", tag)
		}
	}
}

func TestHostLocalePresetLabelExportAndSync(t *testing.T) {
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	latteDir := filepath.Join(pluginsDir, "latte-cloud")
	if err := os.MkdirAll(filepath.Join(latteDir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(latteDir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	sampleSVG := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="#fff"/></svg>`
	for _, name := range []string{"home.auto.svg", "home.en.svg", "home.zh.svg", "custom.svg"} {
		if err := os.WriteFile(filepath.Join(latteDir, "assets", name), []byte(sampleSVG), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	manifestJSON := `{
		"name": "latte-cloud",
		"displayName": "Latte Cloud",
		"i18n": {
			"en": {
				"displayName": "Latte Cloud",
				"description": "Soft misty grey palette.",
				"labels": { "light": "Latte Cloud" },
				"wallpapers": { "light": { "home": "assets/home.en.svg" } }
			},
			"zh-CN": {
				"displayName": "拿铁云窗",
				"description": "柔和的雾灰配色。",
				"labels": { "light": "拿铁云窗" },
				"wallpapers": { "light": { "home": "assets/home.zh.svg" } }
			},
			"ja": {
				"displayName": "ラテクラウド",
				"labels": { "light": "ラテクラウド" }
			},
			"tlh": {
				"displayName": "Unsupported"
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(latteDir, "plugin.json"), []byte(manifestJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	// 初始模拟纯手动解压安装后的默认 *.auto.svg 壁纸，验证 Studio 同步时能平滑接管为单语壁纸
	if err := os.WriteFile(filepath.Join(latteDir, "themes", "light.json"), []byte(`{"id":"latte-cloud-light","label":"Latte Cloud","mode":"light","seeds":{"background":"#eff1f5","foreground":"#383b52","primary":"#4f5bd5"},"wallpapers":{"home":{"src":"assets/home.auto.svg","rendering":"auto","opacity":1}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// 验证主题语言白名单：ja 应被保留，未列白名单的 tlh 应被自动忽略并产生警告
	report := themes.ValidateDirectory(latteDir)
	if !report.Valid || len(report.Manifest.I18n) != 3 {
		t.Fatalf("expected valid pack with en/zh-CN/ja i18n retained, got valid=%v i18n=%+v warnings=%v", report.Valid, report.Manifest.I18n, report.Warnings)
	}
	if _, hasJA := report.Manifest.I18n["ja"]; !hasJA {
		t.Fatalf("expected supported locale ja to be retained")
	}
	if _, hasTLH := report.Manifest.I18n["tlh"]; hasTLH {
		t.Fatalf("expected unsupported locale tlh to be filtered out")
	}

	// 同步已安装主题到中文宿主语言（同时切换 label 与本地化壁纸，并保留完整多语言字典）
	updatedZH, err := themes.SyncInstalledHostLabels(pluginsDir, "zh-CN")
	if err != nil || updatedZH != 1 {
		t.Fatalf("expected 1 plugin synced to ZH, got updated=%d err=%v", updatedZH, err)
	}
	zhPack, err := themes.LoadEditableDirectory(latteDir, model.ThemeSourceAntigravityPlugin, "latte-cloud")
	if err != nil || len(zhPack.Variants) != 1 || zhPack.Variants[0].Label != "拿铁云窗" {
		t.Fatalf("expected zh label 拿铁云窗, got %+v err=%v", zhPack.Variants, err)
	}
	if zhPack.Variants[0].Wallpapers.Home == nil || zhPack.Variants[0].Wallpapers.Home.Src != "assets/home.zh.svg" {
		t.Fatalf("expected localized zh home wallpaper assets/home.zh.svg, got %+v", zhPack.Variants[0].Wallpapers)
	}
	if len(zhPack.Manifest.I18n) != 3 || zhPack.Manifest.I18n["zh-CN"].DisplayName != "拿铁云窗" || zhPack.Manifest.I18n["en"].DisplayName != "Latte Cloud" || zhPack.Manifest.I18n["ja"].DisplayName != "ラテクラウド" {
		t.Fatalf("expected persisted en/zh-CN/ja i18n map in plugin.json, got %+v", zhPack.Manifest.I18n)
	}

	// 切到日文（无日文壁纸）应切换日文 label 并按回退链切回英文壁纸
	updatedJA, err := themes.SyncInstalledHostLabels(pluginsDir, "ja")
	if err != nil || updatedJA != 1 {
		t.Fatalf("expected 1 plugin synced to JA, got updated=%d err=%v", updatedJA, err)
	}
	jaPack, err := themes.LoadEditableDirectory(latteDir, model.ThemeSourceAntigravityPlugin, "latte-cloud")
	if err != nil || jaPack.Variants[0].Label != "ラテクラウド" || jaPack.Variants[0].Wallpapers.Home == nil || jaPack.Variants[0].Wallpapers.Home.Src != "assets/home.en.svg" {
		t.Fatalf("expected ja label and en fallback wallpaper, got %+v err=%v", jaPack.Variants, err)
	}

	// 切回繁中应回退到 zh-CN 壁纸与 label；同时验证用户手工替换自定义壁纸后不被覆盖
	if err := os.WriteFile(filepath.Join(latteDir, "themes", "light.json"), []byte(`{"id":"latte-cloud-light","label":"ラテクラウド","mode":"light","seeds":{"background":"#eff1f5","foreground":"#383b52","primary":"#4f5bd5"},"wallpapers":{"home":{"src":"assets/custom.svg","rendering":"auto","opacity":1}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	updatedTW, err := themes.SyncInstalledHostLabels(pluginsDir, "zh-TW")
	if err != nil || updatedTW != 1 {
		t.Fatalf("expected 1 plugin synced to zh-TW, got updated=%d err=%v", updatedTW, err)
	}
	twPack, err := themes.LoadEditableDirectory(latteDir, model.ThemeSourceAntigravityPlugin, "latte-cloud")
	if err != nil || twPack.Variants[0].Label != "拿铁云窗" || twPack.Variants[0].Wallpapers.Home == nil || twPack.Variants[0].Wallpapers.Home.Src != "assets/custom.svg" {
		t.Fatalf("expected zh-TW fallback label 拿铁云窗 while preserving custom wallpaper, got %+v err=%v", twPack.Variants, err)
	}

	// 验证 SaveDraftPack 明确拒绝白名单外语种
	if _, saveErr := themes.SaveDraftPack(t.TempDir(), "", model.SaveThemePackDraftRequest{
		PackID: "bad-locale-pack",
		Manifest: model.ThemePackManifest{
			Name:        "bad-locale-pack",
			DisplayName: "Bad Locale",
			I18n: map[string]model.ThemeLocaleEntry{
				"tlh": {DisplayName: "Klingon"},
			},
		},
		Variants: []model.EditableThemeVariant{{
			FileName: "dark.json",
			ID:       "bad-locale-pack-dark",
			Label:    "Bad Locale",
			Mode:     "dark",
			Seeds:    model.ThemeSeeds{Background: "#111827", Foreground: "#f8fafc", Primary: "#38bdf8"},
		}},
	}); saveErr == nil {
		t.Fatalf("expected SaveDraftPack to reject unsupported locale tlh")
	}

	// 宿主 app_storage.json 的本地 enable-i18n 覆写应优先于 Studio 配置
	storageFile := filepath.Join(t.TempDir(), "app_storage.json")
	if err := os.WriteFile(storageFile, []byte(`{"jetski.developer.customFlagOverrides":"{\"enable-i18n\":false}"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if themes.ResolveHostUsesChinese(true, map[string]bool{"enable-i18n": true}, storageFile) {
		t.Fatalf("expected local host enable-i18n=false override to take precedence")
	}
	if got := themes.ResolveHostLocaleTag(true, map[string]bool{"enable-i18n": true}, storageFile); got != "en" {
		t.Fatalf("expected ResolveHostLocaleTag=en when enable-i18n=false, got %q", got)
	}
}

func TestCommunityRegistryFetchInstallPreviewAndSHA256Guard(t *testing.T) {
	srcDir := filepath.Join(t.TempDir(), "tokyo-aurora")
	writeSampleThemePack(t, srcDir)
	archivePath := filepath.Join(t.TempDir(), "tokyo-aurora.agtheme")
	if _, err := themes.PackDirectory(srcDir, archivePath); err != nil {
		t.Fatalf("PackDirectory failed: %v", err)
	}
	archiveBytes, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(archiveBytes)
	validHash := hex.EncodeToString(digest[:])

	tamperArchive := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"schema_version": 1,
				"generated_at": "2026-12-20T00:00:00Z",
				"repository": "https://github.com/yuzhiqiang1993/antigravity-themes",
				"themes": [{
					"id": "tokyo-aurora",
					"name": "tokyo-aurora",
					"display_name": "Tokyo Aurora",
					"display_name_zh": "东京极光",
					"description": "Paired dark and light theme.",
					"description_zh": "日夜双色极光主题。",
					"version": "1.0.0",
					"author": {"name": "Tester", "url": "https://example.com/tester"},
					"has_light": true,
					"has_dark": true,
					"has_wallpaper": true,
					"cover_path": "themes/tokyo-aurora/assets/bg.svg",
					"archive_path": "dist/tokyo-aurora.agtheme",
					"sha256": "` + validHash + `",
					"variants": [{"id": "tokyo-aurora-dark", "label": "Tokyo Aurora", "label_zh": "东京极光", "mode": "dark", "has_wallpaper": true}]
				}]
			}`))
		case "/dist/tokyo-aurora.agtheme":
			if tamperArchive {
				_, _ = w.Write([]byte("corrupted-archive"))
				return
			}
			_, _ = w.Write(archiveBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv(themes.EnvCommunityRegistryBaseURL, srv.URL)
	cat, records, err := themes.FetchCommunityRegistry(context.Background(), srv.Client().Transport, "zh-CN", false)
	if err != nil {
		t.Fatalf("FetchCommunityRegistry failed: %v", err)
	}
	if len(cat.Themes) != 1 || cat.Themes[0].DisplayName != "东京极光" {
		t.Fatalf("unexpected community catalog: %+v", cat.Themes)
	}
	if len(cat.Themes[0].I18n) < 2 || cat.Themes[0].I18n["en"].DisplayName != "Tokyo Aurora" || cat.Themes[0].I18n["zh-CN"].DisplayName != "东京极光" {
		t.Fatalf("expected normalized bilingual i18n map, got %+v", cat.Themes[0].I18n)
	}
	if len(cat.Contributors) != 1 || cat.Contributors[0].Rank != 1 || cat.Contributors[0].CommunityRank != 1 || cat.Contributors[0].IsOfficial || cat.Themes[0].AuthorRank != 1 {
		t.Fatalf("expected community contributor rank 1, got contributors=%+v itemRank=%d", cat.Contributors, cat.Themes[0].AuthorRank)
	}
	// 验证官方账号独立标注且不占用社区创作者的 #1 席位
	mixedItems := []model.CommunityThemeItem{
		{ID: "official-a", UID: "yuzhiqiang1993/official-a", AuthorKey: "yuzhiqiang1993", AuthorName: "yuzhiqiang1993", AuthorGitHub: "yuzhiqiang1993", HasLight: true, HasDark: true},
		{ID: "official-b", UID: "yuzhiqiang1993/official-b", AuthorKey: "yuzhiqiang1993", AuthorName: "yuzhiqiang1993", AuthorGitHub: "yuzhiqiang1993", HasDark: true},
		{ID: "alice-a", UID: "alice/alice-a", AuthorKey: "alice", AuthorName: "Alice", AuthorGitHub: "alice", HasLight: true, HasDark: true},
	}
	merged := themes.MergeCommunityThemeStats(mixedItems, nil, map[string]int64{
		"yuzhiqiang1993/official-a": 50,
		"alice/alice-a":             12,
	})
	if len(merged) != 2 || !merged[0].IsOfficial || merged[0].CommunityRank != 0 {
		t.Fatalf("expected official creator badged without community_rank, got %+v", merged)
	}
	if merged[1].IsOfficial || merged[1].CommunityRank != 1 || mixedItems[0].AuthorRank != 0 || mixedItems[2].AuthorRank != 1 {
		t.Fatalf("expected community creator alice to hold rank #1, got contributors=%+v items=%+v", merged, mixedItems)
	}
	rec := records["tokyo-aurora"]

	// 1. 正常安装并按中文宿主模式写入中文 label，同时把多语言 i18n 写入本地 plugin.json
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	installed, err := themes.DownloadAndInstallCommunityTheme(context.Background(), srv.Client().Transport, pluginsDir, rec, "zh-CN")
	if err != nil || installed.PackID != "tokyo-aurora" {
		t.Fatalf("DownloadAndInstallCommunityTheme failed: %+v err=%v", installed, err)
	}
	loaded, err := themes.LoadEditableDirectory(installed.Directory, model.ThemeSourceAntigravityPlugin, "tokyo-aurora")
	if err != nil || len(loaded.Variants) != 2 || loaded.Variants[0].Label != "东京极光" {
		t.Fatalf("expected localized installed community theme label 东京极光, got %+v err=%v", loaded.Variants, err)
	}
	if loaded.Manifest.I18n["en"].DisplayName != "Tokyo Aurora" || loaded.Manifest.I18n["zh-CN"].DisplayName != "东京极光" {
		t.Fatalf("expected installed plugin.json to carry full i18n map, got %+v", loaded.Manifest.I18n)
	}

	// 2. 正常预览加载：应返回完整壁纸 DataURL 且 ReadOnly=true、Source=community
	preview, err := themes.DownloadAndPreviewCommunityTheme(context.Background(), srv.Client().Transport, rec, "zh-CN")
	if err != nil {
		t.Fatalf("DownloadAndPreviewCommunityTheme failed: %v", err)
	}
	if !preview.ReadOnly || preview.Source != model.ThemeSourceCommunity || len(preview.WallpaperURLs) == 0 {
		t.Fatalf("unexpected community preview pack: %+v", preview)
	}

	// 3. 归档被篡改时 SHA-256 门禁必须拦截
	tamperArchive = true
	if _, err := themes.DownloadAndInstallCommunityTheme(context.Background(), srv.Client().Transport, pluginsDir, rec, "zh-CN"); err == nil {
		t.Fatalf("expected tampered archive to fail SHA-256 verification")
	}
	if _, err := themes.DownloadAndPreviewCommunityTheme(context.Background(), srv.Client().Transport, rec, "zh-CN"); err == nil {
		t.Fatalf("expected tampered archive preview to fail SHA-256 verification")
	}
	tamperArchive = false
	var sawNoCache bool
	var sawTimestampQuery bool
	forceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/registry.json" {
			sawNoCache = strings.Contains(strings.ToLower(r.Header.Get("Cache-Control")), "no-cache")
			sawTimestampQuery = r.URL.Query().Get("_ts") != ""
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"schema_version":2,"themes":[]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer forceSrv.Close()
	t.Setenv(themes.EnvCommunityRegistryBaseURL, forceSrv.URL)
	if _, _, err := themes.FetchCommunityRegistry(context.Background(), forceSrv.Client().Transport, "zh-CN", true); err != nil {
		t.Fatalf("force FetchCommunityRegistry failed: %v", err)
	}
	if !sawNoCache || !sawTimestampQuery {
		t.Fatalf("expected force refresh to send no-cache header and _ts query, got noCache=%v ts=%v", sawNoCache, sawTimestampQuery)
	}

	// 验证早期作者名为 "Antigravity Studio" 的旧版无指纹插件能匹配到官方 GitHub 账号的新版本
	legacyPack := model.ThemePackSummary{
		PackID:     "latte-cloud",
		Version:    "1.0.0",
		AuthorName: "Antigravity Studio",
	}
	officialItem := model.CommunityThemeItem{
		ID:           "latte-cloud-4fc6a70a",
		UID:          "yuzhiqiang1993/latte-cloud",
		LegacyID:     "latte-cloud",
		AuthorKey:    "yuzhiqiang1993",
		AuthorName:   "yuzhiqiang1993",
		AuthorGitHub: "yuzhiqiang1993",
		Version:      "1.0.1",
	}
	matchedLegacy, ok := themes.FindInstalledCommunityPack(
		officialItem,
		map[string]model.ThemePackSummary{},
		map[string]model.ThemePackSummary{"latte-cloud": legacyPack},
	)
	if !ok || matchedLegacy.PackID != "latte-cloud" {
		t.Fatalf("expected legacy official pack to match renamed official community item, got ok=%v pack=%+v", ok, matchedLegacy)
	}
	if themes.CompareThemeVersions(officialItem.Version, matchedLegacy.Version) <= 0 {
		t.Fatalf("expected 1.0.1 > 1.0.0")
	}
}

func TestThemeIdentityCollisionIsolation(t *testing.T) {
	tmp := t.TempDir()
	pluginsDir := filepath.Join(tmp, "plugins")

	makePack := func(sub, authorName, authorURL string) string {
		dir := filepath.Join(tmp, sub, "sakura")
		if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := `{"name":"sakura","displayName":"Sakura","version":"1.0.0","author":{"name":"` + authorName + `","url":"` + authorURL + `"}}`
		if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		themeJSON := `{"id":"sakura-light","label":"Sakura","mode":"light","seeds":{"background":"#ffffff","foreground":"#111111","primary":"#0284c7"}}`
		if err := os.WriteFile(filepath.Join(dir, "themes", "light.json"), []byte(themeJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	aliceDir := makePack("src-alice", "Alice", "https://github.com/alice")
	bobDir := makePack("src-bob", "Bob", "https://github.com/bob")

	first, err := themes.InstallHostThemePlugin(aliceDir, pluginsDir)
	if err != nil || first.PackID != "sakura" {
		t.Fatalf("first install failed: res=%+v err=%v", first, err)
	}
	second, err := themes.InstallHostThemePlugin(bobDir, pluginsDir)
	if err != nil {
		t.Fatalf("second install failed: %v", err)
	}
	if second.PackID == first.PackID {
		t.Fatalf("expected different author's same-name theme to be isolated, both got %q", second.PackID)
	}
	packs, _ := themes.ScanRoot(pluginsDir, model.ThemeSourceAntigravityPlugin)
	if len(packs) != 2 {
		t.Fatalf("expected both themes to coexist, got %d packs: %+v", len(packs), packs)
	}
	if packs[0].Themes[0].ID == packs[1].Themes[0].ID {
		t.Fatalf("expected isolated variant IDs, both got %q", packs[0].Themes[0].ID)
	}

	// 验证 SaveDraftPack 自动将变体 ID 绑定到新 packID 并写入 local/<packID>
	draftRes, err := themes.SaveDraftPack(pluginsDir, "", model.SaveThemePackDraftRequest{
		PackID: "sakura-remix-a1b2c3",
		Target: model.ThemeSourceAntigravityPlugin,
		Manifest: model.ThemePackManifest{
			Name:        "sakura-remix-a1b2c3",
			DisplayName: "Sakura Remix",
		},
		Variants: []model.EditableThemeVariant{{
			FileName: "light.json",
			ID:       "sakura-light",
			Label:    "Sakura Remix",
			Mode:     "light",
			Seeds:    model.ThemeSeeds{Background: "#ffffff", Foreground: "#111111", Primary: "#0284c7"},
		}},
	})
	if err != nil {
		t.Fatalf("SaveDraftPack failed: %v", err)
	}
	loaded, err := themes.LoadEditableDirectory(draftRes.Directory, model.ThemeSourceAntigravityPlugin, draftRes.PackID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.UID != "local/sakura-remix-a1b2c3" {
		t.Fatalf("expected local uid, got %q", loaded.Manifest.UID)
	}
	if len(loaded.Variants) != 1 || loaded.Variants[0].ID != "sakura-remix-a1b2c3-light" {
		t.Fatalf("expected scoped variant id, got %+v", loaded.Variants)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func buildVersionedThemeArchive(t *testing.T, id, uid, slug, version string) ([]byte, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), id+"-"+version)
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + id + `","studioUid":"` + uid + `","studioSlug":"` + slug + `","displayName":"Demo","version":"` + version + `"}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	theme := `{"id":"` + id + `-dark","label":"Demo","mode":"dark","seeds":{"background":"#111827","foreground":"#f8fafc","primary":"#38bdf8"}}`
	if err := os.WriteFile(filepath.Join(dir, "themes", "dark.json"), []byte(theme), 0o600); err != nil {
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
	return raw, hex.EncodeToString(sum[:])
}

func TestCommunityMirrorFreshnessAndHashFallback(t *testing.T) {
	uid, _, id := themes.BuildCanonicalThemeIdentity("alice", "mist")
	oldArchive, oldHash := buildVersionedThemeArchive(t, id, uid, "mist", "1.0.0")
	newArchive, newHash := buildVersionedThemeArchive(t, id, uid, "mist", "1.1.0")

	buildRegistry := func(genAt, version, hash string) []byte {
		return []byte(`{
			"schema_version": 2,
			"generated_at": "` + genAt + `",
			"repository": "https://github.com/yuzhiqiang1993/antigravity-themes",
			"themes": [{
				"id": "` + id + `",
				"uid": "` + uid + `",
				"slug": "mist",
				"author_key": "alice",
				"name": "` + id + `",
				"display_name": "Mist",
				"version": "` + version + `",
				"has_dark": true,
				"archive_path": "dist/` + id + `.agtheme",
				"sha256": "` + hash + `",
				"variants": [{"id": "` + id + `-dark", "label": "Mist", "mode": "dark"}]
			}]
		}`)
	}

	cdnBase := "https://cdn.jsdelivr.net/gh/test/themes@main"
	rawBase := "https://raw.githubusercontent.com/test/themes/main"
	t.Setenv(themes.EnvCommunityRegistryBaseURL, cdnBase+","+rawBase)
	t.Setenv(themes.EnvStudioAPIBaseURL, "off")

	failRaw := false
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		isCDN := strings.EqualFold(r.URL.Host, "cdn.jsdelivr.net")
		if !isCDN && failRaw {
			return nil, errors.New("raw unreachable")
		}
		if !isCDN {
			// 模拟源站比 CDN 略慢但返回更新版本
			select {
			case <-time.After(25 * time.Millisecond):
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		}
		var body []byte
		switch r.URL.Path {
		case "/gh/test/themes@main/registry.json":
			body = buildRegistry("2026-12-21T01:00:00Z", "1.0.0", oldHash)
		case "/test/themes/main/registry.json":
			body = buildRegistry("2026-12-21T02:38:00Z", "1.1.0", newHash)
		case "/gh/test/themes@main/dist/" + id + ".agtheme":
			body = oldArchive
		case "/test/themes/main/dist/" + id + ".agtheme":
			body = newArchive
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(bytes.NewReader(nil)), Header: make(http.Header)}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewReader(body)),
			Header:     make(http.Header),
		}, nil
	})

	// 1. 非强刷也应优先采纳更晚生成的新鲜源（1.1.0），不回退滞后 CDN（1.0.0）
	cat, records, err := themes.FetchCommunityRegistry(context.Background(), transport, "zh-CN", false)
	if err != nil {
		t.Fatalf("FetchCommunityRegistry failed: %v", err)
	}
	if len(cat.Themes) != 1 || cat.Themes[0].Version != "1.1.0" {
		t.Fatalf("expected freshest registry v1.1.0, got %+v", cat.Themes)
	}

	// 2. 即使归档主地址命中滞后 CDN（HTTP 200 但旧 SHA-256），下载校验应自动切至备用源成功安装 1.1.0
	rec := records[uid]
	rec.Item.ArchiveURL = cdnBase + "/dist/" + id + ".agtheme"
	rec.Item.ArchiveFallback = rawBase + "/dist/" + id + ".agtheme"
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	res, err := themes.DownloadAndInstallCommunityTheme(context.Background(), transport, pluginsDir, rec, "zh-CN")
	if err != nil {
		t.Fatalf("expected hash mismatch on CDN to fall back to raw mirror, got err=%v", err)
	}
	loaded, err := themes.LoadEditableDirectory(res.Directory, model.ThemeSourceAntigravityPlugin, res.PackID)
	if err != nil || loaded.Manifest.Version != "1.1.0" {
		t.Fatalf("expected installed version 1.1.0 from fallback mirror, got %+v err=%v", loaded.Manifest, err)
	}

	// 3. 新鲜源不可达时应立即降级使用 CDN，不阻塞失败
	failRaw = true
	fallbackCat, _, err := themes.FetchCommunityRegistry(context.Background(), transport, "zh-CN", false)
	if err != nil || len(fallbackCat.Themes) != 1 || fallbackCat.Themes[0].Version != "1.0.0" {
		t.Fatalf("expected immediate CDN fallback when raw fails, got cat=%+v err=%v", fallbackCat.Themes, err)
	}
}

func TestScanRootInlinesLargeValidSVGCover(t *testing.T) {
	root := t.TempDir()
	packDir := filepath.Join(root, "large-svg-pack")
	if err := os.MkdirAll(filepath.Join(packDir, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(packDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Build a valid ~96 KiB SVG (> legacy 64 KiB cap, <= MaxSVGWallpaperBytes 512 KiB).
	var svgBuf strings.Builder
	svgBuf.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900">`)
	for i := 0; i < 2400; i++ {
		svgBuf.WriteString(`<rect x="10" y="10" width="20" height="20" fill="#2f746b"/>`)
	}
	svgBuf.WriteString(`</svg>`)
	svgBytes := []byte(svgBuf.String())
	if len(svgBytes) <= 64<<10 || len(svgBytes) > themes.MaxInlineCoverSVGBytes {
		t.Fatalf("unexpected fixture size: %d bytes", len(svgBytes))
	}

	if err := os.WriteFile(filepath.Join(packDir, "assets", "home-light.svg"), svgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "plugin.json"), []byte(`{"name":"large-svg-pack","displayName":"Large SVG Pack","version":"1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "themes", "light.json"), []byte(`{
  "id": "large-svg-light",
  "label": "Large SVG Pack",
  "mode": "light",
  "seeds": {
    "background": "#ece9e1",
    "foreground": "#313840",
    "primary": "#2f746b",
    "primaryForeground": "#f6f5f0",
    "codeForeground": "#2d5f5b"
  },
  "wallpapers": {
    "home": { "src": "assets/home-light.svg", "rendering": "auto", "opacity": 0.92 }
  }
}`), 0o644); err != nil {
		t.Fatal(err)
	}

	packs, warnings := themes.ScanRoot(root, model.ThemeSourceAntigravityPlugin)
	if len(warnings) != 0 || len(packs) != 1 {
		t.Fatalf("unexpected scan result: packs=%d warnings=%v", len(packs), warnings)
	}
	if !strings.HasPrefix(packs[0].CoverDataURL, "data:image/svg+xml;base64,") {
		t.Fatalf("expected inline SVG CoverDataURL for %d-byte SVG, got empty/invalid %q", len(svgBytes), packs[0].CoverDataURL)
	}
}

func TestApplyCommunityLiveStatsOverridesStaleStaticAndGuardsRevision(t *testing.T) {
	items := []model.CommunityThemeItem{
		{
			ID:              "octo",
			UID:             "yuzhiqiang1993/antigravity-studio",
			AuthorKey:       "yuzhiqiang1993",
			AuthorName:      "yuzhiqiang1993",
			IsOfficial:      true,
			HasLight:        true,
			HasDark:         true,
			HasComposerPet:  true,
			Downloads:       100, // 旧静态索引中的 jsDelivr 虚高命中数
			RecentDownloads: 100,
			Reactions:       &model.ThemeReactionCounts{Likes: 5, Favorites: 2, Revision: 10},
		},
		{
			ID:             "cat",
			UID:            "msynannan/forest-calico",
			AuthorKey:      "msynannan",
			AuthorName:     "msynannan",
			HasLight:       true,
			HasDark:        true,
			HasComposerPet: true,
			Downloads:      50,
		},
	}

	contributors := themes.ApplyCommunityLiveStats(items, nil, themes.StudioThemeStats{
		Themes: map[string]int64{
			"yuzhiqiang1993/antigravity-studio": 19,
			"msynannan/forest-calico":           12,
		},
		RecentInstalls: map[string]int64{
			"yuzhiqiang1993/antigravity-studio": 19,
			"msynannan/forest-calico":           12,
		},
		Reactions: map[string]model.ThemeReactionCounts{
			// 较旧的 revision=9 不得覆盖本机刚提交的 revision=10
			"yuzhiqiang1993/antigravity-studio": {Likes: 4, Favorites: 1, Revision: 9},
			"msynannan/forest-calico":           {Likes: 6, Favorites: 0, Revision: 6},
		},
	})

	if items[0].Downloads != 19 || items[0].RecentDownloads != 19 {
		t.Fatalf("expected authoritative server downloads 19 to override stale 100, got %+v", items[0])
	}
	if items[0].Reactions == nil || items[0].Reactions.Revision != 10 || items[0].Reactions.Likes != 5 {
		t.Fatalf("expected revision monotonic guard to keep revision 10, got %+v", items[0].Reactions)
	}
	if items[1].Downloads != 12 || items[1].Reactions == nil || items[1].Reactions.Likes != 6 {
		t.Fatalf("expected cat live stats applied, got %+v", items[1])
	}
	// yuzhiqiang1993: 100 + 25 + 35 + 19 + 5*3 + 2*2 = 198
	// msynannan: 100 + 25 + 35 + 12 + 6*3 + 0 = 190
	if len(contributors) != 2 || contributors[0].ID != "yuzhiqiang1993" || contributors[0].Score != 198 ||
		contributors[1].ID != "msynannan" || contributors[1].Score != 190 || contributors[1].CommunityRank != 1 {
		t.Fatalf("unexpected recomputed contributors: %+v", contributors)
	}

	// 验证 force=true 时穿透代理缓存，附带 _ts 参数与 no-cache 请求头
	var sawNoCache, sawTS bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/themes/stats" {
			sawNoCache = strings.Contains(strings.ToLower(r.Header.Get("Cache-Control")), "no-cache")
			sawTS = r.URL.Query().Get("_ts") != ""
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"themes":{"msynannan/forest-calico":12},"recent_installs":{"msynannan/forest-calico":12},"reactions":{"msynannan/forest-calico":{"likes":6,"favorites":0,"revision":6}}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	t.Setenv(themes.EnvStudioAPIBaseURL, srv.URL)
	stats, ok := themes.FetchCommunityLiveStats(context.Background(), srv.Client().Transport, true)
	if !ok || !sawNoCache || !sawTS || stats.Themes["msynannan/forest-calico"] != 12 {
		t.Fatalf("expected force live stats fetch with no-cache & _ts, ok=%v noCache=%v ts=%v stats=%+v", ok, sawNoCache, sawTS, stats)
	}
}

func TestValidateWallpaperSVGBlocksObfuscatedStyleAndImageSet(t *testing.T) {
	cases := []struct {
		name string
		svg  string
	}{
		{
			name: "css comment obfuscated import",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg"><style>@imp/**/ort "https://evil.example/a.css";</style></svg>`,
		},
		{
			name: "css hex escape obfuscated url",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg"><style>rect{fill:\75\72\6c(https://evil.example/a.png);}</style></svg>`,
		},
		{
			name: "css image-set external",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg"><style>rect{background:image-set("a.png" 1x);}</style></svg>`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := themes.ValidateWallpaperBytes(".svg", []byte(tc.svg)); err == nil {
				t.Fatalf("expected %s to be rejected", tc.name)
			}
		})
	}
}

func TestSaveDraftPackPreservesExplicitComposerPet(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	dstRoot := filepath.Join(root, "dst")
	if err := os.MkdirAll(filepath.Join(srcDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "plugin.json"), []byte(`{
		"name": "src-pack",
		"displayName": "Src",
		"version": "1.0.0",
		"composerPet": { "version": 1, "name": "OldPet", "sprite": "assets/old.png" }
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// 提供 128x64 (4x8, 16px/cell) 合法 PNG 给新旧两个精灵路径
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewNRGBA(image.Rect(0, 0, 128, 64))); err != nil {
		t.Fatal(err)
	}
	pngBytes := pngBuf.Bytes()
	for _, name := range []string{"old.png", "new.png"} {
		if err := os.WriteFile(filepath.Join(srcDir, "assets", name), pngBytes, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	req := model.SaveThemePackDraftRequest{
		PackID: "custom-pet-pack",
		Manifest: model.ThemePackManifest{
			Name:        "custom-pet-pack",
			DisplayName: "Custom Pet Pack",
			Version:     "1.0.0",
			ComposerPet: &model.ThemeComposerPet{
				Version: 1,
				Name:    "NewPet",
				Sprite:  "assets/new.png",
			},
		},
		Variants: []model.EditableThemeVariant{
			{
				ID:       "custom-dark",
				FileName: "dark.json",
				Label:    "Custom Pet Dark",
				Mode:     "dark",
				Seeds: model.ThemeSeeds{
					Background:        "#0f172a",
					Foreground:        "#f8fafc",
					Primary:           "#38bdf8",
					PrimaryForeground: "#041520",
					CodeForeground:    "#7dd3fc",
				},
			},
		},
	}
	res, err := themes.SaveDraftPack(dstRoot, srcDir, req)
	if err != nil {
		t.Fatalf("SaveDraftPack failed: %v", err)
	}
	savedPet := themes.ReadPackComposerPetRaw(res.Directory)
	if savedPet == nil || savedPet.Name != "NewPet" || savedPet.Sprite != "assets/new.png" {
		t.Fatalf("expected caller-supplied ComposerPet to be preserved, got %+v", savedPet)
	}
}
