package accounts

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

var (
	settingsTurn = ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 260 * time.Millisecond, Ease: iconEase}})
	popoverStyle = s.Of(s.Radius(14), s.Padding(14), s.Gap(12), s.FontSize(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.9)),
		s.Background(func() s.Color { return kit.Colors().High }), s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Spread: -8, Color: s.LightDark(s.RGBA(15, 23, 42, .2), s.RGBA(0, 0, 0, .58))}),
		s.Origin(1, 0), s.Enter(s.Scale(.96), s.Y(-4)), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.CubicBezier(.2, .9, .25, 1)}}))
)

type preferences struct {
	compact, bars, tier, runtime, tags, proxy, tickets, synced, diagnostics bool
	reset, features, note                                                   string
}

func defaults() preferences { return cardPreferences(store.DefaultDesktopPreferences().CardViewConfig) }

func cardPreferences(c store.AccountCardViewConfig) preferences {
	key := func(prefix, raw string) string {
		if raw == "" {
			return ""
		}
		return "accountsCardView" + prefix + strings.ToUpper(raw[:1]) + raw[1:]
	}
	return preferences{compact: c.Density == "compact", bars: c.QuotaStyle == "bar", tier: c.ShowTierBadge, runtime: c.ShowRuntimeRow, tags: c.ShowCustomTags, proxy: c.ShowProxy, tickets: c.ShowBankedReset, synced: c.ShowSyncTime, diagnostics: c.ShowDiagnostics,
		reset: key("Reset", c.ResetTime), features: key("Feature", c.FeatureModels), note: key("Note", c.NoteMode)}
}

func (pref preferences) config() store.AccountCardViewConfig {
	field := func(key, prefix string) string {
		return strings.ToLower(strings.TrimPrefix(key, "accountsCardView"+prefix))
	}
	c := store.AccountCardViewConfig{Density: "standard", QuotaStyle: "ring", ShowTierBadge: pref.tier, ShowRuntimeRow: pref.runtime, ShowCustomTags: pref.tags, ShowProxy: pref.proxy, ShowBankedReset: pref.tickets, ShowSyncTime: pref.synced, ShowDiagnostics: pref.diagnostics,
		ResetTime: field(pref.reset, "Reset"), FeatureModels: field(pref.features, "Feature"), NoteMode: field(pref.note, "Note")}
	if pref.compact {
		c.Density = "compact"
	}
	if pref.bars {
		c.QuotaStyle = "bar"
	}
	return c
}

func (v *page) displayButton(expanded func() bool) {
	open := ui.NewSignal(false)
	modified := func() bool { return v.prefs.Get() != defaults() }
	button := ui.ButtonBase().Label(v.T("accountsCardViewButton")).Tooltip(v.T("accountsCardViewTooltip")).
		Disabled(func() bool { return v.data.Get() == nil }).OnClick(func() { open.Set(!open.Peek()) }).Style(toolStyle, s.Padding(0), s.MinWidth(30), s.BorderWidth(1), s.BorderColor(s.Transparent), s.When(expanded, s.Padding(0, 8)), s.When(motionEnabled, s.Pressed(s.Scale(.97))),
		s.When(func() bool { return open.Get() || modified() }, s.Background(s.Palette.Accent.Alpha(.12)), s.TextColor(s.Palette.Accent), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.38))))
	button.Children(func() {
		kit.Icon("sliders-horizontal", 15)
		ui.Show(expanded, func() { ui.Text(v.T("accountsCardViewButton")).Style(s.SingleLine(true)) })
		ui.Show(modified, func() {
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(2.5), s.Background(s.Palette.Accent), s.When(func() bool { return !expanded() }, s.Position(s.Absolute), s.Top(2), s.Right(2)))
		})
		ui.Show(expanded, func() { kit.Icon("chevron-down", 11) })
	})
	size := ui.Current().Size()
	ui.Popover(button, open, func(panel ui.Element) {
		fade := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: 150 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.2, .9, .25, 1)}})
		panel.Scrollbars(false).Label(v.T("accountsCardViewTitle")).Style(popoverStyle, ui.LiveOpacity(fade), s.MaxHeight(s.Percent(92)), s.MaxWidth(s.Percent(96)), s.Overflow(s.Scroll), s.Width(func() s.Length {
			if size.Get().Width <= 1040 {
				return 316
			}
			return 344
		}))
		ui.Row().Style(line).Children(func() {
			ui.Text(v.T("accountsCardViewTitle")).Style(stretch, s.FontWeight(s.Semibold), s.FontSize(13))
			ui.ButtonBase().Style(toolStyle, s.TextColor(kit.TitleColor)).Label(v.T("accountsCardViewReset")).Disabled(func() bool { return !modified() }).OnClick(func() { v.prefs.Set(defaults()) }).Children(func() {
				kit.Icon("rotate-ccw", 12)
				ui.Text(v.T("accountsCardViewReset"))
			})
		})
		ui.Divider()
		ui.Column().Style(s.Gap(8)).Children(v.displayChoices)
		ui.Divider()
		v.modules()
		ui.Divider()
		ui.Row().Style(line, s.FontSize(11.5), s.TextColor(s.Palette.TextMuted)).Children(func() {
			kit.Icon("shield", 13)
			ui.Text(v.T("accountsCardViewSafetyFooter")).Style(stretch, s.SingleLine(true))
		})
	}, ui.Placement{Align: s.End, Offset: 8})
}

