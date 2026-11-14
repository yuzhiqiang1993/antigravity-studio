package service

import (
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestUpdateCloudCodeHostVersionOnlyAdvancesAppVersion(t *testing.T) {
	original := network.CloudCodeHostVersion()
	t.Cleanup(func() { network.SetCloudCodeHostVersion(original) })
	if !network.SetCloudCodeHostVersion("2.28.0") {
		t.Fatal("failed to set baseline")
	}

	for _, tt := range []struct {
		host, version string
		wantChanged   bool
		wantVersion   string
	}{
		{"ide", "9.0.0", false, "2.28.0"},
		{"app", "2.27.9", false, "2.28.0"},
		{"app", "invalid", false, "2.28.0"},
		{"app", "999invalid", false, "2.28.0"},
		{"app", "2.29.0", true, "2.29.0"},
		{"app", "2.28.5", false, "2.29.0"},
	} {
		if changed := updateCloudCodeHostVersion(tt.host, tt.version); changed != tt.wantChanged {
			t.Fatalf("update(%q, %q) changed=%v, want %v", tt.host, tt.version, changed, tt.wantChanged)
		}
		if got := network.CloudCodeHostVersion(); got != tt.wantVersion {
			t.Fatalf("update(%q, %q) version=%q, want %q", tt.host, tt.version, got, tt.wantVersion)
		}
	}
}

func TestOfficialCatalogHostResolutionAndRequestUA(t *testing.T) {
	origProfiles := network.HostBuildProfileSnapshot()
	t.Cleanup(func() {
		network.ResetCloudCodeHostProfilesForTest()
		for hostKey, p := range origProfiles {
			network.AdvanceHostBuildProfile(hostKey, p.Subclient, p.Version, p.BuildCL)
		}
	})
	network.ResetCloudCodeHostProfilesForTest()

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
	svc.updateObservedHosts(multiRunning)
	network.ObserveCloudCodeUserAgentForHost("app", "antigravity/hub/2.32.1 (aidev_client; cl=900111222)")
	network.ObserveCloudCodeUserAgentForHost("cli", "antigravity/cli/1.5.9 (aidev_client; cl=900333444)")

	if err := svc.SetOfficialCatalogHost("cli"); err != nil {
		t.Fatalf("SetOfficialCatalogHost(cli): %v", err)
	}
	if got := svc.effectiveOfficialCatalogHost(); got != model.HostTypeCLI {
		t.Fatalf("manual host = %q, want cli", got)
	}
	if ua := svc.resolveOfficialCloudCodeUserAgent(); !strings.Contains(ua, "antigravity/cli/1.5.9 ") || !strings.Contains(ua, "; cl=900333444)") {
		t.Fatalf("manual CLI UA = %q", ua)
	}

	// 切回自动后应立即切到优先级最高的运行中 App
	if err := svc.SetOfficialCatalogHost("auto"); err != nil {
		t.Fatalf("SetOfficialCatalogHost(auto): %v", err)
	}
	if ua := svc.resolveOfficialCloudCodeUserAgent(); !strings.Contains(ua, "antigravity/hub/2.32.1 ") || !strings.Contains(ua, "; cl=900111222)") {
		t.Fatalf("auto App UA = %q", ua)
	}
}
