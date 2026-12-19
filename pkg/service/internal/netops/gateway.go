package netops

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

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

// LocalProxyBaseURL 返回本地代理的基址（未启动时返回空串）。
func LocalProxyBaseURL(server *proxy.Server) string {
	if server == nil {
		return ""
	}
	port := server.GetActualPort()
	if port <= 0 {
		return ""
	}
	return model.LoopbackHTTPURL(port)
}

// GatewayPort 返回当前网关端口的唯一权威口径。
//
// 优先级：真实监听端口 > 配置端口（go_proxy_port）> 内置默认端口（8321）。
func GatewayPort(server *proxy.Server, config *store.ConfigStore) int {
	if server != nil {
		if port := server.GetActualPort(); port > 0 {
			return port
		}
	}
	if config != nil {
		if port := config.ReadOnlySnapshot().EffectiveGoProxyPort(); port > 0 {
			return port
		}
	}
	return model.DefaultGoProxyPort
}
