package updatemgr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/update"
)

// EventEmitter 接收更新状态与可升级版本通知（解耦 pkg/service.EventBus）。
type EventEmitter interface {
	EmitUpdateDownloadProgress(state model.UpdateDownloadState)
	EmitUpdateAvailable(result model.UpdateCheckResult)
}

// Manager 独立管理应用自动更新检查、下载状态机与安装产物验证，
// 拥有独立互斥锁与 WaitGroup，彻底与 StudioService 主锁及生命周期锁隔离。
type Manager struct {
	mu                  sync.RWMutex
	wg                  sync.WaitGroup
	closed              bool
	installing          bool
	checker             *update.Checker
	checkerTransport    http.RoundTripper
	downloader          *update.Downloader
	downloaderTransport http.RoundTripper
	release             *model.ReleaseInfo
	asset               *model.ReleaseAsset
	cancel              context.CancelFunc
	downloadSeq         uint64
	artifact            *model.DownloadedUpdateArtifact
	downloadState       model.UpdateDownloadState
	pendingOpenDialog   bool
}

func NewManager(transport http.RoundTripper) *Manager {
	return &Manager{
		checker:             update.NewCheckerWithTransport(transport),
		checkerTransport:    transport,
		downloader:          update.NewDownloaderWithTransport("", transport),
		downloaderTransport: transport,
		downloadState:       model.UpdateDownloadState{Status: "idle"},
	}
}

func (m *Manager) EnsureChecker(transport http.RoundTripper) *update.Checker {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.checker == nil || (transport != nil && m.checkerTransport != transport) {
		m.checker = update.NewCheckerWithTransport(transport)
		m.checkerTransport = transport
	}
	return m.checker
}

func isIgnoredRelease(release *model.ReleaseInfo, ignoredVersion *string) bool {
	return release != nil && ignoredVersion != nil && release.CleanVersion() == strings.TrimSpace(*ignoredVersion)
}

func (m *Manager) CheckForUpdate(
	ctx context.Context,
	transport http.RoundTripper,
	ignoredVersion func() *string,
	saveTimestamp func(ts int64) error,
	eventBus EventEmitter,
) (*model.UpdateCheckResult, error) {
	checker := m.EnsureChecker(transport)
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	release, err := checker.Check(checkCtx, model.AppVersion, "")
	if err != nil {
		return nil, classifyUpdateError(err)
	}
	result := update.BuildResult(release, model.AppVersion)

	if saveTimestamp != nil {
		if err := saveTimestamp(time.Now().UnixMilli()); err != nil {
			return nil, err
		}
	}

	var prevCancel context.CancelFunc
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, context.Canceled
	}
	// 查询期间用户可能忽略了当前版本。提交时只读取配置快照，不在锁内执行网络或落盘操作。
	if ignoredVersion != nil && isIgnoredRelease(release, ignoredVersion()) {
		release = nil
		result = update.BuildResult(nil, model.AppVersion)
	}
	prevVersion := ""
	if m.release != nil {
		prevVersion = m.release.CleanVersion()
	}
	nextVersion := ""
	if release != nil {
		nextVersion = release.CleanVersion()
	}
	m.release = release
	m.asset = update.ResolvePlatformAsset(release, runtime.GOOS, runtime.GOARCH)
	resetDownload := !result.HasUpdate || (prevVersion != "" && prevVersion != nextVersion)
	if resetDownload {
		prevCancel = m.resetDownloadLocked()
		m.installing = false
		m.artifact = nil
	}
	m.mu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}

	if resetDownload && eventBus != nil {
		eventBus.EmitUpdateDownloadProgress(model.UpdateDownloadState{Status: "idle"})
	}
	if result.HasUpdate && eventBus != nil {
		eventBus.EmitUpdateAvailable(*result)
	}
	return result, nil
}

func (m *Manager) DownloadState() model.UpdateDownloadState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.downloadState
}

