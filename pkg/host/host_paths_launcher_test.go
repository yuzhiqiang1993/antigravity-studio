package host

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func pathFixture(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}

func TestHostPathsInstallationResolution(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	if err := os.MkdirAll(empty, 0700); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "真实 ! % ' & app")
	exe := filepath.Join(root, "_", "Antigravity.exe")
	pathFixture(t, exe, []byte("fixture, never executed"), 0700)
	pathFixture(t, filepath.Join(root, "resources", "app", "package.json"), []byte(`{"version":"2.3.4"}`), 0600)
	calls := 0
	discover := func(context.Context, []string) ([]string, error) { calls++; return []string{exe}, nil }
	found, err := resolveHostCandidates(context.Background(), "windows", model.HostTypeApp, []string{empty}, discover)
	if err != nil || calls != 1 {
		t.Fatalf("empty installation blocked App Paths: %+v %v calls=%d", found, err, calls)
	}
	canonicalRoot, _ := filepath.EvalSymlinks(root)
	if found.Root != canonicalRoot || readInstalledAppVersion(found.Executable) != "2.3.4" {
		t.Fatalf("exe root/version mismatch: %+v", found)
	}
	fromDir, err := normalizeHostInstallation(root, "windows", model.HostTypeApp)
	if err != nil || fromDir != found {
		t.Fatalf("directory/exe differ: %+v %v", fromDir, err)
	}
	calls = 0
	if _, err := resolveHostCandidates(context.Background(), "windows", model.HostTypeApp, []string{root}, discover); err != nil || calls != 0 {
		t.Fatalf("valid standard installation used registry: %v %d", err, calls)
	}
	if _, err := resolveHostInstallation(context.Background(), model.HostTypeApp, filepath.Join(dir, "missing")); err == nil {
		t.Fatal("invalid custom path fell back")
	}

	getenv := func(key string) string { return filepath.Join(dir, key) }
	paths := hostInstallationCandidates("windows", dir, model.HostTypeApp, getenv, func(string) (string, error) { t.Fatal("unexpected PATH lookup"); return "", nil })
	for _, base := range []string{"LOCALAPPDATA", "ProgramFiles", "ProgramFiles(x86)"} {
		if !strings.Contains(strings.Join(paths, "\n"), base) {
			t.Fatalf("missing installation scope %s: %v", base, paths)
		}
	}
	var lookedUp []string
	linux := hostInstallationCandidates("linux", dir, model.HostTypeApp, getenv, func(name string) (string, error) {
		lookedUp = append(lookedUp, name)
		return filepath.Join(dir, name), nil
	})
	if !reflect.DeepEqual(lookedUp, []string{"antigravity"}) || len(linux) != 1 {
		t.Fatalf("Linux guessed a layout: %v %v", lookedUp, linux)
	}

	darwinCLI := hostInstallationCandidates("darwin", dir, model.HostTypeCLI, getenv, func(string) (string, error) { return "", os.ErrNotExist })
	if !strings.Contains(strings.Join(darwinCLI, "\n"), filepath.Join(dir, ".gemini/bin", "agy")) {
		t.Fatalf("darwin CLI missing ~/.gemini/bin/agy: %v", darwinCLI)
	}
	winCLI := hostInstallationCandidates("windows", dir, model.HostTypeCLI, getenv, func(string) (string, error) { return "", os.ErrNotExist })
	if !strings.Contains(strings.Join(winCLI, "\n"), filepath.Join(dir, ".gemini", "bin", "agy.exe")) {
		t.Fatalf("windows CLI missing ~/.gemini/bin/agy.exe: %v", winCLI)
	}
}

func TestHostPathsSettingsShareSnapshotBase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeVSCode} {
		settings, err := hostSettingsPath(hostType)
		if err != nil {
			t.Fatal(err)
		}
		dbType := hostType
		if dbType == model.HostTypeExtension {
			dbType = model.HostTypeVSCode
		}
		db, err := statedb.ResolveStateDbPath(dbType)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Dir(settings) != filepath.Dir(filepath.Dir(db)) {
			t.Fatalf("settings/snapshot divergence: %s %s", settings, db)
		}
		if runtime.GOOS == "linux" && !strings.HasPrefix(settings, filepath.Join(home, "xdg")) {
			t.Fatalf("ignored XDG: %s", settings)
		}
	}
}

