package desktopnotify

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// NewSender 注册本次桌面运行期的退出回调。MyGo 退出时仍可能排空主线程队列。
func NewSender() func(context.Context, string, string) {
	var stopped atomic.Bool
	if runtime.GOOS == "windows" {
		mygo.App.OnQuit(func() { stopped.Store(true) })
	}
	return func(ctx context.Context, title, message string) {
		send(ctx, title, message, stopped.Load)
	}
}

// send 尝试投递系统通知；投递失败只记录诊断，不改变调用方的业务结果。
func send(parent context.Context, title, message string, stopped func() bool) {
	if runtime.GOOS == "windows" {
		if stopped() {
			return
		}
		queueNativeDesktopNotification(parent, title, message, mygo.App.IsReady(), mygo.App.WhenReady, func(title, message string) error {
			if stopped() {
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
