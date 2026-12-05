//go:build !windows

package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestOwnershipWatcherStopsEnvironmentProbe(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("launchctl read path is macOS only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	ready := filepath.Join(home, "ready")
	dir := t.TempDir()
	writeOwnershipTestFile(t, filepath.Join(dir, "launchctl"), "#!/bin/sh\nprintf ready > '"+strings.ReplaceAll(ready, "'", "'\\''")+"'\nexec /bin/sleep 30\n")
	if err := os.Chmod(filepath.Join(dir, "launchctl"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	ownership.SetSystemEnvironmentHooksForTest(nil, func(string) error {
		t.Fatal("read must not write environment")
		return nil
	}, func() error {
		t.Fatal("read must not unset environment")
		return nil
	})
	t.Cleanup(func() { ownership.SetSystemEnvironmentHooksForTest(nil, nil, nil) })

	previous := ownership.GetDefaultOwnershipStore()
	ownership.SetDefaultOwnershipStoreForTest(ownership.NewHostOwnershipStore(filepath.Join(home, "receipts")))
	t.Cleanup(func() { ownership.SetDefaultOwnershipStoreForTest(previous) })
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