func TestHostPathsDetectorErrorsAndCancellation(t *testing.T) {
	manager := NewHostManager()
	scanErr := errors.New("fixture scan denied")
	// 进程表不可用不能抹掉磁盘安装态：固定一个「已安装」的宿主用于断言。
	installed := filepath.Join(t.TempDir(), "Antigravity.exe")
	pathFixture(t, installed, []byte("fixture, never executed"), 0700)
	manager.SetCustomPaths(map[string]string{string(model.HostTypeApp): installed})
	calls := 0
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { calls++; return nil, scanErr }
	for i := 0; i < 2; i++ {
		statuses, err := manager.DetectAllContext(context.Background(), 8321)
		if !errors.Is(err, scanErr) || len(statuses) != 4 {
			t.Fatalf("scan error lost: %v %+v", err, statuses)
		}
		for _, status := range statuses {
			if status.ConfigurationState != model.ConfigStateUnavailable {
				t.Fatalf("scan failure became not-running: %+v", status)
			}
			// 降级路径只允许运行态未知，安装态必须保留，否则 UI 会把已安装宿主显示成未安装。
			if status.Type == model.HostTypeApp {
				if !status.IsInstalled || status.InstallPath == "" || !status.CanEnable {
					t.Fatalf("scan failure dropped installation state: %+v", status)
				}
				if status.IsRunning || len(status.PIDs) != 0 {
					t.Fatalf("scan failure claimed running state: %+v", status)
				}
			}
		}
	}
	if calls != 2 {
		t.Fatalf("failed scan was cached: %d", calls)
	}
	if _, err := manager.hasDeliveryTargetContext(context.Background(), model.HostTypeApp); !errors.Is(err, scanErr) {
		t.Fatalf("delivery discovery swallowed scan error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	manager.detectMu.Lock()
	if _, err := manager.DetectAllContext(ctx, 8321); !errors.Is(err, context.Canceled) {
		t.Fatalf("blocked detector did not cancel: %v", err)
	}
	manager.detectMu.Unlock()
	manager.scanProcessesHook = func(ctx context.Context) ([]ProcessSnapshot, error) { return nil, ctx.Err() }
	if _, err := manager.DetectHostContext(ctx, model.HostTypeCLI, 8321); !errors.Is(err, context.Canceled) {
		t.Fatalf("single detector lost cancellation: %v", err)
	}
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) {
		return nil, os.ErrPermission
	}
	_, permErr := manager.hasDeliveryTargetContext(context.Background(), model.HostTypeApp)
	if !errors.Is(permErr, os.ErrPermission) {
		t.Fatalf("permission error unwrapping lost: %v", permErr)
	}
	if !strings.Contains(permErr.Error(), "无法读取本机进程列表") {
		t.Fatalf("friendly error message missing: %v", permErr)
	}
}

func TestHostPathsDetectorCachesOnlyAccountFailures(t *testing.T) {
	accountErr := &hostAccountProbeError{errors.New("fixture account unavailable")}
	hardErr := errors.New("fixture configuration unreadable")
	previousAdapters := hostAdapters
	t.Cleanup(func() { hostAdapters = previousAdapters })
	for _, tc := range []struct {
		name  string
		err   error
		cache bool
	}{
		{"success", nil, true},
		{"account failure", accountErr, true},
		{"multiple account failures", errors.Join(accountErr, accountErr), true},
		{"configuration failure", hardErr, false},
		{"mixed failure", errors.Join(accountErr, hardErr), false},
		{"overall timeout", context.DeadlineExceeded, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manager := NewHostManager()
			calls := 0
			manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) {
				calls++
				return []ProcessSnapshot{}, nil
			}
			hostAdapters = []hostAdapter{{
				detectAll: true,
				detect: func(_ *HostManager, _ int, scan *hostScan) model.HostDetailedStatus {
					scan.err = tc.err
					return model.HostDetailedStatus{Type: model.HostTypeApp, IsInstalled: true}
				},
			}}
			for _, port := range []int{8321, 8321, 0} {
				statuses, err := manager.DetectAllContext(context.Background(), port)
				if (tc.err == nil && err != nil) || (tc.err != nil && !errors.Is(err, tc.err)) {
					t.Fatalf("cached detection lost error: %v", err)
				}
				if len(statuses) != 1 || !statuses[0].IsInstalled {
					t.Fatalf("cached detection lost installation: %+v", statuses)
				}
			}
			wantCalls := 3
			if tc.cache {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Fatalf("scans = %d, want %d", calls, wantCalls)
			}
			_, _ = manager.DetectAllFreshContext(context.Background(), 8321)
			if calls != wantCalls+1 {
				t.Fatal("manual refresh reused cache")
			}
			manager.InvalidateDetectCache()
			_, _ = manager.DetectAllContext(context.Background(), 8321)
			if calls != wantCalls+2 {
				t.Fatal("invalidated cache was reused")
			}
		})
	}
}

