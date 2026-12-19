package sessions

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessionstate"
)

func testService(s Service) *Service {
	s.State = new(sessionstate.SessionCoordinator)
	s.Tasks = new(lifecycle.Group)
	s.HUD = &hud.Deps{
		Sessions: s.State.Reader(), HUD: hud.NewCoordinator(), Paths: s.Paths, ConfigStore: s.Config,
		ActivityStore: s.ActivityStore, ProxyServer: s.Proxy, HostManager: s.Hosts, ParentSessionResolver: s.ParentSessionResolver,
		SessionRootsList: s.roots, HasSessionRootsOverride: len(s.RootsOverride) > 0,
	}
	return &s
}
