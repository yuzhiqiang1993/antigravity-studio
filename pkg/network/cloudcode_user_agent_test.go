package network

import (
	"encoding/json"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestRuntimeCloudCodeHostVersion(t *testing.T) {
	original := CloudCodeHostVersion()
	t.Cleanup(func() { SetCloudCodeHostVersion(original) })

	if !SetCloudCodeHostVersion("2.30.0") {
		t.Fatal("valid version rejected")
	}
	if got := DefaultCloudCodeHostUserAgent(); !strings.HasPrefix(got, "antigravity/hub/2.30.0 ") {
		t.Fatalf("dynamic UA = %q", got)
	}
	for _, invalid := range []string{"", "2.31.0\r\nX-Evil: yes", "2.31.0/comment", "999invalid", "3.foo", "2.31.0-rc.1"} {
		if SetCloudCodeHostVersion(invalid) {
			t.Fatalf("unsafe version accepted: %q", invalid)
		}
	}
	if got := CloudCodeHostVersion(); got != "2.30.0" {
		t.Fatalf("invalid update changed version to %q", got)
	}
}

func TestAdvanceCloudCodeHostVersionIsConcurrentAndMonotonic(t *testing.T) {
	original := CloudCodeHostVersion()
	t.Cleanup(func() { SetCloudCodeHostVersion(original) })
	if !SetCloudCodeHostVersion("2.28.0") {
		t.Fatal("failed to set baseline")
	}

	versions := []string{"2.29.0", "2.31.0", "2.30.5", "2.28.9", "999invalid"}
	var wg sync.WaitGroup
	for _, version := range versions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			AdvanceCloudCodeHostVersion(version)
		}()
	}
	wg.Wait()
	if got := CloudCodeHostVersion(); got != "2.31.0" {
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
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload["project"] != "proj-1" || len(payload) != 1 {
		t.Fatalf("payload = %s, want strictly {\"project\":\"proj-1\"}", raw)
	}

	rawEmpty := BuildFetchAvailableModelsRequestBody("")
	var emptyPayload map[string]any
	if err := json.Unmarshal([]byte(rawEmpty), &emptyPayload); err != nil {
		t.Fatalf("unmarshal empty payload: %v", err)
	}
	if proj, ok := emptyPayload["project"].(string); !ok || proj != "" || len(emptyPayload) != 1 {
		t.Fatalf("empty project payload mismatch: %s", rawEmpty)
	}
}

