package experiments

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const saveKey = "experiments.save"

type panel struct {
	*kit.Page
	saved    *ui.Signal[*model.HostExperimentsConfig]
	stopped  *ui.Signal[bool]
	query    *ui.Signal[string]
	filter   *ui.Signal[int]
	revision int64
}

func newPanel(p *kit.Page) *panel {
	return &panel{
		Page: p, saved: ui.NewSignal[*model.HostExperimentsConfig](nil), stopped: ui.NewSignal(false),
		query: ui.NewSignal(""), filter: ui.NewSignal(0),
	}
}

func View(p *kit.Page) {
	v := newPanel(p)
	p.On("config_updated proxy_status_changed", v.reload)
	v.reload()
	v.content()
}

func (v *panel) reload() {
	var cfg model.HostExperimentsConfig
	var revision int64
	var running bool
	v.Load("experiments.config", func() error {
		cfg, revision = v.readConfig()
		running = v.Svc.GetHostExperimentsStatus().RelayProxyRunning
		return nil
	}, func(err error) {
		if err != nil {
			v.Error(err)
			return
		}
		v.stopped.Set(!running)
		v.accept(cfg, revision)
	})
}

func (v *panel) readConfig() (model.HostExperimentsConfig, int64) {
	cfg := v.Svc.GetConfig()
	return cfg.HostExperiments, cfg.ConfigRevision
}

// 事件触发的读取可能与保存回读交错，不将界面回退至旧版本。
func (v *panel) accept(cfg model.HostExperimentsConfig, revision int64) {
	if revision < v.revision {
		return
	}
	v.revision = revision
	old := v.saved.Peek()
	if old == nil || old.Enabled != cfg.Enabled || !maps.Equal(old.Overrides, cfg.Overrides) {
		v.saved.Set(&cfg)
	}
}

func (v *panel) saving() bool { return v.Busy(saveKey) }

// 只由显式操作触发。写入前重读当前配置，避免把页面打开后修改的无关标志覆盖掉。
func (v *panel) save(items []item, enable bool, notice string) {
	svc := v.Svc
	var saved model.HostExperimentsConfig
	var revision int64
	v.Do(saveKey, func() error {
		var next model.HostExperimentsConfig
		// 只有全局「全部关闭」传入 nil，清掉所有覆盖并恢复默认。
		if items != nil {
			next = updated(svc.GetConfig().HostExperiments, items, enable)
		}
		if err := svc.SaveHostExperimentsConfig(next); err != nil {
			return errors.New(v.T("settingsHostDevModeSaveFailed", "error", err.Error()))
		}
		saved, revision = v.readConfig()
		return nil
	}, func() {
		v.accept(saved, revision)
		v.Toast(notice)
	})
}

func (v *panel) content() {
	ui.Show(func() bool { return v.saved.Get() != nil }, func() {
		kit.Toolbar(func() {
			ui.Dynamic(func() {
				cfg := *v.saved.Get()
				total := len(allItems)
				on := countEnabled(cfg, allItems)
				label := func(key string, count int) string { return fmt.Sprintf("%s %d", v.T(key), count) }
				kit.Segmented(v.filter, label("settingsHostFlagsFilterAll", total), label("settingsHostFlagsFilterEnabled", on),
					label("settingsHostFlagsFilterDisabled", total-on)).Label(v.T("settingsExperimentsTab"))
			})
			ui.Text(v.T("settingsHostFlagsScopeHint")).Style(kit.MutedStyle).Tooltip(v.T("settingsHostFlagsScopeTooltip"))
			ui.Show(v.saving, func() { kit.Spinner().Label(v.T("commonSaving")) })
			placeholder := v.T("settingsHostFlagsSearchPlaceholder")
			ui.SearchField(v.query).Label(placeholder).Placeholder(placeholder).Style(s.Grow(1), s.MinWidth(165))
			ui.Dynamic(func() {
				cfg := *v.saved.Get()
				if cfg.Enabled && len(cfg.Overrides) > 0 {
					ui.Button(v.T("settingsHostFlagsDisableAll")).Disabled(v.saving).OnClick(func() { v.save(nil, false, v.T("settingsHostFlagsResetNotice")) })
				}
				if countEnabled(cfg, allItems) < len(allItems) {
					ui.Button(v.T("settingsHostFlagsEnableAll")).Disabled(v.saving).OnClick(func() {
						v.save(allItems, true, v.T("settingsHostFlagsEnableAllNotice", "count", strconv.Itoa(len(allItems))))
					})
				}
			})
		})
		ui.Show(v.stopped, func() {
			kit.Toolbar(func() {
				ui.Text(v.T("settingsHostDevModeGatewayStopped")).Style(s.TextColor(s.Palette.Warning), s.FontSize(13), s.Grow(1))
				ui.Button(v.T("settingsHostFlagsRecheck")).OnClick(v.reload)
			})
		})
		ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), kit.ChangeFade(v.filter.Get), s.Gap(20), s.Padding(0, 8, 16, 0), s.FontSize(13)).Children(func() {
			ui.Dynamic(v.list)
		})
	}, func() { kit.Empty(v.T("commonLoading"), "") })
}

