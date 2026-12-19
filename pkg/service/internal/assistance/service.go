package assistance

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/catalogmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/pricebook"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/providers"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/relay"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessions"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Service 在同一调度、客户端与活动日志边界内处理提示词优化和会话标题生成。
type Service struct {
	Guard     *OptimizeGuard
	Config    *store.ConfigStore
	Accounts  *store.AccountStore
	Pool      *pool.AccountPool
	Relay     *relay.Coordinator
	Activity  *store.ActivityStore
	Events    quotas.Events
	Catalog   *catalogmgr.Service
	Listings  *providers.Listings
	Sessions  *sessions.Service
	Prices    *pricebook.Coordinator
	OAuth     *auth.OAuthFlowManager
	Clients   *network.Registry
	UserAgent func() string
	ProxyURL  func() string
}

func (s *Service) readConfig() model.AppConfig {
	if s != nil {
		if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
			return *cfg
		}
	}
	return model.AppConfig{}
}
