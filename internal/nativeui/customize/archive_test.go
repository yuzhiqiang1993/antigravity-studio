package customize

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestOfflineCatalog(t *testing.T) {
	path := t.TempDir()
	catalog := model.CommunityThemeCatalog{SourceBase: "mirror", Themes: []model.CommunityThemeItem{
		{ID: "dawn", UID: "author/dawn", ArchiveURL: "archive", InstalledInApp: true, InstalledPackID: "installed", HasUpdate: true},
	}}
	saveCatalog(path, "zh-CN", catalog)
	saveCatalog(path, "zh-CN", model.CommunityThemeCatalog{Error: "offline"})
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	cached := readCatalog(root, "zh-CN")
	if cached == nil || !cached.FromCache || cached.SourceBase != "" || readCatalog(root, "en-US") != nil {
		t.Fatal("错误或跨语言快照污染目录")
	}
	it := cached.Themes[0]
	if it.InstalledInApp || it.InstalledPackID != "" || it.HasUpdate || it.ArchiveURL != "" || !catalog.Themes[0].InstalledInApp {
		t.Fatal("过期目录状态泄露或覆盖了服务快照")
	}
}

func testLoadedPreview(t *testing.T, pack model.EditableThemePack) {
	synctest.Test(t, func(t *testing.T) {
		var g *gallery
		tt := ui.NewTester(func() {
			g = newGallery(kit.NewPage(&service.StudioService{}, nil, "en-US", true, nil))
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
				ui.DynamicOn(g.editor.Get, func(e *workbench) {
					if e != nil {
						e.view()
					}
				})
			})
		}, 1080, 700)
		defer tt.Close()
		tt.Frame()
		g.editPack(card{ThemePackSummary: model.ThemePackSummary{Source: plugin, PackID: pack.PackID, ActiveHostMode: "light"}}, pack)
		tt.Frame()
		synctest.Wait()
		tt.Frame()
		e := g.editor.Peek()
		if len(e.pictures) != 2 {
			t.Fatalf("未请求全部预览资源 %d", len(e.pictures))
		}
		for _, pic := range e.pictures {
			if pic.Peek() == nil || pic.Peek().source == nil {
				t.Fatal("异步图片未完成")
			}
		}
		if err := tt.Click(e.T("themeWorkbenchTabWallpaper")); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if tt.HasText("assets/day.svg") {
			t.Fatal("隐私模式暴露壁纸路径")
		}
		if err := tt.Click(e.T("themeWorkbenchStrongContrast")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !e.strong.Peek() || e.doc.Peek().dirty {
			t.Fatal("预览切换意外修改了主题")
		}
		if err := tt.Click(e.T("themeWorkbenchFullscreen")); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !e.expanded.Peek() {
			t.Fatal("未打开大图预览")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
		if e.expanded.Peek() || len(tt.OwnedWrites())+len(tt.Untracked()) != 0 {
			t.Fatalf("模态框或信号异常 %v %v", tt.OwnedWrites(), tt.Untracked())
		}
	})
}

