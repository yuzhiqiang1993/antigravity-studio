package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestRemoteHostVersionCheckDoesNotMutateRequestUA(t *testing.T) {
	isolateCloudCodeHosts(t)
	if !network.AdvanceCloudCodeHostBuild("2.34.0", "900111222") {
		t.Fatal("failed to seed baseline host build")
	}

	hm := newStudioHostManager(NewEventBus(), network.NewRegistry())
	hm.GetVersionChecker().SetHTTPTransport(serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("Version: 2.99.0\n")),
			Request:    req,
		}, nil
	}))

	info := hm.GetVersionChecker().CheckVersion(context.Background(), "app", "2.34.0", true)
	if info.LatestVersion != "2.99.0" || !info.HasUpdate {
		t.Fatalf("unexpected remote check info: %+v", info)
	}

	if got := network.CloudCodeHostVersion(); got != "2.34.0" {
		t.Fatalf("remote update check mutated runtime CloudCodeHostVersion = %q, want 2.34.0", got)
	}
	ua := network.DefaultCloudCodeHostUserAgent()
	if !strings.Contains(ua, "antigravity/hub/2.34.0 ") || !strings.Contains(ua, "; cl=900111222)") || strings.Contains(ua, "2.99.0") {
		t.Fatalf("runtime UA must ignore remote available version 2.99.0 and keep 2.34.0+CL, got %q", ua)
	}
}

func TestSingleInstalledCLIAndEmptyHostStrictUA(t *testing.T) {
	isolateCloudCodeHosts(t)
	t.Run("only CLI installed emits antigravity/cli UA", func(t *testing.T) {
		isolateCloudCodeHosts(t)
		svc := &StudioService{}
		updateObservedHosts(svc, []model.HostDetailedStatus{
			{Type: model.HostTypeApp, IsInstalled: false},
			{Type: model.HostTypeCLI, IsInstalled: true, Version: "1.5.9"},
			{Type: model.HostTypeIDE, IsInstalled: false},
		})
		want := network.CloudCodeUserAgent("1.5.9", "cli")
		if got := resolveOfficialCloudCodeUserAgent(svc); got != want || !strings.HasPrefix(got, "antigravity/cli/1.5.9 ") {
			t.Fatalf("CLI UA = %q, want %q", got, want)
		}
		network.SetDefaultCloudCodeUserAgentProvider(func() string {
			return resolveOfficialCloudCodeUserAgent(svc)
		})
		if strictUA, err := network.ResolveCloudCodeUserAgentStrict(); err != nil || strictUA != want {
			t.Fatalf("ResolveCloudCodeUserAgentStrict = (%q, %v), want (%q, nil)", strictUA, err, want)
		}
	})

	t.Run("no installed host and no cache rejects forging UA", func(t *testing.T) {
		// 不在这里清理：上一个子用例的安装快照和默认 provider 必须已经失效。
		svc := &StudioService{}
		if ua := resolveOfficialCloudCodeUserAgent(svc); ua != "" {
			t.Fatalf("expected empty UA when no host installed or cached, got %q", ua)
		}
		if ua, err := network.ResolveCloudCodeUserAgentStrict(func() string {
			return resolveOfficialCloudCodeUserAgent(svc)
		}); !errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) || ua != "" {
			t.Fatalf("ResolveCloudCodeUserAgentStrict = (%q, %v), want ErrCloudCodeUserAgentUnavailable", ua, err)
		}
	})
}

func TestBuildCLVersionMismatchDropsStaleCL(t *testing.T) {
	isolateCloudCodeHosts(t)
	reg := store.NewOfficialIdentityRegistry(filepath.Join(t.TempDir(), "identity.json"))
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))
	if !reg.RecordCloudCodeHostBuild("2.32.1", "900123456") {
		t.Fatal("failed to record historical host build cache")
	}

	svc := &StudioService{}
	initializeProxyCatalog(svc)
	updateObservedHosts(svc, []model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: true, IsRunning: true, Version: "2.34.0"},
	})

	ua := resolveOfficialCloudCodeUserAgent(svc)
	if !strings.HasPrefix(ua, "antigravity/hub/2.34.0 ") {
		t.Fatalf("upgraded host UA = %q, want prefix antigravity/hub/2.34.0", ua)
	}
	if strings.Contains(ua, "900123456") || strings.Contains(ua, "; cl=") {
		t.Fatalf("upgraded host UA must NOT reuse stale 2.32.1 build_cl, got %q", ua)
	}

	if !reg.RecordCloudCodeHostBuild("2.34.0", "900888999") {
		t.Fatal("failed to record matching host build cache")
	}
	initializeProxyCatalog(svc)
	matchedUA := resolveOfficialCloudCodeUserAgent(svc)
	if !strings.Contains(matchedUA, "antigravity/hub/2.34.0 ") || !strings.Contains(matchedUA, "; cl=900888999)") {
		t.Fatalf("matching version build_cl was not applied: %q", matchedUA)
	}
}

