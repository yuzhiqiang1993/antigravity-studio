package control

import (
	"flag"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type accountAvailabilityRequest struct {
	Target string `json:"target"`
}

type accountClaimResetRequest struct {
	Target  string `json:"target"`
	ResetID string `json:"reset_id"`
	Confirm bool   `json:"confirm"`
}

type accountRevokeRequest struct {
	Target  string `json:"target"`
	Confirm bool   `json:"confirm"`
}

type accountWakeRequest struct {
	Action      string   `json:"action"` // status | quick | start | stop
	Target      string   `json:"target,omitempty"`
	Accounts    []string `json:"accounts,omitempty"`
	Targets     []string `json:"targets,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Concurrency int      `json:"concurrency,omitempty"`
	GeminiModel string   `json:"gemini_model,omitempty"`
	ClaudeModel string   `json:"claude_model,omitempty"`
	Confirm     bool     `json:"confirm,omitempty"`
}

type accountWakeResponse struct {
	Item     *service.ControlWakeItemSummary     `json:"item,omitempty"`
	Progress *service.ControlWakeProgressSummary `json:"progress,omitempty"`
}

type accountClaudeScreenRequest struct {
	Action      string   `json:"action"` // status | start | stop | apply
	Accounts    []string `json:"accounts,omitempty"`
	ModelIDs    []string `json:"model_ids,omitempty"`
	Rounds      int      `json:"rounds,omitempty"`
	Concurrency int      `json:"concurrency,omitempty"`
	Confirm     bool     `json:"confirm,omitempty"`
}

type accountClaudeScreenResponse struct {
	AppliedCount int                                         `json:"applied_count,omitempty"`
	Status       service.ControlClaudeScreeningStatusSummary `json:"status"`
}

func (s *Server) handleAccountAvailability(w http.ResponseWriter, r *http.Request) {
	var req accountAvailabilityRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要检测可用性的账号 ID 或邮箱 target")
		return
	}
	res, err := service.CheckControlAccountAvailability(s.studioService, req.Target)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_AVAILABILITY_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(res)})
}

func (s *Server) handleAccountClaimReset(w http.ResponseWriter, r *http.Request) {
	var req accountClaimResetRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" || strings.TrimSpace(req.ResetID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供账号 target 与预存重置券 reset_id")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			fmt.Sprintf("核销账号 %q 的预存配额重置券 %q 会消耗一次重置机会，请先经用户确认后传入 confirm=true", req.Target, req.ResetID),
			fmt.Sprintf("确认后运行: studioctl account claim-reset %s --reset-id %s --confirm --json", req.Target, req.ResetID))
		return
	}
	summary, err := service.ClaimControlBankedQuotaReset(s.studioService, req.Target, req.ResetID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "CLAIM_RESET_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "account_claim_reset", fmt.Sprintf("外部 AI 已为 %s 核销预存配额重置券", summary.Email), req.ResetID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(summary)})
}

func (s *Server) handleAccountRevoke(w http.ResponseWriter, r *http.Request) {
	var req accountRevokeRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要撤销授权的账号 ID 或邮箱 target")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			fmt.Sprintf("远程撤销账号 %q 的 Google 授权会令其立即退出可用状态，请先经用户确认后传入 confirm=true", req.Target),
			fmt.Sprintf("确认后运行: studioctl account revoke %s --confirm --json", req.Target))
		return
	}
	res, err := service.RevokeControlAccountToken(s.studioService, req.Target)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_REVOKE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "account_revoke", fmt.Sprintf("外部 AI 已撤销账号 %s 的 Google 授权", req.Target), string(res.Status))
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(res)})
}

func (s *Server) handleAccountWake(w http.ResponseWriter, r *http.Request) {
	var req accountWakeRequest
	if r.Method == http.MethodGet {
		progress := service.GetControlWakeProgress(s.studioService)
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(accountWakeResponse{Progress: &progress})})
		return
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "唤醒参数无效")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		action = "status"
	}
	switch action {
	case "status":
		progress := service.GetControlWakeProgress(s.studioService)
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(accountWakeResponse{Progress: &progress})})
	case "quick":
		if strings.TrimSpace(req.Target) == "" {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "单号唤醒请指定 target 账号 ID 或邮箱")
			return
		}
		if !req.Confirm {
			writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
				"账号唤醒会向官方模型发起轻量探测请求并计入该账号配额窗口，请先经用户确认后传入 confirm=true",
				fmt.Sprintf("确认后运行: studioctl account wake quick %s --confirm --json", req.Target))
			return
		}
		item, err := service.QuickControlWakeAccount(s.studioService, req.Target, req.Targets, req.Prompt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "ACCOUNT_WAKE_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "account_wake", "外部 AI 已执行单账号唤醒", item.AccountID)
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(accountWakeResponse{Item: &item})})
	case "start":
		if !req.Confirm {
			writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
				"批量唤醒会并发向选中账号发起上游探测请求，请先核对范围并经用户确认后传入 confirm=true",
				"确认后运行: studioctl account wake start --confirm --json")
			return
		}
		progress, err := service.StartControlBatchWake(s.studioService, service.ControlWakeStartInput{
			Accounts: req.Accounts, Targets: req.Targets, Prompt: req.Prompt,
			Concurrency: req.Concurrency, GeminiModel: req.GeminiModel, ClaudeModel: req.ClaudeModel,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "ACCOUNT_WAKE_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "account_wake_start", "外部 AI 已启动批量账号唤醒", "")
		writeEnvelope(w, http.StatusOK, Envelope{
			OK:          true,
			Data:        responseData(accountWakeResponse{Progress: &progress}),
			NextActions: []string{"批量唤醒已在后台执行，请运行 studioctl account wake status --json 查看进度"},
		})
	case "stop":
		progress, err := service.StopControlWake(s.studioService, req.Target)
		if err != nil {
			writeError(w, http.StatusBadRequest, "ACCOUNT_WAKE_STOP_FAILED", err.Error())
			return
		}
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(accountWakeResponse{Progress: &progress})})
	default:
		writeError(w, http.StatusBadRequest, "INVALID_ACTION", "action 仅支持 status、quick、start 或 stop")
	}
}

func (s *Server) handleAccountClaudeScreen(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		status := service.GetControlClaudeScreeningStatus(s.studioService)
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(accountClaudeScreenResponse{Status: status})})
		return
	}
	var req accountClaudeScreenRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Claude 筛查参数无效")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		action = "status"
	}
	switch action {
	case "status":
		status := service.GetControlClaudeScreeningStatus(s.studioService)
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(accountClaudeScreenResponse{Status: status})})
	case "start":
		if !req.Confirm {
			writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
				"Claude 筛查会向选定账号发起真实模型探测请求，请先核对范围并经用户确认后传入 confirm=true",
				"确认后运行: studioctl account claude-screen start --confirm --json")
			return
		}
		status, err := service.StartControlClaudeScreening(s.studioService, service.ControlClaudeScreeningStartInput{
			Accounts: req.Accounts, ModelIDs: req.ModelIDs, Rounds: req.Rounds, Concurrency: req.Concurrency,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "CLAUDE_SCREEN_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "claude_screen_start", "外部 AI 已启动 Claude 可用性筛查", "")
		writeEnvelope(w, http.StatusOK, Envelope{
			OK:          true,
			Data:        responseData(accountClaudeScreenResponse{Status: status}),
			NextActions: []string{"筛查在后台执行，运行 studioctl account claude-screen status --json 查看结果"},
		})
	case "stop":
		status := service.StopControlClaudeScreening(s.studioService)
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(accountClaudeScreenResponse{Status: status})})
	case "apply":
		if !req.Confirm {
			writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
				"应用筛查结果会批量更新各账号的 Claude 可用状态，请先核对筛查结果并经用户确认后传入 confirm=true",
				"确认后运行: studioctl account claude-screen apply --confirm --json")
			return
		}
		applied, status, err := service.ApplyControlClaudeScreening(s.studioService)
		if err != nil {
			writeError(w, http.StatusBadRequest, "CLAUDE_SCREEN_APPLY_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "claude_screen_apply", fmt.Sprintf("外部 AI 已应用 %d 个账号的 Claude 筛查结果", applied), "")
		writeEnvelope(w, http.StatusOK, Envelope{
			OK:   true,
			Data: responseData(accountClaudeScreenResponse{AppliedCount: applied, Status: status}),
		})
	default:
		writeError(w, http.StatusBadRequest, "INVALID_ACTION", "action 仅支持 status、start、stop 或 apply")
	}
}

func (c *cliContext) cmdAccountAvailability(args []string) int {
	if len(args) != 1 || isHelpToken(args[0]) {
		return c.emitArgError("用法: studioctl account availability <id|email>")
	}
	return postAndEmit(c, wire.PathAccountsAvailability, accountAvailabilityRequest{Target: strings.TrimSpace(args[0])})
}

func (c *cliContext) cmdAccountClaimReset(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("account claim-reset")
	resetID := fs.String("reset-id", "", "预存重置券 reset_id")
	confirm := fs.Bool("confirm", false, "确认核销")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" || strings.TrimSpace(*resetID) == "" {
		return c.emitArgError("用法: studioctl account claim-reset <id|email> --reset-id ID --confirm")
	}
	return postAndEmit(c, wire.PathAccountsClaimReset, accountClaimResetRequest{
		Target: target, ResetID: strings.TrimSpace(*resetID), Confirm: *confirm,
	})
}

func (c *cliContext) cmdAccountRevoke(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("account revoke")
	confirm := fs.Bool("confirm", false, "确认撤销 Google 授权")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError("用法: studioctl account revoke <id|email> --confirm")
	}
	return postAndEmit(c, wire.PathAccountsRevoke, accountRevokeRequest{Target: target, Confirm: *confirm})
}

func (c *cliContext) cmdAccountWake(args []string) int {
	const usage = `用法:
  studioctl account wake status
  studioctl account wake quick <id|email> [--targets gemini,claude] [--prompt TEXT] --confirm
  studioctl account wake start [--account ID ...] [--targets gemini,claude] [--concurrency N] [--prompt TEXT] [--gemini-model ID] [--claude-model ID] --confirm
  studioctl account wake stop [id|email]`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "status":
		return c.callAndEmit(http.MethodGet, wire.PathAccountsWake, nil)
	case "quick":
		target, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("account wake quick")
		targets := fs.String("targets", "gemini", "")
		prompt := fs.String("prompt", "", "")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsWake, accountWakeRequest{
			Action: "quick", Target: target, Targets: splitComma(*targets), Prompt: *prompt, Confirm: *confirm,
		})
	case "start":
		fs := newQuietFlagSet("account wake start")
		var accounts multiStringFlag
		fs.Var(&accounts, "account", "")
		targets := fs.String("targets", "gemini", "")
		prompt := fs.String("prompt", "", "")
		concurrency := fs.Int("concurrency", 0, "")
		geminiModel := fs.String("gemini-model", "", "")
		claudeModel := fs.String("claude-model", "", "")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsWake, accountWakeRequest{
			Action: "start", Accounts: accounts, Targets: splitComma(*targets), Prompt: *prompt,
			Concurrency: *concurrency, GeminiModel: *geminiModel, ClaudeModel: *claudeModel, Confirm: *confirm,
		})
	case "stop":
		target := ""
		if len(args) > 1 {
			target = strings.TrimSpace(args[1])
		}
		return postAndEmit(c, wire.PathAccountsWake, accountWakeRequest{Action: "stop", Target: target})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdAccountClaudeScreen(args []string) int {
	const usage = `用法:
  studioctl account claude-screen status
  studioctl account claude-screen start [--account ID ...] [--models id1,id2] [--rounds N] [--concurrency N] --confirm
  studioctl account claude-screen stop
  studioctl account claude-screen apply --confirm`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "status":
		return c.callAndEmit(http.MethodGet, wire.PathAccountsClaudeScreen, nil)
	case "start":
		fs := newQuietFlagSet("account claude-screen start")
		var accounts multiStringFlag
		fs.Var(&accounts, "account", "")
		models := fs.String("models", "", "")
		rounds := fs.Int("rounds", 1, "")
		concurrency := fs.Int("concurrency", 2, "")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsClaudeScreen, accountClaudeScreenRequest{
			Action: "start", Accounts: accounts, ModelIDs: splitComma(*models),
			Rounds: *rounds, Concurrency: *concurrency, Confirm: *confirm,
		})
	case "stop":
		return postAndEmit(c, wire.PathAccountsClaudeScreen, accountClaudeScreenRequest{Action: "stop"})
	case "apply":
		fs := newQuietFlagSet("account claude-screen apply")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsClaudeScreen, accountClaudeScreenRequest{Action: "apply", Confirm: *confirm})
	default:
		return c.emitArgError(usage)
	}
}

func bindLoginBrowserTargetFlags(fs *flag.FlagSet) (*string, *string, *string, *string, *bool) {
	mode := fs.String("browser-mode", "", "拉起登录的浏览器模式: system_default|managed_profile|system_profile|custom_browser")
	profileID := fs.String("profile-id", "", "托管浏览器 Profile ID")
	browserID := fs.String("browser", "", "系统或自定义浏览器 ID")
	profileDir := fs.String("profile-dir", "", "系统浏览器 Profile 目录名")
	autoBind := fs.Bool("auto-bind", false, "新账号登录成功后自动绑定该浏览器环境")
	return mode, profileID, browserID, profileDir, autoBind
}

func buildLoginBrowserTarget(mode, profileID, browserID, profileDir string) *model.BrowserLaunchTarget {
	m := strings.TrimSpace(mode)
	pid := strings.TrimSpace(profileID)
	bid := strings.TrimSpace(browserID)
	pdir := strings.TrimSpace(profileDir)
	if m == "" && pid == "" && bid == "" && pdir == "" {
		return nil
	}
	if m == "" && pid != "" {
		m = model.BrowserTargetManagedProfile
	}
	return &model.BrowserLaunchTarget{Mode: m, ProfileID: pid, BrowserID: bid, ProfileDirectory: pdir}
}
