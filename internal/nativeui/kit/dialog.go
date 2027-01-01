package kit

import (
	"cmp"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DialogSpec 描述原生弹窗共用的标题栏、尺寸与操作区。
type DialogSpec struct {
	Title         string
	Subtitle      string
	SubtitleView  func()
	Icon          string
	IconColor     s.Color
	IconView      func()
	Width         float32
	MaxHeightFrac float32
	HeaderExtra   func()
	HideClose     bool
	CloseDisabled func() bool
	CloseLabel    string
	OnClose       func()
	FooterBetween bool
}

var (
	// 已有内边距的表单直接使用 DialogHeading 和 DialogActions。
	DialogInset   = s.Of(s.Padding(20, 24), s.Gap(16), s.When(compactDialog, s.Padding(14, 16), s.Gap(12)))
	DialogActions = s.Of(s.Width(s.Fill), s.NoShrink(true), s.Wrap(true), s.Align(s.Center), s.Justify(s.End),
		s.Gap(8), s.PaddingTop(14), s.When(compactDialog, s.PaddingTop(10)), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.55)))
	DialogCardStyle = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Radius(12),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(func() s.Color { return Colors().Surface }))
	DialogSoftCardStyle = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(8), s.Radius(12),
		s.Background(func() s.Color { return Colors().Variant.Alpha(.62) }))
	DialogButtonStyle = s.Of(s.Height(34), s.Padding(0, 14), s.Gap(6), s.Radius(9), s.FontSize(13), s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.5)), feedback)
	DialogOutlineStyle = s.Of(DialogButtonStyle, s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.8)),
		s.Background(func() s.Color { return Colors().Surface }), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)))
	DialogPrimaryStyle   = s.Of(DialogButtonStyle, s.FontWeight(s.Semibold), PrimaryFillStyle())
	dialogDangerBtnStyle = s.Of(DialogButtonStyle, s.FontWeight(s.Semibold), DangerFillStyle())
	dialogQuietStyle     = s.Of(DialogButtonStyle, s.Height(30), s.Padding(0, 9), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.TextColor(s.Palette.Text)))
)

// 主窗口只模糊工作区一次。子弹窗关闭时保留父弹窗下的模糊，最后一层卸载后恢复。
var dialogDepth = make(map[*ui.Context]*ui.Signal[int])

func BindDialogBlur(frame ui.Element) {
	c := ui.Current()
	depth := ui.NewSignal(0)
	dialogDepth[c] = depth
	ui.OnCleanup(func() { delete(dialogDepth, c) })
	blur := ui.AnimateTo(func() float32 {
		if depth.Get() > 0 {
			return 9
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond, Ease: fast})
	frame.Blur(func() float64 { return float64(blur.Get()) })
}

// DialogBannerStyle 生成按语义色着色的提示引导卡片样式。
func DialogBannerStyle(tone s.Color) s.Attr {
	return s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(10), s.Radius(10), s.BorderWidth(1),
		s.BorderColor(tone.Alpha(.30)), s.Background(tone.Alpha(.08)))
}

// DialogMaxHeight 给居中弹窗上下各留一份系统标题栏高度。
func DialogMaxHeight(fraction float32) s.Attr {
	size, bar := ui.Current().Size(), TitleBar()
	return s.MaxHeight(func() s.Length {
		h := size.Get().Height
		return s.Px(max(0, min(h*fraction, h-2*bar.Get().Height)))
	})
}

// StyleDialogPanel 统一面板外观和生命周期，尺寸仍由各模块按内容指定。
func StyleDialogPanel(panel ui.Element, title string, width, maxHeightFrac float32) ui.Element {
	c := ui.Current()
	if depth := dialogDepth[c]; depth != nil {
		ui.Watch(func() bool { return !c.Preferences().ReduceTransparency }, func(enabled, _ bool) {
			if enabled {
				depth.Set(depth.Peek() + 1)
				ui.OnCleanup(func() { depth.Set(depth.Peek() - 1) })
			}
		})
	}
	w := cmp.Or(width, float32(500))
	frac := cmp.Or(maxHeightFrac, float32(.88))
	return panel.Label(title).Style(
		s.Width(w), s.MinWidth(0), s.MaxWidth(s.Percent(92)), DialogMaxHeight(frac),
		s.Padding(0), s.Gap(0), s.Radius(20), s.Overflow(s.Clip), s.FontSize(13), s.TextColor(s.Palette.Text),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)),
		s.Background(func() s.Color {
			c := Colors()
			if ui.Current().Theme().Dark {
				return c.Card.Mix(c.High, .42)
			}
			return c.Surface
		}),
		s.Shadow(s.BoxShadow{Y: 18, Blur: 48, Spread: -10, Color: s.RGBA(5, 15, 32, .27)},
			s.BoxShadow{Y: 3, Blur: 10, Spread: -2, Color: s.RGBA(5, 15, 32, .09)}),
		DialogMotion(),
	)
}

func compactDialog() bool {
	size := ui.Current().Size().Get()
	return size.Width < 700 || size.Height < 580
}

