package control

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (s *Server) handleAccountProxySet(w http.ResponseWriter, r *http.Request) {
	var req wire.AccountProxyRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" || req.Enabled == nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定账号和操作，enabled=true 设置专属代理，false 清除")
		return
	}
	summary, err := service.ApplyControlAccountProxy(s.studioService, proxyInput(req))
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_PROXY_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "account_proxy", fmt.Sprintf("外部 AI 已更新 %s 的专属代理", summary.Email), "")
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(summary)})
}

func (s *Server) handleAccountProxyTest(w http.ResponseWriter, r *http.Request) {
	var req wire.AccountProxyRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要探测的账号和代理")
		return
	}
	result, err := service.TestControlAccountProxy(s.studioService, proxyInput(req))
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_PROXY_TEST_FAILED", err.Error())
		return
	}
	writeProxyProbe(w, result)
}

func proxyInput(req wire.AccountProxyRequest) service.ControlAccountProxyInput {
	return service.ControlAccountProxyInput{
		TestBeforeSave: req.TestBeforeSave,
		Target:         req.Target, Enabled: req.Enabled != nil && *req.Enabled, Protocol: req.Protocol, Host: req.Host, Port: req.Port,
		Username: req.Username, Password: req.Password, PasswordEnv: req.PasswordEnv,
	}
}

func (s *Server) handleAccountSwitch(w http.ResponseWriter, r *http.Request) {
	var req wire.AccountSwitchRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要切换的账号")
		return
	}
	if !req.Confirm {
		message := "切号会更新 App、CLI 和 VS Code 的共享登录，也可能更新 Studio 主账号。"
		if req.ApplyIDE {
			message += "本次还会更新 IDE。"
		}
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED", message+"请说明影响范围和要重启的客户端，确认后再执行。")
		return
	}
	report, err := service.SwitchControlAccount(s.studioService, service.ControlAccountSwitchInput{
		Target: req.Target, ApplyIDE: req.ApplyIDE, ApplyAppCLI: req.ApplyAppCLI,
		RestartIDE: req.RestartIDE, RestartApp: req.RestartApp, RestartVSCode: req.RestartVSCode,
	})
	if report == nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_SWITCH_FAILED", "切换未完成，请在 Studio 中检查目标账号是否需要重新授权")
		return
	}
	env := switchOutcome(report, err)
	if env.OK {
		service.EmitExternalControlAction(s.studioService, "account_switch", "外部 AI 已完成账号切换", "")
	}
	writeEnvelope(w, http.StatusOK, env)
}

// 切号的桌面报告含完整代理、错误原文和账号资料，控制面只交付逐端结论。
func switchOutcome(report *model.AccountSwitchReport, err error) Envelope {
	out := accountSwitchSummary{OverallStatus: report.OverallStatus, PrimaryAccountUpdated: report.PrimaryAccountUpdated, TargetEmail: maskedLogin(report.TargetEmail), Targets: map[string]switchTargetSummary{}}
	env := Envelope{OK: err == nil && report.OverallStatus == model.SwitchOverallSuccess}
	for _, key := range []string{"shared_file", "system", "app", "cli", "extension", "ide"} {
		st, ok := report.Targets[key]
		if !ok || st.Status == model.SwitchTargetNotRequested {
			continue
		}
		out.Targets[key] = switchTargetSummary{Status: st.Status, RollbackIncomplete: st.RollbackIncomplete}
		if st.Status == model.SwitchTargetPendingRestart {
			env.NextActions = append(env.NextActions, "请核对 "+key+" 的登录账号。如未切换，保存工作并确认后可尝试重启再切换")
		}
		if st.Status == model.SwitchTargetFailed || st.Status == model.SwitchTargetPendingRestart || st.RollbackIncomplete {
			env.OK = false
		}
	}
	env.Data = responseData(out)
	if !env.OK {
		env.ErrorCode = "ACCOUNT_SWITCH_INCOMPLETE"
		env.Error = "部分客户端尚未确认切换，请按各端状态检查，不要重复切换已完成的客户端"
	}
	return env
}

