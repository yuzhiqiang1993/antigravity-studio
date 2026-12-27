package control

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type quotaValueControlResponse struct {
	CNYRate       float64                        `json:"cny_rate"`
	CommunityMeta model.QuotaValueCommunityMeta  `json:"community_meta"`
	Families      []model.QuotaValueFamilyReport `json:"families"`
}

type latencyControlResponse struct {
	usageOptions
	Overview *model.ModelLatencyOverview `json:"overview"`
}

type sessionSubagentsResponse struct {
	Tree *model.SessionSubagentTree `json:"tree"`
}

type sessionGenerateTitleRequest struct {
	ID             string   `json:"id"`
	RejectedTitles []string `json:"rejected_titles,omitempty"`
}

type sessionTitlesResponse struct {
	ID     string   `json:"id"`
	Titles []string `json:"titles"`
}

type sessionMoveRequest struct {
	ID        string `json:"id"`
	Workspace string `json:"workspace"`
	Confirm   bool   `json:"confirm"`
}

type sessionMoveResponse struct {
	ID           string   `json:"id"`
	Moved        bool     `json:"moved"`
	ProjectID    string   `json:"project_id,omitempty"`
	SyncedHosts  []string `json:"synced_hosts,omitempty"`
	PendingHosts []string `json:"pending_hosts,omitempty"`
}

type sessionDeleteRequest struct {
	IDs     []string `json:"ids"`
	Confirm bool     `json:"confirm"`
}

type sessionDeleteResponse struct {
	DeletedCount int `json:"deleted_count"`
}

type workspaceImportRequest struct {
	Path    string                             `json:"path"`
	Apply   bool                               `json:"apply,omitempty"`
	Items   []model.WorkspaceImportItemRequest `json:"items,omitempty"`
	Confirm bool                               `json:"confirm,omitempty"`
}

type workspaceImportResponse struct {
	Scan    *model.WorkspaceImportScanResult  `json:"scan,omitempty"`
	Applied *model.WorkspaceImportApplyResult `json:"applied,omitempty"`
}

func redactQuotaValueReport(rep *model.QuotaValueEstimateReport) quotaValueControlResponse {
	if rep == nil {
		return quotaValueControlResponse{Families: []model.QuotaValueFamilyReport{}}
	}
	families := make([]model.QuotaValueFamilyReport, 0, len(rep.Families))
	for _, fam := range rep.Families {
		cleanFam := model.QuotaValueFamilyReport{
			Family: fam.Family,
			Tiers:  make([]model.QuotaTierValueEstimate, 0, len(fam.Tiers)),
		}
		for _, tier := range fam.Tiers {
			cleanTier := tier
			// 剥离单个账号样本与邮箱，控制面只输出聚合估算与社区对照。
			cleanTier.Accounts = nil
			if cleanTier.FiveHour.Local != nil {
				cp := *cleanTier.FiveHour.Local
				cp.Samples = nil
				cleanTier.FiveHour.Local = &cp
			}
			if cleanTier.Weekly.Local != nil {
				cp := *cleanTier.Weekly.Local
				cp.Samples = nil
				cleanTier.Weekly.Local = &cp
			}
			cleanFam.Tiers = append(cleanFam.Tiers, cleanTier)
		}
		families = append(families, cleanFam)
	}
	return quotaValueControlResponse{CNYRate: rep.CNYRate, CommunityMeta: rep.CommunityMeta, Families: families}
}

func (s *Server) handleUsageQuotaValue(w http.ResponseWriter, r *http.Request) {
	refresh := strings.EqualFold(r.URL.Query().Get("refresh"), "true") || r.URL.Query().Get("refresh") == "1"
	rep, err := s.studioService.GetQuotaValueEstimates(refresh)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "QUOTA_VALUE_FAILED", "无法计算本机套餐额度估值")
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(redactQuotaValueReport(rep))})
}

func (s *Server) handleUsageLatency(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "延迟筛选参数格式无效")
		return
	}
	opts, err := parseUsageOptions(q)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	start, end, _ := store.UsageTimeRange(strconv.Itoa(opts.Days)+"d", nil, time.Now())
	window := &model.CustomDateRange{
		StartDate: time.UnixMilli(start).Format(time.RFC3339Nano),
		EndDate:   time.UnixMilli(end).Format(time.RFC3339Nano),
	}
	var clients []string
	if opts.Host != "" {
		clients = []string{opts.Host}
		if opts.Host == string(model.HostTypeVSCode) {
			clients = append(clients, string(model.HostTypeExtension))
		}
	}
	overview, err := s.studioService.GetModelLatencyStats(&model.ActivityQuery{
		TimeRange: "custom", CustomRange: window, Clients: clients, ModelID: opts.Model, OnlyAiChat: true,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LATENCY_UNAVAILABLE", "无法读取模型延迟统计")
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(latencyControlResponse{usageOptions: opts, Overview: overview})})
}

func (s *Server) handleSessionSubagents(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请通过 id 指定完整会话 ID")
		return
	}
	tree, err := s.studioService.GetSessionSubagents(id)
	if err != nil || tree == nil {
		writeError(w, http.StatusNotFound, "SESSION_SUBAGENTS_UNAVAILABLE", "未找到该会话的子代理谱系")
		return
	}
	clean := *tree
	clean.Nodes = make([]model.SessionSubagentNode, 0, len(tree.Nodes))
	for _, n := range tree.Nodes {
		// Task 字段可能包含用户输入与私密路径，控制面一律剥离。
		n.Task = ""
		clean.Nodes = append(clean.Nodes, n)
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(sessionSubagentsResponse{Tree: &clean})})
}

