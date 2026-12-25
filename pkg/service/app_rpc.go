package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/desktop"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/netops"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sysmetrics"
)

func (s *StudioService) desktop() *desktop.Service {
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

// SetWindowBackgroundColor 让窗口及 WebView 的底色跟随前端主题，避免缩放时露出默认底色。
func (s *StudioService) SetWindowBackgroundColor(color string) error {
	return s.desktop().SetWindowBackgroundColor(color)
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

// OpenTrayPanel 收起右键菜单并打开托盘主悬浮面板。
func (s *StudioService) OpenTrayPanel() {
	s.desktop().OpenTrayPanel()
}

// SyncTrayFlyoutSize 根据托盘页面实测内容与视口尺寸校准原生浮窗 DIP 大小，
// 兼容 Windows 系统文本缩放（TextScaleFactor）与同源 WebView 缩放。
func (s *StudioService) SyncTrayFlyoutSize(kind string, contentWidth, contentHeight, viewportWidth float64) {
	s.desktop().SyncTrayFlyoutSize(kind, contentWidth, contentHeight, viewportWidth)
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

// TriggerGC 手动触发垃圾回收与 OS 内存释放，返回详细前后释放数据
func (s *StudioService) TriggerGC() model.MemoryTrimStats {
	return sysmetrics.TriggerGC()
}

// GetRuntimePerformanceSnapshot 返回前端性能页所需的真实 CPU/RSS/Go 运行时指标。
func (s *StudioService) GetRuntimePerformanceSnapshot() model.RuntimePerformanceSnapshot {
	return sysmetrics.CurrentRuntimePerformanceSnapshot()
}

// RevealInFileManager 在操作系统文件管理器中高亮定位文件或目录
func (s *StudioService) RevealInFileManager(targetPath string) error {
	return s.desktop().RevealInFileManager(targetPath)
}

// GetStudioAnnouncements 获取当前面向本版本与平台生效的系统公告（离线或无公告时返回空列表）。
func (s *StudioService) GetStudioAnnouncements() []model.StudioAnnouncement {
	return s.themeManager().GetStudioAnnouncements()
}

// GetStudioAnnouncementFeed 获取多形态系统公告列表与官方 Gemini 重置摘要。
func (s *StudioService) GetStudioAnnouncementFeed(force bool) model.StudioAnnouncementFeed {
	return s.themeManager().GetStudioAnnouncementFeed(force)
}
