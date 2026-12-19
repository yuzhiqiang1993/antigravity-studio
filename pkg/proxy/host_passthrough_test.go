package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestHostDirectPassthroughHotToggle(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)

	probe := catalog.NewProbe(network.NewRegistry())
	s.SetCatalogProbe(probe)
	source := catalog.Source{Host: model.HostTypeApp, AccountID: "selected-acc"}
	provider := func() catalog.Source { return source }
	probe.SetSourceProvider(provider)
	s.SetOfficialCatalogSourceProvider(provider)
	s.SetOfficialCatalogSync(func(context.Context) error {
		_, err := probe.ApplyRawCatalogForSource(`{"models":{"studio-selected-model":{"displayName":"Studio Selected"}}}`, nil, source)
		return err
	})

	var topoEvents int
	s.onEvent = func(model.TopologyEvent) {
		topoEvents++
	}

	var mu sync.Mutex
	var upstreamAuths []string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		upstreamAuths = append(upstreamAuths, r.Header.Get("Authorization"))
		mu.Unlock()
		switch {
		case strings.Contains(r.URL.Path, "fetchAvailableModels"):
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"models":{"official-raw-model":{"displayName":"Official Raw"}}}`)),
			}, nil
		case strings.Contains(r.URL.Path, "streamGenerateContent"):
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader("data: {\"ok\":true}\n\n")),
			}, nil
		default:
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{}`)),
			}, nil
		}
	})}

	bypassed := map[model.HostType]bool{model.HostTypeApp: true}
	var observed []model.HostType
	s.SetHostDirectPassthroughChecker(func(ht model.HostType) bool {
		return bypassed[ht]
	})
	s.SetOnObservedHostTraffic(func(ht model.HostType) {
		observed = append(observed, ht)
	})

	// 1. App 处于断开（透明直通）：模型目录原样直连官方，不返回 Studio 选定目录。
	catReq := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
	catReq.Header.Set("X-Antigravity-Client", "Antigravity App")
	catReq.Header.Set("Authorization", "Bearer host-native-token")
	catRec := httptest.NewRecorder()
	s.handleOfficialCatalogRequest(catRec, catReq, "/v1internal:fetchAvailableModels")
	if catRec.Code != http.StatusOK || !strings.Contains(catRec.Body.String(), "official-raw-model") || strings.Contains(catRec.Body.String(), "studio-selected-model") {
		t.Fatalf("passthrough catalog = (%d, %s)", catRec.Code, catRec.Body.String())
	}

	// 2. App 处于断开（透明直通）：SSE 流式生成原样透传宿主 token，不触发拓扑事件。
	genReq := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent?alt=sse", strings.NewReader(`{"model":"gemini-2.5-pro","request":{"contents":[]}}`))
	genReq.Header.Set("X-Antigravity-Client", "Antigravity App")
	genReq.Header.Set("Authorization", "Bearer host-native-token")
	genRec := httptest.NewRecorder()
	s.handleOfficialRequest(genRec, genReq)
	if genRec.Code != http.StatusOK || !strings.Contains(genRec.Body.String(), `"ok":true`) {
		t.Fatalf("passthrough stream = (%d, %q)", genRec.Code, genRec.Body.String())
	}
	if topoEvents != 0 {
		t.Fatalf("passthrough stream must not emit topology events, got %d", topoEvents)
	}

	// 3. IDE 仍为接入态，不受 App 断开影响，正常获取 Studio 选定目录。
	ideReq := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
	ideReq.Header.Set("X-Antigravity-Client", "Antigravity IDE")
	ideReq.Header.Set("Authorization", "Bearer ide-token")
	ideRec := httptest.NewRecorder()
	s.handleOfficialCatalogRequest(ideRec, ideReq, "/v1internal:fetchAvailableModels")
	if ideRec.Code != http.StatusOK || !strings.Contains(ideRec.Body.String(), "studio-selected-model") {
		t.Fatalf("managed IDE catalog = (%d, %s)", ideRec.Code, ideRec.Body.String())
	}

	// 4. App 热切回接入态，下一条目录请求立即恢复 Studio 选定目录。
	bypassed[model.HostTypeApp] = false
	catReq2 := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
	catReq2.Header.Set("X-Antigravity-Client", "Antigravity App")
	catReq2.Header.Set("Authorization", "Bearer host-native-token")
	catRec2 := httptest.NewRecorder()
	s.handleOfficialCatalogRequest(catRec2, catReq2, "/v1internal:fetchAvailableModels")
	if catRec2.Code != http.StatusOK || !strings.Contains(catRec2.Body.String(), "studio-selected-model") {
		t.Fatalf("reconnected App catalog = (%d, %s)", catRec2.Code, catRec2.Body.String())
	}

	if len(observed) != 4 || observed[0] != model.HostTypeApp || observed[1] != model.HostTypeApp || observed[2] != model.HostTypeIDE || observed[3] != model.HostTypeApp {
		t.Fatalf("unexpected observed host traffic: %v", observed)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(upstreamAuths) != 2 || upstreamAuths[0] != "Bearer host-native-token" || upstreamAuths[1] != "Bearer host-native-token" {
		t.Fatalf("unexpected passthrough upstream auth headers: %v", upstreamAuths)
	}
}
