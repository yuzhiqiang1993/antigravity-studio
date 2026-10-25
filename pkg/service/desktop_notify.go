package service

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// DesktopNotifier 把系统级通知的能力从平台细节中解耦出来，便于测试替换。
type DesktopNotifier func(title, message string)

// 通知失败只记录诊断，不改变切号等主流程的结果。
var desktopNotifier = defaultDesktopNotifier
var desktopNotificationsStopped atomic.Bool

func init() {
	// 进程级监听：MyGo 在 OnQuit 后仍会排空主线程队列，而 service 此时可能尚未 Close。
	mygo.App.OnQuit(func() { desktopNotificationsStopped.Store(true) })
}

// SetDesktopNotifierForTest 替换通知实现，返回恢复函数。
func SetDesktopNotifierForTest(fn DesktopNotifier) func() {
	previous := desktopNotifier
	if fn == nil {
		desktopNotifier = nil
	} else {
		desktopNotifier = func(_ context.Context, title, message string) { fn(title, message) }
	}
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
	notifier := desktopNotifier
	if notifier == nil {
		return
	}
	s.lifecycleMu.Lock()
	if s.closed || s.lifecycleCtx == nil {
		s.lifecycleMu.Unlock()
		return
	}
	ctx := s.lifecycleCtx
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()
	go func() {
		defer s.backgroundWG.Done()
		if ctx.Err() == nil {
			notifier(ctx, "Antigravity Studio", message)
		}
	}()
}

func defaultDesktopNotifier(parent context.Context, title, message string) {
	if runtime.GOOS == "windows" {
		if desktopNotificationsStopped.Load() {
			return
		}
		queueNativeDesktopNotification(parent, title, message, mygo.App.IsReady(), mygo.App.WhenReady, func(title, message string) error {
			if desktopNotificationsStopped.Load() {
				return context.Canceled
			}
			// 固定 ID 替换上一条通知，避免 SDK 的通知表随切号次数增长。
			notification := mygo.NewNotification(mygo.NotificationOptions{
				ID: "studio-desktop-notification", Title: title, Body: message,
			})
			notification.Close()
			return notification.Show()
		})
		return
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	if err := sendDesktopNotificationCommand(ctx, runtime.GOOS, title, message, func(ctx context.Context, name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.WaitDelay = time.Second
		return cmd.Run()
	}); err != nil {
		log.Printf("[DesktopNotification] command failed on %s (%T)", runtime.GOOS, err)
	}
}

func queueNativeDesktopNotification(ctx context.Context, title, message string, ready bool, schedule func(func()), show func(string, string) error) {
	if ctx.Err() != nil {
		return
	}
	if !ready {
		log.Print("[DesktopNotification] skipped: desktop app is not ready")
		return
	}
	// WhenReady 排队而不阻塞业务线程。Show 必须在回调内执行：退出后 SDK 可丢弃排队任务，
	// 而从后台直接 Show 可能在已停止的事件循环上永久等待。排队不等于已送达或已显示。
	schedule(func() {
		if ctx.Err() != nil {
			return
		}
		if err := show(title, message); err != nil {
			log.Printf("[DesktopNotification] native notification failed (%T)", err)
		}
	})
}

func sendDesktopNotificationCommand(ctx context.Context, goos, title, message string, run func(context.Context, string, ...string) error) error {
	switch goos {
	case "darwin":
		// 固定脚本只从 argv 读取数据，不把标题或正文拼接到 AppleScript 源码。
		const script = "on run argv\n display notification (item 2 of argv) with title (item 1 of argv)\nend run"
		return run(ctx, "osascript", "-e", script, "--", title, message)
	case "linux":
		return run(ctx, "notify-send", "--", title, message)
	default:
		return fmt.Errorf("desktop notifications unsupported on %s", goos)
	}
}
