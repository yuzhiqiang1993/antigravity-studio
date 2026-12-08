package host

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestMergeHostNoProxyPreservesLoopbackAndCustomEntries(t *testing.T) {
	got := mergeHostNoProxy([]string{
		"PATH=/usr/bin",
		"NO_PROXY=127.0.0.1, corp.internal , LOCALHOST",
		"no_proxy=.example.com, ::1, *.LOCAL",
	})
	want := "localhost,127.0.0.1,::1,*.local,corp.internal,.example.com"
	if got != want {
		t.Fatalf("mergeHostNoProxy() = %q, want %q", got, want)
	}
}

func TestBuildHostLaunchProxyEnvAndSanitization(t *testing.T) {
	inherited := []string{
		"A=1",
		"HTTP_PROXY=http://stale:9999",
		"https_proxy=http://stale:9999",
		"NO_PROXY=corp.internal",
		"ELECTRON_RUN_AS_NODE=1",
	}

	winPairs := buildHostLaunchProxyEnv("windows", inherited, "http://127.0.0.1:8001", "http://127.0.0.1:8002")
	wantWin := []envPair{
		{key: "HTTP_PROXY", value: "http://127.0.0.1:8001"},
		{key: "HTTPS_PROXY", value: "http://127.0.0.1:8002"},
		{key: "NO_PROXY", value: "localhost,127.0.0.1,::1,*.local,corp.internal"},
	}
	if !reflect.DeepEqual(winPairs, wantWin) {
		t.Fatalf("windows proxy env = %+v, want %+v", winPairs, wantWin)
	}

	httpsOnlyWin := buildHostLaunchProxyEnv("windows", inherited, "", "http://127.0.0.1:10809")
	wantHTTPSOnly := []envPair{
		{key: "HTTPS_PROXY", value: "http://127.0.0.1:10809"},
		{key: "NO_PROXY", value: "localhost,127.0.0.1,::1,*.local,corp.internal"},
	}
	if !reflect.DeepEqual(httpsOnlyWin, wantHTTPSOnly) {
		t.Fatalf("https-only proxy env = %+v, want %+v", httpsOnlyWin, wantHTTPSOnly)
	}

	unixPairs := buildHostLaunchProxyEnv("darwin", inherited, "http://127.0.0.1:7890", "http://127.0.0.1:7890")
	if len(unixPairs) != 6 {
		t.Fatalf("expected 6 unix proxy env pairs, got %d: %+v", len(unixPairs), unixPairs)
	}

	sanitized := sanitizedHostLaunchEnvWithExtra(inherited, "http://127.0.0.1:8321", unixPairs)
	for _, entry := range sanitized {
		if strings.Contains(entry, "stale:9999") || strings.HasPrefix(entry, "ELECTRON_") {
			t.Fatalf("stale or blocked env leaked into sanitized env: %q", entry)
		}
	}
	wantTail := []string{
		"A=1",
		"CLOUD_CODE_URL=http://127.0.0.1:8321",
		"HTTP_PROXY=http://127.0.0.1:7890",
		"HTTPS_PROXY=http://127.0.0.1:7890",
		"NO_PROXY=localhost,127.0.0.1,::1,*.local,corp.internal",
		"http_proxy=http://127.0.0.1:7890",
		"https_proxy=http://127.0.0.1:7890",
		"no_proxy=localhost,127.0.0.1,::1,*.local,corp.internal",
	}
	if !reflect.DeepEqual(sanitized, wantTail) {
		t.Fatalf("sanitizedHostLaunchEnvWithExtra() = %#v, want %#v", sanitized, wantTail)
	}

	openArgs := buildDarwinOpenArgs("/Applications/Antigravity.app", "http://127.0.0.1:8321", unixPairs, []string{"--remote-debugging-port=0"})
	wantOpenArgs := []string{
		"-n",
		"--env", "CLOUD_CODE_URL=http://127.0.0.1:8321",
		"--env", "HTTP_PROXY=http://127.0.0.1:7890",
		"--env", "HTTPS_PROXY=http://127.0.0.1:7890",
		"--env", "NO_PROXY=localhost,127.0.0.1,::1,*.local,corp.internal",
		"--env", "http_proxy=http://127.0.0.1:7890",
		"--env", "https_proxy=http://127.0.0.1:7890",
		"--env", "no_proxy=localhost,127.0.0.1,::1,*.local,corp.internal",
		"/Applications/Antigravity.app",
		"--args", "--remote-debugging-port=0",
	}
	if !reflect.DeepEqual(openArgs, wantOpenArgs) {
		t.Fatalf("buildDarwinOpenArgs() = %#v, want %#v", openArgs, wantOpenArgs)
	}
}

