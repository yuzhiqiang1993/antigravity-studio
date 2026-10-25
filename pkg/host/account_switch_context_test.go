package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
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
}

func (p *switchDeniedController) GracefulTerminate(ctx context.Context, _ int) error {
	p.calls++
	p.values = append(p.values, ctx.Value(switchContextKey{}))
	if p.cancel != nil {
		p.cancel()
		return ctx.Err()
	}
	return p.err
}
func (p *switchDeniedController) ForceKillTree(ctx context.Context, _ int) error {
	p.calls++
	p.values = append(p.values, ctx.Value(switchContextKey{}))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return p.err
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
			processes := []ProcessSnapshot{{PID: 987654, CommandLine: "/fixture/Code.exe"}}
			c.hostManager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return processes, nil }
			c.processManager = &ProcessManager{controller: controller, scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return processes, nil }}
			report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartApp: true}, nil)
			if !errors.Is(err, expected) || report.OverallStatus != model.SwitchOverallError {
				t.Fatalf("termination failure not returned: %v", err)
			}
			if controller.calls != 2 {
				t.Fatalf("expected one graceful/force attempt for editor aliases, got %d", controller.calls)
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
