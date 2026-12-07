package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newUpstreamHealthTestService(t *testing.T, cloudCodeURL string) (*StudioService, *model.AccountInfo) {
	t.Helper()
	t.Cleanup(host.SetLocalGeminiAPIKeyCredentialHooksForTest(
		func(context.Context) (bool, error) { return false, nil },
		func(context.Context) error { return nil },
	))
	t.Setenv("ANTIGRAVITY_STUDIO_DISABLE_AUTO_TASKS", "1")
	t.Setenv(network.EnvCloudCodeURL, cloudCodeURL)
	network.SetDefaultCloudCodeUserAgentProvider(func() string {
		return "antigravity/1.18.4 darwin/arm64"
	})

	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	acc := model.AccountInfo{
		ID:                 "acc-health-1",
		IsActive:           true,
		Status:             model.AccountStatusActive,
		CloudCodeProjectID: "proj-health-1",
		Profile:            model.AccountProfile{Email: "tester@example.com"},
		Tokens: model.OAuthTokens{
			AccessToken:     "valid-access-token",
			ExpiryTimestamp: 4102444800,
		},
	}
	if err := accStore.SaveAccount(acc); err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.OfficialCatalogHost = string(model.HostTypeApp)
		cfg.OfficialCatalogAccountID = acc.ID
		cfg.OutboundProxy = model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect}
		cfg.DesktopNotificationsEnabled = true
		return nil
	}); err != nil {
		t.Fatalf("Update config: %v", err)
	}

	svc := NewStudioServiceWithDependencies(cfgStore, accStore, nil, nil, nil, StudioServiceDependencies{
		Paths: paths,
	})
	t.Cleanup(func() { CloseStudioService(svc) })
	updateObservedHosts(svc, []model.HostDetailedStatus{
		{
			Type:             model.HostTypeApp,
			IsInstalled:      true,
			Version:          "1.18.4",
			IsRunning:        false,
			IntegrationState: model.IntegrationManaged,
		},
		{
			Type:             model.HostTypeIDE,
			IsInstalled:      true,
			Version:          "1.18.4",
			IsRunning:        false,
			IntegrationState: model.IntegrationDirect,
		},
	})
	return svc, &acc
}

func TestUpstreamHealthMonitorDebounceIsolationAndDesktopCooldown(t *testing.T) {
	svc, _ := newUpstreamHealthTestService(t, "http://127.0.0.1:1")

	var desktopNotices atomic.Int32
	SetDesktopHostBridge(svc, DesktopHostBridge{
		IsWindowVisible: func() bool { return false },
		DesktopNotifier: func(_ context.Context, _, _ string) {
			desktopNotices.Add(1)
		},
	})

	// 1. 推理请求单次网络抖动不应立即升级全局告警
	handleProxyUpstreamHealthSignal(svc, proxy.UpstreamHealthSignal{
		Healthy:     false,
		Kind:        model.UpstreamHealthNetworkUnreachable,
		Source:      "proxy_request",
		Message:     "EOF",
		GlobalRoute: true,
	})
	if got := svc.GetUpstreamHealth(); got.Status != model.UpstreamStatusHealthy {
		t.Fatalf("single transient proxy request should not alert immediately, got %+v", got)
	}

	// 2. 30 秒内第二次推理传输错误应升级为 unhealthy 并发送一次后台桌面通知
	handleProxyUpstreamHealthSignal(svc, proxy.UpstreamHealthSignal{
		Healthy:     false,
		Kind:        model.UpstreamHealthNetworkUnreachable,
		Source:      "proxy_request",
		Message:     "EOF",
		GlobalRoute: true,
	})
	if got := svc.GetUpstreamHealth(); got.Status != model.UpstreamStatusUnhealthy || got.Kind != model.UpstreamHealthNetworkUnreachable {
		t.Fatalf("second failure should trigger unhealthy, got %+v", got)
	}

	// 3. 非全局出口（账号专属代理）或 401/429 错误绝不能影响全局状态
	scopedAcc := &model.AccountInfo{
		ID: "acc-scoped",
		ProxyConfig: &model.AccountProxyConfig{
			Enabled:  true,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     "127.0.0.1",
			Port:     18080,
		},
	}
	observeUpstreamError(svc, "catalog_sync", scopedAcc, errors.New("UNSUPPORTED_LOCATION"), true)
	if got := svc.GetUpstreamHealth(); got.Kind != model.UpstreamHealthNetworkUnreachable {
		t.Fatalf("scoped account proxy error should not overwrite global health, got %+v", got)
	}

	// 4. 任意全局 2xx 立即恢复健康
	handleProxyUpstreamHealthSignal(svc, proxy.UpstreamHealthSignal{
		Healthy:     true,
		Kind:        model.UpstreamHealthHealthy,
		Source:      "proxy_request",
		GlobalRoute: true,
	})
	if got := svc.GetUpstreamHealth(); got.Status != model.UpstreamStatusHealthy {
		t.Fatalf("global 2xx should self-heal immediately, got %+v", got)
	}

	// 5. 401 凭据错误不应把健康态变成节点异常
	observeUpstreamError(svc, "catalog_sync", nil, errors.New("HTTP 401 Unauthorized: Access Token 已失效"), true)
	if got := svc.GetUpstreamHealth(); got.Status != model.UpstreamStatusHealthy {
		t.Fatalf("401 auth error should not mark node unhealthy, got %+v", got)
	}

	// 6. location_unsupported 单次立即告警
	handleProxyUpstreamHealthSignal(svc, proxy.UpstreamHealthSignal{
		Healthy:     false,
		Kind:        model.UpstreamHealthLocationUnsupported,
		Source:      "proxy_request",
		Message:     "User location is not supported for the API use.",
		GlobalRoute: true,
	})
	if got := svc.GetUpstreamHealth(); got.Status != model.UpstreamStatusUnhealthy || got.Kind != model.UpstreamHealthLocationUnsupported {
		t.Fatalf("location_unsupported should alert immediately, got %+v", got)
	}
}

