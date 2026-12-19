package service

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/desktop"

// DesktopHostBridge 保持桌面组合根使用的回调契约。
type DesktopHostBridge = desktop.Bridge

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
