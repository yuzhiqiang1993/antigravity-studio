// Package controlplane 编排本机控制面的操作、安装与脱敏视图。
package controlplane

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// API 是 CLI 和 MCP 操作需要的桌面能力。调用方复用同一套授权与持久化流程。
type API interface {
	ApplyClaudeScreeningResults() (int, error)
	CancelOAuthFlow()
	CheckAccountAvailability(accountID string) (*model.AccountAvailabilityCheckResult, error)
	ClaimAccountBankedQuotaReset(accountID string, resetID string) (*model.AccountQuotaSnapshot, error)
	DiagnoseNetwork() model.NetworkDiagnosis
	FetchProviderModels(provider model.Provider) model.ProviderModelCatalogResult
	GetAccountPoolCooldownScopes() map[string][]string
	GetAccountWakeProgress() model.AccountWakeProgress
	GetAccounts() []model.AccountInfo
	GetActivityLogs(query *model.ActivityQuery) (*model.ActivityPage, error)
	GetAppInfo() model.AppInfo
	GetAvailableClaudeModels() []auth.ClaudeModelOption
	GetClaudeScreeningProgress() auth.ClaudeScreeningProgress
	GetComposerConfig() (model.ComposerHUDConfig, error)
	GetConfig() model.AppConfig
	GetGlobalShortcutsStatus() model.GlobalShortcutsStatus
	GetHostCDPStatus() ([]model.HostCDPStatus, error)
	GetHostExperimentsStatus() model.HostExperimentsStatus
	GetHosts() []model.HostDetailedStatus
	GetOfficialCatalog() model.OfficialCatalogSnapshot
	GetSummary() model.SystemSummaryDTO
	GetUpstreamHealth() model.UpstreamHealthStatus
	InspectGoogleCredentialsFile(path string) (*model.GoogleCredentialsFileInfo, error)
	ListThemes() model.ThemeCatalogSnapshot
	PrepareClaudeScreening(defaultRounds, modelCount int) auth.ClaudeScreeningProgress
	ProbeCurrentNetwork() model.CurrentNetworkStatus
	QuickWakeAccount(accountID string, targets []model.AccountWakeTarget, prompt string) (*model.AccountWakeItemState, error)
	RefreshHosts() []model.HostDetailedStatus
	RetryGlobalShortcuts() model.GlobalShortcutsStatus
	RevokeAccountRefreshToken(accountID string) (*model.RevokeRefreshTokenResult, error)
	SetAccountDisabled(id string, disabled bool) error
	SetAllClaudeScreeningSelected(selected bool)
	SetRelayConfig(config model.AccountPoolRelayConfig, expectedRevision int64) error
	StartAccountReauthorizationWithOptions(accountID string, opts model.StartOAuthBrowserOptions) (*auth.OAuthURLResponse, error)
	StartAccountWake(req model.AccountWakeRequest) error
	StartClaudeScreening(modelIDs []string, rounds, concurrency int) error
	StartGoogleOAuth(openBrowser bool) (*auth.OAuthURLResponse, error)
	StartGoogleOAuthWithOptions(opts model.StartOAuthBrowserOptions) (*auth.OAuthURLResponse, error)
	StopAccountWake() model.AccountWakeProgress
	StopClaudeScreening()
	StopQuickWakeAccount(accountID string) error
	SubmitOAuthCode(rawInput string) (*model.AccountInfo, error)
	TestModelConnection(req model.TestModelRequest) (*model.TestModelResult, error)
	ToggleClaudeScreeningAccount(accountID string, isSelected bool)
	RefreshAccountQuota(accountID string) (*model.QuotaRefreshResult, error)
	RefreshAccountQuotaWithOptions(accountID string, checkAvailability bool) (*model.QuotaRefreshResult, error)
	RefreshQuotas() (map[string]model.QuotaRefreshResult, error)
	RefreshQuotasWithOptions(checkAvailability bool) (map[string]model.QuotaRefreshResult, error)
	SaveComposerConfig(cfg model.ComposerHUDConfig) error
	SaveCompressionPolicy(targetType string, targetID string, policy *model.ModelCompressionPolicy) error
	SetOfficialCatalogAccount(accountID string) error
	SetOfficialCatalogHost(host string) error
	SetPrimaryAccount(id string) error
	SwitchAccount(req model.AccountSwitchRequest) (*model.AccountSwitchReport, error)
	TestAccountProxy(accountID string, proxyConfig model.AccountProxyConfig) (*model.OutboundProxyTestResult, error)
	TestOutboundProxy(cfg model.OutboundProxyConfig) (*model.OutboundProxyTestResult, error)
	ToggleOfficialModelGroup(modelIDs []string, enable bool) error
	TogglePinAccount(id string) error
	UpdateAccountNote(id string, note string) error
	UpdateAccountTags(id string, tags []string, note string) error
	UpdateAccountUltraTier(id string, ultraTier string) error
	UpdateAiTitleModel(modelID string) error
	UpdateLanguage(lang string) error
	UpdateQuotaRefreshConfig(enabled bool, activeSec int, bgSec int, backgroundEnabled bool) error
	VerifyHostLaunchConfig(hostType string) (*model.HostLaunchVerificationResult, error)
	WaitForOAuthResult(timeoutSeconds int) (*model.AccountInfo, error)
}

type Hooks struct {
	LocalControlStatus      func() (bool, int)
	SetLocalControlEnabled  func(bool) error
	RotateLocalControlToken func() error
}

type Service struct {
	API
	Paths             *store.AppDataPaths
	Accounts          *store.AccountStore
	Activity          *store.ActivityStore
	Config            *store.ConfigStore
	Clients           *network.Registry
	OAuth             *OAuthState
	Tasks             *lifecycle.Group
	GatewayPort       func() int
	GatewayRunning    func() bool
	EligibleMember    func(model.AccountInfo, *model.AccountQuotaSnapshot) bool
	Hooks             func() Hooks
	UpdateConfig      func(func(*model.AppConfig) error) (model.AppConfig, error)
	UpdateGeneral     func(applyWindow bool, patch func(*model.AppConfig) error) error
	AfterGeneralPatch func(pricingChanged, retentionChanged, shortcutsChanged bool)
	SaveAccountProxy  func(string, *model.AccountProxyConfig, *model.AccountInfo) error
	EmitAction        func(string, string, string)

	SaveModelIfCurrent    func(model.ProviderProtocol, model.ProviderModelBinding, model.ProviderModelBinding) error
	SaveProviderIfCurrent func(model.Provider, []model.ProviderModelBinding, *model.Provider, []model.ProviderModelBinding) error
}