func (v *panel) list() {
	cfg := *v.saved.Get()
	q, mode := strings.ToLower(strings.TrimSpace(v.query.Get())), v.filter.Get()
	found := false
	for _, g := range groups {
		var visible []item
		for _, i := range g.items {
			on := i.enabled(cfg)
			if mode == 1 && !on || mode == 2 && on {
				continue
			}
			if i.matches(q, v.T(i.key+"Title"), v.T(i.key+"Desc")) {
				visible = append(visible, i)
			}
		}
		if len(visible) == 0 {
			continue
		}
		found = true
		v.section(cfg, g, visible)
	}
	if !found {
		ui.Column().Style(s.Align(s.Center)).Children(func() {
			kit.Empty(v.T("settingsHostFlagsEmptyTitle"), v.T("settingsHostFlagsEmptyDesc"))
			ui.Button(v.T("settingsHostFlagsClearFilter")).OnClick(func() { v.query.Set(""); v.filter.Set(0) })
		})
	}
}

func (v *panel) section(cfg model.HostExperimentsConfig, g group, visible []item) {
	// 搜索和筛选只改变可见项，组内计数和批量操作仍覆盖整组。
	on := countEnabled(cfg, g.items)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		kit.Toolbar(func() {
			kit.Heading(v.T(g.key))
			kit.Muted(fmt.Sprintf("%d/%d", on, len(g.items)))
			kit.Spacer()
			if on > 0 {
				ui.Button(v.T("settingsHostFlagsDisableAll")).Disabled(v.saving).OnClick(func() { v.toggleGroup(g, false) })
			}
			if on < len(g.items) {
				ui.Button(v.T("settingsHostFlagsEnableAll")).Disabled(v.saving).OnClick(func() { v.toggleGroup(g, true) })
			}
		})
		grid := ui.Box().Style(s.Width(s.Fill), s.GapX(16), s.GapY(2))
		if g.key == "settingsHostFlagGroupFeatured" {
			grid.Style(s.Padding(6), s.Radius(12), s.Background(s.Palette.Accent.Alpha(0.08)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.22)))
		}
		size := grid.Size()
		grid.Style(s.Columns(func() s.TrackList {
			if len(visible) > 1 && size.Get().Width >= 768 {
				return s.Repeat(2, s.Fr(1))
			}
			return s.Repeat(1, s.Fr(1))
		})).Children(func() {
			for _, i := range visible {
				v.row(i, i.enabled(cfg))
			}
		})
	})
}

func (v *panel) toggleGroup(g group, enable bool) {
	key := "settingsHostFlagsGroupDisabledNotice"
	if enable {
		key = "settingsHostFlagsGroupEnabledNotice"
		if slices.ContainsFunc(g.items, func(i item) bool { return i.restart }) {
			key = "settingsHostFlagsGroupRestartEnabledNotice"
		}
	}
	v.save(g.items, enable, v.T(key, "group", v.T(g.key), "count", strconv.Itoa(len(g.items))))
}

func (v *panel) row(i item, on bool) {
	title := v.T(i.key + "Title")
	checked := ui.NewSignal(on)
	toggle := func() {
		// 与已保存状态保持一致，失败时也不留下错误的勾选。
		checked.Set(on)
		key := "settingsHostFlag"
		if i.restart {
			key += "Restart"
		}
		if on {
			key += "DisabledNotice"
		} else {
			key += "EnabledNotice"
		}
		v.save([]item{i}, !on, v.T(key, "name", title))
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Radius(8), s.Padding(12), s.Hover(s.Background(s.Palette.SurfaceHover))).
		Tooltip(v.T("settingsHostFlagsFlagTooltipPrefix") + strings.Join(i.flags, ", ")).Disabled(v.saving).OnClick(toggle).Children(func() {
		ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(4)).Children(func() {
			kit.Toolbar(func() {
				ui.Text(title).Style(s.FontWeight(s.Medium))
				if i.restart {
					ui.Badge(v.T("settingsHostFlagRestartBadge")).Style(s.TextColor(s.Palette.Warning))
				}
			})
			kit.Muted(v.T(i.key + "Desc"))
		})
		ui.Switch(checked, "").Label(title).Disabled(v.saving).OnChange(toggle)
	})
}
