package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

func TestHostTakeoverRestoreAndFailureRollback(t *testing.T) {
	t.Run("IDE settings are restored after takeover", func(t *testing.T) {
		dir := t.TempDir()
		settingsFile := filepath.Join(dir, "settings.json")
		original := "{\n  \"editor.fontSize\": 14,\n  \"http.proxy\": \"http://127.0.0.1:7890\"\n}\n"
		if err := os.WriteFile(settingsFile, []byte(original), 0o600); err != nil {
			t.Fatal(err)
		}

		ownership := NewHostOwnershipStore(filepath.Join(dir, "receipts"))
		if err := ownership.EnableIde(8321, settingsFile); err != nil {
			t.Fatalf("take over IDE: %v", err)
		}
		managed, err := os.ReadFile(settingsFile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(managed), `"jetski.cloudCodeUrl": "http://127.0.0.1:8321"`) ||
			!strings.Contains(string(managed), `"http.proxy": "http://127.0.0.1:7890"`) {
			t.Fatalf("takeover did not preserve user settings:\n%s", managed)
		}

		if err := ownership.DisableIde(settingsFile); err != nil {
			t.Fatalf("restore IDE: %v", err)
		}
		restored, err := os.ReadFile(settingsFile)
		if err != nil {
			t.Fatal(err)
		}
		if string(restored) != original {
			t.Fatalf("settings were not restored exactly:\nwant %q\n got %q", original, restored)
		}
		if receipt, err := ownership.ReadIdeReceipt(); err != nil || receipt != nil {
			t.Fatalf("restore must remove ownership receipt: receipt=%+v err=%v", receipt, err)
		}
	})

	t.Run("failed environment takeover rolls back receipt", func(t *testing.T) {
		ownership := NewHostOwnershipStore(t.TempDir())
		writeErr := errors.New("permission denied")
		SetSystemEnvHooksForTest(
			func() string { return "" },
			func(string) error { return writeErr },
			func() error { return nil },
		)
		t.Cleanup(func() { SetSystemEnvHooksForTest(nil, nil, nil) })

		err := ownership.EnableEnvironment(model.HostTypeIDE, 8321)
		if !errors.Is(err, writeErr) {
			t.Fatalf("takeover error = %v, want %v", err, writeErr)
		}
		if receipt, readErr := ownership.ReadEnvironmentReceipt(); readErr != nil || receipt != nil {
			t.Fatalf("failed takeover left managed state: receipt=%+v err=%v", receipt, readErr)
		}
	})

	t.Run("registry orders capabilities and rejects unsupported actions", func(t *testing.T) {
		var detected []string
		for i := range hostAdapters {
			adapter := &hostAdapters[i]
			if adapter.detectAll {
				detected = append(detected, adapter.hostType)
				if adapter.detect == nil || adapter.inject == nil || adapter.restore == nil {
					t.Fatalf("DetectAll adapter lacks a core capability: %+v", adapter)
				}
			}
		}
		if got, want := strings.Join(detected, ","), "app,extension,cli,ide"; got != want {
			t.Fatalf("DetectAll registry order = %q, want %q", got, want)
		}

		manager := NewHostManager()
		if _, err := manager.DetectHostChecked(model.HostTypeCursor, 8321); err == nil {
			t.Fatal("cursor detection unexpectedly succeeded")
		}
		if _, err := manager.DetectHostChecked(model.HostType("unknown"), 8321); err == nil {
			t.Fatal("unknown host detection unexpectedly succeeded")
		}
		status := manager.DetectHost(model.HostType("unknown"), 8321)
		if status.ConfigurationState != model.ConfigStateUnavailable || status.IntegrationState != model.IntegrationUnavailable || status.Name == "" {
			t.Fatalf("legacy DetectHost did not expose unsupported status: %+v", status)
		}
		if err := manager.InjectProxy(model.HostType("unknown"), 8321); err == nil {
			t.Fatal("unknown host injection unexpectedly succeeded")
		}
		if err := manager.RestoreProxy(model.HostType("unknown")); err == nil {
			t.Fatal("unknown host restore unexpectedly succeeded")
		}
	})

	t.Run("watcher lifecycle is idempotent", func(t *testing.T) {
		var calls atomic.Int32
		sampled := make(chan struct{})
		var sampledOnce sync.Once
		watcher := NewHostWatcher(func() []model.HostDetailedStatus {
			calls.Add(1)
			sampledOnce.Do(func() { close(sampled) })
			return nil
		}, time.Hour, nil)

		ctx, cancel := context.WithCancel(context.Background())
		watcher.StartContext(ctx)
		watcher.Start()
		select {
		case <-sampled:
		case <-time.After(time.Second):
			t.Fatal("watcher did not take initial sample")
		}
		cancel()
		watcher.Stop()
		watcher.Stop()
		if got := calls.Load(); got != 1 {
			t.Fatalf("watcher sampled %d times, want 1", got)
		}

		var stoppedCalls atomic.Int32
		stoppedWatcher := NewHostWatcher(func() []model.HostDetailedStatus {
			stoppedCalls.Add(1)
			return nil
		}, time.Hour, nil)
		stopped := make(chan struct{})
		go func() {
			stoppedWatcher.Stop()
			close(stopped)
		}()
		select {
		case <-stopped:
		case <-time.After(time.Second):
			t.Fatal("Stop before Start blocked")
		}
		stoppedWatcher.Start()
		time.Sleep(20 * time.Millisecond)
		if got := stoppedCalls.Load(); got != 0 {
			t.Fatalf("watcher started after Stop and sampled %d times", got)
		}
	})

	t.Run("CLI history BOM lines can be renamed and deleted", func(t *testing.T) {
		home := t.TempDir()
		historyFile := filepath.Join(home, ".gemini", "antigravity-cli", "history.jsonl")
		if err := os.MkdirAll(filepath.Dir(historyFile), 0o700); err != nil {
			t.Fatal(err)
		}
		writeHistory := func() {
			t.Helper()
			content := "\ufeff{\"conversationId\":\"session-123\",\"display\":\"old title\",\"timestamp\":1}\n" +
				"{\"conversationId\":\"session-456\",\"display\":\"keep\",\"timestamp\":2}\n"
			if err := os.WriteFile(historyFile, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		writeHistory()
		if !SyncHostSessionRename(model.SessionSourceCLI, "session-123", "new title", home, "") {
			t.Fatal("BOM-prefixed CLI history line was not renamed")
		}
		if got := session.ReadCliHistory(historyFile)["session-123"].Title; got != "new title" {
			t.Fatalf("renamed title = %q", got)
		}

		writeHistory()
		if !PurgeHostSession("session-123", home, "") {
			t.Fatal("BOM-prefixed CLI history line was not deleted")
		}
		history := session.ReadCliHistory(historyFile)
		if _, exists := history["session-123"]; exists {
			t.Fatal("deleted CLI conversation is still present")
		}
		if history["session-456"].Title != "keep" {
			t.Fatalf("unrelated CLI conversation changed: %+v", history["session-456"])
		}
	})
}
