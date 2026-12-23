package control

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (s *Server) handleHostsList(w http.ResponseWriter, r *http.Request) {
	fresh := strings.EqualFold(r.URL.Query().Get("fresh"), "true") || r.URL.Query().Get("fresh") == "1"
	hosts := service.BuildControlHosts(s.studioService, fresh)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(hosts)})
}

func (s *Server) handleHostConnect(w http.ResponseWriter, r *http.Request) {
	var req hostRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	targets, err := resolveHostOperationTargets(s.studioService, req.Host)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_HOST", err.Error())
		return
	}
	var results []model.HostProxyToggleResult
	var warnings, nextActions []string
	for _, ht := range targets {
		res, err := s.studioService.InjectHostProxy(ht)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s 接入失败: %v", model.HostDisplayName(ht), err))
			continue
		}
		results = append(results, *res)
		if res.RestartRequired {
			nextActions = append(nextActions, fmt.Sprintf("请提醒用户保存 %s 工作并确认后运行: studioctl host restart %s --confirm", model.HostDisplayName(ht), ht))
		}
		if ht == model.HostTypeCLI {
			nextActions = append(nextActions, "CLI 接入已完成，用户在终端运行 agy-studio 即可走本地中枢")
		}
	}
	if len(results) == 0 && len(warnings) > 0 {
		writeError(w, http.StatusBadRequest, "HOST_CONNECT_FAILED", strings.Join(warnings, "; "))
		return
	}
	hosts := service.BuildControlHosts(s.studioService, true)
	for _, h := range hosts {
		if h.LocalGeminiApiKeyActive {
			warnings = append(warnings, fmt.Sprintf("%s 检测到本地 Gemini API Key，请求会绕过中枢", h.Name))
			nextActions = append(nextActions, fmt.Sprintf("征得用户同意后运行: studioctl host clear-local-key %s --confirm", h.Type))
		}
	}
	service.EmitExternalControlAction(s.studioService, "host_connect", fmt.Sprintf("外部 AI 已接入宿主 (%s)", strings.Join(targets, ", ")), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(hostToggleResponse{Results: results, Hosts: &hosts}),
		Warnings:    warnings,
		NextActions: nextActions,
	})
}

func (s *Server) handleHostDisconnect(w http.ResponseWriter, r *http.Request) {
	var req hostRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	targets, err := resolveHostOperationTargets(s.studioService, req.Host)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_HOST", err.Error())
		return
	}
	var results []model.HostProxyToggleResult
	var warnings, nextActions []string
	for _, ht := range targets {
		res, err := s.studioService.RestoreHostProxy(ht)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s 断开失败: %v", model.HostDisplayName(ht), err))
			continue
		}
		results = append(results, *res)
		if res.RestartRequired {
			nextActions = append(nextActions, fmt.Sprintf("建议提醒用户保存工作后重启 %s 以彻底切回官方直连", model.HostDisplayName(ht)))
		}
	}
	if len(results) == 0 && len(warnings) > 0 {
		writeError(w, http.StatusBadRequest, "HOST_DISCONNECT_FAILED", strings.Join(warnings, "; "))
		return
	}
	service.EmitExternalControlAction(s.studioService, "host_disconnect", fmt.Sprintf("外部 AI 已恢复宿主直连 (%s)", strings.Join(targets, ", ")), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(hostToggleResponse{Results: results}),
		Warnings:    warnings,
		NextActions: nextActions,
	})
}

func (s *Server) handleHostControl(w http.ResponseWriter, r *http.Request) {
	var req hostControlRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	ht := model.NormalizeCoreHostType(req.Host)
	if ht == "" || ht == model.HostTypeCLI {
		writeError(w, http.StatusBadRequest, "INVALID_HOST", "进程控制仅支持 app / ide / vscode(extension)")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action != "start" && action != "restart" && action != "stop" {
		writeError(w, http.StatusBadRequest, "INVALID_ACTION", "action 仅支持 start / restart / stop")
		return
	}
	if (action == "restart" || action == "stop") && !req.Confirm {
		writeError(
			w,
			http.StatusPreconditionRequired,
			"CONFIRMATION_REQUIRED",
			fmt.Sprintf("对 %s 执行 %s 会关闭当前客户端进程，请先提醒用户保存未保存代码并征得同意", model.HostDisplayName(ht), action),
			fmt.Sprintf("用户确认后运行: studioctl host %s %s --confirm", action, ht),
		)
		return
	}
	var preflight *model.HostLaunchPreflightResult
	if (action == "start" || action == "restart") && !req.SkipPreflight {
		pf := s.studioService.PrepareHostLaunch(ht)
		preflight = &pf
		if pf.Status == model.HostLaunchPreflightFailed {
			writeEnvelope(w, http.StatusConflict, Envelope{
				OK:        false,
				Data:      responseData(hostControlResponse{Preflight: &pf}),
				Error:     fmt.Sprintf("启动前节点与模型目录预检失败: %s", pf.Message),
				ErrorCode: "LAUNCH_PREFLIGHT_FAILED",
				NextActions: []string{
					"先排查代理节点（studioctl doctor --json）",
					fmt.Sprintf("若仍要强制启动，追加 --skip-preflight 参数"),
				},
			})
			return
		}
	}
	res, err := s.studioService.ControlHostProcess(ht, action)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "HOST_CONTROL_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "host_"+action, fmt.Sprintf("外部 AI 已对 %s 执行 %s", model.HostDisplayName(ht), action), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(hostControlResponse{Result: res, Preflight: preflight}),
	})
}

