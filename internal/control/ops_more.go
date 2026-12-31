package control

import (
	"flag"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type activityLogsControlItem struct {
	ID                    string   `json:"id"`
	Timestamp             int64    `json:"timestamp"`
	Method                string   `json:"method"`
	Path                  string   `json:"path"`
	StatusCode            int      `json:"status_code"`
	DurationMs            int64    `json:"duration_ms"`
	FirstTokenMs          *int64   `json:"first_token_ms,omitempty"`
	TokensPerSecond       *float64 `json:"tokens_per_second,omitempty"`
	InputTokens           *int     `json:"input_tokens,omitempty"`
	OutputTokens          *int     `json:"output_tokens,omitempty"`
	CacheReadTokens       *int     `json:"cache_read_tokens,omitempty"`
	ReasoningTokens       *int     `json:"reasoning_tokens,omitempty"`
	TotalTokens           *int     `json:"total_tokens,omitempty"`
	ModelID               string   `json:"model_id,omitempty"`
	ProviderName          string   `json:"provider_name,omitempty"`
	ClientSource          string   `json:"client_source,omitempty"`
	IsOfficialPassthrough bool     `json:"is_official_passthrough"`
	RetryCount            int      `json:"retry_count,omitempty"`
	SessionID             string   `json:"session_id,omitempty"`
	HostAccount           string   `json:"host_account,omitempty"`
	RoutedAccount         string   `json:"routed_account,omitempty"`
	IsRelayed             bool     `json:"is_relayed,omitempty"`
	ErrorSource           string   `json:"error_source,omitempty"`
	CompressionState      string   `json:"compression_state,omitempty"`
	RoutingStrategy       string   `json:"routing_strategy,omitempty"`
	IsSubagent            bool     `json:"is_subagent,omitempty"`
}

type activityLogsControlResponse struct {
	Items    []activityLogsControlItem   `json:"items"`
	Total    int                         `json:"total"`
	Page     int                         `json:"page"`
	PageSize int                         `json:"page_size"`
	Facets   *model.ActivityFilterFacets `json:"facets,omitempty"`
}

func (s *Server) handleActivityLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(strings.TrimSpace(q.Get("page")))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(strings.TrimSpace(q.Get("page_size")))
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	filter := &model.ActivityQuery{
		TimeRange:  strings.TrimSpace(q.Get("time_range")),
		Page:       page,
		PageSize:   pageSize,
		OnlyAiChat: strings.EqualFold(q.Get("only_ai_chat"), "true") || q.Get("only_ai_chat") == "1",
	}
	if filter.TimeRange == "" {
		filter.TimeRange = "7d"
	}
	if v := strings.TrimSpace(q.Get("model")); v != "" {
		filter.Models = splitComma(v)
	}
	if v := strings.TrimSpace(q.Get("client")); v != "" {
		filter.Clients = splitComma(v)
	}
	if v := strings.TrimSpace(q.Get("status")); v != "" {
		filter.Statuses = splitComma(v)
	}
	if v := strings.TrimSpace(q.Get("session")); v != "" {
		filter.Sessions = splitComma(v)
	}
	result, err := s.studioService.GetActivityLogs(filter)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACTIVITY_LOGS_FAILED", "查询活动日志失败，请核对时间范围和筛选条件")
		return
	}
	items := make([]activityLogsControlItem, 0, len(result.Items))
	for _, row := range result.Items {
		items = append(items, sanitizeActivityLogItem(row))
	}
	out := activityLogsControlResponse{
		Items:    items,
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}
	if strings.EqualFold(q.Get("facets"), "true") || q.Get("facets") == "1" {
		if facets, fErr := s.studioService.GetActivityFilterFacets(20, filter); fErr == nil && facets != nil {
			clean := *facets
			clean.Sessions = nil
			out.Facets = &clean
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out)})
}

