package proxy

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var aicodeRoutingFlags = map[string]struct{}{
	"use-aicode-mendel":                  {},
	"shadow-call-aicode-mendel":          {},
	"use-aicode-jetski-endpoint":         {},
	"use-aicode-preprod-endpoint":        {},
	"enable-inference-traffic-migration": {},
	"shadow-call-aicode-models":          {},
	"use-aicode-fetch-licenses":          {},
	"shadow-call-aicode-fetch-licenses":  {},
	"shadow-call-aicode-user-settings":   {},
}

type hostExperimentsTracker struct {
	mu                    sync.RWMutex
	interceptCount        int64
	lastInterceptedAtMs   int64
	lastAppliedCount      int
	lastUpstreamFlagCount int
	lastClientSource      string
	lastError             string
}

func (t *hostExperimentsTracker) recordSuccess(clientSource string, upstreamCount, appliedCount int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.interceptCount++
	t.lastInterceptedAtMs = time.Now().UnixMilli()
	t.lastUpstreamFlagCount = upstreamCount
	t.lastAppliedCount = appliedCount
	t.lastClientSource = clientSource
	t.lastError = ""
}

func (t *hostExperimentsTracker) recordError(clientSource, errMsg string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.interceptCount++
	t.lastInterceptedAtMs = time.Now().UnixMilli()
	t.lastClientSource = clientSource
	t.lastError = errMsg
}

func (t *hostExperimentsTracker) snapshot() model.HostExperimentsStatus {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return model.HostExperimentsStatus{
		InterceptCount:        t.interceptCount,
		LastInterceptedAtMs:   t.lastInterceptedAtMs,
		LastAppliedCount:      t.lastAppliedCount,
		LastUpstreamFlagCount: t.lastUpstreamFlagCount,
		LastClientSource:      t.lastClientSource,
		LastError:             t.lastError,
	}
}

// HostExperimentsStatus 返回当前网关对宿主实验配置接口的拦截统计与启用状态。
func (s *Server) HostExperimentsStatus() model.HostExperimentsStatus {
	if s == nil {
		return model.HostExperimentsStatus{}
	}
	status := s.experimentsState.snapshot()
	status.RelayProxyRunning = s.IsRunning()
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			status = status.WithExperimentConfig(snap.HostExperiments)
		}
	}
	return status
}

func (s *Server) handleOfficialExperiments(w http.ResponseWriter, r *http.Request, bodyBytes []byte, cleanPath string) {
	clientSource := s.detectClientSource(r)
	s.observeIncomingCloudCodeUserAgent(r, clientSource)

	incomingToken := extractBearerToken(r.Header.Get(model.HeaderAuthorization))
	s.observeRequestHostAccount(r, incomingToken)
	account := s.controlPlaneAccount(r, incomingToken)

	respBody, respHeader, respStatus, fetchErr := s.fetchOfficialExperiments(r, account, incomingToken, officialUpstreamURL(r, cleanPath), bodyBytes)
	if fetchErr != nil {
		if r.Context().Err() != nil {
			return
		}
		s.experimentsState.recordError(clientSource, fetchErr.Error())
		http.Error(w, "获取宿主实验配置失败: "+fetchErr.Error(), http.StatusBadGateway)
		return
	}
	if respStatus < 200 || respStatus >= 300 {
		s.experimentsState.recordError(clientSource, fmt.Sprintf("HTTP %d", respStatus))
		writeExperimentsPassthroughResponse(w, respStatus, respHeader, respBody)
		return
	}

	var overrides map[string]bool
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil && snap.HostExperiments.Enabled && len(snap.HostExperiments.Overrides) > 0 {
			overrides = snap.HostExperiments.Overrides
		}
	}

	patched, upstreamCount, appliedCount, changed, patchErr := patchExperimentsResponseBody(respBody, overrides)
	if patchErr != nil {
		s.experimentsState.recordError(clientSource, "上游实验响应解析失败")
		writeExperimentsPassthroughResponse(w, respStatus, respHeader, respBody)
		return
	}
	s.experimentsState.recordSuccess(clientSource, upstreamCount, appliedCount)
	if changed {
		log.Printf("[ProxyExperiments] client=%q upstream=%d applied=%d", clientSource, upstreamCount, appliedCount)
		writeExperimentsPatchedResponse(w, respStatus, respHeader, patched)
		return
	}
	writeExperimentsPassthroughResponse(w, respStatus, respHeader, respBody)
}