func (s *Server) handleHostClearLocalKey(w http.ResponseWriter, r *http.Request) {
	var req hostClearRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	ht := model.NormalizeCoreHostType(req.Host)
	if ht == "" {
		ht = model.HostTypeApp
	}
	if !req.Confirm {
		writeError(
			w,
			http.StatusPreconditionRequired,
			"CONFIRMATION_REQUIRED",
			fmt.Sprintf("清除 %s 的本地 Gemini API Key 属于敏感操作，请先征得用户确认", model.HostDisplayName(ht)),
			fmt.Sprintf("用户确认后运行: studioctl host clear-local-key %s --confirm", ht),
		)
		return
	}
	if err := s.studioService.ClearHostLocalGeminiApiKey(ht); err != nil {
		writeError(w, http.StatusBadRequest, "CLEAR_LOCAL_KEY_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "clear_local_key", fmt.Sprintf("外部 AI 已清除 %s 本地 Gemini API Key", model.HostDisplayName(ht)), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(clearKeyResponse{Host: ht, Cleared: true}),
		NextActions: []string{fmt.Sprintf("建议提醒用户保存工作并重启 %s 刷新模型列表", model.HostDisplayName(ht))},
	})
}

func (s *Server) handleHUDStatus(w http.ResponseWriter, _ *http.Request) {
	cfg, _ := s.studioService.GetComposerConfig()
	statuses, err := s.studioService.GetHostCDPStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "HUD_STATUS_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(hudResponse{Config: cfg, Hosts: statuses}),
	})
}

func (s *Server) handleHUDTune(w http.ResponseWriter, r *http.Request) {
	var req enableHUDRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	cfg, _ := s.studioService.GetComposerConfig()
	if err := applyPetTuning(&cfg, req); err != nil {
		writeError(w, http.StatusBadRequest, "HUD_PET_INVALID", err.Error())
		return
	}
	if err := s.studioService.SaveComposerConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, "HUD_SAVE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "hud_tune", "外部 AI 已调整输入框宠物的大小、速度或阶段", "")
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(hudResponse{Config: cfg})})
}

func applyPetTuning(cfg *model.ComposerHUDConfig, req enableHUDRequest) error {
	if req.ResetPet {
		cfg.PetSizeScale = 0
		cfg.PetSpeedScale = 0
		cfg.PetStageThresholds = nil
		cfg.HideOctopus = false
	}
	if req.ShowPet != nil {
		cfg.HideOctopus = !*req.ShowPet
	}
	if req.PetSize != nil {
		if *req.PetSize != 0 && (*req.PetSize < 75 || *req.PetSize > 150) {
			return fmt.Errorf("宠物大小需在 75 到 150 之间，100 表示默认")
		}
		cfg.PetSizeScale = *req.PetSize
	}
	if req.PetSpeed != nil {
		if *req.PetSpeed != 0 && (*req.PetSpeed < 50 || *req.PetSpeed > 200) {
			return fmt.Errorf("宠物速度需在 50 到 200 之间，100 表示默认")
		}
		cfg.PetSpeedScale = *req.PetSpeed
	}
	if req.PetStages != nil {
		stages := *req.PetStages
		if len(stages) == 0 {
			cfg.PetStageThresholds = nil
			return nil
		}
		if len(stages) != 2 || stages[0] < 1 || stages[1] > 99 || stages[0] >= stages[1] {
			return fmt.Errorf("三阶段需要两个递增分界，例如 30,70，范围是 1 到 99")
		}
		cfg.PetStageThresholds = []int{stages[0], stages[1]}
	}
	return nil
}

