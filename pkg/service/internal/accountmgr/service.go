package accountmgr

import (
	"context"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/syncmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type Events interface {
	EmitAccountListChanged([]model.AccountInfo)
	EmitHostActiveEmailsChanged(map[string]string)
	EmitAccountPoolServingChanged()
}

// Service 编排账号变更、登录、唤醒及宿主同步。存储提交成功后才通知窗口与调度器。
type Service struct {
	Accounts              *store.AccountStore
	Config                *store.ConfigStore
	Identities            *store.OfficialIdentityRegistry
	Pool                  *pool.AccountPool
	Clients               *network.Registry
	OAuth                 *auth.OAuthFlowManager
	Wake                  *auth.AccountWakeRunner
	Screening             *auth.ClaudeScreeningService
	HostSync              *account.HostAccountSyncService
	NewSwitchCoordinator  func() *account.AccountSwitchCoordinator
	VisibleModels         func() []model.OfficialCatalogModel
	Events                Events
	Sync                  *syncmgr.Coordinator
	Tasks                 *lifecycle.Group
	Quotas                *quotas.Service
	Window                func() *mygo.Window
	UserAgent             func() string
	GatewayPort           func() int
	EnforceRelay          func()
	RefreshScheduling     func()
	HostChanged           func()
	Notify                func(string)
	OpenBrowserURL        func(ctx context.Context, targetURL string, accountID string, override *model.BrowserLaunchTarget) (model.ExternalURLOpenResult, error)
	SetPendingOAuthBind   func(state string, target model.BrowserLaunchTarget)
	ClearPendingOAuthBind func()
	ApplyPendingOAuthBind func(state, accountID string)
	UnbindAccountBrowser  func(accountID string)
	ScanProxyHints        func() []model.LocalProxyHint
	NodeCheckSnapshot     func() model.NodeCheckSnapshot
	BoundBrowserSummary   func(accountID string) (profileID, profileName string)
	SyncBoundBrowser      func(accountID, region string) (synced bool, profileName string, err error)
}
