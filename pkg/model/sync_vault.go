package model

import (
	"net/url"
	"strings"
)

// 同步存储介质类型。
const (
	SyncBackendLocal  = "local"
	SyncBackendWebDAV = "webdav"
	SyncBackendS3     = "s3"
	SyncBackendGitHub = "github"
	SyncBackendGitee  = "gitee"
)

// 同步流量出站策略。
const (
	SyncNetworkDirect       = "direct"
	SyncNetworkFollowStudio = "follow_studio"
)

// 同步数据加密模式（默认端到端加密，用户也可选择不加密直存可读 JSON）。
const (
	SyncEncryptionEncrypted = "encrypted"
	SyncEncryptionNone      = "none"
)

// 单项与模块同步动作枚举。
const (
	SyncActionAddLocal     = "add_local"
	SyncActionUpdateLocal  = "update_local"
	SyncActionDeleteLocal  = "delete_local"
	SyncActionPushRemote   = "push_remote"
	SyncActionDeleteRemote = "delete_remote"
	SyncActionUpToDate     = "up_to_date"
	SyncActionConflict     = "conflict"
	SyncActionSkipped      = "skipped"
)

// BYOK 冲突解决方向。
const (
	SyncConflictUseRemote = "use_remote"
	SyncConflictUseLocal  = "use_local"
)

// SyncScopeConfig 定义同步与离线备份范围。
// IncludeAccountCredentials / IncludePasswordSecrets 为 nil 时默认视为 true，以兼容旧配置。
type SyncScopeConfig struct {
	Accounts                  bool  `json:"accounts"`
	BYOK                      bool  `json:"byok"`
	PasswordBook              bool  `json:"password_book,omitempty"`
	BrowserProfiles           bool  `json:"browser_profiles,omitempty"`
	IncludeAccountCredentials *bool `json:"include_account_credentials,omitempty"`
	IncludeAccountProxy       bool  `json:"include_account_proxy"`
	IncludeAccountBrowser     bool  `json:"include_account_browser"`
	IncludePasswordSecrets    *bool `json:"include_password_secrets,omitempty"`
}

// IncludesAccountCredentials 返回是否包含账号 OAuth Refresh Token（默认 true）。
func (s SyncScopeConfig) IncludesAccountCredentials() bool {
	return s.IncludeAccountCredentials == nil || *s.IncludeAccountCredentials
}

// IncludesPasswordSecrets 返回是否包含密码本登录密码与 2FA 密钥（默认 true）。
func (s SyncScopeConfig) IncludesPasswordSecrets() bool {
	return s.IncludePasswordSecrets == nil || *s.IncludePasswordSecrets
}

// IncludesBrowserConfig 返回是否勾选了完整浏览器配置或账号级浏览器绑定。
func (s SyncScopeConfig) IncludesBrowserConfig() bool {
	return s.BrowserProfiles || (s.Accounts && s.IncludeAccountBrowser)
}

// HasAnySelection 返回是否至少勾选了一项备份或同步模块。
func (s SyncScopeConfig) HasAnySelection() bool {
	return s.Accounts || s.BYOK || s.PasswordBook || s.BrowserProfiles
}

// DefaultSyncScopeConfig 默认开启账号池（含 RT）与 BYOK，代理、密码本和浏览器配置按需勾选。
func DefaultSyncScopeConfig() SyncScopeConfig {
	return SyncScopeConfig{
		Accounts:                  true,
		BYOK:                      true,
		IncludeAccountCredentials: new(true),
		IncludeAccountProxy:       false,
		IncludePasswordSecrets:    new(true),
	}
}

