package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/updatemgr"
)

func getUpdater(s *StudioService) *updatemgr.Manager {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.updater == nil {
		s.updater = updatemgr.NewManager(nil)
	}
	return s.updater
}

func (s *StudioService) updateEventSink() updatemgr.EventEmitter {
	if s == nil || s.eventBus == nil {
		return nil
	}
	return s.eventBus
}

func updateTransport(clientRegistry *network.Registry) http.RoundTripper {
	if clientRegistry != nil {
		return clientRegistry.GlobalTransport()
	}
	return nil
}

// CheckForUpdate 检查是否有可用新版本。
//
// 拉取静态 release 元数据比对 SemVer；结果写回 last_check_update_timestamp 并广播事件。
func (s *StudioService) CheckForUpdate() (*model.UpdateCheckResult, error) {
	var ignoredVersion *string
	if s.configStore != nil {
		ignoredVersion = s.configStore.Get().IgnoredVersion
	}
	return getUpdater(s).CheckForUpdate(
		s.operationContext(),
		updateTransport(s.clientRegistry),
		ignoredVersion,
		func(ts int64) error {
			_, err := s.updateConfig(func(cfg *model.AppConfig) error {
				cfg.LastCheckUpdateTimestamp = ts
				return nil
			})
			return err
		},
		s.updateEventSink(),
	)
}

// GetUpdateDownloadState 返回当前下载状态快照。
func (s *StudioService) GetUpdateDownloadState() model.UpdateDownloadState {
	return getUpdater(s).DownloadState()
}

// GetUpdateSnapshot 返回后端当前缓存的更新检查结果与下载状态（纯只读，无网络请求，不消费待开窗标志）。
func (s *StudioService) GetUpdateSnapshot() model.UpdateSnapshot {
	var ignoredVersion *string
	if s.configStore != nil {
		ignoredVersion = s.configStore.Get().IgnoredVersion
	}
	return getUpdater(s).Snapshot(ignoredVersion)
}

// ConsumePendingUpdateDialog 消费并返回是否存在待打开的更新弹窗请求（仅由主窗口调用，托盘不调用）。
func (s *StudioService) ConsumePendingUpdateDialog() bool {
	return getUpdater(s).ConsumePendingOpenDialog()
}

// OpenUpdateDialog 呼出主窗口并引导直接打开更新详情弹窗。
// 同步设置 pendingOpenDialog 以兼容轻量模式下主窗口 WebView 销毁后重建的场景。
func (s *StudioService) OpenUpdateDialog() {
	getUpdater(s).MarkPendingOpenDialog()
	s.ShowWindow()
	if s.eventBus != nil {
		s.eventBus.EmitOpenUpdateDialog()
	}
}

// StartUpdateDownload 下载当前 release 的当前平台安装包。
//
// 后端只信任 CheckForUpdate 缓存的 release/asset；前端仅提供版本号用于复核，
// 不允许直接传 URL，避免把安装器变成任意文件下载入口。
func (s *StudioService) StartUpdateDownload(version string) error {
	closed, parentCtx := s.lifecycle.isClosedAndContext()
	if closed {
		return errors.New("服务已关闭")
	}
	return getUpdater(s).StartDownload(parentCtx, updateTransport(s.clientRegistry), version, s.updateEventSink())
}

// CancelUpdateDownload 取消进行中的下载并回到 idle。
func (s *StudioService) CancelUpdateDownload() {
	getUpdater(s).CancelDownload(s.updateEventSink())
}

// InstallUpdate 启动已下载并校验过的安装包。
func (s *StudioService) InstallUpdate() error {
	return getUpdater(s).Install(s.updateEventSink())
}

// QuitAfterUpdate 退出应用；安装器已在 InstallUpdate 中启动。
func (s *StudioService) QuitAfterUpdate() {
	// 短暂异步触发退出，避免 RPC 尚未回写响应即中止事件循环导致前端误报失败。
	time.AfterFunc(120*time.Millisecond, s.QuitApp)
}

// AutoInstallUpdate 自动覆盖安装并重启应用。
func (s *StudioService) AutoInstallUpdate() error {
	if err := getUpdater(s).AutoInstall(s.updateEventSink()); err != nil {
		return err
	}
	// 短暂异步触发退出，确保前端收到成功响应并锁定界面后再平滑退出交接脚本。
	time.AfterFunc(120*time.Millisecond, s.QuitApp)
	return nil
}

// ShowUpdateInFolder 在文件管理器中定位已下载的安装包。
func (s *StudioService) ShowUpdateInFolder() error {
	filePath, err := getUpdater(s).ArtifactPath()
	if err != nil {
		return err
	}
	return s.RevealInFileManager(filePath)
}

// IgnoreUpdateVersion 持久化忽略版本；仅当该版本仍是当前更新时清理下载和缓存。
func (s *StudioService) IgnoreUpdateVersion(version string) error {
	version = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(version, "v"), "V"))
	if version == "" {
		return errors.New("版本号不能为空")
	}
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.IgnoredVersion = &version
		return nil
	}); err != nil {
		return err
	}
	getUpdater(s).ResetForIgnoredVersion(version, s.updateEventSink())
	return nil
}

// ClearIgnoredVersion 清除已忽略的版本，下次检查更新时重新提示。
func (s *StudioService) ClearIgnoredVersion() error {
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.IgnoredVersion = nil
		return nil
	})
	return err
}

const (
	// backgroundUpdateCheckInterval 后台静默更新轮询间隔。
	backgroundUpdateCheckInterval = 2 * time.Hour
	// backgroundUpdateMinGap 后台轮询与最近一次检查（含前台/手动检查）的最小间隔，避免重复请求。
	backgroundUpdateMinGap = 30 * time.Minute
)

// startUpdatePoller 启动后台定时更新检查。间隔默认 2 小时。
func startUpdatePoller(s *StudioService, ctx context.Context) {
	s.lifecycle.goTracked(func() {
		ticker := time.NewTicker(backgroundUpdateCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cfg := s.configStore.Get()
				if !cfg.AutoCheckUpdate {
					continue
				}
				if cfg.LastCheckUpdateTimestamp > 0 &&
					time.Since(time.UnixMilli(cfg.LastCheckUpdateTimestamp)) < backgroundUpdateMinGap {
					continue
				}
				result, err := s.CheckForUpdate()
				if err != nil || result == nil || !result.HasUpdate {
					continue
				}
			}
		}
	})
}
