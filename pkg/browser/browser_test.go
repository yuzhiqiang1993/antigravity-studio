package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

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
	base := t.TempDir()
	for _, folder := range []string{"abc.default-release", "def.work-google"} {
		if err := os.MkdirAll(filepath.Join(base, "Profiles", folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got := parseFirefoxProfilesINI("firefox", "Firefox", base, ini)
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

func TestProfileSelectionAndFailureFallback(t *testing.T) {
	root := t.TempDir()
	fake := filepath.Join(root, "fake-browser")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	work := model.BrowserLaunchTarget{Mode: model.BrowserTargetCustomBrowser, BrowserID: "chromium-work", ProfileDirectory: "Profile 2"}
	personal := model.BrowserLaunchTarget{Mode: model.BrowserTargetCustomBrowser, BrowserID: "firefox-home", ProfileDirectory: "Home"}
	cfg := model.ExternalBrowserConfig{
		DefaultTarget:   &personal,
		AccountBindings: map[string]model.BrowserLaunchTarget{"a": work},
		CustomBrowsers: []model.CustomBrowserEntry{
			{ID: work.BrowserID, ExecutablePath: fake, Engine: model.BrowserEngineChromium},
			{ID: personal.BrowserID, ExecutablePath: fake, Engine: model.BrowserEngineGecko},
		},
		ManagedProfiles: []model.ManagedBrowserProfile{{ID: "bp_gone", BrowserID: work.BrowserID}},
	}
	const link = "https://example.invalid/appeal"
	for _, tc := range []struct {
		account  string
		override *model.BrowserLaunchTarget
		args     []string
		fallback bool
	}{
		{"a", nil, []string{"--profile-directory=Profile 2", link}, false},
		{"b", nil, []string{"-P", "Home", link}, false},
		{"a", &personal, []string{"-P", "Home", link}, false},
		{"a", &model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault}, nil, false},
		{"a", &model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "bp_gone"}, nil, true},
	} {
		var got []string
		var system []string
		res, err := OpenURL(t.Context(), link, OpenOptions{Config: cfg, ProfilesRoot: root, AccountID: tc.account, ExplicitTarget: tc.override,
			launchProcess: func(_ string, args []string) error { got = args; return nil },
			openSystemURL: func(_ context.Context, url string) error { system = append(system, url); return nil },
		})
		if err != nil || !res.Opened || res.UsedFallback != tc.fallback || !slices.Equal(tc.args, got) ||
			(tc.args == nil && !slices.Equal(system, []string{link})) || (tc.args != nil && len(system) != 0) {
			t.Fatalf("account=%s target=%+v got=%q system=%q result=%+v err=%v", tc.account, tc.override, got, system, res, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "bp_gone")); !os.IsNotExist(err) {
		t.Fatal("打开失效环境时重建了空目录")
	}
}

func TestBrowserRestoredProfileRequiresConfirmation(t *testing.T) {
	cfg := model.ExternalBrowserConfig{AccountBindings: map[string]model.BrowserLaunchTarget{
		"a": {Mode: model.BrowserTargetSystemProfile, BrowserID: "missing", ProfileDirectory: "Profile 2", NeedsConfirmation: true},
	}}
	opts := OpenOptions{
		Config: cfg, AccountID: "a",
		launchProcess: func(string, []string) error { t.Fatal("unexpected launch"); return nil },
		openSystemURL: func(context.Context, string) error { t.Fatal("unexpected fallback"); return nil },
	}
	_, err := OpenURL(t.Context(), "https://example.invalid/", opts)
	if err == nil || !strings.Contains(err.Error(), "确认") {
		t.Fatalf("unconfirmed target: %v", err)
	}
	opts.Config.ManagedProfiles = []model.ManagedBrowserProfile{{ID: "restored", SyncID: "source", BrowserID: "not-installed-test-browser"}}
	opts.Config.AccountBindings["a"] = model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "restored"}
	if _, err := OpenURL(t.Context(), "https://example.invalid/", opts); err == nil {
		t.Fatal("missing browser must not use system fallback")
	}
}

func TestUnavailableSystemProfile(t *testing.T) {
	base := t.TempDir()
	ini := filepath.Join(base, "profiles.ini")
	ff := browserCandidate{Engine: model.BrowserEngineGecko, ProfilesIniPath: ini}
	if err := validateSystemProfileExists(ff, "Work"); err == nil {
		t.Fatal("无法读取配置时不应判定为可用")
	}
	absolute := t.TempDir()
	content := "[Profile0]\nName=Work\nIsRelative=1\nPath=Profiles/work\n[Profile1]\nName=Home\nIsRelative=0\nPath=" + absolute + "\n"
	if err := os.WriteFile(ini, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateSystemProfileExists(ff, "Work"); err == nil {
		t.Fatal("目录已删除的配置不应可用")
	}
	if err := validateSystemProfileExists(ff, "Home"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "Profile 2"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateSystemProfileExists(browserCandidate{Engine: model.BrowserEngineChromium, UserDataDir: base}, "Profile 2"); err == nil {
		t.Fatal("普通文件不能作为配置目录")
	}
}

func TestBrowserEarlyExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("使用独立的 POSIX 测试进程")
	}
	for _, code := range []string{"0", "1"} {
		// 直接运行系统 shell，避免新建可执行文件的首次检查消耗启动观察窗口。
		err := startBrowserProcess(t.Context(), launchPlan{exePath: "/bin/sh", args: []string{"-c", "exit " + code}}, OpenOptions{})
		if (err == nil) != (code == "0") {
			t.Fatalf("exit=%s err=%v", code, err)
		}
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
	if _, err := EnsureManagedProfileDir(root, "bp_test01"); err != nil {
		t.Fatal(err)
	}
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
		LocalProxyHints: []model.LocalProxyHint{{
			Host: "127.0.0.1", Port: 7891, Region: "US", Timezone: "America/New_York", Reachable: true,
		}},
		launchProcess: func(exePath string, args []string) error {
			launchedExe = exePath
			launchedArgs = append([]string(nil), args...)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("OpenURL failed: %v", err)
	}
	if !res.Opened || res.UsedFallback || res.ProxyApplied != "socks5://127.0.0.1:7891" || res.TimezoneApplied != "America/New_York" {
		t.Fatalf("unexpected open result: %+v", res)
	}
	if launchedExe != fakeBrowser {
		t.Fatalf("unexpected exe: %s", launchedExe)
	}
	for _, want := range []string{
		"--proxy-server=socks5://127.0.0.1:7891",
		"--webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--enforce-webrtc-ip-handling-policy",
		"--timezone=America/New_York",
	} {
		if !slices.Contains(launchedArgs, want) {
			t.Fatalf("missing expected arg %q in %v", want, launchedArgs)
		}
	}
	for _, arg := range launchedArgs {
		if strings.Contains(arg, "<-loopback>") {
			t.Fatalf("must not pass <-loopback> to preserve localhost OAuth callback: %v", launchedArgs)
		}
	}

	// Fail-Closed：带账密代理必须拦截拒绝启动，且绝不回退系统默认浏览器防 IP 泄露。
	user := "alice"
	pass := "secret"
	fallbackOnAuth := false
	launchedOnAuth := false
	_, errAuth := OpenURL(context.Background(), "https://myaccount.google.com", OpenOptions{
		Config:       cfg,
		ProfilesRoot: root,
		AccountID:    "acc_1",
		AccountProxy: &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8080, Username: &user, Password: &pass},
		launchProcess: func(_ string, _ []string) error {
			launchedOnAuth = true
			return nil
		},
		openSystemURL: func(_ context.Context, _ string) error {
			fallbackOnAuth = true
			return nil
		},
	})
	if errAuth == nil || fallbackOnAuth || launchedOnAuth {
		t.Fatalf("expected fail-closed block for auth proxy, got err=%v fallback=%v launched=%v", errAuth, fallbackOnAuth, launchedOnAuth)
	}

	// 账号未配置专属代理时默认不需要代理，直接按系统网络正常启动，不硬拦截普通用户。
	launchedWithoutProxy := false
	resNoProxy, errNoProxy := OpenURL(context.Background(), "https://myaccount.google.com", OpenOptions{
		Config:       cfg,
		ProfilesRoot: root,
		AccountID:    "acc_1",
		launchProcess: func(_ string, gotArgs []string) error {
			launchedWithoutProxy = true
			for _, a := range gotArgs {
				if strings.HasPrefix(a, "--proxy-server=") {
					t.Fatalf("unexpected proxy flag when account has no proxy: %v", gotArgs)
				}
			}
			return nil
		},
	})
	if errNoProxy != nil || !resNoProxy.Opened || !launchedWithoutProxy || resNoProxy.ProxyApplied != "" {
		t.Fatalf("expected normal launch when account proxy is unconfigured, got res=%+v err=%v", resNoProxy, errNoProxy)
	}

	// 候选列表中的端口状态不影响启动，连接失败交给浏览器处理，不能丢掉代理参数。
	launchedArgs = nil
	res, err = OpenURL(t.Context(), "https://example.invalid/", OpenOptions{
		Config: cfg, ProfilesRoot: root, AccountID: "acc_1",
		AccountProxy:    &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7909},
		LocalProxyHints: []model.LocalProxyHint{{Host: "127.0.0.1", Port: 7909, Reachable: false}},
		launchProcess:   func(_ string, args []string) error { launchedArgs = args; return nil },
		openSystemURL:   func(context.Context, string) error { t.Fatal("unexpected system fallback"); return nil },
	})
	if err != nil || !res.Opened || res.UsedFallback || !slices.Contains(launchedArgs, "--proxy-server=http://127.0.0.1:7909") {
		t.Fatalf("expected launch with configured proxy, got res=%+v err=%v args=%v", res, err, launchedArgs)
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

func TestSharedProfilesEmailDirSpacesQuotesAndCustomProxy(t *testing.T) {
	// 含空格路径 + 邮箱目录名 + 双引号包裹
	root := filepath.Join(t.TempDir(), "Application Support", "browser-profiles")
	emailDir := filepath.Join(root, "alice+work@gmail.com")
	if err := os.MkdirAll(filepath.Join(emailDir, "Default"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := WriteProfileMeta(emailDir, SharedProfileMeta{
		Version:     1,
		BrowserID:   "brave",
		DisplayName: "Alice Work",
		CreatedBy:   "external-browser",
	}); err != nil {
		t.Fatalf("WriteProfileMeta failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(emailDir, "Local State"), []byte(`{"profile":{"info_cache":{"Default":{"user_name":"alice+work@gmail.com"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	discovered := DiscoverSharedProfiles(root)
	if len(discovered) != 1 || discovered[0].DirName != "alice+work@gmail.com" || discovered[0].BrowserID != "brave" || !discovered[0].IsEmailDir {
		t.Fatalf("unexpected discovered profiles: %+v", discovered)
	}
	if got := DetectManagedProfileEmail(emailDir); got != "alice+work@gmail.com" {
		t.Fatalf("expected detected email alice+work@gmail.com, got %q", got)
	}

	cmdWithSpace := `/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --user-data-dir=` + emailDir + ` https://mail.google.com`
	if got := extractManagedProfileIDFromCommand(cmdWithSpace, root); got != "alice+work@gmail.com" {
		t.Fatalf("expected email dir from spaced path, got %q", got)
	}
	cmdQuoted := `"C:\Program Files\Google\Chrome\Application\chrome.exe" --user-data-dir="` + emailDir + `" https://mail.google.com`
	if got := extractManagedProfileIDFromCommand(cmdQuoted, root); got != "alice+work@gmail.com" {
		t.Fatalf("expected email dir from quoted path, got %q", got)
	}

	// 验证自定义专属代理参数
	fakeExe := filepath.Join(t.TempDir(), "fake-chrome")
	if err := os.WriteFile(fakeExe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := model.ExternalBrowserConfig{
		CustomBrowsers: []model.CustomBrowserEntry{{
			ID: "custom_chrome", Name: "Chrome", Engine: model.BrowserEngineChromium, ExecutablePath: fakeExe,
		}},
		ManagedProfiles: []model.ManagedBrowserProfile{{
			ID:            "alice+work@gmail.com",
			Name:          "Alice",
			BrowserID:     "custom_chrome",
			ProxyMode:     model.BrowserProxyModeCustom,
			CustomProxy:   &model.BrowserCustomProxy{Protocol: model.OutboundProxyProtocolSOCKS5, Host: "127.0.0.1", Port: 7895},
			TimezoneMode:  model.BrowserTimezoneModeCustom,
			Timezone:      "Asia/Tokyo",
			Language:      "en-US",
			ExtraArgs:     "--window-size=1280,800",
			DirectoryPath: "alice+work@gmail.com",
		}},
	}
	var args []string
	res, err := OpenURL(context.Background(), "https://mail.google.com/", OpenOptions{
		Config:         cfg,
		ProfilesRoot:   root,
		ExplicitTarget: &model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "alice+work@gmail.com"},
		ExtraURLs:      []string{"https://ippure.com/IP-Outbound-Detect"},
		launchProcess: func(_ string, gotArgs []string) error {
			args = append([]string(nil), gotArgs...)
			return nil
		},
	})
	if err != nil || !res.Opened || res.ProxyApplied != "socks5://127.0.0.1:7895" || res.TimezoneApplied != "Asia/Tokyo" {
		t.Fatalf("expected custom proxy and timezone applied, got res=%+v err=%v", res, err)
	}
	for _, want := range []string{
		"--proxy-server=socks5://127.0.0.1:7895",
		"--user-data-dir=" + emailDir,
		"--timezone=Asia/Tokyo",
		"--lang=en-US",
		"--window-size=1280,800",
		"https://mail.google.com/",
		"https://ippure.com/IP-Outbound-Detect",
	} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing arg %q in %v", want, args)
		}
	}

	// 验证 Clash YAML listeners 轻量解析（仅提取端口与地区，绝不读取节点密钥）。
	parsed := ParseClashListenersYAML(`
proxies:
  - name: secret-node
    password: must-never-be-read
listeners:
  - { name: p1, type: mixed, port: 7894, proxy: "[Pool-04] 🇺🇸 美国家宽01" }
  - name: p2
    type: mixed
    port: 7905
    proxy: "🇯🇵 日本东京01"
rules:
  - MATCH,DIRECT
`)
	if len(parsed) != 2 || parsed[0].Port != 7894 || parsed[0].Region != "US" || parsed[0].Timezone != "America/New_York" ||
		parsed[1].Port != 7905 || parsed[1].Region != "JP" || parsed[1].Timezone != "Asia/Tokyo" {
		t.Fatalf("unexpected clash listener hints: %+v", parsed)
	}
}

func TestMatchExecutableProcessEntriesAndDefaultTargetResolve(t *testing.T) {
	chromeBin := "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	raws := []rawExecutableProcess{
		{PID: 10, Command: chromeBin},
		{PID: 11, Command: chromeBin + " --type=renderer --field-trial-handle=1"},
		{PID: 12, Command: chromeBin + " --user-data-dir=/tmp/managed/p1 https://example.com"},
		{PID: 13, Command: "/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Helpers/Google Chrome Helper"},
		{PID: 14, Command: chromeBin + "Extra --flag"},
		{PID: 15, Command: `"` + chromeBin + `" --profile-directory=Default`},
	}
	matched := matchExecutableProcessEntries(raws, []string{chromeBin}, false)
	if pids := selectGracefulStopPIDs(matched); !slices.Equal(pids, []int{10, 15}) {
		t.Fatalf("expected only main default browser PIDs [10 15], got %v (matched=%+v)", pids, matched)
	}

	winExe := `c:\program files\google\chrome\application\chrome.exe`
	winMatched := matchExecutableProcessEntries([]rawExecutableProcess{
		{PID: 20, ExecutablePath: `C:\Program Files\Google\Chrome\Application\chrome.exe`, Command: `"C:\Program Files\Google\Chrome\Application\chrome.exe"`},
		{PID: 21, ExecutablePath: `C:\Program Files\Google\Chrome\Application\chrome.exe`, Command: `"C:\Program Files\Google\Chrome\Application\chrome.exe" --type=gpu-process`},
		{PID: 22, ExecutablePath: `C:\Program Files\Google\Chrome\Application\chrome.exe`, Command: `"C:\Program Files\Google\Chrome\Application\chrome.exe" --user-data-dir=C:\profiles\a`},
		{PID: 23, ExecutablePath: `C:\Program Files\Other\chrome.exe`, Command: `"C:\Program Files\Other\chrome.exe"`},
	}, []string{winExe}, true)
	if pids := selectGracefulStopPIDs(winMatched); !slices.Equal(pids, []int{20}) {
		t.Fatalf("expected only Windows main PID [20], got %v", pids)
	}

	// 全局默认目标本身是托管环境时返回空串，避免重复关闭。
	managedCfg := model.ExternalBrowserConfig{
		DefaultTarget: &model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "bp_1"},
	}
	if got := ResolveDefaultBrowserExecutable(managedCfg); got != "" {
		t.Fatalf("expected empty executable for managed default target, got %q", got)
	}

	// 全局默认目标是自定义浏览器时直接解析精确可执行路径。
	fakeExe := filepath.Join(t.TempDir(), "custom-browser")
	if err := os.WriteFile(fakeExe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	customCfg := model.ExternalBrowserConfig{
		DefaultTarget: &model.BrowserLaunchTarget{Mode: model.BrowserTargetCustomBrowser, BrowserID: "my_browser"},
		CustomBrowsers: []model.CustomBrowserEntry{{
			ID: "my_browser", Name: "My Browser", Engine: model.BrowserEngineChromium, ExecutablePath: fakeExe,
		}},
	}
	if got := ResolveDefaultBrowserExecutable(customCfg); got != fakeExe {
		t.Fatalf("expected %q, got %q", fakeExe, got)
	}

	// 验证非托管可执行路径去重（同浏览器多系统 Profile 只计一次，忽略 NeedsConfirmation 与托管环境）。
	fakeExe2 := filepath.Join(t.TempDir(), "custom-browser-2")
	if err := os.WriteFile(fakeExe2, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dedupCfg := model.ExternalBrowserConfig{
		DefaultTarget: &model.BrowserLaunchTarget{Mode: model.BrowserTargetCustomBrowser, BrowserID: "b1"},
		CustomBrowsers: []model.CustomBrowserEntry{
			{ID: "b1", Name: "B1", Engine: model.BrowserEngineChromium, ExecutablePath: fakeExe},
			{ID: "b2", Name: "B2", Engine: model.BrowserEngineChromium, ExecutablePath: fakeExe2},
		},
		AccountBindings: map[string]model.BrowserLaunchTarget{
			"a1": {Mode: model.BrowserTargetSystemProfile, BrowserID: "b1", ProfileDirectory: "Default"},
			"a2": {Mode: model.BrowserTargetSystemProfile, BrowserID: "b1", ProfileDirectory: "Profile 2"},
			"a3": {Mode: model.BrowserTargetCustomBrowser, BrowserID: "b2", NeedsConfirmation: true},
			"a4": {Mode: model.BrowserTargetManagedProfile, ProfileID: "mp1"},
		},
	}
	if exes := CollectNonManagedExecutables(dedupCfg); len(exes) != 1 || exes[0] != fakeExe {
		t.Fatalf("expected deduplicated [fakeExe], got %v", exes)
	}
	snap := NonManagedProcessSnapshot{
		raws: []rawExecutableProcess{{PID: 99, Command: fakeExe + " --profile-directory=Default"}},
	}
	if !snap.IsExecutableRunning(fakeExe) || snap.IsExecutableRunning(fakeExe2) {
		t.Fatal("unexpected NonManagedProcessSnapshot running state")
	}

	// Edge Startup Boost 零窗口后台预热主进程及其 helper 子进程不应被判定为已打开窗口。
	edgeExe := `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`
	edgeCandidates := []string{strings.ToLower(edgeExe)}
	preloadRaws := []rawExecutableProcess{
		{PID: 201, ExecutablePath: edgeExe, Command: `"` + edgeExe + `" --no-startup-window --win-session-start`},
		{PID: 202, ExecutablePath: edgeExe, Command: `"` + edgeExe + `" --type=gpu-process`},
	}
	if hasMainBrowserProcess(matchExecutableProcessEntries(preloadRaws, edgeCandidates, true)) {
		t.Fatal("background preload --no-startup-window must not be reported as running")
	}
	preloadRaws = append(preloadRaws, rawExecutableProcess{
		PID: 203, ExecutablePath: edgeExe, Command: `"` + edgeExe + `" --profile-directory=Default`,
	})
	edgeMatched := matchExecutableProcessEntries(preloadRaws, edgeCandidates, true)
	if !hasMainBrowserProcess(edgeMatched) {
		t.Fatal("visible Edge main process should be reported as running")
	}
	if pids := selectGracefulStopPIDs(edgeMatched); !slices.Equal(pids, []int{203}) {
		t.Fatalf("expected only visible main PID [203], got %v", pids)
	}

	// 同时用本机路径覆盖 NonManagedProcessSnapshot.IsExecutableRunning 端到端判定。
	preloadSnap := NonManagedProcessSnapshot{
		raws: []rawExecutableProcess{
			{PID: 301, Command: fakeExe + " --no-startup-window"},
			{PID: 302, Command: fakeExe + " --type=gpu-process"},
		},
	}
	if preloadSnap.IsExecutableRunning(fakeExe) {
		t.Fatal("NonManagedProcessSnapshot must ignore --no-startup-window preload and helper-only processes")
	}
}

func TestWaitBrowserProcessesExitWithHandleFastPath(t *testing.T) {
	timeoutErr := errors.New("browser did not exit")
	noSleep := func(time.Duration) {}

	t.Run("handle wait timeout skips process scan", func(t *testing.T) {
		scanCalls := 0
		err := waitBrowserProcessesExitWith(
			[]int{100},
			time.Second,
			func([]int, time.Duration) (bool, bool) { return true, false },
			func() ([]managedProfileProcess, error) {
				scanCalls++
				return nil, nil
			},
			func([]int) error { return nil },
			noSleep,
			timeoutErr,
		)
		if !errors.Is(err, timeoutErr) || scanCalls != 0 {
			t.Fatalf("got err=%v scanCalls=%d, want timeoutErr with 0 scans", err, scanCalls)
		}
	})

	t.Run("handle exited verifies once and cleans helper if lingering", func(t *testing.T) {
		scanCalls := 0
		var stopped []int
		err := waitBrowserProcessesExitWith(
			[]int{100},
			time.Second,
			func([]int, time.Duration) (bool, bool) { return true, true },
			func() ([]managedProfileProcess, error) {
				scanCalls++
				if scanCalls <= 2 {
					return []managedProfileProcess{{PID: 101, IsHelper: true}}, nil
				}
				return nil, nil
			},
			func(pids []int) error {
				stopped = append(stopped, pids...)
				return nil
			},
			noSleep,
			timeoutErr,
		)
		if err != nil || scanCalls != 3 || !slices.Equal(stopped, []int{101}) {
			t.Fatalf("got err=%v scanCalls=%d stopped=%v", err, scanCalls, stopped)
		}
	})
}
