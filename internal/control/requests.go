package control

import (
	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// CLI 发送与服务端解码使用同一组请求结构，避免把内部配置直接传入控制面。
type controlRequest interface {
	wire.LoginRequest | wire.CodeRequest | wire.PoolRequest | wire.DeleteAccountRequest | wire.AccountProxyRequest |
		wire.AccountSwitchRequest | wire.AccountMetaRequest | wire.QuotaRefreshRequest | wire.OutboundProxyRequest |
		wire.SettingsRequest | wire.OfficialModelsRequest | wire.CompressionRequest | wire.IssueDraftRequest | wire.SessionSetRequest | wire.AccountCheckRequest | wire.HandoffRequest | wire.MaintenanceRequest |
		wire.HostRequest | wire.HostControlRequest | wire.HostClearRequest | wire.EnableHUDRequest | wire.ExperimentsRequest |
		model.ControlBYOKUpsertRequest | model.ControlBYOKModelUpdateRequest | wire.TestModelRequest | wire.ToggleBindingRequest | wire.RemoveProviderRequest | wire.FetchProviderRequest |
		wire.ThemePathRequest | wire.ThemeInstallRequest | wire.ThemeCommunityInstallRequest | wire.ThemeActivateHostRequest |
		model.SaveThemePackDraftRequest | wire.ThemePackRequest | model.ApplyThemeRequest |
		wire.ThemeExportAppRequest | wire.ThemeUninstallRequest |
		model.BrowserLaunchTarget | wire.BrowserBindRequest | wire.BrowserProfileCreateRequest |
		wire.BrowserProfileUpdateRequest | wire.BrowserProfileDeleteRequest | wire.BrowserProfileCloseRequest |
		wire.BrowserProfileClearCacheRequest | model.AddCustomBrowserRequest | wire.BrowserCustomRemoveRequest |
		wire.BrowserOpenRequest | wire.BrowserRootRequest | wire.BrowserLaunchURLsRequest | wire.BrowserCandidatesRequest |
		wire.VaultTrackingListRequest | wire.VaultTrackingUpdateRequest |
		wire.AccountTagRequest | confirmOnlyRequest | wire.AccountAvailabilityRequest | wire.AccountClaimResetRequest |
		wire.AccountRevokeRequest | wire.AccountWakeRequest | wire.AccountClaudeScreenRequest |
		wire.ModelsSyncRequest | wire.RemoveModelRequest |
		wire.PricingSetRequest | wire.GatewayPortRequest | wire.NodeCheckActionRequest |
		wire.SyncScopeRequest | wire.SyncTargetRequest | wire.SyncExecuteRequest |
		wire.SyncArchiveExportRequest | wire.SyncArchiveInspectRequest | wire.SyncArchiveImportRequest |
		wire.SessionGenerateTitleRequest | wire.SessionMoveRequest | wire.SessionDeleteRequest | wire.WorkspaceImportRequest |
		wire.UpdateActionRequest | wire.SystemPerfRequest
}
