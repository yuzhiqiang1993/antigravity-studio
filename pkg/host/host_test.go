package host

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

func TestHostManagerSharesInjectedProcessScanner(t *testing.T) {
	manager := NewHostManager()
	scans := 0
	manager.SetProcessScanner(func(ctx context.Context) ([]ProcessSnapshot, error) {
		scans++
		return nil, ctx.Err()
	})
	ctx := context.Background()
	if _, err := manager.scanHostsContext(ctx); err != nil {
		t.Fatal(err)
	}
	if candidates, err := manager.GetConnectRPCHandler().DiscoverLanguageServers(ctx); err != nil || len(candidates) != 0 {
		t.Fatalf("injected RPC discovery = %v, %v", candidates, err)
	}
	cdp := NewCDPManager()
	defer cdp.Close()
	cdp.SetHostManager(manager)
	if running := cdp.detectRunningHosts(ctx); len(running) != 0 {
		t.Fatalf("injected CDP discovery = %v", running)
	}
	if scans != 3 {
		t.Fatalf("process scanner calls = %d, want host, RPC and CDP", scans)
	}
}

func TestVSCodeRunningProcessIdentity(t *testing.T) {
	for _, tt := range []struct {
		name, command string
		want          bool
	}{
		{"mac stable", `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, true},
		{"mac insiders", `/Applications/Visual Studio Code - Insiders.app/Contents/MacOS/Electron`, true},
		{"unsupported mac codium", `/Applications/VSCodium.app/Contents/MacOS/Electron`, false},
		{"mac code executable", `/Applications/Visual Studio Code.app/Contents/MacOS/Code`, true},
		{"windows stable", `"C:\Program Files\Microsoft VS Code\Code.exe"`, true},
		{"windows insiders", `"C:\Program Files\Microsoft VS Code Insiders\Code - Insiders.exe"`, true},
		{"linux stable", `/usr/share/code/code`, true},
		{"linux insiders", `/usr/bin/code-insiders`, true},
		{"unsupported linux oss", `/usr/bin/code-oss`, false},
		{"unsupported linux codium", `/usr/bin/codium`, false},
		{"bare executable", `code`, true},
		{"codex CLI", `/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex`, false},
		{"codex service", `/Applications/ChatGPT.app/Contents/Frameworks/Codex Framework.framework/Helpers/Codex (Service).app/Contents/MacOS/Codex (Service)`, false},
		{"code signing helper", `/System/Library/Frameworks/Security.framework/Versions/A/XPCServices/com.apple.CodeSigningHelper.xpc/Contents/MacOS/com.apple.CodeSigningHelper`, false},
		{"code in parent path", `/home/code/project/bin/node`, false},
		{"codex runtime", `/Users/test/.codex/runtime/bin/node`, false},
		{"workspace argument", `/usr/bin/node /tmp/vscode/workspace.js`, false},
		{"other electron app", `/Applications/Other.app/Contents/MacOS/Electron`, false},
		{"mac helper without main", `/Applications/Visual Studio Code.app/Contents/Frameworks/Code Helper.app/Contents/MacOS/Code Helper --type=utility`, false},
		{"windows helper without main", `"C:\Program Files\Microsoft VS Code\Code.exe" --type=renderer`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			snapshot := ProcessSnapshot{CommandLine: tt.command}
			hostType, ok := ClassifyHost(snapshot)
			if got := ok && hostType == model.HostTypeVSCode; got != tt.want {
				t.Errorf("VS Code running = %v (%s), want %v", got, hostType, tt.want)
			}
			if got := isVsCodeMainProcess(snapshot); got != tt.want {
				t.Errorf("VS Code control target = %v, want %v", got, tt.want)
			}
		})
	}

	// Both status discovery and process control must ignore unrelated code-named processes.
	snapshots := []ProcessSnapshot{
		{PID: 900001, CommandLine: `/usr/local/bin/codex`},
		{PID: 900002, CommandLine: `/usr/libexec/CodeSigningHelper`},
	}
	scan := func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
	manager := &HostManager{scanProcessesHook: scan}
	controller := &ProcessManager{scanProcesses: scan}
	for _, running := range []bool{false, true} {
		if running {
			snapshots = append(snapshots, ProcessSnapshot{PID: 900003, CommandLine: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, executablePath: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, startTime: 100})
		}
		status, err := manager.scanHostsContext(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		pids, err := controller.findHostPidsContext(context.Background(), model.HostTypeExtension)
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if running {
			want = 1
		}
		if len(status.pidsFor(model.HostTypeVSCode)) != want || len(pids) != want {
			t.Fatalf("running=%v: detected=%v, control=%v", running, status.pidsFor(model.HostTypeVSCode), pids)
		}
	}
}

func TestAppInstanceLock(t *testing.T) {
	const helperDirEnv = "ANTIGRAVITY_INSTANCE_LOCK_TEST_DIR"
	if dir := os.Getenv(helperDirEnv); dir != "" {
		lock := &AppInstanceLock{}
		if !lock.TryAcquire(filepath.Join(dir, "app.lock"), 0) {
			t.Fatal("helper failed to acquire instance lock")
		}
		defer lock.Release()
		if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		waitForTestFile(t, filepath.Join(dir, "release"))
		return
	}

	for _, kill := range []bool{false, true} {
		name := "normal release"
		if kill {
			name = "process killed"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "app.lock")
			cmd := exec.Command(os.Args[0], "-test.run=^TestAppInstanceLock$")
			cmd.Env = append(os.Environ(), helperDirEnv+"="+dir)
			var output bytes.Buffer
			cmd.Stdout = &output
			cmd.Stderr = &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			finished := false
			t.Cleanup(func() {
				if !finished {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			})
			waitForTestFile(t, filepath.Join(dir, "ready"))

			lock := &AppInstanceLock{}
			t.Cleanup(lock.Release)
			if lock.TryAcquire(path, 0) || lock.IsLockHeld() {
				t.Fatal("another process already holds the instance lock")
			}
			if kill {
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			err := cmd.Wait()
			finished = true
			if !kill && err != nil {
				t.Fatalf("helper failed: %v\n%s", err, output.String())
			}
			if !lock.TryAcquire(path, 1000) || !lock.IsLockHeld() {
				t.Fatal("instance lock was not released after holder exited")
			}
			if !lock.TryAcquire(path, 0) {
				t.Fatal("acquiring an already held instance lock must be idempotent")
			}
			contender := &AppInstanceLock{}
			t.Cleanup(contender.Release)
			if contender.TryAcquire(path, 0) {
				t.Fatal("a separate handle must not acquire a held lock")
			}
			lock.Release()
			lock.Release()
			if lock.IsLockHeld() || !contender.TryAcquire(path, 0) {
				t.Fatal("explicit release did not make the lock available")
			}
		})
	}
}

func TestCheckProxyInSettings(t *testing.T) {
	for _, tt := range []struct {
		name, content string
		want          bool
	}{
		{"top-level endpoint", `{"jetski.cloudCodeUrl":"http://127.0.0.1:8321"}`, true},
		{"escaped endpoint", `{"jetski.cloudCodeUrl":"http://127.0.0.\u0031:8321"}`, true},
		{"formatted endpoint", "{\n  \"jetski.cloudCodeUrl\": \"http://127.0.0.1:8321\"\n}", true},
		{"JSONC comments and trailing comma", "{\n// IDE endpoint\n\"jetski.cloudCodeUrl\": /* managed */ \"http://127.0.0.1:8321\",\n}", true},
		{"unrelated field", `{"http.proxy":"http://127.0.0.1:8321"}`, false},
		{"comment only", "{\n// \"jetski.cloudCodeUrl\": \"http://127.0.0.1:8321\"\n}", false},
		{"nested key", `{"nested":{"jetski.cloudCodeUrl":"http://127.0.0.1:8321"}}`, false},
		{"port prefix", `{"jetski.cloudCodeUrl":"http://127.0.0.1:83210"}`, false},
		{"different scheme", `{"jetski.cloudCodeUrl":"https://127.0.0.1:8321"}`, false},
		{"endpoint suffix", `{"jetski.cloudCodeUrl":"http://127.0.0.1:8321/path"}`, false},
		{"null endpoint", `{"jetski.cloudCodeUrl":null}`, false},
		{"array instead of object", `[{"jetski.cloudCodeUrl":"http://127.0.0.1:8321"}]`, false},
		{"invalid JSONC missing comma", `{"jetski.cloudCodeUrl":"http://127.0.0.1:8321" "other":true}`, false},
		{"invalid JSONC unterminated comment", `{"jetski.cloudCodeUrl":"http://127.0.0.1:8321" /* unfinished`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			settingsFile := filepath.Join(t.TempDir(), "settings.json")
			writeOwnershipTestFile(t, settingsFile, tt.content)
			if got := checkProxyInSettings(settingsFile, 8321); got != tt.want {
				t.Fatalf("checkProxyInSettings = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHostRestoreIDEGatewaySettings(t *testing.T) {
	for _, tt := range []struct {
		name, endpoint string
		withReceipt    bool
	}{
		{"gateway without receipt", "http://127.0.0.1:8321", false},
		{"gateway already in receipt original content", "http://127.0.0.1:8321", true},
		{"original empty endpoint", "", true},
		{"original external endpoint", "https://custom.example.test", true},
		{"original other local port", "http://127.0.0.1:8322", true},
		{"external endpoint", "https://custom.example.test", false},
		{"another local port", "http://127.0.0.1:8322", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME", "ANTIGRAVITY_STUDIO_HOME"} {
				t.Setenv(key, home)
			}
			t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", filepath.Join(home, "config.json"))
			ownership := NewHostOwnershipStore(filepath.Join(home, "receipts"))
			previous := GetDefaultOwnershipStore()
			SetDefaultOwnershipStoreForTest(ownership)
			t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
			fakeOwnershipEnvironment(t, "", false)
			settingsFile, err := hostSettingsPath(model.HostTypeIDE)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(settingsFile), 0o700); err != nil {
				t.Fatal(err)
			}
			original := `{"editor.fontSize":14,"http.proxy":"http://127.0.0.1:8321","nested":{"jetski.cloudCodeUrl":"http://127.0.0.1:8321"},"jetski.cloudCodeUrl":"` + tt.endpoint + `"}`
			writeOwnershipTestFile(t, settingsFile, original)
			if tt.withReceipt {
				if err := ownership.EnableIde(8321, settingsFile); err != nil {
					t.Fatal(err)
				}
			}
			receipt, err := ownership.ReadIdeReceipt()
			if err != nil || (receipt != nil) != tt.withReceipt {
				t.Fatalf("unexpected initial IDE receipt: %+v, %v", receipt, err)
			}
			if tt.withReceipt && receipt.OriginalContent != original {
				t.Fatalf("fixture lost original gateway settings: %q", receipt.OriginalContent)
			}
			isGateway := tt.endpoint == "http://127.0.0.1:8321"
			if got, wantManaged := checkProxyInSettings(settingsFile, 8321), tt.withReceipt || isGateway; got != wantManaged {
				t.Fatalf("initial managed endpoint = %v, want %v", got, wantManaged)
			}

			manager := NewHostManager()
			emptyScan := func(context.Context) ([]ProcessSnapshot, error) { return nil, nil }
			manager.scanProcessesHook = emptyScan
			manager.connectRPCHandler.scanProcesses = emptyScan
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var want map[string]any
			if err := json.Unmarshal([]byte(original), &want); err != nil {
				t.Fatal(err)
			}
			if isGateway {
				delete(want, "jetski.cloudCodeUrl")
			}
			for attempt := 1; attempt <= 2; attempt++ {
				if err := manager.RestoreProxyContext(ctx, model.HostTypeIDE, 8321); err != nil {
					t.Fatalf("restore attempt %d: %v", attempt, err)
				}
				var got map[string]any
				if err := json.Unmarshal([]byte(readOwnershipTestFile(t, settingsFile)), &got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("restore attempt %d changed unrelated settings or kept the gateway: got %#v, want %#v", attempt, got, want)
				}
				if receipt, err := ownership.ReadIdeReceipt(); err != nil || receipt != nil {
					t.Fatalf("restore attempt %d left an IDE receipt: %+v, %v", attempt, receipt, err)
				}
				status, err := manager.DetectHostContext(ctx, model.HostTypeIDE, 8321)
				if err != nil || status.IntegrationState != model.IntegrationDirect {
					t.Fatalf("restore attempt %d did not leave IDE direct: %+v, %v", attempt, status, err)
				}
			}
		})
	}
}

func TestHostRestoreSerializesWithReconciliation(t *testing.T) {
	for _, operation := range []string{"reapply", "rebroadcast"} {
		t.Run(operation, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME", "ANTIGRAVITY_STUDIO_HOME"} {
				t.Setenv(key, home)
			}
			t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", filepath.Join(home, "config.json"))
			ownership := NewHostOwnershipStore(filepath.Join(home, "receipts"))
			previous := GetDefaultOwnershipStore()
			SetDefaultOwnershipStoreForTest(ownership)
			t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
			env := fakeOwnershipEnvironment(t, "", false)
			settingsFile, err := hostSettingsPath(model.HostTypeIDE)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(settingsFile), 0o700); err != nil {
				t.Fatal(err)
			}
			original := `{"http.proxy":"http://127.0.0.1:8321"}`
			writeOwnershipTestFile(t, settingsFile, original)
			if err := ownership.EnableIde(8321, settingsFile); err != nil {
				t.Fatal(err)
			}
			if err := ownership.EnableLaunchIntegration(model.HostTypeIDE, 8321); err != nil {
				t.Fatal(err)
			}
			if err := ownership.EnableEnvironment(model.HostTypeIDE, 8321); err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			entered, release := make(chan struct{}), make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			var wg sync.WaitGroup
			defer func() { cancel(); unblock(); wg.Wait() }()
			var scans atomic.Int32
			scan := func(ctx context.Context) ([]ProcessSnapshot, error) {
				if scans.Add(1) == 1 {
					close(entered)
					select {
					case <-release:
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				}
				return []ProcessSnapshot{{PID: 11, CommandLine: `/opt/custom/extensions/antigravity/bin/language_server --csrf_token=fixture`}}, nil
			}
			manager := NewHostManager()
			manager.scanProcessesHook = scan
			h := manager.connectRPCHandler
			h.scanProcesses = scan
			h.findListeningPorts = func(context.Context, int) ([]int, error) { return []int{10011}, nil }
			var endpoint atomic.Value
			endpoint.Store("http://127.0.0.1:8321")
			h.httpClient = &http.Client{Transport: lsTestTransport(func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/SetCloudCodeURL") {
					var payload struct {
						URL string `json:"url"`
					}
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						return nil, err
					}
					endpoint.Store(payload.URL)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			})}
			backgroundDone := make(chan error, 1)
			wg.Add(1)
			go func() {
				defer wg.Done()
				if operation == "reapply" {
					backgroundDone <- manager.ReapplyActiveIntegrationsContext(ctx, 8321)
				} else {
					_, err := manager.RebroadcastActiveIntegrationsContext(ctx, 8321)
					backgroundDone <- err
				}
			}()
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal("background reconciliation did not enter scanning")
			}

			// The blocked scan holds the whole integration operation, not just a store call.
			waiting, stopWaiting := context.WithTimeout(ctx, 50*time.Millisecond)
			err = manager.RestoreProxyContext(waiting, model.HostTypeIDE, 8321)
			stopWaiting()
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("restore must cancel while waiting for reconciliation: %v", err)
			}
			if got := scans.Load(); got != 1 {
				t.Errorf("restore scanned before acquiring the integration lock: scans=%d", got)
			}
			restoreDone := make(chan error, 1)
			wg.Add(1)
			go func() {
				defer wg.Done()
				restoreDone <- manager.RestoreProxyContext(ctx, model.HostTypeIDE, 8321)
			}()
			unblock()
			for _, done := range []<-chan error{backgroundDone, restoreDone} {
				select {
				case err := <-done:
					if err != nil {
						t.Fatal(err)
					}
				case <-ctx.Done():
					t.Fatal("reconciliation/restore did not finish")
				}
			}
			if got := endpoint.Load(); got != DefaultCloudCodeEndpoint {
				t.Errorf("reconciliation reconnected the restored IDE: %v", got)
			}
			if got := readOwnershipTestFile(t, settingsFile); got != original || checkProxyInSettings(settingsFile, 8321) {
				t.Errorf("restored IDE must be direct without losing unrelated settings: %s", got)
			}
			if receipt, err := ownership.ReadIdeReceipt(); err != nil || receipt != nil {
				t.Errorf("IDE receipt survived restore: %+v, %v", receipt, err)
			}
			if receipt, err := ownership.ReadLaunchReceipt(); err != nil || receipt != nil {
				t.Errorf("launch receipt survived restore: %+v, %v", receipt, err)
			}
			if receipt, err := ownership.ReadEnvironmentReceipt(); err != nil || receipt != nil || env.exists {
				t.Errorf("environment ownership survived restore: %+v, %v, exists=%v", receipt, err, env.exists)
			}
		})
	}
}

func TestHostTakeoverRestoreAndFailureRollback(t *testing.T) {
	t.Run("IDE settings are restored after takeover", func(t *testing.T) {
		dir := t.TempDir()
		settingsFile := filepath.Join(dir, "settings.json")
		original := "{\n  \"editor.fontSize\": 14,\n  \"http.proxy\": \"http://127.0.0.1:8321\"\n}\n"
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
			!strings.Contains(string(managed), `"http.proxy": "http://127.0.0.1:8321"`) {
			t.Fatalf("takeover did not preserve user settings:\n%s", managed)
		}
		if !checkProxyInSettings(settingsFile, 8321) {
			t.Fatal("managed IDE endpoint was not detected")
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
		if checkProxyInSettings(settingsFile, 8321) {
			t.Fatal("unrelated gateway address kept the restored IDE managed")
		}
		if receipt, err := ownership.ReadIdeReceipt(); err != nil || receipt != nil {
			t.Fatalf("restore must remove ownership receipt: receipt=%+v err=%v", receipt, err)
		}
	})

	t.Run("failed environment takeover retains recovery receipt", func(t *testing.T) {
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
		if receipt, readErr := ownership.ReadEnvironmentReceipt(); readErr != nil || receipt == nil || receipt.OriginalEndpoint != nil {
			t.Fatalf("failed takeover lost recovery evidence: receipt=%+v err=%v", receipt, readErr)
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

		if len(hostAdapters) != 4 {
			t.Fatalf("registered %d hosts, want only the four supported hosts", len(hostAdapters))
		}
		if alias, ok := registeredHostAdapter(model.HostTypeVSCode); !ok || alias.hostType != model.HostTypeExtension {
			t.Fatal("VS Code must remain an alias of the extension host")
		}
		manager := NewHostManager()
		for _, unsupported := range []model.HostType{model.HostTypeCursor, model.HostTypeWindsurf, model.HostTypeTrae, "vscodium", "code-oss"} {
			if _, ok := registeredHostAdapter(unsupported); ok {
				t.Fatalf("unrelated host %q is registered", unsupported)
			}
			if _, err := manager.DetectHostChecked(unsupported, 8321); err == nil {
				t.Fatalf("unrelated host %q detection succeeded", unsupported)
			}
			if err := manager.InjectProxy(unsupported, 8321); err == nil {
				t.Fatalf("unrelated host %q injection succeeded", unsupported)
			}
			if err := manager.RestoreProxy(unsupported); err == nil {
				t.Fatalf("unrelated host %q restore succeeded", unsupported)
			}
			if _, err := ResolveStateDbPath(unsupported); err == nil {
				t.Fatalf("unrelated host %q database path resolved", unsupported)
			}
			if _, err := (&ProcessManager{}).ControlHostProcess(unsupported, "terminate"); err == nil {
				t.Fatalf("unrelated host %q process control succeeded", unsupported)
			}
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

	t.Run("parent session resolver follows disk sources and expires negative cache", func(t *testing.T) {
		home := t.TempDir()
		resolver := NewParentSessionResolver(home)
		childID := "subagent-child"
		if got := resolver.ResolveParentSessionID(childID); got != "" {
			t.Fatalf("initial parent = %q, want empty", got)
		}

		subagentFile := filepath.Join(home, ".gemini", "antigravity", "brain", "subagent-parent", ".system_generated", "subagents", childID+".json")
		if err := os.MkdirAll(filepath.Dir(subagentFile), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(subagentFile, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := resolver.ResolveParentSessionID(childID); got != "" {
			t.Fatalf("unexpired negative cache returned parent %q", got)
		}
		resolver.mu.Lock()
		resolver.negativeCacheStamps[childID] = time.Now().Add(-time.Duration(negativeCacheTTLMs+1) * time.Millisecond).UnixMilli()
		resolver.mu.Unlock()
		if got := resolver.ResolveParentSessionID(childID); got != "subagent-parent" {
			t.Fatalf("subagent metadata parent = %q", got)
		}

		messageChild := "message-child"
		messagesDir := filepath.Join(home, ".gemini", "antigravity", "brain", messageChild, ".system_generated", "messages")
		if err := os.MkdirAll(messagesDir, 0o700); err != nil {
			t.Fatal(err)
		}
		message := `{"sender":"message-parent","text":"Message from Parent Agent"}`
		if err := os.WriteFile(filepath.Join(messagesDir, "001.json"), []byte(message), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := resolver.ResolveParentSessionID(messageChild); got != "message-parent" {
			t.Fatalf("message parent = %q", got)
		}

		dbPath := filepath.Join(home, ".gemini", "antigravity", "conversation_summaries.db")
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT PRIMARY KEY, parent_conversation_id TEXT)`); err != nil {
			_ = db.Close()
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO conversation_summaries (conversation_id, parent_conversation_id) VALUES (?, ?)`, "db-child", "db-parent"); err != nil {
			_ = db.Close()
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if got := resolver.ResolveParentSessionID("db-child"); got != "db-parent" {
			t.Fatalf("database parent = %q", got)
		}

		grandchildID := "subagent-grandchild"
		grandchildFile := filepath.Join(home, ".gemini", "antigravity", "brain", childID, ".system_generated", "subagents", grandchildID+".json")
		if err := os.MkdirAll(filepath.Dir(grandchildFile), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(grandchildFile, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := resolver.ResolveParentSessionID(grandchildID); got != "subagent-parent" {
			t.Fatalf("nested subagent root parent = %q, want subagent-parent", got)
		}

		typedChild := "subagent-typed-research"
		typedFile := filepath.Join(home, ".gemini", "antigravity", "brain", "subagent-parent", ".system_generated", "subagents", typedChild+".json")
		if err := os.WriteFile(typedFile, []byte(`{"conversationId":"subagent-typed-research","spawnStepIndex":12,"subagentDescriptor":{"typeName":"DeepInvestigatorWorkerL0","role":"Go Proxy and Host Auditor"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		ident := resolver.ResolveSubagentIdentity(typedChild)
		if !ident.IsSubagent || ident.ParentSessionID != "subagent-parent" || ident.TypeName != "DeepInvestigatorWorkerL0" || ident.Role != "Go Proxy and Host Auditor" || ident.RoleBucket != model.SubagentRoleAuditor || ident.SpawnStepIndex != 12 {
			t.Fatalf("ResolveSubagentIdentity mismatch: %+v", ident)
		}
	})

	t.Run("port owner parser skips studio server socket and classifies vscode hub", func(t *testing.T) {
		lsofOut := "COMMAND     PID       USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME\n" +
			"Antigravi 39243 yuzhiqiang   18u  IPv4 0xe863d05ce14c0a9b      0t0  TCP 127.0.0.1:8321->127.0.0.1:63512 (ESTABLISHED)\n" +
			"agy       64289 yuzhiqiang  403u  IPv4 0x2476d41820c679dc      0t0  TCP 127.0.0.1:63512->127.0.0.1:8321 (ESTABLISHED)\n"
		cmds := map[string]string{
			"39243": "/Applications/Antigravity Studio.app/Contents/MacOS/Antigravity Studio",
			"64289": "/Users/test/.vscode/extensions/google.google-antigravity-1.0/bin/agy --hub --hub-port=50473 --app_data_dir=antigravity",
		}
		client, pid := parseLsofPortOwner(lsofOut, 63512, "39243", func(p string) string {
			return ClassifyProcessCommand(cmds[p])
		})
		if client != "VS Code" || pid != "64289" {
			t.Fatalf("parseLsofPortOwner = (%q, %q), want (\"VS Code\", \"64289\")", client, pid)
		}

		netstatOut := "  Proto  Local Address          Foreign Address        State           PID\n" +
			"  TCP    127.0.0.1:8321         127.0.0.1:63512        ESTABLISHED     39243\n" +
			"  TCP    127.0.0.1:63512        127.0.0.1:8321         ESTABLISHED     64289\n"
		wClient, wPID := parseNetstatPortOwner(netstatOut, 63512, "39243", func(p string) string {
			return ClassifyProcessCommand(cmds[p])
		})
		if wClient != "VS Code" || wPID != "64289" {
			t.Fatalf("parseNetstatPortOwner = (%q, %q), want (\"VS Code\", \"64289\")", wClient, wPID)
		}
	})

	t.Run("watcher emits only deduplicated state changes", func(t *testing.T) {
		phase := 0
		var emitted [][]model.HostDetailedStatus
		watcher := NewHostWatcher(func() []model.HostDetailedStatus {
			app := model.HostDetailedStatus{Type: model.HostTypeApp, Name: "App", IsInstalled: true}
			if phase > 0 {
				app.IsRunning = true
			}
			hosts := []model.HostDetailedStatus{app}
			if phase == 1 {
				hosts = append([]model.HostDetailedStatus{{Type: model.HostTypeApp, Name: "stale", IsInstalled: true}}, hosts...)
			}
			if phase > 1 {
				hosts = append(hosts, model.HostDetailedStatus{Type: model.HostTypeCLI, Name: "CLI", IsInstalled: true})
			}
			return hosts
		}, time.Hour, func(changed []model.HostDetailedStatus) {
			emitted = append(emitted, changed)
		})

		watcher.sampleContext(context.Background(), false)
		watcher.sampleContext(context.Background(), true)
		phase = 1
		watcher.sampleContext(context.Background(), true)
		watcher.sampleContext(context.Background(), true)
		phase = 2
		watcher.sampleContext(context.Background(), true)

		if len(emitted) != 2 {
			t.Fatalf("change callback count = %d, want 2", len(emitted))
		}
		if len(emitted[0]) != 1 || emitted[0][0].Type != model.HostTypeApp || !emitted[0][0].IsRunning {
			t.Fatalf("changed app callback = %+v", emitted[0])
		}
		if len(emitted[1]) != 1 || emitted[1][0].Type != model.HostTypeCLI {
			t.Fatalf("added CLI callback = %+v", emitted[1])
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

	t.Run("app protobuf rename and purge preserve unknown fields", func(t *testing.T) {
		home := t.TempDir()
		path := appPBPath(home)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		codec := &ProtobufCodec{}
		unknownSummary := codec.EncodeStringField(99, "opaque-summary")
		summary := append(codec.EncodeStringField(1, "old title"), unknownSummary...)
		entry := append(codec.EncodeStringField(1, "app-session"), codec.EncodeLengthDelimited(2, summary)...)
		unknownTop := codec.EncodeVarintField(77, 42)
		raw := append(codec.EncodeLengthDelimited(1, entry), unknownTop...)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}

		if !SyncHostSessionRename(model.SessionSourceStandaloneApp, "app-session", "new title", home, "") {
			t.Fatal("app protobuf session was not renamed")
		}
		renamed, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(renamed, unknownSummary) || !bytes.Contains(renamed, unknownTop) {
			t.Fatalf("rename discarded unknown protobuf fields: %x", renamed)
		}
		topFields, err := readSessionProtoFields(renamed)
		if err != nil {
			t.Fatal(err)
		}
		entryFields, err := readSessionProtoFields(findSessionField(topFields, 1, 2).bytes)
		if err != nil {
			t.Fatal(err)
		}
		summaryFields, err := readSessionProtoFields(findSessionField(entryFields, 2, 2).bytes)
		if err != nil {
			t.Fatal(err)
		}
		if title := findSessionField(summaryFields, 1, 2); title == nil || string(title.bytes) != "new title" {
			t.Fatalf("renamed protobuf title field = %+v", title)
		}

		if !PurgeHostSession("app-session", home, "") {
			t.Fatal("app protobuf session was not purged")
		}
		purged, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(purged, unknownTop) {
			t.Fatalf("purge result = %x, want preserved top-level field %x", purged, unknownTop)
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

func TestDetectExternalEnterpriseGatewayConflict(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME", "ANTIGRAVITY_STUDIO_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv("AGY_LLM_GATEWAY_URL", "")
	t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", filepath.Join(home, "config.json"))

	prevAdminPath := antigravityAdminSettingsPathForTest
	t.Cleanup(func() { antigravityAdminSettingsPathForTest = prevAdminPath })

	ownership := NewHostOwnershipStore(filepath.Join(home, "receipts"))
	prevOwnership := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(ownership)
	t.Cleanup(func() { SetDefaultOwnershipStoreForTest(prevOwnership) })
	fakeOwnershipEnvironment(t, "", false)

	// 创建假的 CLI 可执行文件并登记已接管收据
	cliBinDir := filepath.Join(home, "bin")
	if err := os.MkdirAll(cliBinDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cliExeName := "agy"
	if filepath.Separator == '\\' {
		cliExeName = "agy.exe"
	}
	cliExe := filepath.Join(cliBinDir, cliExeName)
	if err := os.WriteFile(cliExe, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ownership.EnableLaunchIntegration(model.HostTypeCLI, 8321); err != nil {
		t.Fatal(err)
	}

	manager := NewHostManager()
	manager.SetCustomPaths(map[string]string{"cli": cliExe})
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return nil, nil }

	// 1. 无外部企业网关时，ConfigurationState 应为 MATCHED
	status := manager.DetectHost(model.HostTypeCLI, 8321)
	if status.IntegrationState != "MANAGED" || status.ConfigurationState != model.ConfigStateMatched {
		t.Fatalf("baseline CLI status = %+v, want MANAGED + MATCHED", status)
	}

	// 2. ~/.antigravity/settings.json 开启外部企业网关时，应检测到冲突并标记 NEEDS_UPDATE，且不修改原文件
	userSettingsFile := filepath.Join(home, ".antigravity", "settings.json")
	if err := os.MkdirAll(filepath.Dir(userSettingsFile), 0o700); err != nil {
		t.Fatal(err)
	}
	userGatewayJSON := `{"gateway":{"enabled":true,"url":"http://127.0.0.1:29580"}}`
	if err := os.WriteFile(userSettingsFile, []byte(userGatewayJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	manager.InvalidateDetectCache()
	status = manager.DetectHost(model.HostTypeCLI, 8321)
	if status.ConfigurationState != model.ConfigStateNeedsUpdate {
		t.Fatalf("with user settings gateway, ConfigurationState = %s, want %s", status.ConfigurationState, model.ConfigStateNeedsUpdate)
	}
	if status.ExternalEndpoint == nil || *status.ExternalEndpoint != "http://127.0.0.1:29580" {
		t.Fatalf("ExternalEndpoint = %v, want http://127.0.0.1:29580", status.ExternalEndpoint)
	}
	if status.ConfiguredEndpoint == nil || *status.ConfiguredEndpoint != "http://127.0.0.1:29580" {
		t.Fatalf("ConfiguredEndpoint = %v, want http://127.0.0.1:29580", status.ConfiguredEndpoint)
	}
	if got := readOwnershipTestFile(t, userSettingsFile); got != userGatewayJSON {
		t.Fatalf("user settings.json was mutated: %s", got)
	}

	// 3. 若 ~/.gemini/antigravity-cli/settings.json 显式指定 modelProvider="gemini"，CLI 忽略 ~/.antigravity/settings.json
	cliSettingsFile := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	if err := os.MkdirAll(filepath.Dir(cliSettingsFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cliSettingsFile, []byte(`{"modelProvider":"gemini"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	manager.InvalidateDetectCache()
	status = manager.DetectHost(model.HostTypeCLI, 8321)
	if status.ConfigurationState != model.ConfigStateMatched {
		t.Fatalf("when CLI modelProvider=gemini, ConfigurationState = %s, want %s", status.ConfigurationState, model.ConfigStateMatched)
	}

	// 4. AGY_LLM_GATEWAY_URL 与 admin_settings.json 优先级高于用户设置
	t.Setenv("AGY_LLM_GATEWAY_URL", "https://env-gateway.example.com")
	manager.InvalidateDetectCache()
	status = manager.DetectHost(model.HostTypeCLI, 8321)
	if status.ConfigurationState != model.ConfigStateNeedsUpdate || status.ExternalEndpoint == nil || *status.ExternalEndpoint != "https://env-gateway.example.com" {
		t.Fatalf("with AGY_LLM_GATEWAY_URL, status = %+v", status)
	}

	adminFile := filepath.Join(home, "admin_settings.json")
	if err := os.WriteFile(adminFile, []byte(`{"gateway":{"url":"https://admin-gateway.example.com"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	antigravityAdminSettingsPathForTest = adminFile
	manager.InvalidateDetectCache()
	status = manager.DetectHost(model.HostTypeCLI, 8321)
	if status.ConfigurationState != model.ConfigStateNeedsUpdate || status.ExternalEndpoint == nil || *status.ExternalEndpoint != "https://admin-gateway.example.com" {
		t.Fatalf("with admin_settings.json, status = %+v", status)
	}
}
