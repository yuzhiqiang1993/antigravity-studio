package updatemgr

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Service 将更新状态机与当前出站连接池、持久化和窗口回调绑定。
type Service struct {
	Manager       *Manager
	Tasks         *lifecycle.Group
	Clients       *network.Registry
	Config        *store.ConfigStore
	UpdateConfig  func(func(*model.AppConfig) error) (model.AppConfig, error)
	Events        EventEmitter
	OpenDialog    func()
	ShowWindow    func()
	Quit          func()
	Reveal        func(string) error
	NotifyDesktop func(string)
}

func Transport(clientRegistry *network.Registry) http.RoundTripper {
	if clientRegistry != nil {
		return clientRegistry.GlobalTransport()
	}
	return nil
}

func (s *Service) ignoredUpdateVersion() *string {
	if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
		return cfg.IgnoredVersion
	}
	return nil
}

// CheckForUpdate 检查是否有可用新版本。
//
// 拉取静态 release 元数据比对 SemVer；结果写回 last_check_update_timestamp 并广播事件。
func (s *Service) CheckForUpdate() (*model.UpdateCheckResult, error) {
	result, err := s.Manager.CheckForUpdate(
		s.Tasks.OperationContext(),
		Transport(s.Clients),
		s.ignoredUpdateVersion,
		func(ts int64) error {
			_, err := s.UpdateConfig(func(cfg *model.AppConfig) error {
				cfg.LastCheckUpdateTimestamp = ts
				return nil
			})
			return err
		},
		s.Events,
	)
	if err != nil {
		return nil, err
	}
	s.handlePostCheck(result)
	return result, nil
}

// GetUpdateDownloadState 返回当前下载状态快照。
func (s *Service) GetUpdateDownloadState() model.UpdateDownloadState {
	return s.Manager.DownloadState()
}

// GetUpdateSnapshot 返回后端当前缓存的更新检查结果与下载状态（纯只读，无网络请求，不消费待开窗标志）。
func (s *Service) GetUpdateSnapshot() model.UpdateSnapshot {
	return s.Manager.Snapshot(s.ignoredUpdateVersion())
}

// ConsumePendingUpdateDialog 消费并返回是否存在待打开的更新弹窗请求（仅由主窗口调用，托盘不调用）。
func (s *Service) ConsumePendingUpdateDialog() bool {
	return s.Manager.ConsumePendingOpenDialog()
}

// OpenUpdateDialog 呼出主窗口并引导直接打开更新详情弹窗。
// 同步设置 pendingOpenDialog 以兼容轻量模式下主窗口 WebView 销毁后重建的场景。
func (s *Service) OpenUpdateDialog() {
	s.Manager.MarkPendingOpenDialog()
	s.ShowWindow()
	if s.OpenDialog != nil {
		s.OpenDialog()
	}
}

// StartUpdateDownload 下载当前 release 的当前平台安装包。
//
// 后端只信任 CheckForUpdate 缓存的 release/asset；前端仅提供版本号用于复核，
// 不允许直接传 URL，避免把安装器变成任意文件下载入口。
func (s *Service) StartUpdateDownload(version string) error {
	closed, parentCtx := s.Tasks.IsClosedAndContext()
	if closed {
		return errors.New("服务已关闭")
	}
	return s.Manager.StartDownload(parentCtx, Transport(s.Clients), version, s.Events)
}

// CancelUpdateDownload 取消进行中的下载并回到 idle。
func (s *Service) CancelUpdateDownload() {
	s.Manager.CancelDownload(s.Events)
}

// InstallUpdate 启动已下载并校验过的安装包。
func (s *Service) InstallUpdate() error {
	return s.Manager.Install(s.Events)
}

// QuitAfterUpdate 退出应用；安装器已在 InstallUpdate 中启动。
func (s *Service) QuitAfterUpdate() {
	// 短暂异步触发退出，避免 RPC 尚未回写响应即中止事件循环导致前端误报失败。
	const quitDelay = 120 * time.Millisecond
	time.AfterFunc(quitDelay, s.Quit)
}

// AutoInstallUpdate 自动覆盖安装并重启应用。
func (s *Service) AutoInstallUpdate() error {
	if err := s.Manager.AutoInstall(s.Events); err != nil {
		return err
	}
	// 短暂异步触发退出，确保前端收到成功响应并锁定界面后再平滑退出交接脚本。
	s.QuitAfterUpdate()
	return nil
}

// ShowUpdateInFolder 在文件管理器中定位已下载的安装包。
func (s *Service) ShowUpdateInFolder() error {
	filePath, err := s.Manager.ArtifactPath()
	if err != nil {
		return err
	}
	return s.Reveal(filePath)
}

// IgnoreUpdateVersion 持久化忽略版本；命中强制/建议升级策略时拒绝忽略。
func (s *Service) IgnoreUpdateVersion(version string) error {
	version = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(version, "v"), "V"))
	if version == "" {
		return errors.New("版本号不能为空")
	}
	if !s.Manager.CanIgnoreVersion(version) {
		return errors.New("当前版本属于必须或建议更新范围，无法忽略")
	}
	if _, err := s.UpdateConfig(func(cfg *model.AppConfig) error {
		cfg.IgnoredVersion = &version
		return nil
	}); err != nil {
		return err
	}
	s.Manager.ResetForIgnoredVersion(version, s.Events)
	return nil
}

// ClearIgnoredVersion 清除已忽略的版本，下次检查更新时重新提示。
func (s *Service) ClearIgnoredVersion() error {
	_, err := s.UpdateConfig(func(cfg *model.AppConfig) error {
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

// StartPoller 启动后台定时更新检查。间隔默认 2 小时。
func (s *Service) StartPoller(ctx context.Context) {
	s.Tasks.GoTracked(func() {
		ticker := time.NewTicker(backgroundUpdateCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cfg := s.Config.ReadOnlySnapshot()
				if cfg == nil || !cfg.AutoCheckUpdate {
					continue
				}
				if cfg.LastCheckUpdateTimestamp > 0 &&
					time.Since(time.UnixMilli(cfg.LastCheckUpdateTimestamp)) < backgroundUpdateMinGap {
					continue
				}
				_, _ = s.CheckForUpdate()
			}
		}
	})
}
