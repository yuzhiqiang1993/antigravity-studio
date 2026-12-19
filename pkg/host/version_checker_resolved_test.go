package host

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestHostVersionCheckerPublishesCachedVersion(t *testing.T) {
	var updated model.HostVersionInfo
	checker := NewHostVersionChecker(func(hostKey string, info model.HostVersionInfo) {
		updated = info
	})
	cached := model.HostVersionInfo{
		HostKey:        "app",
		CurrentVersion: "2.28.0",
		LatestVersion:  "2.29.0",
		HasUpdate:      true,
		LastCheckedAt:  time.Now().UnixMilli(),
	}
	checker.cache["app"] = cached

	var resolved model.HostVersionInfo
	checker.SetVersionResolvedCallback(func(hostKey string, info model.HostVersionInfo) {
		if hostKey != "app" {
			t.Fatalf("resolved host = %q", hostKey)
		}
		resolved = info
	})

	got := checker.CheckVersion(context.Background(), "app", "2.28.0", false)
	if got.LatestVersion != cached.LatestVersion || resolved.LatestVersion != cached.LatestVersion || !got.HasUpdate {
		t.Fatalf("cache result=%+v resolved=%+v", got, resolved)
	}

	// 本地宿主升级到最新版本后，命中缓存时也必须重算 HasUpdate=false 并通知更新。
	upgraded := checker.CheckVersion(context.Background(), "app", "2.29.0", false)
	if upgraded.CurrentVersion != "2.29.0" || upgraded.HasUpdate || updated.HasUpdate || updated.CurrentVersion != "2.29.0" {
		t.Fatalf("upgraded cache result=%+v updated=%+v", upgraded, updated)
	}
}

func TestHostVersionUpgradeInvalidatesStaleCaches(t *testing.T) {
	dir := t.TempDir()
	// 1. VS Code 扩展多版本目录并存时按语义化版本取最高版本（1.10.0 > 1.9.0）。
	for _, ver := range []string{"1.9.0", "1.10.0"} {
		extDir := filepath.Join(dir, "google.google-antigravity-"+ver)
		if err := os.MkdirAll(extDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(extDir, "package.json"), []byte(`{"name":"google-antigravity","version":"`+ver+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := ReadVsCodeExtensionVersion(dir); got != "1.10.0" {
		t.Fatalf("ReadVsCodeExtensionVersion = %q, want 1.10.0", got)
	}

	// 2. CLI 可执行文件原地升级后，文件签名变化立即失效 10 分钟缓存，无需等待过期。
	path := filepath.Join(dir, "agy")
	write := func(version string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("agy version "+version), 0700); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	probe := func(_ context.Context, path string) string {
		calls++
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return extractSemver(string(data))
	}
	first, second := new(HostManager), new(HostManager)
	check := func(m *HostManager, want string, expectedCalls int) {
		t.Helper()
		if got := m.cachedCLIVersion(t.Context(), path, probe); got != want || calls != expectedCalls {
			t.Fatalf("version=%q probes=%d, want %q and %d", got, calls, want, expectedCalls)
		}
	}
	write("1.4.11")
	check(first, "1.4.11", 1)
	check(first, "1.4.11", 1)
	check(second, "1.4.11", 2)
	write("1.4.12")
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	check(first, "1.4.12", 3)
	check(first, "1.4.12", 3)
	check(second, "1.4.12", 4)
	first.clearCliVersionCache()
	check(first, "1.4.12", 5)
	check(second, "1.4.12", 5)
}

func TestCLIVersionCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell fixture")
	}
	path := filepath.Join(t.TempDir(), "agy")
	const script = `#!/bin/sh
[ "$1" = "--version" ] || exit 2
echo "agy version 1.4.11"
`
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	// 真实脚本可能触发平台的首次启动检查，独立验证参数和版本解析。
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if got := probeCliVersionContext(ctx, path); got != "1.4.11" {
		t.Fatalf("CLI version = %q", got)
	}
	cancelled, stop := context.WithCancel(t.Context())
	stop()
	if got := new(HostManager).readCliVersionContext(cancelled, path); got != "" {
		t.Fatalf("cancelled probe returned %q", got)
	}
}

func TestEditorAloneCannotSupplyExtensionIdentity(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}

	ownershipStore := ownership.NewHostOwnershipStore(home)

	write := func(path, data string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), mode); err != nil {
			t.Fatal(err)
		}
	}
	// 父目录包含 antigravity，不能据此把 Code 的清单当成扩展清单。
	editor := filepath.Join(home, "antigravity-workspace", "Code.app")
	exe := filepath.Join(editor, hostEntryNames(runtime.GOOS, model.HostTypeExtension)[0])
	if runtime.GOOS == "darwin" {
		exe = filepath.Join(editor, "Contents", "MacOS", "Electron")
	}
	write(exe, "", 0700)
	for _, path := range []string{"package.json", "resources/app/package.json"} {
		write(filepath.Join(editor, path), `{"name":"code-oss","version":"1.111.0"}`, 0600)
	}
	missing := filepath.Join(home, "absent")
	paths := map[string]string{model.HostTypeVSCode: editor, model.HostTypeApp: missing, model.HostTypeIDE: missing, model.HostTypeCLI: missing}
	m := NewHostManager(ownershipStore)
	m.SetCustomPaths(paths)
	check := func(want string) {
		t.Helper()
		assertStatus := func(st model.HostDetailedStatus) {
			t.Helper()
			if st.Version != want || st.IsInstalled != (want != "") || st.InstallPath == "" {
				t.Fatalf("want plugin %q and separate editor path, got %+v", want, st)
			}
		}
		found := false
		for _, st := range m.DetectInstalledHostsLocal(t.Context(), paths) {
			if st.Type == model.HostTypeExtension {
				assertStatus(st)
				found = true
			}
		}
		if !found {
			t.Fatal("missing extension status")
		}
		st, err := m.detectHostWithPIDsContext(t.Context(), model.HostTypeExtension, 8321, &hostScan{externalEnvRead: true})
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(st)
	}
	check("")
	plugin := filepath.Join(home, ".vscode", "extensions", "google.google-antigravity-1.8.0", "package.json")
	write(plugin, `{"publisher":"other","name":"google-antigravity","version":"1.8.0"}`, 0600)
	check("")
	write(plugin, `{"publisher":"Google","name":"google-antigravity","version":"1.8.0"}`, 0600)
	check("1.8.0")
}