func (s *Server) handleSessionGenerateTitle(w http.ResponseWriter, r *http.Request) {
	var req sessionGenerateTitleRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.ID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要生成标题的会话 ID")
		return
	}
	titles, err := s.studioService.GenerateSessionTitles(strings.TrimSpace(req.ID), req.RejectedTitles)
	if err != nil {
		writeError(w, http.StatusBadGateway, "TITLE_GENERATE_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(sessionTitlesResponse{ID: strings.TrimSpace(req.ID), Titles: titles})})
}

func (s *Server) handleSessionMove(w http.ResponseWriter, r *http.Request) {
	var req sessionMoveRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.ID) == "" || strings.TrimSpace(req.Workspace) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定会话 ID 和目标工作区绝对路径 workspace")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"迁移会话工作区会修改宿主物理库与索引，请向用户确认目标路径后传入 confirm=true")
		return
	}
	res, err := s.studioService.MoveSessionWorkspaceWithStatus(strings.TrimSpace(req.ID), strings.TrimSpace(req.Workspace))
	if err != nil {
		writeError(w, http.StatusBadRequest, "SESSION_MOVE_FAILED", err.Error())
		return
	}
	out := sessionMoveResponse{ID: strings.TrimSpace(req.ID), Moved: true}
	var warnings []string
	if res != nil {
		out.ProjectID = res.ProjectID
		out.SyncedHosts = res.SyncedHosts
		out.PendingHosts = res.PendingHosts
		warnings = res.Warnings
	}
	service.EmitExternalControlAction(s.studioService, "session_move", "外部 AI 已迁移会话工作区", out.ID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out), Warnings: warnings})
}

func (s *Server) handleSessionDelete(w http.ResponseWriter, r *http.Request) {
	var req sessionDeleteRequest
	if err := decodeJSONBody(w, r, &req); err != nil || len(req.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要删除的会话 ID 列表 ids")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			fmt.Sprintf("即将永久删除 %d 条会话及关联子代理记录，请向用户确认后传入 confirm=true", len(req.IDs)))
		return
	}
	deleted, err := s.studioService.DeleteSessions(req.IDs)
	if err != nil {
		writeError(w, http.StatusConflict, "SESSION_DELETE_FAILED", fmt.Sprintf("删除会话未完全成功（已删除 %d 条）: %v", deleted, err))
		return
	}
	service.EmitExternalControlAction(s.studioService, "session_delete", fmt.Sprintf("外部 AI 已删除 %d 条会话", deleted), "")
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(sessionDeleteResponse{DeletedCount: deleted})})
}

func (s *Server) handleSessionWorkspaceImport(w http.ResponseWriter, r *http.Request) {
	var req workspaceImportRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "工作区导入参数格式无效")
		return
	}
	if !req.Apply {
		if strings.TrimSpace(req.Path) == "" {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "扫描工作区导入请提供 .code-workspace 文件或目录路径 path")
			return
		}
		scan, err := s.studioService.ScanWorkspaceImportSource(strings.TrimSpace(req.Path))
		if err != nil {
			writeError(w, http.StatusBadRequest, "WORKSPACE_SCAN_FAILED", err.Error())
			return
		}
		writeEnvelope(w, http.StatusOK, Envelope{
			OK:          true,
			Data:        responseData(workspaceImportResponse{Scan: &scan}),
			Warnings:    []string{"仅扫描预览，尚未写入 Antigravity App 原生项目配置。"},
			NextActions: []string{"请与用户核对扫描结果后，传 apply=true 与 confirm=true 执行导入"},
		})
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"导入工作区会写入 Antigravity App 原生项目配置（更新前自动保留备份），请征得用户确认后传入 confirm=true")
		return
	}
	items := req.Items
	if len(items) == 0 && strings.TrimSpace(req.Path) != "" {
		scan, err := s.studioService.ScanWorkspaceImportSource(strings.TrimSpace(req.Path))
		if err != nil {
			writeError(w, http.StatusBadRequest, "WORKSPACE_SCAN_FAILED", err.Error())
			return
		}
		for _, cand := range scan.Items {
			if cand.RecommendedAction == model.WorkspaceImportActionCreate || cand.RecommendedAction == model.WorkspaceImportActionUpdate {
				items = append(items, model.WorkspaceImportItemRequest{
					WorkspaceFile: cand.WorkspaceFile, Action: cand.RecommendedAction,
					TargetProjectID: cand.RecommendedProjectID, ProjectName: cand.DisplayName,
				})
			}
		}
	}
	if len(items) == 0 {
		writeError(w, http.StatusBadRequest, "NO_IMPORT_ITEMS", "没有可导入的新建或待更新工作区项")
		return
	}
	applied, err := s.studioService.ApplyWorkspaceImport(items)
	if err != nil {
		writeError(w, http.StatusBadRequest, "WORKSPACE_IMPORT_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "workspace_import", fmt.Sprintf("外部 AI 已导入 %d 个工作区项目", applied.Succeeded), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   applied.Failed == 0,
		Data: responseData(workspaceImportResponse{Applied: &applied}),
	})
}
