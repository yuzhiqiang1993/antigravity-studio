package customize

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var slots = []string{"home", "chat", "chatColumn", "background"}

func wallSlot(w *model.ThemeWallpapersSpec, slot string) **model.ThemeWallpaperSpec {
	switch slot {
	case "home":
		return &w.Home
	case "chat":
		return &w.Chat
	case "chatColumn":
		return &w.ChatColumn
	default:
		return &w.Background
	}
}

func slotScene(slot string) int {
	if slot == "home" {
		return 0
	}
	return 1
}

func (e *workbench) wallpaperPanel() {
	// 三个标准槽位直接切换，旧版 background 仍可通过更多菜单编辑。
	index := ui.NewSignal(slices.Index(slots[:3], e.slot.Peek()))
	ui.Watch(e.slot.Get, func(slot, _ string) { index.Set(slices.Index(slots[:3], slot)) })
	kit.Toolbar(func() {
		bar := segmented(index, []string{"", "", ""}, slots[:3]...)
		bar.Label(e.T("themeWorkbenchTabWallpaper")).OnChange(func() {
			slot := slots[index.Peek()]
			e.slot.Set(slot)
			e.scene.Set(slotScene(slot))
			e.group = ""
		})
		kit.Spacer()
		kit.IconButton("ellipsis", e.T("hostThemeMoreActions"), nil).Menu(func(m *ui.Menu) {
			m.Item("background").Checked(e.slot.Peek() == "background").OnClick(func() { e.slot.Set("background"); e.scene.Set(1); e.group = "" })
		})
	})
	ui.DynamicOn(e.slot.Get, func(slot string) {
		hint := "background"
		switch slot {
		case "home":
			hint = e.T("themeWorkbenchSlotHomeHint")
		case "chat":
			hint = e.T("themeWorkbenchSlotChatHint")
		case "chatColumn":
			hint = e.T("themeWorkbenchSlotColumnHint")
		}
		ui.Text(hint).Style(kit.MutedStyle, s.FontSize(11.5), s.LineHeight(1.625), s.Margin(4, 0))
		v := e.current()
		wp := *wallSlot(&v.Wallpapers, slot)
		kit.Toolbar(func() {
			outline("image-plus", e.T("themeWorkbenchPickWallpaper"), func() { e.pickImage(slot, false) }).Style(s.Height(32))
			if wp != nil {
				action("trash-2", e.T("themeWorkbenchClearWallpaper"), func() {
					e.ConfirmDanger(e.T("themeWorkbenchClearWallpaper")+" · "+e.T("themeWorkbenchTabWallpaper"), slot, e.T("themeWorkbenchClearWallpaper"), func() {
						e.change("", func(_ *draft, v *model.EditableThemeVariant) { *wallSlot(&v.Wallpapers, slot) = nil })
						e.resetControls()
					})
				}).Style(s.Height(32), s.TextColor(s.Palette.Danger))
			}
		})
		if wp != nil {
			ui.Column().Style(s.Margin(4, 0), s.Padding(10), s.Gap(8), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7))).Children(func() { e.slotControls(slot, *wp) })
		}
		ui.Row().Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Padding(14, 0, 6, 0), s.MarginTop(8), s.Gap(6), s.Align(s.Center)).Children(func() {
			kit.Icon("palette", 11).Style(s.TextColor(s.Palette.Accent))
			ui.Text(e.T("themeImgStudioTitle")).Style(kit.MutedStyle, s.FontSize(11), s.FontWeight(s.Semibold))
		})
		ui.ButtonBase().Label(e.T("themeImgDropTitle")).Style(emptyStyle, s.Radius(12), s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(16), s.Hover(s.Background(s.Palette.Accent.Alpha(.05)), s.BorderColor(s.Palette.Accent)), feedback).OnFileDrop(func(paths []string) {
			if len(paths) > 0 {
				e.dropPhoto(paths[0], slot)
			}
		}).OnClick(func() { e.pickImage(slot, true) }).Children(func() {
			kit.Icon("upload", 16).Style(s.TextColor(s.Palette.Accent))
			ui.Text(e.T("themeImgDropTitle")).Style(s.FontSize(12), s.FontWeight(s.Medium))
			ui.Text(e.T("themeImgDropHint")).Style(kit.MutedStyle, s.TextAlign(s.Center), s.FontSize(11), s.LineHeight(1.625)).Tooltip("PNG / JPEG / WebP · ≤ 25 MiB → JPEG · 1600 × 900")
		})
		e.petPanel()
	})
}

