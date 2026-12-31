package wire

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type ConfirmOnlyRequest struct {
	Confirm bool `json:"confirm"`
}

// CLI 发送与服务端解码使用同一组请求结构，避免把内部配置直接传入控制面。
type Request interface {
	ConfirmOnlyRequest |
		LoginRequest | CodeRequest | PoolRequest | DeleteAccountRequest | AccountProxyRequest |
		AccountSwitchRequest | AccountMetaRequest | AccountTagRequest | QuotaRefreshRequest |
		AccountCheckRequest | AccountAvailabilityRequest | AccountClaimResetRequest |
		AccountRevokeRequest | AccountWakeRequest | AccountClaudeScreenRequest |
		SettingsRequest | EnableHUDRequest | ExperimentsRequest |
		HostRequest | HostControlRequest | HostClearRequest | MaintenanceRequest | UpdateActionRequest |
		SystemPerfRequest | IssueDraftRequest |
		OutboundProxyRequest | GatewayPortRequest | NodeCheckActionRequest |
		OfficialModelsRequest | ModelsSyncRequest | PricingSetRequest | CompressionRequest |
		model.ControlBYOKUpsertRequest | model.ControlBYOKModelUpdateRequest | TestModelRequest |
		ToggleBindingRequest | RemoveProviderRequest | FetchProviderRequest | RemoveModelRequest |
		ThemePathRequest | ThemeInstallRequest | ThemeCommunityInstallRequest | ThemeActivateHostRequest |
		model.SaveThemePackDraftRequest | ThemePackRequest | model.ApplyThemeRequest |
		ThemeExportAppRequest | ThemeUninstallRequest |
		model.BrowserLaunchTarget | BrowserBindRequest | BrowserProfileCreateRequest |
		BrowserProfileUpdateRequest | BrowserProfileDeleteRequest | BrowserProfileCloseRequest |
		BrowserProfileClearCacheRequest | model.AddCustomBrowserRequest | BrowserCustomRemoveRequest |
		BrowserOpenRequest | BrowserRootRequest | BrowserLaunchURLsRequest | BrowserCandidatesRequest |
		VaultTrackingListRequest | VaultTrackingUpdateRequest |
		SyncScopeRequest | SyncTargetRequest | SyncExecuteRequest | SyncArchiveExportRequest |
		SyncArchiveInspectRequest | SyncArchiveImportRequest |
		SessionSetRequest | SessionGenerateTitleRequest | SessionMoveRequest | SessionDeleteRequest |
		WorkspaceImportRequest | HandoffRequest
}
