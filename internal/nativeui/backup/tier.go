package backup

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 对应 tierBadgeStyle。暗色的半透明渐变先叠加在底色上，保留透出页面背景的透明度。
func tierSurface(text, edge, base string, angle float32, stops []ui.GradientStop, shadows ...s.BoxShadow) s.Attr {
	bg := s.Hex(base)
	for i, stop := range stops {
		stops[i].Color = stop.Color.Over(bg)
	}
	return s.Of(s.TextColor(s.Hex(text)), s.BorderColor(s.Hex(edge)), s.Shadow(shadows),
		ui.GradientFill(&ui.LinearGradient{Angle: angle, Stops: stops}))
}

// 名牌顺序与 tier 的排序值一致，预览时账号动作另行排序。
var tierLooks = [][2]s.Attr{
	{
		tierSurface("#F5D0FE", "#c084fce0", "#1A102E", 135, []ui.GradientStop{
			{Color: s.Hex("#130B24"), At: 0.0}, {Color: s.Hex("#2D1659"), At: 0.5}, {Color: s.Hex("#521E7D"), At: 0.84}, {Color: s.Hex("#6D28D9"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#fae8ff5c")},
			s.BoxShadow{Y: 2, Blur: 8, Spread: -1, Color: s.Hex("#6d28d957")},
		),
		tierSurface("#FAE8FF", "#d8b4fed9", "#160E28", 135, []ui.GradientStop{
			{Color: s.Hex("#10091E"), At: 0.0}, {Color: s.Hex("#2B1456"), At: 0.5}, {Color: s.Hex("#581C87"), At: 0.84}, {Color: s.Hex("#7C3AED"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#fae8ff6b")},
			s.BoxShadow{Blur: 14, Color: s.Hex("#a855f757")},
		),
	},
	{
		tierSurface("#FDE68A", "#d9a441e0", "#1C1712", 135, []ui.GradientStop{
			{Color: s.Hex("#181411"), At: 0.0}, {Color: s.Hex("#2C2113"), At: 0.52}, {Color: s.Hex("#422F15"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#fff8dc4d")},
			s.BoxShadow{Y: 2, Blur: 6, Spread: -1, Color: s.Hex("#925c0e47")},
		),
		tierSurface("#FEF08A", "#fbbf24d1", "#1A140C", 135, []ui.GradientStop{
			{Color: s.Hex("#14100B"), At: 0.0}, {Color: s.Hex("#2D2111"), At: 0.52}, {Color: s.Hex("#473214"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#fffbeb57")},
			s.BoxShadow{Blur: 12, Color: s.Hex("#f59e0b42")},
		),
	},
	{
		tierSurface("#075985", "#0284c76b", "#E6F4FC", 135, []ui.GradientStop{
			{Color: s.Hex("#F2FAFF"), At: 0.0}, {Color: s.Hex("#DCF1FD"), At: 0.58}, {Color: s.Hex("#CBE8FA"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#ffffffeb")},
			s.BoxShadow{Inset: true, Y: -1, Color: s.Hex("#07598514")},
			s.BoxShadow{Y: 1, Blur: 2, Color: s.Hex("#0759851a")},
		),
		tierSurface("#BAE6FD", "#38bdf870", "#0c4a6e5c", 135, []ui.GradientStop{
			{Color: s.Hex("#0e74905c"), At: 0.0}, {Color: s.Hex("#0c4a6e38"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#e0f2fe2e")},
			s.BoxShadow{Y: 1, Blur: 2.5, Color: s.Hex("#0000003d")},
		),
	},
	{
		tierSurface("#714708", "#b47c1c9e", "#FAECC4", 135, []ui.GradientStop{
			{Color: s.Hex("#FFFDF5"), At: 0.0}, {Color: s.Hex("#FAE8B4"), At: 0.48}, {Color: s.Hex("#ECC978"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#fffffff0")},
			s.BoxShadow{Inset: true, Y: -1, Color: s.Hex("#a1660c2e")},
			s.BoxShadow{Y: 1, Blur: 2.5, Color: s.Hex("#925c0e29")},
		),
		tierSurface("#FDE08D", "#f5bc4c8f", "#b4822638", 135, []ui.GradientStop{
			{Color: s.Hex("#fbbf244d"), At: 0.0}, {Color: s.Hex("#b4781833"), At: 0.52}, {Color: s.Hex("#784a0c4d"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#fff8dc42")},
			s.BoxShadow{Y: 1, Blur: 3, Color: s.Hex("#00000047")},
		),
	},
	{
		tierSurface("#3730A3", "#6366f185", "#E6ECFF", 135, []ui.GradientStop{
			{Color: s.Hex("#F6F8FF"), At: 0.0}, {Color: s.Hex("#E2EAFF"), At: 0.48}, {Color: s.Hex("#CED9FF"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#fffffff0")},
			s.BoxShadow{Inset: true, Y: -1, Color: s.Hex("#4338ca1f")},
			s.BoxShadow{Y: 1, Blur: 2, Color: s.Hex("#4338ca1f")},
		),
		tierSurface("#C7D2FE", "#818cf885", "#4f46e53d", 135, []ui.GradientStop{
			{Color: s.Hex("#818cf857"), At: 0.0}, {Color: s.Hex("#4f46e533"), At: 0.55}, {Color: s.Hex("#312e814d"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#e0e7ff3d")},
			s.BoxShadow{Y: 1, Blur: 2.5, Color: s.Hex("#00000042")},
		),
	},
	{
		tierSurface("#243B53", "#647d9880", "#E6ECF2", 135, []ui.GradientStop{
			{Color: s.Hex("#F8FAFC"), At: 0.0}, {Color: s.Hex("#E6EEF5"), At: 0.5}, {Color: s.Hex("#D5E0EB"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#fffffff2")},
			s.BoxShadow{Inset: true, Y: -1, Color: s.Hex("#243b531a")},
			s.BoxShadow{Y: 1, Blur: 2, Color: s.Hex("#0f172a14")},
		),
		tierSurface("#E2E8F0", "#94a3b86b", "#94a3b82e", 135, []ui.GradientStop{
			{Color: s.Hex("#cbd5e13d"), At: 0.0}, {Color: s.Hex("#64748b24"), At: 0.55}, {Color: s.Hex("#3341553d"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Color: s.Hex("#f8fafc33")},
			s.BoxShadow{Y: 1, Blur: 2, Color: s.Hex("#0000003d")},
		),
	},
	{
		tierSurface("#526071", "#94a3b875", "#EEF2F6", 180, []ui.GradientStop{
			{Color: s.Hex("#EAEEF4"), At: 0.0}, {Color: s.Hex("#F8FAFC"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Blur: 1.5, Color: s.Hex("#0f172a11")},
			s.BoxShadow{Y: 1, Color: s.Hex("#fffffff2")},
		),
		tierSurface("#94A3B8", "#94a3b842", "#0f172a73", 180, []ui.GradientStop{
			{Color: s.Hex("#090e1a85"), At: 0.0}, {Color: s.Hex("#1e293b47"), At: 1.0},
		},
			s.BoxShadow{Inset: true, Y: 1, Blur: 2, Color: s.Hex("#0000006b")},
			s.BoxShadow{Y: 1, Color: s.Hex("#ffffff0d")},
		),
	},
}

func (w *workspace) tierBadge(row accountRow) {
	rank := min(row.rank, len(tierLooks)-1)
	label := w.T(row.tier)
	tip := label
	if rank < 2 {
		label = strings.ToUpper(label)
	}
	if rank == 3 {
		tip = w.T("accountsNewModelsHint")
	} else if rank == 5 {
		tip = w.T("accountsTierProGeminiOnlyTooltip")
	}
	ui.Box().Group().Tooltip(tip).Style(s.Height(18.5), s.MaxWidth(s.Fill), s.Padding(0, 6.5), s.Radius(5), s.BorderWidth(1), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		s.FontSize(10.5), s.FontWeight(s.Bold), s.LetterSpacing(.16), s.When(rank < 2, s.FontWeight(800), s.LetterSpacing(.6), s.Height(19), s.FontSize(10), s.Padding(0, 7)), s.When(rank == 6, s.FontWeight(s.Semibold)),
		s.Dynamic(func() s.Attr {
			if ui.Current().Theme().Dark {
				return tierLooks[rank][1]
			}
			return tierLooks[rank][0]
		})).Children(func() {
		if rank < 2 || rank == 3 {
			color := s.Hex("#FFFBEB").Alpha(.28)
			if rank == 0 {
				color = s.Hex("#F5D0FE").Alpha(.35)
			} else if rank == 3 {
				color = s.LightDark(s.Hex("#FFFFFF").Alpha(.5), s.Hex("#FFFBEB").Alpha(.18))
			}
			ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Width(s.Percent(140)), s.Height(s.Fill), s.Top(0), s.Left(0), s.TranslatePercent(-71.43, 0), s.Skew(-24, 0),
				ui.GradientFill(&ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: color.Alpha(0)}, {At: .5, Color: color}, {At: 1, Color: color.Alpha(0)}}}),
				s.When(motionEnabled, s.GroupHover(s.TranslatePercent(103.57, 0))), s.When(func() bool { return !motionEnabled() }, s.Opacity(0)), sheenFeedback)
		}
		ui.Text(label).Style(s.LineHeight(1), s.MaxWidth(s.Fill), s.SingleLine(true))
	})
}
