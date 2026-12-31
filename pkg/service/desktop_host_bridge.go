package service

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/browsermgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/controlplane"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/desktop"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/passwordbook"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	MemoryLimitNormal   = desktop.MemoryLimitNormal
	GCPercentForeground = desktop.GCPercentForeground
)

// ApplyGCProfile 按窗口可见性统一切换 GC 口径。
func ApplyGCProfile(hidden bool) {
	desktop.ApplyGCProfile(hidden)
}

// ApplyLightweightGCProfile 应用轻量模式 GC 与内存软上限配置。
func ApplyLightweightGCProfile() {
	desktop.ApplyLightweightGCProfile()
}

// NewDesktopNotifier 只由桌面组合根注册，独立服务不触发系统通知。
func NewDesktopNotifier() func(context.Context, string, string) {
	return desktop.NewNotifier()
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

// DesktopHostBridge 保持桌面组合根使用的回调契约。
type DesktopHostBridge = desktop.Bridge

// NotifySurfaceVisibilityChanged 在主窗口或托盘浮窗可见性变化时唤醒后台额度轮询器重新计算闲置间隔。
func NotifySurfaceVisibilityChanged(s *StudioService) {
	if s != nil && s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
}

func SetConfirmedAccountsDisabled(s *StudioService, targets []store.AccountTarget, disabled bool) (store.AvailabilityChange, error) {
	return s.accounts().SetConfirmedAccountsDisabled(targets, disabled)
}

func UndoAccountDisable(s *StudioService, change store.AvailabilityChange) (int, error) {
	return s.accounts().UndoAccountDisable(change)
}

// DeleteConfirmedAccount 在落盘时复核原生确认框对应的账号身份。
func DeleteConfirmedAccount(s *StudioService, target store.AccountTarget) error {
	return s.accounts().DeleteAccountIfCurrent(target.ID, &target)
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

// 密码本会话归原生页面独占，不注册为 StudioService RPC 或控制面能力。
type PasswordBook = passwordbook.Book
type PasswordEntry = passwordbook.Entry

var (
	ErrBookMaster   = passwordbook.ErrMaster
	ErrBookUnlock   = passwordbook.ErrUnlock
	ErrBookEmail    = passwordbook.ErrEmail
	ErrBookPassword = passwordbook.ErrPassword
	ErrBookRecovery = passwordbook.ErrRecovery
	ErrBookKeyring  = passwordbook.ErrKeyring
	ErrBookSeed     = passwordbook.ErrSeed
	ErrBookProfile  = passwordbook.ErrProfile
	ErrBookCooling  = passwordbook.ErrCooling
)

func DesktopPasswordBook(s *StudioService) *PasswordBook {
	return passwordbook.New(s.paths)
}

func DesktopPasswordProfiles(s *StudioService, ctx context.Context) (model.BrowserEnvironmentSnapshot, error) {
	return s.browserManager().PasswordProfiles(ctx)
}

func PasswordProfile(env model.BrowserEnvironmentSnapshot, e PasswordEntry) (model.BrowserLaunchTarget, bool) {
	return browsermgr.PasswordProfile(env, e.Email, e.AccountID, e.Profile)
}

func DesktopOpenPasswordProfile(s *StudioService, ctx context.Context, e PasswordEntry, expected model.BrowserLaunchTarget) error {
	return s.browserManager().OpenPasswordProfile(ctx, e.Email, e.AccountID, e.Profile, expected)
}

// DesktopTraySummary 为托盘提供同一次读取的摘要和明细，不扩展对外的摘要字段。
func DesktopTraySummary(s *StudioService) (model.SystemSummaryDTO, []model.ActiveSessionNodeState) {
	return s.overview().SummaryWithSessions()
}

// DesktopPreviewSelection 只为本机界面试算未保存的调度草稿，不公开控制面写入能力。
func DesktopPreviewSelection(s *StudioService, ctx context.Context, in model.SelectionPreviewRequest) (model.SelectionPreview, error) {
	if s == nil || s.accountPool == nil {
		return model.SelectionPreview{}, errors.New("account pool unavailable")
	}
	return s.accountPool.PreviewSelection(ctx, in)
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

// SetMainWindow 设置关联的主窗口引用。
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

// OnDesktopWindowHideOrMinimize 区分主动隐藏、最小化与其他窗口遮挡。
func OnDesktopWindowHideOrMinimize(s *StudioService, onHide, onMinimize func()) func() {
	if win := s.window(); win != nil {
		offHide := win.OnHide(onHide)
		offMinimize := win.OnMinimize(onMinimize)
		return func() { offHide(); offMinimize() }
	}
	return func() {}
}

func DesktopPasswordProxyHints(s *StudioService) []model.LocalProxyHint {
	return s.browserManager().PasswordProxyHints()
}

type PasswordProxyLabel = browsermgr.PasswordProxyLabel

func DesktopPasswordProxyLabels(s *StudioService) map[string]PasswordProxyLabel {
	return s.browserManager().PasswordProxyLabels()
}

func DesktopSetPasswordProxy(s *StudioService, ctx context.Context, e PasswordEntry, expected model.ManagedBrowserProfile, mode string, custom *model.BrowserCustomProxy) error {
	return s.browserManager().SetPasswordProxy(ctx, e.Email, e.AccountID, e.Profile, expected, mode, custom)
}

// 密码本和隐私模式使用通用命令，不把本地安装路径或账号数据拼入提示词。
func DesktopBrowserPrompt(lang string) model.LocalControlPromptTemplate {
	return controlplane.BrowserPrompt("studioctl", lang)
}

func DesktopControlPrompt(lang, id string) model.LocalControlPromptTemplate {
	return controlplane.PromptTemplateByID("studioctl", lang, id)
}