func (v *page) displayChoices() {
	p := v.prefs.Peek()
	choice := func(key string, index func() int, apply func(int), options ...string) {
		selected := ui.NewSignal(index())
		ui.Watch(v.prefs.Get, func(next, _ preferences) { p = next; selected.Set(index()) })
		labels := make([]string, len(options))
		for i, k := range options {
			labels[i] = v.T("accountsCardView" + k)
		}
		ui.Row().Style(line).Children(func() {
			label := v.T("accountsCardView" + key)
			ui.Text(label).Style(s.Width(68), s.FontSize(12), s.SingleLine(true)).Tooltip(label)
			bar := kit.Segmented(selected, labels...).FillEqually()
			bar.Label(label).Style(stretch, s.Width(s.Auto), s.Height(30), s.Radius(9), s.Padding(2), s.Gap(1)).OnChange(func() { apply(selected.Peek()); v.prefs.Set(p) })
			for i, text := range labels {
				bar.Choice(i).Style(s.FontSize(11), s.Height(24), s.MinHeight(24), s.Padding(0, 2)).Tooltip(text)
			}
		})
	}
	index := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	choice("Density", func() int { return index(!p.compact) }, func(i int) { p.compact = i == 0 }, "DensityCompact", "DensityStandard")
	choice("QuotaStyle", func() int { return index(p.bars) }, func(i int) { p.bars = i == 1 }, "QuotaRing", "QuotaBar")
	group := func(key string, field *string, options ...string) {
		current := func() int { return max(0, slices.Index(options, strings.TrimPrefix(*field, "accountsCardView"))) }
		choice(key, current, func(i int) { *field = "accountsCardView" + options[i] }, options...)
	}
	group("ResetTime", &p.reset, "ResetHidden", "ResetCountdown", "ResetFull")
	group("FeatureModels", &p.features, "FeatureHidden", "FeatureSummary", "FeatureAll")
	if !v.Private {
		group("NoteMode", &p.note, "NoteHidden", "NoteFilled", "NoteAlways")
	}
}

func (v *page) modules() {
	ui.Dynamic(func() {
		d, p := v.data.Get(), v.prefs.Get()
		if d == nil {
			return
		}
		type item struct {
			key   string
			field *bool
		}
		fields := []item{{"Tier", &p.tier}, {"Runtime", &p.runtime}}
		if !v.Private {
			fields = append(fields, item{"Tags", &p.tags}, item{"Proxy", &p.proxy})
		}
		fields = append(fields, item{"Tickets", &p.tickets}, item{"SyncTime", &p.synced})
		if d.developer {
			fields = append(fields, item{"Diagnostics", &p.diagnostics})
		}
		n := 0
		for _, f := range fields {
			if *f.field {
				n++
			}
		}
		ui.Row().Style(line, s.TextColor(s.Palette.TextMuted), s.FontSize(11.5), s.FontWeight(s.Semibold)).Children(func() {
			ui.Text(v.T("accountsCardViewModulesSection")).Style(stretch)
			ui.Text(fmt.Sprintf("%d/%d", n, len(fields))).Style(s.Font("monospace"))
		})
		ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(6)).Children(func() {
			for _, f := range fields {
				label, on := v.T("accountsCardViewModule"+f.key), *f.field
				ui.ButtonBase().Role(ui.RoleCheckBox).Checked(on).Label(label).Tooltip(label).Style(chipStyle, s.Height(32), s.Gap(8), s.Radius(8), s.Padding(0, 10), s.When(motionEnabled, s.Pressed(s.Scale(.98))), s.Justify(s.Start), s.FontSize(12),
					s.When(on, s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent.Alpha(.32)), s.Background(s.Palette.Accent.Alpha(.08)))).OnClick(func() { *f.field = !on; v.prefs.Set(p) }).Children(func() {
					ui.Box().Style(s.Width(14), s.Height(14), s.Radius(4), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Justify(s.Center),
						s.When(on, s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent))).Children(func() {
						if on {
							kit.Icon("check", 10).Style(s.TextColor(s.Palette.AccentText))
						}
					})
					ui.Text(label).Style(stretch, s.SingleLine(true))
				})
			}
		})
	})
}