func sanitizeActivityLogItem(row model.ActivityLog) activityLogsControlItem {
	return activityLogsControlItem{
		ID:                    row.ID,
		Timestamp:             row.Timestamp,
		Method:                row.Method,
		Path:                  row.Path,
		StatusCode:            row.StatusCode,
		DurationMs:            row.DurationMs,
		FirstTokenMs:          row.FirstTokenMs,
		TokensPerSecond:       row.TokensPerSecond,
		InputTokens:           row.InputTokens,
		OutputTokens:          row.OutputTokens,
		CacheReadTokens:       row.CacheReadTokens,
		ReasoningTokens:       row.ReasoningTokens,
		TotalTokens:           row.TotalTokens,
		ModelID:               service.SanitizeControlModelLabel(model.StringOrEmpty(row.ModelID)),
		ProviderName:          service.SanitizeControlModelLabel(model.StringOrEmpty(row.ProviderName)),
		ClientSource:          model.StringOrEmpty(row.ClientSource),
		IsOfficialPassthrough: row.IsOfficialPassthrough,
		RetryCount:            row.RetryCount,
		SessionID:             model.StringOrEmpty(row.SessionID),
		HostAccount:           maskedLogin(model.StringOrEmpty(row.HostAccountEmail)),
		RoutedAccount:         maskedLogin(model.StringOrEmpty(row.RoutedAccountEmail)),
		IsRelayed:             row.IsRelayed,
		ErrorSource:           model.StringOrEmpty(row.ErrorSource),
		CompressionState:      model.StringOrEmpty(row.CompressionState),
		RoutingStrategy:       model.StringOrEmpty(row.RoutingStrategy),
		IsSubagent:            row.IsSubagent,
	}
}

func (s *Server) handleControlAssetsSync(w http.ResponseWriter, r *http.Request) {
	var req confirmOnlyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "参数格式无效")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"同步过期的 studioctl 与本机 AI 助手指南会覆盖 Studio 托管的旧版脚本/Skill 文件（不覆盖用户自定义文件），请经用户确认后传入 confirm=true",
			"确认后运行: studioctl system sync-assets --confirm --json")
		return
	}
	info, err := s.studioService.SyncOutdatedLocalControlAssets()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CONTROL_SYNC_ASSETS_FAILED", err.Error())
		return
	}
	skills := make(map[string]string, len(info.SkillTargets))
	for _, target := range info.SkillTargets {
		skills[target.ID] = target.Status
	}
	service.EmitExternalControlAction(s.studioService, "control_sync_assets", "外部 AI 已同步过期的 CLI 与 Skill 指南", "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(controlInstallStatus{CLIStatus: info.CLIStatus, CLIInPath: info.CLIInPath, Skills: skills}),
	})
}

func (s *Server) handleThemesEditable(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	packID := strings.TrimSpace(q.Get("pack_id"))
	if packID == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请通过 pack_id 指定要读取的主题包 ID")
		return
	}
	source := resolveThemeSourceForActivate(s.studioService, q.Get("source"), packID)
	pack, err := s.studioService.GetEditableThemePack(source, packID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_EDITABLE_FAILED", err.Error())
		return
	}
	// 剥离大体积 DataURL 与本机绝对路径，保留结构化 manifest 与 variants 供增量保存。
	pack.Directory = ""
	pack.WallpaperURLs = nil
	pack.PetSpriteURLs = nil
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(pack), Warnings: pack.Warnings})
}

