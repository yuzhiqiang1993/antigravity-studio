package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// The listener and transport hooks reject even a probe of any non-target PID.
func fakeTargetProxyDelivery(t *testing.T, manager *HostManager, targetPID int) func(...string) {
	t.Helper()
	h := manager.connectRPCHandler
	h.scanProcesses = manager.scanProcessesHook
	port := 10000 + targetPID
	h.findListeningPorts = func(_ context.Context, pid int) ([]int, error) {
		if targetPID == 0 || pid != targetPID {
			t.Errorf("probed non-target PID %d (target %d)", pid, targetPID)
			return nil, fmt.Errorf("unexpected listener probe PID %d", pid)
		}
		return []int{port}, nil
	}
	var mu sync.Mutex
	var deliveries []string
	h.httpClient = &http.Client{Transport: lsTestTransport(func(r *http.Request) (*http.Response, error) {
		if targetPID == 0 || r.URL.Hostname() != "127.0.0.1" || r.URL.Port() != strconv.Itoa(port) {
			t.Errorf("request reached non-target endpoint %s", r.URL)
			return nil, fmt.Errorf("unexpected endpoint %s", r.URL)
		}
		if strings.HasSuffix(r.URL.Path, "/SetCloudCodeURL") {
			var payload struct {
				URL string `json:"url"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				return nil, err
			}
			mu.Lock()
			deliveries = append(deliveries, payload.URL)
			mu.Unlock()
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	return func(want ...string) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if !reflect.DeepEqual(deliveries, want) {
			t.Fatalf("PID %d SetCloudCodeURL deliveries=%v, want %v", targetPID, deliveries, want)
		}
		deliveries = nil
	}
}

func TestUnknownHubsDoNotBlockConfirmedProxyTargets(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(NewHostOwnershipStore(filepath.Join(home, "receipts")))
	t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
	fakeOwnershipEnvironment(t, "", false)
	for _, target := range []model.HostType{model.HostTypeIDE, model.HostTypeExtension} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reverse=%v", target, reverse), func(t *testing.T) {
				snapshots := []ProcessSnapshot{
					{PID: 30, PPID: 3, CommandLine: `/Applications/Gemini.app/Contents/Helpers/agy --hub --csrf_token=fixture`, executablePath: `/Applications/Gemini.app/Contents/Helpers/agy`, startTime: 200},
					{PID: 3, PPID: 1, CommandLine: `/Applications/Gemini.app/Contents/MacOS/Gemini`, executablePath: `/Applications/Gemini.app/Contents/MacOS/Gemini`, startTime: 100},
					{PID: 31, PPID: 99, CommandLine: `/tmp/agy --hub --csrf_token=fixture`, executablePath: `/tmp/agy`, startTime: 200},
					{PID: 40, PPID: 10, CommandLine: `/home/test/.gemini/bin/agy --hub --csrf_token=fixture`, executablePath: `/home/test/.gemini/bin/agy`, startTime: 200},
					{PID: 10, PPID: 1, CommandLine: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, executablePath: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, startTime: 100},
					{PID: 50, PPID: 20, CommandLine: `/home/test/.gemini/bin/agy --hub --csrf_token=fixture`, executablePath: `/home/test/.gemini/bin/agy`, startTime: 200},
					{PID: 20, PPID: 1, CommandLine: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, executablePath: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, startTime: 100},
					{PID: 60, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=fixture`},
					{PID: 70, CommandLine: `/home/test/.gemini/bin/agy --app_data_dir=antigravity --csrf_token=fixture`},
				}
				if reverse {
					slices.Reverse(snapshots)
				}
				owners := map[int]model.HostType{40: model.HostTypeIDE, 50: model.HostTypeExtension, 60: model.HostTypeApp, 70: model.HostTypeCLI}
				for _, process := range resolveProcessAncestry(snapshots) {
					owner, known := languageServerHost(process)
					want, wantKnown := owners[process.PID]
					if owner != want || known != wantKnown {
						t.Fatalf("PID %d owner=%q/%v, want %q/%v", process.PID, owner, known, want, wantKnown)
					}
				}
				manager := NewHostManager()
				manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
				targetPID := 40
				if target == model.HostTypeExtension {
					targetPID = 50
				}
				assertDelivery := fakeTargetProxyDelivery(t, manager, targetPID)
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if found, err := manager.hasDeliveryTargetContext(ctx, target); err != nil || !found {
					t.Fatalf("confirmed target=%v err=%v", found, err)
				}
				if err := manager.injectProxyByTypeContext(ctx, target, 8321); err != nil {
					t.Fatalf("takeover: %v", err)
				}
				assertDelivery("http://127.0.0.1:8321")
				if err := manager.restoreProxyByTypeContext(ctx, target, 8321); err != nil {
					t.Fatalf("disconnect: %v", err)
				}
				assertDelivery(DefaultCloudCodeEndpoint)
				if hosts, err := activeIntegrationHosts(); err != nil || len(hosts) != 0 {
					t.Fatalf("disconnect retained receipts: %v %v", hosts, err)
				}
			})
		}
	}
}

