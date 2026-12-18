package service

import "context"

// DesktopHostBridge 封装桌面宿主（主窗口显隐、托盘浮窗、轻量模式切换、退出前置保护与系统通知）回调，
// 通过 StudioServiceDependencies 显式实例注入，彻底替代包级全局 Hook 变量。
type DesktopHostBridge struct {
	ShowWindow             func()
	HideWindow             func()
	IsWindowVisible        func() bool
	HasVisibleSurface      func() bool
	OpenTrayPanel          func()
	SyncTrayFlyoutSize     func(kind string, contentWidth, contentHeight, viewportWidth float64)
	IsTrayAvailable        func() bool
	SetLightweightMode     func(enabled bool)
	SetThemeMode           func(mode string)
	SyncSessionBroadcaster  func()
	BeforeQuit              func()
	DesktopNotifier         func(ctx context.Context, title, message string)
	LocalControlStatus      func() (running bool, port int)
	SetLocalControlEnabled  func(enabled bool) error
	RotateLocalControlToken func() error
}

// NotifySurfaceVisibilityChanged 在主窗口或托盘浮窗可见性变化时唤醒后台额度轮询器重新计算闲置间隔。
func NotifySurfaceVisibilityChanged(s *StudioService) {
	if s != nil && s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
}

// SetDesktopHostBridge 允许桌面组合根或测试在构造后按实例绑定宿主桥接，避免包级全局状态污染。
func SetDesktopHostBridge(s *StudioService, bridge DesktopHostBridge) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.desktopHost = bridge
	s.mu.Unlock()
}

func (s *StudioService) desktopHostBridge() DesktopHostBridge {
	if s == nil {
		return DesktopHostBridge{}
	}
	s.mu.RLock()
	bridge := s.desktopHost
	s.mu.RUnlock()
	return bridge
}
