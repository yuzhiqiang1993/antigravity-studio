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
	status   *ui.Signal[*model.HostExperimentsStatus]
	details  *ui.Signal[bool]
	query    *ui.Signal[string]
	filter   *ui.Signal[int]
	revision int64
}

func newPanel(p *kit.Page) *panel {
	return &panel{
		Page: p, saved: ui.NewSignal[*model.HostExperimentsConfig](nil), stopped: ui.NewSignal(false),
		query: ui.NewSignal(""), filter: ui.NewSignal(0), status: ui.NewSignal[*model.HostExperimentsStatus](nil), details: ui.NewSignal(false),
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
	var status model.HostExperimentsStatus
	v.Load("experiments.config", func() error {
		cfg, revision = v.readConfig()
		status = v.Svc.GetHostExperimentsStatus()
		return nil
	}, func(err error) {
		if err != nil {
			v.Error(err)
			return
		}
		v.stopped.Set(!status.RelayProxyRunning)
		v.status.Set(&status)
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
	v.persist(func(cfg model.HostExperimentsConfig) (model.HostExperimentsConfig, string) {
		if items == nil {
			return model.HostExperimentsConfig{}, notice
		}
		next := updated(cfg, items, enable)
		if !next.Enabled && len(next.Overrides) > 0 {
			return next, v.T("settingsHostFlagsPausedEdited")
		}
		return next, notice
	})
}

func (v *panel) persist(apply func(model.HostExperimentsConfig) (model.HostExperimentsConfig, string)) {
	svc := v.Svc
	var saved model.HostExperimentsConfig
	var notice string
	var revision int64
	v.Do(saveKey, func() error {
		next, message := apply(svc.GetConfig().HostExperiments)
		if err := svc.SaveHostExperimentsConfig(next); err != nil {
			return errors.New(v.T("settingsHostDevModeSaveFailed", "error", err.Error()))
		}
		saved, revision = v.readConfig()
		notice = message
		return nil
	}, func() {
		v.accept(saved, revision)
		v.Toast(notice)
	})
}

func (v *panel) setEnabled(enabled bool) {
	key := "settingsHostFlagsPaused"
	if enabled {
		key = "settingsHostFlagsResumed"
	}
	v.persist(func(cfg model.HostExperimentsConfig) (model.HostExperimentsConfig, string) {
		cfg.Enabled = enabled
		return cfg, v.T(key)
	})
}

func (v *panel) enableItems(items []item, notice string) {
	apply := func() { v.save(items, true, notice) }
	scope := ""
	if len(items) > 1 {
		scope = fmt.Sprintf("%s (%d)", v.T("settingsHostFlagsEnableAll"), len(items))
		if len(items) < len(allItems) {
			titles := make([]string, 0, len(items))
			for _, i := range items {
				titles = append(titles, v.T(i.key+"Title"))
			}
			scope += "\n" + strings.Join(titles, " · ")
		}
	}
	switch {
	case slices.ContainsFunc(items, func(i item) bool { return i.highImpact }):
		detail := strings.TrimSpace(scope + "\n" + v.T("settingsHostFlagsEnableConfirmDetail"))
		v.Confirm(v.T("settingsHostFlagsEnableConfirmTitle"), detail, apply)
	case scope != "" && (v.filter.Peek() != 0 || strings.TrimSpace(v.query.Peek()) != ""):
		v.Confirm(v.T("settingsHostFlagsEnableAll"), scope, apply)
	default:
		apply()
	}
}

func (v *panel) content() {
	ui.Show(func() bool { return v.saved.Get() != nil }, func() {
		kit.Toolbar(func() {
			ui.Dynamic(func() {
				cfg := *v.saved.Get()
				total := len(allItems)
				on := countSelected(cfg, allItems)
				label := func(key string, count int) string { return fmt.Sprintf("%s %d", v.T(key), count) }
				kit.Segmented(v.filter, label("settingsHostFlagsFilterAll", total), label("settingsHostFlagsFilterEnabled", on),
					label("settingsHostFlagsFilterDisabled", total-on)).Label(v.T("settingsExperimentsTab"))
			})
			ui.Text(v.T("settingsHostFlagsScopeHint")).Style(kit.MutedStyle).Tooltip(v.T("settingsHostFlagsScopeTooltip"))
			ui.Show(v.saving, func() { kit.Spinner().Label(v.T("commonSaving")) })
			ui.Row().Style(s.Align(s.Center), s.Grow(1), s.Basis(252), s.MinWidth(0), s.Gap(6)).Children(func() {
				placeholder := v.T("settingsHostFlagsSearchPlaceholder")
				search := ui.SearchField(v.query).Label(placeholder).Placeholder(placeholder).Style(s.Grow(1), s.MinWidth(0), s.Height(32))
				ui.Shortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
				ui.Show(func() bool { return v.filter.Get() != 0 }, func() {
					kit.IconButton("eraser", v.T("settingsHostFlagsClearFilter"), func() { v.clearFilters(); search.Focus() })
				})
				v.AIAssistButton("experiments")
			})
		})
		v.controls()

		ui.Show(v.stopped, func() {
			kit.Toolbar(func() {
				ui.Text(v.T("settingsHostDevModeGatewayStopped")).Style(s.TextColor(s.Palette.Warning), s.FontSize(13), s.Grow(1))
			})
		})
		list := ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), kit.ChangeFade(v.filter.Get), s.Gap(16), s.Padding(0, 8, 16, 0), s.FontSize(13))
		list.Children(func() { ui.Dynamic(v.list) })
		ui.Watch(v.filter.Get, func(_, _ int) { list.ScrollTo(0, 0) })
		ui.Watch(v.query.Get, func(_, _ string) { list.ScrollTo(0, 0) })
	}, func() { kit.Empty(v.T("commonLoading"), "") })
	v.detailsDialog()
}

func (v *panel) clearFilters() {
	v.query.Set("")
	v.filter.Set(0)
}

func (v *panel) list() {
	cfg := *v.saved.Get()
	q, mode := strings.ToLower(strings.TrimSpace(v.query.Get())), v.filter.Get()
	found := false
	for _, g := range groups {
		var visible []item
		for _, i := range g.items {
			on := i.selected(cfg)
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
			kit.DialogOutlineButton(v.T("settingsHostFlagsClearFilter"), "", v.clearFilters)
		})
	}
}

