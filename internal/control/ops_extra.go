package control

import (
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type announcementControlItem struct {
	ID          string `json:"id"`
	Kind        string `json:"kind,omitempty"`
	Level       string `json:"level"`
	Pinned      bool   `json:"pinned,omitempty"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	ActionLabel string `json:"action_label,omitempty"`
	ActionURL   string `json:"action_url,omitempty"`
	UpdatedAt   int64  `json:"updated_at"`
}

type announcementsControlResponse struct {
	Items        []announcementControlItem        `json:"items"`
	ResetSummary *model.StudioAnnouncementPayload `json:"reset_summary,omitempty"`
}

type updateActionRequest struct {
	Action  string `json:"action"` // status | check | download | cancel_download | ignore | clear_ignore | open
	Version string `json:"version,omitempty"`
}

type updateControlResponse struct {
	CurrentVersion  string                    `json:"current_version"`
	AutoCheck       bool                      `json:"auto_check_update"`
	AutoDownload    bool                      `json:"auto_download_update"`
	IgnoredVersion  string                    `json:"ignored_version,omitempty"`
	HasUpdate       *bool                     `json:"has_update,omitempty"`
	LatestVersion   string                    `json:"latest_version,omitempty"`
	Enforcement     string                    `json:"enforcement,omitempty"`
	DownloadState   model.UpdateDownloadState `json:"download_state"`
	DialogRequested bool                      `json:"dialog_requested,omitempty"`
}

type activityClearResponse struct {
	Cleared         bool  `json:"cleared"`
	ActivityDBBytes int64 `json:"activity_db_bytes"`
}

type systemPerfRequest struct {
	TriggerGC bool `json:"trigger_gc,omitempty"`
}

type systemPerfResponse struct {
	Performance model.RuntimePerformanceSnapshot `json:"performance"`
	GCTriggered bool                             `json:"gc_triggered,omitempty"`
}

func (s *Server) handleAnnouncements(w http.ResponseWriter, r *http.Request) {
	fresh := strings.EqualFold(r.URL.Query().Get("fresh"), "true") || r.URL.Query().Get("fresh") == "1"
	feed := s.studioService.GetStudioAnnouncementFeed(fresh)
	items := make([]announcementControlItem, 0, len(feed.Items))
	for _, it := range feed.Items {
		items = append(items, announcementControlItem{
			ID: it.ID, Kind: it.Kind, Level: it.Level, Pinned: it.Pinned,
			Title: it.Title, Body: it.Body, ActionLabel: it.ActionLabel, ActionURL: it.ActionURL, UpdatedAt: it.UpdatedAt,
		})
	}
	var reset *model.StudioAnnouncementPayload
	if feed.ResetSummary != nil {
		cp := *feed.ResetSummary
		cp.MediaURLs, cp.CoverImageURL, cp.AuthorAvatar = nil, "", ""
		reset = &cp
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(announcementsControlResponse{Items: items, ResetSummary: reset}),
	})
}

func (s *Server) handleUpdates(w http.ResponseWriter, r *http.Request) {
	var req updateActionRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "更新操作参数无效")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		action = "status"
	}
	var dialogOpened bool
	switch action {
	case "status":
	case "check":
		if _, err := s.studioService.CheckForUpdate(); err != nil {
			writeError(w, http.StatusBadGateway, "UPDATE_CHECK_FAILED", "检查更新失败，请检查网络连接")
			return
		}
	case "download":
		ver := strings.TrimSpace(req.Version)
		if ver == "" {
			if snap := s.studioService.GetUpdateSnapshot(); snap.Release != nil && snap.Release.HasUpdate {
				ver = snap.Release.LatestVersion
			}
		}
		if ver == "" {
			writeError(w, http.StatusConflict, "NO_UPDATE_AVAILABLE", "暂无可下载的新版本，请先执行 check 检查更新")
			return
		}
		if err := s.studioService.StartUpdateDownload(ver); err != nil {
			writeError(w, http.StatusBadRequest, "UPDATE_DOWNLOAD_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "update_download", "外部 AI 已开始下载 Studio 更新", ver)
	case "cancel_download":
		s.studioService.CancelUpdateDownload()
	case "ignore":
		ver := strings.TrimSpace(req.Version)
		if ver == "" {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要忽略的版本号 version")
			return
		}
		if err := s.studioService.IgnoreUpdateVersion(ver); err != nil {
			writeError(w, http.StatusBadRequest, "UPDATE_IGNORE_FAILED", err.Error())
			return
		}
	case "clear_ignore":
		if err := s.studioService.ClearIgnoredVersion(); err != nil {
			writeError(w, http.StatusBadRequest, "UPDATE_CLEAR_IGNORE_FAILED", err.Error())
			return
		}
	case "open":
		snap := s.studioService.GetUpdateSnapshot()
		if snap.Release == nil || !snap.Release.HasUpdate {
			writeError(w, http.StatusConflict, "NO_CACHED_UPDATE", "暂无可展示的新版本，请先执行 check")
			return
		}
		s.studioService.OpenUpdateDialog()
		dialogOpened = true
	default:
		writeError(w, http.StatusBadRequest, "INVALID_ACTION", "action 仅支持 status、check、download、cancel_download、ignore、clear_ignore 或 open")
		return
	}
	cfg := s.studioService.GetConfig()
	snap := s.studioService.GetUpdateSnapshot()
	dl := snap.DownloadState
	dl.FilePath, dl.Error = "", ""
	out := updateControlResponse{
		CurrentVersion: model.AppVersion, AutoCheck: cfg.AutoCheckUpdate, AutoDownload: cfg.IsAutoDownloadUpdateEnabled(),
		IgnoredVersion: model.StringOrEmpty(cfg.IgnoredVersion), DownloadState: dl, DialogRequested: dialogOpened,
	}
	if snap.Release != nil {
		out.HasUpdate = &snap.Release.HasUpdate
		out.LatestVersion = snap.Release.LatestVersion
		out.Enforcement = snap.Release.Enforcement
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out)})
}

func (s *Server) handleActivityClear(w http.ResponseWriter, r *http.Request) {
	var req confirmOnlyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "参数格式无效")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"清空活动日志会永久删除所有历史请求日志并影响历史用量统计，请征得用户确认后传入 confirm=true",
			"确认后运行: studioctl activity clear --confirm --json")
		return
	}
	if err := s.studioService.ClearLogs(); err != nil {
		writeError(w, http.StatusInternalServerError, "ACTIVITY_CLEAR_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "activity_clear", "外部 AI 已清空历史活动日志", "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(activityClearResponse{Cleared: true, ActivityDBBytes: s.studioService.GetActivityDbSizeBytes()}),
	})
}

func (s *Server) handleSystemPerformance(w http.ResponseWriter, r *http.Request) {
	var req systemPerfRequest
	if r.Method == http.MethodPost {
		if err := decodeJSONBody(w, r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "参数格式无效")
			return
		}
	}
	if req.TriggerGC {
		s.studioService.TriggerGC()
	}
	snap := s.studioService.GetRuntimePerformanceSnapshot()
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(systemPerfResponse{Performance: snap, GCTriggered: req.TriggerGC}),
	})
}

func (c *cliContext) cmdAnnouncements(args []string) int {
	fs := newQuietFlagSet("announcements")
	fresh := fs.Bool("fresh", false, "跳过缓存强制拉取最新公告与重置状态")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl announcements [--fresh] [--json]")
	}
	path := pathAnnouncements
	if *fresh {
		path += "?fresh=true"
	}
	return c.callAndEmit(http.MethodGet, path, nil)
}

func (c *cliContext) cmdUpdate(args []string) int {
	const usage = "用法: studioctl update <status|check|download [ver]|cancel|ignore <ver>|clear-ignore|open> [--json]"
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	ver := ""
	if len(args) > 1 {
		ver = strings.TrimSpace(args[1])
	}
	action := sub
	if sub == "cancel" {
		action = "cancel_download"
	} else if sub == "clear-ignore" {
		action = "clear_ignore"
	}
	return postAndEmit(c, pathUpdates, updateActionRequest{Action: action, Version: ver})
}

func (c *cliContext) cmdPricing(args []string) int {
	const usage = `用法:
  studioctl pricing list [--query TEXT]
  studioctl pricing set <target_key> --mode alias --alias-key KEY
  studioctl pricing set <target_key> --mode custom [--input N] [--output N] [--cache-read N] [--cache-write N] [--reasoning N]
  studioctl pricing set <target_key> --mode free
  studioctl pricing clear <target_key>`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "list":
		fs := newQuietFlagSet("pricing list")
		query := fs.String("query", "", "检索参考费率目录关键词")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		path := pathPricing
		if strings.TrimSpace(*query) != "" {
			path += "?query=" + url.QueryEscape(strings.TrimSpace(*query))
		}
		return c.callAndEmit(http.MethodGet, path, nil)
	case "clear":
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return c.emitArgError("用法: studioctl pricing clear <target_key>")
		}
		return postAndEmit(c, pathPricing, pricingSetRequest{TargetKey: strings.TrimSpace(args[1]), Clear: true})
	case "set":
		target, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("pricing set")
		mode := fs.String("mode", "", "alias | custom | free")
		aliasKey := fs.String("alias-key", "", "参考费率键")
		in := fs.Float64("input", 0, "")
		out := fs.Float64("output", 0, "")
		cr := fs.Float64("cache-read", 0, "")
		cw := fs.Float64("cache-write", 0, "")
		rs := fs.Float64("reasoning", 0, "")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError(usage)
		}
		req := pricingSetRequest{TargetKey: target, Mode: *mode, AliasKey: *aliasKey}
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "input":
				req.Input = in
			case "output":
				req.Output = out
			case "cache-read":
				req.CacheRead = cr
			case "cache-write":
				req.CacheWrite = cw
			case "reasoning":
				req.Reasoning = rs
			}
		})
		return postAndEmit(c, pathPricing, req)
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdActivity(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl activity clear --confirm [--json]")
		return 0
	}
	if strings.ToLower(strings.TrimSpace(args[0])) != "clear" {
		return c.emitArgError("用法: studioctl activity clear --confirm")
	}
	fs := newQuietFlagSet("activity clear")
	confirm := fs.Bool("confirm", false, "确认清空历史日志")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl activity clear --confirm")
	}
	return postAndEmit(c, pathActivityClear, confirmOnlyRequest{Confirm: *confirm})
}

func (c *cliContext) cmdSystem(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl system <perf|gc> [--json]")
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "perf":
		return c.callAndEmit(http.MethodGet, pathSystemPerformance, nil)
	case "gc":
		return postAndEmit(c, pathSystemPerformance, systemPerfRequest{TriggerGC: true})
	default:
		return c.emitArgError("用法: studioctl system <perf|gc>")
	}
}
