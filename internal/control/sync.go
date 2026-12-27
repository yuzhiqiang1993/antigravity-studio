package control

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type syncScopeRequest struct {
	Accounts              *bool `json:"accounts,omitempty"`
	BYOK                  *bool `json:"byok,omitempty"`
	IncludeAccountProxy   *bool `json:"include_account_proxy,omitempty"`
	IncludeAccountBrowser *bool `json:"include_account_browser,omitempty"`
}

type syncTargetControlRequest struct {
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

type syncExecuteControlRequest struct {
	Scope                     *model.SyncScopeConfig `json:"scope,omitempty"`
	BYOKConflictResolution    string                 `json:"byok_conflict_resolution,omitempty"`
	BrowserConflictResolution string                 `json:"browser_conflict_resolution,omitempty"`
	Confirm                   bool                   `json:"confirm"`
}

type syncStatusResponse struct {
	Configured               bool                  `json:"configured"`
	HasSecret                bool                  `json:"has_secret"`
	HasPassphrase            bool                  `json:"has_passphrase"`
	Backend                  string                `json:"backend,omitempty"`
	Preset                   string                `json:"preset,omitempty"`
	DisplayName              string                `json:"display_name,omitempty"`
	LocalPathConfigured      bool                  `json:"local_path_configured,omitempty"`
	Endpoint                 string                `json:"endpoint,omitempty"`
	Bucket                   string                `json:"bucket,omitempty"`
	Region                   string                `json:"region,omitempty"`
	Repo                     string                `json:"repo,omitempty"`
	Branch                   string                `json:"branch,omitempty"`
	Prefix                   string                `json:"prefix,omitempty"`
	PathStyle                bool                  `json:"path_style,omitempty"`
	WebDAVCompatibility      *bool                 `json:"webdav_compatibility,omitempty"`
	HasUsername              bool                  `json:"has_username,omitempty"`
	NetworkMode              string                `json:"network_mode,omitempty"`
	EncryptionMode           string                `json:"encryption_mode,omitempty"`
	Scope                    model.SyncScopeConfig `json:"scope"`
	LastSyncAt               int64                 `json:"last_sync_at"`
	LastSyncMachine          string                `json:"last_sync_machine,omitempty"`
	LastSyncSummary          string                `json:"last_sync_summary,omitempty"`
	LocalAccountCount        int                   `json:"local_account_count"`
	LocalProviderCount       int                   `json:"local_provider_count"`
	LocalBindingCount        int                   `json:"local_binding_count"`
	LocalVariantCount        int                   `json:"local_variant_count"`
	LocalPendingChanges      int                   `json:"local_pending_changes"`
	CredentialsFileProviders int                   `json:"credentials_file_providers"`
}

type syncTargetTestResponse struct {
	Test   model.SyncConnectionTestResult `json:"test"`
	Status *syncStatusResponse            `json:"status,omitempty"`
}

type syncExecuteResponse struct {
	SyncedAt        int64              `json:"synced_at"`
	AccountsAdded   int                `json:"accounts_added"`
	AccountsUpdated int                `json:"accounts_updated"`
	AccountsDeleted int                `json:"accounts_deleted"`
	AccountsPushed  int                `json:"accounts_pushed"`
	BYOKAction      string             `json:"byok_action"`
	HasBackup       bool               `json:"has_backup"`
	WarningCount    int                `json:"warning_count"`
	Status          syncStatusResponse `json:"status"`
}

func redactSyncEndpoint(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Hostname() == "" {
		return "[已隐藏]"
	}
	return u.Scheme + "://" + u.Host
}

func summarizeSyncStatus(st model.SyncTargetStatus) syncStatusResponse {
	return syncStatusResponse{
		Configured:               st.Configured,
		HasSecret:                st.HasSecret,
		HasPassphrase:            st.HasPassphrase,
		Backend:                  st.Config.Backend,
		Preset:                   st.Config.Preset,
		DisplayName:              st.Config.DisplayName,
		LocalPathConfigured:      strings.TrimSpace(st.Config.LocalPath) != "",
		Endpoint:                 redactSyncEndpoint(st.Config.Endpoint),
		Bucket:                   st.Config.Bucket,
		Region:                   st.Config.Region,
		Repo:                     st.Config.Repo,
		Branch:                   st.Config.Branch,
		Prefix:                   st.Config.Prefix,
		PathStyle:                st.Config.PathStyle,
		WebDAVCompatibility:      st.Config.WebDAVCompatibility,
		HasUsername:              strings.TrimSpace(st.Config.Username) != "",
		NetworkMode:              st.Config.NetworkMode,
		EncryptionMode:           st.Config.EncryptionMode,
		Scope:                    st.Config.Scope,
		LastSyncAt:               st.LastSyncAt,
		LastSyncMachine:          st.LastSyncMachine,
		LastSyncSummary:          st.LastSyncSummary,
		LocalAccountCount:        st.LocalAccountCount,
		LocalProviderCount:       st.LocalProviderCount,
		LocalBindingCount:        st.LocalBindingCount,
		LocalVariantCount:        st.LocalVariantCount,
		LocalPendingChanges:      st.LocalPendingChanges,
		CredentialsFileProviders: len(st.LocalCredentialsFileProviders),
	}
}

func (s *Server) handleSyncStatus(w http.ResponseWriter, _ *http.Request) {
	st, err := s.studioService.GetSyncStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SYNC_STATUS_FAILED", "无法读取本机备份同步状态")
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(summarizeSyncStatus(st))})
}

