// Package customize 提供宿主主题库、社区广场与原生主题工坊。
package customize

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const (
	discover = iota
	installed
	legacy
	pageSize  = 12
	plugin    = model.ThemeSourceAntigravityPlugin
	community = model.ThemeSourceCommunity
	writeKey  = "theme-write"
)

type gallery struct {
	*kit.Page
	local                                                  *ui.Signal[*model.ThemeCatalogSnapshot]
	cloud                                                  *ui.Signal[*model.CommunityThemeCatalog]
	loading, fetching, opening                             *ui.Signal[bool]
	autoplay                                               *ui.Signal[bool]
	studioMode, studioPalette                              *ui.Signal[string]
	studioOpen                                             *ui.Signal[bool]
	editor                                                 *ui.Signal[*workbench]
	apply                                                  *ui.Signal[*card]
	tab, page                                              *ui.Signal[int]
	query, status, sort, author                            *ui.Signal[string]
	pets, animated, liked, saved, batch, leaders, warnings *ui.Signal[bool]
	selection                                              *ui.Set[string]
	progress                                               *ui.Signal[string]
	marks                                                  *ui.Signal[*marks]
	marksPath                                              string
	writingMarks, syncAfterSave                            bool
	savedMarks                                             *marks
	openSequence                                           uint64
	openingCard                                            card
	scroll                                                 ui.Element
	covers                                                 map[string]*coverJob
	coverQueue                                             []*coverJob
	activeCovers                                           int
	coverSequence                                          uint64
	avatars                                                map[string]*ui.Signal[ui.ImageSource]
}

func View(p *kit.Page) {
	g := newGallery(p)
	p.OnPreferencesChanged(func() { g.autoplay.Set(p.Prefs.ThemePreviewAutoplay) })
	p.BeforeLeave = func(done func()) {
		if e := g.editor.Peek(); e != nil {
			e.beforeLeave(done)
		} else {
			done()
		}
	}
	p.On("themes_updated", func() {
		if g.progress.Peek() == "" && !g.Busy(writeKey) {
			g.refresh(false)
		}
	})
	p.On("config_updated", g.loadStudioTheme)
	g.loadLocalState()
	g.loadStudioTheme()
	g.reload(false)
	editing := ui.NewMemo(func() bool { return g.opening.Get() || g.editor.Get() != nil })
	if p.Fullscreen != nil {
		ui.Watch(editing.Get, func(active, _ bool) { p.Fullscreen.Set(active) })
		ui.OnCleanup(func() { p.Fullscreen.Set(false) })
	}
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Hidden(editing).Children(g.view)
	ui.Show(g.opening, g.loadingPreview)
	ui.DynamicOn(g.editor.Get, func(e *workbench) {
		if e != nil {
			e.view()
		}
	})
}

func newGallery(p *kit.Page) *gallery {
	return &gallery{
		Page: p, covers: make(map[string]*coverJob), avatars: make(map[string]*ui.Signal[ui.ImageSource]),
		local: ui.NewSignal(&model.ThemeCatalogSnapshot{}), cloud: ui.NewSignal(&model.CommunityThemeCatalog{}),
		autoplay:   ui.NewSignal(p.Prefs.ThemePreviewAutoplay),
		studioMode: ui.NewSignal("dark"), studioPalette: ui.NewSignal("blue"), studioOpen: ui.NewSignal(false),
		loading: ui.NewSignal(true), fetching: ui.NewSignal(true), opening: ui.NewSignal(false),
		editor: ui.NewSignal[*workbench](nil), apply: ui.NewSignal[*card](nil),
		tab: ui.NewSignal(discover), page: ui.NewSignal(1), query: ui.NewSignal(""), author: ui.NewSignal(""),
		status: ui.NewSignal("commonAll"), sort: ui.NewSignal("hostThemeSortPopular"),
		pets: ui.NewSignal(false), animated: ui.NewSignal(false), liked: ui.NewSignal(false), saved: ui.NewSignal(false),
		batch: ui.NewSignal(false), leaders: ui.NewSignal(false), warnings: ui.NewSignal(false),
		selection: ui.NewSet[string](), progress: ui.NewSignal(""), marks: ui.NewSignal(&marks{}),
	}
}

