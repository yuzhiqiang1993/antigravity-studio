// Package paths 集中解析跨平台数据路径，桌面端和独立 CLI 不依赖彼此的运行时。
package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	PricingCatalogFileName          = "pricing_catalog.json"
	ConfigFileName                  = "config.v2.json"
	AccountsFileName                = "accounts.v1.json"
	QuotasFileName                  = "quotas.v1.json"
	ActivityDBFileName              = "activity_logs.db"
	OfficialCatalogCacheFileName    = ".official_catalog_cache.json"
	ModelIdentityCacheFileName      = ".model_identity_cache.json"
	PoolRuntimeStateFileName        = ".pool_runtime_state.json"
	HostObservedStateFileName       = ".host_observed_state.json"
	HostGatewayRoutesFileName       = ".host_gateway_routes.json"
	HostThemeSelectionFileName      = ".host_theme_selection.json"
	NodeCheckSnapshotFileName       = ".node_check_snapshot.json"
	SyncVaultConfigFileName         = "sync_vault.v1.json"
	SyncVaultSecretsFileName        = ".sync_vault_secrets.json"
	SyncStateFileName               = "sync_state.v1.json"
	ControlStateFileName            = "control.json"
	GoAppLockFileName               = "app-go.lock" // Go 版单实例锁文件名
	TelemetryIDFileName             = ".studio_install_id"
	QuotaCapacityLedgerFileName     = "quota_capacity_ledger.v1.json"
	QuotaCommunityBenchmarkFileName = "quota_community_benchmark.v1.json"
	QuotaBenchmarkSaltFileName      = ".quota_benchmark_salt"
)

// AppDataPaths 统一跨平台存储路径解析器
type AppDataPaths struct {
	customRootDir string
}

// NewAppDataPaths 创建路径解析器实例，支持传入可选自定义根目录
func NewAppDataPaths(customRootDir ...string) *AppDataPaths {
	var root string
	if len(customRootDir) > 0 && strings.TrimSpace(customRootDir[0]) != "" {
		root = customRootDir[0]
	}
	return &AppDataPaths{customRootDir: root}
}

// DefaultAppDataDir 获取标准的应用配置存储目录（支持环境变量覆盖）。
func DefaultAppDataDir() string {
	if cfgEnv := strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_CONFIG_PATH")); cfgEnv != "" {
		if fi, err := os.Stat(cfgEnv); err == nil && fi.IsDir() {
			return cfgEnv
		}
		return filepath.Dir(cfgEnv)
	}
	if homeEnv := strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_HOME")); homeEnv != "" {
		return homeEnv
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", model.AppName)
	case "windows":
		appData := os.Getenv("APPDATA")
		if strings.TrimSpace(appData) == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(appData, model.AppName)
	default:
		configHome := os.Getenv("XDG_CONFIG_HOME")
		if strings.TrimSpace(configHome) == "" {
			configHome = filepath.Join(home, ".config")
		}
		return filepath.Join(configHome, model.AppName)
	}
}

// RootDir 返回应用配置与账号数据根目录。
// 未指定自定义根目录时与 DefaultAppDataDir 使用同一套环境变量和系统目录规则。
func (p *AppDataPaths) RootDir() string {
	if p.customRootDir != "" {
		return p.customRootDir
	}
	return DefaultAppDataDir()
}

// ConfigFile 返回 config.v2.json 绝对路径
func (p *AppDataPaths) ConfigFile() string {
	if p.customRootDir != "" {
		return filepath.Join(p.customRootDir, ConfigFileName)
	}
	if cfgEnv := strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_CONFIG_PATH")); cfgEnv != "" {
		if fi, err := os.Stat(cfgEnv); err == nil && fi.IsDir() {
			return filepath.Join(cfgEnv, ConfigFileName)
		}
		return cfgEnv
	}
	return filepath.Join(p.RootDir(), ConfigFileName)
}

// AccountsFile 返回 accounts.v1.json 绝对路径
func (p *AppDataPaths) AccountsFile() string {
	return filepath.Join(p.RootDir(), AccountsFileName)
}

// QuotasFile 返回 quotas.v1.json 绝对路径
func (p *AppDataPaths) QuotasFile() string {
	return filepath.Join(p.RootDir(), QuotasFileName)
}

// DeepStatsSummaryFile 返回 .deep_stats_summary.json 绝对路径
func (p *AppDataPaths) DeepStatsSummaryFile() string {
	return filepath.Join(p.RootDir(), ".deep_stats_summary.json")
}

// DeepStatsCacheFile 返回 .deep_stats_cache.json 绝对路径
func (p *AppDataPaths) DeepStatsCacheFile() string {
	return filepath.Join(p.RootDir(), ".deep_stats_cache.json")
}