func (s *Server) handleSyncScope(w http.ResponseWriter, r *http.Request) {
	var req syncScopeRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "同步范围参数格式无效")
		return
	}
	if req.Accounts == nil && req.BYOK == nil && req.IncludeAccountProxy == nil && req.IncludeAccountBrowser == nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请至少指定一项同步范围（accounts、byok、include_account_proxy 或 include_account_browser）")
		return
	}
	cur, err := s.studioService.GetSyncStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SYNC_STATUS_FAILED", "无法读取当前同步配置")
		return
	}
	next := cur.Config.Scope
	if req.Accounts != nil {
		next.Accounts = *req.Accounts
	}
	if req.BYOK != nil {
		next.BYOK = *req.BYOK
	}
	if req.IncludeAccountProxy != nil {
		next.IncludeAccountProxy = *req.IncludeAccountProxy
	}
	if req.IncludeAccountBrowser != nil {
		next.IncludeAccountBrowser = *req.IncludeAccountBrowser
	}
	st, err := s.studioService.SaveSyncScope(next)
	if err != nil {
		writeError(w, http.StatusBadRequest, "SYNC_SCOPE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "sync_scope", "外部 AI 已更新备份同步范围", "")
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(summarizeSyncStatus(st))})
}

func (s *Server) handleSyncTarget(w http.ResponseWriter, r *http.Request) {
	var req syncTargetControlRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "同步目标参数格式无效")
		return
	}
	if req.SecretEnv != "" || req.PassphraseEnv != "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请使用新版 studioctl 或 MCP 在调用端读取 STUDIO_SYNC_ 环境变量")
		return
	}
	cur, err := s.studioService.GetSyncStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SYNC_STATUS_FAILED", "无法读取当前同步目标配置")
		return
	}
	saveReq := buildSyncTargetSaveRequest(cur, req)
	if !req.TestOnly && saveReq.Config.EncryptionMode == model.SyncEncryptionNone && !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"关闭加密后同步目标会以明文存储账号令牌与 API Key，请向用户确认后传入 confirm=true",
			"确认使用明文同步后请追加 --confirm")
		return
	}
	if !req.TestOnly && req.ChangePassphrase && !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"更换远端加密主口令会重写远端密钥信封，请向用户确认已牢记新口令并传入 confirm=true")
		return
	}
	if req.TestOnly {
		res, err := s.studioService.TestSyncTargetConfig(saveReq)
		if err != nil {
			writeError(w, http.StatusBadRequest, "SYNC_TARGET_TEST_FAILED", "同步目标连接或加密校验未通过，请核对配置与访问权限")
			return
		}
		writeEnvelope(w, http.StatusOK, Envelope{OK: res.Success, Data: responseData(syncTargetTestResponse{Test: res})})
		return
	}
	saved, err := s.studioService.SaveSyncTargetConfig(saveReq)
	if err != nil {
		writeError(w, http.StatusBadRequest, "SYNC_TARGET_SAVE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "sync_target", "外部 AI 已保存备份同步目标", saved.Config.Backend)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(summarizeSyncStatus(saved))})
}

func buildSyncTargetSaveRequest(cur model.SyncTargetStatus, req syncTargetControlRequest) model.SyncTargetSaveRequest {
	cfg := cur.Config
	if req.Backend != "" {
		cfg.Backend = strings.TrimSpace(req.Backend)
	}
	if req.Preset != "" {
		cfg.Preset = strings.TrimSpace(req.Preset)
	}
	if req.DisplayName != "" {
		cfg.DisplayName = strings.TrimSpace(req.DisplayName)
	}
	if req.LocalPath != "" {
		cfg.LocalPath = strings.TrimSpace(req.LocalPath)
	}
	if req.Endpoint != "" {
		cfg.Endpoint = strings.TrimSpace(req.Endpoint)
	}
	if req.Bucket != "" {
		cfg.Bucket = strings.TrimSpace(req.Bucket)
	}
	if req.Region != "" {
		cfg.Region = strings.TrimSpace(req.Region)
	}
	if req.Repo != "" {
		cfg.Repo = strings.TrimSpace(req.Repo)
	}
	if req.Branch != "" {
		cfg.Branch = strings.TrimSpace(req.Branch)
	}
	if req.Prefix != "" {
		cfg.Prefix = strings.TrimSpace(req.Prefix)
	}
	if req.PathStyle != nil {
		cfg.PathStyle = *req.PathStyle
	}
	if req.WebDAVCompatibility != nil {
		cfg.WebDAVCompatibility = req.WebDAVCompatibility
	}
	if req.Username != "" {
		cfg.Username = strings.TrimSpace(req.Username)
	}
	if req.NetworkMode != "" {
		cfg.NetworkMode = strings.TrimSpace(req.NetworkMode)
	}
	if req.EncryptionMode != "" {
		cfg.EncryptionMode = strings.TrimSpace(req.EncryptionMode)
	}
	if req.Scope != nil {
		cfg.Scope = *req.Scope
	}
	keepSecret := cur.HasSecret && req.Secret == ""
	if req.KeepExistingSecret != nil {
		keepSecret = *req.KeepExistingSecret
	}
	keepPass := cur.HasPassphrase && req.Passphrase == ""
	if req.KeepExistingPassphrase != nil {
		keepPass = *req.KeepExistingPassphrase
	}
	return model.SyncTargetSaveRequest{
		Config: cfg, Secret: req.Secret, KeepExistingSecret: keepSecret,
		Passphrase: req.Passphrase, KeepExistingPassphrase: keepPass,
		ChangePassphrase: req.ChangePassphrase, TestConnection: req.TestConnection,
	}
}

func (s *Server) handleSyncExecute(w http.ResponseWriter, r *http.Request) {
	var req syncExecuteControlRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "同步执行参数格式无效")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"执行双向同步会合并增删本地与远端账号、浏览器和 BYOK 配置。请先运行 studioctl maintenance --preview-sync 预览差异，经用户确认后传入 confirm=true",
			"先预览差异: studioctl maintenance --preview-sync --json",
			"确认后执行: studioctl sync run --confirm --json")
		return
	}
	cur, err := s.studioService.GetSyncStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SYNC_STATUS_FAILED", "无法读取同步状态")
		return
	}
	scope := cur.Config.Scope
	if req.Scope != nil {
		scope = *req.Scope
	}
	res, err := s.studioService.ExecuteSync(model.SyncExecuteRequest{
		Scope:                     scope,
		BYOKConflictResolution:    strings.TrimSpace(req.BYOKConflictResolution),
		BrowserConflictResolution: strings.TrimSpace(req.BrowserConflictResolution),
	})
	if err != nil {
		writeError(w, http.StatusConflict, "SYNC_EXECUTE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "sync_execute", "外部 AI 已执行加密双向同步", "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK: true,
		Data: responseData(syncExecuteResponse{
			SyncedAt: res.SyncedAt, AccountsAdded: res.AccountsAdded, AccountsUpdated: res.AccountsUpdated,
			AccountsDeleted: res.AccountsDeleted, AccountsPushed: res.AccountsPushed, BYOKAction: res.BYOKAction,
			HasBackup: strings.TrimSpace(res.BackupDir) != "", WarningCount: len(res.Warnings),
			Status: summarizeSyncStatus(res.Status),
		}),
	})
}

