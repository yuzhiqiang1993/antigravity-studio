package kit

import (
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// QuotaThresholdFields 只修改草稿，账号页和调度配置页各自在保存时提交。
func (p *Page) QuotaThresholdFields(fiveHour, weekly *ui.Signal[string]) {
	presets := []int{1, 2, 3, 5, 10, 15, 20}
	hint := p.T("accountsRelayThresholdHint")
	RelayChoice(p.T("accountsRelayThresholdLabel"), fiveHour, presets, "%").Tooltip(hint)
	RelayChoice(p.T("accountsRelayWeeklyThresholdLabel"), weekly, presets, "%").Tooltip(hint)

	both := p.T("accountsPoolThresholdBoth")
	ui.Row().Style(s.Gap(6), s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Children(func() {
		ui.Text(both).Style(s.Grow(1), s.MinWidth(0))
		ui.Text(p.T("accountsPoolThresholdDefaultSuffix") + " " + strconv.Itoa(model.DefaultCandidateMinPercent) + "%")
	})
	ui.Row().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
		for _, pct := range presets {
			value := strconv.Itoa(pct)
			selected := func() bool { return fiveHour.Get() == value && weekly.Get() == value }
			ui.ButtonBase().Label(both+" "+value+"%").Checked(selected).
				Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(26), s.Radius(7), s.FontSize(11),
					s.Background(PopupSurface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					s.Hover(s.BorderColor(s.Palette.BorderStrong)), feedback,
					s.Checked(s.BorderColor(s.Palette.Accent.Alpha(.5)), s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.10)))).
				OnClick(func() { fiveHour.Set(value); weekly.Set(value) }).Children(func() { ui.Text(value + "%") })
		}
	})
}

// ApplyQuotaThresholds 保留未修改的旧版统一值和按窗口继承的配置。
func ApplyQuotaThresholds(cfg *model.AccountPoolRelayConfig, fiveHour, weekly *ui.Signal[string]) {
	five, _ := strconv.Atoi(fiveHour.Peek())
	week, _ := strconv.Atoi(weekly.Peek())
	if current := cfg.QuotaThresholds(); current.FiveHour != five || current.Weekly != week {
		cfg.SetQuotaThresholds(five, week)
	}
}

// RelayChoice 也显示通过 CLI 等入口设定的非预设值。
func RelayChoice(title string, selected *ui.Signal[string], presets []int, suffix string) ui.Element {
	current, _ := strconv.Atoi(selected.Peek())
	if !slices.Contains(presets, current) {
		presets = append(slices.Clone(presets), current)
		slices.Sort(presets)
	}
	values := make([]string, len(presets))
	for i, n := range presets {
		values[i] = strconv.Itoa(n)
	}
	return ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true),
			s.TextColor(s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1")))).TooltipTruncated()
		DialogSelect(selected, values, func(base string) string { return base + suffix }).Label(title).
			Style(s.Height(28), s.Width(78), s.MinWidth(0), s.Radius(8), s.Gap(6), s.FontSize(12),
				s.FontWeight(s.Semibold), s.NoShrink(true), s.TextColor(func() s.Color {
					if suffix == "%" {
						return TitleColor()
					}
					return s.Palette.Text
				}))
	})
}
