package wire

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type SyncScopeRequest struct {
	Accounts                  *bool `json:"accounts,omitempty"`
	BYOK                      *bool `json:"byok,omitempty"`
	PasswordBook              *bool `json:"password_book,omitempty"`
	BrowserProfiles           *bool `json:"browser_profiles,omitempty"`
	IncludeAccountCredentials *bool `json:"include_account_credentials,omitempty"`
	IncludeAccountProxy       *bool `json:"include_account_proxy,omitempty"`
	IncludeAccountBrowser     *bool `json:"include_account_browser,omitempty"`
	IncludePasswordSecrets    *bool `json:"include_password_secrets,omitempty"`
}

func (r SyncScopeRequest) HasAny() bool {
	return r.Accounts != nil || r.BYOK != nil || r.PasswordBook != nil || r.BrowserProfiles != nil ||
		r.IncludeAccountCredentials != nil || r.IncludeAccountProxy != nil || r.IncludeAccountBrowser != nil || r.IncludePasswordSecrets != nil
}

func (r SyncScopeRequest) ApplyTo(base model.SyncScopeConfig) model.SyncScopeConfig {
	scope := base
	if r.Accounts != nil {
		scope.Accounts = *r.Accounts
	}
	if r.BYOK != nil {
		scope.BYOK = *r.BYOK
	}
	if r.PasswordBook != nil {
		scope.PasswordBook = *r.PasswordBook
	}
	if r.BrowserProfiles != nil {
		scope.BrowserProfiles = *r.BrowserProfiles
	}
	if r.IncludeAccountCredentials != nil {
		scope.IncludeAccountCredentials = r.IncludeAccountCredentials
	}
	if r.IncludeAccountProxy != nil {
		scope.IncludeAccountProxy = *r.IncludeAccountProxy
	}
	if r.IncludeAccountBrowser != nil {
		scope.IncludeAccountBrowser = *r.IncludeAccountBrowser
	}
	if r.IncludePasswordSecrets != nil {
		scope.IncludePasswordSecrets = r.IncludePasswordSecrets
	}
	return scope
}

type SyncTargetRequest struct {
	Backend                string                 `json:"backend,omitempty"`
	Preset                 string                 `json:"preset,omitempty"`
	DisplayName            string                 `json:"display_name,omitempty"`
	LocalPath              string                 `json:"local_path,omitempty"`
	Endpoint               string                 `json:"endpoint,omitempty"`
	Bucket                 string                 `json:"bucket,omitempty"`
	Region                 string                 `json:"region,omitempty"`
	Repo                   string                 `json:"repo,omitempty"`
	Branch                 string                 `json:"branch,omitempty"`
	Prefix                 string                 `json:"prefix,omitempty"`
	PathStyle              *bool                  `json:"path_style,omitempty"`
	WebDAVCompatibility    *bool                  `json:"webdav_compatibility,omitempty"`
	Username               string                 `json:"username,omitempty"`
	NetworkMode            string                 `json:"network_mode,omitempty"`
	EncryptionMode         string                 `json:"encryption_mode,omitempty"`
	Scope                  *model.SyncScopeConfig `json:"scope,omitempty"`
	Secret                 string                 `json:"secret,omitempty"`
	SecretEnv              string                 `json:"secret_env,omitempty"`
	KeepExistingSecret     *bool                  `json:"keep_existing_secret,omitempty"`
	Passphrase             string                 `json:"passphrase,omitempty"`
	PassphraseEnv          string                 `json:"passphrase_env,omitempty"`
	KeepExistingPassphrase *bool                  `json:"keep_existing_passphrase,omitempty"`
	ChangePassphrase       bool                   `json:"change_passphrase,omitempty"`
	TestConnection         bool                   `json:"test_connection,omitempty"`
	TestOnly               bool                   `json:"test_only,omitempty"`
	Confirm                bool                   `json:"confirm,omitempty"`
}

type SyncExecuteRequest struct {
	Scope                     *model.SyncScopeConfig `json:"scope,omitempty"`
	BYOKConflictResolution    string                 `json:"byok_conflict_resolution,omitempty"`
	BrowserConflictResolution string                 `json:"browser_conflict_resolution,omitempty"`
	PasswordBookMaster        string                 `json:"password_book_master,omitempty"`
	BookPasswordEnv           string                 `json:"book_password_env,omitempty"`
	Confirm                   bool                   `json:"confirm"`
}

type SyncArchiveExportRequest struct {
	FilePath string `json:"file_path"`
	SyncScopeRequest
	Encrypted          *bool  `json:"encrypted,omitempty"`
	Passphrase         string `json:"passphrase,omitempty"`
	PassphraseEnv      string `json:"passphrase_env,omitempty"`
	UseVaultPassphrase bool   `json:"use_vault_passphrase,omitempty"`
	PasswordBookMaster string `json:"password_book_master,omitempty"`
	BookPasswordEnv    string `json:"book_password_env,omitempty"`
	Confirm            bool   `json:"confirm,omitempty"`
}

type SyncArchiveInspectRequest struct {
	FilePath           string `json:"file_path"`
	Passphrase         string `json:"passphrase,omitempty"`
	PassphraseEnv      string `json:"passphrase_env,omitempty"`
	UseVaultPassphrase bool   `json:"use_vault_passphrase,omitempty"`
	PasswordBookMaster string `json:"password_book_master,omitempty"`
	BookPasswordEnv    string `json:"book_password_env,omitempty"`
}

type SyncArchiveImportRequest struct {
	FilePath                  string `json:"file_path"`
	Passphrase                string `json:"passphrase,omitempty"`
	PassphraseEnv             string `json:"passphrase_env,omitempty"`
	UseVaultPassphrase        bool   `json:"use_vault_passphrase,omitempty"`
	PasswordBookMaster        string `json:"password_book_master,omitempty"`
	BookPasswordEnv           string `json:"book_password_env,omitempty"`
	ImportAccounts            *bool  `json:"import_accounts,omitempty"`
	IncludeAccountCredentials *bool  `json:"include_account_credentials,omitempty"`
	IncludeAccountProxy       bool   `json:"include_account_proxy,omitempty"`
	IncludeAccountBrowser     bool   `json:"include_account_browser,omitempty"`
	ImportPasswordBook        *bool  `json:"import_password_book,omitempty"`
	IncludePasswordSecrets    *bool  `json:"include_password_secrets,omitempty"`
	ImportBrowserBundle       *bool  `json:"import_browser_bundle,omitempty"`
	ImportBYOK                *bool  `json:"import_byok,omitempty"`
	ApplyTombstones           bool   `json:"apply_tombstones,omitempty"`
	Confirm                   bool   `json:"confirm"`
}
