// Package settings 实现桌面端星图总览、快捷场景、六大能力域、差异审计与 AI 配置视图。
package settings

import (
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	overviewTab = iota
	generalTab
	routingTab
	networkTab
	dataTab
	aboutTab
)

const (
	scopeAll = iota
	scopeModified
)

type editor struct {
	*kit.Page
	tab                         *ui.Signal[int]
	scope                       *ui.Signal[int]
	query                       *ui.Signal[string]
	previewPreset               *ui.Signal[string]
	rulesOpen                   *ui.Signal[bool]
	aiBlueprintOpen             *ui.Signal[bool]
	shellSize, size             ui.Reader[ui.Size]
	network                     func()
	saved                       *ui.Signal[*model.AppConfig]
	revision                    int64
	loadFailed, conflict        *ui.Signal[bool]
	pending                     *ui.Signal[*change]
	restored                    *change
	path, pathBase, typeName    *ui.Signal[string]
	models                      *ui.Signal[*catalog]
	modelsLoading, modelsFailed *ui.Signal[bool]
	dbSize                      *ui.Signal[int64]
	tray                        *ui.Signal[*traySnapshot]
	shortcuts                   *ui.Signal[*model.GlobalShortcutsStatus]
	recordingCount              int
	aboutInfo                   *ui.Signal[*aboutInfo]
}

// View 挂载一个设置页面。文本草稿与弹窗独立于配置快照和当前页签。
func View(p *kit.Page) { ViewWithNetwork(p, false, nil) }

// ViewWithNetwork 由窗口注入网络分区，两个页面包不互相依赖。网络分区自带滚动区。
func ViewWithNetwork(p *kit.Page, initialNetwork bool, network func()) {
	e := newEditor(p)
	e.rememberDrafts()
	e.network = network
	if p.DataSettings {
		e.tab = ui.NewSignal(dataTab)
	} else if initialNetwork && network != nil {
		e.tab = ui.NewSignal(networkTab)
	} else if network == nil && e.tab.Peek() == networkTab {
		e.tab = ui.NewSignal(overviewTab)
	}
	e.content()
	ui.OnCleanup(e.resumeShortcutRecordingOnCleanup)
	p.On("desktop_refresh config_updated", e.refresh)
	p.OnEventOnly("global_shortcuts_updated", e.loadShortcuts)
	p.OnEventOnly("model_catalog_updated account_quota_updated", e.refreshModels)
	p.OnEventOnly("update_available update_download_progress", e.loadAbout)
	e.refresh()
}

func newEditor(p *kit.Page) *editor {
	return &editor{
		Page: p, tab: ui.NewSignal(overviewTab), scope: ui.NewSignal(scopeAll),
		query: ui.NewSignal(""), previewPreset: ui.NewSignal(""),
		rulesOpen: ui.NewSignal(false), aiBlueprintOpen: ui.NewSignal(false),
		saved: ui.NewSignal[*model.AppConfig](nil), loadFailed: ui.NewSignal(false),
		conflict: ui.NewSignal(false), pending: ui.NewSignal[*change](nil),
		path: ui.NewSignal(""), pathBase: ui.NewSignal(""), typeName: ui.NewSignal(""),
		models: ui.NewSignal[*catalog](nil), modelsLoading: ui.NewSignal(false), modelsFailed: ui.NewSignal(false),
		dbSize: ui.NewSignal(int64(-1)), tray: ui.NewSignal[*traySnapshot](nil),
		shortcuts: ui.NewSignal[*model.GlobalShortcutsStatus](nil),
		aboutInfo: ui.NewSignal[*aboutInfo](nil),
	}
}

func (e *editor) content() {
	e.toolbar()
	e.saveFeedback()
	ui.Show(func() bool { return e.saved.Get() != nil }, func() {
		shell := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
		e.shellSize = e.BodySize(shell)
		shell.Children(e.layout)
		e.rulesDialog()
		e.aiBlueprintDialog()
	}, func() {
		ui.Dynamic(func() {
			if e.loadFailed.Get() {
				kit.Empty(e.T("storeConfigNotLoaded"), e.T("commonError"))
				kit.DialogOutlineButton(e.T("commonRetry"), "refresh-cw", e.reload).Style(s.AlignSelf(s.Center))
			} else {
				kit.Empty(e.T("commonLoading"), "")
			}
		})
	})
}