func resolveMCPSyncSecrets(args map[string]json.RawMessage) error {
	for key := range args {
		if strings.EqualFold(key, "secret") || strings.EqualFold(key, "passphrase") {
			return fmt.Errorf("请勿在聊天中传递同步密钥或加密口令明文，请在 Studio 备份页输入或使用 STUDIO_SYNC_ 环境变量")
		}
	}
	for envField, targetField := range map[string]string{"secret_env": "secret", "passphrase_env": "passphrase"} {
		raw, ok := args[envField]
		if !ok {
			continue
		}
		var name string
		if json.Unmarshal(raw, &name) != nil || !strings.HasPrefix(name, "STUDIO_SYNC_") {
			return fmt.Errorf("请使用 STUDIO_SYNC_ 开头的专用环境变量名")
		}
		val, err := proxyPassword(name, false, nil)
		if err != nil {
			return err
		}
		delete(args, envField)
		args[targetField], _ = json.Marshal(val)
	}
	return nil
}

func (c *cliContext) cmdSync(args []string) int {
	const usage = `用法:
  studioctl sync status
  studioctl sync scope [--accounts=true|false] [--byok=true|false] [--proxy=true|false] [--browser=true|false]
  studioctl sync target [--backend local|webdav|s3|github|gitee] [--preset P] [--name N] [--local-path DIR]
                        [--endpoint URL] [--bucket B] [--region R] [--repo owner/repo] [--branch B] [--prefix P]
                        [--username U] [--secret-env ENV] [--passphrase-env ENV] [--network direct|follow_studio]
                        [--encryption encrypted|none] [--webdav-compat=true|false] [--test] [--test-only] [--confirm]
  studioctl sync preview
  studioctl sync run [--byok-conflict use_remote|use_local] [--browser-conflict use_remote|use_local] --confirm`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "status":
		return c.callAndEmit(http.MethodGet, pathSync, nil)
	case "preview":
		return postAndEmit(c, pathMaintenance, maintenanceRequest{PreviewSync: true})
	case "scope":
		return c.cmdSyncScope(args[1:], usage)
	case "target":
		return c.cmdSyncTarget(args[1:], usage)
	case "run":
		fs := newQuietFlagSet("sync run")
		byokRes := fs.String("byok-conflict", "", "use_remote | use_local")
		browserRes := fs.String("browser-conflict", "", "use_remote | use_local")
		confirm := fs.Bool("confirm", false, "确认执行双向同步")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, pathSyncExecute, syncExecuteControlRequest{
			BYOKConflictResolution: *byokRes, BrowserConflictResolution: *browserRes, Confirm: *confirm,
		})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdSyncScope(args []string, usage string) int {
	fs := newQuietFlagSet("sync scope")
	acc := fs.Bool("accounts", false, "")
	byok := fs.Bool("byok", false, "")
	proxy := fs.Bool("proxy", false, "")
	browser := fs.Bool("browser", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError(usage)
	}
	var req syncScopeRequest
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "accounts":
			req.Accounts = acc
		case "byok":
			req.BYOK = byok
		case "proxy":
			req.IncludeAccountProxy = proxy
		case "browser":
			req.IncludeAccountBrowser = browser
		}
	})
	return postAndEmit(c, pathSyncScope, req)
}

