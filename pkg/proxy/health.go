package proxy

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const StudioProductID = "antigravity-studio"

// IsStudioProxyServing 探测指定本地端口上是否已有同产品的 Studio 代理正在运行
func IsStudioProxyServing(port int) bool {
	client := &http.Client{
		Timeout: 1 * time.Second,
		Transport: &http.Transport{
			Proxy:             nil,
			DisableKeepAlives: true,
		},
	}
	url := model.LoopbackHTTPURL(port) + model.GatewayHealthPath
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, model.GatewayHealthBodyBytes))
	if err != nil {
		return false
	}

	product, ok := jsonwire.ParseObject(bodyBytes).String("product")
	return ok && product == StudioProductID
}

// HealthResponse /health 端点返回数据契约
type HealthResponse struct {
	Status       string          `json:"status"`
	Product      string          `json:"product"`
	Version      string          `json:"version"`
	Port         int             `json:"port"`
	Accounts     int             `json:"accounts"`
	ActiveReqs   int64           `json:"active_reqs"`
	Capabilities map[string]bool `json:"capabilities"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	cleanPath := r.URL.Path
	if cleanPath != "/" && cleanPath != model.GatewayHealthPath && cleanPath != model.GatewayHealthAliasPath {
		s.handleFallback(w, r)
		return
	}

	w.Header().Set(model.HeaderContentType, model.ContentTypeJSON)
	w.WriteHeader(http.StatusOK)

	if r.Method == http.MethodHead {
		return
	}

	accountsCount := 0
	if s.accountStore != nil {
		accountsCount = len(s.accountStore.AccountsSnapshotReadOnly())
	}

	resp := HealthResponse{
		Status:     "ok",
		Product:    StudioProductID,
		Version:    model.AppVersion,
		Port:       s.GetActualPort(),
		Accounts:   accountsCount,
		ActiveReqs: s.activeReqs.Load(),
		Capabilities: map[string]bool{
			"models":   true,
			"generate": true,
			"stream":   true,
		},
	}
	_ = json.NewEncoder(w).Encode(resp)
}