func (e *editor) layout() {
	wide := func() bool {
		w := e.shellSize.Get().Width
		return w == 0 || w >= 820
	}
	narrow := func() bool { return !wide() }
	ui.Box().Style(
		s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Stretch),
		s.Direction(s.Horizontal), s.Gap(20),
		s.When(narrow, s.Direction(s.Vertical), s.Gap(12)),
	).Children(func() {
		ui.Show(wide, e.dirRail, e.compactTabs)
		e.mainArea()
	})
}

func (e *editor) mainArea() {
	area := s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	filtering := func() bool {
		return e.scope.Get() == scopeModified || strings.TrimSpace(e.query.Get()) != ""
	}
	ui.DynamicOn(func() int {
		if filtering() {
			return -1
		}
		return e.tab.Get()
	}, func(tab int) {
		if tab == networkTab && e.network != nil {
			ui.Column().Style(area).Children(e.network)
			return
		}
		scroll := ui.ScrollView().Scrollbars(false).Style(area, s.Padding(4, 4, 48, 0), s.FontSize(13))
		scroll.Children(func() {
			canvas := ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1380), s.Gap(16))
			e.size = e.BodySize(canvas)
			canvas.Children(func() {
				if tab < 0 {
					e.filteredView()
					return
				}
				switch tab {
				case overviewTab:
					e.overview()
				case generalTab:
					e.general()
				case routingTab:
					e.routing()
				case dataTab:
					e.data()
				case aboutTab:
					e.about()
				}
			})
		})
	})
}

func (e *editor) refresh() {
	e.reload()
	e.loadSummaryData()
	e.refreshModels()
}

func (e *editor) refreshModels() {
	if tab := e.tab.Peek(); tab == routingTab || tab == overviewTab || e.rulesOpen.Peek() {
		e.loadModels(false)
	}
}

func (e *editor) loadSummaryData() {
	if e.Svc == nil {
		return
	}
	e.loadTray()
	e.loadShortcuts()
	e.loadSize()
	e.loadAbout()
}

func (e *editor) selectTab(id int) {
	e.ClearSpotlight()
	if id == networkTab && e.network == nil {
		e.navigate("network")()
		return
	}
	e.scope.Set(scopeAll)
	e.query.Set("")
	e.previewPreset.Set("")
	e.tab.Set(id)
	switch id {
	case overviewTab:
		e.loadSummaryData()
		e.loadModels(true)
	case generalTab:
		e.loadTray()
		e.loadShortcuts()
	case routingTab:
		e.loadModels(true)
	case dataTab:
		e.loadSize()
	case aboutTab:
		e.loadAbout()
	}
}

func (e *editor) locateTab(id int, target string) {
	e.selectTab(id)
	if target != "" {
		e.FocusSpotlight(target)
	}
}

func (e *editor) locateItem(item settingEntry) {
	if item.openAction != nil {
		item.openAction()
		return
	}
	e.locateTab(item.tab, item.id)
}

func (e *editor) toolbar() {
	e.Header("settingsTitle", func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			search := ui.SearchField(e.query).Placeholder(e.T("settingsSearchPlaceholder")).Label(e.T("settingsSearchPlaceholder")).
				Style(fieldStyle, s.Padding(6, 26, 6, 28), s.Grow(1), s.Basis(220), s.MaxWidth(360), s.Background(softTint))
			ui.Shortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
			e.scopeBar()
			ui.Row().Style(s.MarginLeft(s.AutoMargin), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				e.dirtyHint()
				button("sparkles", e.T("settingsAiViewBtn"), softAccent, func() { e.aiBlueprintOpen.Set(true) }).Disabled(func() bool { return e.saved.Get() == nil || e.locked() }).Style(s.Height(30), s.Padding(0, 11))
				kit.IconButtonSized("refresh-cw", e.T("commonReload"), 15, e.refresh).Style(s.Size(30))
			})
		})
	}, nil)
	ui.Box().Style(line)
}

func (e *editor) scopeBar() {
	modLabel := func() string {
		if e.saved.Get() == nil {
			return e.T("settingsScopeModified")
		}
		return e.T("settingsScopeModified") + " " + strconv.Itoa(e.modifiedCount())
	}
	ui.DynamicOn(modLabel, func(modText string) {
		bar := kit.Segmented(e.scope, e.T("settingsScopeAll"), modText)
		bar.Label(e.T("settingsScopeAll")).Style(s.Padding(3), s.NoShrink(true))
		for i := range 2 {
			bar.Choice(i).Disabled(func() bool { return e.saved.Get() == nil || e.locked() }).
				Style(s.Padding(0, 11), s.Height(24), s.MinHeight(24), s.FontSize(12))
		}
	})
}