// ExchangeRateCacheFile 返回 exchange_rate_cache.json 绝对路径
func (p *AppDataPaths) ExchangeRateCacheFile() string {
	return filepath.Join(p.RootDir(), "exchange_rate_cache.json")
}

// TelemetryIDFile 返回匿名安装实例标识文件路径（不含任何个人或账号信息）。
func (p *AppDataPaths) TelemetryIDFile() string {
	return filepath.Join(p.RootDir(), TelemetryIDFileName)
}

// QuotaCapacityLedgerPath 返回本地套餐额度窗口台账文件绝对路径（不纳入云端备份）。
func (p *AppDataPaths) QuotaCapacityLedgerPath() string {
	return filepath.Join(p.RootDir(), QuotaCapacityLedgerFileName)
}

// QuotaCommunityBenchmarkPath 返回社区匿名套餐基准汇总缓存文件绝对路径。
func (p *AppDataPaths) QuotaCommunityBenchmarkPath() string {
	return filepath.Join(p.RootDir(), QuotaCommunityBenchmarkFileName)
}

// QuotaBenchmarkSaltFile 返回本地不可逆匿名样本哈希盐文件路径（0600 权限，永不上传、不纳入备份）。
func (p *AppDataPaths) QuotaBenchmarkSaltFile() string {
	return filepath.Join(p.RootDir(), QuotaBenchmarkSaltFileName)
}

// PricingCatalogFile 返回 Studio 主目录下的 pricing_catalog.json 绝对路径
func (p *AppDataPaths) PricingCatalogFile() string {
	return filepath.Join(p.RootDir(), PricingCatalogFileName)
}

// SharedRuntimeDir 返回共享运行时目录（~/.gemini/antigravity）
func (p *AppDataPaths) SharedRuntimeDir() string {
	userHome, err := os.UserHomeDir()
	if err != nil {
		userHome = "."
	}
	appDataEnv := strings.TrimSpace(os.Getenv(model.AppDataDirEnv))
	if appDataEnv != "" {
		// 如果 appDataEnv 是系统外部注入的旧 HOME 路径，而当前 HOME 已被测试沙箱重定向，
		// 优先使用沙箱中的 .gemini/antigravity，防止污染真实环境
		if home := os.Getenv("HOME"); home != "" && !strings.HasPrefix(appDataEnv, home) && strings.HasSuffix(appDataEnv, filepath.Join(model.GeminiDirName, model.AppDataDirName)) {
			return filepath.Join(userHome, model.GeminiDirName, model.AppDataDirName)
		}
		return appDataEnv
	}
	return filepath.Join(userHome, model.GeminiDirName, model.AppDataDirName)
}

// ActivityDBPath 返回 activity_logs.db 绝对路径（自定义根目录优先隔离沙箱）
func (p *AppDataPaths) ActivityDBPath() string {
	if p.customRootDir != "" {
		return filepath.Join(p.customRootDir, ActivityDBFileName)
	}
	return filepath.Join(p.SharedRuntimeDir(), ActivityDBFileName)
}

// OfficialCatalogCacheFile 返回官方模型目录快照缓存文件绝对路径
func (p *AppDataPaths) OfficialCatalogCacheFile() string {
	return filepath.Join(p.RootDir(), OfficialCatalogCacheFileName)
}

// ModelIdentityCacheFile 返回动态模型身份注册表缓存文件绝对路径
func (p *AppDataPaths) ModelIdentityCacheFile() string {
	return filepath.Join(p.RootDir(), ModelIdentityCacheFileName)
}

// PoolRuntimeStateFile 返回账号池运行时冷却与粘性状态缓存文件绝对路径
func (p *AppDataPaths) PoolRuntimeStateFile() string {
	return filepath.Join(p.RootDir(), PoolRuntimeStateFileName)
}

// HostObservedStateFile 返回各宿主最近观测到的真实登录邮箱缓存文件绝对路径。
// 与 accounts.v1.json 的 Studio 主账号（is_active）严格隔离，仅用于新版无 CSRF 宿主重启后的受控恢复。
func (p *AppDataPaths) HostObservedStateFile() string {
	return filepath.Join(p.RootDir(), HostObservedStateFileName)
}

// HostGatewayRoutesFile 返回已观测经由本机网关路由的宿主运行实例缓存路径。
func (p *AppDataPaths) HostGatewayRoutesFile() string {
	return filepath.Join(p.RootDir(), HostGatewayRoutesFileName)
}

// NodeCheckSnapshotFile 返回最近一次已完成且脱敏的本机线路体检报告缓存路径。
func (p *AppDataPaths) NodeCheckSnapshotFile() string {
	return filepath.Join(p.RootDir(), NodeCheckSnapshotFileName)
}

// GoAppLockFile 返回 Go 版专用实例锁路径。
//
// 只协调使用同一路径的实例，不保护共享数据免受其他进程写入。
func (p *AppDataPaths) GoAppLockFile() string {
	return filepath.Join(p.RootDir(), GoAppLockFileName)
}

