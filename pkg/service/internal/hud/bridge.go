package hud

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Bridge 将宿主注入、状态通知和页面请求限制在同一 HUD 实例内。
type Bridge struct {
	*Deps
	OnStatuses   func([]model.HostCDPStatus)
	OctopusMode  func(*store.AppDataPaths) string
	ResolvePet   func(*store.AppDataPaths, string) *model.ActiveComposerPet
	ThemeLocale  func() string
	UpdateConfig func(func(*model.AppConfig) error) (model.AppConfig, error)
	SelectModel  func(model.AppConfig, string) (model.TitleModelOption, error)
	Optimize     func(context.Context, model.HostType, model.PromptOptimizeRequest) (*model.PromptOptimizeResult, error)
	Predict      func(ctx context.Context, conversationID string, sinceMs int64) (string, bool)
}

const (
	statusTimeout              = 8 * time.Second
	injectTimeout              = 15 * time.Second
	autoInjectTimeout          = 12 * time.Second
	refreshStatusTimeout       = 4 * time.Second
	autoInjectStartupDelay     = 1500 * time.Millisecond
	AutoInjectInterval         = 5 * time.Second
	hudBridgeActionGetMetrics  = "get_metrics"
	hudBridgeActionOptimize    = "optimize_prompt"
	hudBridgeActionFileInspect = "file_action_inspect"
	hudBridgeActionFileRun     = "file_action_run"
	hudBridgeActionSaveDisplay = "save_display_prefs"
)

// GetHostCDPStatus 探测并返回 App / IDE / VS Code 三端宿主的 CDP 调试与注入状态。
func (s *Bridge) GetHostCDPStatus() ([]model.HostCDPStatus, error) {
	if s.CDPManager == nil {
		return []model.HostCDPStatus{}, errors.New("CDP 管理器未初始化")
	}
	s.syncPaths()

	ctx, cancel := context.WithTimeout(s.operationContext(), statusTimeout)
	defer cancel()

	statuses, err := s.CDPManager.ProbeAllHosts(ctx)
	if err != nil {
		return nil, err
	}
	if statuses == nil {
		return []model.HostCDPStatus{}, nil
	}
	return statuses, nil
}

// EnableHostCDPDebug 为 IDE / VS Code 宿主安全写入 argv.json 远程调试配置。
func (s *Bridge) EnableHostCDPDebug(hostType string) error {
	if s.CDPManager == nil {
		return errors.New("CDP 管理器未初始化")
	}
	ht, ok := host.NormalizeCDPHostType(model.HostType(hostType))
	if !ok {
		return fmt.Errorf("不支持的宿主类型 %q，仅支持 app / ide / extension(vscode)", hostType)
	}
	s.syncPaths()

	if err := s.CDPManager.EnableHostDebug(ht); err != nil {
		return err
	}
	s.emitStatusChanged(s.operationContext())
	return nil
}

// InjectHostComposer 启动对指定宿主（空串或 "all" 表示全部就绪宿主）的 CDP Composer HUD 热注入。
func (s *Bridge) InjectHostComposer(hostType string) error {
	if s.CDPManager == nil {
		return errors.New("CDP 管理器未初始化")
	}
	target, err := normalizeCDPOperationTarget(hostType)
	if err != nil {
		return err
	}
	s.syncPaths()

	ctx, cancel := context.WithTimeout(s.operationContext(), injectTimeout)
	defer cancel()

	err = s.CDPManager.StartInjection(ctx, target)
	s.emitStatusChanged(s.operationContext())
	if err != nil {
		return err
	}
	s.HUD.EnqueuePush(s.CDPManager, "")
	return nil
}

// StopHostComposer 停止指定宿主（空串或 "all" 表示全部宿主）的 CDP Composer HUD 注入并清理 DOM。
func (s *Bridge) StopHostComposer(hostType string) error {
	if s.CDPManager == nil {
		return errors.New("CDP 管理器未初始化")
	}
	target, err := normalizeCDPOperationTarget(hostType)
	if err != nil {
		return err
	}
	if err := s.CDPManager.StopInjection(target); err != nil {
		return err
	}
	s.emitStatusChanged(s.operationContext())
	return nil
}

// GetComposerConfig 返回标准化后的宿主 Composer HUD 与提示词优化配置。
func (s *Bridge) GetComposerConfig() (model.ComposerHUDConfig, error) {
	if s.ConfigStore == nil {
		return model.NormalizeComposerHUDConfig(model.ComposerHUDConfig{}), nil
	}
	return model.NormalizeComposerHUDConfig(s.ConfigStore.GetComposerConfig()), nil
}