func (e *editor) dirtyHint() {
	ui.Dynamic(func() {
		if e.Busy(saveKey) {
			kit.Muted(e.T("commonSaving"))
		} else if (!e.Private && e.pathDirty()) || strings.TrimSpace(e.typeName.Get()) != "" {
			kit.Muted(e.T("themeWorkbenchUnsaved"))
		}
	})
}

type navEntry struct {
	id        int
	labelKey  string
	icon      string
	domainKey string
}

func (e *editor) navEntries() []navEntry {
	return []navEntry{
		{overviewTab, "settingsOverviewTab", "layout-grid", ""},
		{generalTab, "settingsGeneral", "monitor", "workspace"},
		{routingTab, "settingsAiPolicyTab", "bot", "ai"},
		{networkTab, "settingsNetwork", "router", "network"},
		{dataTab, "settingsData", "hard-drive", "data"},
		{aboutTab, "settingsAboutTab", "info", "system"},
	}
}

func (e *editor) dirRail() {
	ui.ScrollView().Scrollbars(false).Style(s.Width(196), s.NoShrink(true), s.MinHeight(0),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.48)), s.Padding(6, 12, 24, 0), s.Gap(3)).Children(func() {
		for i, item := range e.navEntries() {
			if i == 1 || item.id == aboutTab {
				ui.Box().Style(line, s.MarginY(6))
			}
			e.dirRailItem(item)
		}
	})
}

func (e *editor) dirRailItem(item navEntry) {
	active := func() bool {
		return e.scope.Get() == scopeAll && strings.TrimSpace(e.query.Get()) == "" && e.tab.Get() == item.id
	}
	label := e.T(item.labelKey)
	ui.ButtonBase().Label(label).Checked(active).Disabled(e.locked).OnClick(func() { e.selectTab(item.id) }).Style(
		s.Width(s.Fill), s.Height(35), s.NoShrink(true), s.Padding(0, 10), s.Radius(9), s.Gap(9), s.Align(s.Center), s.Justify(s.Start),
		s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(variantText), s.Cursor(s.CursorPointer), hoverSoftT,
		s.Dynamic(func() s.Attr {
			c := kit.Colors()
			return s.Checked(s.Background(c.Container), s.TextColor(c.OnContainer), s.FontWeight(s.Semibold))
		}), feedback).Children(func() {
		kit.Icon(item.icon, 15)
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		if item.id == aboutTab {
			ui.Show(func() bool { info := e.aboutInfo.Get(); return info != nil && (info.available || info.downloading) }, func() {
				ui.Box().Style(s.Size(7), s.Radius(4), s.Background(primary)).Tooltip(e.T("updateAvailableTitle"))
			})
		}
		if item.domainKey != "" {
			ui.Dynamic(func() {
				if n := e.domainModifiedCount(item.domainKey); n > 0 {
					ui.Text(strconv.Itoa(n)).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor))
				}
			})
		}
	})
}

func (e *editor) compactTabs() {
	entries := e.navEntries()
	ids := make([]int, len(entries))
	labels := make([]string, len(entries))
	for i, item := range entries {
		ids[i], labels[i] = item.id, e.T(item.labelKey)
	}
	selected := follow(func() int {
		if e.scope.Get() != scopeAll || strings.TrimSpace(e.query.Get()) != "" {
			return -1
		}
		return max(0, slices.Index(ids, e.tab.Get()))
	})
	bar := kit.Segmented(selected, labels...)
	bar.Label(e.T("settingsTitle")).Style(s.Wrap(true), s.Width(s.Fill)).OnChange(func() {
		e.selectTab(ids[selected.Peek()])
	})
	for i, item := range entries {
		bar.Choice(i).Disabled(func() bool { return e.saved.Get() == nil || e.locked() }).
			Style(s.Padding(0, 10), s.Height(26), s.Gap(6), s.FontSize(12)).Children(func() {
			kit.Icon(item.icon, 13).Style(s.Order(-1))
		})
	}
}

func (e *editor) navigate(route string) func() {
	return func() {
		if e.Navigate != nil {
			e.Navigate(route)
		}
	}
}

func actionRow(message string, controls func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Text(message).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(s.Palette.Danger))
		controls()
	})
}
