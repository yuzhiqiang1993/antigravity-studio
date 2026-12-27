package kit

import "github.com/egoist/mygo/ui"

// 仅主窗口使用隐藏标题栏。托盘、独立窗口和其他平台沿用 MyGo 的实际尺寸。
var windowsCaptions = make(map[*ui.Context]ui.Reader[ui.TitleBar])

// BindWindowsCaption 挂在主窗口作用域，系统全屏与工作台的放大预览相互独立。
func BindWindowsCaption(fullScreen ui.Reader[bool]) {
	c := ui.Current()
	bar := c.TitleBar()
	windowsCaptions[c] = ui.NewMemo(func() ui.TitleBar {
		if fullScreen.Get() {
			return ui.TitleBar{}
		}
		b := bar.Get()
		// MyGo 的 Windows 主窗有三个 46 DIP 宽的按钮。返回值已按内容缩放，
		// 只在缺失时换算默认尺寸，系统 DPI 由窗口后端处理。
		if b.Right <= 0 {
			b.Right = 3 * 46 / c.Zoom()
		}
		if b.Height <= 0 {
			b.Height = max(b.Bottom, 32/c.Zoom())
		}
		b.Bottom = max(b.Bottom, b.Height)
		return b
	})
	ui.OnCleanup(func() { delete(windowsCaptions, c) })
}

func TitleBar() ui.Reader[ui.TitleBar] {
	c := ui.Current()
	if bar := windowsCaptions[c]; bar != nil {
		return bar
	}
	return c.TitleBar()
}