// SaveComposerConfig 校验、持久化并广播宿主 Composer HUD 配置。
func (s *Bridge) SaveComposerConfig(cfg model.ComposerHUDConfig) error {
	if s.ConfigStore == nil {
		return errors.New("配置存储未初始化")
	}
	normalized := model.NormalizeComposerHUDConfig(cfg)
	current := *s.ConfigStore.ReadOnlySnapshot()
	// 只校验新选择；旧型号下架不能阻止用户单独关闭 HUD。
	if normalized.OptimizeModel != "" && normalized.OptimizeModel != current.ComposerHUD.OptimizeModel {
		if _, err := s.SelectModel(current, normalized.OptimizeModel); err != nil {
			return err
		}
	}
	if normalized.PredictionModel != "" && normalized.PredictionModel != current.ComposerHUD.PredictionModel {
		if _, err := s.SelectModel(current, normalized.PredictionModel); err != nil {
			return err
		}
	}
	if _, err := s.UpdateConfig(func(draft *model.AppConfig) error {
		draft.ComposerHUD = normalized
		return nil
	}); err != nil {
		return err
	}
	s.HUD.EnqueuePush(s.CDPManager, "")
	return nil
}

func (s *Bridge) syncPaths() {
	if cfg := s.ConfigStore.ReadOnlySnapshot(); cfg != nil {
		if s.HostManager != nil {
			s.HostManager.SetCustomPaths(cfg.CustomHostPaths)
		}
		s.CDPManager.SetCustomPaths(cfg.CustomHostPaths)
	}
}

func (s *Bridge) StartAutoInject(ctx context.Context) {
	if s == nil || s.CDPManager == nil || s.ConfigStore == nil {
		return
	}
	s.HUD.EnsureChannels()
	wakeCh := s.HUD.AutoWakeCh()
	s.GoTracked(func() {
		startupPending := true
		var timer *time.Timer
		defer func() {
			if timer != nil {
				timer.Stop()
			}
		}()
		for {
			autoEnabled := model.NormalizeComposerHUDConfig(s.ConfigStore.GetComposerConfig()).AutoInject
			var timerCh <-chan time.Time
			if autoEnabled {
				delay := AutoInjectInterval
				if startupPending {
					delay = autoInjectStartupDelay
				}
				if timer == nil {
					timer = time.NewTimer(delay)
				} else {
					timer.Reset(delay)
				}
				timerCh = timer.C
			} else if timer != nil {
				timer.Stop()
			}
			startupPending = false

			select {
			case <-ctx.Done():
				return
			case <-wakeCh:
			case <-timerCh:
			}
			if ctx.Err() != nil {
				return
			}
			if !model.NormalizeComposerHUDConfig(s.ConfigStore.GetComposerConfig()).AutoInject {
				continue
			}
			s.syncPaths()
			injectCtx, cancel := context.WithTimeout(ctx, autoInjectTimeout)
			started, statuses, err := s.CDPManager.ReconcileAutoInjectionWithStatus(injectCtx)
			cancel()
			if err != nil && len(statuses) == 0 {
				s.emitStatusChanged(ctx)
			} else if len(statuses) > 0 {
				s.PublishStatuses(statuses, false)
			}
			if started {
				s.HUD.EnqueuePush(s.CDPManager, "")
			}
		}
	})
}

func (s *Bridge) emitStatusChanged(ctx context.Context) {
	if s == nil || s.CDPManager == nil || s.OnStatuses == nil {
		return
	}
	if ctx == nil {
		ctx = s.operationContext()
	}
	probeCtx, cancel := context.WithTimeout(ctx, refreshStatusTimeout)
	defer cancel()

	statuses, err := s.CDPManager.ProbeAllHosts(probeCtx)
	if err != nil {
		return
	}
	s.PublishStatuses(statuses, true)
}

func (s *Bridge) PublishStatuses(statuses []model.HostCDPStatus, force bool) bool {
	if s == nil || s.OnStatuses == nil || !s.HUD.ShouldPublishCDPStatuses(statuses, force) {
		return false
	}
	s.OnStatuses(statuses)
	return true
}

func normalizeCDPOperationTarget(raw string) (model.HostType, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		return model.HostType("all"), nil
	}
	ht, ok := host.NormalizeCDPHostType(model.HostType(trimmed))
	if !ok {
		return "", fmt.Errorf("不支持的宿主类型 %q，仅支持 all / app / ide / extension(vscode)", raw)
	}
	return ht, nil
}
