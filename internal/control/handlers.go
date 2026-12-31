package control

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (s *Server) handlePing(w http.ResponseWriter, _ *http.Request) {
	info := s.studioService.GetAppInfo()
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(wire.PingResponse{Protocol: wire.Version, Product: "antigravity-studio", Version: info.Version, ProxyPort: info.ProxyPort, Running: info.IsProxyRunning}),
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	snap := service.BuildControlStatus(s.studioService)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(snap),
		Warnings:    snap.Warnings,
		NextActions: snap.SuggestedNextAction,
	})
}

func (s *Server) handleDoctor(w http.ResponseWriter, r *http.Request) {
	hostType := strings.TrimSpace(r.URL.Query().Get("host"))
	report := service.BuildControlDoctor(s.studioService, hostType)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(report),
		Warnings:    report.Issues,
		NextActions: report.NextActions,
	})
}

func (s *Server) handleAccountsList(w http.ResponseWriter, _ *http.Request) {
	accounts := service.BuildControlAccounts(s.studioService)
	cfg := s.studioService.GetConfig()
	writeEnvelope(w, http.StatusOK, Envelope{
		OK: true,
		Data: responseData(accountsResponse{
			Accounts:   accounts,
			Relay:      cfg.AccountPoolRelayConfig,
			CustomTags: s.studioService.GetCustomTags(),
			PoolQuota:  service.ControlPoolQuota(s.studioService),
		}),
	})
}

func (s *Server) handleAccountLoginStart(w http.ResponseWriter, r *http.Request) {
	var req wire.LoginRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	openBrowser := true
	if req.OpenBrowser != nil {
		openBrowser = *req.OpenBrowser
	}
	status, err := service.StartControlOAuthWithOptions(s.studioService, service.ControlOAuthStartInput{
		Target:          req.Target,
		OpenBrowser:     openBrowser,
		WaitSeconds:     req.WaitSeconds,
		BrowserTarget:   req.BrowserTarget,
		AutoBindBrowser: req.AutoBindBrowser,
	})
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
		Data:        responseData(status),
		NextActions: actions,
	})
}

func (s *Server) handleAccountLoginStatus(w http.ResponseWriter, _ *http.Request) {
	status := service.GetControlOAuthStatus(s.studioService)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(status)})
}

func (s *Server) handleAccountLoginSubmit(w http.ResponseWriter, r *http.Request) {
	var req wire.CodeRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Input) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供浏览器回调 URL 或授权码")
		return
	}
	status, err := service.SubmitControlOAuthCode(s.studioService, req.Input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "OAUTH_SUBMIT_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(status)})
}

func (s *Server) handleAccountLoginCancel(w http.ResponseWriter, _ *http.Request) {
	status := service.CancelControlOAuth(s.studioService)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(status)})
}

func (s *Server) handleAccountPoolSet(w http.ResponseWriter, r *http.Request) {
	var req wire.PoolRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	// 旧版 CLI 的 --exclude 也只发整份名单，缺少明确替换标记时不能覆盖已有排除项。
	if (req.ExcludedAccountIDs != nil) != req.ReplaceExcluded {
		writeError(w, http.StatusBadRequest, "EXCLUSION_REPLACE_REQUIRED", "未更改账号池。请更新 studioctl 后用 --exclude 追加。替换整份名单用 --replace-excluded，MCP 需同时传 excluded_account_ids 和 replace_excluded=true")
		return
	}
	if (req.Exclude != nil && len(req.Exclude) == 0) || (req.Include != nil && len(req.Include) == 0) ||
		(req.Enabled == nil && req.CandidateMinPercent == nil && req.FiveHourMinPercent == nil && req.WeeklyMinPercent == nil && req.RateLimitCooldownSeconds == nil && req.ExcludedAccountIDs == nil &&
			len(req.Exclude)+len(req.Include) == 0 && (req.Strategy == nil || strings.TrimSpace(*req.Strategy) == "")) {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请明确指定要调整的调度设置或账号名单")
		return
	}
	next, err := service.ApplyControlRelayConfig(s.studioService, req)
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
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(next)})
}

func (s *Server) handleAccountDelete(w http.ResponseWriter, r *http.Request) {
	var req wire.DeleteAccountRequest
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
		Data: responseData(map[string]string{"deleted": req.Target}),
	})
}
