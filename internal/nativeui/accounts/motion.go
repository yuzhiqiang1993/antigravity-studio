package accounts

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	good         = duo("#065f46", "#10b981")
	warn         = duo("#92400e", "#f59e0b")
	bad          = duo("#b91c1c", "#f87171")
	proAccent    = duo("#4338ca", "#818cf8")
	ultraAccent  = duo("#b45309", "#fbbf24")
	purpleAccent = duo("#7c3aed", "#c084fc")
	claudeBrand  = duo("#c2410c", "#fb923c")
)

func duo(light, dark string) s.Color { return s.LightDark(s.Hex(light), s.Hex(dark)) }
func dot(size int, color s.Color) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(float32(size)/2), s.NoShrink(true), s.Background(color))
}

func familyAccent(tab int) s.Color {
	if tab == 1 {
		return claudeBrand
	}
	return s.Palette.Accent
}
func tierAccent(key string) s.Color {
	switch key {
	case "accountsTierGroupUltra", "accountsTierUltra5x":
		return ultraAccent
	case "accountsTierUltra20x":
		return purpleAccent
	case "accountsTierGroupPro":
		return proAccent
	case poolTier:
		return good
	case "accountsTierGroupFree":
		return s.Palette.TextMuted
	case unavailable:
		return bad
	case unknown:
		return s.Palette.TextMuted
	default:
		return s.Palette.Accent
	}
}

func (e *entry) ultra() bool {
	return e.tierLabel == "accountsTierUltra5x" || e.tierLabel == "accountsTierUltra20x"
}

func cardFrame(e *entry, active ui.Reader[int]) s.Attr {
	shade := s.Hex("#0f172a")
	rim, shadow, hover := s.Palette.Border.Alpha(.85), shade.Alpha(.07), shade.Alpha(.13)
	if e.issue != "" {
		rim, shadow, hover = s.Palette.Border.Alpha(.72), shade.Alpha(.04), shade.Alpha(.1)
		if e.issue == "accountsBadgeSuspendedAccount" {
			rim = bad.Alpha(.36)
		}
	} else if e.ultra() {
		color := tierAccent(e.tierLabel)
		rim, shadow, hover = color.Alpha(.56), color.Alpha(.14), color.Alpha(.24)
	}
	return s.Of(s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(rim), s.Shadow(s.BoxShadow{Y: 4, Blur: 10, Spread: -2, Color: shadow}, s.BoxShadow{Y: 1, Blur: 2, Color: shade.Alpha(.05)}),
		s.Hover(s.BorderColor(s.Palette.TextMuted.Alpha(.7)), s.Shadow(s.BoxShadow{Y: 8, Blur: 20, Spread: -4, Color: hover}, s.BoxShadow{Y: 2, Blur: 6, Color: shade.Alpha(.06)})),
		s.Dynamic(func() s.Attr {
			tab := active.Get()
			if tab < 0 {
				return s.Attr{}
			}
			accent := familyAccent(tab)
			return s.Of(s.BorderColor(accent.Alpha(.45)), s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: accent.Alpha(.18)}), s.Hover(s.BorderColor(accent.Alpha(.45)), s.Shadow(s.BoxShadow{Y: 6, Blur: 22, Spread: -4, Color: accent.Alpha(.26)})))
		}), soft)
}

func decorate(frame ui.Element, active ui.Reader[int], e *entry, compact bool) {
	radius := float32(16)
	if compact {
		radius = 12
	}
	frame.Draw(func(p *ui.Painter, r ui.Rect) {
		if tab := active.Peek(); tab >= 0 {
			a := float32(.05)
			if p.Theme().Dark {
				a = .08
			}
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: familyAccent(tab).Alpha(a)}, {At: .6, Color: s.Transparent}, {At: 1, Color: s.Transparent}}}, radius)
			return
		}
		if !e.ultra() || e.issue != "" {
			return
		}
		color := tierAccent(e.tierLabel)
		alpha, glow := float32(.72), float32(.06)
		if e.tierLabel == "accountsTierUltra20x" {
			alpha, glow = .82, .08
		}
		if p.Theme().Dark {
			glow *= 1.5
		}
		p.Clip(r, radius, func() {
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1.5}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{At: .06, Color: color.Alpha(0)}, {At: .5, Color: color.Alpha(alpha)}, {At: .94, Color: color.Alpha(0)}}}, 0)
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y + 1.5, W: r.W, H: 36}, ui.LinearGradient{Angle: 180, From: color.Alpha(glow), To: color.Alpha(0)}, 0)
		})
	})
	frame.DrawOver(func(p *ui.Painter, r ui.Rect) {
		tab := active.Peek()
		if tab < 0 {
			return
		}
		color := p.Theme().Resolve(familyAccent(tab))
		kit.Marquee(p, r, radius, .48, color, color)
	})
}