func TestObserveCloudCodeUserAgentAndBuildCL(t *testing.T) {
	origProfiles := HostBuildProfileSnapshot()
	t.Cleanup(func() {
		ResetCloudCodeHostProfilesForTest()
		for hostKey, p := range origProfiles {
			AdvanceHostBuildProfile(hostKey, p.Subclient, p.Version, p.BuildCL)
		}
	})
	ResetCloudCodeHostProfilesForTest()

	if !SetCloudCodeHostVersion("2.28.0") {
		t.Fatal("reset version failed")
	}

	// 旧版非 hub/cli UA（如 google-api-nodejs-client）不得污染构建 CL
	if _, _, changed := ObserveCloudCodeUserAgent("antigravity/2.7.0 darwin/arm64 google-api-nodejs-client/10.3.0"); changed {
		t.Fatal("legacy non-hub UA unexpectedly changed host build state")
	}

	// 观测到正式 hub UA 携带 version + cl，应同步推进默认 UA
	ver, cl, changed := ObserveCloudCodeUserAgent("antigravity/hub/2.32.1 (aidev_client; os_type=darwin; arch=arm64; cl=900123456)")
	if !changed || ver != "2.32.1" || cl != "900123456" {
		t.Fatalf("ObserveCloudCodeUserAgent = (%q, %q, %v), want (2.32.1, 900123456, true)", ver, cl, changed)
	}
	if ua := DefaultCloudCodeHostUserAgent(); !strings.Contains(ua, "antigravity/hub/2.32.1 ") || !strings.Contains(ua, "; cl=900123456)") {
		t.Fatalf("DefaultCloudCodeHostUserAgent = %q", ua)
	}

	// 同版本更高 CL 应单调前移，低 CL 应忽略
	if _, _, changed := ObserveCloudCodeUserAgent("antigravity/hub/2.32.1 (aidev_client; cl=900100000)"); changed {
		t.Fatal("older CL should not overwrite newer CL")
	}
	if ver, cl, changed := ObserveCloudCodeUserAgent("antigravity/hub/2.32.1 (aidev_client; cl=900200000)"); !changed || ver != "2.32.1" || cl != "900200000" {
		t.Fatalf("newer CL update = (%q, %q, %v)", ver, cl, changed)
	}

	// CLI（antigravity/cli/...）应独立抽取 version + cl，不得与 App 版本冲突，且不得被无 CL 本地探测覆盖
	cliVer, cliCL, cliChanged := ObserveCloudCodeUserAgent("antigravity/cli/1.5.9 (aidev_client; os_type=darwin; arch=arm64; cl=900333444)")
	if !cliChanged || cliVer != "1.5.9" || cliCL != "900333444" {
		t.Fatalf("ObserveCloudCodeUserAgent(CLI) = (%q, %q, %v), want (1.5.9, 900333444, true)", cliVer, cliCL, cliChanged)
	}
	if _, seeded := AdvanceHostBuildProfile("cli", "", "1.6.0", ""); seeded {
		t.Fatal("local version without CL must not overwrite wire-observed CLI profile")
	}
	if gotCLI := CloudCodeUserAgentForHost("cli", "1.5.9"); !strings.Contains(gotCLI, "antigravity/cli/1.5.9 ") || !strings.Contains(gotCLI, "; cl=900333444)") {
		t.Fatalf("CloudCodeUserAgentForHost(cli) = %q", gotCLI)
	}
	if gotApp := CloudCodeUserAgentForHost("app", ""); !strings.Contains(gotApp, "antigravity/hub/2.32.1 ") || !strings.Contains(gotApp, "; cl=900200000)") {
		t.Fatalf("CloudCodeUserAgentForHost(app) corrupted by CLI = %q", gotApp)
	}

	// VS Code 扩展 / IDE 宿主观测 hub 流量后使用自身构建档案
	if key, _, extChanged := ObserveCloudCodeUserAgentForHost("vscode", "antigravity/hub/2.32.0 (aidev_client; cl=900444555)"); !extChanged || key != "extension" {
		t.Fatalf("ObserveCloudCodeUserAgentForHost(vscode) = (%q, %v)", key, extChanged)
	}
	if gotExt := CloudCodeUserAgentForHost("extension", "1.12.0"); !strings.Contains(gotExt, "antigravity/hub/2.32.0 ") || !strings.Contains(gotExt, "; cl=900444555)") {
		t.Fatalf("CloudCodeUserAgentForHost(extension) = %q", gotExt)
	}

	// 同主次版本微调（2.32.1 -> 2.32.2）保留已知 CL，跨主次版本（2.33.0）无 CL 时清空旧 CL
	if !AdvanceCloudCodeHostVersion("2.32.2") {
		t.Fatal("AdvanceCloudCodeHostVersion(2.32.2) failed")
	}
	if _, curCL := CloudCodeHostBuild(); curCL != "900200000" {
		t.Fatalf("patch bump dropped CL: %q", curCL)
	}
	if !AdvanceCloudCodeHostVersion("2.33.0") {
		t.Fatal("AdvanceCloudCodeHostVersion(2.33.0) failed")
	}
	if _, curCL := CloudCodeHostBuild(); curCL != "" {
		t.Fatalf("minor bump without CL kept stale CL: %q", curCL)
	}
	// 当版本已升到 2.33.1 但尚无 CL 时，同主次系列 2.33.0 的 CL 可临时补位
	AdvanceCloudCodeHostVersion("2.33.1")
	if ver, cl, changed := ObserveCloudCodeUserAgent("antigravity/hub/2.33.0 (aidev_client; cl=910000001)"); !changed || ver != "2.33.1" || cl != "910000001" {
		t.Fatalf("same-minor CL adoption = (%q, %q, %v)", ver, cl, changed)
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
