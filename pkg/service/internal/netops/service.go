package netops

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Service 以当前实例的账号身份和出站策略执行网络诊断、代理检查及网关换端口。
type Service struct {
	Tasks           *lifecycle.Group
	Accounts        *store.AccountStore
	Config          *store.ConfigStore
	Clients         *network.Registry
	Regions         *network.AntigravityRegionCache
	GatewayPort     func() int
	Proxy           *proxy.Server
	ProxyURL        func() string
	UserAgent       func() string
	UpdateConfig    func(func(*model.AppConfig) error) (model.AppConfig, error)
	Observe         func(model.OutboundProxyConfig, *model.OutboundProxyTestResult)
	AdviceModel     func(string) string
	EmitProxyStatus func(model.ProxyStatusEvent)
}