func TestUnknownHubWithoutConfirmedLanguageServer(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	ownership := NewHostOwnershipStore(filepath.Join(home, "receipts"))
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(ownership)
	t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
	fakeOwnershipEnvironment(t, "", false)
	snapshots := []ProcessSnapshot{{PID: 30, PPID: 99, CommandLine: `/tmp/agy --hub --csrf_token=fixture`, executablePath: `/tmp/agy`, startTime: 200}}
	manager := NewHostManager()
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
	assertDelivery := fakeTargetProxyDelivery(t, manager, 0)
	ctx := context.Background()
	if found, err := manager.hasDeliveryTargetContext(ctx, model.HostTypeIDE); err != nil || found {
		t.Fatalf("offline unknown hub blocked preconfiguration: %v %v", found, err)
	}
	if err := manager.injectProxyByTypeContext(ctx, model.HostTypeIDE, 8321); err != nil {
		t.Fatalf("offline preconfiguration: %v", err)
	}
	settings, err := hostSettingsPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	before := make(map[string]string)
	for _, file := range []string{ownership.ideFile, ownership.launchFile, settings} {
		before[file] = readOwnershipTestFile(t, file)
	}
	snapshots = append(snapshots, ProcessSnapshot{PID: 10, PPID: 1, CommandLine: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, executablePath: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, startTime: 100})
	if found, err := manager.hasDeliveryTargetContext(ctx, model.HostTypeIDE); err == nil || found || !strings.Contains(err.Error(), "未找到") {
		t.Fatalf("running IDE without confirmed LS: %v %v", found, err)
	}
	if n, err := manager.connectRPCHandler.BroadcastProxyURLForHost(ctx, 8321, model.HostTypeIDE); err != nil || n != 0 {
		t.Fatalf("unknown-only broadcast=%d %v", n, err)
	}
	if err := manager.injectProxyByTypeContext(ctx, model.HostTypeIDE, 9000); err == nil {
		t.Fatal("takeover accepted running IDE without confirmed LS")
	}
	for file, content := range before {
		if got := readOwnershipTestFile(t, file); got != content {
			t.Fatalf("failed takeover changed recovery evidence %s", file)
		}
	}
	if err := manager.RestoreProxyContext(ctx, model.HostTypeIDE, 8321); err != nil {
		t.Fatalf("unrelated unknown hub blocked restore without LS: %v", err)
	}
	if hosts, err := activeIntegrationHosts(); err != nil || len(hosts) != 0 {
		t.Fatalf("restore retained receipts: %v %v", hosts, err)
	}
	if checkProxyInSettings(settings, 8321) {
		t.Fatal("restore retained gateway settings")
	}
	assertDelivery()
}