func (s *Server) handleAccountMeta(w http.ResponseWriter, r *http.Request) {
	var req wire.AccountMetaRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要整理的账号")
		return
	}
	if req.Primary == nil && req.Pinned == nil && req.Disabled == nil && req.Tags == nil && req.Note == nil && req.Tier == nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请选择要修改的账号属性")
		return
	}
	summary, err := service.ApplyControlAccountMeta(s.studioService, req.Target, req.Primary, req.Pinned, req.Disabled, req.Tags, req.Note, req.Tier)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_META_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(summary)})
}

func (s *Server) handleQuotaRefresh(w http.ResponseWriter, r *http.Request) {
	var req wire.QuotaRefreshRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "额度刷新参数无效: "+err.Error())
		return
	}
	configure := req.Enabled != nil || req.ActiveSeconds != nil || req.BackgroundSeconds != nil || req.IdleRefreshEnabled != nil
	if configure {
		if req.RefreshNow || req.All || req.Target != "" {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "自动刷新设置对全部账号生效，请与单次刷新分开操作")
			return
		}
		if err := service.ApplyControlQuotaRefresh(s.studioService, req.Enabled, req.ActiveSeconds, req.BackgroundSeconds, req.IdleRefreshEnabled); err != nil {
			writeError(w, http.StatusBadRequest, "QUOTA_CONFIG_FAILED", err.Error())
			return
		}
		s.handleSettingsGet(w, r)
		return
	}
	if !req.RefreshNow || (strings.TrimSpace(req.Target) != "") == req.All {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "刷新额度请指定 --target 账号或 --all，MCP 使用 refresh_now=true 并指定 target 或 all=true")
		return
	}
	result, err := service.RefreshControlQuotaWithOptions(s.studioService, req.Target, req.CheckAvailability)
	if err != nil {
		writeError(w, http.StatusBadRequest, "QUOTA_REFRESH_FAILED", "未完成额度刷新，请核对目标账号、授权和网络")
		return
	}
	writeEnvelope(w, http.StatusOK, quotaOutcome(result))
}

// 刷新接口可能返回部分失败、跳过，或带有上游原文。逐号核对后再报告结果。
func quotaOutcome(result service.ControlQuotaRefreshResult) Envelope {
	var succeeded, skipped, failed int
	check := func(item model.QuotaRefreshResult) model.QuotaRefreshResult {
		item.Message, item.ProbeMessage, item.Email = "", "", maskedLogin(item.Email)
		switch {
		case item.Skipped:
			skipped++
		case item.Success:
			succeeded++
		default:
			failed++
		}
		return item
	}
	if result.Account != nil {
		result.Account = new(check(*result.Account))
	}
	if result.All != nil {
		clean := make(map[string]model.QuotaRefreshResult, len(result.All))
		for id, item := range result.All {
			clean[id] = check(item)
		}
		result.All = clean
	}
	env := Envelope{OK: succeeded > 0 && failed == 0 && skipped == 0, Data: responseData(result)}
	if !env.OK {
		env.ErrorCode = "QUOTA_REFRESH_INCOMPLETE"
		env.Error = fmt.Sprintf("额度刷新成功 %d 个，跳过 %d 个，失败 %d 个。请核对账号状态，仅复查未完成的账号", succeeded, skipped, failed)
	}
	return env
}

func (s *Server) handleOutboundProxySet(w http.ResponseWriter, r *http.Request) {
	var req wire.OutboundProxyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "出站代理参数无效")
		return
	}
	if req == (wire.OutboundProxyRequest{}) {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定需要更改的出站设置")
		return
	}
	saved, err := service.ApplyControlOutboundProxy(s.studioService, outboundInput(req))
	if err != nil {
		writeError(w, http.StatusBadRequest, "OUTBOUND_PROXY_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "outbound_proxy", "外部 AI 已更新全局出站代理", string(saved.Mode))
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(redactOutbound(saved))})
}

