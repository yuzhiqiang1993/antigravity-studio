package account

import (
	"context"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestSwitchRunningAppWithoutRestart(t *testing.T) {
	for _, tc := range []struct {
		name, initial, observed string
		delay                   time.Duration
		want                    model.AccountSwitchTargetStatus
	}{
		{"immediate", "old@example.com", "target@example.com", 0, model.SwitchTargetConfirmed},
		{"delayed", "old@example.com", "TARGET@example.com", 400 * time.Millisecond, model.SwitchTargetConfirmed},
		{"stale login", "target@example.com", "", 0, model.SwitchTargetConfigured},
		{"preferences only", "target@example.com", "target@example.com", 0, model.SwitchTargetConfigured},
		{"other login", "old@example.com", "other@example.com", 0, model.SwitchTargetPendingRestart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				home := credentialSandbox(t)
				api := &fakeSwitchCredentials{}
				c, account := switchSafetyCoordinator(t, home, api)
				path, err := statedb.ResolveAppStoragePath()
				if err != nil {
					t.Fatal(err)
				}
				write := func(email string, stamp int64) {
					writeCredentialFixture(t, path, []byte(`{"agy.onboarding.lastLoginUsername":"`+email+`"}`))
					if err := os.Chtimes(path, time.Unix(stamp, 0), time.Unix(stamp, 0)); err != nil {
						t.Fatal(err)
					}
				}
				write(tc.initial, 1)
				var running []host.ProcessSnapshot
				var due time.Time
				fixtures, controller := switchRestartFixture(t, home, c, func(context.Context) ([]host.ProcessSnapshot, error) {
					if !due.IsZero() && !time.Now().Before(due) {
						write(tc.observed, 2)
						due = time.Time{}
					}
					return running, nil
				})
				running = []host.ProcessSnapshot{fixtures[model.HostTypeApp]}
				api.onInject = func() {
					if tc.observed == "" {
						return
					}
					if tc.delay == 0 {
						write(tc.observed, 2)
					} else {
						due = time.Now().Add(tc.delay)
					}
				}
				report, err := c.ExecuteSwitchContext(t.Context(), model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil)
				if err != nil || !report.PrimaryAccountUpdated || controller.calls != 0 {
					t.Fatalf("unexpected switch or process control: %v", err)
				}
				item := report.Targets[model.HostTypeApp]
				if item.Status != tc.want {
					t.Fatalf("app status %s, want %s", item.Status, tc.want)
				}
				if tc.want != model.SwitchTargetPendingRestart && report.OverallStatus != model.SwitchOverallSuccess {
					t.Fatalf("unexpected warning: %s", report.OverallStatus)
				}
			})
		})
	}
}