func TestRestoreRunningHostWithoutLanguageServer(t *testing.T) {
	for _, host := range []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeVSCode} {
		for _, scenario := range []string{"no LS", "LS on second scan", "second scan error"} {
			t.Run(string(host)+"/"+scenario, func(t *testing.T) {
				home := t.TempDir()
				for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "ANTIGRAVITY_STUDIO_HOME"} {
					t.Setenv(key, home)
				}
				t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", filepath.Join(home, "config.json"))
				ownership := NewHostOwnershipStore(filepath.Join(home, "receipts"))
				previous := GetDefaultOwnershipStore()
				SetDefaultOwnershipStoreForTest(ownership)
				t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
				fakeOwnershipEnvironment(t, "", false)
				canonical := host
				if canonical == model.HostTypeVSCode {
					canonical = model.HostTypeExtension
				}
				manager := NewHostManager()
				mainPath := map[model.HostType]string{
					model.HostTypeIDE:       `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`,
					model.HostTypeExtension: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`,
				}[canonical]
				if host == model.HostTypeApp {
					// Explicit temporary installation keeps legacy-shim migration away from real App paths.
					root := filepath.Join(home, "Antigravity.app")
					mainPath = filepath.Join(root, hostEntryNames(runtime.GOOS, host)[0])
					if runtime.GOOS == "darwin" {
						mainPath = filepath.Join(root, "Contents", "MacOS", "Antigravity")
					}
					pathFixture(t, mainPath, []byte("fixture, never executed"), 0700)
					manager.SetCustomPaths(map[string]string{"app": root})
				}
				settings := ""
				const original = `{"editor.fontSize":14,"jetski.cloudCodeUrl":"https://original.example.test"}`
				if host != model.HostTypeApp {
					var err error
					settings, err = hostSettingsPath(canonical)
					if err != nil {
						t.Fatal(err)
					}
					pathFixture(t, settings, []byte(original), 0600)
				}
				var snapshots []ProcessSnapshot
				scans := 0
				restoring := false
				scanErr := errors.New("fixture second scan failed")
				lsPath := map[model.HostType]string{
					model.HostTypeApp:       `/opt/antigravity/resources/bin/language_server`,
					model.HostTypeIDE:       `/opt/custom/extensions/antigravity/bin/language_server`,
					model.HostTypeExtension: `/home/test/.vscode/extensions/google.google-antigravity-1/bin/language_server`,
				}[canonical]
				ls := ProcessSnapshot{PID: 40, PPID: 10, CommandLine: lsPath + " --csrf_token=fixture", executablePath: lsPath, startTime: 200}
				manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) {
					if restoring {
						scans++
						if scans == 2 {
							switch scenario {
							case "second scan error":
								return nil, scanErr
							case "LS on second scan":
								snapshots = append(snapshots, ls)
							}
						}
					}
					return snapshots, nil
				}
				assertDelivery := fakeTargetProxyDelivery(t, manager, 40)
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := manager.injectProxyByTypeContext(ctx, canonical, 8321); err != nil {
					t.Fatalf("offline takeover: %v", err)
				}
				snapshots = []ProcessSnapshot{{PID: 10, PPID: 1, CommandLine: mainPath, executablePath: mainPath, startTime: 100}}
				before := make(map[string]string)
				for _, file := range []string{ownership.launchFile, ownership.ideFile, ownership.extFile, settings} {
					if data, err := os.ReadFile(file); err == nil {
						before[file] = string(data)
					}
				}
				if err := manager.InjectProxyContext(ctx, host, 9000); err == nil || !strings.Contains(err.Error(), "未找到") {
					t.Fatalf("running host takeover must still require LS: %v", err)
				}
				restoring = true
				err := manager.RestoreProxyContext(ctx, host, 8321)
				if scenario == "second scan error" {
					if !errors.Is(err, scanErr) {
						t.Fatalf("second scan error lost: %v", err)
					}
					for file, content := range before {
						if readOwnershipTestFile(t, file) != content {
							t.Fatalf("failed restore changed recovery evidence %s", file)
						}
					}
					assertDelivery()
					return
				}
				if err != nil || scans < 2 {
					t.Fatalf("restore: %v, scans=%d", err, scans)
				}
				if scenario == "LS on second scan" {
					assertDelivery(DefaultCloudCodeEndpoint)
				} else {
					assertDelivery()
				}
				assertRestored := func() {
					t.Helper()
					if hosts, err := activeIntegrationHosts(); err != nil || len(hosts) != 0 {
						t.Fatalf("restore retained receipts: %v %v", hosts, err)
					}
					if settings != "" {
						var got, want map[string]any
						if err := json.Unmarshal([]byte(readOwnershipTestFile(t, settings)), &got); err != nil {
							t.Fatal(err)
						}
						if err := json.Unmarshal([]byte(original), &want); err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(got, want) {
							t.Fatalf("settings not restored: %#v", got)
						}
					}
				}
				assertRestored()
				restoring = false
				snapshots = []ProcessSnapshot{snapshots[0], ls}
				if err := manager.ReapplyActiveIntegrationsContext(ctx, 9000); err != nil {
					t.Fatal(err)
				}
				if n, err := manager.RebroadcastActiveIntegrationsContext(ctx, 9000); err != nil || n != 0 {
					t.Fatalf("restored host was retaken: %d %v", n, err)
				}
				assertDelivery()
				assertRestored()
			})
		}
	}
}

func TestCachedLanguageServerPortsRequireCurrentPIDListener(t *testing.T) {
	clearLanguageServerPortCache()
	t.Cleanup(clearLanguageServerPortCache)
	snapshot := ProcessSnapshot{PID: 42, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=fixture --https_server_port=11111`}
	listeners := []int{11111}
	var discoveryErr error
	h := NewConnectRPCHandler()
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{snapshot}, nil }
	h.findListeningPorts = func(context.Context, int) ([]int, error) { return listeners, discoveryErr }
	var requests []int
	h.httpClient = &http.Client{Transport: lsTestTransport(func(r *http.Request) (*http.Response, error) {
		port, err := strconv.Atoi(r.URL.Port())
		if err != nil {
			return nil, err
		}
		requests = append(requests, port)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeApp); n != 1 || err != nil {
		t.Fatalf("initial broadcast %d %v", n, err)
	}
	requests = nil
	listeners = []int{22222}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeApp); n != 1 || err != nil {
		t.Fatalf("changed listener broadcast %d %v", n, err)
	}
	for _, port := range requests {
		if port != 22222 {
			t.Fatalf("request reached stale port %d", port)
		}
	}
	requests = nil
	discoveryErr = os.ErrPermission
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeApp); n != 0 || !errors.Is(err, os.ErrPermission) || len(requests) != 0 {
		t.Fatalf("unverified cached broadcast %d %v requests=%d", n, err, len(requests))
	}
	if _, err := languageServerCandidates(context.Background(), "app", []ProcessSnapshot{snapshot}, h.findListeningPorts); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("email listener error lost: %v", err)
	}
	discoveryErr = nil
	candidates, err := languageServerCandidates(context.Background(), "app", []ProcessSnapshot{snapshot}, h.findListeningPorts)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("candidate discovery: %v", err)
	}
	lsPortCache.Store(candidates[0].identity, lsCachedPort{Port: 11111, Timestamp: time.Now()})
	candidates, err = languageServerCandidates(context.Background(), "app", []ProcessSnapshot{snapshot}, h.findListeningPorts)
	if err != nil || len(candidates) != 1 || len(candidates[0].Ports) != 1 || candidates[0].Ports[0] != 22222 {
		t.Fatalf("email used unowned port: %v", err)
	}
	listeners = []int{33333}
	requests = nil
	rpcCandidates, err := h.DiscoverLanguageServers(context.Background())
	if err != nil || len(rpcCandidates) != 1 {
		t.Fatalf("RPC discovery: %v", err)
	}
	endpoint := h.resolveSessionEndpoint(context.Background(), rpcCandidates[0], time.Now())
	if endpoint == nil || endpoint.Port != 33333 {
		t.Fatal("session RPC reused stale listener")
	}
	for _, port := range requests {
		if port != 33333 {
			t.Fatalf("session probe reached stale port %d", port)
		}
	}
}