func (e *workbench) slotControls(slot string, wp model.ThemeWallpaperSpec) {
	ui.Dynamic(func() {
		v := e.doc.Get().Variants[e.variant.Get()]
		spec := *wallSlot(&v.Wallpapers, slot)
		if spec == nil {
			return
		}
		art := e.picture(spec.Src, spec.Rendering == "pixelated")
		if art != nil && art.source != nil {
			strong := e.strong.Get()
			ui.Box().Style(s.Height(80), s.Width(s.Fill), s.Background(colorsFor(v, strong).bg), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Overflow(s.Clip)).Children(func() {
				drawStaticWallpaper(art, spec, v.Mode, strong, ui.Cover, slot == "home")
				if !e.Private {
					ui.Text(spec.Src).Style(s.Position(s.Absolute), s.Right(6), s.Bottom(4), s.MaxWidth(s.Percent(90)), s.Padding(2, 6), s.Font("monospace"), s.FontSize(10), s.SingleLine(true), s.TextColor(s.Hex("#fff")), s.Radius(4), s.Background(s.RGBA(0, 0, 0, .6))).Tooltip(spec.Src)
				}
			})
		}
		e.imageWarning(art)
	})
	mutate := func(group string, change func(*model.ThemeWallpaperSpec)) {
		e.change(group+slot, func(_ *draft, v *model.EditableThemeVariant) {
			ref := wallSlot(&v.Wallpapers, slot)
			next := **ref
			change(&next)
			*ref = &next
		})
	}
	for _, strong := range []bool{false, true} {
		label := e.T("themeWorkbenchWallpaperOpacity")
		if strong {
			label = e.T("themeWorkbenchStrongContrast") + " · " + label
		}
		alpha := ui.NewSignal(wallOpacity(wp, strong) * 100)
		if strong {
			ui.Watch(func() float64 {
				v := e.doc.Get().Variants[e.variant.Get()]
				if current := *wallSlot(&v.Wallpapers, slot); current != nil {
					return wallOpacity(*current, true) * 100
				}
				return 100
			}, func(value, _ float64) { alpha.Set(value) })
		}
		kit.Toolbar(func() {
			kit.Muted(label)
			kit.Spacer()
			ui.Textf("%.0f%%", alpha)
			if strong {
				kit.IconButton("rotate-ccw", e.T("commonReset"), func() {
					mutate("strong", func(w *model.ThemeWallpaperSpec) { w.Opacity = wallOpacity(*w, false); w.OpacityStrong = 0 })
				})
			}
		})
		ui.Slider(alpha, 1, 100).Label(label).Style(s.Width(s.Fill)).OnChange(func() {
			mutate(label, func(w *model.ThemeWallpaperSpec) {
				value := alpha.Peek() / 100
				if strong {
					w.OpacityDefault = wallOpacity(*w, false)
					w.OpacityStrong = value
					e.strong.Set(true)
				} else {
					w.Opacity = value
					w.OpacityDefault = value
					e.strong.Set(false)
				}
			})
		})
	}
	options := []string{"auto", "pixelated"}
	render := ui.NewSignal(max(0, slices.Index(options, wp.Rendering)))
	kit.Toolbar(func() {
		kit.Muted(e.T("themeWorkbenchWallpaperRendering"))
		kit.Spacer()
		segmented(render, []string{"", ""}, e.T("themeWorkbenchRenderSmooth"), e.T("themeWorkbenchRenderPixel")).Label(e.T("themeWorkbenchWallpaperRendering")).OnChange(func() {
			mutate("render", func(v *model.ThemeWallpaperSpec) { v.Rendering = options[render.Peek()] })
		})
	})
}

func (e *workbench) pickImage(slot string, edit bool) {
	svc, title := e.Svc, e.T("themeWorkbenchPickWallpaper")
	var picked model.PickedThemeWallpaper
	var photo *photograph
	decodeFailed := e.T("themeImgDecodeFailed")
	e.Do(writeKey, func() error {
		var err error
		picked, err = svc.PickThemeWallpaperFile(title)
		if err != nil || picked.DataURL == "" || !edit {
			return err
		}
		mime, raw := imageData(picked.DataURL)
		photo = loadPhoto(raw, mime, slot)
		if photo == nil {
			return fmt.Errorf("%s · %s", decodeFailed, mime)
		}
		return nil
	}, func() {
		if picked.DataURL == "" {
			return
		}
		if edit {
			e.photo.Set(photo)
			return
		}
		e.change("", func(d *draft, v *model.EditableThemeVariant) {
			assignImage(d, v, slot, picked.DataURL, strings.ToLower(filepath.Ext(picked.FileName)), 0)
		})
		e.showSlot(slot)
	})
}

func (e *workbench) showSlot(slot string) {
	e.slot.Set(slot)
	e.wallpapers.Set(true)
	e.scene.Set(slotScene(slot))
	e.resetControls()
}

func assignImage(d *draft, v *model.EditableThemeVariant, slot, data, ext string, opacity float64) {
	ref := wallSlot(&v.Wallpapers, slot)
	spec := model.ThemeWallpaperSpec{Rendering: "auto", Opacity: .85}
	if *ref != nil {
		spec = **ref
	}
	if opacity > 0 {
		spec = model.ThemeWallpaperSpec{Rendering: "auto", Opacity: opacity}
	}
	// 按内容命名，防止两个变体使用相同原文件名时互相覆盖，也保留撤销前的素材。
	spec.Src = d.imageAsset(data, ext)
	*ref = &spec
}

func (d *draft) imageAsset(data, ext string) string {
	sum := sha256.Sum256([]byte(data))
	src := fmt.Sprintf("assets/studio-%x%s", sum[:12], ext)
	d.InlineWallpapers = maps.Clone(d.InlineWallpapers)
	d.InlineWallpapers[src] = data
	return src
}