func (g *gallery) refresh(force bool) {
	if force {
		for key, pic := range g.avatars {
			if pic.Peek() == nil {
				delete(g.avatars, key)
			}
		}
	}
	g.loading.Set(true)
	g.fetching.Set(true)
	g.reload(force)
}

func (g *gallery) reload(force bool) {
	svc := g.Svc
	var local model.ThemeCatalogSnapshot
	g.Load("theme-local", func() error { local = svc.ListThemes(); return nil }, func(err error) {
		g.loading.Set(false)
		if err != nil {
			g.Error(err)
			return
		}
		for key := range g.covers {
			if !strings.HasPrefix(key, community+":") {
				delete(g.covers, key)
			}
		}
		g.local.Set(&local)
		if g.tab.Peek() == legacy && !slices.ContainsFunc(local.Packs, func(p model.ThemePackSummary) bool { return p.Source == model.ThemeSourcePack }) {
			g.switchTab(discover)
		}
	})
	var cloud model.CommunityThemeCatalog
	g.Load("theme-community", func() error {
		cloud = svc.ListCommunityThemes(force)
		return nil
	}, func(err error) {
		g.fetching.Set(false)
		if err != nil {
			cloud.Error = publicFailure(err).Error()
		}
		if cloud.Error != "" && len(cloud.Themes) == 0 && len(g.cloud.Peek().Themes) > 0 {
			old := *g.cloud.Peek()
			old.Error, old.FromCache = cloud.Error, true
			cloud = old
		}
		if prev := g.cloud.Peek(); len(prev.Themes) > 0 {
			cloud = service.MergeCommunityReactions(cloud, prev.Themes)
		}
		g.cloud.Set(&cloud)
		if cloud.Error == "" && !cloud.FromCache {
			g.saveSnapshot(cloud)
		}
		if force {
			switch {
			case cloud.Error != "" && len(cloud.Themes) != 0:
				g.Toast(g.T("hostThemeRefreshFallbackNotice"))
			case cloud.Error != "":
				g.Toast(g.T("hostThemeCommunityLoadFailed"))
			default:
				updates := 0
				for _, it := range cloud.Themes {
					if it.HasUpdate {
						updates++
					}
				}
				if updates == 0 {
					g.Toast(g.count("hostThemeRefreshSuccess", len(cloud.Themes)))
				} else {
					g.Toast(g.T("hostThemeRefreshSuccessWithUpdates", "count", strconv.Itoa(len(cloud.Themes)), "updates", strconv.Itoa(updates)))
				}
			}
		}
		g.retryMarks()
	})
}

func (g *gallery) count(key string, n int) string { return g.T(key, "count", strconv.Itoa(n)) }
func (g *gallery) busy() bool                     { return g.Busy(writeKey) || g.progress.Get() != "" || g.opening.Get() }
func (g *gallery) mode(mode string) string {
	switch mode {
	case "light":
		return g.T("hostThemeModeLight")
	case "dark":
		return g.T("hostThemeModeDark")
	default:
		return g.T("settingsThemeSystem")
	}
}

func (g *gallery) reset() {
	g.query.Set("")
	g.status.Set("commonAll")
	g.author.Set("")
	g.pets.Set(false)
	g.animated.Set(false)
	g.liked.Set(false)
	g.saved.Set(false)
	g.page.Set(1)
}

func (g *gallery) switchTab(tab int) {
	g.openSequence++
	g.opening.Set(false)
	g.tab.Set(tab)
	g.reset()
	g.selection.Clear()
	g.batch.Set(false)
	g.sort.Set("hostThemeSortDefault")
	if tab == discover {
		g.sort.Set("hostThemeSortPopular")
	}
}

type galleryPage struct {
	tab, page, pages, total int
	items, shown            []card
	filtered                bool
}

