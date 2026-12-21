package sessions

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessionstate"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Service 为一次会话目录查询、变更或用量回填提供共享快照、缓存与宿主入口。
type Service struct {
	State                 *sessionstate.SessionCoordinator
	Tasks                 *lifecycle.Group
	Paths                 *store.AppDataPaths
	RootsOverride         []session.Root
	Hosts                 *host.HostManager
	VSCode                *host.VsCodeSessionStorageHelper
	ActivityStore         *store.ActivityStore
	Config                *store.ConfigStore
	Proxy                 *proxy.Server
	Identities            *store.OfficialIdentityRegistry
	Pricing               hud.PricingProvider
	ParentSessionResolver func(string) string
	HUD                   *hud.Deps
	OnDeleteProgress      func(model.SessionDeleteProgress)
}

// ResolveRoots 为会话与 HUD 选择同一组数据根目录，不缓存跨实例路径。
func ResolveRoots(paths *store.AppDataPaths, override []session.Root) []session.Root {
	if len(override) > 0 {
		return override
	}
	return session.DefaultRoots(paths.SharedRuntimeDir())
}

func (s *Service) roots() []session.Root { return ResolveRoots(s.Paths, s.RootsOverride) }
