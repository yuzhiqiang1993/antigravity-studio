package control

import (
	"net/http"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type syncArchiveExportControlRequest struct {
	FilePath                  string `json:"file_path"`
	Accounts                  *bool  `json:"accounts,omitempty"`
	BYOK                      *bool  `json:"byok,omitempty"`
	PasswordBook              *bool  `json:"password_book,omitempty"`
	BrowserProfiles           *bool  `json:"browser_profiles,omitempty"`
	IncludeAccountCredentials *bool  `json:"include_account_credentials,omitempty"`
	IncludeAccountProxy       *bool  `json:"include_account_proxy,omitempty"`
	IncludeAccountBrowser     *bool  `json:"include_account_browser,omitempty"`
	IncludePasswordSecrets    *bool  `json:"include_password_secrets,omitempty"`
	Encrypted                 *bool  `json:"encrypted,omitempty"`
	Passphrase                string `json:"passphrase,omitempty"`
	PassphraseEnv             string `json:"passphrase_env,omitempty"`
	UseVaultPassphrase        bool   `json:"use_vault_passphrase,omitempty"`
	PasswordBookMaster        string `json:"password_book_master,omitempty"`
	BookPasswordEnv           string `json:"book_password_env,omitempty"`
	Confirm                   bool   `json:"confirm,omitempty"`
}

type syncArchiveInspectControlRequest struct {
	FilePath           string `json:"file_path"`
	Passphrase         string `json:"passphrase,omitempty"`
	PassphraseEnv      string `json:"passphrase_env,omitempty"`
	UseVaultPassphrase bool   `json:"use_vault_passphrase,omitempty"`
	PasswordBookMaster string `json:"password_book_master,omitempty"`
	BookPasswordEnv    string `json:"book_password_env,omitempty"`
}

type syncArchiveImportControlRequest struct {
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

type syncArchiveExportResponse struct {
	FilePath                   string `json:"file_path"`
	SizeBytes                  int64  `json:"size_bytes"`
	AccountCount               int    `json:"account_count"`
	IncludedAccountCredentials bool   `json:"included_account_credentials"`
	BrowserCount               int    `json:"browser_count"`
	BrowserProfileCount        int    `json:"browser_profile_count"`
	PasswordBookCount          int    `json:"password_book_count"`
	IncludedPasswordSecrets    bool   `json:"included_password_secrets"`
	ProviderCount              int    `json:"provider_count"`
	BindingCount               int    `json:"binding_count"`
	SkippedCredentialsFiles    int    `json:"skipped_credentials_files"`
}

type syncArchiveInspectResponse struct {
	FilePath                string                      `json:"file_path"`
	FormatVersion           int                         `json:"format_version"`
	Encrypted               bool                        `json:"encrypted"`
	CreatedAt               int64                       `json:"created_at"`
	SourceMachine           string                      `json:"source_machine,omitempty"`
	SizeBytes               int64                       `json:"size_bytes"`
	HasAccounts             bool                        `json:"has_accounts"`
	HasAccountCredentials   bool                        `json:"has_account_credentials"`
	AccountsAdded           int                         `json:"accounts_added"`
	AccountsUpdated         int                         `json:"accounts_updated"`
	AccountsTombstoned      int                         `json:"accounts_tombstoned"`
	AccountsUnchanged       int                         `json:"accounts_unchanged"`
	Accounts                []model.SyncAccountDiffItem `json:"accounts"`
	HasPasswordBook         bool                        `json:"has_password_book"`
	HasPasswordSecrets      bool                        `json:"has_password_secrets"`
	PasswordBookCount       int                         `json:"password_book_count"`
	PasswordBookAdded       int                         `json:"password_book_added"`
	PasswordBookUpdated     int                         `json:"password_book_updated"`
	PasswordBookUnchanged   int                         `json:"password_book_unchanged"`
	LocalPasswordBookLocked bool                        `json:"local_password_book_locked"`
	HasBrowserBundle        bool                        `json:"has_browser_bundle"`
	BrowserCount            int                         `json:"browser_count"`
	BrowserProfileCount     int                         `json:"browser_profile_count"`
	BrowserLaunchURLCount   int                         `json:"browser_launch_url_count"`
	HasBYOK                 bool                        `json:"has_byok"`
	BYOKAction              string                      `json:"byok_action,omitempty"`
	BYOKSummary             string                      `json:"byok_summary,omitempty"`
	Warnings                []string                    `json:"warnings"`
}

type syncArchiveImportResponse struct {
	RestoredAt              int64    `json:"restored_at"`
	AccountsAdded           int      `json:"accounts_added"`
	AccountsUpdated         int      `json:"accounts_updated"`
	AccountsDeleted         int      `json:"accounts_deleted"`
	PasswordBookAdded       int      `json:"password_book_added"`
	PasswordBookUpdated     int      `json:"password_book_updated"`
	BrowsersRestored        int      `json:"browsers_restored"`
	BrowserProfilesRestored int      `json:"browser_profiles_restored"`
	BYOKRestored            bool     `json:"byok_restored"`
	HasBackup               bool     `json:"has_backup"`
	Warnings                []string `json:"warnings"`
}

func (s *Server) handleSyncArchiveExport(w http.ResponseWriter, r *http.Request) {
	var req syncArchiveExportControlRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "离线备份导出参数格式无效")
		return
	}
	if req.PassphraseEnv != "" || req.BookPasswordEnv != "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请使用新版 studioctl 或 MCP 在调用端读取 STUDIO_SYNC_ 环境变量")
		return
	}
	targetPath := strings.TrimSpace(req.FilePath)
	if targetPath == "" || !filepath.IsAbs(targetPath) {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供绝对路径作为备份输出文件（建议以 .agysync 结尾）")
		return
	}
	encrypted := req.Encrypted == nil || *req.Encrypted
	if !encrypted && !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"导出未加密备份文件会以明文 JSON 保存勾选内容，请向用户确认后传入 confirm=true",
			"确认导出未加密备份后请追加 --confirm")
		return
	}
	cur, err := s.studioService.GetSyncStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SYNC_STATUS_FAILED", "无法读取当前备份范围配置")
		return
	}
	scope := mergeArchiveExportScope(cur.Config.Scope, req)
	res, err := s.studioService.ExportEncryptedBackupToPath(targetPath, model.EncryptedBackupExportRequest{
		Scope:              scope,
		Encrypted:          &encrypted,
		Passphrase:         req.Passphrase,
		UseVaultPassphrase: req.UseVaultPassphrase,
		PasswordBookMaster: req.PasswordBookMaster,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "SYNC_EXPORT_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "sync_export", "外部 AI 已导出本地备份文件", filepath.Base(res.FilePath))
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(syncArchiveExportResponse{
		FilePath: res.FilePath, SizeBytes: res.SizeBytes,
		AccountCount: res.AccountCount, IncludedAccountCredentials: res.IncludedAccountCredentials,
		BrowserCount: res.BrowserCount, BrowserProfileCount: res.BrowserProfileCount,
		PasswordBookCount: res.PasswordBookCount, IncludedPasswordSecrets: res.IncludedPasswordSecrets,
		ProviderCount: res.ProviderCount, BindingCount: res.BindingCount,
		SkippedCredentialsFiles: len(res.SkippedCredentialsFiles),
	})})
}

