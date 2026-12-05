package host

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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
	if got := readVsCodeExtensionVersion(dir); got != "1.10.0" {
		t.Fatalf("readVsCodeExtensionVersion = %q, want 1.10.0", got)
	}

	// 2. CLI 可执行文件原地升级后，文件签名变化立即失效 10 分钟缓存，无需等待过期。
	if runtime.GOOS != "windows" {
		cliPath := filepath.Join(dir, "agy")
		writeCli := func(ver string) {
			t.Helper()
			script := "#!/bin/sh\necho \"agy version " + ver + "\"\n"
			if err := os.WriteFile(cliPath, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		writeCli("1.4.11")
		if got := readCliVersion(cliPath); got != "1.4.11" {
			t.Fatalf("initial CLI version = %q, want 1.4.11", got)
		}
		writeCli("1.4.12")
		future := time.Now().Add(2 * time.Second)
		if err := os.Chtimes(cliPath, future, future); err != nil {
			t.Fatal(err)
		}
		if got := readCliVersion(cliPath); got != "1.4.12" {
			t.Fatalf("upgraded CLI version = %q, want 1.4.12", got)
		}
	}
}

func TestEditorAloneCannotSupplyExtensionIdentity(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	previous := ownership.GetDefaultOwnershipStore()
	ownership.SetDefaultOwnershipStoreForTest(ownership.NewHostOwnershipStore(home))
	t.Cleanup(func() { ownership.SetDefaultOwnershipStoreForTest(previous) })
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
	m := NewHostManager()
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
		for _, st := range DetectInstalledHostsLocal(t.Context(), paths) {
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

type vcRoundTripFunc func(*http.Request) (*http.Response, error)

func (fn vcRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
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
	checker.SetHTTPTransport(vcRoundTripFunc(func(req *http.Request) (*http.Response, error) {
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