// SyncTargetConfig 保存非敏感的同步目标配置（写入本机独立配置，不含密码/Secret/口令）。
type SyncTargetConfig struct {
	Backend             string          `json:"backend"` // github | gitee | local | webdav | s3
	Preset              string          `json:"preset"`
	DisplayName         string          `json:"display_name"`
	LocalPath           string          `json:"local_path,omitempty"`
	Endpoint            string          `json:"endpoint,omitempty"`
	Bucket              string          `json:"bucket,omitempty"`
	Region              string          `json:"region,omitempty"`
	Repo                string          `json:"repo,omitempty"`   // Git 私有仓库（GitHub / Gitee）owner/repo
	Branch              string          `json:"branch,omitempty"` // Git 仓库分支（留空自动取默认分支）
	Prefix              string          `json:"prefix,omitempty"`
	PathStyle           bool            `json:"path_style,omitempty"`
	WebDAVCompatibility *bool           `json:"webdav_compatibility,omitempty"` // 未指定时仅 NAS 预设启用串行短连接
	Username            string          `json:"username,omitempty"`             // WebDAV 账号或 S3 Access Key
	NetworkMode         string          `json:"network_mode"`                   // direct | follow_studio
	EncryptionMode      string          `json:"encryption_mode"`                // encrypted | none
	Scope               SyncScopeConfig `json:"scope"`
}

// CanReuseSecret 限制访问凭据只能复用于相同服务和账号。Git 服务有各自固定的 API 域名。
func (c SyncTargetConfig) CanReuseSecret(next SyncTargetConfig) bool {
	if c.Backend != next.Backend {
		return false
	}
	switch c.Backend {
	case SyncBackendGitHub, SyncBackendGitee:
		return true
	case SyncBackendWebDAV, SyncBackendS3:
		if strings.TrimSpace(next.Username) != strings.TrimSpace(c.Username) {
			return false
		}
		a, err := url.Parse(strings.TrimSpace(c.Endpoint))
		if err != nil || a.Hostname() == "" || a.User != nil || (a.Scheme != "http" && a.Scheme != "https") {
			return false
		}
		b, err := url.Parse(strings.TrimSpace(next.Endpoint))
		return err == nil && b.User == nil && a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host)
	}
	return false
}

// SyncTargetSaveRequest 表示前端提交的存储配置与加密口令保存/测试请求。
type SyncTargetSaveRequest struct {
	Config                 SyncTargetConfig `json:"config"`
	Secret                 string           `json:"secret,omitempty"`
	KeepExistingSecret     bool             `json:"keep_existing_secret"`
	Passphrase             string           `json:"passphrase,omitempty"`
	KeepExistingPassphrase bool             `json:"keep_existing_passphrase"`
	ChangePassphrase       bool             `json:"change_passphrase,omitempty"`
	TestConnection         bool             `json:"test_connection"`
}

// SyncConnectionTestResult 描述测试远端/目录读写权限的结果。
type SyncConnectionTestResult struct {
	Success              bool   `json:"success"`
	RemoteInitialized    bool   `json:"remote_initialized"`
	RemoteEncryptionMode string `json:"remote_encryption_mode,omitempty"`
	LatencyMs            int64  `json:"latency_ms"`
	Message              string `json:"message,omitempty"`
}

// SyncTargetStatus 向前端展示本机同步配置、上次同步摘要与本地资产统计（不含敏感凭据）。
type SyncTargetStatus struct {
	Configured                    bool             `json:"configured"`
	HasSecret                     bool             `json:"has_secret"`
	HasPassphrase                 bool             `json:"has_passphrase"`
	Config                        SyncTargetConfig `json:"config"`
	MachineID                     string           `json:"machine_id"`
	MachineName                   string           `json:"machine_name"`
	LastSyncAt                    int64            `json:"last_sync_at"`
	LastSyncMachine               string           `json:"last_sync_machine,omitempty"`
	LastSyncSummary               string           `json:"last_sync_summary,omitempty"`
	LocalAccountCount             int              `json:"local_account_count"`
	LocalPasswordBookExists       bool             `json:"local_password_book_exists"`
	LocalPasswordBookLocked       bool             `json:"local_password_book_locked"`
	LocalPasswordBookCount        int              `json:"local_password_book_count"`
	LocalBrowserProfileCount      int              `json:"local_browser_profile_count"`
	LocalProviderCount            int              `json:"local_provider_count"`
	LocalBindingCount             int              `json:"local_binding_count"`
	LocalVariantCount             int              `json:"local_variant_count"`
	LocalPendingChanges           int              `json:"local_pending_changes"`
	LocalCredentialsFileProviders []string         `json:"local_credentials_file_providers"`
	LastBackupDir                 string           `json:"last_backup_dir,omitempty"`
}

