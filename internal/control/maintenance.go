package control

import (
	jsonv2 "encoding/json/v2"
	"fmt"
	"net/http"
	"regexp"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type maintenanceRequest struct {
	Storage     bool `json:"storage,omitempty"`
	PreviewSync bool `json:"preview_sync,omitempty"`
	CheckUpdate bool `json:"check_update,omitempty"`
	OpenUpdate  bool `json:"open_update,omitempty"`
}

// 未知操作不能被当成普通查询并返回成功。
func (req *maintenanceRequest) UnmarshalJSON(raw []byte) error {
	type wire maintenanceRequest
	return jsonv2.Unmarshal(raw, (*wire)(req), jsonv2.RejectUnknownMembers(true))
}

func (req maintenanceRequest) valid() bool {
	count := 0
	for _, enabled := range []bool{req.Storage, req.PreviewSync, req.CheckUpdate, req.OpenUpdate} {
		if enabled {
			count++
		}
	}
	return count <= 1
}

type maintenanceResponse struct {
	Sync                  *maintenanceSync     `json:"sync"`
	Preview               *maintenancePreview  `json:"preview,omitempty"`
	ActivityDBBytes       int64                `json:"activity_db_bytes"`
	ActivityRetentionDays int                  `json:"activity_retention_days"`
	Sessions              *maintenanceSessions `json:"sessions,omitempty"`
	ActiveRequests        int                  `json:"active_requests"`
	Update                maintenanceUpdate    `json:"update"`
}

type maintenanceSync struct {
	Configured               bool                  `json:"configured"`
	Encrypted                *bool                 `json:"encrypted,omitempty"`
	Scope                    model.SyncScopeConfig `json:"scope"`
	LastSyncAt               int64                 `json:"last_sync_at"`
	LocalAccountCount        int                   `json:"local_account_count"`
	LocalProviderCount       int                   `json:"local_provider_count"`
	LocalBindingCount        int                   `json:"local_binding_count"`
	LocalVariantCount        int                   `json:"local_variant_count"`
	LocalPendingChanges      int                   `json:"local_pending_changes"`
	CredentialsFileProviders int                   `json:"credentials_file_providers"`
}

type maintenancePreview struct {
	RemoteInitialized     bool   `json:"remote_initialized"`
	HasChanges            bool   `json:"has_changes"`
	AccountsAddedLocal    int    `json:"accounts_added_local"`
	AccountsUpdatedLocal  int    `json:"accounts_updated_local"`
	AccountsDeletedLocal  int    `json:"accounts_deleted_local"`
	AccountsPushedRemote  int    `json:"accounts_pushed_remote"`
	AccountsDeletedRemote int    `json:"accounts_deleted_remote"`
	AccountMetaChanged    bool   `json:"account_meta_changed"`
	BrowsersPulled        int    `json:"browsers_pulled"`
	BrowsersPushed        int    `json:"browsers_pushed"`
	BrowserConflicts      int    `json:"browser_conflicts"`
	BYOKAction            string `json:"byok_action"`
	BYOKConflict          bool   `json:"byok_conflict"`
	WarningCount          int    `json:"warning_count"`
}

type maintenanceSessions struct {
	Count      int   `json:"count"`
	SizeBytes  int64 `json:"size_bytes"`
	Incomplete bool  `json:"incomplete"`
}

type maintenanceUpdate struct {
	CurrentVersion  string `json:"current_version"`
	LastCheckAt     int64  `json:"last_check_at"`
	Checked         bool   `json:"checked"`
	HasUpdate       *bool  `json:"has_update,omitempty"`
	LatestVersion   string `json:"latest_version,omitempty"`
	DownloadStatus  string `json:"download_status"`
	BytesDownloaded int64  `json:"bytes_downloaded"`
	DialogRequested bool   `json:"dialog_requested"`
}

func (c *cliContext) cmdMaintenance(args []string) int {
	const usage = "studioctl maintenance [--storage | --preview-sync | --check-update | --open-update] [--json]"
	if len(args) == 1 && isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	var req maintenanceRequest
	fs := newQuietFlagSet("maintenance")
	fs.BoolVar(&req.Storage, "storage", false, "汇总会话列表的占用")
	fs.BoolVar(&req.PreviewSync, "preview-sync", false, "与已配置的同步目标比对")
	fs.BoolVar(&req.CheckUpdate, "check-update", false, "联网检查更新")
	fs.BoolVar(&req.OpenUpdate, "open-update", false, "在 Studio 中查看已发现的更新")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || len(args) > 1 {
		return c.emitArgError(usage)
	}
	return postAndEmit(c, wire.PathMaintenance, req)
}

func (s *Server) handleMaintenance(w http.ResponseWriter, r *http.Request) {
	var req maintenanceRequest
	if err := decodeJSONBody(w, r, &req); err != nil || !req.valid() {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "仅支持 storage、preview_sync、check_update、open_update，每次最多选择一项")
		return
	}
	serveMaintenance(w, req, s.studioService)
}

