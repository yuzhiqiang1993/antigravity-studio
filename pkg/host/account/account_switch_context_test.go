package account

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/test/itemtable"
)

type switchContextKey struct{}

type switchDeniedController struct {
	err         error
	cancel      context.CancelFunc
	calls       int
	values      []string
	pids        []int
	onTerminate func(int)
}

func (p *switchDeniedController) GracefulTerminate(ctx context.Context, pid int) error {
	p.calls++
	p.pids = append(p.pids, pid)
	value, _ := ctx.Value(switchContextKey{}).(string)
	p.values = append(p.values, value)
	if p.cancel != nil {
		p.cancel()
		return ctx.Err()
	}
	if p.err == nil && p.onTerminate != nil {
		p.onTerminate(pid)
	}
	return p.err
}
func (p *switchDeniedController) ForceKillTree(ctx context.Context, pid int) error {
	p.calls++
	p.pids = append(p.pids, pid)
	value, _ := ctx.Value(switchContextKey{}).(string)
	p.values = append(p.values, value)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return p.err
}

func TestSwitchCoordinatorUsesCustomHostPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	name := "Renamed App"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable := filepath.Join(home, name)
	pathFixture(t, executable, []byte("fixture, never executed"), 0700)
	actual, err := filepath.EvalSymlinks(executable)
	if err != nil {
		t.Fatal(err)
	}
	receipts := ownership.NewHostOwnershipStore(home)
	pm := host.NewProcessManager(receipts)
	pm.SetCustomPaths(map[string]string{model.HostTypeApp: executable})
	coordinator := NewAccountSwitchCoordinator(nil, nil, nil, pm, receipts, NewSystemCredentials(&NoOpCredentialStore{}))
	coordinator.hostManager.SetProcessScanner(func(context.Context) ([]host.ProcessSnapshot, error) {
		return []host.ProcessSnapshot{host.NewTestProcessSnapshotFull(42, `"`+executable+`"`, actual, 100)}, nil
	})
	if got := coordinator.hostManager.CustomPath(model.HostTypeApp); got != executable {
		t.Fatalf("custom path not propagated: %q", got)
	}
	if pids, err := coordinator.hostManager.FindHostPIDsContext(context.Background(), model.HostTypeApp); err != nil || len(pids) == 0 {
		t.Fatalf("custom process not detected: %v %v", pids, err)
	}
}

func TestSwitchContextScanFailureContinuesCredentialWrites(t *testing.T) {
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, api)
	scanErr := errors.New("process scan unavailable")
	c.hostManager.SetProcessScanner(func(ctx context.Context) ([]host.ProcessSnapshot, error) {
		if ctx.Value(switchContextKey{}) != "request" {
			t.Fatal("scan lost request context")
		}
		return nil, scanErr
	})
	ctx := context.WithValue(context.Background(), switchContextKey{}, "request")
	report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil)
	if err != nil || report.OverallStatus != model.SwitchOverallWarning || report.Targets["app"].Status != model.SwitchTargetPendingRestart {
		t.Fatalf("scan uncertainty blocked switch or was hidden: report=%+v err=%v", report, err)
	}
	if api.injections != 1 || api.restores != 0 || !c.verifySharedCredentialToken(account) {
		t.Fatal("scan failure blocked independent credential writes")
	}

	if report.ErrorMessage == nil || !strings.Contains(*report.ErrorMessage, "需手动") || strings.Contains(*report.ErrorMessage, "shared_file") {
		t.Fatal("uncertain process scan did not produce a concise localized reminder")
	}
}

