package customize

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type draft struct {
	model.SaveThemePackDraftRequest
	dirty, readOnly bool
}

type revision struct {
	snapshot *draft
	index    int
}

type workbench struct {
	*gallery
	original                                      card
	doc                                           *ui.Signal[*draft]
	variant, scene, tab, rebuild                  *ui.Signal[int]
	strong, wallpapers, sidebar, expanded, follow *ui.Signal[bool]
	slot, pose, stage, sourceIssue                *ui.Signal[string]
	history                                       []revision
	group                                         string
	sources                                       map[string]string
	pictures                                      map[artKey]*ui.Signal[*artwork]
	warnings                                      []string
	photo                                         *ui.Signal[*photograph]
}

func (g *gallery) create() {
	id, name := uniqueIdentity("custom-theme", g.T("themeWorkbenchDefaultName"), g.local.Peek().Packs)
	mode := "dark"
	if !ui.Current().Theme().Dark {
		mode = "light"
	}
	manifest := model.ThemePackManifest{Name: id, Slug: id, UID: "local/" + id, DisplayName: name, Version: "1.0.0", Description: g.T("themeWorkbenchDefaultDescription")}
	v := baseVariant(id, name, mode)
	g.editPack(card{}, model.EditableThemePack{PackID: id, Manifest: manifest, Variants: []model.EditableThemeVariant{v}})
}

func (g *gallery) open(c card) {
	svc := g.Svc
	g.openSequence++
	sequence := g.openSequence
	g.openingCard = c
	g.opening.Set(true)
	var pack model.EditableThemePack
	g.Load("theme-edit", func() error {
		var err error
		if c.Source == community {
			pack, err = svc.PreviewCommunityTheme(c.PackID)
		} else {
			pack, err = svc.GetEditableThemePack(c.Source, c.PackID)
			if err == nil {
				localPet(svc, &pack)
			}
		}
		return err
	}, func(err error) {
		if sequence != g.openSequence {
			return
		}
		g.opening.Set(false)
		if err != nil {
			if c.Source == community {
				err = publicFailure(err)
			}
			g.Error(errors.New(g.T("themeWorkbenchOpenFailed", "error", err.Error())))
			return
		}
		g.editPack(c, pack)
	})
}

func (g *gallery) editPack(c card, pack model.EditableThemePack) {
	if len(pack.Variants) == 0 {
		g.Error(errors.New(g.T("themeWorkbenchOpenFailed", "error", cmp.Or(strings.Join(pack.Warnings, "\n"), g.T("commonUnknownError")))))
		return
	}
	// 稀疏旧包缺失的核心值只在编辑快照中补齐，未修改时仍按原目录应用。
	pack.Variants = slices.Clone(pack.Variants)
	for i := range pack.Variants {
		fillCore(&pack.Variants[i])
	}
	assets := map[string]string{}
	maps.Copy(assets, pack.WallpaperURLs)
	maps.Copy(assets, pack.PetSpriteURLs)
	req := model.SaveThemePackDraftRequest{Target: plugin, PackID: pack.PackID, SourcePackID: c.PackID, SourceType: c.Source,
		Manifest: pack.Manifest, Variants: pack.Variants, InlineWallpapers: map[string]string{}}
	if c.Source == community {
		maps.Copy(req.InlineWallpapers, assets)
	}
	req.Manifest.DisplayName = cmp.Or(req.Manifest.DisplayName, c.title(), pack.PackID)
	mode := cmp.Or(c.ActiveHostMode, g.local.Peek().HostThemeMode)
	if mode != "light" && mode != "dark" {
		mode = "light"
		if ui.Current().Theme().Dark {
			mode = "dark"
		}
	}
	idx := slices.IndexFunc(pack.Variants, func(v model.EditableThemeVariant) bool { return v.Mode == mode })
	e := &workbench{gallery: g, original: c, sources: assets, pictures: make(map[artKey]*ui.Signal[*artwork]), warnings: pack.Warnings,
		doc:     ui.NewSignal(&draft{req, c.Source == "", pack.ReadOnly || c.Source == community}),
		variant: ui.NewSignal(max(0, idx)), scene: ui.NewSignal(0), tab: ui.NewSignal(0), rebuild: ui.NewSignal(0),
		strong: ui.NewSignal(false), wallpapers: ui.NewSignal(true), sidebar: ui.NewSignal(true), expanded: ui.NewSignal(false),
		follow: ui.NewSignal(c.ActiveHostMode == "both"), sourceIssue: ui.NewSignal(""), slot: ui.NewSignal("home"), pose: ui.NewSignal("idle"), stage: ui.NewSignal(""),
		photo: ui.NewSignal[*photograph](nil),
	}
	g.editor.Set(e)
}