func (c *cliContext) cmdActivityLogs(args []string) int {
	fs := newQuietFlagSet("activity logs")
	timeRange := fs.String("range", "7d", "时间范围: today|1d|24h|7d|14d|30d|all")
	page := fs.Int("page", 1, "页码")
	pageSize := fs.Int("page-size", 20, "每页条数（最大 50）")
	modelFilter := fs.String("model", "", "模型 ID，逗号分隔")
	clientFilter := fs.String("client", "", "客户端来源，逗号分隔")
	statusFilter := fs.String("status", "", "状态: success|failed|pending|retried|2xx|4xx|5xx")
	sessionFilter := fs.String("session", "", "会话 ID，逗号分隔")
	onlyChat := fs.Bool("only-chat", false, "仅看 AI 对话请求")
	facets := fs.Bool("facets", false, "同时返回各维度筛选计数")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl activity logs [--range 7d] [--page 1] [--page-size 20] [--model ID] [--client C] [--status S] [--session ID] [--only-chat] [--facets]")
	}
	q := url.Values{
		"time_range": {strings.TrimSpace(*timeRange)},
		"page":       {strconv.Itoa(*page)},
		"page_size":  {strconv.Itoa(*pageSize)},
	}
	if strings.TrimSpace(*modelFilter) != "" {
		q.Set("model", strings.TrimSpace(*modelFilter))
	}
	if strings.TrimSpace(*clientFilter) != "" {
		q.Set("client", strings.TrimSpace(*clientFilter))
	}
	if strings.TrimSpace(*statusFilter) != "" {
		q.Set("status", strings.TrimSpace(*statusFilter))
	}
	if strings.TrimSpace(*sessionFilter) != "" {
		q.Set("session", strings.TrimSpace(*sessionFilter))
	}
	if *onlyChat {
		q.Set("only_ai_chat", "true")
	}
	if *facets {
		q.Set("facets", "true")
	}
	return c.callAndEmit(http.MethodGet, pathActivityLogs+"?"+q.Encode(), nil)
}

func (c *cliContext) cmdThemeEditable(args []string) int {
	fs := newQuietFlagSet("theme editable")
	source := fs.String("source", "", "主题来源: antigravity_plugin | pack | preset（留空自动识别）")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return c.emitFlagError(err)
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return c.emitArgError("用法: studioctl theme editable [--source antigravity_plugin|pack|preset] <pack_id>")
	}
	q := url.Values{"pack_id": {strings.TrimSpace(pos[0])}}
	if strings.TrimSpace(*source) != "" {
		q.Set("source", strings.TrimSpace(*source))
	}
	return c.callAndEmit(http.MethodGet, pathThemesEditable+"?"+q.Encode(), nil)
}

func (c *cliContext) cmdSystemSyncAssets(args []string) int {
	fs := newQuietFlagSet("system sync-assets")
	confirm := fs.Bool("confirm", false, "确认同步更新过期的 CLI 与 Skill 文件")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl system sync-assets --confirm")
	}
	return postAndEmit(c, pathControlSyncAssets, confirmOnlyRequest{Confirm: *confirm})
}

func bindDesktopPrefFlags(fs *flag.FlagSet) *desktopPrefFlags {
	return &desktopPrefFlags{
		refreshBatchAvail:  fs.Bool("refresh-batch-availability", false, "批量刷新额度时默认检查账号可用性"),
		refreshSingleAvail: fs.Bool("refresh-single-availability", false, "单个刷新额度时默认检查账号可用性"),
		activityListMode:   fs.String("activity-list-mode", "", "活动列表模式 cluster | timeline"),
		overviewListMode:   fs.String("overview-list-mode", "", "总览列表模式 cluster | timeline"),
		themeAutoplay:      fs.Bool("theme-preview-autoplay", false, "自动播放主题预览"),
		cardDensity:        fs.String("card-density", "", "账号卡片密度 standard | compact"),
		cardQuotaStyle:     fs.String("card-quota-style", "", "额度样式 ring | bar"),
		cardResetTime:      fs.String("card-reset-time", "", "额度重置时间 countdown | full | hidden"),
		cardFeatureModels:  fs.String("card-feature-models", "", "特性模型显示方式 summary | all | hidden"),
		cardNoteMode:       fs.String("card-note-mode", "", "备注显示方式 filled | always | hidden"),
		cardShowTier:       fs.Bool("card-show-tier", false, "显示套餐标识"),
		cardShowRuntime:    fs.Bool("card-show-runtime", false, "显示运行状态"),
		cardShowTags:       fs.Bool("card-show-tags", false, "显示自定义标签"),
		cardShowProxy:      fs.Bool("card-show-proxy", false, "显示账号代理"),
		cardShowBanked:     fs.Bool("card-show-banked", false, "显示可用重置次数"),
		cardShowSyncTime:   fs.Bool("card-show-sync-time", false, "显示同步时间"),
		cardShowDiag:       fs.Bool("card-show-diagnostics", false, "显示诊断信息"),
	}
}