// ControlStateFile 返回本机 AI / CLI 控制面运行态发现文件路径（0600 权限，含端口与随机令牌）。
func (p *AppDataPaths) ControlStateFile() string {
	return filepath.Join(p.RootDir(), ControlStateFileName)
}

// WorkspaceImportBackupsDir 返回导入 .code-workspace 写前原项目配置的隔离备份目录。
func (p *AppDataPaths) WorkspaceImportBackupsDir() string {
	return filepath.Join(p.RootDir(), "workspace_import_backups")
}

// SyncVaultConfigFile 返回本机非敏感同步目标配置文件路径（与 config.v2.json 隔离）。
func (p *AppDataPaths) SyncVaultConfigFile() string {
	return filepath.Join(p.RootDir(), SyncVaultConfigFileName)
}

// SyncVaultSecretsFile 返回本机私有同步凭据与加密口令文件路径（严格 0600 权限，不进备份）。
func (p *AppDataPaths) SyncVaultSecretsFile() string {
	return filepath.Join(p.RootDir(), SyncVaultSecretsFileName)
}

// PasswordBookFile 独立于同步库。Windows 默认使用 Local，避免跟随漫游配置。
func (p *AppDataPaths) PasswordBookFile() string {
	root := p.RootDir()
	if runtime.GOOS == "windows" && p.customRootDir == "" && strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_CONFIG_PATH")) == "" {
		root = filepath.Dir(p.BrowserProfilesDir())
	}
	return filepath.Join(root, "password-book.v1.enc")
}

// SyncStateFile 返回本机同步水位线与账号删除墓碑文件路径。
func (p *AppDataPaths) SyncStateFile() string {
	return filepath.Join(p.RootDir(), SyncStateFileName)
}

// SyncBackupsDir 返回同步或恢复写前自动留存的本地账号/配置回滚目录。
func (p *AppDataPaths) SyncBackupsDir() string {
	return filepath.Join(p.RootDir(), "sync_backups")
}

// HostThemeSelectionFile 保存 Studio 为宿主各明暗槽位选择的安装包 ID。
func (p *AppDataPaths) HostThemeSelectionFile() string {
	return filepath.Join(p.RootDir(), HostThemeSelectionFileName)
}

// ThemesDir 返回 Studio 本地可插拔主题包目录（<RootDir>/themes）。
func (p *AppDataPaths) ThemesDir() string {
	return filepath.Join(p.RootDir(), "themes")
}

// BrowserProfilesDir 返回 Studio 托管的独立浏览器 Profile 默认根目录。
// 遵循各系统本机重数据目录规范（避免进入 Windows Roaming 或 Linux ~/.config）：
//   - macOS: ~/Library/Application Support/Antigravity Studio/browser-profiles
//   - Windows: %LOCALAPPDATA%\Antigravity Studio\browser-profiles
//   - Linux: ${XDG_DATA_HOME:-~/.local/share}/Antigravity Studio/browser-profiles
//
// 当启用自定义沙箱根目录或 ANTIGRAVITY_STUDIO_HOME 便携模式时，统一跟随隔离根目录。
func (p *AppDataPaths) BrowserProfilesDir() string {
	if p.customRootDir != "" {
		return filepath.Join(p.customRootDir, "browser-profiles")
	}
	if homeEnv := strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_HOME")); homeEnv != "" {
		return filepath.Join(homeEnv, "browser-profiles")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", model.AppName, "browser-profiles")
	case "windows":
		localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(localAppData, model.AppName, "browser-profiles")
	default:
		dataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
		if dataHome == "" {
			dataHome = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(dataHome, model.AppName, "browser-profiles")
	}
}

// AntigravityPluginsDir 返回 Antigravity 全局插件目录（~/.gemini/config/plugins）。
// 当启用自定义根目录隔离沙箱时，重定向至 <customRootDir>/antigravity_plugins，绝不接触真实用户目录。
func (p *AppDataPaths) AntigravityPluginsDir() string {
	if p.customRootDir != "" {
		return filepath.Join(p.customRootDir, "antigravity_plugins")
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		userHome = "."
	}
	return filepath.Join(userHome, model.GeminiDirName, "config", "plugins")
}

// AntigravityConfigFile 返回 Antigravity 全局配置文件路径（~/.gemini/config/config.json）。
// 当启用自定义根目录隔离沙箱时，重定向至 <customRootDir>/antigravity_config.json，绝不触碰真实配置。
func (p *AppDataPaths) AntigravityConfigFile() string {
	if p.customRootDir != "" {
		return filepath.Join(p.customRootDir, "antigravity_config.json")
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		userHome = "."
	}
	return filepath.Join(userHome, model.GeminiDirName, "config", "config.json")
}
