package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/locale"
)

type toastTone struct {
	icon   string
	kind   string
	tinted bool
}

func resolveToastTone(kind string) toastTone {
	switch kind {
	case "error":
		return toastTone{icon: "circle-alert", kind: "error", tinted: true}
	case "warning":
		return toastTone{icon: "triangle-alert", kind: "warning", tinted: true}
	case "success":
		return toastTone{icon: "circle-check", kind: "success", tinted: true}
	default:
		return toastTone{icon: "info"}
	}
}

func toastAccentColor(th *ui.Theme, kind string) s.Color {
	switch kind {
	case "error":
		return th.Danger
	case "warning":
		return th.Warning
	case "success":
		return th.Success
	default:
		if th.Dark {
			return th.Accent
		}
		return TitleColor()
	}
}

// toastColors 返回当前主题下高可读的浮层卡片表面、描边与语义前景色。
func toastColors(th *ui.Theme, tone toastTone) (bg, border, ink, badgeBg s.Color) {
	c := Colors()
	accent := toastAccentColor(th, tone.kind)
	if th.Dark {
		base := c.Card.Mix(c.High, .65)
		if tone.tinted {
			return base.Mix(accent, .12), accent.Alpha(.38), accent, accent.Alpha(.20)
		}
		return base, s.RGBA(255, 255, 255, .14), accent, accent.Alpha(.16)
	}
	base := c.Surface
	if tone.tinted {
		return base.Mix(accent, .045), accent.Alpha(.28), accent, accent.Alpha(.11)
	}
	return base, s.RGBA(15, 23, 42, .12), accent, accent.Alpha(.11)
}

var (
	toastShadow = s.Shadow(
		s.BoxShadow{Y: 10, Blur: 28, Spread: -6, Color: s.LightDark(s.RGBA(15, 23, 42, .16), s.RGBA(0, 0, 0, .55))},
		s.BoxShadow{Y: 2, Blur: 6, Spread: -2, Color: s.LightDark(s.RGBA(15, 23, 42, .07), s.RGBA(0, 0, 0, .30))},
	)
	toastActionStyle = s.Of(s.Height(30), s.MaxWidth(s.Percent(42)), s.Padding(0, 10), s.Radius(7), s.FontSize(12), s.FontWeight(s.Semibold),
		s.NoShrink(true), s.Cursor(s.CursorPointer), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75)),
		s.Background(s.Palette.Text.Alpha(.04)), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.Text.Alpha(.09)), s.BorderColor(s.Palette.BorderStrong)),
		s.Pressed(s.Scale(.97)), feedback)
	toastCloseStyle = s.Of(s.Size(28), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.Text.Alpha(.08)), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Scale(.94)), feedback)
)

// MountToasts 接管窗口全局 Toast 渲染，替代 MyGo 默认的实心反色/红底黑字样式。
func MountToasts(lang func() string) {
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(s.AlignSelf(s.Center), s.Margin(s.AutoMargin, 0, 20, 0), s.MaxWidth(s.Percent(92)), s.Gap(8), s.Align(s.Center))
	}, func(t ui.ToastParts) {
		renderToastCard(t, lang)
	})
}

func renderToastCard(t ui.ToastParts, lang func() string) {
	tone := resolveToastTone(t.Type)
	if t.Type == "error" {
		t.Root.Role(ui.RoleAlert)
	}
	t.Root.Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
		s.Padding(10, 10, 10, 12), s.MaxWidth(func() s.Length { return s.Px(min(440, ui.Current().Size().Get().Width*.92)) }), s.Radius(14),
		s.BorderWidth(1), toastShadow, ToastMotion(),
		s.Dynamic(func() s.Attr {
			bg, border, _, _ := toastColors(ui.Current().Theme(), tone)
			return s.Of(s.Background(bg), s.BorderColor(border))
		}),
	)
	ui.Box().Style(
		s.Size(26), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Dynamic(func() s.Attr {
			_, _, ink, badgeBg := toastColors(ui.Current().Theme(), tone)
			return s.Of(s.Background(badgeBg), s.TextColor(ink))
		}),
	).Children(func() { Icon(tone.icon, 14) })
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
		titleColor := s.TextColor(s.Palette.Text)
		if tone.tinted {
			titleColor = s.Dynamic(func() s.Attr {
				_, _, ink, _ := toastColors(ui.Current().Theme(), tone)
				return s.TextColor(ink)
			})
		}
		ui.Text(t.Title).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.LineHeight(1.35), s.MaxLines(2), titleColor).TooltipTruncated()
		if t.Description != "" {
			ui.Text(t.Description).Style(s.FontSize(12), s.LineHeight(1.45), s.TextColor(s.Palette.TextMuted), s.MaxLines(4)).TooltipTruncated()
		}
	})
	if t.Action != "" {
		t.ActionButton().Style(toastActionStyle).Children(func() {
			ui.Text(t.Action).Style(s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
		})
	}
	closeLabel := func() string {
		if lang == nil {
			return "Close"
		}
		return locale.Text(lang(), "commonClose")
	}
	t.CloseButton().Label(closeLabel).Style(toastCloseStyle).Children(func() { Icon("x", 13) })
}