// SyncAccountDiffItem 描述单个账号在同步或恢复预览中的变化明细。
type SyncAccountDiffItem struct {
	AccountKey               string   `json:"account_key"`
	Email                    string   `json:"email"`
	Name                     string   `json:"name,omitempty"`
	Tier                     string   `json:"tier,omitempty"`
	Tags                     []string `json:"tags"`
	Action                   string   `json:"action"`
	Detail                   string   `json:"detail,omitempty"`
	SourceMachine            string   `json:"source_machine,omitempty"`
	LocalUpdatedAt           int64    `json:"local_updated_at,omitempty"`
	RemoteUpdatedAt          int64    `json:"remote_updated_at,omitempty"`
	CredentialChanged        bool     `json:"credential_changed,omitempty"`
	BrowserAction            string   `json:"browser_action,omitempty"`
	BrowserNeedsConfirmation bool     `json:"browser_needs_confirmation,omitempty"`
}

// SyncBYOKPreview 描述 BYOK 服务商、路由绑定与调度策略的同步预览。
type SyncBYOKPreview struct {
	ProvidersLocal          int      `json:"providers_local"`
	ProvidersRemote         int      `json:"providers_remote"`
	BindingsLocal           int      `json:"bindings_local"`
	BindingsRemote          int      `json:"bindings_remote"`
	VariantsLocal           int      `json:"variants_local"`
	VariantsRemote          int      `json:"variants_remote"`
	RelayStrategyLocal      string   `json:"relay_strategy_local,omitempty"`
	RelayStrategyRemote     string   `json:"relay_strategy_remote,omitempty"`
	Action                  string   `json:"action"`
	Conflict                bool     `json:"conflict"`
	LocalUpdatedAt          int64    `json:"local_updated_at,omitempty"`
	RemoteUpdatedAt         int64    `json:"remote_updated_at,omitempty"`
	RemoteMachine           string   `json:"remote_machine,omitempty"`
	Summary                 string   `json:"summary,omitempty"`
	SkippedCredentialsFiles []string `json:"skipped_credentials_files"`
}

// SyncPreviewResult 是一次远端比对后的完整同步预览。
type SyncPreviewResult struct {
	TargetLabel           string                   `json:"target_label"`
	Backend               string                   `json:"backend"`
	Encrypted             bool                     `json:"encrypted"`
	RemoteInitialized     bool                     `json:"remote_initialized"`
	RemoteMachineName     string                   `json:"remote_machine_name,omitempty"`
	RemoteUpdatedAt       int64                    `json:"remote_updated_at,omitempty"`
	EstimatedPayloadBytes int64                    `json:"estimated_payload_bytes"`
	Scope                 SyncScopeConfig          `json:"scope"`
	Accounts              []SyncAccountDiffItem    `json:"accounts"`
	AccountsAddedLocal    int                      `json:"accounts_added_local"`
	AccountsUpdatedLocal  int                      `json:"accounts_updated_local"`
	AccountsDeletedLocal  int                      `json:"accounts_deleted_local"`
	AccountsPushedRemote  int                      `json:"accounts_pushed_remote"`
	AccountsDeletedRemote int                      `json:"accounts_deleted_remote"`
	AccountsUnchanged     int                      `json:"accounts_unchanged"`
	AccountMetaChanged    bool                     `json:"account_meta_changed"`
	BrowsersPulled        int                      `json:"browsers_pulled"`
	BrowsersPushed        int                      `json:"browsers_pushed"`
	BrowserConflicts      int                      `json:"browser_conflicts"`
	PasswordBook          SyncPasswordBookPreview  `json:"password_book"`
	BrowserBundle         SyncBrowserBundlePreview `json:"browser_bundle"`
	BYOK                  SyncBYOKPreview          `json:"byok"`
	Warnings              []string                 `json:"warnings"`
	HasChanges            bool                     `json:"has_changes"`
}

