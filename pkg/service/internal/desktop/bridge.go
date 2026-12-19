package desktop

import "context"

// Bridge 封装桌面宿主（主窗口显隐、托盘浮窗、轻量模式切换、退出前置保护与系统通知）回调，
// 通过 桌面组合根 显式实例注入，彻底替代包级全局 Hook 变量。
type Bridge struct {
	ShowWindow              func()
	HideWindow              func()
	IsWindowVisible         func() bool
	HasVisibleSurface       func() bool
	OpenTrayPanel           func()
	SyncTrayFlyoutSize      func(kind string, contentWidth, contentHeight, viewportWidth float64)
	IsTrayAvailable         func() bool
	SetLightweightMode      func(enabled bool)
	SetThemeMode            func(mode string)
	SyncSessionBroadcaster  func()
	BeforeQuit              func()
	DesktopNotifier         func(ctx context.Context, title, message string)
	LocalControlStatus      func() (running bool, port int)
	SetLocalControlEnabled  func(enabled bool) error
	RotateLocalControlToken func() error
}
