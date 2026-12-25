package updatemgr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/update"
)

func isEnforcedUpdate(result *model.UpdateCheckResult) bool {
	if result == nil || !result.HasUpdate {
		return false
	}
	return result.Enforcement == model.UpdateEnforcementRequired ||
		result.Enforcement == model.UpdateEnforcementRecommended
}

func isRequiredUpdate(result *model.UpdateCheckResult) bool {
	return result != nil && result.HasUpdate && result.Enforcement == model.UpdateEnforcementRequired
}

// CanIgnoreVersion 判断给定版本是否允许被用户持久化忽略。
// 当当前活跃更新命中已签名的强制或建议升级策略时，后端硬拒绝忽略。
func (m *Manager) CanIgnoreVersion(version string) bool {
	clean := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(version, "v"), "V"))
	if clean == "" {
		return false
	}
	m.mu.RLock()
	release := m.release
	m.mu.RUnlock()
	if release == nil || release.CleanVersion() != clean {
		return true
	}
	built := update.BuildResult(release, model.AppVersion)
	return !isEnforcedUpdate(built)
}

// ClaimAutoDownload 原子判定并占位是否应对当前版本启动一次后台自动预下载。
func (m *Manager) ClaimAutoDownload(version, enforcement string, autoDownloadPref bool) bool {
	if version == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.installing || m.cancel != nil || m.artifact != nil {
		return false
	}
	if m.release == nil || m.release.CleanVersion() != version || m.asset == nil {
		return false
	}
	if m.autoDownloadAttemptedVersion == version || m.autoDownloadSuppressedVersion == version {
		return false
	}
	allow := enforcement == model.UpdateEnforcementRequired ||
		(autoDownloadPref && update.CanAutoInstall(m.asset.Name))
	if !allow {
		return false
	}
	m.autoDownloadAttemptedVersion = version
	return true
}

// ClaimNotification 原子去重每个版本的桌面系统通知（发现通知与就绪通知各自最多触发 1 次）。
func (m *Manager) ClaimNotification(version string, ready bool) bool {
	if version == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if ready {
		if m.notifiedReadyVersion == version {
			return false
		}
		m.notifiedReadyVersion = version
		return true
	}
	if m.notifiedVersion == version {
		return false
	}
	m.notifiedVersion = version
	return true
}

func (s *Service) handlePostCheck(result *model.UpdateCheckResult) {
	if result == nil || !result.HasUpdate || result.LatestVersion == "" {
		return
	}
	version := result.LatestVersion
	enforcement := result.Enforcement
	if isRequiredUpdate(result) {
		s.Manager.MarkPendingOpenDialog()
		s.emitDesktopUpdateNotice(version, "required")
	}

	autoPref := true
	if s.Config != nil {
		if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
			autoPref = cfg.IsAutoDownloadUpdateEnabled()
		}
	}
	if s.Manager.ClaimAutoDownload(version, enforcement, autoPref) {
		if s.startAutoDownload(version, enforcement != model.UpdateEnforcementRequired) {
			return
		}
	}
	if !isRequiredUpdate(result) {
		s.emitDesktopUpdateNotice(version, "available")
	}
}

func (s *Service) startAutoDownload(version string, silentFailure bool) bool {
	if s.Tasks == nil {
		return false
	}
	closed, parentCtx := s.Tasks.IsClosedAndContext()
	if closed {
		return false
	}
	err := s.Manager.startDownload(parentCtx, Transport(s.Clients), version, s.Events, downloadRunOptions{
		silentFailure: silentFailure,
		onCompleted: func(doneVersion string) {
			s.emitDesktopUpdateNotice(doneVersion, "ready")
		},
		onSilentFailure: func(failedVersion string) {
			s.emitDesktopUpdateNotice(failedVersion, "available")
		},
	})
	return err == nil
}

func (s *Service) emitDesktopUpdateNotice(version, kind string) {
	if s.NotifyDesktop == nil || version == "" {
		return
	}
	ready := kind == "ready"
	if !s.Manager.ClaimNotification(version, ready) {
		return
	}
	isEn := false
	if s.Config != nil {
		if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
			isEn = strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.Language)), "en")
		}
	}
	s.NotifyDesktop(formatUpdateDesktopMessage(version, kind, isEn))
}

func formatUpdateDesktopMessage(version, kind string, isEn bool) string {
	switch kind {
	case "required":
		if isEn {
			return fmt.Sprintf("Update v%s is required. Open Antigravity Studio to upgrade.", version)
		}
		return fmt.Sprintf("需要更新至 v%s 才能继续使用，请打开应用完成升级。", version)
	case "ready":
		if isEn {
			return fmt.Sprintf("Version v%s is downloaded and ready. Restart to update.", version)
		}
		return fmt.Sprintf("新版本 v%s 已下载就绪，重启即可完成升级。", version)
	default:
		if isEn {
			return fmt.Sprintf("New version v%s is available. Open the app to review.", version)
		}
		return fmt.Sprintf("发现新版本 v%s，可打开应用查看更新详情。", version)
	}
}

func (m *Manager) runDownloadWorker(
	ctx context.Context,
	cancel context.CancelFunc,
	seq uint64,
	downloader *update.Downloader,
	release *model.ReleaseInfo,
	asset model.ReleaseAsset,
	eventBus EventEmitter,
	opts downloadRunOptions,
) {
	defer m.wg.Done()
	defer cancel()
	releaseVersion := release.CleanVersion()
	var fromCache bool
	artifact, err := downloader.Download(ctx, release, asset, func(progress model.UpdateDownloadProgress) {
		if progress.Done {
			fromCache = progress.FromCache
			return
		}
		state := model.UpdateDownloadState{
			Status: "downloading", BytesDownloaded: progress.BytesDownloaded,
			TotalBytes: progress.TotalBytes, ProgressRatio: progress.ProgressRatio,
			SpeedBytesPerSec: progress.SpeedBytesPerSec,
		}
		m.setDownloadStateIfSeq(seq, state, eventBus)
	})
	if err != nil {
		canceled := errors.Is(err, context.Canceled)
		state := model.UpdateDownloadState{Status: "failed", Error: err.Error()}
		if canceled || opts.silentFailure {
			state = model.UpdateDownloadState{Status: "idle"}
		}
		m.finishDownloadFailed(seq, state, eventBus)
		if !canceled && opts.silentFailure && opts.onSilentFailure != nil {
			opts.onSilentFailure(releaseVersion)
		}
		return
	}

	size := artifactSize(artifact.FilePath)
	state := model.UpdateDownloadState{
		Status: "completed", BytesDownloaded: size,
		TotalBytes: size, ProgressRatio: 1,
		FilePath: artifact.FilePath, FromCache: fromCache,
	}
	if !m.finishDownloadCompleted(seq, artifact, state) {
		return
	}
	downloader.CleanOldUpdateFiles(asset.Name)
	if eventBus != nil {
		eventBus.EmitUpdateDownloadProgress(state)
	}
	if opts.onCompleted != nil {
		opts.onCompleted(releaseVersion)
	}
}

// classifyUpdateError 包装更新检查错误，附加可识别前缀供前端区分展示。
func classifyUpdateError(err error) error {
	var response *update.MetadataHTTPError
	if errors.As(err, &response) {
		switch response.StatusCode {
		case http.StatusTooManyRequests, http.StatusForbidden:
			return fmt.Errorf("[rate_limited] %w", err)
		}
		if response.StatusCode >= http.StatusBadRequest && response.StatusCode < 600 {
			return fmt.Errorf("[server_error] %w", err)
		}
	}
	return fmt.Errorf("[network_error] %w", err)
}