func TestSwitchContextFinalScanFailureDoesNotBlockWrites(t *testing.T) {
	for _, source := range []string{"host", "control"} {
		t.Run(source, func(t *testing.T) {
			credentials := &fakeSwitchCredentials{}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, credentials)
			controller := &switchDeniedController{err: errors.New("must not signal")}
			c.processManager.SetControllerAndScannerForTest(controller, nil)
			scanErr := errors.New("final process scan failed")
			beforeWrites := false
			scan := func(ctx context.Context) ([]host.ProcessSnapshot, error) {
				if ctx.Value(switchContextKey{}) != "request" {
					t.Fatal("final scan lost request context")
				}
				if beforeWrites {
					return nil, scanErr
				}
				return nil, nil
			}
			if source == "host" {
				c.hostManager.SetProcessScanner(scan)
			} else {
				c.processManager.SetControllerAndScannerForTest(nil, scan)
			}
			ctx := context.WithValue(context.Background(), switchContextKey{}, "request")
			report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, func(phase string) {
				if strings.HasPrefix(phase, "3/4") {
					beforeWrites = true
				}
			})
			if err != nil || report.OverallStatus != model.SwitchOverallWarning || controller.calls != 0 || credentials.injections != 1 || credentials.restores != 0 {
				t.Fatalf("final scan failure blocked known credential updates: report=%+v err=%v signals=%d writes=%d", report, err, controller.calls, credentials.injections)
			}
			if !c.verifySharedCredentialToken(account) {
				t.Fatal("final scan failure blocked shared credentials")
			}
		})
	}
}