func mergeArchiveExportScope(base model.SyncScopeConfig, req syncArchiveExportControlRequest) model.SyncScopeConfig {
	scope := base
	if req.Accounts != nil {
		scope.Accounts = *req.Accounts
	}
	if req.BYOK != nil {
		scope.BYOK = *req.BYOK
	}
	if req.PasswordBook != nil {
		scope.PasswordBook = *req.PasswordBook
	}
	if req.BrowserProfiles != nil {
		scope.BrowserProfiles = *req.BrowserProfiles
	}
	if req.IncludeAccountCredentials != nil {
		scope.IncludeAccountCredentials = req.IncludeAccountCredentials
	}
	if req.IncludeAccountProxy != nil {
		scope.IncludeAccountProxy = *req.IncludeAccountProxy
	}
	if req.IncludeAccountBrowser != nil {
		scope.IncludeAccountBrowser = *req.IncludeAccountBrowser
	}
	if req.IncludePasswordSecrets != nil {
		scope.IncludePasswordSecrets = req.IncludePasswordSecrets
	}
	return scope
}

func (s *Server) handleSyncArchiveInspect(w http.ResponseWriter, r *http.Request) {
	var req syncArchiveInspectControlRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "备份预览参数格式无效")
		return
	}
	if req.PassphraseEnv != "" || req.BookPasswordEnv != "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请使用新版 studioctl 或 MCP 在调用端读取 STUDIO_SYNC_ 环境变量")
		return
	}
	filePath := strings.TrimSpace(req.FilePath)
	if filePath == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要检查的 .agysync 备份文件路径")
		return
	}
	res, err := s.studioService.InspectEncryptedBackup(model.EncryptedBackupInspectRequest{
		FilePath:           filePath,
		Passphrase:         req.Passphrase,
		UseVaultPassphrase: req.UseVaultPassphrase,
		PasswordBookMaster: req.PasswordBookMaster,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "SYNC_INSPECT_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(syncArchiveInspectResponse{
		FilePath: res.FilePath, FormatVersion: res.FormatVersion, Encrypted: res.Encrypted,
		CreatedAt: res.CreatedAt, SourceMachine: res.SourceMachine, SizeBytes: res.SizeBytes,
		HasAccounts: res.HasAccounts, HasAccountCredentials: res.HasAccountCredentials,
		AccountsAdded: res.AccountsAdded, AccountsUpdated: res.AccountsUpdated,
		AccountsTombstoned: res.AccountsTombstoned, AccountsUnchanged: res.AccountsUnchanged,
		Accounts:        res.Accounts,
		HasPasswordBook: res.HasPasswordBook, HasPasswordSecrets: res.HasPasswordSecrets,
		PasswordBookCount: res.PasswordBookCount, PasswordBookAdded: res.PasswordBookAdded,
		PasswordBookUpdated: res.PasswordBookUpdated, PasswordBookUnchanged: res.PasswordBookUnchanged,
		LocalPasswordBookLocked: res.LocalPasswordBookLocked,
		HasBrowserBundle:        res.HasBrowserBundle, BrowserCount: res.BrowserCount,
		BrowserProfileCount: res.BrowserProfileCount, BrowserLaunchURLCount: res.BrowserLaunchURLCount,
		HasBYOK: res.HasBYOK, BYOKAction: res.BYOK.Action, BYOKSummary: res.BYOK.Summary,
		Warnings: res.Warnings,
	})})
}