func TestPrepareHostLaunchPreflightFlows(t *testing.T) {
	var upstreamMode atomic.Int32 // 0=ok(5 models), 1=location_403
	var fetchCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "fetchAvailableModels") {
			fetchCalls.Add(1)
			if upstreamMode.Load() == 1 {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"status":"PERMISSION_DENIED","message":"User location is not supported for the API use."}}`))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"models":{
				"gemini-1":{"displayName":"G1","model":"MODEL_PLACEHOLDER_M1"},
				"gemini-2":{"displayName":"G2","model":"MODEL_PLACEHOLDER_M2"},
				"gemini-3":{"displayName":"G3","model":"MODEL_PLACEHOLDER_M3"},
				"gemini-4":{"displayName":"G4","model":"MODEL_PLACEHOLDER_M4"},
				"gemini-5":{"displayName":"G5","model":"MODEL_PLACEHOLDER_M5"}
			}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-health-1"}`))
	}))
	defer server.Close()

	svc, _ := newUpstreamHealthTestService(t, server.URL)

	// 1. 未接管宿主跳过预检
	skipped := svc.PrepareHostLaunch(string(model.HostTypeIDE))
	if skipped.Status != model.HostLaunchPreflightSkipped || skipped.SkipReason != "not_managed" {
		t.Fatalf("unmanaged host should skip preflight, got %+v", skipped)
	}
	if fetchCalls.Load() != 0 {
		t.Fatalf("unmanaged host should not hit upstream, calls=%d", fetchCalls.Load())
	}

	// 2. 已接管宿主首次预检成功，并拉取 5 个模型
	okRes := svc.PrepareHostLaunch(string(model.HostTypeApp))
	if okRes.Status != model.HostLaunchPreflightOK || okRes.ModelCount != 5 || okRes.ReusedRecentSync {
		t.Fatalf("first launch preflight should succeed online, got %+v", okRes)
	}
	if fetchCalls.Load() != 1 {
		t.Fatalf("expected 1 upstream call, got %d", fetchCalls.Load())
	}

	// 3. 15 秒复用窗口内再次预检直接复用，不发额外请求
	reused := svc.PrepareHostLaunch(string(model.HostTypeApp))
	if reused.Status != model.HostLaunchPreflightOK || !reused.ReusedRecentSync || fetchCalls.Load() != 1 {
		t.Fatalf("second preflight within reuse window should reuse, got %+v calls=%d", reused, fetchCalls.Load())
	}

	// 4. 模拟切到地区不支持的坏节点，且先触发一次外部同步失败破坏健康态 → 再次拉起预检应拒绝并保留上次 5 个模型缓存信息
	upstreamMode.Store(1)
	if err := svc.SyncOfficialModels(); err == nil {
		t.Fatalf("expected SyncOfficialModels to fail on unsupported location")
	}
	failed := svc.PrepareHostLaunch(string(model.HostTypeApp))
	if failed.Status != model.HostLaunchPreflightFailed || failed.ErrorKind != model.UpstreamHealthLocationUnsupported || failed.ErrorCategory != "node" {
		t.Fatalf("expected failed preflight with location_unsupported, got %+v", failed)
	}
	if !failed.HasCachedCatalog || failed.ModelCount != 5 {
		t.Fatalf("expected healthy cached catalog (5 models) preserved, got %+v", failed)
	}

	// 5. 切回健康节点后重试预检，应自动恢复健康并返回 ok
	upstreamMode.Store(0)
	recovered := svc.PrepareHostLaunch(string(model.HostTypeApp))
	if recovered.Status != model.HostLaunchPreflightOK || recovered.ModelCount != 5 {
		t.Fatalf("expected recovered preflight ok, got %+v", recovered)
	}
	if h := svc.GetUpstreamHealth(); h.Status != model.UpstreamStatusHealthy ||
		h.CatalogHost != string(model.HostTypeApp) ||
		h.CatalogAccountID != "acc-health-1" ||
		h.CatalogAccountEmail != "tester@example.com" ||
		h.CatalogLastOnlineSyncAt <= 0 ||
		h.FromDiskCache {
		t.Fatalf("upstream health should recover to healthy with catalog source metadata, got %+v", h)
	}
}