func (s *Server) handleOutboundProxyTest(w http.ResponseWriter, r *http.Request) {
	var req wire.OutboundProxyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "出站代理探测参数无效")
		return
	}
	result, err := service.TestControlOutboundProxy(s.studioService, outboundInput(req))
	if err != nil {
		writeError(w, http.StatusBadRequest, "OUTBOUND_PROXY_TEST_FAILED", err.Error())
		return
	}
	writeProxyProbe(w, result)
}

func outboundInput(req wire.OutboundProxyRequest) service.ControlOutboundProxyInput {
	return service.ControlOutboundProxyInput{
		TestBeforeSave: req.TestBeforeSave,
		Mode:           req.Mode, Protocol: req.Protocol, Host: req.Host, Port: req.Port, Fallback: req.Fallback,
		Username: req.Username, Password: req.Password, PasswordEnv: req.PasswordEnv, ClearAuth: req.ClearAuth,
	}
}

func redactOutbound(cfg model.OutboundProxyConfig) outboundSummary {
	return outboundSummary{Mode: cfg.Mode, Protocol: cfg.Protocol, Host: cfg.Host, Port: cfg.Port, HasAuth: cfg.Auth != nil && cfg.Auth.Username != "", FallbackToDirect: cfg.FallbackToDirect}
}

func writeProxyProbe(w http.ResponseWriter, result *model.OutboundProxyTestResult) {
	if result == nil {
		writeError(w, http.StatusBadGateway, "PROXY_TEST_FAILED", "未收到代理检查结果")
		return
	}
	// 上游的原始错误片段可能包含请求地址或认证信息。
	probe := *result
	probe.Error, probe.Warning = "", ""
	env := Envelope{OK: probe.Success && !probe.FellBackToDirect}
	if !env.OK {
		env.ErrorCode = "PROXY_TEST_FAILED"
		env.Error = "目标线路不可用，请检查代理地址、端口和认证信息，保留原配置"
		if probe.FellBackToDirect {
			env.Error = "指定代理不可用，只有直连探测通过。原配置未改动"
		}
		probe.Error = env.Error
	} else if !probe.SessionVerified {
		probe.Warning = "网络可达，但尚未验证账号会话，请检查登录状态"
		env.Warnings = []string{probe.Warning}
	}
	env.Data = responseData(&probe)
	writeEnvelope(w, http.StatusOK, env)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var req wire.SettingsRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "设置参数无效")
		return
	}
	if req.ClearCatalogAccount && req.CatalogAccount != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "不能同时选择和清除目录账号")
		return
	}
	var saved []string
	apply := func(key string, err error) bool {
		if err == nil {
			saved = append(saved, key)
			return true
		}
		writeEnvelope(w, http.StatusBadRequest, Envelope{ErrorCode: key + "_FAILED", Error: err.Error(), Data: responseData(s.currentSettingsSummary()), Warnings: savedSettingsWarnings(saved)})
		return false
	}
	svc := s.studioService
	if req.ControlGeneralSettingsInput.HasAny() && !apply("GENERAL_SETTINGS", service.ApplyControlGeneralSettings(svc, req.ControlGeneralSettingsInput)) {
		return
	}
	if req.Language != nil && !apply("LANGUAGE", service.ApplyControlLanguage(svc, *req.Language)) {
		return
	}
	if req.TitleModel != nil && !apply("TITLE_MODEL", service.ApplyControlTitleModel(svc, *req.TitleModel)) {
		return
	}
	if req.HUDOptimizeModel != nil {
		_, err := service.ApplyControlHUDModel(svc, *req.HUDOptimizeModel)
		if !apply("HUD_MODEL", err) {
			return
		}
	}
	if in := req.Subagent; in != nil {
		_, err := service.ApplyControlSubagentPolicy(svc, service.ControlSubagentPolicyInput{Mode: in.Mode, ModelID: in.ModelID, RoleRules: in.RoleRules, Role: in.Role, Remove: in.Remove})
		if !apply("SUBAGENT_POLICY", err) {
			return
		}
	}
	if in := req.Guardian; in != nil {
		_, err := service.ApplyControlGuardianPolicy(svc, service.ControlGuardianPolicyInput{Mode: in.Mode, ModelID: in.ModelID})
		if !apply("GUARDIAN_POLICY", err) {
			return
		}
	}
	if in := req.HostPath; in != nil {
		_, err := service.ApplyControlHostPath(svc, in.Host, in.Path, in.Clear)
		if !apply("HOST_PATH", err) {
			return
		}
	}
	if req.CatalogHost != nil && !apply("CATALOG_HOST", service.ApplyControlCatalogSource(svc, *req.CatalogHost, "", false)) {
		return
	}
	if (req.CatalogAccount != nil || req.ClearCatalogAccount) && !apply("CATALOG_ACCOUNT", service.ApplyControlCatalogSource(svc, "", model.StringOrEmpty(req.CatalogAccount), req.ClearCatalogAccount)) {
		return
	}
	// 后一项失败时，前面已落盘的侧栏修改同样需要通知。
	defer func() {
		if slices.Contains(saved, "SIDEBAR_PREFERENCES") || slices.Contains(saved, "DESKTOP_PREFERENCES") {
			service.NotifyDesktopPreferencesChanged(svc)
		}
	}()
	if (req.SidebarOrder != nil || req.PinAccountManager != nil) && !apply("SIDEBAR_PREFERENCES", s.applySidebarPreferences(req.SidebarOrder, req.PinAccountManager)) {
		return
	}
	if req.DesktopPreferences != nil && !apply("DESKTOP_PREFERENCES", s.applyDesktopPreferences(*req.DesktopPreferences)) {
		return
	}
	if len(saved) == 0 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定设置项，查看设置请使用 settings get")
		return
	}
	service.EmitExternalControlAction(s.studioService, "settings_update", "外部 AI 已更新 Studio 设置", strings.Join(saved, ", "))
	s.handleSettingsGet(w, r)
}

