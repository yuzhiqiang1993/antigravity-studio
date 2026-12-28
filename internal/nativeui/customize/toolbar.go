package customize

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	quick         = ui.CubicBezier(.2, 0, 0, 1)
	standard      = ui.CubicBezier(.4, 0, .2, 1)
	feedback      = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: quick}, Colors: true, Pose: true})
	compactButton = s.Of(s.Height(28), s.Padding(0, 9), s.Radius(8), s.FontSize(12), s.FontWeight(s.Medium), s.Gap(5), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.5)), feedback)
	toggleStyle   = s.Of(compactButton, s.Padding(0, 7), s.TextColor(s.Palette.TextMuted),
		s.Dynamic(func() s.Attr {
			c := kit.TitleColor()
			return s.Of(
				s.Hover(s.Background(s.Palette.Accent.Alpha(.07)), s.TextColor(c)),
				s.Checked(s.TextColor(c), s.Background(s.Palette.Accent.Alpha(.13))),
			)
		}))
	outlineStyle = s.Of(compactButton, s.Background(func() s.Color { return kit.Colors().Surface }), s.TextColor(s.Palette.Text), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Accent.Alpha(.6))))
)

func buttonBase(icon, label string, onClick func()) ui.Element {
	button := ui.ButtonBase().Label(label).Style(compactButton).OnClick(onClick)
	return button.Children(func() {
		if icon != "" {
			kit.Icon(icon, 13)
		}
		if label != "" {
			ui.Text(label).Style(s.SingleLine(true))
		}
	})
}

func action(icon, label string, onClick func()) ui.Element {
	return buttonBase(icon, label, onClick).Style(toggleStyle)
}

func outline(icon, label string, click func()) ui.Element {
	return buttonBase(icon, label, click).Style(outlineStyle)
}

func primary(icon, label string, click func()) ui.Element {
	return buttonBase(icon, label, click).Style(kit.PrimaryFillStyle())
}

func segmented(current *ui.Signal[int], icons []string, labels ...string) *ui.ChoiceElement {
	bar := kit.Segmented(current, labels...)
	bar.Style(s.Padding(3))
	for i, name := range icons {
		item := bar.Choice(i).Style(s.Gap(5), s.Padding(3, 9), s.MinHeight(24))
		if name != "" {
			item.Children(func() { kit.Icon(name, 13).Style(s.Order(-1)) })
		}
	}
	return bar
}

func (g *gallery) tabs() {
	counts := ui.NewMemo(func() [3]int {
		var n [3]int
		n[discover] = len(g.cloud.Get().Themes)
		for _, p := range g.local.Get().Packs {
			switch p.Source {
			case plugin:
				n[installed]++
			case model.ThemeSourcePack:
				n[legacy]++
			}
		}
		return n
	})
	ui.DynamicOn(func() bool { return counts.Get()[legacy] != 0 }, func(showLocal bool) {
		names := []string{g.T("hostThemeTabDiscover"), g.T("hostThemeTabInstalled")}
		icons := []string{"compass", "package-check"}
		if showLocal {
			names = append(names, g.T("hostThemeTabLocal"))
			icons = append(icons, "hard-drive")
		}
		bar := segmented(g.tab, icons, names...)
		bar.Label(g.T("hostEnhanceTabThemes")).OnChange(func() { g.switchTab(g.tab.Peek()) }).Disabled(func() bool { return g.progress.Get() != "" })
		for i := range names {
			bar.Choice(i).Children(func() {
				ui.Text(func() string { return strconv.Itoa(counts.Get()[i]) }).Style(s.FontSize(10.5), s.Radius(5), s.Padding(1, 4), s.Background(s.Palette.TextMuted.Alpha(.10)))
			})
		}
		bar.Choice(installed).Tooltip(func() string {
			local := g.local.Get()
			if local.HostActiveLightPreset == "" && local.HostActiveDarkPreset == "" {
				return g.T("hostThemeTabInstalled")
			}
			return g.Mask(g.mode("light") + " · " + local.HostActiveLightPreset + "\n" + g.mode("dark") + " · " + local.HostActiveDarkPreset)
		})
	})
}