func TestHostLauncherInjectsProxyEnvOnlyWhenResolverReturnsURL(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture only runs on Unix")
	}
	dir := t.TempDir()
	ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(dir, "receipts"))
	previous := ownership.GetDefaultOwnershipStore()
	ownership.SetDefaultOwnershipStoreForTest(ownershipStore)
	t.Cleanup(func() { ownership.SetDefaultOwnershipStoreForTest(previous) })

	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("NO_PROXY", "corp.internal")

	outFile := filepath.Join(dir, "env.txt")
	exe := filepath.Join(dir, "antigravity-fixture")
	pathFixture(t, exe, []byte("#!/bin/sh\nprintf '%s|%s|%s\\n' \"${HTTP_PROXY-unset}\" \"${HTTPS_PROXY-unset}\" \"${NO_PROXY-unset}\" > \""+outFile+"\"\n"), 0700)

	manager := &ProcessManager{}
	manager.SetCustomPaths(map[string]string{"app": exe})
	manager.SetLaunchProxyEnvResolver(func(context.Context) (string, string) {
		return "http://127.0.0.1:6152", "http://127.0.0.1:6153"
	})

	if result, err := manager.ControlHostProcess(model.HostTypeApp, "start"); err != nil || !result.Success {
		t.Fatalf("start with proxy env: %+v %v", result, err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		raw, err := os.ReadFile(outFile)
		if err == nil && len(raw) > 0 {
			want := "http://127.0.0.1:6152|http://127.0.0.1:6153|localhost,127.0.0.1,::1,*.local,corp.internal\n"
			if string(raw) != want {
				t.Fatalf("child proxy env = %q, want %q", string(raw), want)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for host fixture output")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPreviewHostLaunchContextReportsAutoArgsAndEnv(t *testing.T) {
	dir := t.TempDir()
	ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(dir, "receipts"))
	if err := ownershipStore.EnableLaunchIntegration(model.HostTypeApp, 8321); err != nil {
		t.Fatalf("enable launch integration: %v", err)
	}
	pm := NewProcessManager(ownershipStore)
	pm.SetRemoteDebugLaunch(model.HostTypeApp, true)

	preview := pm.PreviewHostLaunchContext(context.Background(), model.HostTypeApp, true, "http://127.0.0.1:6152", "http://127.0.0.1:6153", "injected")
	if len(preview.AutoArgs) != 1 || preview.AutoArgs[0].Arg != "--remote-debugging-port=0" {
		t.Fatalf("unexpected auto args: %+v", preview.AutoArgs)
	}
	hasGateway := false
	hasHTTPProxy := false
	hasHTTPSProxy := false
	hasNoProxy := false
	for _, item := range preview.AutoEnv {
		if item.Key == "CLOUD_CODE_URL" && item.Value == "http://127.0.0.1:8321" && item.Source == "gateway" {
			hasGateway = true
		}
		if item.Key == "HTTP_PROXY" && item.Value == "http://127.0.0.1:6152" && item.Source == "proxy" {
			hasHTTPProxy = true
		}
		if item.Key == "HTTPS_PROXY" && item.Value == "http://127.0.0.1:6153" && item.Source == "proxy" {
			hasHTTPSProxy = true
		}
		if item.Key == "NO_PROXY" && strings.Contains(item.Value, "localhost,127.0.0.1,::1") {
			hasNoProxy = true
		}
	}
	if !hasGateway || !hasHTTPProxy || !hasHTTPSProxy || !hasNoProxy {
		t.Fatalf("preview auto env missing expected entries: %+v", preview.AutoEnv)
	}

	// 验证单项排除：移除 --remote-debugging-port=0 与 HTTP_PROXY，但尝试移除 NO_PROXY / CLOUD_CODE_URL 必须被忽略保护。
	pm.SetExcludedLaunchInjections(map[string][]string{
		"app": {
			model.HostLaunchInjectionArgRemoteDebug,
			model.HostLaunchInjectionEnvHTTPProxy,
			model.HostLaunchInjectionEnvNoProxy,
			model.HostLaunchInjectionEnvGateway,
		},
	})
	args, err := pm.resolveHostLaunchArgs(model.HostTypeApp, nil)
	if err != nil || len(args) != 0 {
		t.Fatalf("expected excluded remote debug arg to be skipped, got args=%v err=%v", args, err)
	}
	previewAfter := pm.PreviewHostLaunchContext(context.Background(), model.HostTypeApp, true, "http://127.0.0.1:6152", "http://127.0.0.1:6153", "injected")
	if len(previewAfter.AutoArgs) != 1 || !previewAfter.AutoArgs[0].Excluded || !previewAfter.AutoArgs[0].Removable {
		t.Fatalf("expected remote debug arg marked removable+excluded, got %+v", previewAfter.AutoArgs)
	}
	for _, item := range previewAfter.AutoEnv {
		switch item.Key {
		case "HTTP_PROXY":
			if !item.Excluded || !item.Removable {
				t.Fatalf("expected HTTP_PROXY removable+excluded, got %+v", item)
			}
		case "HTTPS_PROXY":
			if item.Excluded || !item.Removable {
				t.Fatalf("expected HTTPS_PROXY active+removable, got %+v", item)
			}
		case "NO_PROXY", "CLOUD_CODE_URL":
			if item.Excluded || item.Removable {
				t.Fatalf("expected %s protected (not removable, not excluded), got %+v", item.Key, item)
			}
		}
	}

	// 两个代理变量都被排除时，NO_PROXY 也自动标记排除、状态转为 excluded。
	pm.SetExcludedLaunchInjections(map[string][]string{
		"app": {
			model.HostLaunchInjectionEnvHTTPProxy,
			model.HostLaunchInjectionEnvHTTPSProxy,
		},
	})
	previewAllExcluded := pm.PreviewHostLaunchContext(context.Background(), model.HostTypeApp, true, "http://127.0.0.1:6152", "http://127.0.0.1:6153", "injected")
	if previewAllExcluded.ProxyEnvStatus != "excluded" || previewAllExcluded.ResolvedProxyURL != "" {
		t.Fatalf("expected excluded proxy status when both HTTP/HTTPS excluded, got %+v", previewAllExcluded)
	}
}