func TestPrepareHostLaunchLocalGeminiAPIKeyConflictAndClear(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if strings.Contains(r.URL.Path, "fetchAvailableModels") {
			_, _ = w.Write([]byte(`{"models":{"gemini-1":{"displayName":"G1","model":"MODEL_PLACEHOLDER_M1"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-health-1"}`))
	}))
	defer server.Close()

	svc, _ := newUpstreamHealthTestService(t, server.URL)
	fakeApp := filepath.Join(t.TempDir(), "Antigravity.exe")
	if err := os.WriteFile(fakeApp, []byte("fixture"), 0o700); err != nil {
		t.Fatalf("write fake app: %v", err)
	}
	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.CustomHostPaths = map[string]string{string(model.HostTypeApp): fakeApp}
		return nil
	}); err != nil {
		t.Fatalf("set custom host path: %v", err)
	}
	if err := svc.ownership().EnableLaunchIntegration(model.HostTypeApp, svc.gatewayPort()); err != nil {
		t.Fatalf("EnableLaunchIntegration: %v", err)
	}
	var credPresent atomic.Bool
	credPresent.Store(true)
	t.Cleanup(host.SetLocalGeminiAPIKeyCredentialHooksForTest(
		func(context.Context) (bool, error) { return credPresent.Load(), nil },
		func(context.Context) error {
			credPresent.Store(false)
			return nil
		},
	))
	hm := host.NewHostManager()
	hm.SetOwnershipStore(svc.ownership())
	hm.SetProcessScanner(func(context.Context) ([]host.ProcessSnapshot, error) { return nil, nil })
	svc.hostManager = hm

	warnRes := svc.PrepareHostLaunch(string(model.HostTypeApp))
	if warnRes.Status != model.HostLaunchPreflightWarning || !warnRes.LocalGeminiApiKeyActive || warnRes.LocalGeminiApiKeySource != "credential" {
		t.Fatalf("expected warning with credential conflict, got %+v", warnRes)
	}

	if err := svc.ClearHostLocalGeminiApiKey(string(model.HostTypeApp)); err != nil {
		t.Fatalf("ClearHostLocalGeminiApiKey: %v", err)
	}
	okRes := svc.PrepareHostLaunch(string(model.HostTypeApp))
	if okRes.Status != model.HostLaunchPreflightOK || okRes.LocalGeminiApiKeyActive || okRes.LocalGeminiApiKeySource != "" {
		t.Fatalf("expected ok without local key after clear, got %+v", okRes)
	}
}