func TestHostPathsDetectHostContextStaysLiveAfterDetectAll(t *testing.T) {
	previousAdapters := hostAdapters
	t.Cleanup(func() { hostAdapters = previousAdapters })

	accountErr := &hostAccountProbeError{errors.New("fixture account unavailable")}
	cliRunning := false
	hostAdapters = []hostAdapter{
		{
			hostType:  model.HostTypeApp,
			detectAll: true,
			detect: func(_ *HostManager, _ int, scan *hostScan) model.HostDetailedStatus {
				scan.err = errors.Join(scan.err, accountErr)
				return model.HostDetailedStatus{Type: model.HostTypeApp, IsInstalled: true}
			},
		},
		{
			hostType:  model.HostTypeCLI,
			detectAll: true,
			detect: func(_ *HostManager, _ int, _ *hostScan) model.HostDetailedStatus {
				return model.HostDetailedStatus{Type: model.HostTypeCLI, IsInstalled: true, IsRunning: cliRunning}
			},
		},
	}

	manager := NewHostManager()
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return nil, nil }

	if _, err := manager.DetectAllContext(context.Background(), 8321); !errors.Is(err, accountErr) {
		t.Fatalf("DetectAllContext err = %v, want %v", err, accountErr)
	}

	cliRunning = true
	status, err := manager.DetectHostContext(context.Background(), model.HostTypeCLI, 8321)
	if err != nil {
		t.Fatalf("DetectHostContext(CLI) leaked unrelated error: %v", err)
	}
	if !status.IsRunning {
		t.Fatalf("DetectHostContext(CLI) returned stale cached running state: %+v", status)
	}
}

func TestHostPathsInvalidationDoesNotWaitForSlowScanOrCacheItsResult(t *testing.T) {
	previousAdapters := hostAdapters
	t.Cleanup(func() { hostAdapters = previousAdapters })
	hostAdapters = []hostAdapter{{
		detectAll: true,
		detect: func(_ *HostManager, _ int, _ *hostScan) model.HostDetailedStatus {
			return model.HostDetailedStatus{Type: model.HostTypeApp, IsInstalled: true}
		},
	}}
	manager := NewHostManager()
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) {
		close(entered)
		<-release
		return []ProcessSnapshot{}, nil
	}
	go func() {
		defer close(done)
		_, _ = manager.DetectAllContext(context.Background(), 8321)
	}()
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
		<-done
	})
	<-entered
	invalidated := make(chan struct{})
	go func() { manager.InvalidateDetectCache(); close(invalidated) }()
	select {
	case <-invalidated:
	case <-time.After(time.Second):
		t.Fatal("cache invalidation waited for a slow scan")
	}
	close(release)
	<-done
	manager.detectMu.Lock()
	defer manager.detectMu.Unlock()
	if manager.detectCacheGeneration.Load() != 1 || len(manager.detectCache) != 0 {
		t.Fatal("in-flight scan repopulated the invalidated cache")
	}
}

func TestHostPathsDetectorEnvironmentReadFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(home, "receipts"))
	previous := ownership.GetDefaultOwnershipStore()
	ownership.SetDefaultOwnershipStoreForTest(ownershipStore)
	t.Cleanup(func() { ownership.SetDefaultOwnershipStoreForTest(previous) })
	failure := errors.New("fixture environment read denied")
	ownership.SetSystemEnvironmentHooksForTest(func() (string, bool, error) { return "", false, failure }, nil, nil)
	t.Cleanup(func() { ownership.SetSystemEnvHooksForTest(nil, nil, nil) })
	exe := filepath.Join(home, "Antigravity.exe")
	pathFixture(t, exe, []byte("fixture, never executed"), 0700)
	manager := NewHostManager()
	manager.SetCustomPaths(map[string]string{"app": exe})
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{}, nil }
	status, err := manager.DetectHostContext(context.Background(), model.HostTypeApp, 8321)
	if err != nil || !status.IsInstalled || !status.CanEnable {
		t.Fatalf("environment error disabled installed host: %+v %v", status, err)
	}
}

func TestHostLauncherBoundPathReceiptAndExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX execution; Windows native case is separate")
	}
	dir := filepath.Join(t.TempDir(), "中文 ! %PATH% ' &")
	exe := filepath.Join(dir, "real agy")
	pathFixture(t, exe, []byte("#!/bin/sh\nprintf '%s\\n' \"$CLOUD_CODE_URL\" \"${ANTIGRAVITY_LS_ADDRESS-unset}\" \"${ANTIGRAVITY_CSRF_TOKEN-unset}\" \"${ANTIGRAVITY_AGENT-unset}\" \"${ANTIGRAVITY_AGENTAPI_EXE-unset}\" \"$@\"\nexit 23\n"), 0700)
	ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(dir, "receipts"))
	if err := ownershipStore.EnableLaunchIntegration(model.HostTypeCLI, 8321); err != nil {
		t.Fatal(err)
	}
	script, err := buildCliLauncher("linux", exe, ownershipStore.LaunchFile(), 8321)
	if err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(dir, "agy-studio")
	pathFixture(t, launcher, []byte(script), 0700)
	args := []string{"a b", "!", "%PATH%", "x'&y", "中文"}
	run := func() ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "/bin/sh", append([]string{launcher}, args...)...)
		cmd.Env = append(os.Environ(), "ANTIGRAVITY_LS_ADDRESS=stale", "ANTIGRAVITY_CSRF_TOKEN=stale", "ANTIGRAVITY_AGENT=stale", "ANTIGRAVITY_AGENTAPI_EXE=stale", "CLOUD_CODE_URL=external")
		return cmd.CombinedOutput()
	}
	out, err := run()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 23 {
		t.Fatalf("exit code: %v %s", err, out)
	}
	expected := "http://127.0.0.1:8321\nunset\nunset\nunset\nunset\n" + strings.Join(args, "\n") + "\n"
	if string(out) != expected {
		t.Fatalf("path/arguments/environment corrupted: %q", out)
	}
	// Changes to a different host must not disable CLI; compact JSON is also valid.
	if err := ownershipStore.EnableLaunchIntegration(model.HostTypeApp, 9000); err != nil {
		t.Fatal(err)
	}
	receipt, err := ownershipStore.ReadLaunchReceipt()
	if err != nil {
		t.Fatal(err)
	}
	compact, _ := json.Marshal(receipt)
	pathFixture(t, ownershipStore.LaunchFile(), compact, 0600)
	if _, err := run(); !errors.As(err, &exitErr) || exitErr.ExitCode() != 23 {
		t.Fatalf("unrelated receipt update disabled CLI: %v", err)
	}
	for _, bad := range []string{"{\n\"schema_version\":1,\n\"cliEndpoint\":\"http://127.0.0.1:8321\"\n", `{"schema_version":1,"cliEndpoint":"http://127.0.0.1:8321","cliEndpoint":""}`, `{"schema_version":1,"cliEndpoint":""}`} {
		pathFixture(t, ownershipStore.LaunchFile(), []byte(bad), 0600)
		if out, err := run(); err == nil || strings.Contains(string(out), "unset") {
			t.Fatalf("disabled/corrupt receipt launched CLI: %v %s", err, out)
		}
	}
	if err := os.Remove(ownershipStore.LaunchFile()); err != nil {
		t.Fatal(err)
	}
	if _, err := run(); err == nil {
		t.Fatal("retained launcher ran without receipt")
	}
}

