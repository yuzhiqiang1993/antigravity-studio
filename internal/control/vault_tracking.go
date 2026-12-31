package control

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type vaultTrackingListRequest struct {
	PasswordBookMaster string `json:"password_book_master,omitempty"`
}

type vaultTrackingUpdateRequest struct {
	model.ControlVaultTrackingRequest
	PasswordBookMaster string `json:"password_book_master,omitempty"`
}

type vaultTrackingUpdateResponse struct {
	Entry   service.ControlVaultEntrySummary `json:"entry"`
	Changed bool                             `json:"changed"`
}

func (s *Server) handleVaultTrackingList(w http.ResponseWriter, r *http.Request) {
	var req vaultTrackingListRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxControlBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil && err != io.EOF {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "密码本状态查询参数无效")
		return
	}
	rows, err := service.ControlVaultTrackingList(r.Context(), s.studioService, req.PasswordBookMaster)
	if err != nil {
		writeVaultBookError(w, err)
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(rows)})
}

func (s *Server) handleVaultTrackingUpdate(w http.ResponseWriter, r *http.Request) {
	var req vaultTrackingUpdateRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxControlBodyBytes))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "密码本运维参数无效，请勿传明文密码、2FA 或备注")
		return
	}
	entry, changed, err := service.ControlVaultTrackingUpdate(r.Context(), s.studioService, req.ControlVaultTrackingRequest, req.PasswordBookMaster)
	if err != nil {
		writeVaultBookError(w, err)
		return
	}
	if changed {
		service.EmitExternalControlAction(s.studioService, "vault_tracking", "外部 AI 已更新密码本状态/冷静期/绑定配置", entry.EntryID)
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(vaultTrackingUpdateResponse{Entry: entry, Changed: changed})})
}

func writeVaultBookError(w http.ResponseWriter, err error) {
	switch err {
	case service.ErrCandidateTarget:
		writeError(w, http.StatusBadRequest, "ACCOUNT_NOT_FOUND", "未找到目标账号或独立密码本条目，请先核对 ID 或邮箱")
	case service.ErrBookCooling:
		writeError(w, http.StatusBadRequest, "INVALID_COOLING", "冷静期参数无效，天数为正整数且不能与 clear_cooling 同传")
	case service.ErrBookProfile:
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请核对参数；独立浏览器绑定仅适用于未入账号池的独立条目且不能与其他条目冲突")
	case service.ErrBookMaster, service.ErrBookUnlock:
		writeError(w, http.StatusConflict, "PASSWORD_BOOK_LOCKED", "无法解锁密码本，请核对本机查看密码环境变量或密码本状态")
	case service.ErrBookKeyring:
		writeError(w, http.StatusConflict, "KEYRING_UNAVAILABLE", "请在本机解锁系统钥匙串")
	default:
		writeError(w, http.StatusConflict, "VAULT_STORAGE_FAILED", "密码本不可用或内容已变更，请重新查询")
	}
}

func (c *cliContext) cmdVault(args []string) int {
	const usage = `用法:
  studioctl vault list [--book-password-env STUDIO_SYNC_BOOK_PASSWORD]
  studioctl vault set <account_id|entry_id|email> [--status TEXT | --clear-status]
                      [--cooling-days N [--cooling-start UNIX|RFC3339] | --clear-cooling]
                      [--browser-mode managed_profile|system_profile|custom_browser|system_default --profile-id ID --browser ID --profile-dir DIR | --clear-browser]
                      [--book-password-env STUDIO_SYNC_BOOK_PASSWORD]`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "list":
		fs := newQuietFlagSet("vault list")
		env := fs.String("book-password-env", "", "")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		var req vaultTrackingListRequest
		if *env != "" && (!strings.HasPrefix(*env, "STUDIO_SYNC_") || fillCLISyncEnvSecrets("", *env, nil, &req.PasswordBookMaster) != nil) {
			return c.emitArgError("请指定本机已设置的 STUDIO_SYNC_ 查看密码环境变量名")
		}
		return postAndEmit(c, wire.PathVaultTrackingList, req)
	case "set":
		return c.cmdVaultSet(args[1:], usage)
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdVaultSet(args []string, usage string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("vault set")
	status := fs.String("status", "", "")
	clearStatus := fs.Bool("clear-status", false, "")
	coolingDays := fs.Int("cooling-days", 0, "")
	coolingStart := fs.String("cooling-start", "", "")
	clearCooling := fs.Bool("clear-cooling", false, "")
	bMode := fs.String("browser-mode", "", "")
	profileID := fs.String("profile-id", "", "")
	browserID := fs.String("browser", "", "")
	profileDir := fs.String("profile-dir", "", "")
	clearBrowser := fs.Bool("clear-browser", false, "")
	env := fs.String("book-password-env", "", "")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError(usage)
	}
	req := vaultTrackingUpdateRequest{}
	req.Target = target
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if *clearStatus {
		empty := ""
		req.Status = &empty
	} else if seen["status"] {
		req.Status = status
	}
	if *clearCooling {
		req.ClearCooling = true
	} else {
		if seen["cooling-days"] {
			req.CoolingDays = coolingDays
		}
		if seen["cooling-start"] {
			ts, err := parseCoolingStart(*coolingStart)
			if err != nil {
				return c.emitArgError("cooling-start 仅支持 Unix 秒时间戳、RFC3339 或 YYYY-MM-DD HH:MM:SS")
			}
			req.CoolingStart = &ts
		}
	}
	if *clearBrowser {
		req.ClearProfile = true
	} else if bt := buildLoginBrowserTarget(*bMode, *profileID, *browserID, *profileDir); bt != nil {
		req.Profile = bt
	}
	if *env != "" && (!strings.HasPrefix(*env, "STUDIO_SYNC_") || fillCLISyncEnvSecrets("", *env, nil, &req.PasswordBookMaster) != nil) {
		return c.emitArgError("请指定本机已设置的 STUDIO_SYNC_ 查看密码环境变量名")
	}
	return postAndEmit(c, wire.PathVaultTrackingUpdate, req)
}

func parseCoolingStart(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, fmt.Errorf("empty")
	}
	var sec int64
	if _, err := fmt.Sscan(trimmed, &sec); err == nil && sec > 0 && fmt.Sprintf("%d", sec) == trimmed {
		return sec, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, trimmed, time.Local); err == nil {
			return t.Unix(), nil
		}
	}
	return 0, fmt.Errorf("invalid")
}