// SyncExecuteRequest 是用户确认后的同步执行参数。
type SyncExecuteRequest struct {
	Scope                     SyncScopeConfig `json:"scope"`
	BYOKConflictResolution    string          `json:"byok_conflict_resolution,omitempty"`
	BrowserConflictResolution string          `json:"browser_conflict_resolution,omitempty"`
	PasswordBookMaster        string          `json:"password_book_master,omitempty"`
}

// SyncExecuteResult 是同步执行完成后的汇总报告。
type SyncExecuteResult struct {
	SyncedAt            int64            `json:"synced_at"`
	AccountsAdded       int              `json:"accounts_added"`
	AccountsUpdated     int              `json:"accounts_updated"`
	AccountsDeleted     int              `json:"accounts_deleted"`
	AccountsPushed      int              `json:"accounts_pushed"`
	PasswordBookAdded   int              `json:"password_book_added"`
	PasswordBookUpdated int              `json:"password_book_updated"`
	PasswordBookAction  string           `json:"password_book_action,omitempty"`
	BrowserBundleAction string           `json:"browser_bundle_action,omitempty"`
	BYOKAction          string           `json:"byok_action"`
	BackupDir           string           `json:"backup_dir,omitempty"`
	Warnings            []string         `json:"warnings"`
	Status              SyncTargetStatus `json:"status"`
}

// EncryptedBackupExportRequest 是导出本地备份 (.agysync) 的请求（支持用户选择是否加密）。
type EncryptedBackupExportRequest struct {
	Scope              SyncScopeConfig `json:"scope"`
	Encrypted          *bool           `json:"encrypted,omitempty"`
	Passphrase         string          `json:"passphrase,omitempty"`
	UseVaultPassphrase bool            `json:"use_vault_passphrase"`
	PasswordBookMaster string          `json:"password_book_master,omitempty"`
	Title              string          `json:"title,omitempty"`
}

// EncryptedBackupExportResult 是离线加密备份导出的结果。
type EncryptedBackupExportResult struct {
	FilePath                   string   `json:"file_path"`
	SizeBytes                  int64    `json:"size_bytes"`
	AccountCount               int      `json:"account_count"`
	IncludedAccountCredentials bool     `json:"included_account_credentials"`
	BrowserCount               int      `json:"browser_count"`
	BrowserProfileCount        int      `json:"browser_profile_count"`
	PasswordBookCount          int      `json:"password_book_count"`
	IncludedPasswordSecrets    bool     `json:"included_password_secrets"`
	ProviderCount              int      `json:"provider_count"`
	BindingCount               int      `json:"binding_count"`
	SkippedCredentialsFiles    []string `json:"skipped_credentials_files"`
}

// EncryptedBackupInspectRequest 是解密预览离线备份文件的请求。
type EncryptedBackupInspectRequest struct {
	FilePath           string `json:"file_path"`
	Passphrase         string `json:"passphrase,omitempty"`
	UseVaultPassphrase bool   `json:"use_vault_passphrase"`
	PasswordBookMaster string `json:"password_book_master,omitempty"`
}