func (m *Manager) Snapshot(ignoredVersion *string) model.UpdateSnapshot {
	m.mu.RLock()
	release := m.release
	downloadState := m.downloadState
	m.mu.RUnlock()

	if downloadState.Status == "" {
		downloadState.Status = "idle"
	}
	if isIgnoredRelease(release, ignoredVersion) {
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

func (m *Manager) MarkPendingOpenDialog() {
	m.mu.Lock()
	m.pendingOpenDialog = true
	m.mu.Unlock()
}

func (m *Manager) ConsumePendingOpenDialog() bool {
	m.mu.Lock()
	pending := m.pendingOpenDialog
	m.pendingOpenDialog = false
	m.mu.Unlock()
	return pending
}

func (m *Manager) StartDownload(
	parentCtx context.Context,
	transport http.RoundTripper,
	version string,
	eventBus EventEmitter,
) error {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return errors.New("服务已关闭")
	}
	if m.downloader == nil || (transport != nil && m.downloaderTransport != transport) {
		m.downloader = update.NewDownloaderWithTransport("", transport)
		m.downloaderTransport = transport
	}
	downloader := m.downloader
	release := m.release
	asset := m.asset
	if m.installing {
		m.mu.Unlock()
		return errors.New("正在准备安装，请稍候")
	}
	if m.cancel != nil {
		m.mu.Unlock()
		return errors.New("更新包正在下载")
	}
	if release == nil || asset == nil {
		m.mu.Unlock()
		return errors.New("未找到可下载的更新包，请先检查更新")
	}
	cleanReqVersion := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(version), "v"), "V")
	if cleanReqVersion != "" && release.CleanVersion() != cleanReqVersion {
		m.mu.Unlock()
		return errors.New("更新版本已变化，请重新检查更新")
	}
	ctx, cancel := context.WithCancel(parentCtx)
	m.downloadSeq++
	seq := m.downloadSeq
	m.cancel = cancel
	m.artifact = nil
	// 初始 progress_ratio = -1 标志“正在连接与校验清单”，收到首个字节后切换为真实百分比。
	initialState := model.UpdateDownloadState{
		Status:        "downloading",
		TotalBytes:    asset.SizeBytes,
		ProgressRatio: -1,
	}
	m.downloadState = initialState
	m.wg.Add(1)
	m.mu.Unlock()

	if eventBus != nil {
		eventBus.EmitUpdateDownloadProgress(initialState)
	}

	go func() {
		defer m.wg.Done()
		defer cancel()
		var fromCache bool
		artifact, err := downloader.Download(ctx, release, *asset, func(progress model.UpdateDownloadProgress) {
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
			state := model.UpdateDownloadState{Status: "failed", Error: err.Error()}
			if errors.Is(err, context.Canceled) {
				state = model.UpdateDownloadState{Status: "idle"}
			}
			m.finishDownloadFailed(seq, state, eventBus)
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
		if asset != nil {
			downloader.CleanOldUpdateFiles(asset.Name)
		}
		if eventBus != nil {
			eventBus.EmitUpdateDownloadProgress(state)
		}
	}()
	return nil
}

func (m *Manager) setDownloadStateIfSeq(seq uint64, state model.UpdateDownloadState, eventBus EventEmitter) {
	m.publishDownloadState(seq, state, eventBus, false)
}

func (m *Manager) finishDownloadFailed(seq uint64, state model.UpdateDownloadState, eventBus EventEmitter) {
	m.publishDownloadState(seq, state, eventBus, true)
}

func (m *Manager) publishDownloadState(seq uint64, state model.UpdateDownloadState, eventBus EventEmitter, clearCancel bool) {
	m.mu.Lock()
	if m.downloadSeq != seq {
		m.mu.Unlock()
		return
	}
	if clearCancel {
		m.cancel = nil
	}
	m.downloadState = state
	m.mu.Unlock()
	if eventBus != nil {
		eventBus.EmitUpdateDownloadProgress(state)
	}
}

func (m *Manager) finishDownloadCompleted(seq uint64, artifact *model.DownloadedUpdateArtifact, state model.UpdateDownloadState) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.downloadSeq != seq {
		return false
	}
	m.cancel = nil
	m.artifact = artifact
	m.downloadState = state
	return true
}

// resetDownloadLocked 使旧下载的进度回调失效。取消函数交给调用方在释放锁后执行。
func (m *Manager) resetDownloadLocked() context.CancelFunc {
	cancel := m.cancel
	m.cancel = nil
	m.downloadSeq++
	m.downloadState = model.UpdateDownloadState{Status: "idle"}
	return cancel
}

func (m *Manager) CancelDownload(eventBus EventEmitter) {
	m.mu.Lock()
	cancel := m.resetDownloadLocked()
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if eventBus != nil {
		eventBus.EmitUpdateDownloadProgress(model.UpdateDownloadState{Status: "idle"})
	}
}

