package settings

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/assistance"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/desktop"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/pricebook"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/relay"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Service 统一配置提交顺序和提交成功后对网关、托盘与轮询器的通知。
type Service struct {
	Config                  *store.ConfigStore
	Accounts                *store.AccountStore
	Prices                  *pricebook.Coordinator
	Poller                  *quota.QuotaPoller
	CDP                     *cdp.CDPManager
	HUD                     *hud.Coordinator
	Probe                   *catalog.Probe
	Clients                 *network.Registry
	HasGateway              bool
	Relay                   *relay.Coordinator
	Desktop                 func() desktop.Bridge
	Assistance              func() *assistance.Service
	Emit                    func(model.AppConfig)
	OnLanguageChanged       func()
	OnCommunityShareChanged func(bool)
	PruneUsage              func()
}
