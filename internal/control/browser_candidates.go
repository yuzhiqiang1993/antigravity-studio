package control

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const candidateUsage = `用法: studioctl browser proxy-candidates <list|add|update|delete> --account 账号ID或邮箱 [--account ...]
  list                         查询本机备选代理
  add    --proxy 地址 [--proxy 地址 ...]   向每个指定账号追加，保留原值并去重
  update --from 原地址 --proxy 新地址 --confirm
  delete --proxy 地址 [--proxy 地址 ...] --confirm
地址可用端口号（默认 http://127.0.0.1）或无账密的本机 HTTP/SOCKS5 URL。每号最多 64 条。
仅修改备选列表，不切换当前代理。查看密码保护可用 --book-password-env STUDIO_SYNC_BOOK_PASSWORD。`

type browserCandidatesRequest struct {
	model.ControlCandidateRequest
	PasswordBookMaster string `json:"password_book_master,omitempty"`
}

func (c *cliContext) cmdBrowserCandidates(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) || len(args) == 2 && isHelpToken(args[1]) {
		fmt.Fprintln(c.stdout, candidateUsage)
		return 0
	}
	action := args[0]
	switch action {
	case "list", "add", "update", "delete":
	default:
		return c.emitArgError(candidateUsage)
	}
	var req browserCandidatesRequest
	fs := newQuietFlagSet("browser proxy-candidates")
	fs.Var((*multiStringFlag)(&req.Accounts), "account", "")
	fs.Var((*multiStringFlag)(&req.Proxies), "proxy", "")
	fs.StringVar(&req.From, "from", "", "")
	fs.BoolVar(&req.Confirm, "confirm", false, "")
	env := fs.String("book-password-env", "", "")
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || len(req.Accounts) == 0 {
		return c.emitArgError(candidateUsage)
	}
	if *env != "" {
		if !strings.HasPrefix(*env, "STUDIO_SYNC_") || fillCLISyncEnvSecrets("", *env, nil, &req.PasswordBookMaster) != nil {
			return c.emitArgError("请指定本机已设置的 STUDIO_SYNC_ 查看密码环境变量名")
		}
	}
	return postAndEmit(c, wire.PathBrowserCandidates+action, req)
}

func (s *Server) handleBrowserCandidates(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	var req browserCandidatesRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxControlBodyBytes))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.Decode(new(json.RawMessage)) != io.EOF || len(req.Accounts) == 0 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请明确提供 accounts 账号列表，勿传代理凭据")
		return
	}
	if (action == "update" || action == "delete") && !req.Confirm {
		writeError(w, http.StatusBadRequest, "CONFIRMATION_REQUIRED", "请先核对账号和原地址，确认修改或删除备选代理后传 confirm=true")
		return
	}
	results, err := service.ControlProxyCandidates(r.Context(), s.studioService, action, req.ControlCandidateRequest, req.PasswordBookMaster)
	if err != nil {
		switch err {
		case service.ErrCandidateTarget:
			writeError(w, http.StatusBadRequest, "ACCOUNT_NOT_FOUND", "账号不存在或与密码本关联冲突，请核对账号 ID 或邮箱")
		case service.ErrCandidateConflict:
			writeError(w, http.StatusConflict, "CANDIDATE_CONFLICT", "原备选不存在或新地址已存在，请重新查询后再操作")
		case service.ErrBookProfile:
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请核对操作与地址，仅支持本机无账密 HTTP/SOCKS5，不得新增网关端口，每号最多 64 条")
		case service.ErrBookMaster, service.ErrBookUnlock:
			writeError(w, http.StatusConflict, "PASSWORD_BOOK_LOCKED", "无法解锁密码本，请核对本机查看密码环境变量或密码本状态")
		case service.ErrBookKeyring:
			writeError(w, http.StatusConflict, "KEYRING_UNAVAILABLE", "请在本机解锁系统钥匙串")
		default:
			writeError(w, http.StatusConflict, "CANDIDATE_STORAGE_FAILED", "密码本不可用或内容已变更，请重新查询")
		}
		return
	}
	for _, row := range results {
		if row.Changed {
			service.EmitExternalControlAction(s.studioService, "browser_proxy_candidates", "外部 AI 已更新浏览器备选代理，当前代理未切换", action)
			break
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(results)})
}

func (s *Server) closeBrowserProfile(w http.ResponseWriter, r *http.Request) {
	var req browserProfileCloseRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "无效的关闭参数")
		return
	}
	if req.All {
		var (
			closed int
			err    error
		)
		if req.IncludeSystem {
			if !req.Confirm {
				writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
					"关闭全部浏览器会话包含系统与自定义浏览器窗口，可能影响用户正在浏览的标签页，请经用户确认后传入 confirm=true",
					"确认后运行: studioctl browser close --all --include-system --confirm --json")
				return
			}
			closed, err = s.studioService.CloseAllBrowserSessions()
		} else {
			closed, err = s.studioService.CloseAllManagedBrowserProfiles()
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "BROWSER_CLOSE_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "browser_profile_close", fmt.Sprintf("外部 AI 已关闭全部 %d 个浏览器实例", closed), "")
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(browserCloseResponse{ClosedCount: closed})})
		return
	}
	if req.Target != nil && strings.TrimSpace(req.Target.Mode) != "" {
		if req.Target.Mode != model.BrowserTargetManagedProfile && !req.Confirm {
			writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
				"关闭非托管（系统/自定义）浏览器会退出该浏览器的活动窗口，请经用户确认后传入 confirm=true",
				"确认后附加 --confirm 或 confirm=true 重试")
			return
		}
		if err := s.studioService.CloseBrowserTarget(*req.Target); err != nil {
			writeError(w, http.StatusBadRequest, "BROWSER_CLOSE_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "browser_profile_close", "外部 AI 已关闭指定浏览器目标", string(req.Target.Mode))
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(browserCloseResponse{ProfileID: req.Target.ProfileID, ClosedCount: 1})})
		return
	}
	if strings.TrimSpace(req.ProfileID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供 profile_id（或已绑定账号邮箱/ID）、target 目标，或设置 all=true")
		return
	}
	snap := s.studioService.ListBrowserEnvironment()
	target, ok := s.resolveManagedProfileTarget(snap, strings.TrimSpace(req.ProfileID))
	if !ok {
		writeError(w, http.StatusNotFound, "PROFILE_NOT_FOUND", fmt.Sprintf("未找到托管环境 %q", req.ProfileID))
		return
	}
	if err := s.studioService.CloseManagedBrowserProfile(target.ID); err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_CLOSE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_profile_close", fmt.Sprintf("外部 AI 已关闭浏览器环境 %s", target.Name), target.ID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(browserCloseResponse{ProfileID: target.ID, ClosedCount: 1})})
}
