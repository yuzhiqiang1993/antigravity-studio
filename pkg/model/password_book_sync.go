package model

// PasswordBookBackupEntry 是密码本跨机备份与同步的可移植条目结构。
// 关联的托管浏览器环境通过 ProfileKey（即 BrowserProfileKey/SyncID）映射，不携带本机绝对目录路径。
type PasswordBookBackupEntry struct {
	Email            string               `json:"email"`
	Phone            string               `json:"phone,omitempty"`
	RecoveryEmail    string               `json:"recovery_email,omitempty"`
	Note             string               `json:"note,omitempty"`
	Status           string               `json:"status,omitempty"`
	CoolingStart     int64                `json:"cooling_start,omitempty"`
	CoolingDays      int                  `json:"cooling_days,omitempty"`
	Password         string               `json:"password,omitempty"`
	TOTPSecret       string               `json:"totp_secret,omitempty"`
	HasPassword      bool                 `json:"has_password,omitempty"`
	HasTOTP          bool                 `json:"has_totp,omitempty"`
	Candidates       []BrowserCustomProxy `json:"candidates,omitempty"`
	ProfileKey       string               `json:"profile_key,omitempty"`
	ProfileMode      string               `json:"profile_mode,omitempty"`
	ProfileBrowserID string               `json:"profile_browser_id,omitempty"`
	ProfileDirectory string               `json:"profile_directory,omitempty"`
}

// SyncPasswordBookPreview 描述密码本在同步预览中的双向差异摘要（不含明文密码与 2FA 密钥）。
type SyncPasswordBookPreview struct {
	EntriesLocal     int    `json:"entries_local"`
	EntriesRemote    int    `json:"entries_remote"`
	AddedLocal       int    `json:"added_local"`
	UpdatedLocal     int    `json:"updated_local"`
	PushedRemote     int    `json:"pushed_remote"`
	Action           string `json:"action"`
	Summary          string `json:"summary,omitempty"`
	HasRemoteSecrets bool   `json:"has_remote_secrets,omitempty"`
	LocalLocked      bool   `json:"local_locked,omitempty"`
}

// SyncBrowserBundlePreview 描述独立浏览器配置包在同步预览中的变化摘要。
type SyncBrowserBundlePreview struct {
	ProfilesLocal    int    `json:"profiles_local"`
	ProfilesRemote   int    `json:"profiles_remote"`
	BindingsLocal    int    `json:"bindings_local"`
	BindingsRemote   int    `json:"bindings_remote"`
	LaunchURLsLocal  int    `json:"launch_urls_local"`
	LaunchURLsRemote int    `json:"launch_urls_remote"`
	Action           string `json:"action"`
	Conflict         bool   `json:"conflict"`
	Summary          string `json:"summary,omitempty"`
}
