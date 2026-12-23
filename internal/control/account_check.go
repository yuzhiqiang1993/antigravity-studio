package control

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type accountCheckRequest struct {
	Target   string `json:"target"`
	Model    string `json:"model,omitempty"`
	SyncAuth bool   `json:"sync_auth,omitempty"`
	Confirm  bool   `json:"confirm,omitempty"`
}

// 只投影诊断所需字段，账号备注、代理、上游错误和验证链接均不出控制面。
type accountCheckResponse struct {
	AccountID           string               `json:"account_id"`
	Status              model.AccountStatus  `json:"status"`
	HasUsableCredential bool                 `json:"has_usable_credential"`
	NeedsAICodeReauth   bool                 `json:"needs_aicode_reauth"`
	AuthSynced          bool                 `json:"auth_synced"`
	RelayEnabled        bool                 `json:"relay_enabled"`
	ExcludedFromPool    bool                 `json:"excluded_from_pool,omitempty"`
	CooldownScopes      []string             `json:"cooldown_scopes,omitempty"`
	CandidateMinPercent int                  `json:"candidate_min_percent,omitempty"`
	QuotaStatus         string               `json:"quota_status"`
	FetchedAt           int64                `json:"fetched_at,omitempty"`
	Windows             []accountCheckWindow `json:"windows,omitempty"`
	Model               string               `json:"model,omitempty"`
	QuotaFamily         string               `json:"quota_family,omitempty"`
	ModelSupported      *bool                `json:"model_supported,omitempty"`
}

type accountCheckWindow struct {
	Family            string  `json:"family"`
	Window            string  `json:"window"`
	RemainingFraction float64 `json:"remaining_fraction"`
	Disabled          bool    `json:"disabled,omitempty"`
	Exhausted         bool    `json:"exhausted,omitempty"`
	ResetAt           *int64  `json:"reset_at_epoch_seconds,omitempty"`
}

func (c *cliContext) cmdAccountCheck(args []string) int {
	target, flags := splitLeadingPositional(args)
	req := accountCheckRequest{Target: target}
	fs := newQuietFlagSet("account check")
	fs.StringVar(&req.Model, "model", "", "具体官方模型 ID")
	fs.BoolVar(&req.SyncAuth, "sync-auth", false, "验证并同步同一账号的客户端授权")
	fs.BoolVar(&req.Confirm, "confirm", false, "确认更新此账号的授权")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	if target == "" && fs.NArg() == 1 {
		req.Target = fs.Arg(0)
	}
	if strings.TrimSpace(req.Target) == "" || target != "" && fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl account check <id|email> [--model ID] [--sync-auth --confirm]")
	}
	return postAndEmit(c, pathAccountCheck, req)
}

func (s *Server) handleAccountCheck(w http.ResponseWriter, r *http.Request) {
	var req accountCheckRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要检查的账号 ID 或邮箱，并检查参数格式")
		return
	}
	s.checkAccount(w, req, s.studioService.SyncHostAuthorization)
}

func (s *Server) checkAccount(w http.ResponseWriter, req accountCheckRequest, syncAuth func(string) error) {
	if req.SyncAuth && !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED", "同步会联网验证同一账号的客户端授权，更新 Studio 凭据并异步刷新额度。请先征得用户确认。")
		return
	}
	svc := s.studioService
	find := func(target string) *model.AccountInfo {
		var match *model.AccountInfo
		for _, acc := range svc.GetAccounts() {
			if acc.ID == target || strings.EqualFold(strings.TrimSpace(acc.Profile.Email), target) {
				if match != nil {
					return nil
				}
				match = &acc
			}
		}
		return match
	}
	acc := find(strings.TrimSpace(req.Target))
	if acc == nil {
		writeError(w, http.StatusNotFound, "ACCOUNT_NOT_FOUND", "无法唯一确定本地账号，请核对账号 ID 或邮箱")
		return
	}
	if req.SyncAuth {
		if !acc.NeedsAICodeReauth {
			writeError(w, http.StatusBadRequest, "AUTH_SYNC_NOT_REQUIRED", "未发现需要补齐的个人账号切换授权，无需同步")
			return
		}
		if err := syncAuth(acc.ID); err != nil {
			writeError(w, http.StatusBadRequest, "AUTH_SYNC_FAILED", "未能验证并同步同一账号的客户端授权", "请核对客户端登录的个人账号，或在 Studio 中重新授权")
			return
		}
		service.EmitExternalControlAction(svc, "account_sync_auth", "外部 AI 已同步同一账号的客户端授权", "")
		before := acc
		acc = find(before.ID)
		if acc == nil || acc.ID != before.ID || !strings.EqualFold(acc.Profile.Email, before.Profile.Email) {
			writeError(w, http.StatusConflict, "ACCOUNT_CHANGED", "授权已同步，但无法重新读取该账号，请核对账号列表")
			return
		}
	}
	cfg := svc.GetConfig().AccountPoolRelayConfig
	out := accountCheckResponse{
		AccountID: acc.ID, Status: acc.Status, HasUsableCredential: acc.HasUsableCredential,
		NeedsAICodeReauth: acc.NeedsAICodeReauth, AuthSynced: req.SyncAuth,
		RelayEnabled: cfg.Enabled,
	}
	env := Envelope{OK: true}
	if req.SyncAuth {
		env.NextActions = append(env.NextActions, "授权已同步，额度在后台刷新，本次检查可能仍显示旧快照")
	}
	if acc.NeedsAICodeReauth {
		env.NextActions = append(env.NextActions, "个人账号切号前需要补授权。客户端已登录同一账号时，经用户确认可用 --sync-auth --confirm 同步，也可在 Studio 重新授权")
	}
	if acc.IsSuspended() {
		env.Warnings = append(env.Warnings, "该账号有服务停用记录，请在官方客户端核实账号状态")
	} else if !acc.HasUsableCredential || acc.Status == model.AccountStatusExpired {
		env.Warnings = append(env.Warnings, "Studio 缺少可用凭据或登录已过期，请重新登录该账号")
	}
	if cfg.Enabled {
		out.CandidateMinPercent = model.EffectiveCandidateMinPercent(cfg.CandidateMinPercent)
		out.ExcludedFromPool = slices.Contains(cfg.ExcludedAccountIDs, acc.ID)
		for _, scope := range svc.GetAccountPoolCooldownScopes()[acc.ID] {
			switch scope {
			case "*", "default", "gemini", "claude", "quota/gemini", "quota/claude":
			default:
				if id, ok := strings.CutPrefix(scope, "model/"); !ok || !failureModelID.MatchString(id) {
					scope = "redacted"
				}
			}
			out.CooldownScopes = append(out.CooldownScopes, scope)
		}
		if out.ExcludedFromPool {
			env.Warnings = append(env.Warnings, "该账号已被排除在调度池外")
		}
		if len(out.CooldownScopes) > 0 {
			env.Warnings = append(env.Warnings, "部分范围存在冷却、额度锁或熔断，请核对受影响的模型或额度池")
		}
	} else {
		env.NextActions = append(env.NextActions, "调度已关闭，官方请求使用发起请求的客户端身份直通，请核对该客户端的登录账号")
	}
	out.inspectQuota(svc, model.NormalizeModelID(req.Model), &env)
	env.Data = responseData(out)
	writeEnvelope(w, http.StatusOK, env)
}

