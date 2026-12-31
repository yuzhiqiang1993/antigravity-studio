package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/desktop"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/netops"
)

func (s *StudioService) desktop() *desktop.Service {
	if s != nil && s.desktopSvc != nil {
		return s.desktopSvc
	}
	return s.buildDesktopService()
}

func (s *StudioService) buildDesktopService() *desktop.Service {
	return &desktop.Service{
		Window:           s.window,
		Host:             s.desktopHostBridge,
		Paths:            s.paths,
		Proxy:            s.proxyServer,
		Export:           s.syncCoord.ExportToPath,
		ExportTheme:      s.themeManager().ExportPackArchive,
		PreviewWallpaper: s.themeManager().PreviewLocalWallpaper,
		OpenURL:          s.openExternalURLViaBrowser,
	}
}

func (s *StudioService) isMainWindowVisible() bool {
	return s.desktop().Visible()
}

func (s *StudioService) localProxyBaseURL() string {
	return netops.LocalProxyBaseURL(s.proxyServer)
}

func (s *StudioService) gatewayPort() int {
	return netops.GatewayPort(s.proxyServer, s.configStore)
}

// GetAppInfo 返回应用运行时元数据信息
func (s *StudioService) GetAppInfo() model.AppInfo {
	return s.desktop().GetAppInfo()
}

// OpenExternalURL 用系统默认浏览器打开外部链接。
//
// 仅放行 http/https，避免被当作任意命令执行入口。
func (s *StudioService) OpenExternalURL(target string) error {
	return s.desktop().OpenExternalURL(target)
}

// ShowWindow 呼出并聚焦主窗口
func (s *StudioService) ShowWindow() {
	s.desktop().ShowWindow()
}

// HideWindow 最小化/隐藏主窗口至系统托盘，并执行内存修剪
func (s *StudioService) HideWindow() {
	s.desktop().HideWindow()
}

// QuitApp 退出应用（通过 MyGo App 退出循环）
func (s *StudioService) QuitApp() {
	s.desktop().QuitApp()
}

// GetGlobalShortcutsStatus 返回主窗口与托盘面板全局快捷键的运行时状态。
func (s *StudioService) GetGlobalShortcutsStatus() model.GlobalShortcutsStatus {
	return s.desktop().GetGlobalShortcutsStatus()
}

// RetryGlobalShortcuts 重新尝试向系统注册已配置的全局快捷键。
func (s *StudioService) RetryGlobalShortcuts() model.GlobalShortcutsStatus {
	return s.desktop().RetryGlobalShortcuts()
}

// SetGlobalShortcutsPaused 在快捷键录制期间暂停或恢复系统全局热键。
func (s *StudioService) SetGlobalShortcutsPaused(paused bool) {
	s.desktop().SetGlobalShortcutsPaused(paused)
}

// TriggerGC 手动触发垃圾回收与 OS 内存释放，返回详细前后释放数据
func (s *StudioService) TriggerGC() model.MemoryTrimStats {
	return desktop.TriggerGC()
}

// GetRuntimePerformanceSnapshot 返回前端性能页所需的真实 CPU/RSS/Go 运行时指标。
func (s *StudioService) GetRuntimePerformanceSnapshot() model.RuntimePerformanceSnapshot {
	return desktop.CurrentRuntimePerformanceSnapshot()
}

// RevealInFileManager 在操作系统文件管理器中高亮定位文件或目录
func (s *StudioService) RevealInFileManager(targetPath string) error {
	return s.desktop().RevealInFileManager(targetPath)
}

// PickCustomPricingFile 弹出系统文件选择器选取自定义费率 JSON 文件。
func (s *StudioService) PickCustomPricingFile(title string) (string, error) {
	return s.desktop().PickCustomPricingFile(title)
}

// GetStudioAnnouncements 获取当前面向本版本与平台生效的系统公告（离线或无公告时返回空列表）。
func (s *StudioService) GetStudioAnnouncements() []model.StudioAnnouncement {
	return s.themeManager().GetStudioAnnouncements()
}

// GetStudioAnnouncementFeed 获取多形态系统公告列表与官方 Gemini 重置摘要。
func (s *StudioService) GetStudioAnnouncementFeed(force bool) model.StudioAnnouncementFeed {
	return s.themeManager().GetStudioAnnouncementFeed(force)
}
