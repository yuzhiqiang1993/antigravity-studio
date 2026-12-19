// Package catalogmgr 同步官方目录并汇总账号与网关的上游健康反馈。
package catalogmgr

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/pricebook"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// State 在同一官方目录来源下协调并发同步与上游健康反馈。
type State struct {
	generation atomic.Uint64
	ensureMu   sync.Mutex
	health     upstreamHealthMonitor
}

// Resolver 参与探针锁内的来源校验，仅读内存数据。
type Resolver struct {
	State        *State
	Accounts     *store.AccountStore
	Config       *store.ConfigStore
	Hosts        *hostroute.HostSupervisor
	ActiveEmails func() map[string]string
}

type Events interface {
	EmitCatalogSync(count int, projectID, host string)
	EmitCatalogSource(count int, source string)
	EmitUpstreamHealthChanged(model.UpstreamHealthStatus)
	EmitConfigChanged(model.AppConfig)
}

type Service struct {
	Resolver
	Tasks        *lifecycle.Group
	Probe        *catalog.Probe
	Clients      *network.Registry
	Events       Events
	Paths        *store.AppDataPaths
	Identities   *store.OfficialIdentityRegistry
	Quotas       *quotas.Service
	Prices       *pricebook.Coordinator
	Automatic    bool
	PrimeHost    func()
	ProbeContext func() network.OutboundProbe
	RefreshToken func(context.Context, string) (string, error)
	RefreshQuota func(string, time.Time)
	GatewayPort  func() int
	PushHUD      func()
	GetConfig    func() model.AppConfig
	UpdateConfig func(func(*model.AppConfig) error) error
	CanNotify    func() bool
	Notify       func(string)
}
