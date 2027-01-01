package network

import (
	"encoding/json"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestRuntimeCloudCodeHostVersion(t *testing.T) {
	h := newHostProfiles()

	if !h.SetCloudCodeHostVersion("2.30.0") {
		t.Fatal("valid version rejected")
	}
	if got := h.UserAgent(); !strings.HasPrefix(got, "antigravity/hub/2.30.0 ") {
		t.Fatalf("dynamic UA = %q", got)
	}
	for _, valid := range []string{"1.3", "2.30.0", "2.34.0.1", "2.34.0-insider", "2.31.0-rc.1"} {
		if !h.SetCloudCodeHostVersion(valid) {
			t.Fatalf("valid version rejected: %q", valid)
		}
	}
	h.SetCloudCodeHostVersion("2.30.0")
	for _, invalid := range []string{"", "2.31.0\r\nX-Evil: yes", "2.31.0/comment", "999invalid", "3.foo", "2.31.0-", "2.31.0--rc", "2.31.0-rc..1", "1", "1.2.3.4.5"} {
		if h.SetCloudCodeHostVersion(invalid) {
			t.Fatalf("unsafe version accepted: %q", invalid)
		}
	}
	if got := h.CloudCodeHostVersion(); got != "2.30.0" {
		t.Fatalf("invalid update changed version to %q", got)
	}
}

func TestAdvanceCloudCodeHostVersionIsConcurrentAndMonotonic(t *testing.T) {
	h := newHostProfiles()
	if !h.SetCloudCodeHostVersion("2.28.0") {
		t.Fatal("failed to set baseline")
	}

	versions := []string{"2.29.0", "2.31.0", "2.30.5", "2.28.9", "999invalid"}
	var wg sync.WaitGroup
	for _, version := range versions {
		wg.Go(func() {
			h.AdvanceHostBuildProfile(model.HostTypeApp, DefaultCloudCodeHostSubclient, version, "")
		})
	}
	wg.Wait()
	if got := h.CloudCodeHostVersion(); got != "2.31.0" {
		t.Fatalf("concurrent advance ended at %q", got)
	}
}

func TestCloudCodeUserAgent(t *testing.T) {
	details := " (aidev_client; os_type=" + runtime.GOOS + "; arch=" + runtime.GOARCH + ")"
	for _, tt := range []struct {
		name, version, subclient, product string
	}{
		{"app", "2.25.0", "hub", "antigravity/hub/2.25.0"},
		{"ide", "1.107.0", "", "antigravity/1.107.0"},
		{"unknown", "", "", "antigravity"},
		{"unknown app", "", "hub", "antigravity/hub"},
		{"trimmed", " 2.25.0 \r\n", " hub\n", "antigravity/hub/2.25.0"},
		{"header injection", "2.25.0\r\nX-Evil: yes", "hub\r\nX-Other: yes", "antigravity/hub/2.25.0"},
		{"invalid delimiters", "2.25.0;cl=123", "hub/comment", "antigravity"},
		{"control bytes", "\x002.25.0", "", "antigravity"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := CloudCodeUserAgent(tt.version, tt.subclient)
			if want := tt.product + details; got != want {
				t.Fatalf("UA = %q, want %q", got, want)
			}
			if strings.ContainsAny(got, "\r\n\x00") || strings.Contains(got, "cl=") {
				t.Fatalf("unsafe or fabricated UA: %q", got)
			}
		})
	}
}

func TestBuildFetchAvailableModelsRequestBody(t *testing.T) {
	raw := BuildFetchAvailableModelsRequestBody(" proj-1 ")
	var payload map[string]string
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload["project"] != "proj-1" || len(payload) != 1 {
		t.Fatalf("payload = %s, want strictly {\"project\":\"proj-1\"}", raw)
	}

	rawEmpty := BuildFetchAvailableModelsRequestBody("")
	var emptyPayload map[string]*string
	if err := json.Unmarshal([]byte(rawEmpty), &emptyPayload); err != nil {
		t.Fatalf("unmarshal empty payload: %v", err)
	}
	if proj, ok := emptyPayload["project"]; !ok || proj == nil || *proj != "" || len(emptyPayload) != 1 {
		t.Fatalf("empty project payload mismatch: %s", rawEmpty)
	}
}