func TestHostLauncherPreservesUserFiles(t *testing.T) {
	dir := t.TempDir()
	previous := ownership.GetDefaultOwnershipStore()
	ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(dir, "receipts"))
	ownership.SetDefaultOwnershipStoreForTest(ownershipStore)
	t.Cleanup(func() { ownership.SetDefaultOwnershipStoreForTest(previous) })
	SetCliLauncherDirOverride(filepath.Join(dir, "bin"))
	t.Cleanup(func() { SetCliLauncherDirOverride("") })
	ownership.SetSystemEnvironmentHooksForTest(func() (string, bool, error) {
		t.Fatal("CLI must not read unowned global environment")
		return "", false, nil
	}, func(string) error { t.Fatal("CLI changed global environment"); return nil }, func() error { t.Fatal("CLI unset global environment"); return nil })
	t.Cleanup(func() { ownership.SetSystemEnvHooksForTest(nil, nil, nil) })
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	auxiliary := filepath.Join(dir, ".config", "antigravity", "cli-settings.json")
	original := []byte(`{"proxy":"external","user":"keep"}`)
	pathFixture(t, auxiliary, original, 0600)
	exe := filepath.Join(dir, "agy")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	pathFixture(t, exe, []byte("fixture, never executed"), 0700)
	manager := NewHostManager()
	manager.SetCustomPaths(map[string]string{"cli": exe})
	if err := manager.InjectProxy(model.HostTypeCLI, 8321); err != nil {
		t.Fatal(err)
	}
	if !IsCliLauncherInstalled() {
		t.Fatal("launcher missing")
	}
	if err := manager.RestoreProxy(model.HostTypeCLI); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(auxiliary); err != nil || string(data) != string(original) {
		t.Fatalf("auxiliary user file touched: %s %v", data, err)
	}
	pathFixture(t, GetDefaultCliLauncherPath(), []byte("user script"), 0700)
	if err := manager.InjectProxy(model.HostTypeCLI, 8321); err != nil {
		t.Fatalf("launcher self-heal failed: %v", err)
	}
	if backup, err := os.ReadFile(GetDefaultCliLauncherPath() + ".cmp.bak"); err != nil || string(backup) != "user script" {
		t.Fatalf("existing script was not backed up: %v %q", err, backup)
	}
	if err := UninstallCliLauncher(); err != nil {
		t.Fatalf("UninstallCliLauncher failed: %v", err)
	}
}

// CMP 三个模板头逐字匹配，其它脚本一律不得误判。
func TestLegacyCmpLauncherFingerprint(t *testing.T) {
	receipt := "/Users/x/Library/Application Support/Antigravity Studio/host-launch-ownership.json"
	posix := "#!/usr/bin/env bash\n" + legacyCmpLauncherHeader + "\nset -e\nRECEIPT_FILE='" + receipt + "'\n"
	cmd := "@echo off\r\n" + legacyCmpCmdHeader + "\r\nsetlocal enabledelayedexpansion\r\nset \"RECEIPT_FILE=" + receipt + "\"\r\n"
	powerShell := legacyCmpPowerShellHeader + "\n[CmdletBinding()]\n$receiptFile = '" + receipt + "'\n"
	cases := []struct {
		name string
		data string
		want bool
	}{
		{"posix", posix, true},
		{"cmd", cmd, true},
		{"powershell", powerShell, true},
		{"bom posix", "\ufeff" + posix, true},
		{"plain user script", "#!/bin/sh\nexec agy \"$@\"\n", false},
		{"header only", legacyCmpLauncherHeader + "\nexec agy \"$@\"\n", false},
		{"receipt without header", "#!/bin/sh\n# " + receipt + "\nexec agy \"$@\"\n", false},
		{"header with foreign interpreter", "#!/usr/bin/env python3\n" + legacyCmpLauncherHeader + "\n" + receipt + "\n", false},
		{"cmd header without echo off", "setlocal\n" + legacyCmpCmdHeader + "\n" + receipt + "\n", false},
	}
	for _, tc := range cases {
		if got := legacyCmpCliLauncher([]byte(tc.data)); got != tc.want {
			t.Errorf("%s: legacyCmpCliLauncher=%v want %v", tc.name, got, tc.want)
		}
	}
}

