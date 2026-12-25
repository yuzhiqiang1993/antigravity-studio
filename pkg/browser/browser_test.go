package browser

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestParseChromiumLocalStateFiltersAndSorts(t *testing.T) {
	userData := t.TempDir()
	for _, dir := range []string{"Default", "Profile 1", "Profile 2"} {
		if err := os.MkdirAll(filepath.Join(userData, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	raw := []byte(`{
		"profile": {
			"info_cache": {
				"Profile 2": {"name": "Work", "user_name": "work@gmail.com"},
				"Default": {"name": "Personal", "user_name": "me@gmail.com"},
				"Profile 1": {"name": "Spare", "is_omitted_from_profile_list": true},
				"Profile 9": {"name": "DeletedDir", "user_name": "ghost@gmail.com"},
				"Guest Profile": {"name": "Guest"}
			}
		}
	}`)
	got := parseChromiumLocalState("chrome", "Google Chrome", userData, raw)
	if len(got) != 2 {
		t.Fatalf("expected 2 profiles, got %d: %+v", len(got), got)
	}
	if got[0].ProfileDirectory != "Default" || !got[0].IsDefault || got[0].DetectedEmail != "me@gmail.com" {
		t.Fatalf("unexpected first profile: %+v", got[0])
	}
	if got[1].ProfileDirectory != "Profile 2" || got[1].DisplayName != "Work" || got[1].DetectedEmail != "work@gmail.com" {
		t.Fatalf("unexpected second profile: %+v", got[1])
	}
}

func TestParseFirefoxProfilesINI(t *testing.T) {
	ini := `
[General]
StartWithLastProfile=1

[Profile0]
Name=default-release
IsRelative=1
Path=Profiles/abc.default-release
Default=1

[Profile1]
Name=work-google
IsRelative=1
Path=Profiles/def.work-google
`
	got := parseFirefoxProfilesINI("firefox", "Firefox", ini)
	if len(got) != 2 {
		t.Fatalf("expected 2 firefox profiles, got %d", len(got))
	}
	if got[0].ProfileDirectory != "default-release" || !got[0].IsDefault {
		t.Fatalf("unexpected default firefox profile: %+v", got[0])
	}
	if got[1].ProfileDirectory != "work-google" || got[1].IsDefault {
		t.Fatalf("unexpected second firefox profile: %+v", got[1])
	}
}

func TestManagedProfileDirSafetyAndCacheClearing(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"", ".", "..", "../escape", "a/b", `a\b`, ".hidden", "has space"} {
		if _, err := SafeManagedProfileDir(root, bad); err == nil {
			t.Fatalf("expected invalid id %q to fail", bad)
		}
	}

	dir, err := EnsureManagedProfileDir(root, "bp_abc123")
	if err != nil {
		t.Fatalf("EnsureManagedProfileDir failed: %v", err)
	}
	cookieFile := filepath.Join(dir, "Default", "Cookies")
	cacheFile := filepath.Join(dir, "Default", "Cache", "data_0")
	if err := os.MkdirAll(filepath.Dir(cacheFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cookieFile, []byte("keep-cookies"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile, []byte("drop-cache-12345"), 0o600); err != nil {
		t.Fatal(err)
	}

	freed, err := ClearManagedProfileCache(root, "bp_abc123")
	if err != nil {
		t.Fatalf("ClearManagedProfileCache failed: %v", err)
	}
	if freed != int64(len("drop-cache-12345")) {
		t.Fatalf("expected freed=%d, got %d", len("drop-cache-12345"), freed)
	}
	if _, err := os.Stat(cookieFile); err != nil {
		t.Fatalf("cookies file should be preserved: %v", err)
	}
	if _, err := os.Stat(cacheFile); !os.IsNotExist(err) {
		t.Fatalf("cache file should be removed")
	}

	if err := DeleteManagedProfileDir(root, "bp_abc123"); err != nil {
		t.Fatalf("DeleteManagedProfileDir failed: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("managed profile directory should be deleted")
	}
}

func TestOpenURLManagedProxyAndFallback(t *testing.T) {
	root := t.TempDir()
	fakeBrowser := filepath.Join(t.TempDir(), "fake-chromium")
	if err := os.WriteFile(fakeBrowser, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := model.ExternalBrowserConfig{
		CustomBrowsers: []model.CustomBrowserEntry{{
			ID:             "custom_chrome",
			Name:           "Custom Chromium",
			Engine:         model.BrowserEngineChromium,
			ExecutablePath: fakeBrowser,
		}},
		ManagedProfiles: []model.ManagedBrowserProfile{{
			ID:        "bp_test01",
			Name:      "Work",
			BrowserID: "custom_chrome",
			ProxyMode: model.BrowserProxyModeAccount,
		}},
		AccountBindings: map[string]model.BrowserLaunchTarget{
			"acc_1": {Mode: model.BrowserTargetManagedProfile, ProfileID: "bp_test01"},
		},
	}

	var launchedExe string
	var launchedArgs []string
	res, err := OpenURL(context.Background(), "https://accounts.google.com/o/oauth2/auth", OpenOptions{
		Config:       cfg,
		ProfilesRoot: root,
		AccountID:    "acc_1",
		AccountProxy: &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolSOCKS5, Host: "127.0.0.1", Port: 7891},
		launchProcess: func(exePath string, args []string) error {
			launchedExe = exePath
			launchedArgs = append([]string(nil), args...)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("OpenURL failed: %v", err)
	}
	if !res.Opened || res.UsedFallback || res.ProxyApplied != "socks5://127.0.0.1:7891" {
		t.Fatalf("unexpected open result: %+v", res)
	}
	if launchedExe != fakeBrowser {
		t.Fatalf("unexpected exe: %s", launchedExe)
	}
	if !slices.Contains(launchedArgs, "--proxy-server=socks5://127.0.0.1:7891") {
		t.Fatalf("missing proxy arg: %v", launchedArgs)
	}
	for _, arg := range launchedArgs {
		if strings.Contains(arg, "<-loopback>") {
			t.Fatalf("must not pass <-loopback> to preserve localhost OAuth callback: %v", launchedArgs)
		}
	}

	// 带账密代理必须跳过且给出原因，不泄露凭据到命令行。
	user := "alice"
	pass := "secret"
	resAuth, err := OpenURL(context.Background(), "https://myaccount.google.com", OpenOptions{
		Config:       cfg,
		ProfilesRoot: root,
		AccountID:    "acc_1",
		AccountProxy: &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080, Username: &user, Password: &pass},
		launchProcess: func(_ string, args []string) error {
			for _, a := range args {
				if strings.Contains(a, "secret") || strings.HasPrefix(a, "--proxy-server=") {
					t.Fatalf("authenticated proxy must not be passed on argv: %v", args)
				}
			}
			return nil
		},
	})
	if err != nil || resAuth.ProxySkippedReason != "proxy_auth_unsupported" {
		t.Fatalf("expected proxy_auth_unsupported, got res=%+v err=%v", resAuth, err)
	}

	// 目标浏览器不可用时回退系统默认浏览器。
	fallbackCalled := ""
	resFallback, err := OpenURL(context.Background(), "https://example.com", OpenOptions{
		Config:       cfg,
		ProfilesRoot: root,
		ExplicitTarget: &model.BrowserLaunchTarget{
			Mode:      model.BrowserTargetSystemProfile,
			BrowserID: "missing-browser",
		},
		openSystemURL: func(_ context.Context, url string) error {
			fallbackCalled = url
			return nil
		},
	})
	if err != nil || !resFallback.UsedFallback || fallbackCalled != "https://example.com" {
		t.Fatalf("expected fallback to system browser, got res=%+v err=%v called=%q", resFallback, err, fallbackCalled)
	}

	// 非 http/https 链接必须被拒绝。
	if _, err := OpenURL(context.Background(), "file:///etc/passwd", OpenOptions{Config: cfg, ProfilesRoot: root}); err == nil {
		t.Fatal("expected non-http URL to be rejected")
	}
}

func TestExtractManagedProfileIDAndGracefulStopSelection(t *testing.T) {
	root := filepath.Join(t.TempDir(), "browser-profiles")
	cmd := "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --user-data-dir=" + filepath.Join(root, "bp_1234abcd") + " https://example.com"
	if got := extractManagedProfileIDFromCommand(cmd, root); got != "bp_1234abcd" {
		t.Fatalf("expected bp_1234abcd, got %q", got)
	}
	if got := extractManagedProfileIDFromCommand("Google Chrome --user-data-dir="+filepath.Join(root, "../escape"), root); got != "" {
		t.Fatalf("expected traversal id rejected, got %q", got)
	}

	pids := selectGracefulStopPIDs([]managedProfileProcess{
		{PID: 100, ProfileID: "bp_1", IsHelper: false},
		{PID: 101, ProfileID: "bp_1", IsHelper: true},
	})
	if !slices.Equal(pids, []int{100}) {
		t.Fatalf("expected only main PID 100, got %v", pids)
	}
}