func (s *Server) fetchOfficialExperiments(
	r *http.Request,
	account *model.AccountInfo,
	incomingToken string,
	fullURL string,
	body []byte,
) ([]byte, http.Header, int, error) {
	tokenRefreshed := false
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		upstreamReq, buildErr := newOfficialUpstreamRequest(r, fullURL, body)
		if buildErr != nil {
			return nil, nil, 0, buildErr
		}
		upstreamReq.Header.Set("Host", upstreamReq.Host)
		// 删除入站 Accept-Encoding，由 Go http.Transport 透明协商并解压 gzip，避免响应体无法作为 JSON 解析。
		upstreamReq.Header.Del(model.HeaderAcceptEncoding)

		token := ""
		if incomingToken != "" || account != nil {
			token = s.resolveUpstreamBearerToken(r.Context(), account, account, incomingToken, false, false, tokenRefreshed)
			if token == "" {
				token = incomingToken
			}
		}
		if token != "" {
			upstreamReq.Header.Set(model.HeaderAuthorization, model.BearerPrefix+token)
			if token != incomingToken {
				tokenRefreshed = true
			}
		}

		resp, doErr := s.apiHTTPClient(account).Do(upstreamReq)
		if doErr != nil {
			lastErr = doErr
			if attempt == 0 && r.Context().Err() == nil {
				continue
			}
			return nil, nil, 0, lastErr
		}
		data, readErr := readLimitedBody(resp.Body, maxOfficialCatalogBytes)
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, nil, 0, readErr
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			if refreshedAcc, ok := s.recoverFromUnauthorized(r.Context(), account, false); ok {
				account = refreshedAcc
				tokenRefreshed = true
				continue
			}
		}
		if attempt == 0 && r.Context().Err() == nil && ShouldRetryUpstream(resp.StatusCode) {
			continue
		}
		return data, resp.Header, resp.StatusCode, nil
	}
	if lastErr != nil {
		return nil, nil, 0, lastErr
	}
	return nil, nil, 0, fmt.Errorf("未获取到实验配置响应")
}

