package control

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (s *Server) handleHostsList(w http.ResponseWriter, r *http.Request) {
	fresh := strings.EqualFold(r.URL.Query().Get("fresh"), "true") || r.URL.Query().Get("fresh") == "1"
	versions := strings.EqualFold(r.URL.Query().Get("versions"), "true") || r.URL.Query().Get("versions") == "1"
	if versions {
		_ = s.studioService.CheckHostVersions(true)
	}
	hosts := service.BuildControlHosts(s.studioService, fresh && !versions)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(hosts)})
}

func (s *Server) handleHostConnect(w http.ResponseWriter, r *http.Request) {
	var req wire.HostRequest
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
	var req wire.HostRequest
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
	var req wire.HostControlRequest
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
	var req wire.HostClearRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	ht := model.NormalizeCoreHostType(req.Host)
	if ht != model.HostTypeApp {
		writeError(w, http.StatusBadRequest, "INVALID_HOST", "仅支持清除 App 的本地 Gemini 密钥，请明确指定 app")
		return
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

func buildExperimentCatalogEntries(cfg model.HostExperimentsConfig) []experimentCatalogEntry {
	groups := model.HostExperimentCatalog()
	out := make([]experimentCatalogEntry, 0, 32)
	for _, g := range groups {
		for _, item := range g.Items {
			out = append(out, experimentCatalogEntry{
				HostExperimentCatalogItem: item,
				Enabled:                   item.IsEnabled(cfg),
			})
		}
	}
	return out
}

func (s *Server) handleExperimentsGet(w http.ResponseWriter, _ *http.Request) {
	cfg := s.studioService.GetConfig().HostExperiments
	writeEnvelope(w, http.StatusOK, Envelope{
		OK: true,
		Data: responseData(experimentsResponse{
			Config:  cfg,
			Status:  s.studioService.GetHostExperimentsStatus(),
			Catalog: buildExperimentCatalogEntries(cfg),
		}),
	})
}

func (s *Server) handleExperimentsSet(w http.ResponseWriter, r *http.Request) {
	var req wire.ExperimentsRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	enable := req.EnableAll || req.Enabled != nil && *req.Enabled
	disable := req.DisableAll || req.Enabled != nil && !*req.Enabled
	if enable && disable {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "启用和停用实验覆写不能同时指定")
		return
	}
	if req.EnableAll && !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			"全部开启包含桌面控制、原生记忆、远程浏览器流和外部代理迁移，可能影响客户端运行和数据存储。",
			"请先征得用户确认，再运行 studioctl experiments set --enable-all --confirm 或传入 confirm=true")
		return
	}
	next := s.studioService.GetConfig().HostExperiments
	paused := !next.Enabled && len(next.Overrides) > 0
	if req.DisableAll {
		next = model.HostExperimentsConfig{}
	} else {
		if req.Enabled != nil {
			next.Enabled = *req.Enabled
		}
		if req.Replace || (next.Overrides == nil && (len(req.Overrides) > 0 || len(req.Items) > 0 || req.EnableAll)) {
			next.Overrides = map[string]bool{}
		}
		if req.EnableAll {
			for _, g := range model.HostExperimentCatalog() {
				for _, item := range g.Items {
					for _, flag := range item.Flags {
						next.Overrides[flag] = !item.Inverted
					}
				}
			}
			next.Enabled = true
		}
		for _, k := range req.Remove {
			delete(next.Overrides, strings.TrimSpace(k))
		}
		for id, on := range req.Items {
			item, ok := model.FindHostExperimentItem(id)
			if !ok {
				writeError(w, http.StatusBadRequest, "INVALID_EXPERIMENT_ITEM", fmt.Sprintf("未找到内置实验项 %q，请先运行 studioctl experiments get 查看 catalog", id))
				return
			}
			for _, flag := range item.Flags {
				if on {
					next.Overrides[flag] = !item.Inverted
				} else {
					delete(next.Overrides, flag)
				}
			}
			if on && req.Enabled == nil && !paused {
				next.Enabled = true
			}
		}
		for k, v := range req.Overrides {
			next.Overrides[k] = v
		}
		if req.Enabled == nil && len(req.Items) > 0 && len(next.Overrides) == 0 {
			next.Enabled = false
		}
	}
	if err := s.studioService.SaveHostExperimentsConfig(next); err != nil {
		writeError(w, http.StatusBadRequest, "EXPERIMENTS_SAVE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "host_experiments", "外部 AI 已更新宿主实验标志覆写配置", "")
	saved := s.studioService.GetConfig().HostExperiments
	writeEnvelope(w, http.StatusOK, Envelope{
		OK: true,
		Data: responseData(experimentsResponse{
			Config:  saved,
			Status:  s.studioService.GetHostExperimentsStatus(),
			Catalog: buildExperimentCatalogEntries(saved),
		}),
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
		warnings = append(warnings, res.FetchWarning)
	}
	for _, test := range res.TestResults {
		if test.Status != "success" {
			warnings = append(warnings, "服务商已保存，但有模型未通过测试。请检查 test_results 再确认可用性")
			break
		}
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
	var req wire.TestModelRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供要测试的 provider_id / binding_id / model_id")
		return
	}
	if req.All {
		results, err := s.studioService.TestProviderModels(strings.TrimSpace(req.Target))
		if err != nil {
			writeError(w, http.StatusBadRequest, "BYOK_TEST_FAILED", err.Error())
			return
		}
		summaries := make([]model.ModelTestResult, 0, len(results))
		allOK := len(results) > 0
		for i := range results {
			item := model.ControlModelTestSummary(&results[i], results[i].BindingID)
			if item.Status != "success" {
				allOK = false
			}
			summaries = append(summaries, item)
		}
		env := Envelope{OK: allOK, Data: responseData(summaries)}
		if !allOK {
			env.ErrorCode = "BYOK_TEST_FAILED"
			env.Error = "部分或全部模型测试未通过，请逐项核对结果"
		}
		writeEnvelope(w, http.StatusOK, env)
		return
	}
	res, err := s.studioService.TestModelConnection(model.TestModelRequest{
		ModelID:         strings.TrimSpace(req.Target),
		VariantID:       strings.TrimSpace(req.VariantID),
		CheckTools:      req.CheckTools || req.ToolProbeStream,
		ToolProbeStream: req.ToolProbeStream,
		CheckFast:       req.CheckFast,
	})
	if err != nil || res == nil {
		writeError(w, http.StatusBadGateway, "BYOK_TEST_FAILED", "未能完成测试，请检查服务商配置和网络")
		return
	}
	summary := model.ControlModelTestSummary(res, req.Target)
	env := Envelope{OK: summary.Status == "success", Data: responseData(&summary)}
	if !env.OK {
		env.ErrorCode = "BYOK_TEST_FAILED"
		env.Error = summary.Error
	}
	writeEnvelope(w, http.StatusOK, env)
}

func (s *Server) handleBYOKToggle(w http.ResponseWriter, r *http.Request) {
	var req wire.ToggleBindingRequest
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
	var req wire.RemoveProviderRequest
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
	if trimmed == "all" {
		hosts := svc.GetHosts()
		var out []model.HostType
		for _, h := range hosts {
			if host := model.NormalizeCoreHostType(h.Type); h.IsInstalled && host != "" {
				out = append(out, host)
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
