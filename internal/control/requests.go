package control

import (
	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// CLI 发送与服务端解码使用同一组请求结构，避免把内部配置直接传入控制面。
type controlRequest interface {
	wire.LoginRequest | wire.CodeRequest | wire.PoolRequest | wire.DeleteAccountRequest | wire.AccountProxyRequest |
		wire.AccountSwitchRequest | wire.AccountMetaRequest | wire.QuotaRefreshRequest | wire.OutboundProxyRequest |
		wire.SettingsRequest | wire.OfficialModelsRequest | wire.CompressionRequest | issueDraftRequest | wire.SessionSetRequest | wire.AccountCheckRequest | wire.HandoffRequest | maintenanceRequest |
		hostRequest | hostControlRequest | hostClearRequest | wire.EnableHUDRequest | wire.ExperimentsRequest |
		model.ControlBYOKUpsertRequest | model.ControlBYOKModelUpdateRequest | wire.TestModelRequest | wire.ToggleBindingRequest | wire.RemoveProviderRequest | wire.FetchProviderRequest |
		themePathRequest | themeInstallRequest | themeCommunityInstallRequest | themeActivateHostRequest |
		model.SaveThemePackDraftRequest | themePackRequest | model.ApplyThemeRequest |
		themeExportAppRequest | themeUninstallRequest |
		model.BrowserLaunchTarget | wire.BrowserBindRequest | wire.BrowserProfileCreateRequest |
		wire.BrowserProfileUpdateRequest | wire.BrowserProfileDeleteRequest | wire.BrowserProfileCloseRequest |
		wire.BrowserProfileClearCacheRequest | model.AddCustomBrowserRequest | wire.BrowserCustomRemoveRequest |
		wire.BrowserOpenRequest | wire.BrowserRootRequest | wire.BrowserLaunchURLsRequest | wire.BrowserCandidatesRequest |
		wire.VaultTrackingListRequest | wire.VaultTrackingUpdateRequest |
		wire.AccountTagRequest | confirmOnlyRequest | wire.AccountAvailabilityRequest | wire.AccountClaimResetRequest |
		wire.AccountRevokeRequest | wire.AccountWakeRequest | wire.AccountClaudeScreenRequest |
		wire.ModelsSyncRequest | wire.RemoveModelRequest |
		wire.PricingSetRequest | wire.GatewayPortRequest | wire.NodeCheckActionRequest |
		syncScopeRequest | syncTargetControlRequest | syncExecuteControlRequest |
		syncArchiveExportControlRequest | syncArchiveInspectControlRequest | syncArchiveImportControlRequest |
		wire.SessionGenerateTitleRequest | wire.SessionMoveRequest | wire.SessionDeleteRequest | wire.WorkspaceImportRequest |
		updateActionRequest | systemPerfRequest
}

type issueDraftRequest struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Repo  string `json:"repo,omitempty"`
}

type hostRequest struct {
	Host string `json:"host"`
}

type hostControlRequest struct {
	Host          string `json:"host"`
	Action        string `json:"action"` // start | restart | stop
	Confirm       bool   `json:"confirm"`
	SkipPreflight bool   `json:"skip_preflight"`
}

type hostClearRequest struct {
	Host    string `json:"host"`
	Confirm bool   `json:"confirm"`
}

type themePathRequest struct {
	Path string `json:"path"`
}

type themeInstallRequest struct {
	Path     string `json:"path"`
	Target   string `json:"target,omitempty"` // "host" | "studio"
	Apply    bool   `json:"apply,omitempty"`
	Activate bool   `json:"activate,omitempty"`
	Mode     string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type themeCommunityInstallRequest struct {
	ThemeID  string `json:"theme_id"`
	Activate bool   `json:"activate,omitempty"`
	Mode     string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type themeActivateHostRequest struct {
	Source string `json:"source,omitempty"` // "" | "antigravity_plugin" | "preset" | "pack"
	PackID string `json:"pack_id"`
	Mode   string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type themePackRequest struct {
	Dir    string `json:"dir"`
	Output string `json:"output,omitempty"`
}

type themeExportAppRequest struct {
	Source string `json:"source,omitempty"`
	PackID string `json:"pack_id"`
}

type themeUninstallRequest struct {
	PackID  string `json:"pack_id"`
	Target  string `json:"target,omitempty"` // "" | "host" | "studio"
	Confirm bool   `json:"confirm"`
}