func savedSettingsWarnings(saved []string) []string {
	if len(saved) == 0 {
		return nil
	}
	return []string{"以下项目已保存，请勿重复修改：" + strings.Join(saved, ", ")}
}

func (s *Server) handleOfficialModels(w http.ResponseWriter, r *http.Request) {
	var req wire.OfficialModelsRequest
	if err := decodeJSONBody(w, r, &req); err != nil || len(req.ModelIDs) == 0 || req.Enable == nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供模型 ID 和明确的启停状态 enable")
		return
	}
	if err := service.ToggleControlOfficialModels(s.studioService, req.ModelIDs, *req.Enable); err != nil {
		writeError(w, http.StatusBadRequest, "OFFICIAL_MODELS_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(officialModelsResponse{ModelIDs: req.ModelIDs, Enabled: *req.Enable})})
}

func (s *Server) handleCompression(w http.ResponseWriter, r *http.Request) {
	var req wire.CompressionRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定压缩策略目标和阈值")
		return
	}
	hasPatch := req.Enabled != nil || req.MaxTokenLimit != nil || req.TokenThreshold != nil
	if strings.TrimSpace(req.TargetID) == "" || req.Clear == hasPatch {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定压缩策略目标和阈值或工作上限")
		return
	}
	err := service.ApplyControlCompression(s.studioService, service.ControlCompressionInput{
		TargetType: req.TargetType, TargetID: req.TargetID, Enabled: req.Enabled,
		MaxTokenLimit: req.MaxTokenLimit, TokenThreshold: req.TokenThreshold, Clear: req.Clear,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPRESSION_FAILED", err.Error())
		return
	}
	s.handleSettingsGet(w, r)
}