func (m *Manager) invalidateCorruptedArtifact(expectedPath string, verifyErr error, eventBus EventEmitter) {
	state := model.UpdateDownloadState{
		Status: "failed",
		Error:  fmt.Sprintf("安装包已失效，请重新下载（%v）", verifyErr),
	}
	m.mu.Lock()
	if m.artifact == nil || m.artifact.FilePath != expectedPath {
		m.mu.Unlock()
		return
	}
	m.artifact = nil
	m.downloadState = state
	m.mu.Unlock()
	if eventBus != nil {
		eventBus.EmitUpdateDownloadProgress(state)
	}
}

func (m *Manager) Install(eventBus EventEmitter) error {
	m.mu.Lock()
	if m.installing {
		m.mu.Unlock()
		return errors.New("正在打开安装器，请稍候")
	}
	artifact := m.artifact
	if artifact == nil || artifact.FilePath == "" {
		m.mu.Unlock()
		return errors.New("更新包尚未下载完成")
	}
	m.installing = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.installing = false
		m.mu.Unlock()
	}()

	if err := update.VerifyDownloadedArtifact(*artifact); err != nil {
		m.invalidateCorruptedArtifact(artifact.FilePath, err, eventBus)
		return err
	}
	return update.LaunchInstaller(artifact.FilePath)
}

func (m *Manager) AutoInstall(eventBus EventEmitter) error {
	m.mu.Lock()
	if m.installing {
		m.mu.Unlock()
		return errors.New("正在准备安装，请稍候")
	}
	artifact := m.artifact
	asset := m.asset
	if artifact == nil || artifact.FilePath == "" {
		m.mu.Unlock()
		return errors.New("更新包尚未下载完成")
	}
	if asset == nil || !update.CanAutoInstall(asset.Name) {
		m.mu.Unlock()
		return errors.New("当前平台不支持自动安装")
	}
	m.installing = true
	m.mu.Unlock()

	if err := update.VerifyDownloadedArtifact(*artifact); err != nil {
		m.mu.Lock()
		m.installing = false
		m.mu.Unlock()
		m.invalidateCorruptedArtifact(artifact.FilePath, err, eventBus)
		return err
	}
	if err := update.AutoInstall(artifact.FilePath); err != nil {
		m.mu.Lock()
		m.installing = false
		m.mu.Unlock()
		return err
	}
	return nil
}

func (m *Manager) ArtifactPath() (string, error) {
	m.mu.RLock()
	artifact := m.artifact
	m.mu.RUnlock()
	if artifact == nil || artifact.FilePath == "" {
		return "", errors.New("更新包尚未下载完成")
	}
	return artifact.FilePath, nil
}

func (m *Manager) ResetForIgnoredVersion(version string, eventBus EventEmitter) {
	m.mu.Lock()
	if m.release != nil && !isIgnoredRelease(m.release, &version) {
		m.mu.Unlock()
		return
	}
	cancel := m.resetDownloadLocked()
	m.installing = false
	m.release = nil
	m.asset = nil
	m.artifact = nil
	m.pendingOpenDialog = false
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if eventBus != nil {
		eventBus.EmitUpdateAvailable(model.UpdateCheckResult{
			HasUpdate:      false,
			CurrentVersion: model.AppVersion,
		})
		eventBus.EmitUpdateDownloadProgress(model.UpdateDownloadState{Status: "idle"})
	}
}

func (m *Manager) Close(eventBus EventEmitter) {
	m.mu.Lock()
	m.closed = true
	m.installing = false
	cancel := m.resetDownloadLocked()
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if eventBus != nil {
		eventBus.EmitUpdateDownloadProgress(model.UpdateDownloadState{Status: "idle"})
	}
	m.wg.Wait()
}

func artifactSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// Wait 等待所有后台更新任务协程结束。
func (m *Manager) Wait() {
	if m != nil {
		m.wg.Wait()
	}
}

// CheckerTransport 返回当前检查器绑定的传输层。
func (m *Manager) CheckerTransport() http.RoundTripper {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.checkerTransport
}

// TestManagerOptions 构造供跨包测试使用的 Manager 预设状态。
type TestManagerOptions struct {
	Downloader    *update.Downloader
	Release       *model.ReleaseInfo
	Asset         *model.ReleaseAsset
	Artifact      *model.DownloadedUpdateArtifact
	DownloadState model.UpdateDownloadState
	Cancel        context.CancelFunc
}

// NewTestManager 创建预设状态的更新管理器，仅用于服务层单元测试。
func NewTestManager(opts TestManagerOptions) *Manager {
	return &Manager{
		downloader:    opts.Downloader,
		release:       opts.Release,
		asset:         opts.Asset,
		artifact:      opts.Artifact,
		downloadState: opts.DownloadState,
		cancel:        opts.Cancel,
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