// 维护检查只需要读取、预览和打开弹窗，不接触同步执行、数据清理或安装接口。
type maintenanceService interface {
	GetConfig() model.AppConfig
	GetSummary() model.SystemSummaryDTO
	GetActivityDbSizeBytes() int64
	GetSessionsWithStatus(model.SessionFilter) (model.SessionCatalogResult, error)
	GetSyncStatus() (model.SyncTargetStatus, error)
	PreviewSyncPlan(model.SyncScopeConfig) (model.SyncPreviewResult, error)
	GetUpdateSnapshot() model.UpdateSnapshot
	CheckForUpdate() (*model.UpdateCheckResult, error)
	OpenUpdateDialog()
}

var maintenanceVersion = regexp.MustCompile(`^\d+\.\d+\.\d+([+-][a-zA-Z0-9.-]+)?$`)

func serveMaintenance(w http.ResponseWriter, req maintenanceRequest, svc maintenanceService) {
	var checked *model.UpdateCheckResult
	if req.CheckUpdate {
		var err error
		checked, err = svc.CheckForUpdate()
		if err != nil || checked == nil {
			writeError(w, http.StatusBadGateway, "UPDATE_CHECK_FAILED", "检查更新失败，请在 Studio 中核对网络和更新状态")
			return
		}
	}
	cfg := svc.GetConfig()
	snapshot := svc.GetUpdateSnapshot()
	out := maintenanceResponse{
		ActivityDBBytes: svc.GetActivityDbSizeBytes(), ActivityRetentionDays: cfg.ActivityRetentionDays,
		Update: maintenanceUpdate{
			CurrentVersion: model.AppVersion, LastCheckAt: cfg.LastCheckUpdateTimestamp, Checked: req.CheckUpdate,
			DownloadStatus: snapshot.DownloadState.Status, BytesDownloaded: snapshot.DownloadState.BytesDownloaded,
		},
	}
	if checked != nil {
		snapshot.Release = checked
	}
	if release := snapshot.Release; release != nil {
		out.Update.HasUpdate = &release.HasUpdate
		if maintenanceVersion.MatchString(release.LatestVersion) {
			out.Update.LatestVersion = release.LatestVersion
		}
	}
	env := Envelope{OK: true}
	status, err := svc.GetSyncStatus()
	if err == nil {
		out.Sync = summarizeMaintenanceSync(status, &env)
	} else if req.PreviewSync {
		writeError(w, http.StatusConflict, "SYNC_STATUS_UNAVAILABLE", "无法读取本机同步状态，请在 Studio 中核对备份配置")
		return
	} else {
		env.Warnings = append(env.Warnings, "无法读取本机同步状态，请在 Studio 中核对备份配置。")
	}
	switch {
	case req.PreviewSync:
		if !status.Configured || (!status.Config.Scope.Accounts && !status.Config.Scope.BYOK) {
			writeError(w, http.StatusConflict, "SYNC_TARGET_REQUIRED", "请先在 Studio 的备份页配置同步目标并选择同步内容")
			return
		}
		preview, err := svc.PreviewSyncPlan(status.Config.Scope)
		if err != nil {
			writeError(w, http.StatusBadGateway, "SYNC_PREVIEW_FAILED", "比对失败，请在 Studio 中核对同步目标、访问权限和加密口令")
			return
		}
		out.Preview = summarizeMaintenancePreview(preview, &env)
	case req.Storage:
		catalog, err := svc.GetSessionsWithStatus(model.SessionFilter{})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "SESSION_SCAN_FAILED", "无法统计本机会话占用")
			return
		}
		out.Sessions = &maintenanceSessions{Count: len(catalog.Items), Incomplete: catalog.SourceDetectionIncomplete}
		for _, item := range catalog.Items {
			out.Sessions.SizeBytes += item.SizeBytes
		}
		if out.Sessions.Incomplete {
			env.Warnings = append(env.Warnings, "部分会话来源无法读取，统计仅包含已识别的会话。")
		}
	case req.OpenUpdate:
		// 前端无更新缓存时会主动联网，只有明确发现更新后才发出开窗请求。
		if snapshot.Release == nil || !snapshot.Release.HasUpdate {
			writeError(w, http.StatusConflict, "NO_CACHED_UPDATE", "暂无可展示的更新，请先用 --check-update 检查更新")
			return
		}
		svc.OpenUpdateDialog()
		out.Update.DialogRequested = true
		env.NextActions = append(env.NextActions, "已请求打开更新详情，是否安装由你在 Studio 中确认。")
	}
	out.ActiveRequests = svc.GetSummary().ActiveReqs
	if out.ActiveRequests > 0 {
		env.Warnings = append(env.Warnings, "还有请求在处理，请等请求结束再安装更新或换机。")
	}
	env.Data = responseData(out)
	writeEnvelope(w, http.StatusOK, env)
}