func (s *Server) handleHUDEnable(w http.ResponseWriter, r *http.Request) {
	var req enableHUDRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	cfg, _ := s.studioService.GetComposerConfig()
	cfg.AutoInject = true
	if req.OptimizeModel != nil {
		cfg.OptimizeModel = strings.TrimSpace(*req.OptimizeModel)
	}
	if err := applyPetTuning(&cfg, req); err != nil {
		writeError(w, http.StatusBadRequest, "HUD_PET_INVALID", err.Error())
		return
	}
	if err := s.studioService.SaveComposerConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, "HUD_SAVE_FAILED", err.Error())
		return
	}

	target := strings.ToLower(strings.TrimSpace(req.Host))
	if target == "" {
		target = "all"
	}
	cdpTargets := resolveCDPHosts(target)
	var warnings, nextActions, pendingRestart []string
	for _, ht := range cdpTargets {
		if ht == model.HostTypeIDE || ht == model.HostTypeExtension {
			if err := s.studioService.EnableHostCDPDebug(ht); err != nil {
				warnings = append(warnings, fmt.Sprintf("写入 %s 调试端口配置失败: %v", model.HostDisplayName(ht), err))
			}
		}
	}
	if err := s.studioService.InjectHostComposer(target); err != nil {
		warnings = append(warnings, err.Error())
	}
	statuses, _ := s.studioService.GetHostCDPStatus()
	for _, st := range statuses {
		if st.IsInstalled && !st.IsInjected && (st.NeedsRestart || st.DebugPort == 0) {
			pendingRestart = append(pendingRestart, string(st.HostType))
			if st.HostType == model.HostTypeApp {
				nextActions = append(nextActions, "Antigravity App 必须通过 Studio 启动/重启以附带调试端口：提醒用户保存工作后运行 studioctl host restart app --confirm")
			} else {
				nextActions = append(nextActions, fmt.Sprintf("%s 已写入调试配置，提醒用户保存工作并重启后生效：studioctl host restart %s --confirm", model.HostDisplayName(st.HostType), st.HostType))
			}
		}
	}
	service.EmitExternalControlAction(s.studioService, "hud_enable", "外部 AI 已开启宿主界面增强 (Composer HUD)", "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(hudResponse{Config: cfg, Hosts: statuses, PendingRestart: &pendingRestart}),
		Warnings:    warnings,
		NextActions: nextActions,
	})
}

func (s *Server) handleHUDDisable(w http.ResponseWriter, r *http.Request) {
	var req hostRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	cfg, _ := s.studioService.GetComposerConfig()
	cfg.AutoInject = false
	if err := s.studioService.SaveComposerConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, "HUD_SAVE_FAILED", err.Error())
		return
	}
	target := strings.TrimSpace(req.Host)
	if target == "" {
		target = "all"
	}
	_ = s.studioService.StopHostComposer(target)
	statuses, _ := s.studioService.GetHostCDPStatus()
	service.EmitExternalControlAction(s.studioService, "hud_disable", "外部 AI 已关闭宿主界面增强 (Composer HUD)", "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(hudResponse{Config: cfg, Hosts: statuses}),
	})
}

func (s *Server) handleExperimentsGet(w http.ResponseWriter, _ *http.Request) {
	cfg := s.studioService.GetConfig()
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(experimentsResponse{Config: cfg.HostExperiments, Status: s.studioService.GetHostExperimentsStatus()}),
	})
}

func (s *Server) handleExperimentsSet(w http.ResponseWriter, r *http.Request) {
	var req experimentsRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	next := s.studioService.GetConfig().HostExperiments
	if req.Enabled != nil {
		next.Enabled = *req.Enabled
	}
	if req.Replace || next.Overrides == nil && len(req.Overrides) > 0 {
		next.Overrides = map[string]bool{}
	}
	for _, k := range req.Remove {
		delete(next.Overrides, strings.TrimSpace(k))
	}
	for k, v := range req.Overrides {
		next.Overrides[k] = v
	}
	if err := s.studioService.SaveHostExperimentsConfig(next); err != nil {
		writeError(w, http.StatusBadRequest, "EXPERIMENTS_SAVE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "host_experiments", "外部 AI 已更新宿主实验标志覆写配置", "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(experimentsResponse{Config: s.studioService.GetConfig().HostExperiments, Status: s.studioService.GetHostExperimentsStatus()}),
	})
}

