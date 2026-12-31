package store

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/store/paths"

// AppDataPaths 保留存储层的原有路径接口和文件名常量。
type AppDataPaths = paths.AppDataPaths

func NewAppDataPaths(customRootDir ...string) *AppDataPaths {
	return paths.NewAppDataPaths(customRootDir...)
}

func DefaultAppDataDir() string { return paths.DefaultAppDataDir() }

const (
	PricingCatalogFileName          = paths.PricingCatalogFileName
	ConfigFileName                  = paths.ConfigFileName
	AccountsFileName                = paths.AccountsFileName
	QuotasFileName                  = paths.QuotasFileName
	ActivityDBFileName              = paths.ActivityDBFileName
	OfficialCatalogCacheFileName    = paths.OfficialCatalogCacheFileName
	ModelIdentityCacheFileName      = paths.ModelIdentityCacheFileName
	PoolRuntimeStateFileName        = paths.PoolRuntimeStateFileName
	HostObservedStateFileName       = paths.HostObservedStateFileName
	HostGatewayRoutesFileName       = paths.HostGatewayRoutesFileName
	HostThemeSelectionFileName      = paths.HostThemeSelectionFileName
	NodeCheckSnapshotFileName       = paths.NodeCheckSnapshotFileName
	SyncVaultConfigFileName         = paths.SyncVaultConfigFileName
	SyncVaultSecretsFileName        = paths.SyncVaultSecretsFileName
	SyncStateFileName               = paths.SyncStateFileName
	ControlStateFileName            = paths.ControlStateFileName
	GoAppLockFileName               = paths.GoAppLockFileName
	TelemetryIDFileName             = paths.TelemetryIDFileName
	QuotaCapacityLedgerFileName     = paths.QuotaCapacityLedgerFileName
	QuotaCommunityBenchmarkFileName = paths.QuotaCommunityBenchmarkFileName
	QuotaBenchmarkSaltFileName      = paths.QuotaBenchmarkSaltFileName
)