func TestHostVersionCheckerTransportAndNotifyResolvedVersion(t *testing.T) {
	var resolved []model.HostVersionInfo
	checker := NewHostVersionChecker()
	checker.SetVersionResolvedCallback(func(_ string, info model.HostVersionInfo) {
		resolved = append(resolved, info)
	})

	checker.NotifyResolvedVersion("app", " 2.98.0 ")
	if len(resolved) != 1 || resolved[0].HostKey != "app" || resolved[0].LatestVersion != "2.98.0" {
		t.Fatalf("NotifyResolvedVersion delivered = %+v", resolved)
	}

	var transportHits int
	checker.SetHTTPTransport(nil, hostTestTransport(func(req *http.Request) (*http.Response, error) {
		transportHits++
		if strings.Contains(req.UserAgent(), "AntigravityStudio") {
			t.Errorf("version check leaked custom third-party UA: %q", req.UserAgent())
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"text/plain"}},
			Body:       io.NopCloser(strings.NewReader("Latest Antigravity version: 2.99.0")),
			Request:    req,
		}, nil
	}))

	info := checker.CheckVersion(context.Background(), "app", "2.98.0", true)
	if transportHits == 0 || info.LatestVersion != "2.99.0" || !info.HasUpdate {
		t.Fatalf("CheckVersion via injected transport = %+v (hits=%d)", info, transportHits)
	}
}

func TestHostVersionCheckerFallbackUsesShortTTLAndRecoversToOfficial(t *testing.T) {
	checker := NewHostVersionChecker()
	officialOnline := false
	var officialCalls, caskCalls int

	checker.httpFetcher = func(_ context.Context, targetURL, _ string, _ map[string]string, _ string) (string, error) {
		if strings.Contains(targetURL, "run.app") {
			officialCalls++
			if !officialOnline {
				return "", errors.New("upstream timeout")
			}
			return "Antigravity Hub auto updater is running. Stable Version: 2.39.0. Rolled out to 10%", nil
		}
		if strings.Contains(targetURL, "formulae.brew.sh") {
			caskCalls++
			return `{"version":"2.38.0,123","homepage":"https://antigravity.google/download"}`, nil
		}
		return "", errors.New("unexpected url")
	}

	// 1. 官方源失败时降级到 Homebrew Cask，拿到 2.38.0 且走 5 分钟短缓存。
	first := checker.CheckVersion(context.Background(), "app", "2.38.0", false)
	if first.LatestVersion != "2.38.0" || first.HasUpdate || officialCalls != 1 || caskCalls != 1 {
		t.Fatalf("first fallback = %+v (official=%d cask=%d)", first, officialCalls, caskCalls)
	}

	// 立即二次检查应命中降级短缓存，不重复发外网请求。
	second := checker.CheckVersion(context.Background(), "app", "2.38.0", false)
	if second.LatestVersion != "2.38.0" || officialCalls != 1 || caskCalls != 1 {
		t.Fatalf("expected short fallback cache hit, got %+v (official=%d cask=%d)", second, officialCalls, caskCalls)
	}

	// 2. 越过 5 分钟降级 TTL（仍远小于 30 分钟主 TTL）后，官方源恢复即应自动拉回 2.39.0。
	checker.mu.Lock()
	entry := checker.cache["app"]
	entry.LastCheckedAt = time.Now().Add(-(fallbackCacheTTL + time.Second)).UnixMilli()
	checker.cache["app"] = entry
	checker.mu.Unlock()

	officialOnline = true
	third := checker.CheckVersion(context.Background(), "app", "2.38.0", false)
	if third.LatestVersion != "2.39.0" || !third.HasUpdate || third.RolloutPercent == nil || *third.RolloutPercent != 10 {
		t.Fatalf("expected recovered official 2.39.0 with 10%% rollout, got %+v", third)
	}
	if officialCalls != 2 || caskCalls != 1 {
		t.Fatalf("unexpected fetch counts after recovery: official=%d cask=%d", officialCalls, caskCalls)
	}

	// 3. 切回官方缓存后在 30 分钟内应复用官方版本，不因超过 5 分钟降级 TTL 而提前穿透。
	checker.mu.Lock()
	entry = checker.cache["app"]
	entry.LastCheckedAt = time.Now().Add(-(fallbackCacheTTL + time.Second)).UnixMilli()
	checker.cache["app"] = entry
	checker.mu.Unlock()

	fourth := checker.CheckVersion(context.Background(), "app", "2.38.0", false)
	if fourth.LatestVersion != "2.39.0" || officialCalls != 2 {
		t.Fatalf("expected official cache hit within 30m TTL, got %+v (official=%d)", fourth, officialCalls)
	}
}
