package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/updatemgr"
)

func getUpdater(s *StudioService) *updatemgr.Manager {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.updater == nil {
		s.updater = updatemgr.NewManager(updatemgr.Transport(s.clientRegistry))
	}
	return s.updater
}

func (s *StudioService) updateEventSink() updatemgr.EventEmitter {
	if s == nil || s.eventBus == nil {
		return nil
	}
	return s.eventBus
}

func (s *StudioService) updates() *updatemgr.Service {
	service := &updatemgr.Service{
		Manager: getUpdater(s), Tasks: &s.lifecycle, Clients: s.clientRegistry, Config: s.configStore,
		UpdateConfig: s.updateConfig, Events: s.updateEventSink(), ShowWindow: s.ShowWindow, Quit: s.QuitApp,
		Reveal: s.RevealInFileManager, NotifyDesktop: s.notifyDesktop,
	}
	if s.eventBus != nil {
		service.OpenDialog = s.eventBus.EmitOpenUpdateDialog
	}
	return service
}

// CheckForUpdate 检查是否有可用新版本。
//
// 拉取静态 release 元数据比对 SemVer；结果写回 last_check_update_timestamp 并广播事件。
func (s *StudioService) CheckForUpdate() (*model.UpdateCheckResult, error) {
	return s.updates().CheckForUpdate()
}

// GetUpdateDownloadState 返回当前下载状态快照。
func (s *StudioService) GetUpdateDownloadState() model.UpdateDownloadState {
	return s.updates().GetUpdateDownloadState()
}

// GetUpdateSnapshot 返回后端当前缓存的更新检查结果与下载状态（纯只读，无网络请求，不消费待开窗标志）。
func (s *StudioService) GetUpdateSnapshot() model.UpdateSnapshot {
	return s.updates().GetUpdateSnapshot()
}

// ConsumePendingUpdateDialog 消费并返回是否存在待打开的更新弹窗请求（仅由主窗口调用，托盘不调用）。
func (s *StudioService) ConsumePendingUpdateDialog() bool {
	return s.updates().ConsumePendingUpdateDialog()
}

// OpenUpdateDialog 呼出主窗口并引导直接打开更新详情弹窗。
// 同步设置 pendingOpenDialog 以兼容轻量模式下主窗口销毁后重建的场景。
func (s *StudioService) OpenUpdateDialog() {
	s.updates().OpenUpdateDialog()
}

// StartUpdateDownload 下载当前 release 的当前平台安装包。
//
// 后端只信任 CheckForUpdate 缓存的 release/asset；前端仅提供版本号用于复核，
// 不允许直接传 URL，避免把安装器变成任意文件下载入口。
func (s *StudioService) StartUpdateDownload(version string) error {
	return s.updates().StartUpdateDownload(version)
}

// CancelUpdateDownload 取消进行中的下载并回到 idle。
func (s *StudioService) CancelUpdateDownload() {
	s.updates().CancelUpdateDownload()
}

// InstallUpdate 启动已下载并校验过的安装包。
func (s *StudioService) InstallUpdate() error {
	return s.updates().InstallUpdate()
}

// QuitAfterUpdate 退出应用；安装器已在 InstallUpdate 中启动。
func (s *StudioService) QuitAfterUpdate() {
	s.updates().QuitAfterUpdate()
}

// AutoInstallUpdate 自动覆盖安装并重启应用。
func (s *StudioService) AutoInstallUpdate() error {
	return s.updates().AutoInstallUpdate()
}

// ShowUpdateInFolder 在文件管理器中定位已下载的安装包。
func (s *StudioService) ShowUpdateInFolder() error {
	return s.updates().ShowUpdateInFolder()
}

// IgnoreUpdateVersion 持久化忽略版本；仅当该版本仍是当前更新时清理下载和缓存。
func (s *StudioService) IgnoreUpdateVersion(version string) error {
	return s.updates().IgnoreUpdateVersion(version)
}

// ClearIgnoredVersion 清除已忽略的版本，下次检查更新时重新提示。
func (s *StudioService) ClearIgnoredVersion() error {
	return s.updates().ClearIgnoredVersion()
}

// GetVersionChangelog 返回最新、当前或指定版本的更新变更内容与仓库对照链接。
func (s *StudioService) GetVersionChangelog(version, lang string, fresh bool) (model.ReleaseChangelogEntry, error) {
	return s.updates().GetVersionChangelog(version, lang, fresh)
}

// ListVersionChangelogs 列出最近若干版本的变更索引与亮点摘要。
func (s *StudioService) ListVersionChangelogs(limit int, lang string, fresh bool) (model.ReleaseChangelogListResult, error) {
	return s.updates().ListVersionChangelogs(limit, lang, fresh)
}
