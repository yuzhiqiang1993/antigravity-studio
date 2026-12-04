package service

import (
	"errors"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// GetHostExperimentsStatus 返回本地网关对宿主实验接口的拦截统计与当前覆写配置摘要。
func (s *StudioService) GetHostExperimentsStatus() model.HostExperimentsStatus {
	if s.proxyServer != nil {
		return s.proxyServer.HostExperimentsStatus()
	}
	var status model.HostExperimentsStatus
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			status.Enabled = snap.HostExperiments.Enabled
			status.ActiveOverrideCount = len(snap.HostExperiments.Overrides)
		}
	}
	return status
}

// SaveHostExperimentsConfig 校验并原子保存宿主实验标志覆写配置。
func (s *StudioService) SaveHostExperimentsConfig(cfg model.HostExperimentsConfig) error {
	if s.configStore == nil {
		return errors.New("配置存储未初始化")
	}
	normalized, err := model.NormalizeHostExperimentsConfig(cfg)
	if err != nil {
		return err
	}
	if _, err := s.updateConfig(func(draft *model.AppConfig) error {
		draft.HostExperiments = normalized
		return nil
	}); err != nil {
		return err
	}
	return nil
}