func TestObservedHostRollbackAndUnknownVersion(t *testing.T) {
	isolateCloudCodeHosts(t)
	svc := &StudioService{}
	// 冷启动的完整快照、详细探测的全量替换、以及 watcher 别名增量共用当前安装版本。
	const old, current = "2.9.0", "1.8.0"
	network.AdvanceHostBuildProfile("extension", "hub", old, "123")
	h := model.HostDetailedStatus{Type: model.HostTypeExtension, IsInstalled: true, Version: old}
	updateObservedHosts(svc, []model.HostDetailedStatus{h})
	h.Version = current
	updateObservedHosts(svc, []model.HostDetailedStatus{h})
	if got := resolveOfficialCloudCodeUserAgent(svc); got != network.CloudCodeUserAgent(current, "") {
		t.Fatalf("downgrade used historical build: %q", got)
	}
	network.AdvanceHostBuildProfile("extension", "hub", current, "456")
	h.Type = model.HostTypeVSCode
	mergeObservedHosts(svc, []model.HostDetailedStatus{h})
	network.AdvanceHostBuildProfile("extension", "hub", old, "789")
	if got := resolveOfficialCloudCodeUserAgent(svc); got != network.CloudCodeUserAgentWithBuild(current, "hub", "456") {
		t.Fatalf("same-version cache lost: %q", got)
	}
	for _, state := range []struct {
		installed bool
		version   string
	}{{true, "unknown"}, {true, ""}, {false, old}} {
		h.IsInstalled, h.Version = state.installed, state.version
		mergeObservedHosts(svc, []model.HostDetailedStatus{h})
		if ua, err := network.ResolveCloudCodeUserAgentStrict(func() string {
			return resolveOfficialCloudCodeUserAgent(svc)
		}); ua != "" || !errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) {
			t.Fatalf("detection %+v bypassed via strict cache fallback: ua=%q err=%v", state, ua, err)
		}
	}
}