func uniqueIdentity(base, label string, packs []model.ThemePackSummary) (string, string) {
	ids, labels := map[string]bool{}, map[string]bool{}
	for _, p := range packs {
		ids[strings.ToLower(p.PackID)] = true
		labels[p.DisplayName] = true
		for _, v := range p.Themes {
			labels[v.Label] = true
		}
	}
	base = strings.Trim(base[:min(57, len(base))], "-._")
	if base == "" {
		base = "custom-theme"
	}
	id, name := base, label
	for n := 2; ids[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	for n := 2; labels[name]; n++ {
		name = fmt.Sprintf("%s %d", label, n)
	}
	return id, name
}

// 副本保留源目录供服务复制资源，写入使用新 UID、目录和变体，避免改动原插件。
func (e *workbench) fork(d *draft) {
	base := cmp.Or(d.Manifest.Slug, d.PackID)
	base = strings.TrimRight(base[:min(50, len(base))], "-._") + "-copy"
	id, name := uniqueIdentity(base, e.T("themeWorkbenchCopyName", "name", d.Manifest.DisplayName), e.local.Peek().Packs)
	d.readOnly = false
	d.identify(id)
	d.rename(name)
	d.Manifest.I18n = nil
}

func (d *draft) identify(id string) {
	d.PackID = id
	d.Manifest.Name = id
	d.Manifest.UID = "local/" + id
	d.Manifest.Slug = id
	seen := map[string]int{}
	for i := range d.Variants {
		v := &d.Variants[i]
		seen[v.Mode]++
		v.ID = id + "-" + v.Mode
		if n := seen[v.Mode]; n > 1 {
			v.ID += "-" + strconv.Itoa(n)
		}
	}
}
func (d *draft) rename(name string) {
	d.Manifest.DisplayName = name
	for i := range d.Variants {
		d.Variants[i].Label = strings.TrimSpace(name)
	}
	if len(d.Manifest.I18n) > 0 {
		d.Manifest.I18n = maps.Clone(d.Manifest.I18n)
		for lang, entry := range d.Manifest.I18n {
			entry.DisplayName = ""
			entry.Labels = nil
			d.Manifest.I18n[lang] = entry
		}
	}
}

// 保存和撤销共享不可变快照。壁纸指针和资源表只在改动对应资源时复制。
func (e *workbench) change(group string, fn func(*draft, *model.EditableThemeVariant)) {
	prev, idx := e.doc.Peek(), e.variant.Peek()
	next := *prev
	next.Variants = slices.Clone(prev.Variants)
	if prev.readOnly {
		e.fork(&next)
	}
	fn(&next, &next.Variants[idx])
	if group == "" || group == "json" {
		next.trimUnusedImages()
	}
	if group == "" || e.group != group {
		e.history = append(e.history, revision{prev, idx})
		if len(e.history) > 30 {
			e.history = slices.Delete(e.history, 0, 1)
		}
	}
	e.group = group
	next.dirty = true
	e.doc.Set(&next)
}
func (e *workbench) resetControls() { e.group = ""; e.rebuild.Update(func(n int) int { return n + 1 }) }
func (e *workbench) undo() {
	if e.busy() {
		return
	}
	if e.sourceIssue.Peek() != "" {
		e.beforeSourceChange(e.resetControls)
		return
	}
	if len(e.history) == 0 {
		return
	}
	n := len(e.history) - 1
	r := e.history[n]
	e.history = slices.Delete(e.history, n, n+1)
	e.variant.Set(r.index)
	e.doc.Set(r.snapshot)
	e.resetControls()
}
func (e *workbench) close() {
	e.beforeLeave(func() { e.editor.Set(nil) })
}
func (e *workbench) beforeLeave(done func()) {
	if e.busy() {
		return
	}
	if e.doc.Peek().dirty || e.sourceIssue.Peek() != "" {
		e.ConfirmDanger(e.T("themeWorkbenchDiscardTitle"), e.T("themeWorkbenchDiscardMsg"), e.T("commonDiscardChanges"), done)
	} else {
		done()
	}
}

var headerStyle = s.Of(kit.ToolbarStyle, s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Dynamic(func() s.Attr {
	bar := kit.TitleBar().Get()
	return s.Of(s.MinHeight(max(58, bar.Height)), s.Padding(8, 20+bar.Right, 8, 20))
}))

func (e *workbench) view() {
	c := ui.Current()
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if !c.FocusTakesText() {
			e.undo()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if !e.busy() && e.doc.Peek().dirty {
			e.save(false)
		}
	})
	ui.Watch(e.canCompare, func(paired, _ bool) {
		if !paired {
			e.follow.Set(false)
			if e.scene.Peek() == 2 {
				e.scene.Set(0)
			}
		}
	})
	e.topBar()
	body := ui.Row().Style(s.Grow(1), s.Height(0), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Stretch), s.Enter(s.Opacity(.35)), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: quick}}))
	size := body.Size()
	narrow := ui.NewMemo(func() bool { w := size.Get().Width; return w > 0 && w < 896 })
	body.Scrollbars(false).Style(s.Overflow(s.Clip), s.When(narrow, s.Direction(s.Vertical), s.Overflow(s.Scroll))).Children(func() {
		ui.Column().Style(s.Width(0), s.Grow(1), s.Height(s.Fill), s.Padding(20), s.Gap(12), s.When(narrow, s.Width(s.Fill), s.Height(500), s.NoShrink(true), s.Padding(16))).Children(func() { ui.Show(func() bool { return !e.expanded.Get() }, e.stageView) })
		ui.Column().Style(s.NoShrink(true), s.Background(func() s.Color { return kit.Colors().Surface }), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Dynamic(func() s.Attr {
			if narrow.Get() {
				return s.Of(s.Width(s.Fill), s.Height(600), s.BorderWidth(1, 0, 0, 0))
			}
			w := 356
			if size.Get().Width >= 1152 {
				w = 392
			}
			return s.Of(s.Width(w), s.Height(s.Fill), s.BorderWidth(0, 0, 0, 1))
		})).Disabled(e.busy).Children(e.inspector)
	})
	ui.Dialog(e.expanded, func(panel ui.Element) {
		kit.StyleDialogPanel(panel, e.T("themeWorkbenchFullscreen"), 0, .96).Style(s.Width(s.Percent(97)), s.MaxWidth(s.Percent(97)), s.Height(s.Percent(96)), s.Padding(16), s.Gap(12))
		e.stageView()
	})
	ui.DialogFor(e.photo, e.imageStudio)
}

