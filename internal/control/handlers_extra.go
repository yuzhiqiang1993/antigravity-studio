package control

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type accountTagRequest struct {
	Action  string `json:"action"` // create | rename | delete
	Tag     string `json:"tag"`
	NewTag  string `json:"new_tag,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
}

type accountTagsResponse struct {
	Tags []string `json:"tags"`
}

type confirmOnlyRequest struct {
	Confirm bool `json:"confirm"`
}

type accountCleanResponse struct {
	Preview        bool     `json:"preview"`
	InvalidCount   int      `json:"invalid_count"`
	InvalidPreview []string `json:"invalid_preview,omitempty"`
	RemovedCount   int      `json:"removed_count,omitempty"`
}

type hostLaunchPreviewResponse struct {
	Host         string                              `json:"host"`
	Preview      *model.HostLaunchPreview            `json:"preview,omitempty"`
	Verification *model.HostLaunchVerificationResult `json:"verification,omitempty"`
}

type modelsSyncRequest struct {
	RetryUpstream bool `json:"retry_upstream,omitempty"`
}

type modelsSyncResponse struct {
	OfficialModelCount int                        `json:"official_model_count"`
	UpstreamHealth     model.UpstreamHealthStatus `json:"upstream_health"`
}

type removeModelRequest struct {
	BindingID string `json:"binding_id"`
	Confirm   bool   `json:"confirm"`
}

type pricingSetRequest struct {
	TargetKey  string   `json:"target_key"`
	Mode       string   `json:"mode,omitempty"` // alias | custom | free
	AliasKey   string   `json:"alias_key,omitempty"`
	Input      *float64 `json:"input,omitempty"`
	Output     *float64 `json:"output,omitempty"`
	CacheRead  *float64 `json:"cache_read,omitempty"`
	CacheWrite *float64 `json:"cache_write,omitempty"`
	Reasoning  *float64 `json:"reasoning,omitempty"`
	Clear      bool     `json:"clear,omitempty"`
}

type pricingResponse struct {
	HasCustomPricingPath bool                                  `json:"has_custom_pricing_path"`
	Overrides            map[string]model.ModelPricingOverride `json:"overrides"`
	CatalogMatches       []model.PricingCatalogCandidate       `json:"catalog_matches,omitempty"`
}

func (s *Server) handleAccountTagsGet(w http.ResponseWriter, _ *http.Request) {
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(accountTagsResponse{Tags: s.studioService.GetCustomTags()}),
	})
}

func (s *Server) handleAccountTagsSet(w http.ResponseWriter, r *http.Request) {
	var req accountTagRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "标签请求参数无效")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	tag := strings.TrimSpace(req.Tag)
	if tag == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供标签名称 tag")
		return
	}
	var err error
	switch action {
	case "create":
		err = s.studioService.CreateCustomTag(tag)
	case "rename":
		newTag := strings.TrimSpace(req.NewTag)
		if newTag == "" {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "重命名标签时请提供 new_tag")
			return
		}
		err = s.studioService.RenameCustomTag(tag, newTag)
	case "delete":
		if !req.Confirm {
			writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
				fmt.Sprintf("删除全局标签 %q 会同时从关联账号中移除该标签，请征得用户确认后传入 confirm=true", tag),
				fmt.Sprintf("确认后运行: studioctl account tags delete %s --confirm --json", tag))
			return
		}
		err = s.studioService.DeleteCustomTag(tag)
	default:
		writeError(w, http.StatusBadRequest, "INVALID_ACTION", "action 仅支持 create、rename 或 delete")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_TAG_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "account_tags", "外部 AI 已更新账号分类标签", action)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(accountTagsResponse{Tags: s.studioService.GetCustomTags()}),
	})
}

func (s *Server) handleAccountSyncHost(w http.ResponseWriter, _ *http.Request) {
	_ = s.studioService.SyncHostAccounts()
	service.EmitExternalControlAction(s.studioService, "account_sync_host", "外部 AI 已同步宿主登录账号", "")
	s.handleAccountsList(w, nil)
}

func (s *Server) handleAccountCleanInvalid(w http.ResponseWriter, r *http.Request) {
	var req confirmOnlyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "参数格式无效")
		return
	}
	var invalid []string
	for _, acc := range s.studioService.GetAccounts() {
		if acc.Status == model.AccountStatusExpired || acc.Status == model.AccountStatusError || !acc.HasUsableCredential {
			invalid = append(invalid, maskedLogin(acc.Profile.Email))
		}
	}
	if !req.Confirm {
		writeEnvelope(w, http.StatusOK, Envelope{
			OK: true,
			Data: responseData(accountCleanResponse{
				Preview:        true,
				InvalidCount:   len(invalid),
				InvalidPreview: invalid,
			}),
			Warnings:    []string{"仅预览待清理的失效账号数，尚未删除。"},
			NextActions: []string{"核对后由用户确认再传入 confirm=true（studioctl account clean-invalid --confirm）"},
		})
		return
	}
	removed, err := s.studioService.CleanInvalidAccounts()
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_CLEAN_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "account_clean_invalid", fmt.Sprintf("外部 AI 已清理 %d 个失效账号", removed), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(accountCleanResponse{Preview: false, InvalidCount: len(invalid), RemovedCount: removed}),
	})
}

func (s *Server) handleHostLaunchPreview(w http.ResponseWriter, r *http.Request) {
	host := model.NormalizeCoreHostType(r.URL.Query().Get("host"))
	if host == "" {
		writeError(w, http.StatusBadRequest, "INVALID_HOST", "请通过 host 指定 app、ide、vscode 或 cli")
		return
	}
	verify := strings.EqualFold(r.URL.Query().Get("verify"), "true") || r.URL.Query().Get("verify") == "1"
	preview, err := s.studioService.GetHostLaunchPreview(host)
	if err != nil {
		writeError(w, http.StatusBadRequest, "HOST_PREVIEW_FAILED", err.Error())
		return
	}
	out := hostLaunchPreviewResponse{Host: host, Preview: preview}
	if verify {
		if ver, vErr := s.studioService.VerifyHostLaunchConfig(host); vErr == nil {
			out.Verification = ver
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out)})
}

func (s *Server) handleHostMigrateEnv(w http.ResponseWriter, r *http.Request) {
	var req confirmOnlyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "参数格式无效")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"迁移共享外部环境变量会修改系统/用户级代理变量，请征得用户确认后传入 confirm=true",
			"确认后运行: studioctl host migrate-env --confirm --json")
		return
	}
	if err := s.studioService.MigrateSharedHostEnvironment(); err != nil {
		writeError(w, http.StatusBadRequest, "HOST_MIGRATE_ENV_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "host_migrate_env", "外部 AI 已迁移宿主共享环境变量", "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(service.BuildControlHosts(s.studioService, true)),
	})
}

func (s *Server) handleModelsSync(w http.ResponseWriter, r *http.Request) {
	var req modelsSyncRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "参数格式无效")
		return
	}
	var health model.UpstreamHealthStatus
	if req.RetryUpstream {
		health = s.studioService.RetryUpstreamSync()
	} else {
		if err := s.studioService.SyncOfficialModels(); err != nil {
			writeError(w, http.StatusBadGateway, "MODELS_SYNC_FAILED", "同步官方模型目录失败，请检查账号授权与代理网络")
			return
		}
		health = s.studioService.GetUpstreamHealth()
	}
	health = service.SanitizeUpstreamHealth(health)
	snap := s.studioService.GetOfficialCatalog()
	service.EmitExternalControlAction(s.studioService, "models_sync", "外部 AI 已刷新官方模型目录", "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(modelsSyncResponse{OfficialModelCount: len(snap.Models), UpstreamHealth: health}),
	})
}

func (s *Server) handleBYOKModelUpdate(w http.ResponseWriter, r *http.Request) {
	var req model.ControlBYOKModelUpdateRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.BindingID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供 binding_id 及需要更新的模型属性")
		return
	}
	summary, err := service.ApplyControlSingleBYOKModel(s.studioService, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BYOK_MODEL_UPDATE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "byok_model_update", "外部 AI 已更新自定义模型配置", summary.BindingID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(summary)})
}

func (s *Server) handleBYOKModelRemove(w http.ResponseWriter, r *http.Request) {
	var req removeModelRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.BindingID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要删除的 binding_id")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			fmt.Sprintf("删除自定义模型绑定 %q 及其关联路由属于破坏性操作，请征得用户确认后传入 confirm=true", req.BindingID),
			fmt.Sprintf("确认后运行: studioctl byok model remove %s --confirm --json", req.BindingID))
		return
	}
	if err := s.studioService.DeleteSingleModel(strings.TrimSpace(req.BindingID)); err != nil {
		writeError(w, http.StatusBadRequest, "BYOK_MODEL_REMOVE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "byok_model_remove", "外部 AI 已删除自定义模型绑定", req.BindingID)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(map[string]string{"deleted_binding_id": strings.TrimSpace(req.BindingID)}),
	})
}

func (s *Server) handlePricingGet(w http.ResponseWriter, r *http.Request) {
	cfg := s.studioService.GetConfig()
	overrides := cfg.PricingOverrides
	if overrides == nil {
		overrides = map[string]model.ModelPricingOverride{}
	}
	out := pricingResponse{
		HasCustomPricingPath: cfg.CustomPricingPath != nil && strings.TrimSpace(*cfg.CustomPricingPath) != "",
		Overrides:            overrides,
	}
	if q := strings.TrimSpace(r.URL.Query().Get("query")); q != "" {
		if matches, err := s.studioService.SearchPricingCatalog(q, 20); err == nil {
			out.CatalogMatches = matches
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out)})
}

func (s *Server) handlePricingSet(w http.ResponseWriter, r *http.Request) {
	var req pricingSetRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.TargetKey) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定模型计价键 target_key")
		return
	}
	key := strings.TrimSpace(req.TargetKey)
	if req.Clear {
		if err := s.studioService.SetModelPricingOverride(key, nil); err != nil {
			writeError(w, http.StatusBadRequest, "PRICING_SET_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "pricing_clear", "外部 AI 已清除自定义模型计价规则", key)
		s.handlePricingGet(w, r)
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	switch mode {
	case "alias", "custom", "free":
	default:
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "mode 仅支持 alias、custom 或 free，清除规则请传 clear=true")
		return
	}
	override := &model.ModelPricingOverride{
		Mode: mode, AliasKey: strings.TrimSpace(req.AliasKey),
		Input: req.Input, Output: req.Output, CacheRead: req.CacheRead, CacheWrite: req.CacheWrite, Reasoning: req.Reasoning,
	}
	if err := s.studioService.SetModelPricingOverride(key, override); err != nil {
		writeError(w, http.StatusBadRequest, "PRICING_SET_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "pricing_set", "外部 AI 已更新模型计价覆盖规则", key)
	s.handlePricingGet(w, r)
}
