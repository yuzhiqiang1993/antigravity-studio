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
	CancelOAuthFlow()
	DiagnoseNetwork() model.NetworkDiagnosis
	FetchProviderModels(provider model.Provider) model.ProviderModelCatalogResult
	GetAccountPoolCooldownScopes() map[string][]string
	GetAccounts() []model.AccountInfo
	GetActivityLogs(query *model.ActivityQuery) (*model.ActivityPage, error)
	GetAppInfo() model.AppInfo
	GetComposerConfig() (model.ComposerHUDConfig, error)
	GetConfig() model.AppConfig
	GetHostCDPStatus() ([]model.HostCDPStatus, error)
	GetHostExperimentsStatus() model.HostExperimentsStatus
	GetHosts() []model.HostDetailedStatus
	GetSummary() model.SystemSummaryDTO
	GetUpstreamHealth() model.UpstreamHealthStatus
	InspectGoogleCredentialsFile(path string) (*model.GoogleCredentialsFileInfo, error)
	ListThemes() model.ThemeCatalogSnapshot
	ProbeCurrentNetwork() model.CurrentNetworkStatus
	RefreshHosts() []model.HostDetailedStatus
	SaveProviderWithBindings(provider model.ProviderConfig, bindings []model.ProviderModelBinding) error
	SetRelayConfig(config model.AccountPoolRelayConfig, expectedRevision int64) error
	StartGoogleOAuth(openBrowser bool) (*auth.OAuthURLResponse, error)
	SubmitOAuthCode(rawInput string) (*model.AccountInfo, error)
	TestModelConnection(req model.TestModelRequest) (*model.TestModelResult, error)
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
	Paths          *store.AppDataPaths
	Accounts       *store.AccountStore
	Activity       *store.ActivityStore
	Config         *store.ConfigStore
	Clients        *network.Registry
	OAuth          *OAuthState
	Tasks          *lifecycle.Group
	GatewayPort    func() int
	GatewayRunning func() bool
	Hooks          func() Hooks
	UpdateConfig   func(func(*model.AppConfig) error) (model.AppConfig, error)
	EmitAction     func(string, string, string)
}