func (g *gallery) results() *galleryPage {
	tab := g.tab.Get()
	items := cards(tab, g.local.Get().Packs, g.cloud.Get().Themes)
	list := g.filter(items, tab)
	pages := max(1, (len(list)+pageSize-1)/pageSize)
	page := max(1, min(g.page.Get(), pages))
	shown := list[(page-1)*pageSize : min(page*pageSize, len(list))]
	filtered := g.author.Get() != "" || strings.TrimSpace(g.query.Get()) != "" || g.status.Get() != "commonAll" || g.liked.Get() || g.saved.Get() || g.pets.Get() || g.animated.Get()
	return &galleryPage{tab: tab, page: page, pages: pages, total: len(list), items: list, shown: shown, filtered: filtered}
}

func (g *gallery) view() {
	result := ui.NewMemo(g.results)
	ui.Watch(func() int { return result.Get().page }, func(page, _ int) { g.page.Set(page) })
	g.scroll = ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(8), s.Padding(0, 0, 48, 0))
	g.scroll.Children(func() {
		g.commandBar(result)
		g.filters(result)
		ui.Box().Style(s.Height(2), s.Margin(-4, 0), s.Width(s.Fill)).Children(func() {
			ui.Show(func() bool {
				return (g.loading.Get() || g.fetching.Get()) && (g.tab.Get() != discover || len(g.cloud.Get().Themes) != 0)
			}, refreshBar)
		})
		ui.Show(func() bool { return !g.Private && len(g.local.Get().Warnings) > 0 }, func() {
			ui.Button(func() string { return g.count("hostThemeWarningsTitle", len(g.local.Get().Warnings)) }).Style(s.AlignSelf(s.Start), s.TextColor(s.Palette.Warning)).OnClick(func() { g.warnings.Set(true) })
		})
		kit.TabContent(g.tab.Get, s.Of(s.Gap(8), s.Width(s.Fill)), func(tab int) {
			g.body(result, tab)
		})
		ui.Row().Style(s.AlignSelf(s.Center)).Children(func() { g.pager(result) })
	})
	ui.Dialog(g.leaders, g.leaderboard)
	ui.Dialog(g.warnings, func(panel ui.Element) {
		warnings := g.local.Peek().Warnings
		closeDialog := func() { g.warnings.Set(false) }
		kit.DialogScaffold(panel, kit.DialogSpec{
			Title:      g.count("hostThemeWarningsTitle", len(warnings)),
			Icon:       "triangle-alert",
			IconColor:  s.Palette.Warning,
			Width:      520,
			CloseLabel: g.T("commonClose"),
			OnClose:    closeDialog,
		}, func() {
			if !g.Private {
				for _, msg := range warnings {
					ui.Column().Style(kit.DialogSoftCardStyle).Children(func() { ui.Text(g.Mask(msg)).Style(s.FontSize(12), s.LineHeight(1.5), s.BreakAll(true)).Selectable() })
				}
			}
		}, func() {
			kit.DialogOutlineButton(g.T("commonClose"), "", closeDialog)
		})
	})
}

