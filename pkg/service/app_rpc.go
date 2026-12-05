package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/sysmetrics"
)

// SetMainWindow 设置关联的主窗口引用（包级函数，避免暴露为 MyGo 前端 RPC）。
func SetMainWindow(s *StudioService, win *mygo.Window) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mainWindow = win
}

// SetWindowBackgroundColor 让窗口及 WebView 的底色跟随前端主题，避免缩放时露出默认底色。
func (s *StudioService) SetWindowBackgroundColor(color string) error {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if win == nil {
		return errors.New("main window is not initialized")
	}
	return win.SetBackgroundColor(color)
}

// =========================================================================
// 1. 系统与生命周期管理 (System & App Lifecycle)
// =========================================================================

// GetAppInfo 返回应用运行时元数据信息
func (s *StudioService) GetAppInfo() model.AppInfo {
	actualPort := 0
	isRunning := false
	if s.proxyServer != nil {
		actualPort = s.proxyServer.GetActualPort()
		isRunning = s.proxyServer.IsRunning()
	}

	return model.AppInfo{
		Name:           "Antigravity Studio",
		Version:        model.AppVersion,
		BuildTime:      model.BuildTime,
		GoVersion:      runtime.Version(),
		Platform:       runtime.GOOS,
		Architecture:   runtime.GOARCH,
		DataDir:        s.paths.RootDir(),
		RuntimeDir:     s.paths.SharedRuntimeDir(),
		AppID:          "com.yuzhiqiang.antigravity.studio",
		ProxyPort:      actualPort,
		IsProxyRunning: isRunning,
		RepoURL:        model.UpdateRepositoryURL,
		ReleasesURL:    model.UpdateReleasesPageURL,
		IssuesURL:      model.UpdateIssuesURL,
	}
}

// OpenExternalURL 用系统默认浏览器打开外部链接。
//
// 仅放行 http/https，避免被当作任意命令执行入口。
func (s *StudioService) OpenExternalURL(target string) error {
	trimmed := strings.TrimSpace(target)
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return fmt.Errorf("仅允许打开 http/https 链接: %s", trimmed)
	}
	return auth.OpenBrowserURL(context.Background(), trimmed)
}

// OpenTrayPanel 收起右键菜单并打开托盘主悬浮面板。
func (s *StudioService) OpenTrayPanel() {
	if fn := s.desktopHostBridge().OpenTrayPanel; fn != nil {
		fn()
	}
}

// SyncTrayFlyoutSize 根据托盘页面实测内容与视口尺寸校准原生浮窗 DIP 大小，
// 兼容 Windows 系统文本缩放（TextScaleFactor）与同源 WebView 缩放。
func (s *StudioService) SyncTrayFlyoutSize(kind string, contentWidth, contentHeight, viewportWidth float64) {
	if fn := s.desktopHostBridge().SyncTrayFlyoutSize; fn != nil {
		fn(kind, contentWidth, contentHeight, viewportWidth)
	}
}

func (s *StudioService) isMainWindowVisible() bool {
	if fn := s.desktopHostBridge().IsWindowVisible; fn != nil {
		return fn()
	}
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	return win != nil && !win.IsDestroyed() && win.IsVisible()
}

// ShowWindow 呼出并聚焦主窗口
func (s *StudioService) ShowWindow() {
	if fn := s.desktopHostBridge().ShowWindow; fn != nil {
		fn()
		return
	}
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if win != nil {
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
	}
	// 恢复前台 GC 口径（隐藏时被压到后台档位）
	ApplyGCProfile(false)
}

// HideWindow 最小化/隐藏主窗口至系统托盘，并执行内存修剪
func (s *StudioService) HideWindow() {
	if fn := s.desktopHostBridge().HideWindow; fn != nil {
		fn()
		return
	}
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if win != nil {
		win.Hide()
		ApplyGCProfile(true)
		go debug.FreeOSMemory()
	}
}

// QuitApp 退出应用（通过 MyGo App 退出循环）
func (s *StudioService) QuitApp() {
	if hook := s.desktopHostBridge().BeforeQuit; hook != nil {
		hook()
	}
	mygo.App.Quit()
}

// TriggerGC 手动触发垃圾回收与 OS 内存释放，返回详细前后释放数据
func (s *StudioService) TriggerGC() model.MemoryTrimStats {
	var mBefore, mAfter runtime.MemStats
	runtime.ReadMemStats(&mBefore)

	debug.FreeOSMemory()

	runtime.ReadMemStats(&mAfter)

	freed := uint64(0)
	if mBefore.Alloc > mAfter.Alloc {
		freed = mBefore.Alloc - mAfter.Alloc
	}

	return model.MemoryTrimStats{
		BeforeAllocBytes:  mBefore.Alloc,
		AfterAllocBytes:   mAfter.Alloc,
		FreedAllocBytes:   freed,
		SysBytes:          mAfter.Sys,
		HeapAllocBytes:    mAfter.HeapAlloc,
		HeapSysBytes:      mAfter.HeapSys,
		HeapReleasedBytes: mAfter.HeapReleased,
		NumGC:             mAfter.NumGC,
	}
}

// localProxyBaseURL 返回本地代理的基址（未启动时返回空串）。
func (s *StudioService) localProxyBaseURL() string {
	if s.proxyServer == nil {
		return ""
	}
	port := s.proxyServer.GetActualPort()
	if port <= 0 {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

// gatewayPort 返回当前网关端口的唯一权威口径。
//
// 优先级：真实监听端口 > 配置端口（go_proxy_port）> 内置默认端口（8321）。
func (s *StudioService) gatewayPort() int {
	if s.proxyServer != nil {
		if port := s.proxyServer.GetActualPort(); port > 0 {
			return port
		}
	}
	if s.configStore != nil {
		if port := s.configStore.Get().EffectiveGoProxyPort(); port > 0 {
			return port
		}
	}
	return model.DefaultGoProxyPort
}

// GetRuntimePerformanceSnapshot 返回前端性能页所需的真实 CPU/RSS/Go 运行时指标。
func (s *StudioService) GetRuntimePerformanceSnapshot() model.RuntimePerformanceSnapshot {
	return sysmetrics.CurrentRuntimePerformanceSnapshot()
}

// RevealInFileManager 在操作系统文件管理器中高亮定位文件或目录
func (s *StudioService) RevealInFileManager(targetPath string) error {
	if targetPath == "" {
		targetPath = s.paths.SharedRuntimeDir()
	}
	if runtime.GOOS == "darwin" {
		if _, err := os.Stat(targetPath); err == nil {
			return exec.Command("open", "-R", targetPath).Start()
		}
		return exec.Command("open", targetPath).Start()
	} else if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", fmt.Sprintf("/select,%s", targetPath)).Start()
	} else {
		info, err := os.Stat(targetPath)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			targetPath = filepath.Dir(targetPath)
		}
		cmd := exec.Command("xdg-open", targetPath)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
}
