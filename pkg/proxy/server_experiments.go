package proxy

import (
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/redact"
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
	mu   sync.RWMutex
	last model.HostExperimentsStatus
}

// 用同一次请求的数据整体替换，避免本次失败沿用上次成功的改写明细。
func (t *hostExperimentsTracker) record(client string, upstream int, changes []model.HostExperimentChange, failure string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.last = model.HostExperimentsStatus{
		InterceptCount:        t.last.InterceptCount + 1,
		LastInterceptedAtMs:   time.Now().UnixMilli(),
		LastUpstreamFlagCount: upstream,
		LastAppliedCount:      len(changes),
		LastChanges:           changes,
		LastClientSource:      client,
		LastError:             failure,
	}
}

func (t *hostExperimentsTracker) snapshot() model.HostExperimentsStatus {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := t.last
	out.LastChanges = slices.Clone(t.last.LastChanges)
	for i, change := range out.LastChanges {
		if change.From != nil {
			out.LastChanges[i].From = new(*change.From)
		}
	}
	return out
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
		detail := redact.SafeMessage(fetchErr.Error())
		s.experimentsState.record(clientSource, 0, nil, detail)
		http.Error(w, "获取宿主实验配置失败: "+detail, http.StatusBadGateway)
		return
	}
	if respStatus < 200 || respStatus >= 300 {
		s.experimentsState.record(clientSource, 0, nil, fmt.Sprintf("HTTP %d", respStatus))
		writeExperimentsPassthroughResponse(w, respStatus, respHeader, respBody)
		return
	}

	var overrides map[string]bool
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil && snap.HostExperiments.Enabled && len(snap.HostExperiments.Overrides) > 0 {
			overrides = snap.HostExperiments.Overrides
		}
	}

	patched, upstreamCount, changes, patchErr := patchExperimentsResponseBody(respBody, overrides)
	if patchErr != nil {
		s.experimentsState.record(clientSource, 0, nil, "上游实验响应解析失败")
		writeExperimentsPassthroughResponse(w, respStatus, respHeader, respBody)
		return
	}
	s.experimentsState.record(clientSource, upstreamCount, changes, "")
	if len(changes) > 0 {
		log.Printf("[ProxyExperiments] client=%q upstream=%d applied=%d %s", clientSource, upstreamCount, len(changes), describeExperimentChanges(changes))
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

func describeExperimentChanges(changes []model.HostExperimentChange) string {
	var summary strings.Builder
	for i, change := range changes {
		if i > 0 {
			summary.WriteString(", ")
		}
		from := "unset"
		if change.Added {
			from = "added"
		} else if change.From != nil {
			from = fmt.Sprint(*change.From)
		}
		fmt.Fprintf(&summary, "%s:%s=%s->%t", change.Source, redact.SafeMessage(change.Name), from, change.To)
	}
	return summary.String()
}

func patchExperimentsResponseBody(body []byte, overrides map[string]bool) ([]byte, int, []model.HostExperimentChange, error) {
	top := jsonwire.ParseObject(body)
	if top == nil {
		return nil, 0, nil, fmt.Errorf("invalid experiments response json")
	}
	target, wrapped := top.LookupObject("response")
	if !wrapped {
		target = top
	}
	raw := target["flags"]
	items := jsonwire.Array(raw)
	if items == nil && len(raw) != 0 && string(raw) != "null" {
		return nil, 0, nil, fmt.Errorf("invalid experiments flags array")
	}
	upstream := len(items)
	items, changes, err := patchExperimentFlags(items, overrides)
	if err != nil || len(changes) == 0 {
		return body, upstream, nil, err
	}
	target["flags"], err = marshalJSONNoEscapeHTML(items)
	if err != nil {
		return nil, upstream, nil, err
	}
	if wrapped {
		top["response"], err = marshalJSONNoEscapeHTML(target)
		if err != nil {
			return nil, upstream, nil, err
		}
	}
	out, err := marshalJSONNoEscapeHTML(top)
	return out, upstream, changes, err
}

func patchExperimentFlags(items []json.RawMessage, overrides map[string]bool) ([]json.RawMessage, []model.HostExperimentChange, error) {
	pending := maps.Clone(overrides)
	if len(pending) > 0 {
		// 使用用户覆写时，防止下一次拉取实验配置绕开网关。显式设置优先。
		if _, explicit := pending["use-aicode-mendel"]; !explicit {
			pending["use-aicode-mendel"] = false
		}
	}
	var changes []model.HostExperimentChange
	seen := make(map[string]bool)
	var camel, snake bool
	fields := make(jsonwire.Object)
	for i, item := range items {
		if !fields.ReadView(item) {
			continue
		}
		camel = camel || fields["boolValue"] != nil
		snake = snake || fields["bool_value"] != nil
		name := fields.Text("name")
		delete(pending, name)
		value, explicit := overrides[name]
		_, routing := aicodeRoutingFlags[name]
		if !explicit && !routing {
			continue
		}
		change, changed := updateExperimentFlag(fields, name, value, explicit)
		if !changed {
			continue
		}
		encoded, err := marshalJSONNoEscapeHTML(fields)
		if err != nil {
			return nil, nil, err
		}
		items[i] = encoded
		// 同名记录都要改写，明细按标志名只计一次。
		if !seen[name] {
			changes = append(changes, change)
			seen[name] = true
		}
	}

	field := "boolValue"
	if snake && !camel {
		field = "bool_value"
	}
	for _, name := range slices.Sorted(maps.Keys(pending)) {
		value := pending[name]
		added, err := marshalJSONNoEscapeHTML(jsonwire.Object{"name": jsonwire.Scalar(name), field: jsonwire.Scalar(value)})
		if err != nil {
			return nil, nil, err
		}
		items = append(items, added)
		_, explicit := overrides[name]
		changes = append(changes, model.HostExperimentChange{Name: name, To: value, Source: experimentSource(explicit), Added: true})
	}
	return items, changes, nil
}

func experimentSource(explicit bool) string {
	if explicit {
		return "override"
	}
	return "routing"
}

// 自动路由保护只压制明确开启的标志。两种拼写共存时，一并修正，避免宿主读到冲突值。
func updateExperimentFlag(fields jsonwire.Object, name string, value, explicit bool) (model.HostExperimentChange, bool) {
	change := model.HostExperimentChange{Name: name, To: value, Source: experimentSource(explicit)}
	changed := false
	for _, field := range []string{"boolValue", "bool_value"} {
		if fields[field] == nil {
			continue
		}
		previous, ok := fields.Bool(field)
		if ok && previous == value || !ok && !explicit {
			continue
		}
		if ok {
			change.From = new(previous)
		}
		fields[field] = jsonwire.Scalar(value)
		changed = true
	}
	if explicit && fields["boolValue"] == nil && fields["bool_value"] == nil {
		fields["boolValue"] = jsonwire.Scalar(value)
		changed = true
	}
	return change, changed
}
