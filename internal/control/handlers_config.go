package control

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (s *Server) handleAccountProxySet(w http.ResponseWriter, r *http.Request) {
	var req accountProxyRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定账号，以及要设置或清除的专属代理")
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
	var req accountProxyRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要探测的账号和代理")
		return
	}
	result, err := service.TestControlAccountProxy(s.studioService, proxyInput(req))
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_PROXY_TEST_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(result)})
}

func proxyInput(req accountProxyRequest) service.ControlAccountProxyInput {
	return service.ControlAccountProxyInput{
		Target: req.Target, Enabled: req.Enabled, Protocol: req.Protocol, Host: req.Host, Port: req.Port,
		Username: req.Username, Password: req.Password, PasswordEnv: req.PasswordEnv,
	}
}

func (s *Server) handleAccountSwitch(w http.ResponseWriter, r *http.Request) {
	var req accountSwitchRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要切换的账号")
		return
	}
	report, err := service.SwitchControlAccount(s.studioService, service.ControlAccountSwitchInput{
		Target: req.Target, ApplyIDE: req.ApplyIDE, ApplyAppCLI: req.ApplyAppCLI,
		RestartIDE: req.RestartIDE, RestartApp: req.RestartApp, RestartVSCode: req.RestartVSCode,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_SWITCH_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "account_switch", "外部 AI 已切换账号 "+req.Target, "")
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(report)})
}

func (s *Server) handleAccountMeta(w http.ResponseWriter, r *http.Request) {
	var req accountMetaRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要整理的账号")
		return
	}
	summary, err := service.ApplyControlAccountMeta(s.studioService, req.Target, req.Primary, req.Pinned, req.Tags, req.Note, req.Tier)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_META_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(summary)})
}

func (s *Server) handleQuotaRefresh(w http.ResponseWriter, r *http.Request) {
	var req quotaRefreshRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "额度刷新参数无效: "+err.Error())
		return
	}
	if req.Enabled != nil || req.ActiveSeconds != nil || req.BackgroundSeconds != nil || req.IdleRefreshEnabled != nil {
		if err := service.ApplyControlQuotaRefresh(s.studioService, req.Enabled, req.ActiveSeconds, req.BackgroundSeconds, req.IdleRefreshEnabled); err != nil {
			writeError(w, http.StatusBadRequest, "QUOTA_CONFIG_FAILED", err.Error())
			return
		}
	}
	if !req.RefreshNow {
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(map[string]bool{"saved": true})})
		return
	}
	result, err := service.RefreshControlQuota(s.studioService, req.Target)
	if err != nil {
		writeError(w, http.StatusBadRequest, "QUOTA_REFRESH_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(result)})
}

func (s *Server) handleOutboundProxySet(w http.ResponseWriter, r *http.Request) {
	var req outboundProxyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "出站代理参数无效: "+err.Error())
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
	var req outboundProxyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "出站代理探测参数无效: "+err.Error())
		return
	}
	result, err := service.TestControlOutboundProxy(s.studioService, outboundInput(req))
	if err != nil {
		writeError(w, http.StatusBadRequest, "OUTBOUND_PROXY_TEST_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(result)})
}

func outboundInput(req outboundProxyRequest) service.ControlOutboundProxyInput {
	return service.ControlOutboundProxyInput{
		Mode: req.Mode, Protocol: req.Protocol, Host: req.Host, Port: req.Port, Fallback: req.Fallback,
		Username: req.Username, Password: req.Password, PasswordEnv: req.PasswordEnv, ClearAuth: req.ClearAuth,
	}
}

func redactOutbound(cfg model.OutboundProxyConfig) model.OutboundProxyConfig {
	if cfg.Auth != nil {
		cfg.Auth.Password = ""
	}
	return cfg
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var req settingsRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "设置参数无效: "+err.Error())
		return
	}
	if req.Language != nil {
		if err := service.ApplyControlLanguage(s.studioService, *req.Language); err != nil {
			writeError(w, http.StatusBadRequest, "LANGUAGE_FAILED", err.Error())
			return
		}
	}
	if req.TitleModel != nil {
		if err := service.ApplyControlTitleModel(s.studioService, *req.TitleModel); err != nil {
			writeError(w, http.StatusBadRequest, "TITLE_MODEL_FAILED", err.Error())
			return
		}
	}
	if req.HUDOptimizeModel != nil {
		if _, err := service.ApplyControlHUDModel(s.studioService, *req.HUDOptimizeModel); err != nil {
			writeError(w, http.StatusBadRequest, "HUD_MODEL_FAILED", err.Error())
			return
		}
	}
	if req.Subagent != nil {
		if _, err := service.ApplyControlSubagentPolicy(s.studioService, service.ControlSubagentPolicyInput{
			Mode: req.Subagent.Mode, ModelID: req.Subagent.ModelID, RoleRules: req.Subagent.RoleRules,
		}); err != nil {
			writeError(w, http.StatusBadRequest, "SUBAGENT_POLICY_FAILED", err.Error())
			return
		}
	}
	if req.Guardian != nil {
		if _, err := service.ApplyControlGuardianPolicy(s.studioService, service.ControlGuardianPolicyInput{
			Mode: req.Guardian.Mode, ModelID: req.Guardian.ModelID,
		}); err != nil {
			writeError(w, http.StatusBadRequest, "GUARDIAN_POLICY_FAILED", err.Error())
			return
		}
	}
	if req.HostPath != nil {
		if _, err := service.ApplyControlHostPath(s.studioService, req.HostPath.Host, req.HostPath.Path, req.HostPath.Clear); err != nil {
			writeError(w, http.StatusBadRequest, "HOST_PATH_FAILED", err.Error())
			return
		}
	}
	if req.CatalogHost != nil || req.CatalogAccount != nil || req.ClearCatalogAccount {
		host, account := "", ""
		if req.CatalogHost != nil {
			host = *req.CatalogHost
		}
		if req.CatalogAccount != nil {
			account = *req.CatalogAccount
		}
		if err := service.ApplyControlCatalogSource(s.studioService, host, account, req.ClearCatalogAccount); err != nil {
			writeError(w, http.StatusBadRequest, "CATALOG_SOURCE_FAILED", err.Error())
			return
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(service.BuildControlStatus(s.studioService))})
}