func (v *panel) section(cfg model.HostExperimentsConfig, g group, visible []item) {
	// 搜索和筛选只改变可见项，组内计数和批量操作仍覆盖整组。
	on := countSelected(cfg, g.items)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		kit.Toolbar(func() {
			kit.Heading(v.T(g.key))
			kit.Muted(fmt.Sprintf("%d/%d", on, len(g.items)))
			kit.Spacer()
			batch := func(key string, enable bool) {
				label := v.T(key)
				if len(visible) < len(g.items) {
					label += fmt.Sprintf(" (%d)", len(g.items))
				}
				kit.DialogQuietButton(label, "", func() { v.toggleGroup(g, enable) }).Disabled(v.saving).
					Style(s.Height(26), s.FontSize(12), s.PaddingX(6)).Tooltip(v.T(g.key) + " · " + label)
			}
			if on > 0 {
				batch("settingsHostFlagsDisableAll", false)
			}
			if on < len(g.items) {
				batch("settingsHostFlagsEnableAll", true)
			}
		})
		grid := ui.Box().Style(s.Width(s.Fill), s.GapX(12), s.GapY(8))
		if g.key == "settingsHostFlagGroupFeatured" {
			grid.Style(s.Padding(8), s.Radius(12), s.Background(s.Palette.Accent.Alpha(.04)),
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
				v.row(i, i.selected(cfg))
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
	notice := v.T(key, "group", v.T(g.key), "count", strconv.Itoa(len(g.items)))
	if enable {
		v.enableItems(g.items, notice)
		return
	}
	label := v.T("settingsHostFlagsDisableAll")
	scope := fmt.Sprintf("%s (%d)", v.T(g.key), len(g.items))
	v.ConfirmDanger(label, scope, label, func() { v.save(g.items, false, notice) })
}

func (v *panel) row(i item, on bool) {
	title := v.T(i.key + "Title")
	checked := ui.NewSignal(on)
	toggle := func() {
		// 与已保存状态保持一致，失败时也不留下错误的勾选。
		checked.Set(on)
		if v.Svc == nil {
			return
		}
		key := "settingsHostFlag"
		if i.restart {
			key += "Restart"
		}
		if on {
			key += "DisabledNotice"
			v.save([]item{i}, false, v.T(key, "name", title))
			return
		}
		key += "EnabledNotice"
		v.enableItems([]item{i}, v.T(key, "name", title))
	}
	kit.CheckCard(checked, title).Tooltip(v.T("settingsHostFlagsFlagTooltipPrefix") + strings.Join(i.flags, ", ")).
		Disabled(v.saving).OnChange(toggle).Children(func() {
		ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(4)).Children(func() {
			kit.Toolbar(func() {
				ui.Text(title).Style(s.FontWeight(s.Medium))
				if i.highImpact {
					kit.StatusBadge(v.T("settingsHostFlagsHighImpactBadge"), s.Palette.Warning)
				}
				if i.restart {
					kit.StatusBadge(v.T("settingsHostFlagRestartBadge"), s.Palette.TextMuted)
				}
			})
			kit.Muted(v.T(i.key + "Desc"))
		})
		kit.CheckMark(checked.Get)
	})
}
