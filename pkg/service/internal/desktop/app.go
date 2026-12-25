package desktop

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

// SetWindowBackgroundColor 让窗口及 WebView 的底色跟随前端主题，避免缩放时露出默认底色。
func (s *Service) SetWindowBackgroundColor(color string) error {
	win := s.Window()
	if win == nil {
		return errors.New("main window is not initialized")
	}
	return win.SetBackgroundColor(color)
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

// OpenTrayPanel 收起右键菜单并打开托盘主悬浮面板。
func (s *Service) OpenTrayPanel() {
	if fn := s.Host().OpenTrayPanel; fn != nil {
		fn()
	}
}

// SyncTrayFlyoutSize 根据托盘页面实测内容与视口尺寸校准原生浮窗 DIP 大小，
// 兼容 Windows 系统文本缩放（TextScaleFactor）与同源 WebView 缩放。
func (s *Service) SyncTrayFlyoutSize(kind string, contentWidth, contentHeight, viewportWidth float64) {
	if fn := s.Host().SyncTrayFlyoutSize; fn != nil {
		fn(kind, contentWidth, contentHeight, viewportWidth)
	}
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