func (out *accountCheckResponse) inspectQuota(svc *service.StudioService, modelID string, env *Envelope) {
	snap, found := svc.GetQuotas()[out.AccountID]
	out.FetchedAt = snap.FetchedAt
	if failureModelID.MatchString(modelID) {
		out.Model = modelID
	}
	switch {
	case !found:
		out.QuotaStatus = "missing"
		env.Warnings = append(env.Warnings, "尚无本地额度快照，无法判断模型权限或剩余额度")
	case snap.IsForbidden:
		out.QuotaStatus = "forbidden"
		env.Warnings = append(env.Warnings, "上次额度请求被拒绝，请在官方客户端检查账号限制或验证提示")
	case snap.IsError:
		out.QuotaStatus = "error"
		env.Warnings = append(env.Warnings, "上次额度刷新失败，不能据此判断当前余量或模型权限")
	default:
		out.QuotaStatus = "cached"
	}
	if out.QuotaStatus != "cached" {
		if !out.AuthSynced && !snap.IsForbidden {
			env.NextActions = append(env.NextActions, "如需最新额度，请先向用户确认，再单独联网刷新该账号")
		}
		return
	}
	if out.RelayEnabled {
		switch {
		case modelID == "" || modelID == "gemini" || modelID == "claude":
			env.NextActions = append(env.NextActions, "请用 --model 指定具体官方模型 ID，额度池有余量不能证明该模型已开放")
		case len(snap.Models) == 0:
			env.Warnings = append(env.Warnings, "额度快照中没有模型清单，无法判断具体模型权限")
		default:
			if family, supported := service.ControlModelAccess(svc, out.AccountID, modelID); family != "" {
				out.QuotaFamily, out.ModelSupported = family, &supported
				if !supported {
					env.Warnings = append(env.Warnings, "该账号未通过本地模型访问检查，请核对账号状态、凭据和具体模型权限")
				}
			}
		}
	}
	out.inspectWindows(&snap, env)
	env.NextActions = append(env.NextActions, "本地快照不能确认请求由哪个账号处理。排查实际失败时可运行 studioctl failure --json")
}

func (out *accountCheckResponse) inspectWindows(snap *model.AccountQuotaSnapshot, env *Envelope) {
	for _, family := range []string{"gemini", "claude"} {
		if out.QuotaFamily != "" && out.QuotaFamily != family {
			continue
		}
		for _, b := range service.ControlQuotaWindows(snap, family) {
			out.Windows = append(out.Windows, accountCheckWindow{family, b.Window, b.RemainingFraction, b.Disabled, b.IsExhausted, b.ResetTimeEpochSeconds})
			switch {
			case b.Disabled:
				env.Warnings = append(env.Warnings, fmt.Sprintf("%s %s 窗口已禁用", family, b.Window))
			case b.IsExhausted || b.RemainingFraction <= 0:
				env.Warnings = append(env.Warnings, fmt.Sprintf("%s %s 窗口额度已耗尽", family, b.Window))
			case out.RelayEnabled && b.RemainingFraction <= float64(out.CandidateMinPercent)/100:
				env.Warnings = append(env.Warnings, fmt.Sprintf("%s %s 窗口余量未超过调度门槛 %d%%", family, b.Window, out.CandidateMinPercent))
			}
		}
	}
	if len(out.Windows) == 0 {
		env.Warnings = append(env.Warnings, "未找到对应的 5 小时或周额度窗口")
	}
}
