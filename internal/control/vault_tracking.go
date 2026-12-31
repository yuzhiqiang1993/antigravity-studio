package control

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type vaultTrackingUpdateResponse struct {
	Entry   service.ControlVaultEntrySummary `json:"entry"`
	Changed bool                             `json:"changed"`
}

func (s *Server) handleVaultTrackingList(w http.ResponseWriter, r *http.Request) {
	var req wire.VaultTrackingListRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, wire.MaxBodyBytes))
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
	var req wire.VaultTrackingUpdateRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, wire.MaxBodyBytes))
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
