package service

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/assistance"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
)

// NotifyActivityLogged 在活动日志落库后唤醒 HUD 即时推送通道。
func NotifyActivityLogged(s *StudioService, record *model.ActivityLog) {
	hud.NotifyActivityLogged(s.hudDeps(), record)
}

func (s *StudioService) composer() *hud.Bridge {
	if s != nil && s.composerSvc != nil {
		return s.composerSvc
	}
	return s.buildComposerBridge()
}

func (s *StudioService) buildComposerBridge() *hud.Bridge {
	b := &hud.Bridge{
		Deps: s.hudDeps(), UpdateConfig: s.updateConfig,
		OctopusMode: s.octopusTheme.Mode,
		ResolvePet:  s.octopusTheme.Resolve,
		ThemeLocale: func() string { return s.themeManager().EffectiveHostLocale() },
		SelectModel: func(cfg model.AppConfig, id string) (model.TitleModelOption, error) {
			return s.assist().SelectPrompt(cfg, id)
		},
		Predict: func(ctx context.Context, conversationID string, sinceMs int64) (string, bool) {
			return s.assist().PredictPrompt(assistance.WithHost(ctx, model.HostTypeApp), conversationID, sinceMs)
		},
		Optimize: func(ctx context.Context, h model.HostType, req model.PromptOptimizeRequest) (*model.PromptOptimizeResult, error) {
			return s.assist().OptimizePrompt(assistance.WithHost(ctx, h), req)
		},
	}
	if s.eventBus != nil {
		b.OnStatuses = func(statuses []model.HostCDPStatus) {
			if hook := s.desktopHostBridge().SyncSessionBroadcaster; hook != nil {
				hook()
			}
			s.eventBus.EmitHostCDPStatusChanged(statuses)
		}
	}
	return b
}

// GetHostCDPStatus 探测并返回 App / IDE / VS Code 三端宿主的 CDP 调试与注入状态。
func (s *StudioService) GetHostCDPStatus() ([]model.HostCDPStatus, error) {
	return s.composer().GetHostCDPStatus()
}

// EnableHostCDPDebug 为 IDE / VS Code 宿主安全写入 argv.json 远程调试配置。
func (s *StudioService) EnableHostCDPDebug(hostType string) error {
	return s.composer().EnableHostCDPDebug(hostType)
}

// InjectHostComposer 启动对指定宿主（空串或 "all" 表示全部就绪宿主）的 CDP Composer HUD 热注入。
func (s *StudioService) InjectHostComposer(hostType string) error {
	return s.composer().InjectHostComposer(hostType)
}

// StopHostComposer 停止指定宿主（空串或 "all" 表示全部宿主）的 CDP Composer HUD 注入并清理 DOM。
func (s *StudioService) StopHostComposer(hostType string) error {
	return s.composer().StopHostComposer(hostType)
}

// GetComposerConfig 返回标准化后的宿主 Composer HUD 与提示词优化配置。
func (s *StudioService) GetComposerConfig() (model.ComposerHUDConfig, error) {
	return s.composer().GetComposerConfig()
}

// SaveComposerConfig 校验、持久化并广播宿主 Composer HUD 配置。
func (s *StudioService) SaveComposerConfig(cfg model.ComposerHUDConfig) error {
	return s.composer().SaveComposerConfig(cfg)
}

// GetActiveComposerPet 返回当前 Antigravity App 生效主题的宠物支持状态与实时预览快照。
func (s *StudioService) GetActiveComposerPet() model.HostComposerPetPreview {
	return s.octopusTheme.PreviewWithConfig(s.paths, s.configStore)
}
