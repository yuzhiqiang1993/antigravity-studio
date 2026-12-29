package service

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/browsermgr"
)

func (s *StudioService) browserManager() *browsermgr.Service {
	if s != nil && s.browserSvc != nil {
		return s.browserSvc
	}
	return s.buildBrowserService()
}

func (s *StudioService) buildBrowserService() *browsermgr.Service {
	return &browsermgr.Service{
		Config:       s.configStore,
		Accounts:     s.accountStore,
		Paths:        s.paths,
		Coord:        &s.browserCoord,
		UpdateConfig: s.updateConfig,
	}
}

func (s *StudioService) openExternalURLViaBrowser(ctx context.Context, targetURL string) error {
	_, err := s.browserManager().OpenURL(ctx, targetURL, "", nil)
	return err
}

func (s *StudioService) applyPendingOAuthBrowserBind(state, accountID string) {
	if target, ok := s.browserCoord.ConsumePendingOAuthBinding(state); ok {
		_ = s.browserManager().BindAccountTarget(accountID, target)
	}
}

// SkipOAuthBrowserBinding 复制当前授权链接时放弃本次绑定，回调仍可继续。
func (s *StudioService) SkipOAuthBrowserBinding(state string) {
	s.browserCoord.ConsumePendingOAuthBinding(state)
}

// ListBrowserEnvironment 返回已检测本机浏览器、系统已有 Profile、托管独立 Profile 及绑定快照。
func (s *StudioService) ListBrowserEnvironment() model.BrowserEnvironmentSnapshot {
	return s.browserManager().ListEnvironment()
}

// OpenExternalURLForAccount 按指定覆盖目标、账号绑定或全局默认浏览器打开外部链接，并返回实际打开与回退信息。
func (s *StudioService) OpenExternalURLForAccount(targetURL string, accountID string, overrideTarget *model.BrowserLaunchTarget) (model.ExternalURLOpenResult, error) {
	return s.browserManager().OpenURL(s.operationContext(), targetURL, accountID, overrideTarget)
}

// OpenExternalURLsForAccount 在同一浏览器窗口中打开一组 http/https 链接（首条为主页，其余为同窗标签页）。
func (s *StudioService) OpenExternalURLsForAccount(targetURLs []string, accountID string, overrideTarget *model.BrowserLaunchTarget) (model.ExternalURLOpenResult, error) {
	return s.browserManager().OpenURLs(s.operationContext(), targetURLs, accountID, overrideTarget)
}

// LaunchBrowserProfileSession 主动拉起指定账号或 Profile 浏览器窗口（未指定 primaryURL 时按配置的启动网址列表打开，默认 Google 首页）。
func (s *StudioService) LaunchBrowserProfileSession(accountID string, overrideTarget *model.BrowserLaunchTarget, primaryURL string) (model.ExternalURLOpenResult, error) {
	return s.browserManager().LaunchBrowserSession(s.operationContext(), accountID, overrideTarget, primaryURL)
}

// SetBrowserLaunchURLs 设置主动拉起浏览器窗口时默认打开的网址列表（传空恢复默认 Google 首页）。
func (s *StudioService) SetBrowserLaunchURLs(urls []string) error {
	return s.browserManager().SetLaunchURLs(urls)
}

// SetDefaultExternalBrowser 设置全局默认外链打开浏览器/Profile（传入 system_default 恢复系统默认）。
func (s *StudioService) SetDefaultExternalBrowser(target model.BrowserLaunchTarget) error {
	return s.browserManager().SetDefaultTarget(target)
}

// BindAccountBrowserProfile 为指定账号绑定外链浏览器/Profile（传入 system_default 解除绑定）。
func (s *StudioService) BindAccountBrowserProfile(accountID string, target model.BrowserLaunchTarget) error {
	return s.browserManager().BindAccountTarget(accountID, target)
}

// CreateManagedBrowserProfile 创建新的 Studio 托管独立 Profile 目录，并按需立即绑定到指定账号。
func (s *StudioService) CreateManagedBrowserProfile(req model.CreateManagedBrowserProfileRequest) (model.ManagedBrowserProfile, error) {
	return s.browserManager().CreateManagedProfile(req)
}

// UpdateManagedBrowserProfile 更新托管 Profile 名称、备注、代理透传策略及账号绑定关系。
func (s *StudioService) UpdateManagedBrowserProfile(req model.UpdateManagedBrowserProfileRequest) (model.ManagedBrowserProfile, error) {
	return s.browserManager().UpdateManagedProfile(req)
}

// DeleteManagedBrowserProfile 删除托管 Profile 目录及其配置引用（运行中时拒绝删除）。
func (s *StudioService) DeleteManagedBrowserProfile(profileID string) error {
	return s.browserManager().DeleteManagedProfile(profileID)
}

// ClearManagedBrowserProfileCache 仅清理托管 Profile 缓存文件，保留 Cookies 与登录态。
func (s *StudioService) ClearManagedBrowserProfileCache(profileID string) (int64, error) {
	return s.browserManager().ClearManagedProfileCache(profileID)
}

// CloseManagedBrowserProfile 优雅关闭指定托管 Profile 正在运行的浏览器主进程。
func (s *StudioService) CloseManagedBrowserProfile(profileID string) error {
	return s.browserManager().CloseManagedProfile(profileID)
}

// AddCustomBrowser 手动登记本机浏览器可执行路径及可选附加启动参数。
func (s *StudioService) AddCustomBrowser(req model.AddCustomBrowserRequest) (model.CustomBrowserEntry, error) {
	return s.browserManager().AddCustomBrowser(req)
}

// RemoveCustomBrowser 移除自定义浏览器登记条目。
func (s *StudioService) RemoveCustomBrowser(browserID string) error {
	return s.browserManager().RemoveCustomBrowser(browserID)
}

// PickBrowserExecutable 弹出系统文件选择器挑选浏览器可执行文件或 macOS .app 应用包。
func (s *StudioService) PickBrowserExecutable(title string) (string, error) {
	return s.desktop().PickBrowserExecutable(title)
}

// PickBrowserProfilesDirectory 弹出系统目录选择器挑选共享 Profile 根目录或外部已有独立 Profile 目录。
func (s *StudioService) PickBrowserProfilesDirectory(title string) (string, error) {
	return s.desktop().PickBrowserProfilesDirectory(title)
}

// SetBrowserProfilesRootDir 修改共享浏览器 Profile 存储根目录（传入空字符串恢复系统默认中性目录）。
func (s *StudioService) SetBrowserProfilesRootDir(dir string) error {
	return s.browserManager().SetProfilesRootDir(dir)
}

// CloseAllManagedBrowserProfiles 一键优雅关闭所有正在运行的托管浏览器实例，返回关闭数量。
func (s *StudioService) CloseAllManagedBrowserProfiles() (int, error) {
	return s.browserManager().CloseAllManagedProfiles()
}

// CloseAllBrowserSessions 一键优雅关闭所有运行中的托管浏览器实例，并一并退出当前全局默认及已绑定非托管浏览器。
func (s *StudioService) CloseAllBrowserSessions() (int, error) {
	return s.browserManager().CloseAllSessions()
}

// CloseBrowserTarget 优雅关闭指定目标对应的运行中浏览器（含托管独立环境及非托管浏览器）。
func (s *StudioService) CloseBrowserTarget(target model.BrowserLaunchTarget) error {
	return s.browserManager().CloseTarget(target)
}
