package kit

import (
	"cmp"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DialogSpec 描述与 StudioDialogScaffold 对齐的浮岛弹窗契约。
type DialogSpec struct {
	Title         string
	Subtitle      string
	Icon          string
	IconColor     s.Color
	Width         float32
	MaxHeightFrac float32
	HeaderExtra   func()
	HideClose     bool
	CloseLabel    string
	OnClose       func()
	FooterBetween bool
}

var (
	dialogEase      = ui.CubicBezier(0, 0, .2, 1)
	dialogFeedback  = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: dialogEase}})
	DialogCardStyle = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Radius(12), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(func() s.Color { return Colors().Surface }))
	DialogSoftCardStyle = s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(10), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(func() s.Color { return Colors().Variant.Alpha(.48) }))
	dialogOutlineBtnStyle = s.Of(s.Height(32), s.Padding(0, 12), s.Gap(6), s.Radius(8), s.FontSize(12), s.FontWeight(s.Medium),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.8)), s.Background(s.Transparent), s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)),
		s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.5)), dialogFeedback)
	dialogPrimaryBtnStyle = s.Of(s.Height(32), s.Padding(0, 14), s.Gap(6), s.Radius(8), s.FontSize(12), s.FontWeight(s.Semibold),
		s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.5)), dialogFeedback)
	dialogDangerBtnStyle = s.Of(s.Height(32), s.Padding(0, 14), s.Gap(6), s.Radius(8), s.FontSize(12), s.FontWeight(s.Semibold),
		s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")), s.Cursor(s.CursorPointer),
		s.Hover(s.Opacity(.92)), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.5)), dialogFeedback)
)

func dialogMotion() bool { return !ui.Current().Preferences().ReduceMotion }

// DialogBannerStyle 生成按语义色着色的提示引导卡片样式。
func DialogBannerStyle(tone s.Color) s.Attr {
	return s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(10), s.Radius(10), s.BorderWidth(1),
		s.BorderColor(tone.Alpha(.30)), s.Background(tone.Alpha(.08)))
}

// StyleDialogPanel 为弹窗面板应用 StudioDialogScaffold 的 24px 浮岛圆角、边框、阴影和进场动效。
func StyleDialogPanel(panel ui.Element, title string, width, maxHeightFrac float32) ui.Element {
	w := cmp.Or(width, float32(500))
	frac := cmp.Or(maxHeightFrac, float32(.88))
	size, bar := ui.Current().Size(), ui.Current().TitleBar()
	return panel.Label(title).Style(
		s.Width(w), s.MaxWidth(s.Percent(92)),
		s.MaxHeight(func() s.Length {
			h := size.Get().Height
			return s.Px(max(220, min(h*frac, h-2*bar.Get().Height)))
		}),
		s.Padding(0), s.Gap(0), s.Radius(24), s.Overflow(s.Clip), s.FontSize(13),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(func() s.Color { return Colors().High }),
		s.Shadow(s.BoxShadow{Y: 25, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, .28)}),
		s.When(dialogMotion, s.Enter(s.Scale(.96), s.Opacity(0)),
			ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: dialogEase}})),
	)
}

// DialogScaffold 渲染标准三段式弹窗：固定 Header + 无滚动条滚动 Body + 可选固定 Footer。
func DialogScaffold(panel ui.Element, spec DialogSpec, body func(), footer func()) {
	StyleDialogPanel(panel, spec.Title, spec.Width, spec.MaxHeightFrac)
	DialogHeader(spec)
	padBottom := float32(8)
	if footer == nil {
		padBottom = 24
	}
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(14),
		s.Padding(0, 24, padBottom, 24)).Children(body)
	if footer != nil {
		align := s.End
		if spec.FooterBetween {
			align = s.SpaceBetween
		}
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(align),
			s.Gap(8), s.Padding(14, 24, 22, 24)).Children(footer)
	}
}

// DialogHeader 渲染标准弹窗顶栏（36×36 图标盒 + 标题/副标题 + 附加项 + 关闭按钮）。
func DialogHeader(spec DialogSpec) {
	iconColor := spec.IconColor
	if !iconColor.IsSet() {
		iconColor = s.Palette.Accent
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(12), s.Padding(22, 24, 14, 24)).Children(func() {
		if spec.Icon != "" {
			ui.Box().Style(s.Size(36), s.NoShrink(true), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
				s.BorderWidth(1), s.BorderColor(iconColor.Alpha(.22)), s.Background(iconColor.Alpha(.10)),
				s.TextColor(iconColor)).Children(func() { Icon(spec.Icon, 18) })
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			if spec.Title != "" {
				ui.Text(spec.Title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true)).TooltipTruncated()
			}
			if spec.Subtitle != "" {
				ui.Text(spec.Subtitle).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(3)).Tooltip(spec.Subtitle)
			}
		})
		if spec.HeaderExtra != nil {
			spec.HeaderExtra()
		}
		if !spec.HideClose && spec.OnClose != nil {
			IconButton("x", cmp.Or(spec.CloseLabel, "Close"), spec.OnClose).Style(
				s.Size(32), s.Radius(6), s.TextColor(s.Palette.TextMuted),
				s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), dialogFeedback)
		}
	})
}

// DialogOutlineButton 渲染弹窗描边次要按钮。
func DialogOutlineButton(label, icon string, onClick func()) ui.Element {
	return dialogButton(label, icon, dialogOutlineBtnStyle, onClick)
}

// DialogPrimaryButton 渲染弹窗主色操作按钮。
func DialogPrimaryButton(label, icon string, onClick func()) ui.Element {
	return dialogButton(label, icon, dialogPrimaryBtnStyle, onClick)
}

// DialogDangerButton 渲染弹窗危险操作按钮。
func DialogDangerButton(label, icon string, onClick func()) ui.Element {
	return dialogButton(label, icon, dialogDangerBtnStyle, onClick)
}

func dialogButton(label, icon string, st s.Attr, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(st).OnClick(onClick).Children(func() {
		if icon != "" {
			Icon(icon, 14)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}

// DialogLabelButton 渲染支持动态文案的弹窗按钮。
func DialogLabelButton(label func() string, icon string, primary bool, onClick func()) ui.Element {
	st := dialogOutlineBtnStyle
	if primary {
		st = dialogPrimaryBtnStyle
	}
	return ui.ButtonBase().Label(label).Style(st).OnClick(onClick).Children(func() {
		if icon != "" {
			Icon(icon, 14)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}