func (s *Server) handleBYOKPresets(w http.ResponseWriter, _ *http.Request) {
	presets := s.studioService.GetProviderPresets()
	out := make([]map[string]string, 0, len(presets))
	for _, p := range presets {
		out = append(out, map[string]string{
			"id":               p.ID,
			"name":             p.Name,
			"name_en":          p.NameEn,
			"protocol":         p.Protocol,
			"default_base_url": p.DefaultBaseURL,
			"tag_type":         p.TagType,
			"description":      p.Description,
		})
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out)})
}

func (s *Server) handleBYOKProviders(w http.ResponseWriter, _ *http.Request) {
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(service.BuildControlBYOKProviders(s.studioService)),
	})
}

func (s *Server) handleBYOKUpsert(w http.ResponseWriter, r *http.Request) {
	var req model.ControlBYOKUpsertRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	res, err := service.QuickUpsertBYOKProvider(s.studioService, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BYOK_UPSERT_FAILED", err.Error())
		return
	}
	verb := "更新"
	if res.Created {
		verb = "添加"
	}
	service.EmitExternalControlAction(
		s.studioService,
		"byok_upsert",
		fmt.Sprintf("外部 AI 已%s BYOK 服务商 %s（%d 个模型）", verb, res.Provider.Name, len(res.Provider.Models)),
		"",
	)
	var warnings, nextActions []string
	if res.FetchWarning != "" {
		warnings = append(warnings, "拉取上游模型目录失败: "+res.FetchWarning)
	}
	if res.NeedsClientRefresh {
		nextActions = append(nextActions, "新模型已写入中枢；若客户端已开启且模型列表未出现，可提醒用户在客户端刷新或重启")
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(res),
		Warnings:    warnings,
		NextActions: nextActions,
	})
}

func (s *Server) handleBYOKTest(w http.ResponseWriter, r *http.Request) {
	var req testModelRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供要测试的 provider_id / binding_id / model_id")
		return
	}
	res, err := s.studioService.TestModelConnection(model.TestModelRequest{
		ModelID:    strings.TrimSpace(req.Target),
		CheckTools: req.CheckTools,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "BYOK_TEST_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(res)})
}

func (s *Server) handleBYOKToggle(w http.ResponseWriter, r *http.Request) {
	var req toggleBindingRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.BindingID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定 binding_id")
		return
	}
	if err := s.studioService.ToggleCustomModel(strings.TrimSpace(req.BindingID)); err != nil {
		writeError(w, http.StatusBadRequest, "BYOK_TOGGLE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "byok_toggle", fmt.Sprintf("外部 AI 已切换自定义模型 %s 开关", req.BindingID), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(map[string]string{"binding_id": req.BindingID}),
	})
}

func (s *Server) handleBYOKRemove(w http.ResponseWriter, r *http.Request) {
	var req removeProviderRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.ProviderID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定 provider_id")
		return
	}
	if !req.Confirm {
		writeError(
			w,
			http.StatusPreconditionRequired,
			"CONFIRMATION_REQUIRED",
			fmt.Sprintf("删除服务商 %q 及其全部绑定模型属于破坏性操作，请先征得用户确认", req.ProviderID),
			fmt.Sprintf("用户确认后运行: studioctl byok remove %s --confirm", req.ProviderID),
		)
		return
	}
	if err := s.studioService.DeleteProviderConfig(strings.TrimSpace(req.ProviderID)); err != nil {
		writeError(w, http.StatusBadRequest, "BYOK_REMOVE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "byok_remove", fmt.Sprintf("外部 AI 已删除 BYOK 服务商 %s", req.ProviderID), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(map[string]string{"deleted_provider_id": req.ProviderID}),
	})
}

func resolveHostOperationTargets(svc *service.StudioService, raw string) ([]model.HostType, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || trimmed == "all" {
		hosts := svc.GetHosts()
		var out []model.HostType
		for _, h := range hosts {
			if h.IsInstalled {
				out = append(out, model.NormalizeCoreHostType(h.Type))
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("未检测到已安装的受支持宿主（app / ide / vscode / cli）")
		}
		return out, nil
	}
	ht := model.NormalizeCoreHostType(trimmed)
	if ht == "" {
		return nil, fmt.Errorf("不支持的宿主 %q，仅支持 app / ide / vscode / cli / all", raw)
	}
	return []model.HostType{ht}, nil
}

func resolveCDPHosts(target string) []model.HostType {
	if target == "" || target == "all" {
		return []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension}
	}
	if ht := model.NormalizeCoreHostType(target); ht != "" && ht != model.HostTypeCLI {
		return []model.HostType{ht}
	}
	return nil
}