func (g *gallery) body(result *ui.Memo[*galleryPage], tab int) {
	loading := ui.NewMemo(func() bool {
		if tab == discover {
			return g.fetching.Get() && len(g.cloud.Get().Themes) == 0
		}
		return g.loading.Get() && len(g.local.Get().Packs) == 0
	})
	if tab == discover {
		ui.Show(func() bool { return g.cloud.Get().Error != "" }, g.offline)
	} else if tab == installed {
		ui.Show(func() bool { return !g.loading.Get() && !g.local.Get().DiscoverAppPlugins }, func() {
			kit.Toolbar(func() {
				kit.Muted(g.T("composerHudPetDiscoveryDisabled"))
				ui.Button(g.T("composerHudInjectHostBtn")).Disabled(g.busy).OnClick(g.enableDiscovery)
			})
		})
	}
	ui.Show(loading, skeletonGrid, func() {
		ui.Show(func() bool { return result.Get().total > 0 }, func() {
			grid := ui.Box().Style(cardGrid)
			grid.Children(func() {
				ui.For(func() []card { return result.Get().shown }, card.key, func(c card) {
					i := slices.IndexFunc(result.Peek().shown, func(item card) bool { return item.key() == c.key() })
					g.showCard(c, max(i, 0))
				})
				if tab == discover {
					ui.Show(func() bool {
						r := result.Get()
						return !r.filtered && r.page == r.pages && !g.batch.Get()
					}, func() { g.invite(len(result.Peek().shown)) })
				}
			})
		}, func() {
			ui.Show(func() bool { return tab != discover || g.cloud.Get().Error == "" || len(g.cloud.Get().Themes) > 0 }, func() {
				ui.Column().Style(emptyStyle, s.Padding(48, 24), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Show(func() bool {
						return tab == installed && !slices.ContainsFunc(g.local.Get().Packs, func(pack model.ThemePackSummary) bool { return pack.Source == plugin })
					}, func() {
						kit.Muted(g.T("hostThemeInstalledEmpty"))
						ui.Row().Style(s.Gap(8)).Children(func() {
							primary("compass", g.T("hostThemeGoDiscoverBtn"), func() { g.switchTab(discover) })
							outline("plus", g.T("hostThemeCreateBtn"), g.create).Disabled(g.busy)
						})
					}, func() {
						kit.Muted(g.T("hostThemeFilterEmpty"))
						ui.Show(func() bool { return result.Get().filtered }, func() { outline("", g.T("hostThemeClearFilterBtn"), g.reset) })
					})
				})
			})
		})
	})
}

func (g *gallery) offline() {
	ui.Dynamic(func() {
		cloud := g.cloud.Get()
		key, color := "hostThemeCommunityLoadFailed", s.Palette.Danger
		if len(cloud.Themes) != 0 {
			key, color = "hostThemeCommunityOfflineNotice", s.Palette.Warning
		}
		ui.Row().Style(s.Padding(12), s.Gap(10), s.Align(s.Center), s.Radius(12), s.Background(color.Alpha(.08)), s.TextColor(color)).Children(func() {
			kit.Icon("circle-alert", 15)
			ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(3)).Children(func() {
				ui.Text(g.T(key)).Style(s.FontWeight(s.Semibold), s.FontSize(13))
				if !g.Private {
					ui.Text(g.Mask(endpoint.ReplaceAllString(cloud.Error, "…"))).Style(s.FontSize(12), s.MaxLines(3), s.BreakAll(true)).TooltipTruncated()
				}
			})
			outline("refresh-cw", g.T("hostThemeCommunityRetryBtn"), func() { g.refresh(true) }).Disabled(g.fetching)
		})
	})
}

func (g *gallery) filter(items []card, tab int) []card {
	q, status, author := strings.ToLower(strings.TrimSpace(g.query.Get())), g.status.Get(), g.author.Get()
	liked, saved, pets, animated := g.liked.Get(), g.saved.Get(), g.pets.Get(), g.animated.Get()
	var flags marks
	if liked || saved {
		flags = *g.marks.Get()
	}
	var filtered []card
	for _, c := range items {
		if status == "hostThemeUpdateBadge" && !c.HasUpdate || status == "hostThemeUninstalled" && c.InstalledInApp {
			continue
		}
		if pets && (c.remote == nil || !c.remote.HasComposerPet) || animated && (c.remote == nil || !c.remote.HasAnimatedWallpaper) || author != "" && !c.by(author) {
			continue
		}
		mark := flags[c.markKey()]
		if liked && !mark.Liked || saved && !mark.Saved || q != "" && !c.matches(q) {
			continue
		}
		filtered = append(filtered, c)
	}
	order, now := g.sortOrder(), time.Now()
	if order == "hostThemeSortName" {
		names := collate.New(language.Make(g.Lang), collate.Numeric, collate.IgnoreCase, collate.IgnoreDiacritics)
		slices.SortStableFunc(filtered, func(a, b card) int { return names.CompareString(a.title(), b.title()) })
	} else if tab == discover {
		sortCommunity(filtered, order, now, author == "" && q == "")
	}
	return filtered
}
