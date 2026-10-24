package service

import (
	"os/exec"
	"runtime"
	"strings"
)

// DesktopNotifier 把系统级通知的能力从平台细节中解耦出来，便于测试替换。
type DesktopNotifier func(title, message string)

// desktopNotifier 默认按操作系统调用原生通知通道；能力缺失时静默跳过。
//
// 通知属于"锦上添花"：任何失败都不得影响切号等主流程，因此不返回错误。
var desktopNotifier DesktopNotifier = defaultDesktopNotifier

// SetDesktopNotifierForTest 替换通知实现，返回恢复函数。
func SetDesktopNotifierForTest(fn DesktopNotifier) func() {
	previous := desktopNotifier
	desktopNotifier = fn
	return func() { desktopNotifier = previous }
}

// notifyDesktop 在配置允许时弹出一条系统通知。
func (s *StudioService) notifyDesktop(message string) {
	if s == nil || strings.TrimSpace(message) == "" {
		return
	}
	if s.configStore != nil && !s.configStore.Get().DesktopNotificationsEnabled {
		return
	}
	if desktopNotifier == nil {
		return
	}
	desktopNotifier("Antigravity Studio", message)
}

// defaultDesktopNotifier 调用操作系统原生通知通道。
//
// macOS 走 osascript 的系统弹窗；Windows 走 BurntToast 风格的 PowerShell 气泡；
// Linux 走 notify-send。任一命令缺失时静默失败，不阻断调用方。
func defaultDesktopNotifier(title, message string) {
	safeTitle := escapeForScript(title)
	safeMessage := escapeForScript(message)
	switch runtime.GOOS {
	case "darwin":
		script := `display notification "` + safeMessage + `" with title "` + safeTitle + `"`
		_ = exec.Command("osascript", "-e", script).Start()
	case "windows":
		script := `[System.Reflection.Assembly]::LoadWithPartialName('System.Windows.Forms') | Out-Null;` +
			`$n = New-Object System.Windows.Forms.NotifyIcon;` +
			`$n.Icon = [System.Drawing.SystemIcons]::Information;` +
			`$n.Visible = $true;` +
			`$n.ShowBalloonTip(5000, '` + safeTitle + `', '` + safeMessage + `', 'Info');` +
			`Start-Sleep -Seconds 5; $n.Dispose()`
		_ = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).Start()
	default:
		_ = exec.Command("notify-send", safeTitle, safeMessage).Start()
	}
}

// escapeForScript 转义会破坏 shell / AppleScript 字符串的字符。
func escapeForScript(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", " ",
		"\r", " ",
	)
	return replacer.Replace(value)
}