// CMP（Kotlin）版升级到 Go 版时，旧 bash 启动器必须被无感接管，并留下可回滚备份。
func TestHostLauncherMigratesLegacyCmpLauncher(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("CMP POSIX launcher fixture")
	}
	dir := t.TempDir()
	previous := ownership.GetDefaultOwnershipStore()
	ownership.SetDefaultOwnershipStoreForTest(ownership.NewHostOwnershipStore(filepath.Join(dir, "receipts")))
	t.Cleanup(func() { ownership.SetDefaultOwnershipStoreForTest(previous) })
	SetCliLauncherDirOverride(filepath.Join(dir, "bin"))
	t.Cleanup(func() { SetCliLauncherDirOverride("") })
	ownership.SetSystemEnvironmentHooksForTest(func() (string, bool, error) { return "", false, nil }, func(string) error { return nil }, func() error { return nil })
	t.Cleanup(func() { ownership.SetSystemEnvHooksForTest(nil, nil, nil) })
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))

	exe := filepath.Join(dir, "agy")
	pathFixture(t, exe, []byte("fixture, never executed"), 0700)
	legacy := []byte("#!/usr/bin/env bash\n# Antigravity Studio CLI Launcher\nset -e\n" +
		"RECEIPT_FILE='" + filepath.Join(dir, "host-launch-ownership.json") + "'\n" +
		"ENDPOINT=$(grep -o '\"cliEndpoint\": *\"[^\"]*\"' \"$RECEIPT_FILE\" | cut -d'\"' -f4)\n" +
		"exec env CLOUD_CODE_URL=\"$ENDPOINT\" \"$0\" \"$@\"\n")
	launcher := filepath.Join(dir, "bin", "agy-studio")
	pathFixture(t, launcher, legacy, 0700)

	manager := NewHostManager()
	manager.SetCustomPaths(map[string]string{"cli": exe})
	if err := manager.InjectProxy(model.HostTypeCLI, 8321); err != nil {
		t.Fatalf("CMP launcher blocked the upgrade: %v", err)
	}
	migrated, err := os.ReadFile(launcher)
	if err != nil {
		t.Fatal(err)
	}
	if !ownedCliLauncher(migrated) || !strings.Contains(string(migrated), cliLauncherMarker) {
		t.Fatalf("launcher not migrated: %s", migrated)
	}
	if backup, err := os.ReadFile(launcher + ".cmp.bak"); err != nil || string(backup) != string(legacy) {
		t.Fatalf("legacy launcher not preserved: %v %q", err, backup)
	}

	decoy := []byte("#!/bin/sh\nexport CLOUD_CODE_URL=http://127.0.0.1:9000\nexec agy \"$@\"\n")
	pathFixture(t, launcher, decoy, 0700)
	if err := manager.InjectProxy(model.HostTypeCLI, 8321); err != nil {
		t.Fatalf("launcher replacement failed: %v", err)
	}
}

func TestHostLauncherReceiptFailureRollback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixture needs Windows developer mode")
	}
	dir := t.TempDir()
	SetCliLauncherDirOverride(filepath.Join(dir, "bin"))
	t.Cleanup(func() { SetCliLauncherDirOverride("") })
	ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(dir, "receipts"))
	originalReceipt := []byte(`{"schema_version":1,"cliEndpoint":"http://127.0.0.1:8321"}`)
	target := filepath.Join(dir, "receipt-target.json")
	pathFixture(t, target, originalReceipt, 0600)
	if err := os.MkdirAll(filepath.Dir(ownershipStore.LaunchFile()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, ownershipStore.LaunchFile()); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "agy")
	pathFixture(t, exe, []byte("fixture, never executed"), 0700)
	originalScript, err := buildCliLauncher(runtime.GOOS, exe, ownershipStore.LaunchFile(), 8321)
	if err != nil {
		t.Fatal(err)
	}
	pathFixture(t, GetDefaultCliLauncherPath(), []byte(originalScript), 0700)
	if err := enableCliLauncher(ownershipStore, 9000, exe); err == nil {
		t.Fatal("symlink receipt replacement unexpectedly succeeded")
	}
	data, err := os.ReadFile(GetDefaultCliLauncherPath())
	if err != nil || string(data) != originalScript {
		t.Fatalf("launcher rollback failed: %v", err)
	}
	data, err = os.ReadFile(target)
	if err != nil || string(data) != string(originalReceipt) {
		t.Fatalf("receipt target changed: %s %v", data, err)
	}
}

type launcherFailController struct{ calls int }

func (c *launcherFailController) GracefulTerminate(context.Context, int) error {
	c.calls++
	return errors.New("fixture graceful denied")
}
func (c *launcherFailController) ForceKillTree(context.Context, int) error {
	c.calls++
	return errors.New("fixture kill denied")
}

func TestHostLauncherPOSIXStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture executable")
	}
	dir := t.TempDir()
	ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(dir, "receipts"))
	previous := ownership.GetDefaultOwnershipStore()
	ownership.SetDefaultOwnershipStoreForTest(ownershipStore)
	t.Cleanup(func() { ownership.SetDefaultOwnershipStoreForTest(previous) })
	t.Setenv("CLOUD_CODE_URL", "inherited-stale")
	exe := filepath.Join(dir, "real app ! % ' &")
	pathFixture(t, exe, []byte("#!/bin/sh\nprintf '%s\\n' \"${CLOUD_CODE_URL-unset}\" \"$@\" > started\n"), 0700)
	manager := &ProcessManager{}
	manager.SetRemoteDebugLaunch(model.HostTypeApp, true)
	manager.SetCustomPaths(map[string]string{"app": exe})
	result, err := manager.ControlHostProcess(model.HostTypeApp, "start")
	if err != nil || !result.Success {
		t.Fatalf("start: %+v %v", result, err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		data, err := os.ReadFile(filepath.Join(dir, "started"))
		if err == nil && len(data) > 0 {
			if string(data) != "unset\n--remote-debugging-port=0\n" {
				t.Fatalf("unexpected app launch environment or arguments: %q", data)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("start returned success without executing fixture")
		}
		time.Sleep(10 * time.Millisecond)
	}
	manager.SetCustomPaths(map[string]string{"app": filepath.Join(dir, "missing")})
	if result, err := manager.ControlHostProcess(model.HostTypeApp, "start"); err == nil || result.Success {
		t.Fatalf("invalid custom entry silently fell back: %+v %v", result, err)
	}
}

func TestHostLauncherRestartAndChildEnvironment(t *testing.T) {
	scanErr := errors.New("fixture process query failed")
	launched := 0
	manager := &ProcessManager{
		scanProcesses:  func(context.Context) ([]ProcessSnapshot, error) { return nil, scanErr },
		launchHostHook: func(context.Context, model.HostType) error { launched++; return nil },
	}
	result, err := manager.ControlHostProcess(model.HostTypeApp, "restart")
	if err != nil || !result.Success || launched != 1 {
		t.Fatalf("restart blocked by query failure: %+v %v launched=%d", result, err, launched)
	}
	controller := &launcherFailController{}
	manager.controller = controller
	fixtureName := "antigravity"
	if runtime.GOOS == "windows" {
		fixtureName += ".exe"
	}
	fixtureExecutable := filepath.Join(t.TempDir(), fixtureName)
	pathFixture(t, fixtureExecutable, []byte("fixture, never executed"), 0700)
	manager.SetCustomPaths(map[string]string{string(model.HostTypeApp): fixtureExecutable})
	manager.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) {
		return []ProcessSnapshot{{PID: 12345, Executable: fixtureExecutable, CommandLine: fixtureExecutable, executablePath: fixtureExecutable, startTime: 100}}, nil
	}
	manager.verifyProcess = func(int) (processIdentity, error) {
		return processIdentity{start: 100, path: fixtureExecutable}, nil
	}
	result, err = manager.ControlHostProcess(model.HostTypeApp, "restart")
	if err != nil || !result.Success || controller.calls != 2 || launched != 2 {
		t.Fatalf("restart blocked by termination failure: %+v %v calls=%d launched=%d", result, err, controller.calls, launched)
	}
	// 宿主是 Electron 应用：Node / Electron 控制变量必须拦掉，否则
	// ELECTRON_RUN_AS_NODE=1 会让宿主以 Node 模式启动、立刻退出且不出窗口。
	// App / IDE / VSCode 都经过 hostLaunchCommandWithArgs，一处拦截全部生效。
	// 同时确认与宿主无关的变量（含大小写不同的普通变量、代理设置）照常转发。
	inherited := []string{
		"A=1",
		"PATH=C:\\Windows",
		"HTTPS_PROXY=http://127.0.0.1:7890",
		"cloud_code_url=external",
		"CLOUD_CODE_URL=stale",
		"ELECTRON_RUN_AS_NODE=1",
		"electron_run_as_node=1",
		"ELECTRON_ENABLE_LOGGING=1",
		"NODE_OPTIONS=--require=shim.cjs",
		"node_extra_ca_certs=C:\\stub.pem",
		"npm_config_registry=https://registry.npmjs.org",
	}
	for _, endpoint := range []string{"", "http://127.0.0.1:8321"} {
		cmd := hostLaunchCommandWithArgs(filepath.Join(t.TempDir(), "真实 ! % ' &.exe"), endpoint, inherited)
		expected := []string{"A=1", "PATH=C:\\Windows", "HTTPS_PROXY=http://127.0.0.1:7890"}
		if endpoint != "" {
			expected = append(expected, "CLOUD_CODE_URL="+endpoint)
		}
		if !reflect.DeepEqual(cmd.Env, expected) || cmd.Dir != filepath.Dir(cmd.Path) || len(cmd.Args) != 1 {
			t.Fatalf("child launch command not isolated: %+v", cmd)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitHostProcessesExited(ctx, []int{os.Getpid()}); !errors.Is(err, context.Canceled) {
		t.Fatalf("live process falsely confirmed exited: %v", err)
	}
}

func TestHostPathsDetectAllCoalescesConcurrentScans(t *testing.T) {
	scanErr := errors.New("fixture transient scan timeout")
	manager := NewHostManager()
	var calls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	manager.scanProcessesHook = func(ctx context.Context) ([]ProcessSnapshot, error) {
		n := calls.Add(1)
		if n == 1 {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if n <= 2 {
			return nil, scanErr
		}
		return []ProcessSnapshot{}, nil
	}

	type detectResult struct {
		statuses []model.HostDetailedStatus
		err      error
	}
	resCh := make(chan detectResult, 3)
	ports := []int{8321, 8321, 0}
	for _, p := range ports {
		port := p
		go func() {
			statuses, err := manager.DetectAllContext(context.Background(), port)
			resCh <- detectResult{statuses: statuses, err: err}
		}()
	}

	<-entered
	// 等待其余两个并发请求加入同一个 in-flight 探测。
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		manager.detectFlightMu.Lock()
		flightCount := len(manager.detectFlights)
		manager.detectFlightMu.Unlock()
		if flightCount == 1 {
			// 短暂让出调度，让 follower goroutine 停在 <-flight.done 上。
			time.Sleep(20 * time.Millisecond)
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)

	for i := 0; i < len(ports); i++ {
		res := <-resCh
		if !errors.Is(res.err, scanErr) || len(res.statuses) != 4 {
			t.Fatalf("coalesced result #%d = (%d statuses, %v), want (4, %v)", i, len(res.statuses), res.err, scanErr)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("concurrent DetectAllContext scans = %d, want 1", got)
	}

	// 上次失败未进缓存，结束飞行后新请求应重新扫描。
	if _, err := manager.DetectAllContext(context.Background(), 8321); !errors.Is(err, scanErr) {
		t.Fatalf("post-flight DetectAllContext err = %v, want %v", err, scanErr)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("post-flight scans = %d, want 2", got)
	}

	// 验证 leader 取消时，未取消的 follower 会自动接管并成功返回。
	leaderEntered := make(chan struct{})
	var leaderCalls atomic.Int32
	manager.scanProcessesHook = func(ctx context.Context) ([]ProcessSnapshot, error) {
		if leaderCalls.Add(1) == 1 {
			close(leaderEntered)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return []ProcessSnapshot{}, nil
	}
	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	leaderDone := make(chan error, 1)
	go func() {
		_, err := manager.DetectAllContext(leaderCtx, 8321)
		leaderDone <- err
	}()
	<-leaderEntered

	followerCtx, cancelFollower := context.WithCancel(context.Background())
	cancelFollower()
	if _, err := manager.DetectAllContext(followerCtx, 8321); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled follower err = %v, want context.Canceled", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	var followerRes detectResult
	go func() {
		defer wg.Done()
		followerRes.statuses, followerRes.err = manager.DetectAllContext(context.Background(), 8321)
	}()
	time.Sleep(20 * time.Millisecond)
	cancelLeader()

	if err := <-leaderDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("leader err = %v, want context.Canceled", err)
	}
	wg.Wait()
	if followerRes.err != nil || len(followerRes.statuses) != 4 {
		t.Fatalf("follower takeover = (%d statuses, %v), want (4, nil)", len(followerRes.statuses), followerRes.err)
	}
}