func TestOfficialCatalogHostResolutionAndRequestUA(t *testing.T) {
	isolateCloudCodeHosts(t)

	// 1. 仅安装一个宿主时，无视手动偏好直接使用该唯一宿主
	onlyCLI := []model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: false},
		{Type: model.HostTypeCLI, IsInstalled: true, IsRunning: false, Version: "1.5.9"},
		{Type: model.HostTypeIDE, IsInstalled: false},
	}
	if got := model.ResolveEffectiveOfficialCatalogHost("app", onlyCLI); got != model.HostTypeCLI {
		t.Fatalf("single installed host = %q, want cli", got)
	}

	// 2. 安装多个且有正在运行的宿主时，优先运行中宿主，多开按 App > CLI > VSCode扩展 > IDE
	multiRunning := []model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: true, IsRunning: false, Version: "2.32.1"},
		{Type: model.HostTypeCLI, IsInstalled: true, IsRunning: true, Version: "1.5.9"},
		{Type: model.HostTypeVSCode, IsInstalled: true, IsRunning: true, Version: "1.12.0"},
		{Type: model.HostTypeIDE, IsInstalled: true, IsRunning: true, Version: "2.7.0"},
	}
	if got := model.ResolveEffectiveOfficialCatalogHost("auto", multiRunning); got != model.HostTypeCLI {
		t.Fatalf("auto running CLI > Extension > IDE = %q, want cli", got)
	}
	multiRunning[0].IsRunning = true
	if got := model.ResolveEffectiveOfficialCatalogHost("", multiRunning); got != model.HostTypeApp {
		t.Fatalf("auto running App > CLI = %q, want app", got)
	}

	// 仅 Extension 与 IDE 运行时，VSCode 扩展优先于 IDE（兼容 vscode 别名归一化）
	extAndIDE := []model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: true, IsRunning: false, Version: "2.32.1"},
		{Type: model.HostTypeVSCode, IsInstalled: true, IsRunning: true, Version: "1.12.0"},
		{Type: model.HostTypeIDE, IsInstalled: true, IsRunning: true, Version: "2.7.0"},
	}
	if got := model.ResolveEffectiveOfficialCatalogHost("auto", extAndIDE); got != model.HostTypeExtension {
		t.Fatalf("auto running extension > ide = %q, want extension", got)
	}

	// 全部未运行时按 App > CLI > Extension > IDE 默认选择
	noneRunning := []model.HostDetailedStatus{
		{Type: model.HostTypeCLI, IsInstalled: true, IsRunning: false, Version: "1.5.9"},
		{Type: model.HostTypeIDE, IsInstalled: true, IsRunning: false, Version: "2.7.0"},
	}
	if got := model.ResolveEffectiveOfficialCatalogHost("auto", noneRunning); got != model.HostTypeCLI {
		t.Fatalf("auto idle CLI > IDE = %q, want cli", got)
	}

	// 3. 手动切换集成到 StudioService 与 SetOfficialCatalogHost
	cfgStore, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	svc := &StudioService{configStore: cfgStore}
	updateObservedHosts(svc, multiRunning)
	network.ObserveCloudCodeUserAgentForHost("app", "antigravity/hub/2.32.1 (aidev_client; cl=900111222)")
	network.ObserveCloudCodeUserAgentForHost("cli", "antigravity/cli/1.5.9 (aidev_client; cl=900333444)")

	if err := svc.SetOfficialCatalogHost("cli"); err != nil {
		t.Fatalf("SetOfficialCatalogHost(cli): %v", err)
	}
	if got := effectiveOfficialCatalogHost(svc); got != model.HostTypeCLI {
		t.Fatalf("manual host = %q, want cli", got)
	}
	if ua := resolveOfficialCloudCodeUserAgent(svc); !strings.Contains(ua, "antigravity/cli/1.5.9 ") || !strings.Contains(ua, "; cl=900333444)") {
		t.Fatalf("manual CLI UA = %q", ua)
	}

	// 切回自动后应立即切到优先级最高的运行中 App
	if err := svc.SetOfficialCatalogHost("auto"); err != nil {
		t.Fatalf("SetOfficialCatalogHost(auto): %v", err)
	}
	if ua := resolveOfficialCloudCodeUserAgent(svc); !strings.Contains(ua, "antigravity/hub/2.32.1 ") || !strings.Contains(ua, "; cl=900111222)") {
		t.Fatalf("auto App UA = %q", ua)
	}
}

func TestInitializeProxyCatalogRecoversCacheWhenHostsUninstalledAndWireObserves(t *testing.T) {
	isolateCloudCodeHosts(t)
	reg := store.NewOfficialIdentityRegistry(filepath.Join(t.TempDir(), "identity.json"))
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))
	if !reg.RecordCloudCodeHostBuild("2.34.0-insider", "900555666") {
		t.Fatal("failed to record historical host build cache")
	}

	svc := &StudioService{}
	updateObservedHosts(svc, []model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: false},
		{Type: model.HostTypeCLI, IsInstalled: false},
		{Type: model.HostTypeExtension, IsInstalled: false},
		{Type: model.HostTypeIDE, IsInstalled: false},
	})
	initializeProxyCatalog(svc)

	ua := resolveOfficialCloudCodeUserAgent(svc)
	if !strings.Contains(ua, "antigravity/hub/2.34.0-insider ") || !strings.Contains(ua, "; cl=900555666)") {
		t.Fatalf("initializeProxyCatalog failed to restore historical build cache: %q", ua)
	}

	// 运行期非默认路径客户端经代理发起真实请求后，立即提升至最新观测版本
	if _, _, changed := network.ObserveCloudCodeUserAgentForHost("app", "antigravity/hub/2.35.0 (aidev_client; cl=900777888)"); !changed {
		t.Fatal("wire observation did not advance uninstalled non-default host profile")
	}
	liveUA := resolveOfficialCloudCodeUserAgent(svc)
	if !strings.Contains(liveUA, "antigravity/hub/2.35.0 ") || !strings.Contains(liveUA, "; cl=900777888)") {
		t.Fatalf("wire-observed UA not returned by resolveOfficialCloudCodeUserAgent: %q", liveUA)
	}
}
