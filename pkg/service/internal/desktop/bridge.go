package desktop

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Bridge 封装桌面宿主（主窗口显隐、托盘浮窗、轻量模式切换、全局快捷键、退出前置保护与系统通知）回调，
// 通过 桌面组合根 显式实例注入，彻底替代包级全局 Hook 变量。
type Bridge struct {
	ShowWindow               func()
	HideWindow               func()
	IsWindowVisible          func() bool
	HasVisibleSurface        func() bool
	IsTrayAvailable          func() bool
	SetLightweightMode       func(enabled bool)
	SetThemeMode             func(mode string)
	SyncSessionBroadcaster   func()
	SyncGlobalShortcuts      func(windowAcc, trayAcc, lang string) model.GlobalShortcutsStatus
	RetryGlobalShortcuts     func() model.GlobalShortcutsStatus
	SetGlobalShortcutsPaused func(paused bool)
	GetGlobalShortcutsStatus func() model.GlobalShortcutsStatus
	BeforeQuit               func()
	DesktopNotifier          func(ctx context.Context, title, message string)
	LocalControlStatus       func() (running bool, port int)
	SetLocalControlEnabled   func(enabled bool) error
	RotateLocalControlToken  func() error
}
