package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

type switchContextKey struct{}

type switchDeniedController struct {
	err    error
	cancel context.CancelFunc
	calls  int
	values []any
	pids   []int
}

func (p *switchDeniedController) GracefulTerminate(ctx context.Context, pid int) error {
	p.calls++
	p.pids = append(p.pids, pid)
	p.values = append(p.values, ctx.Value(switchContextKey{}))
	if p.cancel != nil {
		p.cancel()
		return ctx.Err()
	}
	return p.err
}
func (p *switchDeniedController) ForceKillTree(ctx context.Context, pid int) error {
	p.calls++
	p.pids = append(p.pids, pid)
	p.values = append(p.values, ctx.Value(switchContextKey{}))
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
	DefaultProcessManager.customPathsMu.RLock()
	previous := make(map[string]string, len(DefaultProcessManager.customPaths))
	for key, value := range DefaultProcessManager.customPaths {
		previous[key] = value
	}
	DefaultProcessManager.customPathsMu.RUnlock()
	t.Cleanup(func() { DefaultProcessManager.SetCustomPaths(previous) })
	DefaultProcessManager.SetCustomPaths(map[string]string{model.HostTypeApp: executable})
	coordinator := NewAccountSwitchCoordinator(nil)
	coordinator.hostManager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) {
		return []ProcessSnapshot{{PID: 42, CommandLine: `"` + executable + `"`, executablePath: actual, startTime: 100}}, nil
	}
	if got := coordinator.hostManager.customPath(model.HostTypeApp); got != executable {
		t.Fatalf("custom path not propagated: %q", got)
	}
	if running, err := coordinator.isHostRunningContext(context.Background(), model.HostTypeApp); err != nil || !running {
		t.Fatalf("custom process not detected: %v %v", running, err)
	}
}

func TestSwitchContextScanFailureStopsWrites(t *testing.T) {
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t, api)
	c, account := switchSafetyCoordinator(t, home)
	scanErr := errors.New("process scan unavailable")
	c.hostManager.scanProcessesHook = func(ctx context.Context) ([]ProcessSnapshot, error) {
		if ctx.Value(switchContextKey{}) != "request" {
			t.Fatal("scan lost request context")
		}
		return nil, scanErr
	}
	ctx := context.WithValue(context.Background(), switchContextKey{}, "request")
	report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil)
	if !errors.Is(err, scanErr) || report.OverallStatus != model.SwitchOverallError {
		t.Fatalf("scan error treated as not running: %v", err)
	}
	if api.injections != 0 || api.restores != 0 {
		t.Fatal("scan failure reached credential writes")
	}
	if _, err := os.Stat(primaryAppCliCredentialFile(home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("scan failure wrote credentials")
	}

	if _, err := c.verifySwitchTargetsContext(ctx, SwitchVerificationInput{ApplyToAppCli: true}); !errors.Is(err, scanErr) {
		t.Fatalf("verification swallowed scan error: %v", err)
	}
	if err := c.waitUntilRunningContext(ctx, model.HostTypeApp); !errors.Is(err, scanErr) {
		t.Fatalf("launch confirmation swallowed scan error: %v", err)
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
			home := credentialSandbox(t, api)
			c, account := switchSafetyCoordinator(t, home)
			ctx, cancel := context.WithCancel(context.WithValue(context.Background(), switchContextKey{}, "request"))
			defer cancel()
			controller := &switchDeniedController{err: errors.New("termination denied")}
			expected := controller.err
			if cancelled {
				controller.cancel = cancel
				expected = context.Canceled
			}
			processes := []ProcessSnapshot{{PID: 987654, CommandLine: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, executablePath: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, startTime: 100}}
			c.hostManager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return processes, nil }
			c.processManager = &ProcessManager{controller: controller, scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return processes, nil }, verifyProcess: func(int) (processIdentity, error) {
				return processIdentity{start: 100, path: processes[0].executablePath}, nil
			}}
			report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartVSCode: true}, nil)
			if !errors.Is(err, expected) || report.OverallStatus != model.SwitchOverallError {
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
			if api.injections != 0 || api.restores != 0 {
				t.Fatal("termination failure reached credentials")
			}
		})
	}
}

func TestSwitchAppAndVSCodeRestartAreIndependent(t *testing.T) {
	for _, vscode := range []bool{false, true} {
		name := "app only"
		if vscode {
			name = "VS Code only"
		}
		t.Run(name, func(t *testing.T) {
			credentials := &fakeSwitchCredentials{}
			home := credentialSandbox(t, credentials)
			c, account := switchSafetyCoordinator(t, home)
			paths := map[string]string{}
			var processes []ProcessSnapshot
			for i, host := range []string{model.HostTypeApp, model.HostTypeExtension} {
				executable := filepath.Join(home, host+"-fixture")
				if runtime.GOOS == "windows" {
					executable += ".exe"
				}
				pathFixture(t, executable, []byte("fixture, never executed"), 0700)
				resolved, err := filepath.EvalSymlinks(executable)
				if err != nil {
					t.Fatal(err)
				}
				paths[host] = executable
				processes = append(processes, ProcessSnapshot{PID: 2147483600 + i, CommandLine: `"` + resolved + `"`, executablePath: resolved, startTime: 100})
			}
			scan := func(context.Context) ([]ProcessSnapshot, error) { return processes, nil }
			controller := &switchDeniedController{err: errors.New("fixture stops before credentials")}
			c.hostManager.SetCustomPaths(paths)
			c.hostManager.scanProcessesHook = scan
			c.processManager = &ProcessManager{controller: controller, scanProcesses: scan, verifyProcess: func(pid int) (processIdentity, error) {
				return processIdentity{path: processes[pid-2147483600].executablePath, start: 100}, nil
			}}
			c.processManager.SetCustomPaths(paths)
			_, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartApp: !vscode, RestartVSCode: vscode}, nil)
			if err == nil || len(controller.pids) == 0 || credentials.injections != 0 {
				t.Fatal("restart fixture did not stop before credential writes")
			}
			wantPID := processes[0].PID
			if vscode {
				wantPID = processes[1].PID
			}
			for _, pid := range controller.pids {
				if pid != wantPID {
					t.Fatal("restart affected an unselected application")
				}
			}
		})
	}
}

