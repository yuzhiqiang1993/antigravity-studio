package hud

import (
	"context"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// PricingProvider 提供当前计价目录只读快照。
type PricingProvider interface {
	CurrentSnapshot() *store.PricingCatalog
}

// Deps 收口 Composer HUD 编排与遥测所需的组合根只读/受控依赖。
type Deps struct {
	Sessions              *session.Reader
	Identities            *store.OfficialIdentityRegistry
	HUD                   *Coordinator
	ActivityStore         *store.ActivityStore
	ProxyServer           *proxy.Server
	ConfigStore           *store.ConfigStore
	AccountStore          *store.AccountStore
	CDPManager            *cdp.CDPManager
	CatalogProbe          *catalog.Probe
	Paths                 *store.AppDataPaths
	HostManager           *host.HostManager
	Pricing               PricingProvider
	ParentSessionResolver func(string) string

	ObservedHosts           func() []model.HostDetailedStatus
	ActiveHostEmails        func() map[string]string
	ReadConfiguredHostEmail func(context.Context, model.HostType) string
	HasSessionRootsOverride bool
	SessionRootsList        func() []session.Root
	OpContext               func() context.Context
	GoTracked               func(func())
	TriggerQuotaRefresh     func(accountID string, since time.Time)
	SkipAutoBackground      func() bool
}

func (d *Deps) observedHosts() []model.HostDetailedStatus {
	if d == nil || d.ObservedHosts == nil {
		return nil
	}
	return d.ObservedHosts()
}

func (d *Deps) currentPricingSnapshot() *store.PricingCatalog {
	if d == nil || d.Pricing == nil {
		return nil
	}
	return d.Pricing.CurrentSnapshot()
}

func (d *Deps) operationContext() context.Context {
	if d != nil && d.OpContext != nil {
		return d.OpContext()
	}
	return context.Background()
}

func (d *Deps) sessionRoots() []session.Root {
	if d != nil && d.SessionRootsList != nil {
		return d.SessionRootsList()
	}
	return nil
}

func (d *Deps) shouldSkipAutoBackground() bool {
	return d != nil && d.SkipAutoBackground != nil && d.SkipAutoBackground()
}

func (d *Deps) triggerQuotaRefresh(accountID string, since time.Time) {
	if d != nil && d.TriggerQuotaRefresh != nil {
		d.TriggerQuotaRefresh(accountID, since)
	}
}

func (d *Deps) goTracked(fn func()) {
	if d != nil && d.GoTracked != nil {
		d.GoTracked(fn)
	}
}

// CurrentLanguage 返回规范化后的 HUD 显示语言（未初始化配置时按系统默认语言推导）。
func CurrentLanguage(configStore *store.ConfigStore) string {
	return hudLanguage(configStore.ReadOnlySnapshot())
}

func hudLanguage(cfg *model.AppConfig) string {
	if cfg == nil {
		return store.DetectDefaultStudioLanguage()
	}
	return model.NormalizeStudioLanguage(cfg.Language)
}

func applyOptimizeConfig(out *model.ComposerHUDMetrics, cfg *model.AppConfig) {
	if cfg == nil {
		return
	}
	composer := model.NormalizeComposerHUDConfig(cfg.ComposerHUD)
	out.OptimizeModel = composer.OptimizeModel
	out.OptimizeCustom = composer.OptimizeCustomPrompt != ""
	out.OptimizeShortcut = composer.OptimizeShortcut
}

// ChildConversationID 解析并规范化子代理会话 ID。
func ChildConversationID(rawID, parentID string) (string, bool) {
	cid := strings.TrimSpace(rawID)
	if parent, child, found := strings.Cut(cid, "::"); found && parent == parentID {
		cid = strings.TrimSpace(child)
	}
	norm, ok := model.NormalizeConversationID(cid)
	if !ok || norm == "" || norm == parentID {
		return "", false
	}
	return norm, true
}
