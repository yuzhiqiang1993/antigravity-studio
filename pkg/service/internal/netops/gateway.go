package netops

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

// RestartProxy 切换网关监听并持久化实际端口，失败时保留原监听和配置。
func (s *Service) RestartProxy(desiredPort int) (int, error) {
	newPort, err := s.Proxy.RebindPort(desiredPort, func(port int) error {
		if s.Config.ReadOnlySnapshot().GoProxyPort == port {
			return nil
		}
		_, err := s.UpdateConfig(func(cfg *model.AppConfig) error {
			cfg.GoProxyPort = port
			return nil
		})
		return err
	})
	if s.EmitProxyStatus != nil {
		errMsg := ""
		if err != nil {
			errMsg = err.Error()
		}
		s.EmitProxyStatus(model.ProxyStatusEvent{
			IsRunning: s.Proxy.IsRunning(),
			Port:      s.Proxy.GetActualPort(),
			Error:     errMsg,
		})
	}
	return newPort, err
}
