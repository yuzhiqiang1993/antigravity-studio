package accounts

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	good         = s.Palette.Success
	warn         = s.Palette.Warning
	bad          = s.Palette.Danger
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
	case disabledKey:
		return warn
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

func (v *page) tierBadge(e *entry, compact bool) {
	key := kit.ResolveAccountTierKey(e.AccountInfo, e.quota)
	badge := kit.DrawTierBadge(v.Page, key, compact)
	if e.ultra() {
		badge.Role(ui.RoleButton).Focusable().Label(kit.TierDisplayText(v.Page, key)).Tooltip(v.T("accountsTierUltraClickToSwitchHint")).Menu(func(m *ui.Menu) { v.ultraMenu(m, e) }).
			Style(feedback, s.When(kit.MotionEnabled, s.Pressed(s.Scale(.97))))
	}
}