type processReuseController struct {
	live             *processIdentity
	graceful, forced int
}

func (c *processReuseController) GracefulTerminate(context.Context, int) error {
	c.graceful++
	c.live.start++
	return errors.New("fixture graceful failure")
}
func (c *processReuseController) ForceKillTree(context.Context, int) error { c.forced++; return nil }

func TestProcessControlRequiresVerifiedExecutableAndCurrentPID(t *testing.T) {
	const app = `/Applications/Antigravity.app/Contents/MacOS/Antigravity`
	snapshot := ProcessSnapshot{PID: 12345, CommandLine: app, executableUnverified: true}
	manager := &ProcessManager{scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{snapshot}, nil }}
	if _, err := manager.findHostPidsContext(context.Background(), model.HostTypeApp); err == nil {
		t.Fatal("argv-only termination target accepted")
	}
	snapshot = ProcessSnapshot{PID: 12345, CommandLine: app, executablePath: `/usr/bin/unrelated`, startTime: 100}
	if pids, err := manager.findHostPidsContext(context.Background(), model.HostTypeApp); err != nil || len(pids) != 0 {
		t.Fatalf("spoofed argv selected: %v %v", pids, err)
	}
	snapshot = ProcessSnapshot{PID: 12345, CommandLine: app, executablePath: app, startTime: 100}
	live := processIdentity{path: app, start: 101}
	controller := &processReuseController{live: &live}
	manager.controller = controller
	manager.verifyProcess = func(int) (processIdentity, error) { return live, nil }
	if err := manager.terminateHostContext(context.Background(), model.HostTypeApp); err == nil || controller.graceful != 0 || controller.forced != 0 {
		t.Fatalf("reused PID signalled: %v", err)
	}
	live.start = 100
	if err := manager.terminateHostContext(context.Background(), model.HostTypeApp); err == nil || controller.graceful != 1 || controller.forced != 0 {
		t.Fatalf("reused PID force-killed: %v", err)
	}
}