func TestHostStatusEventLocalGeminiKeySerializationAndClearProbeTolerance(t *testing.T) {
	// 1. 完整状态事件应显式序列化 false 与 true；局部事件留 nil 省略该键避免覆盖前端状态。
	clearedEv := toHostStatusEvent(model.HostDetailedStatus{
		Type:                    model.HostTypeApp,
		IsInstalled:             true,
		IntegrationState:        model.IntegrationManaged,
		LocalGeminiApiKeyActive: false,
	}, 8321)
	if clearedEv.LocalGeminiApiKeyActive == nil || *clearedEv.LocalGeminiApiKeyActive {
		t.Fatalf("expected explicit false pointer, got %+v", clearedEv)
	}
	clearedRaw, err := json.Marshal(clearedEv)
	if err != nil {
		t.Fatalf("marshal cleared event: %v", err)
	}
	if !strings.Contains(string(clearedRaw), `"local_gemini_api_key_active":false`) {
		t.Fatalf("expected explicit false in JSON, got %s", clearedRaw)
	}

	activeEv := toHostStatusEvent(model.HostDetailedStatus{
		Type:                    model.HostTypeApp,
		IsInstalled:             true,
		IntegrationState:        model.IntegrationManaged,
		LocalGeminiApiKeyActive: true,
		LocalGeminiApiKeySource: "credential",
	}, 8321)
	activeRaw, err := json.Marshal(activeEv)
	if err != nil {
		t.Fatalf("marshal active event: %v", err)
	}
	if !strings.Contains(string(activeRaw), `"local_gemini_api_key_active":true`) ||
		!strings.Contains(string(activeRaw), `"local_gemini_api_key_source":"credential"`) {
		t.Fatalf("expected active key fields in JSON, got %s", activeRaw)
	}

	partialRaw, err := json.Marshal(model.HostStatusEvent{
		HostType:         model.HostTypeApp,
		IntegrationState: model.IntegrationManaged,
		Port:             8321,
	})
	if err != nil {
		t.Fatalf("marshal partial event: %v", err)
	}
	if strings.Contains(string(partialRaw), "local_gemini_api_key_active") {
		t.Fatalf("partial event must omit local_gemini_api_key_active, got %s", partialRaw)
	}

	// 2. ClearHostLocalGeminiApiKey 清理完成后若仅遇到非致命账号探测错误（GetUserStatus 失败），
	// 不应误报为清理失败，且应继续更新观测快照；若仍存在本地密钥或遭遇致命扫描错误则如实报错。
	lsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SetGeminiApiKey") {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer lsServer.Close()
	parsedLS, err := url.Parse(lsServer.URL)
	if err != nil {
		t.Fatalf("parse lsServer URL: %v", err)
	}

	svc, _ := newUpstreamHealthTestService(t, "http://127.0.0.1:1")
	fakeApp := filepath.Join(t.TempDir(), "Antigravity.exe")
	if err := os.WriteFile(fakeApp, []byte("fixture"), 0o700); err != nil {
		t.Fatalf("write fake app: %v", err)
	}
	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.CustomHostPaths = map[string]string{string(model.HostTypeApp): fakeApp}
		return nil
	}); err != nil {
		t.Fatalf("set custom host path: %v", err)
	}

	var credPresent atomic.Bool
	var deleteShouldClear atomic.Bool
	deleteShouldClear.Store(true)
	t.Cleanup(host.SetLocalGeminiAPIKeyCredentialHooksForTest(
		func(context.Context) (bool, error) { return credPresent.Load(), nil },
		func(context.Context) error {
			if deleteShouldClear.Load() {
				credPresent.Store(false)
			}
			return nil
		},
	))

	lsCmd := fmt.Sprintf("/opt/antigravity/resources/bin/language_server --csrf_token=csrf-clear-test --https_server_port=%s", parsedLS.Port())
	var scanCall atomic.Int32
	var failSecondScan atomic.Bool
	scanErr := errors.New("process table denied")
	hm := host.NewHostManager()
	hm.SetOwnershipStore(svc.ownership())
	hm.SetProcessScanner(func(context.Context) ([]host.ProcessSnapshot, error) {
		if failSecondScan.Load() && scanCall.Add(1) >= 2 {
			return nil, scanErr
		}
		return []host.ProcessSnapshot{{PID: os.Getpid(), CommandLine: lsCmd}}, nil
	})
	svc.hostManager = hm

	// 2a. 清除成功但二次探测遇到账号读取失败（500）→ 仍应返回 nil 且已清空观测状态
	credPresent.Store(true)
	updateObservedHosts(svc, []model.HostDetailedStatus{{
		Type:                    model.HostTypeApp,
		IsInstalled:             true,
		IntegrationState:        model.IntegrationManaged,
		LocalGeminiApiKeyActive: true,
		LocalGeminiApiKeySource: "credential",
	}})
	if err := svc.ClearHostLocalGeminiApiKey(string(model.HostTypeApp)); err != nil {
		t.Fatalf("expected nil despite non-fatal account probe error, got: %v", err)
	}
	observed := svc.hostSup.ObservedSnapshot()
	if len(observed) == 0 || observed[0].LocalGeminiApiKeyActive || observed[0].LocalGeminiApiKeySource != "" {
		t.Fatalf("expected observed host cleared after ClearHostLocalGeminiApiKey, got %+v", observed)
	}

	// 2b. 凭据未能清除（仍为 true）+ 账号探测失败 → 必须返回残留密钥提示，且观测状态反映残留
	credPresent.Store(true)
	deleteShouldClear.Store(false)
	if err := svc.ClearHostLocalGeminiApiKey(string(model.HostTypeApp)); err == nil || !strings.Contains(err.Error(), "仍检测到本地 Gemini API Key") {
		t.Fatalf("expected remaining key error, got: %v", err)
	}
	observed = svc.hostSup.ObservedSnapshot()
	if len(observed) == 0 || !observed[0].LocalGeminiApiKeyActive || observed[0].LocalGeminiApiKeySource != "credential" {
		t.Fatalf("expected observed host still reporting credential conflict, got %+v", observed)
	}

	// 2c. 二次探测遇到致命扫描错误 → 必须原样返回错误
	deleteShouldClear.Store(true)
	scanCall.Store(0)
	failSecondScan.Store(true)
	if err := svc.ClearHostLocalGeminiApiKey(string(model.HostTypeApp)); !errors.Is(err, scanErr) {
		t.Fatalf("expected fatal scan error %v, got: %v", scanErr, err)
	}
}
