package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/update"
)

// CheckForUpdate 检查是否有可用新版本。
//
// 拉取静态 release 元数据比对 SemVer；结果写回 last_check_update_timestamp 并广播事件。
func (s *StudioService) CheckForUpdate() (*model.UpdateCheckResult, error) {
	s.mu.Lock()
	if s.updateChecker == nil {
		var transport http.RoundTripper
		if s.clientRegistry != nil {
			transport = s.clientRegistry.GlobalTransport()
		}
		s.updateChecker = update.NewCheckerWithTransport(transport)
	}
	checker := s.updateChecker
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(s.operationContext(), 15*time.Second)
	defer cancel()

	release, err := checker.Check(ctx, model.AppVersion, "")
	if err != nil {
		return nil, classifyUpdateError(err)
	}
	cfg := s.configStore.Get()
	if release != nil && cfg.IgnoredVersion != nil &&
		strings.TrimSpace(*cfg.IgnoredVersion) == release.CleanVersion() {
		release = nil
	}
	result := update.BuildResult(release, model.AppVersion)

	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.LastCheckUpdateTimestamp = time.Now().UnixMilli()
		return nil
	}); err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.updateRelease = release
	s.updateAsset = update.ResolvePlatformAsset(release, runtime.GOOS, runtime.GOARCH)
	if !result.HasUpdate {
		s.updateArtifact = nil
		s.updateDownloadState = model.UpdateDownloadState{Status: "idle"}
	}
	s.mu.Unlock()

	if result.HasUpdate && s.eventBus != nil {
		s.eventBus.EmitUpdateAvailable(*result)
	}
	return result, nil
}

// GetUpdateDownloadState 返回当前下载状态快照。
func (s *StudioService) GetUpdateDownloadState() model.UpdateDownloadState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.updateDownloadState
}

// GetUpdateSnapshot 返回后端当前缓存的更新检查结果与下载状态（纯只读，无网络请求，不消费待开窗标志）。
func (s *StudioService) GetUpdateSnapshot() model.UpdateSnapshot {
	cfg := s.configStore.Get()
	s.mu.RLock()
	release := s.updateRelease
	downloadState := s.updateDownloadState
	s.mu.RUnlock()

	if downloadState.Status == "" {
		downloadState.Status = "idle"
	}
	if release != nil && cfg.IgnoredVersion != nil &&
		strings.TrimSpace(*cfg.IgnoredVersion) == release.CleanVersion() {
		release = nil
		downloadState = model.UpdateDownloadState{Status: "idle"}
	}

	var result *model.UpdateCheckResult
	if release != nil {
		built := update.BuildResult(release, model.AppVersion)
		if built != nil && built.HasUpdate {
			result = built
		}
	}
	return model.UpdateSnapshot{
		Release:       result,
		DownloadState: downloadState,
	}
}

// ConsumePendingUpdateDialog 消费并返回是否存在待打开的更新弹窗请求（仅由主窗口调用，托盘不调用）。
func (s *StudioService) ConsumePendingUpdateDialog() bool {
	s.mu.Lock()
	pending := s.pendingOpenUpdateDialog
	s.pendingOpenUpdateDialog = false
	s.mu.Unlock()
	return pending
}

// OpenUpdateDialog 呼出主窗口并引导直接打开更新详情弹窗。
// 同步设置 pendingOpenUpdateDialog 以兼容轻量模式下主窗口 WebView 销毁后重建的场景。
func (s *StudioService) OpenUpdateDialog() {
	s.mu.Lock()
	s.pendingOpenUpdateDialog = true
	s.mu.Unlock()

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
	s.lifecycleMu.Lock()
	if s.closed {
		s.lifecycleMu.Unlock()
		return errors.New("服务已关闭")
	}
	s.mu.Lock()
	if s.updateDownloader == nil {
		var transport http.RoundTripper
		if s.clientRegistry != nil {
			transport = s.clientRegistry.GlobalTransport()
		}
		s.updateDownloader = update.NewDownloaderWithTransport("", update.SignatureRequired, transport)
	}
	release := s.updateRelease
	asset := s.updateAsset
	if s.updateCancel != nil {
		s.mu.Unlock()
		s.lifecycleMu.Unlock()
		return errors.New("更新包正在下载")
	}
	if release == nil || asset == nil {
		s.mu.Unlock()
		s.lifecycleMu.Unlock()
		return errors.New("未找到可下载的更新包，请先检查更新")
	}
	if strings.TrimSpace(version) != "" && release.CleanVersion() != strings.TrimSpace(strings.TrimPrefix(version, "v")) {
		s.mu.Unlock()
		s.lifecycleMu.Unlock()
		return errors.New("更新版本已变化，请重新检查更新")
	}
	ctx, cancel := context.WithCancel(s.operationContext())
	s.updateCancel = cancel
	s.updateDownloadState = model.UpdateDownloadState{Status: "downloading"}
	s.updateWG.Add(1)
	s.mu.Unlock()
	s.lifecycleMu.Unlock()

	go func() {
		defer s.updateWG.Done()
		defer cancel()
		var fromCache bool
		artifact, err := s.updateDownloader.Download(ctx, *asset, release.CleanVersion(), func(progress model.UpdateDownloadProgress) {
			if progress.Done {
				fromCache = progress.FromCache
				return
			}
			state := model.UpdateDownloadState{
				Status: "downloading", BytesDownloaded: progress.BytesDownloaded,
				TotalBytes: progress.TotalBytes, ProgressRatio: progress.ProgressRatio,
				SpeedBytesPerSec: progress.SpeedBytesPerSec,
			}
			s.setUpdateDownloadState(state)
		})
		if err != nil {
			state := model.UpdateDownloadState{Status: "failed", Error: err.Error()}
			if errors.Is(err, context.Canceled) {
				state = model.UpdateDownloadState{Status: "idle"}
			}
			s.setUpdateDownloadState(state)
		} else {
			size := artifactSize(artifact.FilePath)
			state := model.UpdateDownloadState{
				Status: "completed", BytesDownloaded: size,
				TotalBytes: size, ProgressRatio: 1,
				FilePath: artifact.FilePath, FromCache: fromCache,
			}
			s.mu.Lock()
			s.updateArtifact = artifact
			s.updateDownloadState = state
			s.mu.Unlock()
			// 清理旧版本安装包
			if asset != nil {
				s.updateDownloader.CleanOldUpdateFiles(asset.Name)
			}
			if s.eventBus != nil {
				s.eventBus.EmitUpdateDownloadProgress(state)
			}
		}
		s.mu.Lock()
		s.updateCancel = nil
		s.mu.Unlock()
	}()
	return nil
}

func artifactSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// CancelUpdateDownload 取消进行中的下载并回到 idle。
func (s *StudioService) CancelUpdateDownload() {
	s.mu.Lock()
	cancel := s.updateCancel
	s.updateCancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.setUpdateDownloadState(model.UpdateDownloadState{Status: "idle"})
}

// InstallUpdate 启动已下载并校验过的安装包。
func (s *StudioService) InstallUpdate() error {
	s.mu.RLock()
	artifact := s.updateArtifact
	s.mu.RUnlock()
	if artifact == nil || artifact.FilePath == "" {
		return errors.New("更新包尚未下载完成")
	}
	if err := update.VerifyDownloadedArtifact(*artifact); err != nil {
		return err
	}
	return update.LaunchInstaller(artifact.FilePath)
}

// QuitAfterUpdate 退出应用；安装器已在 InstallUpdate 中启动。
func (s *StudioService) QuitAfterUpdate() {
	s.QuitApp()
}

// AutoInstallUpdate 自动覆盖安装并重启应用。
//
// macOS：写接力脚本 → 等进程退出 → 挂载 DMG → ditto 覆盖 → 重启。
// Windows：写接力脚本 → 等进程退出 → NSIS /S 静默安装 → 重启。
// 安装脚本启动成功后自动退出当前应用。
func (s *StudioService) AutoInstallUpdate() error {
	s.mu.RLock()
	artifact := s.updateArtifact
	asset := s.updateAsset
	s.mu.RUnlock()
	if artifact == nil || artifact.FilePath == "" {
		return errors.New("更新包尚未下载完成")
	}
	if asset == nil || !update.CanAutoInstall(asset.Name) {
		return errors.New("当前平台不支持自动安装")
	}
	if err := update.VerifyDownloadedArtifact(*artifact); err != nil {
		return err
	}
	if err := update.AutoInstall(artifact.FilePath); err != nil {
		return err
	}
	// 安装脚本已启动，退出当前应用让脚本完成覆盖
	s.QuitApp()
	return nil
}

// ShowUpdateInFolder 在文件管理器中定位已下载的安装包。
func (s *StudioService) ShowUpdateInFolder() error {
	s.mu.RLock()
	artifact := s.updateArtifact
	s.mu.RUnlock()
	if artifact == nil || artifact.FilePath == "" {
		return errors.New("更新包尚未下载完成")
	}
	return s.RevealInFileManager(artifact.FilePath)
}

// IgnoreUpdateVersion 持久化用户忽略的版本，并同步清空后端更新缓存、取消在途下载与广播清空。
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

	s.mu.Lock()
	cancel := s.updateCancel
	s.updateCancel = nil
	s.updateRelease = nil
	s.updateAsset = nil
	s.updateArtifact = nil
	s.updateDownloadState = model.UpdateDownloadState{Status: "idle"}
	s.pendingOpenUpdateDialog = false
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if s.eventBus != nil {
		s.eventBus.EmitUpdateAvailable(model.UpdateCheckResult{
			HasUpdate:      false,
			CurrentVersion: model.AppVersion,
		})
		s.eventBus.EmitUpdateDownloadProgress(model.UpdateDownloadState{Status: "idle"})
	}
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

func (s *StudioService) setUpdateDownloadState(state model.UpdateDownloadState) {
	s.mu.Lock()
	s.updateDownloadState = state
	s.mu.Unlock()
	if s.eventBus != nil {
		s.eventBus.EmitUpdateDownloadProgress(state)
	}
}

// classifyUpdateError 包装更新检查错误，附加可识别前缀供前端区分展示。
func classifyUpdateError(err error) error {
	msg := err.Error()
	if strings.Contains(msg, "HTTP 429") || strings.Contains(msg, "HTTP 403") {
		return fmt.Errorf("[rate_limited] %w", err)
	}
	if strings.Contains(msg, "HTTP 4") || strings.Contains(msg, "HTTP 5") {
		return fmt.Errorf("[server_error] %w", err)
	}
	return fmt.Errorf("[network_error] %w", err)
}

// startUpdatePoller 启动后台定时更新检查。间隔默认 6 小时。
func (s *StudioService) startUpdatePoller(ctx context.Context) {
	s.backgroundWG.Add(1)
	go func() {
		defer s.backgroundWG.Done()
		ticker := time.NewTicker(6 * time.Hour)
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
				result, err := s.CheckForUpdate()
				if err != nil || result == nil || !result.HasUpdate {
					continue
				}
				// 事件已在 CheckForUpdate 中广播，无需额外处理
			}
		}
	}()
}
