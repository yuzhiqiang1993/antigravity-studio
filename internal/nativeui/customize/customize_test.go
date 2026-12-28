package customize

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestPreviewAssets(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><defs><filter id="f"><feGaussianBlur stdDeviation="3"/></filter></defs><rect width="10" height="10" filter="url(#f)"/></svg>`
	art := decodeArt("data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString([]byte(svg)), 480, false)
	if art.source == nil || !strings.Contains(strings.ToLower(strings.Join(art.unsupported, ",")), "filter") {
		t.Fatalf("SVG 缺失特性未提示 %v", art)
	}
	for _, raw := range []string{"", "data:image/png;base64,?", "https://example.invalid/test.svg"} {
		if decodeArt(raw, 480, false).source != nil {
			t.Fatal("无效输入不应生成图像")
		}
	}
	// 本地生成的 128 × 80 无损 WebP，覆盖共享解码器注册和第五行等待帧。
	const webp = "data:image/webp;base64,UklGRiQAAABXRUJQVlA4TBcAAAAvf8ATEAfQrZIUtLRhABLC//1SRP9TfwA="
	if !validSprite(webp) || decodeArt(webp, 480, true).source == nil || validSprite(strings.Replace(webp, "webp", "png", 1)) {
		t.Fatal("WebP 精灵解码或格式校验异常")
	}
	for _, rows := range []int{4, 5, 8, 10} {
		start := 0
		if rows >= 8 {
			start = rows / 2
		}
		frame := spriteFrame(512, rows*64, true, "thinking", 5)
		if frame.X != 7*64 || frame.Y != float32((start+3)*64) {
			t.Fatalf("思考帧 %d %v", rows, frame)
		}
		wait := spriteFrame(512, rows*64, true, "waitConfirm", 2)
		row := 2
		if rows == 5 || rows == 10 {
			row = 4
		}
		if wait.Y != float32((start+row)*64) {
			t.Fatalf("等待帧 %d %v", rows, wait)
		}
	}
	photo := image.NewRGBA(image.Rect(0, 0, 2, 1))
	photo.Set(0, 0, color.White)
	photo.Set(1, 0, color.Black)
	if renderCrop(photo, crop{x: 100, zoom: 100}, 1, 1).RGBAAt(0, 0).R != 0 {
		t.Fatal("应裁切最右侧")
	}
	data, err := jpegURL(renderCrop(photo, crop{x: 50, zoom: 125, blur: 10, wash: 30, tint: s.Hex("#0369a1")}, 480, 270))
	if err != nil || decodeArt(data, 256, false).source == nil {
		t.Fatalf("处理后位图不能预览 %v", err)
	}
}

func TestSVGRasterImageComposite(t *testing.T) {
	// 2x1 像素画（左红右绿），并模拟社区 SVG 中 URL-encoded base64（%2F / %2B）。
	sheet := image.NewRGBA(image.Rect(0, 0, 2, 1))
	sheet.Set(0, 0, color.RGBA{R: 220, G: 30, B: 30, A: 255})
	sheet.Set(1, 0, color.RGBA{R: 20, G: 210, B: 40, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	encoded := strings.NewReplacer("/", "%2F", "+", "%2B").Replace(base64.StdEncoding.EncodeToString(buf.Bytes()))
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="100%" height="100%">` +
		`<style>image{image-rendering:pixelated}@keyframes kf{0%{d:path('M-4 -4H4V4H-4Z')}} .m{animation:m 10s infinite}@keyframes m{0%{offset-distance:0%}100%{offset-distance:100%}}</style>` +
		`<svg viewBox="0 0 80 40"><defs><clipPath id="c"><rect x="0" y="0" width="20" height="40"/></clipPath></defs>` +
		`<g clip-path="url(#c)"><image href="data:image/png;base64,` + encoded + `" width="40" height="40" image-rendering="pixelated"/></g>` +
		`<path style="offset-path:path('M40 20L80 20');animation:m 10s -5s infinite,kf 1s infinite" fill="#1e40af"/>` +
		`</svg></svg>`

	img, pix, ok := compositeSVGRasterImage([]byte(svg), 160, false)
	if !ok || !pix || img.Bounds().Dx() != 160 || img.Bounds().Dy() != 80 {
		t.Fatalf("内嵌位图 SVG 合成尺寸或标志异常: ok=%v pix=%v bounds=%v", ok, pix, img.Bounds())
	}
	if left := img.RGBAAt(20, 40); left.R < 180 || left.G > 60 {
		t.Fatalf("裁切区左侧内嵌位图未正确绘制: %+v", left)
	}
	if clipped := img.RGBAAt(60, 40); clipped.A != 0 {
		t.Fatalf("超出 clipPath 的位图区域不应绘制: %+v", clipped)
	}
	if moved := img.RGBAAt(120, 40); moved.B < 140 || moved.A < 200 {
		t.Fatalf("CSS offset-path 与 @keyframes d:path 矢量层未正确定位: %+v", moved)
	}
	dataURL := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	if decodePreview(dataURL, 160, false, false).source == nil {
		t.Fatal("decodePreview 应返回合成后的位图源")
	}

	// 位图背景必须保留独立像素，不能被后面移动的分组覆盖。
	raw := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 40">
	<style>.dot{animation:move 2s linear infinite}@keyframes move{from{transform:translateX(0)}to{transform:translateX(40px)}}</style>
	<image href="data:image/png;base64,` + encoded + `" width="80" height="40"/>
	<g class="dot"><rect x="8" y="4" width="8" height="8" fill="#0000ff"/></g></svg>`
	art := decodeArt("data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString([]byte(raw)), 160, true)
	if art.motion == nil {
		t.Fatal("含内嵌图片的 SVG 未生成动画")
	}
	tt := ui.NewTester(func() { art.motion.CoverView().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 160, 80)
	defer tt.Close()
	tt.Frame()
	before := tt.Image()
	tt.Advance(time.Second)
	after := tt.Image()
	if before.RGBAAt(20, 16).B < 200 || after.RGBAAt(20, 16).R < 180 || after.RGBAAt(60, 16).B < 200 || after.RGBAAt(140, 16).G < 180 {
		t.Fatal("移动图层或静态背景未正确显示")
	}
}

// 只挂载内存视图，不构造服务或访问宿主目录。
func TestWorkbenchRoundTrip(t *testing.T) {
	var g *gallery
	tt := ui.NewTester(func() {
		g = newGallery(kit.NewPage(nil, nil, "zh-CN", false, nil))
		g.local = ui.NewSignal(&model.ThemeCatalogSnapshot{DiscoverAppPlugins: true})
		g.loading = ui.NewSignal(false)
		g.fetching = ui.NewSignal(false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
			ui.DynamicOn(g.editor.Get, func(e *workbench) {
				if e == nil {
					g.view()
				} else {
					e.view()
				}
			})
		})
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	click := func(text string) {
		t.Helper()
		if err := tt.Click(text); err != nil {
			t.Fatalf("%q %v %q", text, err, tt.Texts())
		}
		tt.Advance(time.Second)
	}
	click(g.T("hostThemeCreateBtn"))
	e := g.editor.Peek()
	if e == nil {
		t.Fatal("未进入主题编辑")
	}
	key := "themeWorkbenchGenerateDark"
	if e.current().Mode == "dark" {
		key = "themeWorkbenchGenerateLight"
	}
	click("+ " + g.T(key))
	if len(e.doc.Peek().Variants) != 2 || e.variant.Peek() != 1 {
		t.Fatal("未生成并切换明暗配对")
	}
	click(g.T("themeWorkbenchSceneCompare"))
	click(g.T("themeWorkbenchTabSyntax"))
	click(g.T("themeWorkbenchSceneChat"))
	click(g.T("themeWorkbenchTabWallpaper"))
	click(g.T("themeWorkbenchTabSource"))
	click(g.T("themeWorkbenchJsonTitle"))
	original := e.current()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("{")
	tt.Frame()
	if e.sourceIssue.Peek() == "" || e.current().Seeds.Primary != original.Seeds.Primary {
		t.Fatal("不完整的 JSON 未提示或写入草稿")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(strings.Replace(sourceJSON(original), original.Seeds.Primary, "#194fa2", 1))
	tt.Frame()
	if e.sourceIssue.Peek() != "" || e.current().Seeds.Primary != "#194fa2" {
		t.Fatalf("合法源码未刷新变体 %q %q", e.sourceIssue.Peek(), e.current().Seeds.Primary)
	}
	click(g.T("themeWorkbenchUndo"))
	if e.current().Seeds.Primary != original.Seeds.Primary {
		t.Fatal("未撤销源码更改")
	}
	click(g.T("themeWorkbenchTabColors"))
	click("primary")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#9654ab")
	tt.Frame()
	if e.current().Seeds.Primary != "#9654ab" {
		t.Fatalf("主题色未更新 %q", e.current().Seeds.Primary)
	}
	click(g.T("themeWorkbenchUndo"))
	if e.current().Seeds.Primary == "#9654ab" {
		t.Fatal("未能撤销连续输入")
	}
	click(g.T("themeWorkbenchUndo"))
	if len(e.doc.Peek().Variants) != 1 {
		t.Fatal("未能撤销配对")
	}
	click(g.T("themeWorkbenchBack"))
	click(g.T("commonCancel"))
	if g.editor.Peek() == nil {
		t.Fatal("取消丢弃后应保留草稿")
	}
	click(g.T("themeWorkbenchBack"))
	click(g.T("commonConfirm"))
	if g.editor.Peek() != nil {
		t.Fatal("确认后应返回画廊")
	}
	if writes := tt.OwnedWrites(); len(writes) > 0 {
		t.Errorf("错误位置写入信号 %v", writes)
	}
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("存在未跟踪读取 %v", reads)
	}
}

func TestCommunityCopyPreservesAssets(t *testing.T) {
	v := baseVariant("dawn", "Dawn", "light")
	v.Wallpapers.Home = &model.ThemeWallpaperSpec{Src: "assets/home.svg", Opacity: .5, OpacityDefault: .6, OpacityStrong: .2}
	pack := model.EditableThemePack{PackID: "dawn", ReadOnly: true, Variants: []model.EditableThemeVariant{v},
		Manifest:      model.ThemePackManifest{DisplayName: "Dawn", UID: "artist/dawn", ComposerPet: &model.ThemeComposerPet{Sprite: "assets/pet.png"}},
		WallpaperURLs: map[string]string{"assets/home.svg": "home"}, PetSpriteURLs: map[string]string{"assets/pet.png": "sprite"}}
	var e *workbench
	tt := ui.NewTester(func() {
		g := newGallery(kit.NewPage(nil, nil, "zh-CN", false, nil))
		g.editPack(card{ThemePackSummary: model.ThemePackSummary{Source: community, PackID: "dawn", UID: "artist/dawn"}}, pack)
		e = g.editor.Peek()
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	e.change("", func(d *draft, v *model.EditableThemeVariant) { assignImage(d, v, "home", "new", ".png", 0) })
	d := e.doc.Peek()
	if d.PackID == "dawn" || d.SourcePackID != "dawn" || d.Manifest.UID != "local/"+d.PackID || d.Manifest.ComposerPet == nil || d.InlineWallpapers["assets/pet.png"] != "sprite" {
		t.Fatal("社区主题副本身份或精灵丢失")
	}
	if wallOpacity(*e.current().Wallpapers.Home, true) != .2 || v.Wallpapers.Home.Src != "assets/home.svg" {
		t.Fatal("替换壁纸破坏原包或强对比度")
	}
	e.undo()
	if !e.doc.Peek().readOnly || e.doc.Peek().dirty || e.current().ID != v.ID || e.current().Wallpapers.Home.Src != "assets/home.svg" {
		t.Fatal("撤销后未恢复只读原版")
	}
}

func TestGalleryFilteringAndActionTargets(t *testing.T) {
	var g *gallery
	tt := ui.NewTester(func() {
		g = newGallery(kit.NewPage(nil, nil, "zh-CN", false, nil))
		g.loading = ui.NewSignal(false)
		g.fetching = ui.NewSignal(false)
		g.local = ui.NewSignal(&model.ThemeCatalogSnapshot{DiscoverAppPlugins: true, Packs: []model.ThemePackSummary{
			{Source: plugin, PackID: "installed-id", DisplayName: "Aurora", CanUninstall: true, HasLight: true, HasDark: true, InstalledInApp: true},
			{Source: model.ThemeSourcePack, PackID: "installed-id", DisplayName: "Legacy"},
		}})
		g.cloud = ui.NewSignal(&model.CommunityThemeCatalog{Themes: []model.CommunityThemeItem{
			{ID: "catalog-id", UID: "artist/name", InstalledPackID: "installed-id", InstalledInApp: true, HasLight: true, HasDark: true, DisplayName: "Dawn", HasComposerPet: true, AuthorName: "Artist", SearchAliases: []string{"sunrise"},
				Variants: []model.ThemeVariantSummary{{Mode: "dark", Preview: model.ThemePreviewPalette{Background: "#121212", Foreground: "#efefef", Primary: "#bedffe"}}}},
			{ID: "another-id", DisplayName: "Sunset", AuthorName: "Other"},
		}})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(g.view)
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	click := func(key string) {
		t.Helper()
		if err := tt.Click(g.T(key)); err != nil {
			t.Fatalf("%s %v %q", key, err, tt.Texts())
		}
		tt.Advance(time.Second)
	}
	if g.tab.Peek() != discover {
		t.Fatal("画廊应默认进入主题广场")
	}
	click("hostThemeTabDiscover")
	if !tt.HasText("Dawn") || !tt.HasText("Sunset") {
		t.Fatal("社区卡片未显示")
	}
	click("hostThemeFilterPet")
	if !tt.HasText("Dawn") || tt.HasText("Sunset") {
		t.Fatal("精灵筛选未生效")
	}
	tt.Resize(780, 600)
	tt.Frame()
	click("hostThemeApplyBtn")
	if c := g.apply.Peek(); c == nil || c.installedID() != "installed-id" {
		t.Fatal("社区安装目录未正确映射")
	}
	if !tt.HasText(g.T("hostThemeApplyLightOption")) || !tt.HasText(g.T("hostThemeApplyDarkOption")) {
		t.Fatalf("模式下拉菜单缺少浅色/暗色选项: %q", tt.Texts())
	}
	if tt.HasText(g.T("hostThemeModeBoth")) {
		t.Fatalf("模式下拉菜单不应再包含冗余双模式选项: %q", tt.Texts())
	}
	click("commonCancel")
	if g.apply.Peek() != nil {
		t.Fatal("取消后主题菜单状态未清理")
	}
	click("hostThemeApplyBtn")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if g.apply.Peek() != nil {
		t.Fatal("Escape 关闭菜单后仍保留应用目标")
	}
	click("hostThemeApplyBtn")
	g.query.Set("no-such-theme")
	tt.Advance(time.Second)
	if g.apply.Peek() != nil {
		t.Fatal("筛选移除当前卡片后仍保留应用目标")
	}
	click("hostThemeClearFilterBtn")
	click("hostThemeSearchPlaceholder")
	tt.Type("sunrise")
	tt.Frame()
	if !tt.HasText("Dawn") || tt.HasText("Sunset") {
		t.Fatal("主题别名搜索未生效")
	}
	click("hostThemeBatchBtn")
	if err := tt.Click("Dawn"); err != nil {
		t.Fatal(err)
	}
	if !g.selection.PeekHas(community + ":catalog-id") {
		t.Fatal("批量选择未写入")
	}
	if !tt.HasText(g.count("hostThemeBatchUninstallBtn", 1)) {
		t.Fatal("已安装的社区主题未匹配到可卸载的本地插件")
	}
	locked := *g.local.Peek()
	locked.Packs = append([]model.ThemePackSummary(nil), locked.Packs...)
	locked.Packs[0].CanUninstall = false
	g.local.Set(&locked)
	tt.Frame()
	if tt.HasText(g.count("hostThemeBatchUninstallBtn", 1)) {
		t.Fatal("本地权限变化后仍允许卸载")
	}
	click("hostThemeTabLocal")
	if g.selection.PeekLen() != 0 || !tt.HasText("Legacy") {
		t.Fatal("跨来源保留了过期选择")
	}
	if writes := tt.OwnedWrites(); len(writes) > 0 {
		t.Errorf("错误位置写入信号 %v", writes)
	}
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("存在未跟踪读取 %v", reads)
	}
}

func TestGalleryLoadRecovery(t *testing.T) {
	var g *gallery
	tt := ui.NewTester(func() {
		g = newGallery(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(g.view)
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	if tt.HasText(g.T("hostThemeFilterEmpty")) {
		t.Fatal("加载过程中错误显示了筛选空态")
	}
	g.loading.Set(false)
	g.fetching.Set(false)
	g.cloud.Set(&model.CommunityThemeCatalog{Error: "offline"})
	tt.Frame()
	if !tt.HasText(g.T("hostThemeCommunityRetryBtn")) || tt.HasText(g.T("hostThemeFilterEmpty")) {
		t.Fatal("首次拉取失败应只显示错误和重试")
	}
	g.cloud.Set(&model.CommunityThemeCatalog{Error: "offline", FromCache: true, Themes: []model.CommunityThemeItem{{ID: "cached", DisplayName: "Aurora"}}})
	tt.Frame()
	if !tt.HasText(g.T("hostThemeCommunityOfflineNotice")) || !tt.HasText("Aurora") {
		t.Fatal("离线回退时应保留缓存主题")
	}
	g.cloud.Set(&model.CommunityThemeCatalog{Themes: []model.CommunityThemeItem{{ID: "live", DisplayName: "Dawn"}}})
	tt.Advance(time.Second)
	if tt.HasText(g.T("hostThemeCommunityRetryBtn")) || tt.HasText("Aurora") || !tt.HasText("Dawn") {
		t.Fatal("重新拉取后仍停留在旧状态")
	}
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("未跟踪读取 %v", reads)
	}
}

func TestAnimatedSVGClipsSpriteBeforeMovingAndFlipping(t *testing.T) {
	// 用两行两列不同颜色模拟划水和变姿势。第二行左右异色，便于核对转身。
	sheet := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			col := color.RGBA{R: 255, A: 255}
			if x >= 16 {
				col = color.RGBA{G: 255, A: 255}
			}
			if y >= 16 && x < 8 {
				col = color.RGBA{B: 255, A: 255}
			}
			sheet.SetRGBA(x, y, col)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><style>
	.swim{animation:swim 4s linear infinite} @keyframes swim{from{transform:translateX(0)}to{transform:translateX(40px)}}
	.face{animation:face 4s steps(1,end) infinite} @keyframes face{0%,90%{transform:scaleX(1)}49%{transform:scaleX(-1)}}
	.row{animation:row 4s steps(1,end) infinite} @keyframes row{0%{transform:translateY(0)}50%{transform:translateY(-16px)}}
	.step{animation:step 1s steps(2,end) infinite} @keyframes step{to{transform:translateX(-32px)}}
	</style><defs><clipPath id="cell"><path d="M0 0h16v16H0z"/></clipPath></defs>
	<g transform="translate(20 20)"><g class="swim"><g class="face"><g transform="translate(-8 -8)">
	<g clip-path="url(#cell)"><g class="row"><g class="step"><image width="32" height="32" href="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"/></g></g></g></g></g></g></g></svg>`
	motion := previewMotion([]byte(svg), 100, true)
	if motion == nil {
		t.Fatal("精灵图未生成动画")
	}
	tt := ui.NewTester(func() { motion.CoverView().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 100, 40)
	defer tt.Close()
	tt.Frame()
	if p := tt.Image().RGBAAt(17, 20); p.R != 255 || p.G != 0 {
		t.Fatalf("第一帧错误 %v", p)
	}
	tt.Advance(750 * time.Millisecond)
	if p := tt.Image().RGBAAt(24, 20); p.G != 255 || p.R != 0 {
		t.Fatalf("移动时未切换列 %v", p)
	}
	tt.Advance(1500 * time.Millisecond)
	img := tt.Image()
	if a, b := img.RGBAAt(39, 20), img.RGBAAt(47, 20); a.R != 255 || a.G != 0 || b.B != 255 || b.R != 0 {
		t.Fatalf("未同时完成换行和翻转 %v %v", a, b)
	}
}

// 对话层排在大量装饰动画之后。人物转身时，另一帧的图形仍可被镜像复用。
func TestPreviewPathVariable(t *testing.T) {
	const css = `.track {offset-path:var(--routeA)} .speed {animation:go 4s linear infinite}
	@keyframes go {from{offset-distance:0%}to{offset-distance:100%}}`
	const style = `--other:path('M0 0L0 80');--routeA:path('M0 0L80 0');animation-delay:-500ms`
	hints := parseCSSMotionHints(css, nil)
	base, _, ok := evalMotionTransform("track speed", style, hints)
	pose := offsetPose("track speed", style, hints)
	if !ok || base.e != 10 || pose == nil {
		t.Fatal("应按 offset-path 引用的变量和延迟定位")
	}
	if m, _ := pose(1); m.X != 20 || m.Y != 0 {
		t.Fatal("应使用声明的时长沿路径运动")
	}
	if offsetPose("speed", style, hints) != nil {
		t.Fatal("未被引用的变量不能触发路径动画")
	}
}

func TestPreviewVectorStyles(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 60"><style>
	.faint, #beacon {opacity:0;animation:2000ms linear infinite blink}
	@keyframes blink {0%,100%{opacity:0}25%,75%{opacity:1}}
	</style><rect width="100" height="60" fill="white"/>
	<rect id="beacon" style="animation-delay:-1s" width="40" height="60"/>
	<g style="opacity:0;animation-name:blink;animation-duration:2s;animation-iteration-count:infinite">
	<circle cx="80" cy="30" r="15"/></g></svg>`
	motion := previewMotion([]byte(svg), 200, false)
	if motion == nil {
		t.Fatal("小型纯矢量图应按 CSS 播放")
	}
	tt := ui.NewTester(func() { motion.CoverView().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 100, 60)
	defer tt.Close()
	tt.Frame()
	if img := tt.Image(); img.RGBAAt(20, 30).R > 20 || img.RGBAAt(80, 30).R < 240 {
		t.Fatal("ID 选择器与行内延迟未生效")
	}
	tt.Advance(time.Second)
	if img := tt.Image(); img.RGBAAt(20, 30).R < 240 || img.RGBAAt(80, 30).R > 20 {
		t.Fatal("行内动画属性未按周期生效")
	}
}

func TestPreviewDialogueTimeline(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><style>
	.glow{animation:glow 1s linear infinite}
	@keyframes glow{from{opacity:.5}to{opacity:1}}
	.left, .right{opacity:0;animation:talk 8s linear infinite}
	.left{animation-delay:-1s}
	.right{animation-name:short;animation-delay:3s}
	@keyframes talk{0%,50%,100%{opacity:0;transform:translateY(2px)}10%,40%{opacity:1;transform:none}}
	@keyframes short{0%,25%,100%{opacity:0}5%,20%{opacity:1}}
	.actor{animation:move 8s linear infinite}
	@keyframes move{from{transform:translateX(0)}to{transform:translateX(16px)}}
	</style><rect width="200" height="100" fill="#fff"/>` +
		strings.Repeat(`<circle class="glow" cx="5" cy="90" r="2"/>`, 32) + `
	<g class="actor"><g class="left"><g id="line"><rect x="10" y="10" width="50" height="26" fill="red"/>
	<text x="24" y="28" font-size="16" fill="black">Hi</text></g></g>
	<g class="right"><use href="#line" transform="translate(180 0) scale(-1 1)"/></g></g></svg>`
	motion := previewMotion([]byte(svg), 200, false)
	if motion == nil {
		t.Fatal("对话动画丢失")
	}
	tt := ui.NewTester(func() { motion.CoverView().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 200, 100)
	defer tt.Close()
	tt.Frame()
	first := tt.Image()
	if first.RGBAAt(15, 20).G > 20 || first.RGBAAt(140, 20).G < 240 {
		t.Fatal("首轮应只显示提前出场的左侧气泡")
	}
	ink := false
	for y := 14; y < 33; y++ {
		for x := 21; x < 47; x++ {
			if first.RGBAAt(x, y).R < 100 {
				ink = true
			}
		}
	}
	if !ink {
		t.Fatal("气泡里缺少台词文字")
	}
	tt.Advance(4 * time.Second)
	next := tt.Image()
	if next.RGBAAt(25, 20).G < 240 || next.RGBAAt(123, 20).G < 240 || next.RGBAAt(135, 20).G > 20 {
		t.Fatal("左侧应退场，右侧应随父层移动并显示镜像图形")
	}
	tt.Advance(1500 * time.Millisecond)
	if tt.Image().RGBAAt(145, 20).G < 240 {
		t.Fatal("独立 animation-name 指定的短台词未按时退场")
	}
	tt.Advance(2500 * time.Millisecond)
	if tt.Image().RGBAAt(15, 20).G > 20 {
		t.Fatal("下一轮未恢复左侧对话")
	}
}

func TestCustomizePrimaryButtonHoverContrast(t *testing.T) {
	contrast := func(a, b color.RGBA) float64 {
		lum := func(c color.RGBA) float64 {
			ch := func(v uint8) float64 {
				x := float64(v) / 255
				if x <= .03928 {
					return x / 12.92
				}
				x = (x + .055) / 1.055
				return x * x * x
			}
			return .2126*ch(c.R) + .7152*ch(c.G) + .0722*ch(c.B)
		}
		x, y := lum(a)+.05, lum(b)+.05
		return max(x, y) / min(x, y)
	}
	bestContrast := func(img *image.RGBA, r ui.Rect) (bg, fg color.RGBA, best float64) {
		scale := float32(img.Bounds().Dx()) / 220
		x0, y0 := int((r.X+4)*scale), int((r.Y+3)*scale)
		x1, y1 := int((r.X+r.W-4)*scale), int((r.Y+r.H-3)*scale)
		bg = img.RGBAAt(int((r.X+5)*scale), int((r.Y+r.H/2)*scale))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				px := img.RGBAAt(x, y)
				if ratio := contrast(bg, px); ratio > best {
					best, fg = ratio, px
				}
			}
		}
		return bg, fg, best
	}
	tt := ui.NewTester(func() {
		kit.ApplyTheme(model.AppConfig{ThemeMode: "light", ThemePalette: "white"})
		ui.Row().Style(s.Padding(12), s.Gap(8)).Children(func() {
			primary("download", "Install", nil)
			outline("list-checks", "Batch", nil)
		})
	}, 220, 56)
	defer tt.Close()
	tt.SetScale(2)
	tt.Frame()
	for _, label := range []string{"Install", "Batch"} {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("未找到 %s 按钮", label)
		}
		if bg, fg, ratio := bestContrast(tt.Image(), rect); ratio < 4.5 {
			t.Fatalf("%s 静息态对比度不足 %.2f (bg=%v fg=%v)", label, ratio, bg, fg)
		}
		if err := tt.Hover(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(250 * time.Millisecond)
		if bg, fg, ratio := bestContrast(tt.Image(), rect); ratio < 4.5 {
			t.Fatalf("%s 悬停态对比度不足 %.2f (bg=%v fg=%v)", label, ratio, bg, fg)
		}
	}
}