func TestObserveCloudCodeUserAgentAndBuildCL(t *testing.T) {
	h := newHostProfiles()

	if !h.SetCloudCodeHostVersion("2.28.0") {
		t.Fatal("reset version failed")
	}

	// 旧版非 hub/cli UA（如 google-api-nodejs-client）不得污染构建 CL
	if _, _, changed := h.ObserveCloudCodeUserAgentForHost("", "antigravity/2.7.0 darwin/arm64 google-api-nodejs-client/10.3.0"); changed {
		t.Fatal("legacy non-hub UA unexpectedly changed host build state")
	}

	// 观测到正式 hub UA 携带 version + cl，应同步推进默认 UA
	_, prof, changed := h.ObserveCloudCodeUserAgentForHost("", "antigravity/hub/2.32.1 (aidev_client; os_type=darwin; arch=arm64; cl=900123456)")
	if !changed || prof.Version != "2.32.1" || prof.BuildCL != "900123456" {
		t.Fatalf("ObserveCloudCodeUserAgentForHost = (%+v, %v), want (2.32.1, 900123456, true)", prof, changed)
	}
	h.SetCloudCodeHostVersion("2.32.1") // 同版本的无 CL 更新保留真实构建记录。
	if ua := h.UserAgent(); !strings.Contains(ua, "antigravity/hub/2.32.1 ") || !strings.Contains(ua, "; cl=900123456)") {
		t.Fatalf("DefaultCloudCodeHostUserAgent = %q", ua)
	}

	// 同版本更高 CL 应单调前移，低 CL 应忽略
	if _, _, changed := h.ObserveCloudCodeUserAgentForHost("", "antigravity/hub/2.32.1 (aidev_client; cl=900100000)"); changed {
		t.Fatal("older CL should not overwrite newer CL")
	}
	if _, prof, changed := h.ObserveCloudCodeUserAgentForHost("", "antigravity/hub/2.32.1 (aidev_client; cl=900200000)"); !changed || prof.Version != "2.32.1" || prof.BuildCL != "900200000" {
		t.Fatalf("newer CL update = (%+v, %v)", prof, changed)
	}

	// CLI（antigravity/cli/...）应独立抽取 version + cl，不得与 App 版本冲突，且不得被无 CL 本地探测覆盖
	_, cliProfObs, cliChanged := h.ObserveCloudCodeUserAgentForHost("", "antigravity/cli/1.5.9 (aidev_client; os_type=darwin; arch=arm64; cl=900333444)")
	if !cliChanged || cliProfObs.Version != "1.5.9" || cliProfObs.BuildCL != "900333444" {
		t.Fatalf("h.ObserveCloudCodeUserAgentForHost(CLI) = (%+v, %v), want (1.5.9, 900333444, true)", cliProfObs, cliChanged)
	}
	// 同版本无 CL 的本地探测不得覆盖已观测到的 wire CL
	if _, seeded := h.AdvanceHostBuildProfile("cli", "", "1.5.9", ""); seeded {
		t.Fatal("same-version local probe without CL must not drop wire-observed CLI CL")
	}
	if gotCLI := h.CloudCodeUserAgentForHost("cli", "1.5.9"); !strings.Contains(gotCLI, "antigravity/cli/1.5.9 ") || !strings.Contains(gotCLI, "; cl=900333444)") {
		t.Fatalf("h.CloudCodeUserAgentForHost(cli) = %q", gotCLI)
	}
	// 本机安装更高 CLI 版本后，应推进真实版本并清空旧版本的 CL，绝不把 1.5.9 的 CL 混搭到 1.6.0
	if cliProf, seeded := h.AdvanceHostBuildProfile("cli", "", "1.6.0", ""); !seeded || cliProf.Version != "1.6.0" || cliProf.BuildCL != "" {
		t.Fatalf("higher local CLI version should clear stale CL, got %+v seeded=%v", cliProf, seeded)
	}
	if gotCLIUp := h.CloudCodeUserAgentForHost("cli", "1.6.0"); !strings.HasPrefix(gotCLIUp, "antigravity/cli/1.6.0 ") || strings.Contains(gotCLIUp, "cl=") {
		t.Fatalf("upgraded CLI UA must not carry stale CL = %q", gotCLIUp)
	}
	if gotApp := h.CloudCodeUserAgentForHost("app", ""); !strings.Contains(gotApp, "antigravity/hub/2.32.1 ") || !strings.Contains(gotApp, "; cl=900200000)") {
		t.Fatalf("h.CloudCodeUserAgentForHost(app) corrupted by CLI = %q", gotApp)
	}

	// VS Code 扩展 / IDE 宿主观测 hub 流量后使用自身构建档案
	if key, _, extChanged := h.ObserveCloudCodeUserAgentForHost("vscode", "antigravity/hub/2.32.0 (aidev_client; cl=900444555)"); !extChanged || key != "extension" {
		t.Fatalf("h.ObserveCloudCodeUserAgentForHost(vscode) = (%q, %v)", key, extChanged)
	}
	if gotExt := h.CloudCodeUserAgentForHost("extension", "2.32.0"); !strings.Contains(gotExt, "antigravity/hub/2.32.0 ") || !strings.Contains(gotExt, "; cl=900444555)") {
		t.Fatalf("h.CloudCodeUserAgentForHost(extension) = %q", gotExt)
	}
	for _, detected := range []string{"2.34.0", "1.12.0"} {
		if got := h.CloudCodeUserAgentForHost("extension", detected); got != CloudCodeUserAgent(detected, "") {
			t.Fatalf("version mismatch (installed %s) retained historical identity: %q", detected, got)
		}
	}
	if got := h.CloudCodeUserAgentForHost("extension", "not-a-version"); got != "" {
		t.Fatalf("invalid detection fell back to cache: %q", got)
	}

	// 任意更高版本升级都清空旧 CL；旧版本流量也不得回填高版本的 CL
	if _, changed := h.AdvanceHostBuildProfile(model.HostTypeApp, DefaultCloudCodeHostSubclient, "2.32.2", ""); !changed {
		t.Fatal("h.AdvanceHostBuildProfile(2.32.2) failed")
	}
	if _, curCL := h.CloudCodeHostBuild(); curCL != "" {
		t.Fatalf("version bump kept stale CL: %q", curCL)
	}
	if _, changed := h.AdvanceHostBuildProfile(model.HostTypeApp, DefaultCloudCodeHostSubclient, "2.33.0", ""); !changed {
		t.Fatal("h.AdvanceHostBuildProfile(2.33.0) failed")
	}
	if _, curCL := h.CloudCodeHostBuild(); curCL != "" {
		t.Fatalf("minor bump without CL kept stale CL: %q", curCL)
	}
	h.AdvanceHostBuildProfile(model.HostTypeApp, DefaultCloudCodeHostSubclient, "2.33.1", "")
	if _, _, changed := h.ObserveCloudCodeUserAgentForHost("", "antigravity/hub/2.33.0 (aidev_client; cl=910000001)"); changed {
		t.Fatalf("older version wire CL must not be adopted by newer version")
	}
}