func writeExperimentsPassthroughResponse(w http.ResponseWriter, status int, srcHeader http.Header, body []byte) {
	copyUpstreamResponseHeaders(w.Header(), srcHeader)
	w.Header().Del(model.HeaderContentEncoding)
	if w.Header().Get(model.HeaderContentType) == "" {
		w.Header().Set(model.HeaderContentType, model.ContentTypeJSONUTF8)
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeExperimentsPatchedResponse(w http.ResponseWriter, status int, srcHeader http.Header, body []byte) {
	copyUpstreamResponseHeaders(w.Header(), srcHeader)
	w.Header().Del(model.HeaderContentEncoding)
	w.Header().Set(model.HeaderContentType, model.ContentTypeJSONUTF8)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func patchExperimentsResponseBody(respBody []byte, overrides map[string]bool) ([]byte, int, int, bool, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(respBody, &top); err != nil || top == nil {
		return nil, 0, 0, false, fmt.Errorf("invalid experiments response json")
	}

	target := top
	wrapped := false
	if rawResp, ok := top["response"]; ok && len(rawResp) > 0 {
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(rawResp, &inner); err == nil && inner != nil {
			target = inner
			wrapped = true
		}
	}

	upstreamCount := countExperimentFlags(target["flags"])
	effective := make(map[string]bool, len(overrides)+1)
	for k, v := range overrides {
		effective[k] = v
	}
	if len(overrides) > 0 {
		if _, hasMendel := effective["use-aicode-mendel"]; !hasMendel {
			// 阻止上游通过 use-aicode-mendel 将后续实验配置拉取切换至外部 fetchConfig 端点，导致网关覆写旁路失效。
			effective["use-aicode-mendel"] = false
		}
	}

	patchedFlags, appliedCount, changed, err := patchExperimentsFlagsArray(target["flags"], overrides, effective, len(overrides) > 0)
	if err != nil {
		return nil, upstreamCount, 0, false, err
	}
	if !changed && len(overrides) == 0 {
		return respBody, upstreamCount, 0, false, nil
	}
	target["flags"] = patchedFlags

	if wrapped {
		innerBytes, err := marshalJSONNoEscapeHTML(target)
		if err != nil {
			return nil, upstreamCount, 0, false, err
		}
		top["response"] = innerBytes
	}

	out, err := marshalJSONNoEscapeHTML(top)
	if err != nil {
		return nil, upstreamCount, 0, false, err
	}
	return out, upstreamCount, appliedCount, true, nil
}

func countExperimentFlags(rawFlags json.RawMessage) int {
	if len(rawFlags) == 0 {
		return 0
	}
	var items []json.RawMessage
	if err := json.Unmarshal(rawFlags, &items); err != nil {
		return 0
	}
	return len(items)
}

type experimentBoolFlag struct {
	Value bool   `json:"boolValue"`
	Name  string `json:"name"`
}

func patchExperimentsFlagsArray(
	rawFlags json.RawMessage,
	overrides map[string]bool,
	effective map[string]bool,
	appendMissing bool,
) (json.RawMessage, int, bool, error) {
	var items []json.RawMessage
	if len(rawFlags) > 0 && string(rawFlags) != "null" {
		if err := json.Unmarshal(rawFlags, &items); err != nil {
			return nil, 0, false, err
		}
	}

	changed := false
	seen := make(map[string]bool, len(effective))
	applied := make(map[string]struct{}, len(effective))
	for i, rawItem := range items {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(rawItem, &obj); err != nil || obj == nil {
			continue
		}
		var name string
		if rawName, ok := obj["name"]; ok {
			_ = json.Unmarshal(rawName, &name)
		}
		val, matched := overrides[name]
		if !matched {
			if _, isRoutingFlag := aicodeRoutingFlags[name]; !isRoutingFlag {
				continue
			}
			seen[name] = true
			// 仅当上游路由开关为 true 时就地压制为 false；原本为 false 时保持不动。
			if !experimentFlagIsTrue(obj) {
				continue
			}
			val = false
		} else {
			seen[name] = true
		}
		changed = true
		applied[name] = struct{}{}
		valBytes, err := marshalJSONNoEscapeHTML(val)
		if err != nil {
			return nil, 0, false, err
		}
		if _, hasSnake := obj["bool_value"]; hasSnake {
			obj["bool_value"] = valBytes
		} else {
			obj["boolValue"] = valBytes
		}
		encoded, err := marshalJSONNoEscapeHTML(obj)
		if err != nil {
			return nil, 0, false, err
		}
		items[i] = encoded
	}

	if appendMissing {
		missingKeys := make([]string, 0, len(effective))
		for key := range effective {
			if !seen[key] {
				missingKeys = append(missingKeys, key)
			}
		}
		slices.Sort(missingKeys)
		for _, key := range missingKeys {
			changed = true
			applied[key] = struct{}{}
			encoded, err := marshalJSONNoEscapeHTML(experimentBoolFlag{Value: effective[key], Name: key})
			if err != nil {
				return nil, 0, false, err
			}
			items = append(items, encoded)
		}
	}

	out, err := marshalJSONNoEscapeHTML(items)
	if err != nil {
		return nil, 0, false, err
	}
	return out, len(applied), changed, nil
}

func experimentFlagIsTrue(obj map[string]json.RawMessage) bool {
	for _, key := range []string{"boolValue", "bool_value"} {
		if raw, ok := obj[key]; ok {
			var b bool
			if json.Unmarshal(raw, &b) == nil && b {
				return true
			}
		}
	}
	return false
}