func TestHostArchiveRoundTrip(t *testing.T) {
	root := t.TempDir()
	paths := store.NewAppDataPaths(root)
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewStudioService(cfg, nil, nil, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })
	const id = "native-dawn"
	day := baseVariant(id, "Native Dawn", "light")
	night := paired(day, id)
	day.Wallpapers.Home = &model.ThemeWallpaperSpec{Src: "assets/day.svg", Opacity: .7, OpacityDefault: .7, OpacityStrong: .3, Rendering: "auto"}
	sheet := image.NewRGBA(image.Rect(0, 0, 128, 80))
	sheet.Set(0, 0, color.White)
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	assets := map[string]string{
		"assets/pet.png": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()),
		"assets/day.svg": "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 225"><rect fill="#224466" width="400" height="225"/></svg>`)),
	}
	result, err := svc.SaveThemePackDraft(model.SaveThemePackDraftRequest{PackID: id, Target: plugin,
		Manifest: model.ThemePackManifest{Name: id, DisplayName: day.Label, Version: "1.0.0", UID: "local/" + id, ComposerPet: &model.ThemeComposerPet{Version: 1, Sprite: "assets/pet.png"}},
		Variants: []model.EditableThemeVariant{day, night}, InlineWallpapers: assets})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(result.Directory) != paths.AntigravityPluginsDir() {
		t.Fatal("主题目录未隔离")
	}
	out := filepath.Join(root, id+".agtheme")
	if _, err = svc.PackThemeDirectory(result.Directory, out); err != nil {
		t.Fatal(err)
	}
	if report := svc.ValidateThemePath(out); !report.Valid || report.ThemeCount != 2 {
		t.Fatalf("导出主题不完整 %v", report.Errors)
	}
	if err = svc.UninstallHostThemePlugin(result.PackID); err != nil {
		t.Fatal(err)
	}
	result, err = svc.InstallHostThemeFromPath(out)
	if err != nil {
		t.Fatal(err)
	}
	pack, err := svc.GetEditableThemePack(plugin, result.PackID)
	if err != nil {
		t.Fatal(err)
	}
	localPet(svc, &pack)
	if pack.Manifest.ComposerPet == nil || pack.PetSpriteURLs["assets/pet.png"] != assets["assets/pet.png"] || pack.WallpaperURLs["assets/day.svg"] != assets["assets/day.svg"] {
		t.Fatal("重装后原始资源丢失")
	}
	if len(pack.Variants) != 2 {
		t.Fatal("重装后变体丢失")
	}
	for _, v := range pack.Variants {
		if v.Mode == "light" && (v.Wallpapers.Home == nil || wallOpacity(*v.Wallpapers.Home, true) != .3) {
			t.Fatal("高对比度不透明度丢失")
		}
	}
	t.Run("预览已安装素材", func(t *testing.T) { testLoadedPreview(t, pack) })
	active, err := svc.ActivateHostTheme(plugin, result.PackID, "dark")
	if err != nil || active.AppliedDarkLabel != day.Label || active.AppliedThemeMode != "dark" || active.ConfigPath != paths.AntigravityConfigFile() {
		t.Fatalf("隔离激活失败 %v %v", active, err)
	}
}

func TestWorkbenchWallpaperMotion(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 90"><style>
	.item { animation:reach 2s linear infinite alternate }
	@keyframes reach {from {transform:translateX(0)} to {transform:translateX(80px)}}
	@media (prefers-reduced-motion: reduce) { .item { animation: none } }
	</style><rect class="item" x="10" y="10" width="20" height="20" fill="#fff"/></svg>`
	url := func(text string) string {
		return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(text))
	}
	if cover := decodePreview(url(svg), 480, false, false); cover.source == nil || cover.motion != nil {
		t.Fatal("列表封面只应加载静态图")
	}
	if stepped := decodeArt(url(strings.Replace(svg, "linear", "steps(2)", 1)), 480, false); stepped.motion == nil {
		t.Fatal("小型矢量图应支持步进动画")
	}
	fallback := decodeArt(url(strings.Replace(svg, "linear", "steps(0)", 1)), 480, false)
	if fallback.source == nil || fallback.motion != nil || !slices.Contains(fallback.unsupported, "@keyframes") {
		t.Fatalf("不支持的动画应保留静态图及提示 %v", fallback.unsupported)
	}
	synctest.Test(t, func(t *testing.T) {
		var g *gallery
		spec := &model.ThemeWallpaperSpec{Src: "assets/rise.svg", OpacityDefault: .8, OpacityStrong: .25}
		tt := ui.NewTester(func() {
			g = newGallery(kit.NewPage(&service.StudioService{}, nil, "zh-CN", false, nil))
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#000"))).Children(func() {
				ui.Dynamic(func() {
					if e := g.editor.Get(); e != nil && e.wallpapers.Get() {
						e.wallpaper(spec, "light", e.strong.Get(), ui.Cover, true)
					}
				})
			})
		}, 160, 90)
		defer tt.Close()
		tt.Frame()
		v := baseVariant("rise", "Rise", "light")
		g.editPack(card{ThemePackSummary: model.ThemePackSummary{ActiveHostMode: "light"}}, model.EditableThemePack{PackID: "rise", Variants: []model.EditableThemeVariant{v}, WallpaperURLs: map[string]string{spec.Src: url(svg)}})
		e := g.editor.Peek()
		tt.Frame()
		synctest.Wait()
		tt.Frame()
		art := e.pictures[artKey{src: spec.Src}].Peek()
		if art == nil || art.motion == nil || len(art.unsupported) != 0 {
			t.Fatalf("动画解析失败或产生误报 %v", art)
		}
		before := tt.Image()
		tt.Advance(time.Second)
		after := tt.Image()
		if before.RGBAAt(18, 18).G < 180 || after.RGBAAt(58, 18).G < 180 || bytes.Equal(before.Pix, after.Pix) {
			t.Fatal("工作台没有播放壁纸")
		}
		idle := func() {
			t.Helper()
			tt.Advance(200 * time.Millisecond)
			n := tt.Stats().Painted
			tt.Advance(time.Second)
			if tt.Stats().Painted != n {
				t.Fatal("隐藏或降低动态效果后仍在重绘")
			}
		}
		tt.SetWindowHidden(true)
		idle()
		tt.SetWindowHidden(false)
		tt.SetReduceMotion(true)
		e.strong.Set(true)
		idle()
		if n := tt.Image().RGBAAt(18, 18).G; n < 55 || n > 70 {
			t.Fatalf("高对比度静态透明度不正确 %d", n)
		}
		tt.SetReduceMotion(false)
		e.wallpapers.Set(false)
		idle()
		if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
			t.Fatalf("响应式状态异常 %v %v", tt.Untracked(), tt.OwnedWrites())
		}
	})
}