func paintStatus(p *ui.Painter, r ui.Rect, color s.Color, active bool) {
	circle := func(size float32) ui.Rect {
		return ui.Rect{X: r.X + (r.W-size)/2, Y: r.Y + (r.H-size)/2, W: size, H: size}
	}
	if !active {
		a := float32(.16)
		if p.Theme().Dark {
			a = .25
		}
		p.Fill(circle(12), color.Alpha(a), 6)
		p.Fill(circle(6), color, 3)
		return
	}
	if !p.ReduceMotion() {
		p.AnimationFrameRate(60)
		phase := float32(p.Now().UnixMilli()%1400) / 1120
		if phase < 1 {
			t := cssEaseOut(phase)
			scale := .65 + .7*t
			p.Border(circle(16*scale), color.Alpha(.8*(1-t)), 2*scale, 8*scale)
		}
	}
	p.Fill(circle(18), color.Alpha(.08), 9)
	p.Fill(circle(14), color.Alpha(.18), 7)
	p.Fill(circle(8), color, 4)
}

type badgeColors struct{ from, mid, to, text, border s.Color }

func tierColors(e *entry) badgeColors {
	switch e.tierLabel {
	case "accountsTierUltra5x":
		return badgeColors{duo("#181411", "#14100b"), duo("#2c2113", "#2d2111"), duo("#422f15", "#473214"), duo("#fde68a", "#fef08a"), duo("#d9a441", "#fbbf24").Alpha(.88)}
	case "accountsTierUltra20x":
		return badgeColors{duo("#130b24", "#10091e"), duo("#2d1659", "#2b1456"), duo("#6d28d9", "#7c3aed"), duo("#f5d0fe", "#fae8ff"), duo("#c084fc", "#d8b4fe").Alpha(.88)}
	case "accountsTierEnterprise":
		return badgeColors{duo("#f0f9ff", "#13566f"), duo("#e0f2fe", "#0c4a6e"), duo("#bae6fd", "#12334a"), duo("#075985", "#bae6fd"), s.Palette.Accent.Alpha(.45)}
	case "accountsTierFree":
		return badgeColors{duo("#e4ebf2", "#090e1a"), duo("#eef2f7", "#111827"), duo("#f8fafc", "#1e293b"), duo("#475569", "#94a3b8"), s.Palette.Border}
	}
	if e.quota.EffectiveAdvancedModelsCohort() {
		return badgeColors{duo("#fffdf5", "#543e16"), duo("#fae8b4", "#403211"), duo("#ecc978", "#35250c"), duo("#714708", "#fde08d"), duo("#b47c1c", "#f5bc4c").Alpha(.62)}
	}
	if e.quota != nil && e.quota.ProChannelTier == model.ProChannelPromoGemini {
		return badgeColors{duo("#f8fafc", "#354356"), duo("#e6eef5", "#253244"), duo("#d5e0eb", "#202c40"), duo("#243b53", "#e2e8f0"), s.Palette.TextMuted.Alpha(.5)}
	}
	return badgeColors{duo("#f6f8ff", "#313565"), duo("#e2eaff", "#262d54"), duo("#ced9ff", "#1e274b"), duo("#3730a3", "#c7d2fe"), s.Hex("#6366f1").Alpha(.52)}
}

func (v *page) tierBadge(e *entry, compact bool) {
	colors := tierColors(e)
	label := v.T(e.tierLabel)
	badge := ui.Row()
	if e.ultra() {
		label = strings.ToUpper(label)
		badge.Role(ui.RoleButton).Focusable().Label(label).Tooltip(v.T("accountsTierUltraClickToSwitchHint")).Menu(func(m *ui.Menu) { v.ultraMenu(m, e) })
	} else if e.quota.EffectiveAdvancedModelsCohort() {
		badge.Tooltip(v.T("accountsNewModelsHint"))
	} else if e.quota != nil && e.quota.ProChannelTier == model.ProChannelPromoGemini {
		badge.Tooltip(v.T("accountsTierProGeminiOnlyTooltip"))
	}
	badge.Style(s.Height(20), s.Padding(0, 7), s.Radius(5), s.FontSize(11), s.FontWeight(s.Bold), s.NoShrink(true), s.Overflow(s.Clip), s.LetterSpacing(.16),
		s.BorderColor(colors.border), s.BorderWidth(1), s.TextColor(colors.text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colors.border.Alpha(.24)}),
		ui.GradientFill(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: colors.from}, {At: .48, Color: colors.mid}, {At: 1, Color: colors.to}}}),
		s.When(e.ultra(), s.Height(21), s.Padding(0, 8), s.FontSize(10.5), s.LetterSpacing(.63), s.Radius(5.5), feedback), s.When(func() bool { return e.ultra() && motionEnabled() }, s.Pressed(s.Scale(.97))),
		s.When(compact, s.Height(19), s.Padding(0, 6.5), s.FontSize(10.5))).Children(func() {
		if e.tierLabel != "accountsTierFree" {
			ui.Box().Style(s.Position(s.Absolute), s.Width(s.Percent(140)), s.Height(s.Fill), s.Left(s.Percent(-100)), s.Top(0), s.When(motionEnabled, s.GroupHover(s.Pose(s.Transform{XPercent: 175}))),
				ui.GradientFill(ui.LinearGradient{Angle: 66, Stops: []ui.GradientStop{{Color: s.Transparent}, {At: .5, Color: s.RGBA(255, 255, 255, .45)}, {At: 1, Color: s.Transparent}}}),
				ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 700 * time.Millisecond, Ease: easeOut}}))
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}