func (c *cliContext) cmdSyncTarget(args []string, usage string) int {
	fs := newQuietFlagSet("sync target")
	req := syncTargetControlRequest{}
	fs.StringVar(&req.Backend, "backend", "", "")
	fs.StringVar(&req.Preset, "preset", "", "")
	fs.StringVar(&req.DisplayName, "name", "", "")
	fs.StringVar(&req.LocalPath, "local-path", "", "")
	fs.StringVar(&req.Endpoint, "endpoint", "", "")
	fs.StringVar(&req.Bucket, "bucket", "", "")
	fs.StringVar(&req.Region, "region", "", "")
	fs.StringVar(&req.Repo, "repo", "", "")
	fs.StringVar(&req.Branch, "branch", "", "")
	fs.StringVar(&req.Prefix, "prefix", "", "")
	fs.StringVar(&req.Username, "username", "", "")
	fs.StringVar(&req.NetworkMode, "network", "", "")
	fs.StringVar(&req.EncryptionMode, "encryption", "", "")
	secretEnv := fs.String("secret-env", "", "")
	passEnv := fs.String("passphrase-env", "", "")
	pathStyle := fs.Bool("path-style", false, "")
	webdavCompat := fs.Bool("webdav-compat", false, "")
	fs.BoolVar(&req.TestConnection, "test", false, "")
	fs.BoolVar(&req.TestOnly, "test-only", false, "")
	fs.BoolVar(&req.ChangePassphrase, "change-passphrase", false, "")
	fs.BoolVar(&req.Confirm, "confirm", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError(usage)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "path-style":
			req.PathStyle = pathStyle
		case "webdav-compat":
			req.WebDAVCompatibility = webdavCompat
		}
	})
	if *secretEnv != "" {
		val, err := proxyPassword(*secretEnv, false, nil)
		if err != nil {
			return c.emitArgError(err.Error())
		}
		req.Secret = val
	}
	if *passEnv != "" {
		val, err := proxyPassword(*passEnv, false, nil)
		if err != nil {
			return c.emitArgError(err.Error())
		}
		req.Passphrase = val
	}
	return postAndEmit(c, pathSyncTarget, req)
}