func TestStrictUserAgentRejectsUninstalledHost(t *testing.T) {
	h := newHostProfiles()

	if ua, err := ResolveCloudCodeUserAgentStrict(h.UserAgent); err != ErrCloudCodeUserAgentUnavailable || ua != "" {
		t.Fatalf("expected ErrCloudCodeUserAgentUnavailable without host, got ua=%q err=%v", ua, err)
	}
	if got := h.UserAgent(); got != "" {
		t.Fatalf("DefaultCloudCodeHostUserAgent without host = %q, want empty", got)
	}
	if got := h.CloudCodeUserAgentForHost("cli", ""); got != "" {
		t.Fatalf("h.CloudCodeUserAgentForHost(cli, empty) = %q, want empty", got)
	}

	// 仅存在 CLI 构建时必须发出 antigravity/cli/... 而非伪造 hub
	h.AdvanceHostBuildProfile("cli", "cli", "1.5.14", "")
	ua, err := ResolveCloudCodeUserAgentStrict(h.UserAgent)
	if err != nil || !strings.HasPrefix(ua, "antigravity/cli/1.5.14 ") {
		t.Fatalf("CLI-only ResolveCloudCodeUserAgentStrict = (%q, %v)", ua, err)
	}
}

func TestFallbackCacheAndWireObservationAcrossNonDefaultHosts(t *testing.T) {
	h := newHostProfiles()

	allUninstalled := []model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: false},
		{Type: model.HostTypeCLI, IsInstalled: false},
		{Type: model.HostTypeExtension, IsInstalled: false},
		{Type: model.HostTypeIDE, IsInstalled: false},
	}

	// 1. 全机默认路径均未探测到时，仍允许加载历史构建缓存并生效
	h.SetInstalledCloudCodeHosts(allUninstalled)
	if !h.AdvanceCloudCodeHostBuild("2.34.0-insider", "900111222") {
		t.Fatal("historical cache blocked when all hosts uninstalled")
	}
	ua, err := ResolveCloudCodeUserAgentStrict(h.UserAgent)
	if err != nil || !strings.Contains(ua, "antigravity/hub/2.34.0-insider ") || !strings.Contains(ua, "; cl=900111222)") {
		t.Fatalf("expected historical cache fallback, got (%q, %v)", ua, err)
	}

	// 2. 其他宿主已安装时，不拿未安装宿主的历史缓存顶替；但便携端实时代理观测必须生效
	h = newHostProfiles()
	h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: true, Version: "2.34.0"},
		{Type: model.HostTypeCLI, IsInstalled: false},
	})
	h.AdvanceHostBuildProfile("cli", "cli", "1.5.0", "800111")
	if got := h.CloudCodeUserAgentForHost("cli", ""); got != "" {
		t.Fatalf("stale disk cache should not activate uninstalled CLI when App is installed: %q", got)
	}
	if _, _, changed := h.ObserveCloudCodeUserAgentForHost("cli", "antigravity/cli/1.6.2 (aidev_client; cl=900222333)"); !changed {
		t.Fatal("live proxy observation blocked for non-default CLI path")
	}
	if got := h.CloudCodeUserAgentForHost("cli", ""); !strings.Contains(got, "antigravity/cli/1.6.2 ") || !strings.Contains(got, "; cl=900222333)") {
		t.Fatalf("wire-observed portable CLI UA not effective: %q", got)
	}
	// 周期性宿主快照仍报告 CLI 未在默认路径安装时，不得洗掉实时观测
	h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: true, Version: "2.34.0"},
		{Type: model.HostTypeCLI, IsInstalled: false},
	})
	if got := h.CloudCodeUserAgentForHost("cli", ""); !strings.Contains(got, "antigravity/cli/1.6.2 ") {
		t.Fatalf("repeated uninstalled probe wiped wire-observed CLI UA: %q", got)
	}

	// 3. 已安装但磁盘版本号无法识别（如 unknown）时，允许实时代理流量自学习；卸载后清理
	h = newHostProfiles()
	h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{
		{Type: model.HostTypeExtension, IsInstalled: true, Version: "unknown"},
	})
	if _, _, changed := h.ObserveCloudCodeUserAgentForHost("extension", "antigravity/hub/2.35.0 (aidev_client; cl=900444555)"); !changed {
		t.Fatal("live proxy observation blocked when installed version is unknown")
	}
	if got := h.CloudCodeUserAgentForHost("extension", ""); !strings.Contains(got, "antigravity/hub/2.35.0 ") || !strings.Contains(got, "; cl=900444555)") {
		t.Fatalf("wire-observed extension UA not effective: %q", got)
	}
	h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{
		{Type: model.HostTypeExtension, IsInstalled: false},
	})
	if got := h.CloudCodeUserAgentForHost("extension", ""); got != "" {
		t.Fatalf("uninstalled host retained wire-observed UA: %q", got)
	}
}

