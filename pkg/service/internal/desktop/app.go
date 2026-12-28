package desktop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sysmetrics"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type Service struct {
	Window           func() *mygo.Window
	Host             func() Bridge
	Paths            *store.AppDataPaths
	Proxy            *proxy.Server
	Export           func(string, model.EncryptedBackupExportRequest) (model.EncryptedBackupExportResult, error)
	ExportTheme      func(source, packID, outputPath string) (model.ThemePackActionResult, error)
	PreviewWallpaper func(filePath string) (model.PickedThemeWallpaper, error)
	OpenURL          func(ctx context.Context, targetURL string) error
}

// GetAppInfo 返回应用运行时元数据信息
func (s *Service) GetAppInfo() model.AppInfo {
	actualPort := 0
	isRunning := false
	if s.Proxy != nil {
		actualPort = s.Proxy.GetActualPort()
		isRunning = s.Proxy.IsRunning()
	}

	return model.AppInfo{
		Name:           model.AppName,
		Version:        model.AppVersion,
		BuildTime:      model.BuildTime,
		GoVersion:      runtime.Version(),
		Platform:       runtime.GOOS,
		Architecture:   runtime.GOARCH,
		DataDir:        s.Paths.RootDir(),
		RuntimeDir:     s.Paths.SharedRuntimeDir(),
		AppID:          model.ApplicationID,
		ProxyPort:      actualPort,
		IsProxyRunning: isRunning,
		RepoURL:        model.UpdateRepositoryURL,
		ReleasesURL:    model.UpdateReleasesPageURL,
		IssuesURL:      model.UpdateIssuesURL,
	}
}

// OpenExternalURL 用已配置的外部浏览器或系统默认浏览器打开外部链接。
//
// 仅放行 http/https，避免被当作任意命令执行入口。
func (s *Service) OpenExternalURL(target string) error {
	trimmed := strings.TrimSpace(target)
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return fmt.Errorf("仅允许打开 http/https 链接: %s", trimmed)
	}
	if s.OpenURL != nil {
		return s.OpenURL(context.Background(), trimmed)
	}
	return auth.OpenBrowserURL(context.Background(), trimmed)
}

func (s *Service) Visible() bool {
	if fn := s.Host().IsWindowVisible; fn != nil {
		return fn()
	}
	win := s.Window()
	return win != nil && !win.IsDestroyed() && win.IsVisible()
}

// ShowWindow 呼出并聚焦主窗口
func (s *Service) ShowWindow() {
	if fn := s.Host().ShowWindow; fn != nil {
		fn()
		return
	}
	win := s.Window()
	if win != nil {
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
	}
	// 恢复前台 GC 口径（隐藏时被压到后台档位）
	sysmetrics.ApplyGCProfile(false)
}

// HideWindow 最小化/隐藏主窗口至系统托盘，并执行内存修剪
func (s *Service) HideWindow() {
	if fn := s.Host().HideWindow; fn != nil {
		fn()
		return
	}
	win := s.Window()
	if win != nil {
		win.Hide()
		sysmetrics.ApplyGCProfile(true)
		go debug.FreeOSMemory()
	}
}

// QuitApp 退出应用（通过 MyGo App 退出循环）
func (s *Service) QuitApp() {
	if hook := s.Host().BeforeQuit; hook != nil {
		hook()
	}
	mygo.App.Quit()
}

// GetGlobalShortcutsStatus 返回主窗口与托盘面板全局快捷键的运行时注册状态。
func (s *Service) GetGlobalShortcutsStatus() model.GlobalShortcutsStatus {
	if fn := s.Host().GetGlobalShortcutsStatus; fn != nil {
		return fn()
	}
	trayAvailable := false
	if fn := s.Host().IsTrayAvailable; fn != nil {
		trayAvailable = fn()
	}
	return model.GlobalShortcutsStatus{
		TrayAvailable: trayAvailable,
		Window:        model.GlobalShortcutSlotStatus{ID: model.GlobalShortcutIDToggleWindow, State: model.GlobalShortcutStateDisabled},
		Tray:          model.GlobalShortcutSlotStatus{ID: model.GlobalShortcutIDToggleTray, State: model.GlobalShortcutStateDisabled},
	}
}

// RetryGlobalShortcuts 重新尝试向系统注册已配置的全局快捷键。
func (s *Service) RetryGlobalShortcuts() model.GlobalShortcutsStatus {
	if fn := s.Host().RetryGlobalShortcuts; fn != nil {
		return fn()
	}
	return s.GetGlobalShortcutsStatus()
}

// SetGlobalShortcutsPaused 在录制快捷键期间临时暂停或恢复已注册的全局热键。
func (s *Service) SetGlobalShortcutsPaused(paused bool) {
	if fn := s.Host().SetGlobalShortcutsPaused; fn != nil {
		fn(paused)
	}
}

// RevealInFileManager 在操作系统文件管理器中高亮定位文件或目录
func (s *Service) RevealInFileManager(targetPath string) error {
	if targetPath == "" {
		targetPath = s.Paths.SharedRuntimeDir()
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
