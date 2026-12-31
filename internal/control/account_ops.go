package control

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type accountWakeResponse struct {
	Item     *service.ControlWakeItemSummary     `json:"item,omitempty"`
	Progress *service.ControlWakeProgressSummary `json:"progress,omitempty"`
}

type accountClaudeScreenResponse struct {
	AppliedCount int                                         `json:"applied_count,omitempty"`
	Status       service.ControlClaudeScreeningStatusSummary `json:"status"`
}

func (s *Server) handleAccountAvailability(w http.ResponseWriter, r *http.Request) {
	var req wire.AccountAvailabilityRequest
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
	var req wire.AccountClaimResetRequest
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
	var req wire.AccountRevokeRequest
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
	var req wire.AccountWakeRequest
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
	var req wire.AccountClaudeScreenRequest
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
