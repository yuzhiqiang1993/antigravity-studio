package kit

import (
	"embed"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed icons/*.svg icons/LICENSE.txt Inter-LICENSE.txt
var artwork embed.FS

//go:embed Inter-Medium.ttf
var inter []byte

var loadFont = sync.OnceValue(func() string {
	if ui.RegisterFont(inter, "Inter") != nil {
		return ""
	}
	return "Inter"
})

// 图标随界面色板着色。图形解析结果在同一 UI 线程的各窗口之间复用。
var glyphs = make(map[string]*ui.SVG)

func Glyph(name string) *ui.SVG {
	if glyphs[name] == nil {
		image, err := artwork.ReadFile("icons/" + name + ".svg")
		if err != nil {
			return nil
		}
		glyphs[name] = ui.MustParseSVG(image)
	}
	return glyphs[name]
}

func Icon(name string, size int) ui.Element {
	return ui.Icon(Glyph(name)).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}

var fast = ui.CubicBezier(.2, 0, 0, 1)
var feedback = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: fast}, Colors: true, Pose: true})

// MyGo 颜色过渡只读节点自身 TextColor，未显式设基色时会从透明起步闪烁。
func IconButton(name, label string, click func()) ui.Element {
	return IconButtonSized(name, label, 16, click)
}

// IconButtonSized 创建指定图标尺寸的紧凑图标按钮，避免小按钮仍使用 16px 图标导致拥挤。
func IconButtonSized(name, label string, iconSize int, click func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).OnClick(click).Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.TextColor(s.Palette.Text), feedback,
		s.Hover(s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(s.Palette.Accent)), s.Pressed(s.Scale(.95))).Children(func() { Icon(name, iconSize) })
}

func (p *Page) Header(titleKey string, left, right func()) {
	bar := TitleBar()
	pad, height, gap := float32(20), float32(36), 12
	switch titleKey {
	case "navOverview":
		pad = 28
	case "modelsTitle", "navModels":
		pad = 24
	case "sessionsTitle", "activityPageTitle", "navActivity", "navSessions":
		pad = 16
	case "navUsage":
		pad = 14
	case "backupPageTitle", "announcementDialogTitle", "navBackup":
		pad = 0
		height = 60
	case "settingsTitle", "navSettings", "hostEnhancePageTitle":
		gap = 20
	}
	ui.Row().DragWindow().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(gap), s.Wrap(true), s.NoShrink(true), s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Of(s.Padding(pad, b.Right, 0, 0), s.MinHeight(max(height+pad, b.Height)))
	})).Children(func() {
		font := 24
		if titleKey == "backupPageTitle" || titleKey == "announcementDialogTitle" {
			font = 20
		}
		ui.Text(p.T(titleKey)).Style(s.NoShrink(true), s.FontSize(font), s.FontWeight(s.Bold), s.LetterSpacing(-.6), s.TextColor(TitleColor), s.SingleLine(true))
		if left != nil {
			left()
		}
		if right != nil {
			Spacer()
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true), s.MaxWidth(s.Fill), s.MinWidth(0)).Children(right)
		}
	})
}

func (p *Page) PrivacyButton() { p.privacy(false) }
func (p *Page) PrivacyIcon()   { p.privacy(true) }

func (p *Page) privacy(compact bool) {
	name, label, tip := "eye", "privacyModeOff", "privacyModeTooltipOff"
	if p.Private {
		name, label, tip = "eye-off", "privacyModeOn", "privacyModeTooltipOn"
	}
	button := ui.ButtonBase().Label(p.T(label)).Tooltip(p.T(tip)).Style(s.Align(s.Center), s.Justify(s.Center), s.Height(30), s.Gap(6), s.Padding(0, 10), s.FontSize(12), s.Radius(8), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), feedback,
		s.When(p.Private, s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.10))), s.Pressed(s.Scale(.95))).OnClick(func() {
		if p.Navigate != nil {
			p.Navigate("privacy")
		}
	})
	if compact {
		button.Style(s.Width(32), s.Padding(0), s.Hover(s.Background(s.Palette.Accent.Alpha(.1))))
	} else {
		button.Style(s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Hover(s.Background(s.Palette.SurfaceHover)))
	}
	button.Children(func() {
		size := 14
		if compact {
			size = 16
		}
		eye := Icon(name, size)
		if p.PrivacyScale != nil {
			eye.Style(ui.LivePose(ui.AnimatedPose{Scale: p.PrivacyScale}))
		}
		if !compact {
			ui.Text(p.T(label)).Style(s.SingleLine(true))
		}
	})
}