// EditDialog 只拦截 Esc、遮罩和标题栏关闭。保存成功或显式取消直接清空 item。
// render 返回当前表单的修改判断，关闭后随弹窗释放，不持有上一次的输入。
func EditDialog[T comparable](p *Page, item *ui.Signal[T], detail string, busy func() bool, render func(T, ui.Element, func()) func() bool) {
	var empty T
	var changed func() bool
	shown := ui.NewSignal(item.Peek())
	requestClose := func() {
		current := item.Peek()
		if current == empty || busy() {
			return
		}
		closeDialog := func() {
			if item.Peek() == current && !busy() {
				item.Set(empty)
			}
		}
		if changed != nil && ui.Untrack(changed) {
			p.ConfirmDiscard(detail, closeDialog)
			return
		}
		closeDialog()
	}
	ui.Watch(item.Get, func(next, _ T) { shown.Set(next) })
	ui.Watch(shown.Get, func(next, _ T) {
		if next == empty && item.Peek() != empty {
			shown.Set(item.Peek())
			requestClose()
		}
	})
	ui.DialogFor(shown, func(value T, panel ui.Element) {
		changed = render(value, panel, requestClose)
		ui.OnCleanup(func() { changed = nil })
	})
}

// DialogScaffold 固定标题栏与操作区，只滚动中间内容。
func DialogScaffold(panel ui.Element, spec DialogSpec, body func(), footer func()) {
	StyleDialogPanel(panel, spec.Title, spec.Width, spec.MaxHeightFrac)
	DialogHeader(spec)
	padBottom := float32(16)
	if footer == nil {
		padBottom = 24
	}
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(14),
		s.Padding(0, 24, padBottom, 24), s.When(compactDialog, s.Padding(0, 16, 12))).Children(body)
	if footer != nil {
		DialogFooter(spec.FooterBetween, footer)
	}
}

func DialogFooter(between bool, content func()) {
	ui.Row().Style(DialogActions, s.Padding(14, 24, 16), s.When(compactDialog, s.Padding(10, 16, 12)), s.When(between, s.Justify(s.SpaceBetween))).Children(content)
}

// DialogHeader 用于滚动区占满面板宽度的弹窗。
func DialogHeader(spec DialogSpec) {
	DialogHeading(spec).Style(s.Padding(20, 24, 16), s.When(compactDialog, s.Padding(14, 16, 12)))
}

func DialogHeading(spec DialogSpec) ui.Element {
	iconColor := spec.IconColor
	if !iconColor.IsSet() {
		iconColor = s.Palette.Accent
	}
	return ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(12)).Children(func() {
		if spec.Icon != "" || spec.IconView != nil {
			ui.Box().Style(s.Size(36), s.NoShrink(true), s.Radius(11), s.Align(s.Center), s.Justify(s.Center),
				s.Background(iconColor.Alpha(.10)), s.TextColor(iconColor)).Children(func() {
				if spec.IconView != nil {
					spec.IconView()
				} else {
					Icon(spec.Icon, 19)
				}
			})
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			if spec.Title != "" {
				ui.Text(spec.Title).Style(s.FontSize(17), s.FontWeight(s.Semibold), s.MaxLines(2), s.LineHeight(1.28)).TooltipTruncated()
			}
			if spec.SubtitleView != nil {
				spec.SubtitleView()
			} else if spec.Subtitle != "" {
				ui.Text(spec.Subtitle).Style(s.FontSize(13), s.LineHeight(1.4), s.TextColor(s.Palette.TextMuted), s.MaxLines(3), s.When(compactDialog, s.MaxLines(2))).TooltipTruncated()
			}
		})
		if spec.HeaderExtra != nil {
			spec.HeaderExtra()
		}
		if !spec.HideClose && spec.OnClose != nil {
			closeButton := IconButton("x", cmp.Or(spec.CloseLabel, "Close"), spec.OnClose).Style(
				s.NoShrink(true), s.TextColor(s.Palette.TextMuted),
				s.Hover(s.Background(s.Palette.Text.Alpha(.07)), s.TextColor(s.Palette.Text)))
			if spec.CloseDisabled != nil {
				closeButton.Disabled(spec.CloseDisabled)
			}
		}
	})
}

// DialogQuietButton 用于列表行、标题栏等处的辅助操作。
func DialogQuietButton(label, icon string, onClick func()) ui.Element {
	return dialogButton(label, icon, dialogQuietStyle, onClick)
}

// DialogOutlineButton 渲染弹窗描边次要按钮。
func DialogOutlineButton(label, icon string, onClick func()) ui.Element {
	return dialogButton(label, icon, DialogOutlineStyle, onClick)
}

// DialogPrimaryButton 渲染弹窗主色操作按钮。
func DialogPrimaryButton(label, icon string, onClick func()) ui.Element {
	return dialogButton(label, icon, DialogPrimaryStyle, onClick)
}

// DialogDangerButton 渲染弹窗危险操作按钮。
func DialogDangerButton(label, icon string, onClick func()) ui.Element {
	return dialogButton(label, icon, dialogDangerBtnStyle, onClick)
}

func dialogButton(label, icon string, st s.Attr, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(st, s.MaxWidth(s.Fill)).OnClick(onClick).Children(func() {
		if icon != "" {
			Icon(icon, 14)
		}
		ui.Text(label).Style(s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
	})
}

// DialogLabelButton 渲染支持动态文案的弹窗按钮。
func DialogLabelButton(label func() string, icon string, primary bool, onClick func()) ui.Element {
	st := DialogOutlineStyle
	if primary {
		st = DialogPrimaryStyle
	}
	return ui.ButtonBase().Label(label).Style(st, s.MaxWidth(s.Fill)).OnClick(onClick).Children(func() {
		if icon != "" {
			Icon(icon, 14)
		}
		ui.Text(label).Style(s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
	})
}
