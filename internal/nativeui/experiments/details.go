package experiments

import (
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

var detailsSoftBg = func() s.Color { return kit.Colors().Variant.Alpha(.50) }

func (v *panel) controls() {
	kit.Toolbar(func() {
		ui.Dynamic(func() {
			cfg := *v.saved.Get()
			if len(cfg.Overrides) > 0 {
				key, icon := "settingsHostFlagsResume", "play"
				if cfg.Enabled {
					key, icon = "settingsHostFlagsPause", "power"
				}
				kit.DialogOutlineButton(v.T(key), icon, func() { v.setEnabled(!cfg.Enabled) }).Disabled(v.saving).Style(s.Height(30), s.PaddingX(10))
			}
			if countSelected(cfg, allItems) < len(allItems) {
				label := v.T("settingsHostFlagsEnableAll")
				kit.DialogQuietButton(label+" ("+strconv.Itoa(len(allItems))+")", "", func() {
					v.enableItems(allItems, v.T("settingsHostFlagsEnableAllNotice", "count", strconv.Itoa(len(allItems))))
				}).Disabled(v.saving)
			}
			if len(cfg.Overrides) > 0 {
				label := v.T("settingsHostFlagsClear")
				kit.DialogQuietButton(label, "trash-2", func() {
					v.ConfirmDanger(label, v.T("settingsHostFlagsClearDetail"), label, func() { v.save(nil, false, v.T("settingsHostFlagsResetNotice")) })
				}).Disabled(v.saving).Style(s.Hover(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.08))))
			}
		})
		kit.Spacer()
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MarginLeft(s.AutoMargin)).Children(func() {
			kit.DialogOutlineButton(v.T("settingsHostFlagsDetails"), "list-checks", func() { v.details.Set(true) }).Style(s.Height(30), s.PaddingX(10))
			kit.IconButton("refresh-cw", v.T("settingsHostFlagsRecheck"), v.reload).Style(s.Size(30))
		})
	})
	ui.Show(func() bool { cfg := v.saved.Get(); return !cfg.Enabled && len(cfg.Overrides) > 0 }, func() {
		kit.Muted(v.T("settingsHostFlagsPausedHint"))
	})
}

func (v *panel) detailsDialog() {
	ui.Dialog(v.details, func(panel ui.Element) {
		dismiss := func() { v.details.Set(false) }
		kit.DialogScaffold(panel, kit.DialogSpec{
			Title:         v.T("settingsHostFlagsDetails"),
			Icon:          "list-checks",
			Width:         640,
			CloseLabel:    v.T("commonClose"),
			OnClose:       dismiss,
			FooterBetween: true,
		}, func() {
			ui.Dynamic(v.changeDetails)
		}, func() {
			kit.DialogQuietButton(v.T("settingsHostFlagsRecheck"), "refresh-cw", v.reload)
			kit.DialogOutlineButton(v.T("commonClose"), "", dismiss)
		})
	})
}

func (v *panel) changeDetails() {
	cfg, status := v.saved.Get(), v.status.Get()
	if cfg == nil {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		v.appliedDetailsSection(status)
		v.savedDetailsSection(cfg.Overrides)
	})
}

func (v *panel) appliedDetailsSection(status *model.HostExperimentsStatus) {
	ui.Column().Style(kit.DialogCardStyle).Children(func() {
		switch {
		case status == nil || status.LastInterceptedAtMs == 0:
			ui.Row().Style(kit.DialogSoftCardStyle, s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.Icon("info", 15).Style(s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
				ui.Text(v.T("settingsHostFlagsNoResponse")).Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
			})
		case status.LastError != "":
			ui.Row().Style(kit.DialogBannerStyle(s.Palette.Warning), s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.Icon("triangle-alert", 15).Style(s.NoShrink(true), s.TextColor(s.Palette.Warning))
				ui.Text(v.T("settingsHostFlagsResponseError")).Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(s.Palette.Warning), s.Grow(1), s.MinWidth(0))
			})
		default:
			timestamp := time.UnixMilli(status.LastInterceptedAtMs).Format("2006-01-02 15:04:05")
			ui.Text(v.T("settingsHostFlagsAppliedDetails", "count", strconv.Itoa(status.LastAppliedCount), "time", timestamp)).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			if len(status.LastChanges) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.45)), s.Background(detailsSoftBg)).
					Dividers(s.Rule{Width: 1, Color: s.Palette.Border.Alpha(.38)}).Children(func() {
					for _, change := range status.LastChanges {
						v.appliedChangeRow(change)
					}
				})
			}
		}
		ui.Text(v.T("settingsHostFlagsRoutingHint")).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
	})
}

func (v *panel) appliedChangeRow(change model.HostExperimentChange) {
	source, tone := "settingsHostFlagsSourceOverride", s.Palette.Accent
	if change.Source == "routing" {
		source, tone = "settingsHostFlagsSourceRouting", s.Palette.Warning
	}
	operation := formatChangeOperation(v.T("settingsHostFlagsAdded"), v.T("settingsHostFlagsNoPreviousValue"), change)
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Text(change.Name).Style(s.Font("monospace"), s.FontSize(12), s.BreakAll(true), s.Grow(1), s.Basis(230), s.MinWidth(0)).Selectable()
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true), s.MaxWidth(s.Fill)).Children(func() {
			kit.StatusBadge(v.T(source), tone)
			ui.Text(operation).Style(s.Font("monospace"), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted)).Selectable()
		})
	})
}

func (v *panel) savedDetailsSection(overrides map[string]bool) {
	ui.Column().Style(kit.DialogCardStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
			ui.Text(v.T("settingsHostFlagsSavedDetails", "count", strconv.Itoa(len(overrides)))).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			if len(overrides) > 0 {
				kit.DialogQuietButton(v.T("commonCopy"), "copy", func() {
					v.CopyText(savedOverridesText(overrides), "commonCopied")
				})
			}
		})
		if len(overrides) > 0 {
			ui.Box().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(8), s.Background(detailsSoftBg)).Children(func() {
				ui.Text(savedOverridesText(overrides)).Style(s.Font("monospace"), s.FontSize(12), s.LineHeight(1.65), s.BreakAll(true)).Selectable()
			})
		}
	})
}

func formatChangeOperation(addedLabel, missingLabel string, change model.HostExperimentChange) string {
	if change.Added {
		return addedLabel + " → " + strconv.FormatBool(change.To)
	}
	from := missingLabel
	if change.From != nil {
		from = strconv.FormatBool(*change.From)
	}
	return from + " → " + strconv.FormatBool(change.To)
}

func savedOverridesText(overrides map[string]bool) string {
	lines := make([]string, 0, len(overrides))
	for _, key := range slices.Sorted(maps.Keys(overrides)) {
		lines = append(lines, key+" = "+strconv.FormatBool(overrides[key]))
	}
	return strings.Join(lines, "\n")
}