func (g *gallery) commandBar(result *ui.Memo[*galleryPage]) {
	bar := ui.Row().Style(kit.ToolbarStyle, s.MinHeight(38), s.When(g.batch, s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.35)), s.Background(s.Palette.Accent.Alpha(.05)), s.Padding(4, 12)))
	size := bar.Size()
	narrow := ui.NewMemo(func() bool { return size.Get().Width < 896 })
	bar.Children(func() {
		g.tabs()
		ui.SwitchBase(g.autoplay).Label(g.T("hostThemeAutoplay")).Group().Style(s.Height(32), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Radius(8)).Tooltip(g.T("hostThemeAutoplayHint")).Hidden(g.batch).OnChange(func() {
			g.Prefs.ThemePreviewAutoplay = g.autoplay.Peek()
			g.SavePreferences()
		}).Children(func() {
			ui.Text(g.T("hostThemeAutoplay")).Style(s.FontSize(12), s.FontWeight(s.Medium))
			kit.SwitchTrack(g.autoplay.Get)
		})
		kit.Spacer()
		ui.Show(g.batch, func() {
			ui.Dynamic(func() { r := result.Get(); g.bulkTools(r.items, r.shown, r.tab) })
		}, func() {
			ui.SearchField(g.query).Placeholder(g.T("hostThemeSearchPlaceholder")).OnChange(func() { g.page.Set(1) }).Style(
				s.Width(220), s.Height(32), s.Radius(12), s.FontSize(12), s.Background(func() s.Color { return kit.Colors().Surface }),
				s.FocusWithin(s.Width(268), s.BorderColor(s.Palette.Accent)), s.When(narrow, s.Order(1), s.Width(s.Fill), s.FocusWithin(s.Width(s.Fill))),
				ui.Animate(&ui.Transition{Width: true, Colors: true, Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: standard}}))
			ui.Box().Style(s.Height(16), s.Width(1), s.Background(s.Palette.Border.Alpha(.75))).Hidden(narrow)
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(g.actions)
		})
	})
}

func (g *gallery) actions() {
	ui.Dynamic(func() {
		if progress := g.progress.Get(); progress != "" {
			kit.Muted(progress)
			return
		}
		var updates []card
		for _, c := range cards(discover, nil, g.cloud.Get().Themes) {
			if c.HasUpdate {
				updates = append(updates, c)
			}
		}
		if len(updates) > 0 {
			amber := s.Hex("#f59e0b")
			ink := s.LightDark(s.Hex("#b45309"), s.Hex("#fcd34d"))
			outline("circle-arrow-up", g.count("hostThemeUpdateAllBtn", len(updates)), func() { g.runBatch(updates, false) }).Disabled(g.busy).Style(s.Height(32), s.BorderColor(amber.Alpha(.45)), s.Background(amber.Alpha(.12)), s.TextColor(ink), s.Hover(s.Background(amber.Alpha(.20)), s.BorderColor(amber.Alpha(.65)), s.TextColor(ink)))
		}
	})
	outline("list-checks", g.T("hostThemeBatchBtn"), func() { g.batch.Set(true) }).Disabled(g.busy).Style(s.Height(32))
	ui.Show(func() bool { return g.loading.Get() || g.fetching.Get() }, func() {
		spin := ui.Loop(time.Second, ui.Linear)
		ui.Box().Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center)).Tooltip(g.T("hostThemeRefreshingNotice")).Children(func() {
			kit.Icon("refresh-cw", 14).Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: 360 * spin.Get()} }))
		})
	}, func() {
		kit.IconButton("refresh-cw", g.T("commonRefresh"), func() { g.refresh(true) }).Tooltip(g.T("hostThemeRefreshTooltip")).Disabled(g.busy)
	})
	kit.IconButton("ellipsis", g.T("hostThemeMoreActions"), nil).Menu(g.tools).Disabled(g.busy)
	primary("plus", g.T("hostThemeCreateBtn"), g.create).Disabled(g.busy).Style(s.Height(32), s.Padding(0, 12))
}

