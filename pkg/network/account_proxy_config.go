package network

import (
	"errors"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func NormalizeAccountProxyConfig(raw *model.AccountProxyConfig, gatewayPort int) (*model.AccountProxyConfig, error) {
	if raw == nil || !raw.Enabled {
		return nil, nil
	}
	proto := model.OutboundProxyProtocol(strings.ToLower(strings.TrimSpace(string(raw.Protocol))))
	if proto != model.OutboundProxyProtocolHTTP && proto != model.OutboundProxyProtocolSOCKS5 {
		return nil, errors.New("不支持的代理协议，仅支持 HTTP 或 SOCKS5")
	}
	host := strings.TrimSpace(raw.Host)
	if host == "" || strings.Contains(host, "://") || strings.Contains(host, "/") {
		return nil, errors.New("代理主机格式无效，请仅填写主机名或 IP")
	}
	if !model.ValidTCPPort(raw.Port) {
		return nil, errors.New("代理端口需在 1~65535 之间")
	}
	if IsSelfProxyEndpoint(host, raw.Port, gatewayPort) {
		return nil, errors.New("账号专属代理不能指向 Studio 本地监听端口")
	}
	out := &model.AccountProxyConfig{
		Enabled:  true,
		Protocol: proto,
		Host:     host,
		Port:     raw.Port,
	}
	if raw.Username != nil {
		if user := strings.TrimSpace(*raw.Username); user != "" {
			out.Username = &user
			if raw.Password != nil && *raw.Password != "" {
				pass := *raw.Password
				out.Password = &pass
			}
		}
	}
	return out, nil
}