func TestPreviewNestedSVGSpriteAndCompoundTransform(t *testing.T) {
	// 2 帧竖条精灵表：第 1 帧左红右黑，第 2 帧左蓝右绿，检验嵌套 <svg> 切帧、水平镜像和 rotate·scale·rotate 组合变换。
	sheet := image.NewRGBA(image.Rect(0, 0, 16, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 16; x++ {
			switch {
			case y < 16 && x < 8:
				sheet.Set(x, y, color.RGBA{R: 255, A: 255})
			case y < 16:
				sheet.Set(x, y, color.RGBA{R: 20, G: 20, B: 20, A: 255})
			case x < 8:
				sheet.Set(x, y, color.RGBA{B: 255, A: 255})
			default:
				sheet.Set(x, y, color.RGBA{G: 255, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 60"><style>
	.pulse{animation:pulse 2s steps(1) infinite}
	@keyframes pulse{0%{transform:rotate(0deg) scale(1,1) rotate(0deg)}50%{transform:rotate(90deg) scale(1,1) rotate(-90deg)}100%{transform:rotate(0deg) scale(1,1) rotate(0deg)}}
	.bell{animation:bell 2s steps(1) infinite}
	@keyframes bell{0%{transform:translateY(-16px)}50%{transform:translateY(0px)}100%{transform:translateY(-16px)}}
	</style><rect width="80" height="60" fill="#000"/>
	<g transform="translate(40 30) scale(-1 1) translate(-40 -30)">
	<g class="pulse" style="transform-origin:40px 30px">
	<svg x="32" y="22" width="16" height="16"><image class="bell" width="16" height="32" preserveAspectRatio="none" href="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"/></svg>
	</g></g></svg>`

	motion := previewMotion([]byte(svg), 160, true)
	if motion == nil {
		t.Fatal("嵌套 <svg> 精灵表未生成预览动画")
	}
	tt := ui.NewTester(func() { motion.CoverView().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 80, 60)
	defer tt.Close()
	tt.Frame()
	img0 := tt.Image()
	// t=0: translateY(-16px) 选中第 2 帧（左蓝右绿），经 scale(-1 1) 镜像后变为左绿右蓝，且保持在 y=22..38 框内不向上飞出。
	if left, right := img0.RGBAAt(35, 30), img0.RGBAAt(44, 30); left.G < 200 || right.B < 200 {
		t.Fatalf("首帧镜像切帧错误: left=%v right=%v", left, right)
	}
	if above := img0.RGBAAt(40, 14); above.G > 20 || above.B > 20 || above.R > 20 {
		t.Fatalf("精灵帧不应位移到嵌套 <svg> 裁剪框之外: above=%v", above)
	}
	tt.Advance(1100 * time.Millisecond)
	img1 := tt.Image()
	// t=1.1s: 切换至第 1 帧（左红右黑），镜像后右侧应为红色。
	if right := img1.RGBAAt(44, 30); right.R < 200 || right.B > 30 {
		t.Fatalf("切帧后未显示镜像第 1 帧: right=%v", right)
	}
}

func TestStudioAppearanceBarInCustomize(t *testing.T) {
	var g *gallery
	tt := ui.NewTester(func() {
		g = newGallery(kit.NewPage(nil, nil, "zh-CN", false, nil))
		g.local = ui.NewSignal(&model.ThemeCatalogSnapshot{DiscoverAppPlugins: true})
		g.loading = ui.NewSignal(false)
		g.fetching = ui.NewSignal(false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(g.view)
	}, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click(g.T("settingsTheme")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click(g.T("settingsThemeLight")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if g.studioMode.Peek() != "light" {
		t.Fatalf("点击浅色未更新 Studio 模式，实际 %q", g.studioMode.Peek())
	}
	if err := tt.Click(g.T("paletteGreen")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if g.studioPalette.Peek() != "green" {
		t.Fatalf("点击配色未更新 Studio 主题色，实际 %q", g.studioPalette.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(250 * time.Millisecond)
	if g.studioOpen.Peek() {
		t.Fatal("按 Escape 后 Studio 外观浮层未关闭")
	}
	if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Fatalf("响应式绑定不正确，读取 %v，写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}