func (g *gallery) filters(result *ui.Memo[*galleryPage]) {
	ui.Row().Style(kit.ToolbarStyle, s.Gap(8)).Hidden(func() bool { return g.batch.Get() && result.Get().pages == 1 }).Children(func() {
		ui.Show(func() bool { return !g.batch.Get() }, func() {
			toggle := func(icon, key string, signal *ui.Signal[bool]) {
				action(icon, g.T(key), func() { signal.Set(!signal.Peek()); g.page.Set(1) }).Checked(signal)
			}
			status := func(icon, key string) {
				action(icon, g.T(key), func() {
					if g.status.Peek() == key {
						g.status.Set("commonAll")
					} else {
						g.status.Set(key)
					}
					g.page.Set(1)
				}).Checked(func() bool { return g.status.Get() == key })
			}
			toggle("bookmark", "hostThemeSaved", g.saved)
			toggle("thumbs-up", "hostThemeLiked", g.liked)
			ui.Show(func() bool { return g.tab.Get() != legacy }, func() { status("circle-arrow-up", "hostThemeUpdateBadge") })
			ui.Show(func() bool { return g.tab.Get() == discover }, func() {
				ui.Show(func() bool {
					return slices.ContainsFunc(g.cloud.Get().Themes, func(c model.CommunityThemeItem) bool { return c.HasComposerPet })
				}, func() { toggle("ghost", "hostThemeFilterPet", g.pets) })
				status("package-plus", "hostThemeUninstalled")
			})
			ui.DynamicOn(g.author.Get, func(author string) {
				if author != "" {
					action("x", author, func() { g.author.Set(""); g.page.Set(1) }).Label(g.T("hostThemeLeaderboardClearFilter")).Checked(true).Style(s.MaxWidth(155))
				}
			})
			ui.Show(func() bool { return result.Get().filtered }, func() { action("", g.T("hostThemeClearFilterBtn"), g.reset) })
		})
		kit.Spacer()
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true), s.Justify(s.End)).Children(func() {
			ui.Text(func() string { return g.count("hostThemeResultCount", result.Get().total) }).Style(kit.MutedStyle).Hidden(func() bool { return !result.Get().filtered && result.Get().pages == 1 })
			ui.Show(func() bool { return !g.batch.Get() }, g.sortBar)
			g.pager(result)
		})
	})
}

func (g *gallery) hasReactions() bool {
	return slices.ContainsFunc(g.cloud.Get().Themes, func(c model.CommunityThemeItem) bool { return c.Reactions != nil })
}

func (g *gallery) sortOrder() string {
	order := g.sort.Get()
	if g.tab.Get() == discover && (order == "hostThemeSortLikes" || order == "hostThemeSortFavorites") && !g.hasReactions() {
		return "hostThemeSortPopular"
	}
	return order
}

func (g *gallery) sortBar() {
	ui.Dynamic(func() {
		keys := []string{"hostThemeSortDefault", "hostThemeSortName"}
		icons := []string{"", ""}
		if g.tab.Get() == discover {
			keys = []string{"hostThemeSortPopular", "hostThemeSortNewest"}
			icons = []string{"flame", "sparkles"}
			if g.hasReactions() {
				keys = append(keys, "hostThemeSortLikes", "hostThemeSortFavorites")
				icons = append(icons, "thumbs-up", "bookmark")
			}
		}
		var names []string
		for _, key := range keys {
			names = append(names, g.T(key))
		}
		current := ui.NewSignal(slices.Index(keys, g.sort.Peek()))
		ui.Watch(g.sortOrder, func(v, _ string) { current.Set(slices.Index(keys, v)) })
		bar := segmented(current, icons, names...)
		bar.Label(g.T("hostThemeSort")).Style(s.Padding(2), s.FontSize(11)).OnChange(func() { g.sort.Set(keys[current.Peek()]); g.page.Set(1) })
		for i := range names {
			bar.Choice(i).Style(s.Padding(2, 7), s.MinHeight(22))
		}
	})
}

func (g *gallery) pager(result *ui.Memo[*galleryPage]) {
	ui.DynamicOn(func() [2]int { r := result.Get(); return [2]int{r.page, r.pages} }, func(pos [2]int) {
		page, pages := pos[0], pos[1]
		if pages < 2 {
			return
		}
		jump := func(n int) { g.page.Set(n); g.scroll.ScrollTo(0, 0, ui.Smooth) }
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			kit.IconButton("chevron-left", g.T("hostThemePrevPage"), func() { jump(page - 1) }).Disabled(page == 1).Style(s.Width(26), s.Height(26))
			ui.MenuButton(fmt.Sprintf("%d / %d", page, pages), func(m *ui.Menu) {
				for i := 1; i <= pages; i++ {
					m.Item(fmt.Sprintf("%d / %d", i, pages)).Checked(i == page).OnClick(func() { jump(i) })
				}
			}).Label(g.T("hostThemePage")).Style(compactButton)
			kit.IconButton("chevron-right", g.T("hostThemeNextPage"), func() { jump(page + 1) }).Disabled(page == pages).Style(s.Width(26), s.Height(26))
		})
	})
}

func (g *gallery) submit() {
	g.link(cmp.Or(g.cloud.Peek().SubmitURL, model.ThemesRepositoryURL+"/blob/main/CONTRIBUTING.md"))
}