func (e *workbench) topBar() {
	ui.Row().DragWindow().Style(headerStyle).Children(func() {
		outline("arrow-left", e.T("themeWorkbenchBack"), e.close).Disabled(e.busy).Style(s.Height(32))
		name := ui.NewSignal(e.Mask(e.doc.Peek().Manifest.DisplayName))
		ui.Watch(func() string { return e.Mask(e.doc.Get().Manifest.DisplayName) }, func(value, _ string) { name.Set(value) })
		ui.TextInput(name).Label(e.T("themeWorkbenchDisplayName")).OnChange(func() {
			e.change("title", func(d *draft, _ *model.EditableThemeVariant) { d.rename(name.Peek()) })
		}).Disabled(func() bool {
			return e.busy() || e.Private && e.Mask(e.doc.Get().Manifest.DisplayName) != e.doc.Get().Manifest.DisplayName
		}).Style(s.Width(180), s.MinWidth(110), s.Padding(4, 8), s.FontSize(15), s.FontWeight(s.Semibold), s.BorderColor(s.Transparent), s.Background(s.Transparent), s.Hover(s.BorderColor(s.Palette.Border)), s.Focused(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Surface)))
		ui.Show(func() bool { return e.doc.Get().dirty || e.sourceIssue.Get() != "" }, func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Hex("#f59e0b"))).Tooltip(e.T("themeWorkbenchUnsaved"))
		})
		ui.DynamicOn(func() string {
			var modes strings.Builder
			for _, v := range e.doc.Get().Variants {
				modes.WriteString(v.Mode)
				modes.WriteByte('/')
			}
			return modes.String()
		}, func(string) { e.variants() })
		kit.Spacer()
		ui.Show(func() bool { return e.doc.Get().readOnly }, func() { kit.Muted(e.T("themeWorkbenchSaveRemix")) })
		ui.Row().Style(s.MarginLeft(s.AutoMargin), s.Wrap(true), s.MaxWidth(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
			kit.IconButton("undo-2", e.T("themeWorkbenchUndo"), e.undo).Disabled(func() bool {
				e.doc.Get()
				return e.busy() || len(e.history) == 0 && e.sourceIssue.Get() == ""
			})
			ui.Dynamic(e.saveButtons)
		})
	})
}