// EncryptedBackupInspectResult 是读取离线备份后与当前本机比对的预览结果。
type EncryptedBackupInspectResult struct {
	FilePath                string                `json:"file_path"`
	FormatVersion           int                   `json:"format_version"`
	Encrypted               bool                  `json:"encrypted"`
	CreatedAt               int64                 `json:"created_at"`
	SourceMachine           string                `json:"source_machine,omitempty"`
	SizeBytes               int64                 `json:"size_bytes"`
	HasAccounts             bool                  `json:"has_accounts"`
	HasAccountCredentials   bool                  `json:"has_account_credentials"`
	BrowserCount            int                   `json:"browser_count"`
	HasBrowserBundle        bool                  `json:"has_browser_bundle"`
	BrowserProfileCount     int                   `json:"browser_profile_count"`
	BrowserLaunchURLCount   int                   `json:"browser_launch_url_count"`
	HasPasswordBook         bool                  `json:"has_password_book"`
	HasPasswordSecrets      bool                  `json:"has_password_secrets"`
	PasswordBookCount       int                   `json:"password_book_count"`
	PasswordBookAdded       int                   `json:"password_book_added"`
	PasswordBookUpdated     int                   `json:"password_book_updated"`
	PasswordBookUnchanged   int                   `json:"password_book_unchanged"`
	LocalPasswordBookLocked bool                  `json:"local_password_book_locked"`
	HasBYOK                 bool                  `json:"has_byok"`
	Accounts                []SyncAccountDiffItem `json:"accounts"`
	AccountsAdded           int                   `json:"accounts_added"`
	AccountsUpdated         int                   `json:"accounts_updated"`
	AccountsTombstoned      int                   `json:"accounts_tombstoned"`
	AccountsUnchanged       int                   `json:"accounts_unchanged"`
	BYOK                    SyncBYOKPreview       `json:"byok"`
	Warnings                []string              `json:"warnings"`
}

// EncryptedBackupImportRequest 是合并恢复本地加密备份文件的请求。
type EncryptedBackupImportRequest struct {
	FilePath                  string `json:"file_path"`
	Passphrase                string `json:"passphrase,omitempty"`
	UseVaultPassphrase        bool   `json:"use_vault_passphrase"`
	ImportAccounts            bool   `json:"import_accounts"`
	IncludeAccountCredentials *bool  `json:"include_account_credentials,omitempty"`
	ImportBYOK                bool   `json:"import_byok"`
	ImportPasswordBook        bool   `json:"import_password_book"`
	IncludePasswordSecrets    *bool  `json:"include_password_secrets,omitempty"`
	ImportBrowserBundle       bool   `json:"import_browser_bundle"`
	IncludeAccountProxy       bool   `json:"include_account_proxy"`
	IncludeAccountBrowser     bool   `json:"include_account_browser"`
	ApplyTombstones           bool   `json:"apply_tombstones"`
	PasswordBookMaster        string `json:"password_book_master,omitempty"`
}

// IncludesAccountCredentials 返回恢复账号时是否覆盖/写入 OAuth Refresh Token（默认 true）。
func (r EncryptedBackupImportRequest) IncludesAccountCredentials() bool {
	return r.IncludeAccountCredentials == nil || *r.IncludeAccountCredentials
}

// IncludesPasswordSecrets 返回恢复密码本时是否写入登录密码与 2FA 密钥（默认 true）。
func (r EncryptedBackupImportRequest) IncludesPasswordSecrets() bool {
	return r.IncludePasswordSecrets == nil || *r.IncludePasswordSecrets
}

// EncryptedBackupImportResult 是合并恢复离线备份的结果。
type EncryptedBackupImportResult struct {
	RestoredAt              int64    `json:"restored_at"`
	AccountsAdded           int      `json:"accounts_added"`
	AccountsUpdated         int      `json:"accounts_updated"`
	AccountsDeleted         int      `json:"accounts_deleted"`
	BYOKRestored            bool     `json:"byok_restored"`
	BrowsersRestored        int      `json:"browsers_restored"`
	BrowserProfilesRestored int      `json:"browser_profiles_restored"`
	PasswordBookAdded       int      `json:"password_book_added"`
	PasswordBookUpdated     int      `json:"password_book_updated"`
	BackupDir               string   `json:"backup_dir,omitempty"`
	Warnings                []string `json:"warnings"`
}
