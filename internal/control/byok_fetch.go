package control

import (
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type fetchProviderRequest struct {
	ProviderID string `json:"provider_id"`
}

func (s *Server) handleBYOKFetch(w http.ResponseWriter, r *http.Request) {
	var req fetchProviderRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效")
		return
	}
	models, err := service.FetchControlBYOKModels(s.studioService, req.ProviderID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BYOK_FETCH_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(models)})
}