func TestSwitchContextResidualLanguageServerStopsBeforeWrites(t *testing.T) {
	for _, tt := range []struct {
		name    string
		process ProcessSnapshot
		req     model.AccountSwitchRequest
	}{
		{"unresolved IDE hub", ProcessSnapshot{PID: 30, PPID: 99, CommandLine: `/tmp/agy --hub`, executablePath: `/tmp/agy`, startTime: 200}, model.AccountSwitchRequest{ApplyToIDE: true, RestartIDE: true}},
		{"VS Code extension", ProcessSnapshot{PID: 30, PPID: 1, CommandLine: `/home/test/.vscode/extensions/google.google-antigravity-1/bin/language_server`, executablePath: `/home/test/.vscode/extensions/google.google-antigravity-1/bin/language_server`, startTime: 200}, model.AccountSwitchRequest{ApplyToAppCli: true, RestartVSCode: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeSwitchCredentials{}
			home := credentialSandbox(t, api)
			c, account := switchSafetyCoordinator(t, home)
			scan := func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{tt.process}, nil }
			c.hostManager.scanProcessesHook = scan
			controller := &switchDeniedController{err: errors.New("fixture must not be signalled")}
			c.processManager = &ProcessManager{controller: controller, scanProcesses: scan}
			tt.req.TargetAccountID = account.ID
			report, err := c.ExecuteSwitchContext(context.Background(), tt.req, func(phase string) {
				if strings.HasPrefix(phase, "3/4") {
					t.Fatal("orphan language server reached credential writes")
				}
			})
			if err == nil || report.OverallStatus != model.SwitchOverallError || controller.calls != 0 || api.injections != 0 {
				t.Fatalf("orphan language server accepted: report=%+v err=%v signals=%d writes=%d", report, err, controller.calls, api.injections)
			}
		})
	}
}

func TestSwitchContextCountsStoppedCustomHost(t *testing.T) {
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t, api)
	c, account := switchSafetyCoordinator(t, home)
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
	controller := &switchDeniedController{}
	scans := 0
	c.processManager = &ProcessManager{
		controller: controller,
		scanProcesses: func(context.Context) ([]ProcessSnapshot, error) {
			scans++
			if scans == 1 {
				return []ProcessSnapshot{{PID: 2147483646, CommandLine: `"` + executable + `"`, executablePath: executable, startTime: 100}}, nil
			}
			return nil, nil
		},
		verifyProcess: func(int) (processIdentity, error) { return processIdentity{path: executable, start: 100}, nil },
	}
	c.processManager.SetCustomPaths(map[string]string{model.HostTypeApp: executable})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartApp: true}, func(phase string) {
		if strings.HasPrefix(phase, "3/4") {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || !report.AppWasRunning || controller.calls != 1 || api.injections != 0 {
		t.Fatalf("stopped custom host lost: report=%+v err=%v signals=%d writes=%d", report, err, controller.calls, api.injections)
	}
}

func TestSwitchContextCancellationRollsBackWithoutCancelledContext(t *testing.T) {
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t, api)
	c, account := switchSafetyCoordinator(t, home)
	primary := primaryAppCliCredentialFile(home)
	original := []byte(`{"email":"old@example.com","access_token":"old-token"}`)
	writeCredentialFixture(t, primary, original)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api.onInject = cancel
	report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil)
	if !errors.Is(err, context.Canceled) || report.OverallStatus != model.SwitchOverallError {
		t.Fatalf("cancellation not returned: %v", err)
	}
	if api.injections != 1 || api.restores != 1 || api.restoreContextErr != nil {
		t.Fatal("rollback used cancelled context or skipped attempted write")
	}
	got, err := os.ReadFile(primary)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("cancelled switch did not restore files")
	}

	captures := api.captures
	if _, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("pre-cancelled request accepted")
	}
	if api.captures != captures {
		t.Fatal("pre-cancelled request accessed credentials")
	}
}

func TestSwitchCommitFailureDoesNotRepeatStoreCompensation(t *testing.T) {
	home := credentialSandbox(t, &fakeSwitchCredentials{})
	c, account := switchSafetyCoordinator(t, home)
	accountFile := store.NewAppDataPaths(filepath.Join(home, "accounts")).AccountsFile()
	original, err := os.ReadFile(accountFile)
	if err != nil {
		t.Fatal(err)
	}
	// 阻止 mirror 的父目录创建，让真实 Store 的第二次写入失败。
	if err := os.WriteFile(store.NewAppDataPaths().SharedRuntimeDir(), []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot := &SwitchOriginalState{AccountStore: c.accountStore, PreviousActiveID: "stale"}
	report := &model.AccountSwitchReport{IDE: model.AccountSwitchTargetResult{Status: model.SwitchTargetNotRequested}, AppCli: model.AccountSwitchTargetResult{Status: model.SwitchTargetConfirmed}}
	account.Profile.Name = "changed"
	if err := c.commitVerifiedSwitch(report, account, true, snapshot); err == nil {
		t.Fatal("mirror failure accepted")
	}
	if snapshot.AccountWriteAttempted {
		t.Fatal("coordinator scheduled a second partial store rollback")
	}
	if err := snapshot.Rollback(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(accountFile)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("coordinator overwrote complete store compensation")
	}
}