func summarizeMaintenanceSync(status model.SyncTargetStatus, env *Envelope) *maintenanceSync {
	sync := &maintenanceSync{
		Configured: status.Configured,
		Scope:      status.Config.Scope, LastSyncAt: status.LastSyncAt, LocalPendingChanges: status.LocalPendingChanges,
		LocalAccountCount: status.LocalAccountCount, LocalProviderCount: status.LocalProviderCount,
		LocalBindingCount: status.LocalBindingCount, LocalVariantCount: status.LocalVariantCount,
		CredentialsFileProviders: len(status.LocalCredentialsFileProviders),
	}
	if sync.CredentialsFileProviders > 0 {
		env.Warnings = append(env.Warnings, "外部凭据文件不随 BYOK 同步，换机后需单独配置。")
	}
	if sync.Configured {
		encrypted := status.Config.EncryptionMode == model.SyncEncryptionEncrypted
		sync.Encrypted = &encrypted
		if !encrypted {
			env.Warnings = append(env.Warnings, "同步目标未启用加密，备份可能包含明文凭据。")
		}
		if !sync.Scope.Accounts && sync.LocalAccountCount > 0 || !sync.Scope.BYOK && sync.LocalProviderCount > 0 {
			env.Warnings = append(env.Warnings, "当前同步范围未覆盖全部本机账号和 BYOK 配置，换机前请核对。")
		}
	}
	if !sync.Configured || sync.LastSyncAt == 0 || sync.LocalPendingChanges > 0 {
		env.NextActions = append(env.NextActions, "换机前请在备份页核对同步范围和最近一次成功同步，或另行导出加密备份。")
	}
	return sync
}

func summarizeMaintenancePreview(p model.SyncPreviewResult, env *Envelope) *maintenancePreview {
	// 原始警告可能包含邮箱和服务商名称。
	if len(p.Warnings) > 0 {
		env.Warnings = append(env.Warnings, "存在未纳入同步的项目，请在备份页查看预览详情。")
	}
	if p.AccountsDeletedLocal > 0 || p.AccountsDeletedRemote > 0 {
		env.Warnings = append(env.Warnings, "预览包含账号删除，请在备份页逐项核对。")
	}
	if p.BrowserConflicts > 0 {
		env.Warnings = append(env.Warnings, "浏览器配置有冲突，请在备份页确认保留哪一端。")
	}
	if p.BYOK.Conflict {
		env.Warnings = append(env.Warnings, "两端 BYOK 配置冲突，请在备份页确认保留哪一端。")
	}
	return &maintenancePreview{
		RemoteInitialized: p.RemoteInitialized, HasChanges: p.HasChanges, AccountMetaChanged: p.AccountMetaChanged,
		AccountsAddedLocal: p.AccountsAddedLocal, AccountsUpdatedLocal: p.AccountsUpdatedLocal, AccountsDeletedLocal: p.AccountsDeletedLocal,
		AccountsPushedRemote: p.AccountsPushedRemote, AccountsDeletedRemote: p.AccountsDeletedRemote,
		BrowsersPulled: p.BrowsersPulled, BrowsersPushed: p.BrowsersPushed, BrowserConflicts: p.BrowserConflicts,
		BYOKAction: p.BYOK.Action, BYOKConflict: p.BYOK.Conflict, WarningCount: len(p.Warnings),
	}
}