func (e *workbench) variants() {
	d := e.doc.Peek()
	var names, icons []string
	var light, dark bool
	for _, v := range d.Variants {
		light = light || v.Mode == "light"
		dark = dark || v.Mode == "dark"
		names = append(names, e.mode(v.Mode))
		if v.Mode == "light" {
			icons = append(icons, "sun")
		} else {
			icons = append(icons, "moon")
		}
	}
	if len(names) <= 2 && (len(names) == 1 || light && dark) {
		selected := ui.NewSignal(e.variant.Peek())
		ui.Watch(e.variant.Get, func(i, _ int) { selected.Set(i) })
		segmented(selected, icons, names...).Label(e.T("hostThemeApplyPickModeTitle")).Disabled(e.busy).OnChange(func() {
			idx := selected.Peek()
			selected.Set(e.variant.Peek())
			e.beforeSourceChange(func() { e.variant.Set(idx); e.resetControls() })
		})
	} else {
		ui.Button(func() string { return names[e.variant.Get()] }).Menu(func(m *ui.Menu) {
			for i, v := range e.doc.Peek().Variants {
				label := names[i] + " · " + e.Mask(v.Label)
				if !e.Private {
					label += " (" + v.ID + ")"
				}
				m.Item(label).Checked(i == e.variant.Peek()).OnClick(func() {
					e.beforeSourceChange(func() { e.variant.Set(i); e.resetControls() })
				})
			}
		}).Disabled(e.busy)
	}
	if light && dark {
		kit.Checkbox(e.follow, e.T("hostThemeModeLight")+" + "+e.T("hostThemeModeDark")).Tooltip(func() string { return e.T("hostThemeApplyBtn") + " · " + e.mode(e.local.Get().HostThemeMode) }).Disabled(e.busy).Style(s.FontSize(11))
		return
	}
	key := "themeWorkbenchGenerateLight"
	if light {
		key = "themeWorkbenchGenerateDark"
	}
	action("plus", e.T(key), func() {
		e.beforeSourceChange(func() {
			e.change("", func(d *draft, v *model.EditableThemeVariant) { d.Variants = append(d.Variants, paired(*v, d.PackID)) })
			e.variant.Set(len(e.doc.Peek().Variants) - 1)
			e.resetControls()
		})
	}).Label("+ "+e.T(key)).Tooltip(e.T("themeWorkbenchAddPairedHint")).Disabled(e.busy).Style(s.TextColor(s.Palette.Accent), s.FontSize(11))
}

func (e *workbench) inspector() {
	ui.Column().Style(s.Padding(10, 14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
		labels := []string{e.T("themeWorkbenchTabColors"), e.T("themeWorkbenchTabWallpaper"), e.T("themeWorkbenchTabSyntax"), e.T("themeWorkbenchTabSource")}
		selected := ui.NewSignal(e.tab.Peek())
		ui.Watch(e.tab.Get, func(i, _ int) { selected.Set(i) })
		bar := kit.Segmented(selected, labels...).FillEqually()
		for i, label := range labels {
			bar.Choice(i).Tooltip(label).Style(s.PaddingX(4))
		}
		bar.Label(e.T("hostThemePreviewBtn")).OnChange(func() {
			idx := selected.Peek()
			selected.Set(e.tab.Peek())
			e.beforeSourceChange(func() {
				e.tab.Set(idx)
				e.group = ""
				switch idx {
				case 1:
					e.scene.Set(slotScene(e.slot.Peek()))
				case 2:
					e.scene.Set(1)
				}
			})
		})
	})
	motion := kit.TabMotion(e.tab.Get)
	ui.DynamicOn(func() [2]int { return [2]int{e.tab.Get(), e.variant.Get()} }, func(k [2]int) {
		scroll := ui.ScrollView().Scrollbars(false).Style(motion, s.Grow(1), s.Gap(6), s.Padding(14), s.MinHeight(0))
		scroll.Children(func() {
			ui.DynamicOn(e.rebuild.Get, func(int) {
				switch k[0] {
				case 0:
					e.colors(false)
				case 1:
					e.wallpaperPanel()
				case 2:
					e.colors(true)
				case 3:
					e.sourcePanel()
				}
			})
		})
	})
}
