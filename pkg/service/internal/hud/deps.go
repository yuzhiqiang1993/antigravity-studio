package hud

import (
	"context"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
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
	HostSup               *hostroute.HostSupervisor
	HostManager           *host.HostManager
	HostAccountSync       *account.HostAccountSyncService
	SystemCredentials     *account.SystemCredentials
	Pricing               PricingProvider
	ParentSessionResolver func(string) string

	HasSessionRootsOverride bool
	SessionRootsList        func() []session.Root
	OpContext               func() context.Context
	GoTracked               func(func())
	TriggerQuotaRefresh     func(accountID string, since time.Time)
	SkipAutoBackground      func() bool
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
	if configStore == nil {
		return store.DetectDefaultStudioLanguage()
	}
	if snap := configStore.ReadOnlySnapshot(); snap != nil {
		return model.NormalizeStudioLanguage(snap.Language)
	}
	return store.DetectDefaultStudioLanguage()
}

// CurrentOptimizeModel 返回当前配置的提示词优化默认模型 ID。
func CurrentOptimizeModel(cfgStore *store.ConfigStore) string {
	if cfgStore == nil {
		return ""
	}
	return model.NormalizeComposerHUDConfig(cfgStore.GetComposerConfig()).OptimizeModel
}

// HasCustomOptimizePrompt 返回用户是否在 Studio 中保存了自定义优化提示词。
func HasCustomOptimizePrompt(cfgStore *store.ConfigStore) bool {
	if cfgStore == nil {
		return false
	}
	return model.NormalizeComposerHUDConfig(cfgStore.GetComposerConfig()).OptimizeCustomPrompt != ""
}

// CurrentOptimizeShortcut 返回规范化后的提示词优化快捷键（空表示默认 Mod+KeyP，"none" 表示禁用）。
func CurrentOptimizeShortcut(cfgStore *store.ConfigStore) string {
	if cfgStore == nil {
		return ""
	}
	return model.NormalizeComposerHUDConfig(cfgStore.GetComposerConfig()).OptimizeShortcut
}

// NormalizeConversationID 严格校验 Composer HUD 传入的会话 ID：
// 空字符串及前端常见占位符视为“新会话（空绑定）”返回 ("", true)；
// 含路径穿越、分隔符或超出合法标识规范的非空值返回 ("", false)。
func NormalizeConversationID(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isPlaceholderConversationID(trimmed) {
		return "", true
	}
	if !session.IsValidSessionID(trimmed) {
		return "", false
	}
	return trimmed, true
}

// ChildConversationID 解析并规范化子代理会话 ID。
func ChildConversationID(rawID, parentID string) (string, bool) {
	cid := strings.TrimSpace(rawID)
	if parent, child, found := strings.Cut(cid, "::"); found && parent == parentID {
		cid = strings.TrimSpace(child)
	}
	norm, ok := NormalizeConversationID(cid)
	if !ok || norm == "" || norm == parentID {
		return "", false
	}
	return norm, true
}

func isPlaceholderConversationID(id string) bool {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "", "conversation", "new", "new-chat", "new_chat", "default", "placeholder", "null", "undefined":
		return true
	default:
		return false
	}
}
