package proxy

import (
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type catalogFetch struct {
	s                                   *Server
	r                                   *http.Request
	fullURL                             string
	body                                []byte
	useHostIdentity                     bool
	incomingToken, catalogIncomingToken string
	hostAccount                         *model.AccountInfo
}

func (f *catalogFetch) selectAccounts() (*model.AccountInfo, *model.AccountInfo) {
	f.hostAccount = f.s.controlPlaneAccount(f.r, f.incomingToken)
	f.catalogIncomingToken = f.incomingToken
	var activeAppAccount *model.AccountInfo
	if !f.useHostIdentity {
		activeAppAccount = f.s.findActiveAppAccount()
	}
	return f.hostAccount, activeAppAccount
}

func (f *catalogFetch) fetch(w http.ResponseWriter, catalogAccount *model.AccountInfo) ([]byte, int, *model.AccountInfo, bool) {
	r, s := f.r, f.s
	tokenRefreshed := false
	catalogIncomingToken := f.catalogIncomingToken
	var respBody []byte
	var respStatus int
	for attempt := 0; attempt < 2; attempt++ {
		upstreamReq, buildErr := newOfficialUpstreamRequest(r, f.fullURL, f.body)
		if buildErr != nil {
			break
		}
		upstreamReq.Header.Set("Host", upstreamReq.Host)
		upstreamReq.Header.Set("Accept-Encoding", "identity")

		token := s.resolveUpstreamBearerToken(r.Context(), catalogAccount, catalogAccount, catalogIncomingToken, false, false, tokenRefreshed)
		if token == "" && f.incomingToken != "" {
			token = f.incomingToken
		}
		if f.useHostIdentity && token == "" {
			http.Error(w, "宿主未提供可用凭据", http.StatusBadGateway)
			return nil, 0, nil, false
		}
		if token != "" {
			upstreamReq.Header.Set("Authorization", "Bearer "+token)
			if token != f.incomingToken {
				tokenRefreshed = true
			}
		}

		client := s.apiHTTPClient(catalogAccount)
		resp, doErr := client.Do(upstreamReq)
		if doErr != nil {
			if f.useHostIdentity && attempt == 0 && r.Context().Err() == nil {
				continue
			}
			break
		}
		data, readErr := readLimitedBody(resp.Body, maxOfficialCatalogBytes)
		_ = resp.Body.Close()
		if readErr != nil {
			http.Error(w, "读取上游模型目录失败: "+readErr.Error(), http.StatusBadGateway)
			return nil, 0, nil, false
		}
		respStatus = resp.StatusCode
		respBody = data

		if respStatus == http.StatusUnauthorized && attempt == 0 {
			if refreshedAcc, ok := s.recoverFromUnauthorized(r.Context(), catalogAccount, false); ok {
				catalogAccount = refreshedAcc
				tokenRefreshed = true
				continue
			}
		}
		if f.useHostIdentity && attempt == 0 && r.Context().Err() == nil && ShouldRetryUpstream(respStatus) {
			continue
		}
		break
	}
	return respBody, respStatus, catalogAccount, true
}