func TestGalleryCoverPlayback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 176"><style>.fish{animation:swim 2s linear infinite alternate}@keyframes swim{from{transform:translateX(0)}to{transform:translateX(160px)}}</style><rect class="fish" x="34" y="42" width="50" height="20" fill="#fff"/></svg>`
		c := card{ThemePackSummary: model.ThemePackSummary{Source: plugin, PackID: "test", CoverDataURL: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))}}
		var g *gallery
		saves := 0
		tt := ui.NewTester(func() {
			p := kit.NewPage(&service.StudioService{}, nil, "zh-CN", false, nil)
			p.SavePreferences = func() { saves++ }
			g = newGallery(p)
			g.fetching = ui.NewSignal(false)
			g.loading = ui.NewSignal(false)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				g.commandBar(ui.NewMemo(g.results))
				g.scroll = ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
				g.scroll.Children(func() {
					ui.Box().Style(s.Width(320)).Children(func() { g.cover(c) })
					ui.Box().Style(s.Height(700), s.NoShrink(true))
				})
			})
		}, 1100, 450)
		defer tt.Close()
		settle := func() { tt.Frame(); synctest.Wait(); tt.Frame(); tt.Advance(time.Second) }
		check := func(want bool) {
			t.Helper()
			settle()
			n := tt.Stats().Painted
			tt.Advance(400 * time.Millisecond)
			if changed := tt.Stats().Painted != n; changed != want {
				t.Fatalf("封面播放状态错误 want=%v changed=%v paints=%d", want, changed, tt.Stats().Painted-n)
			}
		}
		check(false)
		if g.covers[c.coverKey()].pic.Peek() == nil || g.covers[c.coverKey()].triedMotion {
			t.Fatal("默认只应加载静态封面")
		}
		if err := tt.Hover("test · " + g.T("hostThemePreviewBtn")); err != nil {
			t.Fatal(err)
		}
		check(true)
		tt.MoveTo(ui.Point{X: 800, Y: 300})
		check(false)
		if err := tt.Click(g.T("settingsTheme")); err != nil {
			t.Fatal(err)
		}
		tt.Advance(250 * time.Millisecond)
		if err := tt.Click(g.T("hostThemeAutoplay")); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(250 * time.Millisecond)
		check(true)
		if !g.Prefs.ThemePreviewAutoplay || saves != 1 {
			t.Fatal("未保存自动播放偏好")
		}
		tt.SetWindowHidden(true)
		check(false)
		tt.SetWindowHidden(false)
		tt.SetReduceMotion(true)
		check(false)
		tt.SetReduceMotion(false)
		check(true)
		g.scroll.ScrollTo(0, 500)
		check(false)
		g.scroll.ScrollTo(0, 0)
		check(true)
		g.opening.Set(true)
		check(false)
		if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
			t.Fatalf("响应式异常 %v %v", tt.Untracked(), tt.OwnedWrites())
		}
	})
}
