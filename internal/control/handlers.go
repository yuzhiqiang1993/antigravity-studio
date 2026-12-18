package control

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
)

func (s *Server) handlePing(w http.ResponseWriter, _ *http.Request) {
	info := s.studioService.GetAppInfo()
	writeEnvelope(w, http.StatusOK, Envelope{
		OK: true,
		Data: map[string]any{
			"product":          "antigravity-studio",
			"version":          info.Version,
			"proxy_port":       info.ProxyPort,
			"is_proxy_running": info.IsProxyRunning,
		},
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	snap := service.BuildControlStatus(s.studioService)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        snap,
		Warnings:    snap.Warnings,
		NextActions: snap.SuggestedNextAction,
	})
}

func (s *Server) handleDoctor(w http.ResponseWriter, r *http.Request) {
	hostType := strings.TrimSpace(r.URL.Query().Get("host"))
	report := service.BuildControlDoctor(s.studioService, hostType)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        report,
		Warnings:    report.Issues,
		NextActions: report.NextActions,
	})
}

func (s *Server) handleAccountsList(w http.ResponseWriter, _ *http.Request) {
	accounts := service.BuildControlAccounts(s.studioService)
	cfg := s.studioService.GetConfig()
	writeEnvelope(w, http.StatusOK, Envelope{
		OK: true,
		Data: map[string]any{
			"accounts":     accounts,
			"relay_config": cfg.AccountPoolRelayConfig,
		},
	})
}

func (s *Server) handleAccountLoginStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OpenBrowser *bool `json:"open_browser"`
		WaitSeconds int   `json:"wait_seconds"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	openBrowser := true
	if req.OpenBrowser != nil {
		openBrowser = *req.OpenBrowser
	}
	status, err := service.StartControlOAuth(s.studioService, openBrowser, req.WaitSeconds)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "OAUTH_START_FAILED", err.Error())
		return
	}
	var actions []string
	if status.State == "pending" {
		actions = append(actions,
			"请用户在浏览器完成 Google 账号授权（若浏览器未自动弹出，可把 auth_url 发给用户打开）",
			"用户完成授权后运行: studioctl account login-status --json；若回调未自动触发，可将回调 URL 提交给: studioctl account submit-code <url>",
		)
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        status,
		NextActions: actions,
	})
}

func (s *Server) handleAccountLoginStatus(w http.ResponseWriter, _ *http.Request) {
	status := service.GetControlOAuthStatus(s.studioService)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: status})
}

func (s *Server) handleAccountLoginSubmit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Input string `json:"input"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Input) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供浏览器回调 URL 或授权码")
		return
	}
	status, err := service.SubmitControlOAuthCode(s.studioService, req.Input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "OAUTH_SUBMIT_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: status})
}

func (s *Server) handleAccountLoginCancel(w http.ResponseWriter, _ *http.Request) {
	status := service.CancelControlOAuth(s.studioService)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: status})
}

func (s *Server) handleAccountPoolSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled                  *bool     `json:"enabled"`
		Strategy                 *string   `json:"strategy"`
		CandidateMinPercent      *int      `json:"candidate_min_percent"`
		RateLimitCooldownSeconds *int      `json:"rate_limit_cooldown_seconds"`
		ExcludedAccountIDs       *[]string `json:"excluded_account_ids"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	next, err := service.ApplyControlRelayConfig(
		s.studioService,
		req.Enabled,
		req.Strategy,
		req.CandidateMinPercent,
		req.RateLimitCooldownSeconds,
		req.ExcludedAccountIDs,
	)
	if err != nil {
		code := "RELAY_CONFIG_ERROR"
		var nextActions []string
		if errors.Is(err, service.ErrRelayRequiresMultipleAccounts) || errors.Is(err, service.ErrRelayHostOnlyPool) {
			code = "RELAY_INSUFFICIENT_ACCOUNTS"
			nextActions = append(nextActions, "运行 studioctl account login --wait 120 再登录至少 1 个 Google 账号")
		}
		writeError(w, http.StatusBadRequest, code, err.Error(), nextActions...)
		return
	}
	stateText := "关闭"
	if next.Enabled {
		stateText = "开启"
	}
	service.EmitExternalControlAction(
		s.studioService,
		"account_pool",
		fmt.Sprintf("外部 AI 已%s账号池调度（策略: %s）", stateText, model.SelectionStrategyDisplayName(next.Strategy)),
		"",
	)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: next})
}

func (s *Server) handleAccountDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target  string `json:"target"`
		Confirm bool   `json:"confirm"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要删除的账号 ID 或邮箱")
		return
	}
	if !req.Confirm {
		writeError(
			w,
			http.StatusPreconditionRequired,
			"CONFIRMATION_REQUIRED",
			fmt.Sprintf("删除账号 %q 属于破坏性操作，请先向用户确认后再传入 confirm=true", req.Target),
			fmt.Sprintf("征得用户确认后运行: studioctl account delete %s --confirm", req.Target),
		)
		return
	}
	if err := s.studioService.DeleteAccount(req.Target); err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_DELETE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "account_delete", fmt.Sprintf("外部 AI 已移除账号 %s", req.Target), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: map[string]any{"deleted": req.Target},
	})
}
