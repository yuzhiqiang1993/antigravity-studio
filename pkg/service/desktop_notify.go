package service

import (
	"context"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/desktopnotify"
)

// NewDesktopNotifier 只由桌面组合根注册，独立服务不触发系统通知。
func NewDesktopNotifier() func(context.Context, string, string) {
	return desktopnotify.NewSender()
}

// NotifyDesktop 供桌面组合根（如系统托盘快捷操作）在配置允许时发送系统通知。
func NotifyDesktop(s *StudioService, message string) {
	if s == nil {
		return
	}
	s.notifyDesktop(message)
}

// notifyDesktop 在配置允许时弹出一条系统通知。
func (s *StudioService) notifyDesktop(message string) {
	if s == nil || strings.TrimSpace(message) == "" {
		return
	}
	if s.configStore != nil && !s.configStore.ReadOnlySnapshot().DesktopNotificationsEnabled {
		return
	}
	notifier := s.desktopHostBridge().DesktopNotifier
	if notifier == nil {
		return
	}
	s.spawnBackground(false, false, func(ctx context.Context) {
		if ctx.Err() == nil {
			notifier(ctx, model.AppName, message)
		}
	})
}