func TestSwitchContextExtensionTerminationFailure(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		name := "denied"
		if cancelled {
			name = "cancelled"
		}
		t.Run(name, func(t *testing.T) {
			api := &fakeSwitchCredentials{}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, api)
			ctx, cancel := context.WithCancel(context.WithValue(context.Background(), switchContextKey{}, "request"))
			defer cancel()
			controller := &switchDeniedController{err: errors.New("termination denied")}
			var expected error
			if cancelled {
				controller.cancel = cancel
				expected = context.Canceled
			}
			processes := []host.ProcessSnapshot{host.NewTestProcessSnapshotFull(987654, `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, 100)}
			c.hostManager.SetProcessScanner(func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil })
			c.processManager = host.NewTestProcessManager(controller, func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil }, func(int) (host.ProcessIdentity, error) {
				return host.NewTestProcessIdentity(processes[0].ExecutablePath(), 100), nil
			})
			report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartVSCode: true}, nil)
			if !errors.Is(err, expected) || report.OverallStatus != model.SwitchOverallWarning {
				t.Fatalf("termination failure not returned: %v", err)
			}
			wantCalls := 2
			if cancelled {
				wantCalls = 1
			}
			if controller.calls != wantCalls {
				t.Fatalf("expected %d termination attempts, got %d", wantCalls, controller.calls)
			}
			for _, value := range controller.values {
				if value != "request" {
					t.Fatal("ProcessManager lost request context")
				}
			}
			if api.injections != 1 || api.restores != 0 || !c.verifySharedCredentialToken(account) {
				t.Fatal("termination failure rolled back independent credentials")
			}
		})
	}
}

func TestSwitchAppAndVSCodeRestartConsentIsIndependent(t *testing.T) {
	for _, vscode := range []bool{false, true} {
		name := "app only"
		if vscode {
			name = "VS Code only"
		}
		t.Run(name, func(t *testing.T) {
			credentials := &fakeSwitchCredentials{}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, credentials)
			paths := map[string]string{}
			var processes []host.ProcessSnapshot
			for i, hostName := range []string{model.HostTypeApp, model.HostTypeExtension} {
				executable := filepath.Join(home, hostName+"-fixture")
				if runtime.GOOS == "windows" {
					executable += ".exe"
				}
				pathFixture(t, executable, []byte("fixture, never executed"), 0700)
				resolved, err := filepath.EvalSymlinks(executable)
				if err != nil {
					t.Fatal(err)
				}
				paths[hostName] = executable
				processes = append(processes, host.NewTestProcessSnapshotFull(2147483600+i, `"`+resolved+`"`, resolved, 100))
			}
			scan := func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil }
			controller := &switchDeniedController{err: errors.New("fixture stops before credentials")}
			c.hostManager.SetCustomPaths(paths)
			c.hostManager.SetProcessScanner(scan)
			c.processManager = host.NewTestProcessManager(controller, scan, func(pid int) (host.ProcessIdentity, error) {
				return host.NewTestProcessIdentity(processes[pid-2147483600].ExecutablePath(), 100), nil
			})
			c.processManager.SetCustomPaths(paths)
			report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartApp: !vscode, RestartVSCode: vscode}, nil)
			acknowledged, unacknowledged := "app", "extension"
			ackPID := processes[0].PID
			if vscode {
				acknowledged, unacknowledged, ackPID = "extension", "app", processes[1].PID
			}
			if err != nil || report.OverallStatus != model.SwitchOverallWarning || report.Targets[acknowledged].Status != model.SwitchTargetPendingRestart ||
				report.Targets[unacknowledged].Status != model.SwitchTargetConfigured || controller.calls != 2 || credentials.injections != 1 {
				t.Fatalf("independent consent not respected: report=%+v err=%v signals=%d writes=%d", report, err, controller.calls, credentials.injections)
			}
			for _, pid := range controller.pids {
				if pid != ackPID {
					t.Fatal("unacknowledged host was signalled")
				}
			}
		})
	}
}

func TestSwitchContextResidualLanguageServerDoesNotBlockWrites(t *testing.T) {
	for _, tt := range []struct {
		name    string
		process host.ProcessSnapshot
		req     model.AccountSwitchRequest
	}{
		{"unresolved IDE hub", host.NewTestProcessSnapshotFull(30, `/tmp/agy --hub`, `/tmp/agy`, 200, 99), model.AccountSwitchRequest{ApplyToIDE: true, RestartIDE: true}},
		{"unknown CLI ownership", host.NewTestProcessSnapshotFull(30, `/tmp/agy --hub`, `/tmp/agy`, 200, 99), model.AccountSwitchRequest{ApplyToAppCli: true}},
		{"VS Code extension", host.NewTestProcessSnapshotFull(30, `/home/test/.vscode/extensions/google.google-antigravity-1/bin/language_server`, `/home/test/.vscode/extensions/google.google-antigravity-1/bin/language_server`, 200, 1), model.AccountSwitchRequest{ApplyToAppCli: true, RestartVSCode: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeSwitchCredentials{}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, api)
			scan := func(context.Context) ([]host.ProcessSnapshot, error) { return []host.ProcessSnapshot{tt.process}, nil }
			c.hostManager.SetProcessScanner(scan)
			controller := &switchDeniedController{err: errors.New("fixture must not be signalled")}
			c.processManager = host.NewTestProcessManager(controller, scan, nil)
			tt.req.TargetAccountID = account.ID
			report, err := c.ExecuteSwitchContext(context.Background(), tt.req, nil)
			if err != nil || report.OverallStatus != model.SwitchOverallWarning || controller.calls != 0 || api.injections != 1 || !c.verifySharedCredentialToken(account) {
				t.Fatalf("orphan language server blocked credentials or was signalled: report=%+v err=%v signals=%d writes=%d", report, err, controller.calls, api.injections)
			}
			if tt.name == "unknown CLI ownership" && report.Targets["cli"].Status != model.SwitchTargetPendingRestart {
				t.Fatal("unknown CLI ownership did not produce manual restart reminder")
			}
		})
	}
}

func TestSwitchContextCountsStoppedCustomHost(t *testing.T) {
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, api)
	name := "custom-app"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable := filepath.Join(home, name)
	pathFixture(t, executable, []byte("fixture, never executed"), 0700)
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		t.Fatal(err)
	}
	executable = resolved
	processes := []host.ProcessSnapshot{host.NewTestProcessSnapshotFull(2147483646, `"`+executable+`"`, executable, 100)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	controller := &switchDeniedController{onTerminate: func(int) { processes = nil; cancel() }}
	c.processManager = host.NewTestProcessManager(
		controller,
		func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil },
		func(int) (host.ProcessIdentity, error) { return host.NewTestProcessIdentity(executable, 100), nil },
	)
	c.processManager.SetCustomPaths(map[string]string{model.HostTypeApp: executable})
	report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartApp: true}, nil)
	if !errors.Is(err, context.Canceled) || !report.AppWasRunning || controller.calls != 1 || api.injections != 1 {
		t.Fatalf("stopped custom host lost: report=%+v err=%v signals=%d writes=%d", report, err, controller.calls, api.injections)
	}
}

// All executable paths are inert TempDir files; no test may signal or launch a real host.
func switchRestartFixture(t *testing.T, home string, c *AccountSwitchCoordinator, scan func(context.Context) ([]host.ProcessSnapshot, error)) (map[model.HostType]host.ProcessSnapshot, *switchDeniedController) {
	t.Helper()
	paths := make(map[string]string)
	fixtures := make(map[model.HostType]host.ProcessSnapshot)
	for i, hostName := range []model.HostType{model.HostTypeIDE, model.HostTypeApp, model.HostTypeVSCode, model.HostTypeCLI} {
		executable := filepath.Join(home, string(hostName)+"-fixture")
		if runtime.GOOS == "windows" {
			executable += ".exe"
		}
		pathFixture(t, executable, []byte("fixture, never executed"), 0700)
		resolved, err := filepath.EvalSymlinks(executable)
		if err != nil {
			t.Fatal(err)
		}
		paths[string(hostName)] = executable
		fixtures[hostName] = host.NewTestProcessSnapshotFull(2147483600+i, `"`+resolved+`"`, resolved, 100)
	}
	controller := &switchDeniedController{}
	c.hostManager.SetCustomPaths(paths)
	c.hostManager.SetProcessScanner(scan)
	c.processManager = host.NewTestProcessManager(controller, scan, func(pid int) (host.ProcessIdentity, error) {
		for _, process := range fixtures {
			if process.PID == pid {
				return host.ProcessIdentityForSnapshot(process), nil
			}
		}
		return host.ProcessIdentity{}, errors.New("unexpected fixture PID")
	}, func(context.Context, model.HostType) error { return errors.New("fixture resolve/launch denied") })
	c.processManager.SetCustomPaths(paths)
	return fixtures, controller
}

func TestSwitchContextRechecksRestartSafety(t *testing.T) {
	for _, tt := range []struct {
		name        string
		host        model.HostType
		phase       string
		stopFirst   model.HostType
		acknowledge bool
		controlOnly bool
	}{
		{name: "unacknowledged IDE", host: model.HostTypeIDE},
		{name: "unacknowledged App", host: model.HostTypeApp},
		{name: "unacknowledged VS Code", host: model.HostTypeVSCode},
		{name: "unacknowledged custom App found by control", host: model.HostTypeApp, controlOnly: true},
		{name: "running CLI", host: model.HostTypeCLI},
		{name: "IDE starts before termination", host: model.HostTypeIDE, phase: "2/4"},
		{name: "IDE starts before writes", host: model.HostTypeIDE, phase: "3/4"},
		{name: "App starts before writes", host: model.HostTypeApp, phase: "3/4"},
		{name: "VS Code starts before writes", host: model.HostTypeVSCode, phase: "3/4"},
		{name: "CLI starts before writes", host: model.HostTypeCLI, phase: "3/4"},
		{name: "VS Code starts before App termination", host: model.HostTypeVSCode, stopFirst: model.HostTypeIDE},
		{name: "IDE starts before VS Code termination", host: model.HostTypeIDE, stopFirst: model.HostTypeApp},
		{name: "CLI starts after IDE termination", host: model.HostTypeCLI, stopFirst: model.HostTypeIDE},
		{name: "acknowledged App reopens before writes", host: model.HostTypeApp, phase: "3/4", acknowledge: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			credentials := &fakeSwitchCredentials{}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, credentials)
			primary := resolveJetskiStandaloneTokenFile(home)
			original := []byte(`{"email":"previous@example.com","access_token":"previous-token"}`)
			writeCredentialFixture(t, primary, original)
			var processes []host.ProcessSnapshot
			fixtures, controller := switchRestartFixture(t, home, c, func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil })
			if tt.controlOnly {
				c.hostManager.SetProcessScanner(func(context.Context) ([]host.ProcessSnapshot, error) { return nil, nil })
			}
			req := model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true, RestartIDE: true, RestartApp: true, RestartVSCode: true}
			if !tt.acknowledge {
				switch tt.host {
				case model.HostTypeIDE:
					req.RestartIDE = false
				case model.HostTypeApp:
					req.RestartApp = false
				case model.HostTypeVSCode:
					req.RestartVSCode = false
				}
			}
			if tt.phase == "" && tt.stopFirst == "" {
				processes = []host.ProcessSnapshot{fixtures[tt.host]}
			}
			if tt.stopFirst != "" {
				processes = []host.ProcessSnapshot{fixtures[tt.stopFirst]}
				controller.onTerminate = func(pid int) {
					if pid != fixtures[tt.stopFirst].PID {
						t.Fatal("attempted to terminate an unacknowledged host or CLI")
					}
					processes = []host.ProcessSnapshot{fixtures[tt.host]}
				}
			}
			report, err := c.ExecuteSwitchContext(context.Background(), req, func(phase string) {
				if tt.phase != "" && strings.HasPrefix(phase, tt.phase) {
					processes = []host.ProcessSnapshot{fixtures[tt.host]}
				}
			})
			key := string(tt.host)
			if tt.host == model.HostTypeVSCode {
				key = "extension"
			}
			wantStatus, wantOverall := model.SwitchTargetConfigured, model.SwitchOverallSuccess
			if tt.stopFirst == model.HostTypeApp && tt.host == model.HostTypeIDE {
				wantStatus = model.SwitchTargetNotAvailable // 处理 IDE 时 App 尚未停止，IDE 还未出现
			}
			if tt.acknowledge {
				wantStatus = model.SwitchTargetPendingRestart
			}
			if tt.acknowledge || tt.stopFirst != "" {
				wantOverall = model.SwitchOverallWarning // 测试宿主无法重开
			}
			if err != nil || report.OverallStatus != wantOverall || report.Targets[key].Status != wantStatus || report.Targets[key].Message == nil {
				t.Fatalf("runtime result: %s/%s, want %s/%s, err=%v", report.OverallStatus, report.Targets[key].Status, wantOverall, wantStatus, err)
			}
			for _, pid := range controller.pids {
				if pid == fixtures[tt.host].PID && (!tt.acknowledge || tt.host == model.HostTypeCLI) {
					t.Fatal("unacknowledged host or CLI was terminated")
				}
			}
			if credentials.injections != 1 || credentials.restores != 0 || c.accountStore.GetActiveAccountID() != account.ID || !c.verifySharedCredentialToken(account) {
				t.Fatal("runtime uncertainty blocked or rolled back credentials")
			}
		})
	}
}

func TestSwitchContextRestartsOnlyRunningScopedHosts(t *testing.T) {
	for _, tt := range []struct {
		name string
		host model.HostType
	}{
		{name: "no running hosts"},
		{name: "IDE outside App CLI scope", host: model.HostTypeIDE},
	} {
		t.Run(tt.name, func(t *testing.T) {
			credentials := &fakeSwitchCredentials{}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, credentials)
			var processes []host.ProcessSnapshot
			fixtures, controller := switchRestartFixture(t, home, c, func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil })
			if tt.host != "" {
				processes = []host.ProcessSnapshot{fixtures[tt.host]}
			}
			report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartIDE: true, RestartApp: true, RestartVSCode: true}, nil)
			if err != nil || report.IDE.Status != model.SwitchTargetNotRequested || report.IDEWasRunning || report.AppWasRunning || controller.calls != 0 || credentials.injections != 1 || credentials.restores != 0 {
				t.Fatalf("idle/out-of-scope host affected switch: report=%+v err=%v signals=%d writes=%d", report, err, controller.calls, credentials.injections)
			}
		})
	}
}

func TestSwitchContextRestartFailurePreservesUpdatedCredentials(t *testing.T) {
	for _, hostName := range []model.HostType{model.HostTypeIDE, model.HostTypeApp, model.HostTypeVSCode} {
		t.Run(string(hostName), func(t *testing.T) {
			credentials := &fakeSwitchCredentials{}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, credentials)
			primary := resolveJetskiStandaloneTokenFile(home)
			original := []byte(`{"email":"previous@example.com","access_token":"previous-token"}`)
			writeCredentialFixture(t, primary, original)
			var processes []host.ProcessSnapshot
			fixtures, controller := switchRestartFixture(t, home, c, func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil })
			processes = []host.ProcessSnapshot{fixtures[hostName]}
			controller.onTerminate = func(pid int) {
				if pid != fixtures[hostName].PID {
					t.Fatal("terminated a different host")
				}
				processes = nil
			}
			req := model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, ApplyToIDE: hostName == model.HostTypeIDE, RestartIDE: true, RestartApp: true, RestartVSCode: true}
			reachedRestart := false
			c.processManager.SetLaunchHostHookForTest(func(_ context.Context, got model.HostType) error {
				reachedRestart = true
				if got == model.HostTypeExtension {
					got = model.HostTypeVSCode
				}
				if got != hostName {
					t.Fatal("restarted a different host")
				}
				return errors.New("fixture launch denied")
			})
			report, err := c.ExecuteSwitch(req, nil)
			if !reachedRestart || err != nil || report.ErrorMessage == nil || !strings.Contains(*report.ErrorMessage, "需手动") || report.OverallStatus != model.SwitchOverallWarning || controller.calls != 1 || credentials.injections != 1 || credentials.restores != 0 {
				t.Fatalf("automatic restart/rollback path not followed: report=%+v err=%v signals=%d writes=%d restores=%d", report, err, controller.calls, credentials.injections, credentials.restores)
			}
			if !report.PrimaryAccountUpdated || !c.verifySharedCredentialToken(account) || c.accountStore.GetActiveAccountID() != account.ID {
				t.Fatal("restart failure rolled back credentials or blocked the primary commit")
			}
		})
	}
}

func TestSwitchContextCancellationKeepsCompletedItems(t *testing.T) {
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, api)
	primary := resolveJetskiStandaloneTokenFile(home)
	original := []byte(`{"email":"old@example.com","access_token":"old-token"}`)
	writeCredentialFixture(t, primary, original)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api.onInject = cancel
	report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil)
	if !errors.Is(err, context.Canceled) || report.OverallStatus != model.SwitchOverallWarning {
		t.Fatalf("cancellation not returned: %v", err)
	}
	if api.injections != 1 || api.restores != 0 || !c.verifySharedCredentialToken(account) {
		t.Fatal("cancellation restored a successfully completed item")
	}

	captures := api.captures
	if _, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("pre-cancelled request accepted")
	}
	if api.captures != captures {
		t.Fatal("pre-cancelled request accessed credentials")
	}
}

func TestSwitchHostsCompleteIndependentlyWithUnknownOrReusedProcesses(t *testing.T) {
	for _, reuseIDE := range []bool{false, true} {
		t.Run(map[bool]string{false: "unknown hub", true: "reused IDE PID"}[reuseIDE], func(t *testing.T) {
			api := &fakeSwitchCredentials{}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, api)
			var processes []host.ProcessSnapshot
			fixtures, controller := switchRestartFixture(t, home, c, func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil })
			for _, hostName := range []model.HostType{model.HostTypeIDE, model.HostTypeApp, model.HostTypeVSCode, model.HostTypeCLI} {
				processes = append(processes, fixtures[hostName])
			}
			unknown := host.NewTestProcessSnapshotFull(2147483590, `/tmp/agy --hub`, `/tmp/agy`, 100, 99)
			processes = append(processes, unknown)
			for _, hostName := range []model.HostType{model.HostTypeIDE, model.HostTypeApp} {
				path, err := statedb.ResolveStateDbPath(hostName)
				if err != nil {
					t.Fatal(err)
				}
				db := itemtable.Open(t, path)
				itemtable.Exec(t, db, itemtable.Schema)
			}
			verify := c.processManager.VerifyProcessFuncForTest()
			c.processManager.SetVerifyProcessForTest(func(pid int) (host.ProcessIdentity, error) {
				identity, err := verify(pid)
				if reuseIDE && pid == fixtures[model.HostTypeIDE].PID {
					identity = identity.BumpStartForTest()
				}
				return identity, err
			})
			var order []string
			completedHosts := false
			controller.onTerminate = func(pid int) {
				if completedHosts {
					t.Fatal("host termination occurred after result stage")
				}
				for i, process := range processes {
					if process.PID == pid {
						order = append(order, "stop:"+process.ExecutablePath())
						processes = append(processes[:i], processes[i+1:]...)
						return
					}
				}
				t.Fatal("unknown process signalled")
			}
			var launched []model.HostType
			c.processManager.SetLaunchHostHookForTest(func(_ context.Context, hostName model.HostType) error {
				if completedHosts {
					t.Fatal("host launch occurred after result stage")
				}
				if !c.verifySharedCredentialToken(account) || api.injections != 1 {
					t.Fatal("reopened before shared credentials were updated once")
				}
				if hostName == model.HostTypeApp || hostName == model.HostTypeIDE {
					path, _ := statedb.ResolveStateDbPath(hostName)
					profile, err := statedb.NewSQLiteStateDbInjector().ReadProfile(context.Background(), path)
					if err != nil || profile == nil || profile.Email != account.Profile.Email {
						t.Fatal("reopened before native DB update")
					}
				}
				order = append(order, "launch:"+string(hostName))
				launched = append(launched, hostName)
				return nil
			})
			report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true, RestartIDE: true, RestartApp: true, RestartVSCode: true}, func(phase string) {
				if strings.HasPrefix(phase, "4/4") {
					if completedHosts {
						t.Fatal("result stage repeated")
					}
					completedHosts = true
				}
			})
			wantLaunches := 3
			if reuseIDE {
				wantLaunches = 2
			}
			if err != nil || len(launched) != wantLaunches || report.OverallStatus != model.SwitchOverallWarning || c.accountStore.GetActiveAccountID() != account.ID {
				t.Fatalf("one host/unknown process blocked others: report=%+v err=%v launches=%v", report, err, launched)
			}
			for _, pid := range controller.pids {
				if pid == unknown.PID || pid == fixtures[model.HostTypeCLI].PID || (reuseIDE && pid == fixtures[model.HostTypeIDE].PID) {
					t.Fatal("unsafe PID signalled")
				}
			}
			for i := 0; i < len(order); i += 2 {
				if !strings.HasPrefix(order[i], "stop:") || !strings.HasPrefix(order[i+1], "launch:") {
					t.Fatalf("not completed per host: %v", order)
				}
			}
			if report.Targets["cli"].Status != model.SwitchTargetPendingRestart || api.restores != 0 {
				t.Fatal("CLI was not left for manual restart, or successful writes were restored")
			}
			// 手动控制只处理已确认身份的宿主主进程；未知进程不进入目标，也不阻断关闭。
			targets, err := c.processManager.FindHostProcessesContext(context.Background(), model.HostTypeIDE)
			if err != nil {
				t.Fatalf("manual control rejected unknown ownership: %v", err)
			}
			for _, process := range targets {
				if process.PID == unknown.PID {
					t.Fatal("unknown process became a manual termination target")
				}
			}
		})
	}
}

func TestSwitchWaitingForCoordinatorMutexCanCancel(t *testing.T) {
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, api)
	c.mu.Lock()
	defer c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("mutex wait did not cancel: %v", err)
	}
	if api.captures != 0 {
		t.Fatal("cancelled mutex wait accessed credentials")
	}
}

func TestSwitchCommitFailureDoesNotRepeatStoreCompensation(t *testing.T) {
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, &fakeSwitchCredentials{})
	accountFile := store.NewAppDataPaths(filepath.Join(home, "accounts")).AccountsFile()
	original, err := os.ReadFile(accountFile)
	if err != nil {
		t.Fatal(err)
	}
	// 阻止 mirror 的父目录创建，让真实 Store 的第二次写入失败。
	if err := os.WriteFile(store.NewAppDataPaths().SharedRuntimeDir(), []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil)
	if err != nil || report.PrimaryAccountUpdated || report.OverallStatus != model.SwitchOverallWarning || report.ErrorMessage == nil || !strings.Contains(*report.ErrorMessage, "主账号未更新") {
		t.Fatalf("commit failure not reported as partial completion: report=%+v err=%v", report, err)
	}
	if !c.verifySharedCredentialToken(account) {
		t.Fatal("store failure rolled back external credentials")
	}
	got, err := os.ReadFile(accountFile)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("coordinator overwrote complete store compensation")
	}
}