func (s *Server) handleSyncArchiveImport(w http.ResponseWriter, r *http.Request) {
	var req syncArchiveImportControlRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "备份恢复参数格式无效")
		return
	}
	if req.PassphraseEnv != "" || req.BookPasswordEnv != "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请使用新版 studioctl 或 MCP 在调用端读取 STUDIO_SYNC_ 环境变量")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"从备份文件恢复会合并写入本机账号、密码本、浏览器配置或 BYOK。请先运行 studioctl sync inspect --file PATH --json 预览内容，经用户确认后传入 confirm=true",
			"先预览备份: studioctl sync inspect --file PATH --json",
			"确认后恢复: studioctl sync import --file PATH --confirm --json")
		return
	}
	filePath := strings.TrimSpace(req.FilePath)
	if filePath == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要恢复的 .agysync 备份文件路径")
		return
	}
	inspect, err := s.studioService.InspectEncryptedBackup(model.EncryptedBackupInspectRequest{
		FilePath:           filePath,
		Passphrase:         req.Passphrase,
		UseVaultPassphrase: req.UseVaultPassphrase,
		PasswordBookMaster: req.PasswordBookMaster,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "SYNC_IMPORT_FAILED", err.Error())
		return
	}
	importReq := buildArchiveImportRequest(req, inspect)
	res, err := s.studioService.ImportEncryptedBackup(importReq)
	if err != nil {
		writeError(w, http.StatusBadRequest, "SYNC_IMPORT_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "sync_import", "外部 AI 已从备份文件恢复数据", filepath.Base(filePath))
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(syncArchiveImportResponse{
		RestoredAt: res.RestoredAt, AccountsAdded: res.AccountsAdded, AccountsUpdated: res.AccountsUpdated,
		AccountsDeleted: res.AccountsDeleted, PasswordBookAdded: res.PasswordBookAdded, PasswordBookUpdated: res.PasswordBookUpdated,
		BrowsersRestored: res.BrowsersRestored, BrowserProfilesRestored: res.BrowserProfilesRestored,
		BYOKRestored: res.BYOKRestored, HasBackup: strings.TrimSpace(res.BackupDir) != "", Warnings: res.Warnings,
	})})
}

func buildArchiveImportRequest(req syncArchiveImportControlRequest, inspect model.EncryptedBackupInspectResult) model.EncryptedBackupImportRequest {
	hasExplicit := req.ImportAccounts != nil || req.ImportBYOK != nil || req.ImportPasswordBook != nil || req.ImportBrowserBundle != nil
	pick := func(explicit *bool, fallback bool) bool {
		if explicit != nil {
			return *explicit
		}
		if hasExplicit {
			return false
		}
		return fallback
	}
	importAccounts := pick(req.ImportAccounts, inspect.HasAccounts)
	importBrowserBundle := pick(req.ImportBrowserBundle, inspect.HasBrowserBundle)
	importPasswordBook := pick(req.ImportPasswordBook, inspect.HasPasswordBook)
	importBYOK := pick(req.ImportBYOK, inspect.HasBYOK)
	return model.EncryptedBackupImportRequest{
		FilePath:                  strings.TrimSpace(req.FilePath),
		Passphrase:                req.Passphrase,
		UseVaultPassphrase:        req.UseVaultPassphrase,
		PasswordBookMaster:        req.PasswordBookMaster,
		ImportAccounts:            importAccounts,
		IncludeAccountCredentials: req.IncludeAccountCredentials,
		IncludeAccountProxy:       importAccounts && req.IncludeAccountProxy,
		IncludeAccountBrowser:     importAccounts && (req.IncludeAccountBrowser || (!hasExplicit && inspect.BrowserCount > 0)),
		ImportPasswordBook:        importPasswordBook,
		IncludePasswordSecrets:    req.IncludePasswordSecrets,
		ImportBrowserBundle:       importBrowserBundle,
		ImportBYOK:                importBYOK,
		ApplyTombstones:           importAccounts && req.ApplyTombstones,
	}
}