type desktopPrefFlags struct {
	refreshBatchAvail, refreshSingleAvail, themeAutoplay *bool
	activityListMode, overviewListMode                   *string
	cardDensity, cardQuotaStyle, cardResetTime           *string
	cardFeatureModels, cardNoteMode                      *string
	cardShowTier, cardShowRuntime, cardShowTags          *bool
	cardShowProxy, cardShowBanked, cardShowSyncTime      *bool
	cardShowDiag                                         *bool
}

func (f *desktopPrefFlags) apply(req *settingsRequest, seen map[string]bool) {
	if !seen["refresh-batch-availability"] && !seen["refresh-single-availability"] &&
		!seen["activity-list-mode"] && !seen["overview-list-mode"] && !seen["theme-preview-autoplay"] &&
		!seen["card-density"] && !seen["card-quota-style"] && !seen["card-reset-time"] &&
		!seen["card-feature-models"] && !seen["card-note-mode"] &&
		!seen["card-show-tier"] && !seen["card-show-runtime"] && !seen["card-show-tags"] &&
		!seen["card-show-proxy"] && !seen["card-show-banked"] && !seen["card-show-sync-time"] && !seen["card-show-diagnostics"] {
		return
	}
	dp := &desktopPreferencesPatch{}
	if seen["refresh-batch-availability"] {
		dp.RefreshBatchCheckAvailability = f.refreshBatchAvail
	}
	if seen["refresh-single-availability"] {
		dp.RefreshSingleCheckAvailability = f.refreshSingleAvail
	}
	if seen["activity-list-mode"] {
		dp.ActivityListMode = f.activityListMode
	}
	if seen["overview-list-mode"] {
		dp.OverviewListMode = f.overviewListMode
	}
	if seen["theme-preview-autoplay"] {
		dp.ThemePreviewAutoplay = f.themeAutoplay
	}
	if seen["card-density"] || seen["card-quota-style"] || seen["card-reset-time"] ||
		seen["card-feature-models"] || seen["card-note-mode"] ||
		seen["card-show-tier"] || seen["card-show-runtime"] || seen["card-show-tags"] ||
		seen["card-show-proxy"] || seen["card-show-banked"] || seen["card-show-sync-time"] || seen["card-show-diagnostics"] {
		c := &accountCardViewPatch{}
		if seen["card-density"] {
			c.Density = f.cardDensity
		}
		if seen["card-quota-style"] {
			c.QuotaStyle = f.cardQuotaStyle
		}
		if seen["card-reset-time"] {
			c.ResetTime = f.cardResetTime
		}
		if seen["card-feature-models"] {
			c.FeatureModels = f.cardFeatureModels
		}
		if seen["card-note-mode"] {
			c.NoteMode = f.cardNoteMode
		}
		if seen["card-show-tier"] {
			c.ShowTierBadge = f.cardShowTier
		}
		if seen["card-show-runtime"] {
			c.ShowRuntimeRow = f.cardShowRuntime
		}
		if seen["card-show-tags"] {
			c.ShowCustomTags = f.cardShowTags
		}
		if seen["card-show-proxy"] {
			c.ShowProxy = f.cardShowProxy
		}
		if seen["card-show-banked"] {
			c.ShowBankedReset = f.cardShowBanked
		}
		if seen["card-show-sync-time"] {
			c.ShowSyncTime = f.cardShowSyncTime
		}
		if seen["card-show-diagnostics"] {
			c.ShowDiagnostics = f.cardShowDiag
		}
		dp.CardView = c
	}
	req.DesktopPreferences = dp
}
