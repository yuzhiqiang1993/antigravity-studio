package experiments

import (
	"maps"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func (v *panel) controls() {
	kit.Toolbar(func() {
		ui.Dynamic(func() {
			cfg := *v.saved.Get()
			if len(cfg.Overrides) > 0 {
				key := "settingsHostFlagsResume"
				if cfg.Enabled {
					key = "settingsHostFlagsPause"
				}
				ui.Button(v.T(key)).Disabled(v.saving).OnClick(func() { v.setEnabled(!cfg.Enabled) })
				ui.Button(v.T("settingsHostFlagsClear")).Disabled(v.saving).OnClick(func() {
					v.Confirm(v.T("settingsHostFlagsClear"), v.T("settingsHostFlagsClearDetail"), func() { v.save(nil, false, v.T("settingsHostFlagsResetNotice")) })
				})
			}
			if countSelected(cfg, allItems) < len(allItems) {
				ui.Button(v.T("settingsHostFlagsEnableAll")).Disabled(v.saving).OnClick(func() {
					v.enableItems(allItems, v.T("settingsHostFlagsEnableAllNotice", "count", strconv.Itoa(len(allItems))))
				})
			}
		})
		kit.Spacer()
		ui.Button(v.T("settingsHostFlagsDetails")).Checked(v.details).OnClick(func() { v.details.Set(!v.details.Peek()) })
		ui.Button(v.T("settingsHostFlagsRecheck")).OnClick(v.reload)
	})
	ui.Show(func() bool { cfg := v.saved.Get(); return !cfg.Enabled && len(cfg.Overrides) > 0 }, func() {
		kit.Muted(v.T("settingsHostFlagsPausedHint"))
	})
}

func (v *panel) changeDetails() {
	cfg, status := v.saved.Get(), v.status.Get()
	ui.Column().Style(s.Gap(8), s.Padding(12), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		kit.Heading(v.T("settingsHostFlagsSavedDetails", "count", strconv.Itoa(len(cfg.Overrides))))
		for _, key := range slices.Sorted(maps.Keys(cfg.Overrides)) {
			ui.Text(key+" = "+strconv.FormatBool(cfg.Overrides[key])).Style(s.Font("monospace"), s.FontSize(12), s.BreakAll(true)).Selectable()
		}
		kit.Muted(v.T("settingsHostFlagsRoutingHint"))
		if status == nil || status.LastInterceptedAtMs == 0 {
			kit.Muted(v.T("settingsHostFlagsNoResponse"))
			return
		}
		if status.LastError != "" {
			ui.Text(v.T("settingsHostFlagsResponseError")).Style(s.TextColor(s.Palette.Warning))
			return
		}
		kit.Heading(v.T("settingsHostFlagsAppliedDetails", "count", strconv.Itoa(status.LastAppliedCount), "time", time.UnixMilli(status.LastInterceptedAtMs).Format("2006-01-02 15:04:05")))
		for _, change := range status.LastChanges {
			from := v.T("settingsHostFlagsNoPreviousValue")
			if change.From != nil {
				from = strconv.FormatBool(*change.From)
			}
			source := "settingsHostFlagsSourceOverride"
			if change.Source == "routing" {
				source = "settingsHostFlagsSourceRouting"
			}
			operation := from + " → " + strconv.FormatBool(change.To)
			if change.Added {
				operation = v.T("settingsHostFlagsAdded") + " → " + strconv.FormatBool(change.To)
			}
			ui.Text(change.Name+" · "+v.T(source)+" · "+operation).Style(s.Font("monospace"), s.FontSize(12), s.BreakAll(true)).Selectable()
		}
	})
}