func TestCloudCodeEnvBaseURLAndParseProjectID(t *testing.T) {
	t.Setenv(EnvCloudCodeURL, "  https://proxy.example.com/  ")
	if got := CloudCodeEnvBaseURL(); got != "https://proxy.example.com" {
		t.Fatalf("CloudCodeEnvBaseURL() = %q, want https://proxy.example.com", got)
	}
	t.Setenv(EnvCloudCodeURL, "   ")
	if got := CloudCodeEnvBaseURL(); got != "" {
		t.Fatalf("CloudCodeEnvBaseURL() empty = %q", got)
	}

	cases := []struct {
		name string
		body string
		want string
	}{
		{"top string", `{"cloudaicompanionProject":" proj-top "}`, "proj-top"},
		{"top object", `{"cloudaicompanionProject":{"id":" proj-obj "}}`, "proj-obj"},
		{"wrapped string", `{"response":{"cloudaicompanionProject":"proj-wrap"}}`, "proj-wrap"},
		{"wrapped object", `{"response":{"cloudaicompanionProject":{"id":"proj-wrap-obj"}}}`, "proj-wrap-obj"},
		{"unexpected response type", `{"response":"ignored","cloudaicompanionProject":"proj-fallback"}`, "proj-fallback"},
		{"empty", `{"cloudaicompanionProject":"   "}`, ""},
		{"invalid json", `{invalid`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseCloudCodeProjectID([]byte(tc.body)); got != tc.want {
				t.Fatalf("ParseCloudCodeProjectID(%s) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}

// CloudCodeHostVersion 返回本夹具用于官方请求的宿主版本。
func (h *HostProfiles) CloudCodeHostVersion() string {
	version, _ := h.CloudCodeHostBuild()
	return version
}

// CloudCodeHostBuild 返回本夹具用于官方请求的宿主版本与构建 CL。
func (h *HostProfiles) CloudCodeHostBuild() (version, buildCL string) {
	p := h.effectiveHostProfile(model.HostTypeApp, "")
	return p.Version, p.BuildCL
}

// SetCloudCodeHostVersion 更新本夹具使用的宿主版本。
// 接受 2~4 段数字版本号及可选合法预发布后缀。
func (h *HostProfiles) SetCloudCodeHostVersion(version string) bool {
	version = strings.TrimSpace(version)
	if _, ok := parseCloudCodeHostVersion(version); !ok {
		return false
	}
	h.mu.Lock()
	if h.profiles[model.HostTypeApp].Version != version {
		h.profiles[model.HostTypeApp] = CloudCodeHostBuildProfile{
			Subclient: DefaultCloudCodeHostSubclient, Version: version,
		}
		delete(h.observed, model.HostTypeApp)
	}
	h.mu.Unlock()
	return true
}

func TestEditorBuildFollowsObservedClient(t *testing.T) {
	for _, tc := range []struct{ host, sub, version string }{
		{"ide", "ide", "2.10.0"}, {"ide", "", "2.10.0"},
		{"extension", "vscode", "1.14.0"}, {"vscode", "extension", "1.14.0"}, {"extension", "", "1.14.0"},
	} {
		t.Run(tc.host+"/"+tc.sub, func(t *testing.T) {
			h := newHostProfiles()
			h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{{Type: tc.host, IsInstalled: true, Version: tc.version}})
			ua := CloudCodeUserAgentWithBuild(tc.version, tc.sub, "45123")
			if _, ok := h.CanAdvanceOfficialHostUserAgent(ua); !ok {
				t.Fatal("忽略了编辑器构建信息")
			}
			key, p, changed := h.ObserveCloudCodeUserAgentForHost(tc.host, ua)
			if !changed || key != model.NormalizeOfficialCatalogHostType(tc.host) || p.BuildCL != "45123" || h.CloudCodeUserAgentForHost(tc.host, tc.version) != ua {
				t.Fatal(key, p, changed)
			}
			if _, _, changed := h.ObserveCloudCodeUserAgentForHost("app", ua); changed {
				t.Fatal("编辑器构建污染了 App")
			}
			if _, _, changed := h.ObserveCloudCodeUserAgentForHost(tc.host, CloudCodeUserAgentWithBuild("1.0.0", tc.sub, "99999")); changed {
				t.Fatal("不同版本的构建号混入当前版本")
			}
		})
	}
	for _, ua := range []string{
		"antigravity/ide/2.10.0 google-api-nodejs-client/10.3.0",
		"antigravity/1.14.0 (unrelated; cl=123)", "antigravity/other/1.0.0 (aidev_client; cl=123)",
		"antigravity/ide/2.10.0 (aidev_client; cl=123)\r\nX-Invalid: yes",
	} {
		if _, ok := newHostProfiles().CanAdvanceOfficialHostUserAgent(ua); ok {
			t.Errorf("意外采用 %q", ua)
		}
	}
}

func TestLocalBinaryBuildAndWireMerge(t *testing.T) {
	h := newHostProfiles()
	// 模拟冷启动：未运行任何宿主，但从本地二进制提取到了四宿主的真实 BuildCL 与编辑器共享 Hub 版本。
	h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{
		{
			Type: model.HostTypeApp, IsInstalled: true, Version: "2.43.1",
			CloudCodeBuild: model.HostCloudCodeBuild{Subclient: "hub", Version: "2.43.1", BuildCL: "1051944599"},
		},
		{
			Type: model.HostTypeCLI, IsInstalled: true, Version: "1.6.7",
			CloudCodeBuild: model.HostCloudCodeBuild{Subclient: "cli", Version: "1.6.7", BuildCL: "1055525670"},
		},
		{
			Type: model.HostTypeIDE, IsInstalled: true, Version: "2.10.0",
			CloudCodeBuild: model.HostCloudCodeBuild{Subclient: "hub", Version: "2.43.0", BuildCL: "1055525670"},
		},
		{
			Type: model.HostTypeExtension, IsInstalled: true, Version: "1.14.0",
			CloudCodeBuild: model.HostCloudCodeBuild{Subclient: "hub", Version: "2.43.0", BuildCL: "1055525670"},
		},
	})

	if got := h.HostBuild("app"); got != (CloudCodeHostBuildProfile{Subclient: "hub", Version: "2.43.1", BuildCL: "1051944599"}) {
		t.Fatalf("app HostBuild = %+v", got)
	}
	if got := h.HostBuild("cli"); got != (CloudCodeHostBuildProfile{Subclient: "cli", Version: "1.6.7", BuildCL: "1055525670"}) {
		t.Fatalf("cli HostBuild = %+v", got)
	}
	wantHub := CloudCodeHostBuildProfile{Subclient: "hub", Version: "2.43.0", BuildCL: "1055525670"}
	if got := h.HostBuild("ide"); got != wantHub {
		t.Fatalf("ide HostBuild = %+v, want %+v", got, wantHub)
	}
	if got := h.CloudCodeUserAgentForHost("ide", "2.10.0"); got != CloudCodeUserAgentWithBuild("2.43.0", "hub", "1055525670") {
		t.Fatalf("ide UA = %q", got)
	}
	if got := h.CloudCodeUserAgentForHost("cli", "1.6.7"); got != CloudCodeUserAgentWithBuild("1.6.7", "cli", "1055525670") {
		t.Fatalf("cli UA = %q", got)
	}

	// 旧缓存恢复的低版本 Hub (2.33.0) 不得压过本地提取的 2.43.0。
	if !h.RestoreEditorHub("ide", "2.10.0", "hub", "2.33.0", "1025641825") {
		t.Fatal("RestoreEditorHub should record matching installed version when hub slot is empty")
	}
	if got := h.HostBuild("ide"); got != wantHub {
		t.Fatalf("older restored hub overrode newer local binary build: %+v", got)
	}

	// 同版本同 CL 的运行期 wire 观测不应重复报告有效构建变更。
	sameUA := CloudCodeUserAgentWithBuild("2.43.0", "hub", "1055525670")
	if _, _, changed := h.ObserveEditorHub("ide", sameUA); changed {
		t.Fatal("identical wire hub build should not report effective change")
	}

	// 运行期 wire 观测到更高版本 Hub (2.44.0) 应胜过本地 2.43.0 并报告变更。
	newerUA := CloudCodeUserAgentWithBuild("2.44.0", "hub", "1060000000")
	build, instVer, changed := h.ObserveEditorHub("ide", newerUA)
	if !changed || instVer != "2.10.0" || build.Version != "2.44.0" || build.BuildCL != "1060000000" {
		t.Fatalf("ObserveEditorHub newer = (%+v, %q, %v)", build, instVer, changed)
	}
	if got := h.HostBuild("ide"); got != (CloudCodeHostBuildProfile{Subclient: "hub", Version: "2.44.0", BuildCL: "1060000000"}) {
		t.Fatalf("newer wire hub did not win: %+v", got)
	}

	// 非法/跨宿主伪造的本地构建应被 sanitizeLocalHostBuild 忽略。
	h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{
		{
			Type: model.HostTypeCLI, IsInstalled: true, Version: "1.6.7",
			CloudCodeBuild: model.HostCloudCodeBuild{Subclient: "hub", Version: "2.43.0", BuildCL: "1055525670"},
		},
	})
	if got := h.HostBuild("cli"); got != (CloudCodeHostBuildProfile{Subclient: "cli", Version: "1.6.7"}) {
		t.Fatalf("CLI unexpectedly accepted mismatched hub build: %+v", got)
	}
}
