// Package settings 实现桌面端常规偏好、AI 策略、数据、性能与关于分区。
package settings

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	generalTab = iota
	routingTab
	networkTab
	dataTab
	performanceTab
	aboutTab
)

type editor struct {
	*kit.Page
	tab                         *ui.Signal[int]
	size                        ui.Reader[ui.Size]
	network                     func()
	saved                       *ui.Signal[*model.AppConfig]
	revision                    int64
	loadFailed, conflict        *ui.Signal[bool]
	pending                     *ui.Signal[*change]
	restored                    *change
	path, pathBase, typeName    *ui.Signal[string]
	pricing                     *ui.Signal[*priceEditor]
	models                      *ui.Signal[*catalog]
	modelsLoading, modelsFailed *ui.Signal[bool]
	dbSize                      *ui.Signal[int64]
	tray                        *ui.Signal[*traySnapshot]
	browsers                    *ui.Signal[*browserInfo]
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
		e.tab = ui.NewSignal(generalTab)
	}
	e.content()
	p.On("desktop_refresh config_updated", e.refresh)
	p.On("model_catalog_updated account_quota_updated", func() {
		if e.tab.Peek() == routingTab {
			e.loadModels(false)
		}
	})
	p.On("update_available update_download_progress", e.loadAbout)
	if e.tab.Peek() != aboutTab {
		e.loadAbout()
	}
	e.refresh()
}

func (e *editor) content() {
	e.toolbar()
	e.saveFeedback()
	ui.Show(func() bool { return e.saved.Get() != nil }, func() {
		area := s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), kit.TabMotion(e.tab.Get))
		ui.DynamicOn(e.tab.Get, func(tab int) {
			if tab == networkTab && e.network != nil {
				ui.Column().Style(area).Children(e.network)
				return
			}
			scroll := ui.ScrollView().Scrollbars(false).Style(area, s.Gap(16), s.Padding(4, 0, 48), s.FontSize(13))
			e.size = e.BodySize(scroll)
			scroll.Children(func() {
				switch tab {
				case generalTab:
					e.general()
				case routingTab:
					e.routing()
				case dataTab:
					e.data()
				case performanceTab:
					e.performance()
				case aboutTab:
					e.about()
				}
			})
		})
		e.watchPriceDialog()
	}, func() {
		ui.Dynamic(func() {
			if e.loadFailed.Get() {
				kit.Empty(e.T("storeConfigNotLoaded"), e.T("commonError"))
			} else {
				kit.Empty(e.T("commonLoading"), "")
			}
		})
	})
}

func newEditor(p *kit.Page) *editor {
	return &editor{
		Page: p, tab: ui.NewSignal(generalTab), saved: ui.NewSignal[*model.AppConfig](nil),
		loadFailed: ui.NewSignal(false), conflict: ui.NewSignal(false), pending: ui.NewSignal[*change](nil),
		path: ui.NewSignal(""), pathBase: ui.NewSignal(""), typeName: ui.NewSignal(""),
		pricing: ui.NewSignal[*priceEditor](nil), models: ui.NewSignal[*catalog](nil),
		modelsLoading: ui.NewSignal(false), modelsFailed: ui.NewSignal(false),
		dbSize: ui.NewSignal(int64(-1)), tray: ui.NewSignal[*traySnapshot](nil),
		aboutInfo: ui.NewSignal[*aboutInfo](nil), browsers: ui.NewSignal[*browserInfo](nil),
	}
}

func (e *editor) refresh() {
	e.reload()
	e.loadTab(false)
}

func (e *editor) loadTab(ensure bool) {
	switch e.tab.Peek() {
	case generalTab:
		e.loadTray()
		e.loadBrowsers()
	case routingTab:
		e.loadModels(ensure)
	case dataTab:
		e.loadSize()
	case aboutTab:
		e.loadAbout()
	}
}

func (e *editor) toolbar() {
	e.Header("settingsTitle", func() {
		ui.Row().Style(s.Basis(548), s.Grow(1), s.MaxWidth(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.DynamicOn(func() bool {
				c := e.saved.Get()
				return c != nil && c.DeveloperMode
			}, e.tabs)
			ui.Row().Style(s.MarginLeft(s.AutoMargin), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				ui.Dynamic(func() {
					if e.Busy(saveKey) {
						kit.Muted(e.T("commonSaving"))
					} else if (!e.Private && e.pathDirty()) || strings.TrimSpace(e.typeName.Get()) != "" {
						kit.Muted(e.T("themeWorkbenchUnsaved"))
					}
				})
				kit.IconButton("refresh-cw", e.T("commonReload"), e.refresh)
				ui.DynamicOn(e.tab.Get, func(tab int) {
					id := "settings"
					switch tab {
					case networkTab:
						id = "network"
					case dataTab:
						id = "pricing"
					case aboutTab:
						id = "changelog"
					}
					e.AIAssistButton(id)
				})
			})
		})
	}, nil)
	ui.Box().Style(line)
}

func (e *editor) tabs(dev bool) {
	keys := []string{"settingsGeneral", "settingsAiPolicyTab", "settingsNetwork", "settingsData", "settingsPerformanceTab", "settingsAboutTab"}
	icons := []string{"settings", "bot", "router", "hard-drive", "gauge", "info"}
	tabs := []int{generalTab, routingTab, networkTab, dataTab}
	if dev {
		tabs = append(tabs, performanceTab)
	}
	tabs = append(tabs, aboutTab)
	var labels []string
	for _, id := range tabs {
		labels = append(labels, e.T(keys[id]))
	}
	selected := follow(func() int { return max(0, slices.Index(tabs, e.tab.Get())) })
	bar := kit.Segmented(selected, labels...)
	bar.Label(e.T("settingsTitle")).Style(s.Wrap(true), s.NoShrink(false), s.MinWidth(0), s.MaxWidth(s.Fill)).OnChange(func() {
		id := tabs[selected.Peek()]
		if id == networkTab && e.network == nil {
			// 网络页已有独立的挂载、后台任务和生命周期。
			selected.Set(slices.Index(tabs, e.tab.Peek()))
			e.navigate("network")()
			return
		}
		e.tab.Set(id)
		e.loadTab(true)
	})
	for i, id := range tabs {
		bar.Choice(i).Disabled(func() bool { return e.saved.Get() == nil || e.locked() }).DimDisabled(false).
			Style(s.Padding(0, 12), s.Height(26), s.Gap(8), s.FontSize(12)).Children(func() {
			kit.Icon(icons[id], 14).Style(s.Order(-1))
			if id == aboutTab {
				ui.Show(func() bool { info := e.aboutInfo.Get(); return info != nil && (info.available || info.downloading) }, func() {
					ui.Box().Style(s.Size(8), s.Radius(4), s.Background(primary)).Tooltip(e.T("updateAvailableTitle"))
				})
			}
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
