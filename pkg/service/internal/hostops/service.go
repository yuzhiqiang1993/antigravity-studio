package hostops

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/catalogmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
)

// Service 协调宿主发现、接管与恢复，以及启动前验证。
type Service struct {
	*hostroute.Environment
	Processes              *host.ProcessManager
	Routes                 *hostroute.RuntimeRouteTracker
	Ownership              *ownership.HostOwnershipStore
	HUD                    *hud.Coordinator
	CDP                    *cdp.CDPManager
	Proxy                  *proxy.Server
	Catalog                *catalogmgr.Service
	Probe                  func() network.OutboundProbe
	GatewayPort            func() int
	Emit                   func(model.HostStatusEvent)
	UpdateConfig           func(func(*model.AppConfig) error) (model.AppConfig, error)
	OnHostExperimentsSaved func()
}
