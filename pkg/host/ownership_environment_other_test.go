//go:build !windows

package host

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func fakeOwnershipLaunchctl(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	writeOwnershipTestFile(t, filepath.Join(dir, "launchctl"), "#!/bin/sh\n"+body)
	if err := os.Chmod(filepath.Join(dir, "launchctl"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	SetSystemEnvironmentHooksForTest(nil, func(string) error {
		t.Fatal("read must not write environment")
		return nil
	}, func() error {
		t.Fatal("read must not unset environment")
		return nil
	})
	t.Cleanup(func() { SetSystemEnvironmentHooksForTest(nil, nil, nil) })
}

func TestOwnershipLaunchctlReadCancellation(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("launchctl read path is macOS only")
	}
	ready := filepath.Join(t.TempDir(), "ready")
	fakeOwnershipLaunchctl(t, "printf ready > '"+strings.ReplaceAll(ready, "'", "'\\''")+"'\nexec /bin/sleep 30\n")
	s := NewHostOwnershipStore(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		value, exists, err := s.ReadExternalSystemUrlCheckedContext(ctx)
		if value != "" || exists {
			done <- errors.New("canceled command returned an environment value")
			return
		}
		done <- err
	}()
	startup := time.NewTimer(3 * time.Second)
	defer startup.Stop()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			t.Fatalf("read returned before cancellation: %v", err)
		case <-startup.C:
			t.Fatal("fake launchctl did not start")
		case <-poll.C:
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("parent cancellation lost: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("read waited for its own timeout instead of parent cancellation")
	}
}

func TestOwnershipWatcherStopsEnvironmentProbe(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("launchctl read path is macOS only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	ready := filepath.Join(home, "ready")
	fakeOwnershipLaunchctl(t, "printf ready > '"+strings.ReplaceAll(ready, "'", "'\\''")+"'\nexec /bin/sleep 30\n")
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(NewHostOwnershipStore(filepath.Join(home, "receipts")))
	t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
	gui := filepath.Join(home, "Antigravity.app", "Contents", "MacOS", "Antigravity")
	pathFixture(t, gui, []byte("fixture, never executed"), 0700)
	manager := NewHostManager()
	manager.SetCustomPaths(map[string]string{model.HostTypeApp: gui})
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{}, nil }
	probeResult := make(chan error, 1)
	watcher := NewHostWatcherWithContext(func(ctx context.Context) []model.HostDetailedStatus {
		status, err := manager.DetectHostContext(ctx, model.HostTypeApp, 8321)
		probeResult <- err
		return []model.HostDetailedStatus{status}
	}, time.Hour, nil)
	watcher.Start()
	defer watcher.Stop()
	deadline := time.After(3 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		select {
		case err := <-probeResult:
			t.Fatalf("probe did not reach environment command: %v", err)
		case <-deadline:
			t.Fatal("fake environment command did not start")
		case <-time.After(10 * time.Millisecond):
		}
	}
	stopped := make(chan struct{})
	go func() { watcher.Stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("watcher Stop did not cancel in-flight environment read")
	}
	if err := <-probeResult; !errors.Is(err, context.Canceled) {
		t.Fatalf("detector lost cancellation: %v", err)
	}
}

func TestOwnershipLaunchctlReadStates(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("launchctl read path is macOS only")
	}
	for _, tc := range []struct {
		name, body, value string
		exists, wantErr   bool
	}{
		{name: "missing", body: "exit 1\n"},
		{name: "empty", body: "printf '\\n'\n", exists: true},
		{name: "whitespace", body: "printf '  external\\n\\n'\n", value: "  external\n", exists: true},
		{name: "denied", body: "printf denied >&2\nexit 1\n", wantErr: true},
		{name: "other failure", body: "exit 2\n", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeOwnershipLaunchctl(t, tc.body)
			s := NewHostOwnershipStore(t.TempDir())
			for _, read := range []func() (string, bool, error){
				func() (string, bool, error) { return s.ReadExternalSystemUrlCheckedContext(context.Background()) },
				s.ReadExternalSystemUrlChecked,
			} {
				value, exists, err := read()
				if value != tc.value || exists != tc.exists || (err != nil) != tc.wantErr {
					t.Fatalf("unexpected launchctl state: %q %v %v", value, exists, err)
				}
				if tc.wantErr {
					var exit *exec.ExitError
					if !errors.As(err, &exit) {
						t.Fatalf("command error lost: %v", err)
					}
				}
			}
		})
	}
}