func (s *Server) handleOfficialModels(w http.ResponseWriter, r *http.Request) {
	var req officialModelsRequest
	if err := decodeJSONBody(w, r, &req); err != nil || len(req.ModelIDs) == 0 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供要启用或停用的官方模型 ID")
		return
	}
	if err := service.ToggleControlOfficialModels(s.studioService, req.ModelIDs, req.Enable); err != nil {
		writeError(w, http.StatusBadRequest, "OFFICIAL_MODELS_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(officialModelsResponse{ModelIDs: req.ModelIDs, Enabled: req.Enable})})
}

func (s *Server) handleCompression(w http.ResponseWriter, r *http.Request) {
	var req compressionRequest
	if err := decodeJSONBody(w, r, &req); err != nil || req.TargetID == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定压缩策略目标和阈值")
		return
	}
	err := service.ApplyControlCompression(s.studioService, service.ControlCompressionInput{
		TargetType: req.TargetType, TargetID: req.TargetID, Enabled: req.Enabled, TokenThreshold: req.TokenThreshold, Clear: req.Clear,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPRESSION_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(map[string]bool{"saved": true})})
}

func (s *Server) handleIssueDraft(w http.ResponseWriter, r *http.Request) {
	var req issueDraftRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Body) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供 issue 标题和正文")
		return
	}
	info := s.studioService.GetAppInfo()
	repo := strings.TrimSpace(req.Repo)
	issuesURL := info.IssuesURL
	if repo == "themes" {
		issuesURL = "https://github.com/yuzhiqiang1993/antigravity-themes/issues"
	} else if issuesURL == "" {
		issuesURL = model.UpdateIssuesURL
	}
	link := issuesURL + "/new?title=" + url.QueryEscape(req.Title) + "&body=" + url.QueryEscape(req.Body)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(issueDraftResponse{URL: link, IssuesURL: issuesURL}),
		NextActions: []string{"把这个链接发给用户，由用户自己在浏览器确认后提交。不要代为登录或自动提交 issue。"},
	})
}
