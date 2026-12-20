package hostops

import (
	"errors"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// GetHostExperimentsStatus 返回本地网关对宿主实验接口的拦截统计与当前覆写配置摘要。
func (s *Service) GetHostExperimentsStatus() model.HostExperimentsStatus {
	if s.Proxy != nil {
		return s.Proxy.HostExperimentsStatus()
	}
	var status model.HostExperimentsStatus
	if s.Config != nil {
		if snap := s.Config.ReadOnlySnapshot(); snap != nil {
			status = status.WithExperimentConfig(snap.HostExperiments)
		}
	}
	return status
}

// SaveHostExperimentsConfig 校验并原子保存宿主实验标志覆写配置。
func (s *Service) SaveHostExperimentsConfig(cfg model.HostExperimentsConfig) error {
	if s.Config == nil {
		return errors.New("配置存储未初始化")
	}
	normalized, err := model.NormalizeHostExperimentsConfig(cfg)
	if err != nil {
		return err
	}
	if _, err := s.UpdateConfig(func(draft *model.AppConfig) error {
		draft.HostExperiments = normalized
		return nil
	}); err != nil {
		return err
	}
	if s.OnHostExperimentsSaved != nil {
		s.OnHostExperimentsSaved()
	}
	return nil
}
