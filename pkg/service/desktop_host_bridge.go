package service

import (
	"context"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/desktop"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
)

// DesktopHostBridge 保持桌面组合根使用的回调契约。
type DesktopHostBridge = desktop.Bridge

// NotifySurfaceVisibilityChanged 在主窗口或托盘浮窗可见性变化时唤醒后台额度轮询器重新计算闲置间隔。
func NotifySurfaceVisibilityChanged(s *StudioService) {
	if s != nil && s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
}

// CleanConfirmedAccounts 只接受原生确认框记录的账号 ID 与邮箱，空选择不得退化为全量清理。
func CleanConfirmedAccounts(s *StudioService, confirmed map[string]string) (int, error) {
	if len(confirmed) == 0 {
		return 0, nil
	}
	return s.accounts().CleanInvalidAccountsIn(confirmed)
}

// UpdateConfirmedAccountNote 仅为原生账号页提供带旧值核对的编辑操作。撤销时不传 tags，保留当前标签。
func UpdateConfirmedAccountNote(s *StudioService, id, email, expected, next string, tags []string) error {
	return s.accounts().UpdateConfirmedAccountNote(id, email, expected, next, tags)
}

// DesktopAccountBrowsers 仅向原生账号页提供浏览器卡片需要的状态。
func DesktopAccountBrowsers(s *StudioService) model.BrowserEnvironmentSnapshot {
	return s.browserManager().AccountEnvironment()
}

// DesktopBrowserEnvironment 为原生选择器和管理页提供不含磁盘统计的快照。
func DesktopBrowserEnvironment(s *StudioService, ctx context.Context, details bool) (model.BrowserEnvironmentSnapshot, error) {
	return s.browserManager().Environment(ctx, details)
}

// DesktopPoolQuota 与宿主 HUD 共享本地快照汇总规则，避免把凭据传给界面判定。
func DesktopPoolQuota(s *StudioService) *model.ComposerHUDPoolQuota {
	if s == nil || s.accountStore == nil || s.configStore == nil {
		return nil
	}
	return hud.SummarizeHUDPool(s.accountStore.AccountsSnapshotReadOnly(), s.accountStore.QuotasSnapshotReadOnly(), s.configStore.ReadOnlySnapshot(), "")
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

// SetMainWindow 设置关联的主窗口引用（包级函数，避免暴露为 MyGo 前端 RPC）。
func SetMainWindow(s *StudioService, win *mygo.Window) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mainWindow = win
}

func (s *StudioService) window() *mygo.Window {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mainWindow
}
