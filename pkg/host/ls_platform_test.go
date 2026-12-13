package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestLSPlatformOwnership(t *testing.T) {
	for _, tt := range []struct {
		name, command string
		want          model.HostType
	}{
		{"mac app", `/Applications/Antigravity.app/Contents/Resources/bin/language_server --subclient_type hub`, model.HostTypeApp},
		{"workspace is not extension", `/Applications/Antigravity.app/Contents/Resources/bin/language_server --add-dir=/tmp/.vscode`, model.HostTypeApp},
		{"windows quoted app", `"C:\Program Files\Antigravity\resources\bin\language_server.exe" --csrf_token="app-token"`, model.HostTypeApp},
		{"windows upgrade layout", `C:\Users\test\AppData\Local\Programs\Antigravity\_\resources\bin\language_server.exe --csrf_token=x`, model.HostTypeApp},
		{"linux app", `/opt/antigravity/resources/bin/language_server --csrf_token=x`, model.HostTypeApp},
		{"mac ide", `/Applications/Antigravity IDE.app/Contents/Resources/bin/language_server --csrf_token=x`, model.HostTypeIDE},
		{"windows embedded ide", `C:\Users\测试\custom\extensions\antigravity\bin\language_server_windows_x64.exe`, model.HostTypeIDE},
		{"linux embedded ide", `/opt/custom/extensions/antigravity/bin/language_server_linux_x64 --csrf_token=x`, model.HostTypeIDE},
		{"ide data flag alone", `/usr/bin/language_server --app_data_dir="antigravity-ide"`, ""},
		{"ide subclient alone", `/usr/bin/language_server --subclient_type=ide`, ""},
		{"windows extension", `"C:\Users\测试 用户\.vscode\extensions\google.google-antigravity-1.0\bin\language_server.exe" --csrf_token=x`, model.HostTypeExtension},
		{"linux extension", `/home/test/.vscode/extensions/google.google-antigravity-1.0/bin/language_server --csrf_token=x`, model.HostTypeExtension},
		{"shared agy hub unknown", `/Users/test/.gemini/bin/agy --hub --hub-port=58085 --app_data_dir=antigravity`, ""},
		{"windows shared agy hub unknown", `"C:\Users\test\.gemini\bin\agy.exe" --hub --app_data_dir antigravity`, ""},
		{"CLI backend", `/home/test/.local/bin/agy --app_data_dir antigravity`, model.HostTypeCLI},
		{"windows CLI backend", `"C:\Users\test\.gemini\bin\agy.exe" --app_data_dir=antigravity`, model.HostTypeCLI},
		{"unknown", `/tmp/language_server --csrf_token=x`, ""},
		{"shared data is not ownership", `/tmp/language_server --app_data_dir=antigravity --csrf_token=x`, ""},
		{"arbitrary vscode path", `/tmp/.vscode/other/language_server --csrf_token=x`, ""},
		{"workspace ide path ignored", `/tmp/language_server --add-dir=/tmp/extensions/antigravity/bin --csrf_token=x`, ""},
		{"flag prefix ignored", `/tmp/language_server --subclient_type_extra=ide`, ""},
		{"conflicting ownership", `/opt/antigravity/resources/bin/language_server --subclient_type=ide`, ""},
		{"studio", `/opt/antigravity-studio/antigravity/resources/bin/language_server --csrf_token=x`, ""},
		{"studio substring is not studio", `/opt/antigravity-studio-core/antigravity/resources/bin/language_server --csrf_token=x`, model.HostTypeApp},
		{"agy substring", `/tmp/not-agy --hub --app_data_dir=antigravity`, ""},
		{"interpreter argument", `node /opt/antigravity/resources/bin/language_server --csrf_token=x`, ""},
		{"absolute interpreter argument", `/usr/bin/node /opt/antigravity/resources/bin/language_server --csrf_token=x`, ""},
		{"LS filename suffix is not identity", `/opt/antigravity/resources/bin/language_server_backup --csrf_token=x`, ""},
		{"LS filename prefix is not identity", `/opt/antigravity/resources/bin/language_server_tools --subclient_type=ide`, ""},
		{"product ancestor is not installation", `/home/antigravity/unrelated/resources/bin/language_server --csrf_token=x`, ""},
		{"IDE product ancestor is not installation", `/home/antigravity-ide/unrelated/bin/language_server --csrf_token=x`, ""},
		{"embedded bin ancestor is not installation", `/opt/extensions/antigravity/bin/unrelated/language_server --csrf_token=x`, ""},
		{"extension backup is not installation", `/home/test/.vscode/extensions/google.google-antigravity-backup/bin/language_server --csrf_token=x`, ""},
		{"extension directory outside extensions", `/tmp/google.google-antigravity-1.0/bin/language_server --csrf_token=x`, ""},
		{"extension ancestor is not installation", `/home/test/.vscode/extensions/google.google-antigravity-1.0/unrelated/bin/language_server --csrf_token=x`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := ProcessSnapshot{PID: 42, CommandLine: tt.command}
			got, ok := languageServerHost(s)
			if got != tt.want || ok != (tt.want != "") {
				t.Fatalf("owner=%q known=%v, want %q", got, ok, tt.want)
			}
			if got, ok := ClassifyHost(s); got != tt.want || ok != (tt.want != "") {
				t.Fatalf("process owner=%q known=%v, want %q", got, ok, tt.want)
			}
			for _, target := range []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeCLI, "unsupported"} {
				want := tt.want != "" && target == tt.want
				if matchesLanguageServerHost(target, ProcessSnapshot{CommandLine: tt.command}) != want {
					t.Errorf("nonexclusive RPC/email ownership for %s", target)
				}
			}
		})
	}
	for _, tt := range []struct {
		command string
		want    model.HostType
	}{
		{`/home/test/.local/bin/agy chat`, model.HostTypeCLI},
		{`"C:\Users\测试 用户\.gemini\bin\agy.exe" chat`, model.HostTypeCLI},
		{`"C:\Users\Code\Programs\Antigravity\Antigravity.exe"`, model.HostTypeApp},
		{`"C:\Program Files\Antigravity IDE\Antigravity IDE.exe"`, model.HostTypeIDE},
		{`/opt/antigravity/antigravity --type=renderer`, model.HostTypeApp},
		{`/opt/antigravity-ide/antigravity-ide --type=renderer`, model.HostTypeIDE},
		{`/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE --type=renderer`, model.HostTypeIDE},
		{`/Applications/Cursor.app/Contents/MacOS/Cursor`, ""},
		{`/Applications/Windsurf.app/Contents/MacOS/Electron`, ""},
		{`"C:\Program Files\Trae\Trae.exe"`, ""},
		{`/home/cursor/bin/node`, ""},
		{`/opt/windsurf-tools/worker`, ""},
		{`/usr/local/bin/trae-helper`, ""},
		{`/Applications/Antigravity.app/Contents/Resources/tools/python`, ""},
		{`/Applications/Antigravity IDE.app/Contents/Resources/tools/node`, ""},
		{`/usr/bin/node --workspace=/Applications/Cursor.app`, ""},
	} {
		if got, ok := ClassifyHost(ProcessSnapshot{CommandLine: tt.command}); got != tt.want || ok != (tt.want != "") {
			t.Fatalf("main process classified as %s, want %s", got, tt.want)
		}
	}
	if got := extractCommandFlag(`agy --app_data_dir="C:\Users\测试 用户\data" --csrf_token_extra=bad --csrf_token 'good-token'`, "--app_data_dir"); got != `C:\Users\测试 用户\data` {
		t.Fatalf("quoted path=%q", got)
	}
	if got := extractCommandFlag(`agy --csrf_token_extra=bad --csrf_token 'good-token'`, "--csrf_token"); got != "good-token" {
		t.Fatalf("token=%q", got)
	}
}

func TestLSPlatformLinuxExecutableBoundaries(t *testing.T) {
	for _, source := range []string{"argv0", "exe"} {
		t.Run(source, func(t *testing.T) {
			if source == "exe" && runtime.GOOS == "windows" {
				t.Skip("symlink fixture requires Windows developer mode")
			}
			root := t.TempDir()
			name := "antigravity"
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			executable := filepath.Join(root, "My Apps", name)
			pathFixture(t, executable, []byte("fixture, never executed"), 0700)
			argv0 := executable
			if source == "exe" {
				argv0 = "unrelated-argv0"
			}
			pathFixture(t, filepath.Join(root, "42", "cmdline"), []byte(argv0+"\x00--workspace\x00/other/antigravity-ide\x00"), 0600)
			pathFixture(t, filepath.Join(root, "42", "stat"), []byte("42 (antigravity) S 1 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 100"), 0600)
			if source == "exe" {
				if err := os.Symlink(executable, filepath.Join(root, "42", "exe")); err != nil {
					t.Fatal(err)
				}
			}
			p := &ProcessProbe{runCommand: func(context.Context, string, ...string) ([]byte, error) {
				t.Fatal("fixture must not fall back to OS probing")
				return nil, os.ErrPermission
			}}
			snapshots, err := p.scanProcessesLinuxAt(context.Background(), root)
			if err != nil || len(snapshots) != 1 || snapshots[0].executablePath != executable {
				t.Fatalf("lost executable boundary: %+v %v", snapshots, err)
			}
			if host, ok := ClassifyHost(snapshots[0]); !ok || host != model.HostTypeApp {
				t.Fatalf("wrong process identity: %s %v", host, ok)
			}
			manager := &ProcessManager{scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }}
			manager.SetCustomPaths(map[string]string{string(model.HostTypeApp): executable})
			pids, err := manager.findHostPidsContext(context.Background(), model.HostTypeApp)
			if source == "argv0" {
				if err != nil || len(pids) != 0 {
					t.Fatalf("argv-only process was accepted for termination: %v %v", pids, err)
				}
			} else if err != nil || !reflect.DeepEqual(pids, []int{42}) {
				t.Fatalf("verified executable not found: %v %v", pids, err)
			}
		})
	}
}

func TestLSPlatformExecutableIdentityDelivery(t *testing.T) {
	clearLanguageServerPortCache()
	t.Cleanup(clearLanguageServerPortCache)
	snapshot := ProcessSnapshot{PID: 42, CommandLine: "language_server --csrf_token=fixture", executablePath: "/opt/antigravity/resources/bin/language_server"}
	snapshots := []ProcessSnapshot{snapshot}
	h := NewConnectRPCHandler()
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
	resolutions := 0
	h.findListeningPorts = func(context.Context, int) ([]int, error) { resolutions++; return []int{50400}, nil }
	deliveries := 0
	h.httpClient = &http.Client{Transport: hostTestTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/SetCloudCodeURL") {
			deliveries++
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	m := NewHostManager()
	m.scanProcessesHook = h.scanProcesses
	if hasTarget, err := m.hasDeliveryTargetContext(context.Background(), model.HostTypeApp); err != nil || !hasTarget {
		t.Fatalf("confirmed executable was lost before delivery: %v %v", hasTarget, err)
	}
	candidates, err := languageServerCandidates(context.Background(), model.HostTypeApp, snapshots, h.findListeningPorts)
	if err != nil || len(candidates) != 1 || candidates[0].identity.executablePath != snapshot.executablePath {
		t.Fatalf("email discovery lost executable: %+v %v", candidates, err)
	}
	lsPortCache.Store(candidates[0].identity, lsCachedPort{Port: 60000, Timestamp: time.Now()})
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeApp); err != nil || n != 1 || deliveries != 1 {
		t.Fatalf("confirmed executable was not delivered: %d %v deliveries=%d", n, err, deliveries)
	}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8322, model.HostTypeApp); err != nil || n != 1 || resolutions != 3 {
		t.Fatalf("same executable failed to reuse endpoint: %d %v resolutions=%d", n, err, resolutions)
	}
	// 相同 PID/argv 被另一安装复用，必须失效端点、节流和邮箱端口缓存。
	snapshots[0].executablePath = "/other/antigravity/resources/bin/language_server"
	candidates, err = languageServerCandidates(context.Background(), model.HostTypeApp, snapshots, h.findListeningPorts)
	if err != nil || len(candidates) != 1 || !reflect.DeepEqual(candidates[0].Ports, []int{50400}) {
		t.Fatalf("email cache crossed executable identity: %+v %v", candidates, err)
	}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8322, model.HostTypeApp); err != nil || n != 1 || resolutions != 5 {
		t.Fatalf("changed executable borrowed cached endpoint: %d %v resolutions=%d", n, err, resolutions)
	}
	snapshots[0].executablePath = "/tmp/language_server"
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8323, model.HostTypeApp); err != nil || n != 0 || deliveries != 3 {
		t.Fatalf("unrelated executable was targeted: %d %v deliveries=%d", n, err, deliveries)
	}
}

func TestLSPlatformReadinessRetry(t *testing.T) {
	for _, scenario := range []string{"listen", "heartbeat", "partial", "exhausted", "permanent", "mixed", "canceled"} {
		t.Run(scenario, func(t *testing.T) {
			h := NewConnectRPCHandler()
			var scans atomic.Int32
			h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) {
				scans.Add(1)
				snapshots := []ProcessSnapshot{{PID: 11, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=app`}}
				if scenario == "partial" || scenario == "exhausted" || scenario == "mixed" {
					snapshots = append(snapshots, ProcessSnapshot{PID: 22, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=other`})
				}
				return snapshots, nil
			}
			h.findListeningPorts = func(_ context.Context, pid int) ([]int, error) {
				if scenario == "permanent" || scenario == "mixed" && pid == 11 {
					return nil, os.ErrPermission
				}
				if scenario == "listen" && scans.Load() == 1 || scenario == "partial" && pid == 22 && scans.Load() == 1 || (scenario == "exhausted" || scenario == "mixed") && pid == 22 {
					return nil, nil
				}
				return []int{10000 + pid}, nil
			}
			h.httpClient = &http.Client{Transport: hostTestTransport(func(*http.Request) (*http.Response, error) {
				status := 200
				if scenario == "heartbeat" && scans.Load() == 1 {
					status = 503
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			})}
			manager := &HostManager{connectRPCHandler: h}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if scenario == "canceled" {
				cancel()
			}
			n, err := manager.applyEndpointContext(ctx, model.HostTypeApp, 8321, 2)
			switch scenario {
			case "permanent", "mixed":
				if !errors.Is(err, os.ErrPermission) || scans.Load() != 1 {
					t.Fatalf("permanent error retried/lost: %d %v", scans.Load(), err)
				}
			case "canceled":
				if !errors.Is(err, context.Canceled) || scans.Load() != 0 {
					t.Fatalf("canceled operation scanned: %d %v", scans.Load(), err)
				}
			case "exhausted":
				if n != 1 || err == nil || !retryableLSError(err) || scans.Load() != 2 {
					t.Fatalf("partial failure lost: %d %d %v", n, scans.Load(), err)
				}
			default:
				want := 1
				if scenario == "partial" {
					want = 2
				}
				if err != nil || n != want || scans.Load() != 2 {
					t.Fatalf("readiness retry failed: %d %d %v", n, scans.Load(), err)
				}
			}
		})
	}
}

func TestLSPlatformConfirmedDeliveryDoesNotRetryOrReprobeProtocol(t *testing.T) {
	h := NewConnectRPCHandler()
	scans, deliveries := 0, 0
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) {
		scans++
		return []ProcessSnapshot{{PID: 11, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=fixture`}}, nil
	}
	h.findListeningPorts = func(context.Context, int) ([]int, error) { return []int{10011}, nil }
	h.httpClient = &http.Client{Transport: hostTestTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/SetCloudCodeURL") {
			if r.URL.Scheme != "https" {
				t.Error("delivery discarded the confirmed HTTPS protocol")
			}
			deliveries++
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	manager := &HostManager{connectRPCHandler: h}
	for _, port := range []int{8321, 8321, 0, 0} {
		if delivered, err := manager.applyEndpointWithDeliveryIfTarget(t.Context(), model.HostTypeApp, port, true); err != nil || !delivered {
			t.Fatalf("same-target confirmation was treated as a missing delivery: %v", err)
		}
	}
	if scans != 4 || deliveries != 2 {
		t.Fatalf("confirmed delivery retried: scans=%d deliveries=%d", scans, deliveries)
	}
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) { return nil, nil }
	if delivered, confirmed, authSkipped, err := h.broadcastProxyURLForHost(context.Background(), 0, model.HostTypeApp); err != nil || delivered != 0 || confirmed != 0 || authSkipped != 0 {
		t.Fatalf("absent target was falsely acknowledged: %d %d %d %v", delivered, confirmed, authSkipped, err)
	}
}

func TestLSPlatformProbeFailureRetainsCauseAndStopsOnTimeout(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		t.Run(fmt.Sprintf("timeout=%v", timeout), func(t *testing.T) {
			h := NewConnectRPCHandler()
			var scans atomic.Int32
			h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) {
				scans.Add(1)
				return []ProcessSnapshot{{PID: 11, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=private-fixture-token`}}, nil
			}
			h.findListeningPorts = func(context.Context, int) ([]int, error) { return []int{10011}, nil }
			h.httpClient = &http.Client{Timeout: 20 * time.Millisecond, Transport: hostTestTransport(func(r *http.Request) (*http.Response, error) {
				if timeout {
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			})}
			manager := &HostManager{connectRPCHandler: h}
			_, err := manager.applyEndpointContext(context.Background(), model.HostTypeApp, 8321, 2)
			if err == nil || !strings.Contains(err.Error(), "port=10011") || !strings.Contains(err.Error(), "Heartbeat") || strings.Contains(err.Error(), "private-fixture-token") {
				t.Fatalf("probe error omitted diagnostics or exposed token: %v", err)
			}
			if timeout {
				if !errors.Is(err, context.DeadlineExceeded) || scans.Load() != 1 {
					t.Fatalf("timed-out endpoint was retried or lost cause: scans=%d err=%v", scans.Load(), err)
				}
			} else if !strings.Contains(err.Error(), "HTTP 403") {
				t.Fatalf("HTTP failure reason was lost: %v", err)
			}
		})
	}
}

func TestLSPlatformFailedDeliveryKeepsReceipts(t *testing.T) {
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeExtension, model.HostTypeIDE} {
		for _, existing := range []bool{false, true} {
			for _, partial := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/existing=%v/partial=%v", hostType, existing, partial), func(t *testing.T) {
					home := t.TempDir()
					for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
						t.Setenv(key, home)
					}
					ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(home, "receipts"))
					previous := ownership.GetDefaultOwnershipStore()
					ownership.SetDefaultOwnershipStoreForTest(ownershipStore)
					t.Cleanup(func() { ownership.SetDefaultOwnershipStoreForTest(previous) })
					ownership.SetSystemEnvironmentHooksForTest(func() (string, bool, error) {
						t.Fatal("unowned environment must not be probed")
						return "", false, os.ErrPermission
					}, nil, nil)
					t.Cleanup(func() { ownership.SetSystemEnvHooksForTest(nil, nil, nil) })
					if hostType != model.HostTypeApp {
						settings, err := hostSettingsPath(hostType)
						if err != nil {
							t.Fatal(err)
						}
						pathFixture(t, settings, []byte(`{"user":"keep"}`), 0600)
					}
					manager := NewHostManager()
					manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{}, nil }
					if existing {
						if err := manager.injectProxyByTypeContext(context.Background(), hostType, 8321); err != nil {
							t.Fatal(err)
						}
					}
					command := map[model.HostType]string{
						model.HostTypeApp:       `/opt/antigravity/resources/bin/language_server`,
						model.HostTypeExtension: `/home/test/.vscode/extensions/google.google-antigravity-1/bin/language_server`,
						model.HostTypeIDE:       `/opt/custom/extensions/antigravity/bin/language_server`,
					}[hostType]
					snapshots := []ProcessSnapshot{{PID: 11, CommandLine: command + " --csrf_token=one"}, {PID: 22, CommandLine: command + " --csrf_token=two"}}
					manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
					h := manager.connectRPCHandler
					h.scanProcesses = manager.scanProcessesHook
					h.findListeningPorts = func(_ context.Context, pid int) ([]int, error) {
						if partial && pid == 11 {
							return []int{10011}, nil
						}
						return nil, os.ErrPermission
					}
					var deliveries atomic.Int32
					h.httpClient = &http.Client{Transport: hostTestTransport(func(r *http.Request) (*http.Response, error) {
						if strings.HasSuffix(r.URL.Path, "/SetCloudCodeURL") {
							deliveries.Add(1)
						}
						return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
					})}
					if err := manager.injectProxyByTypeContext(context.Background(), hostType, 8321); err != nil {
						t.Fatalf("injectProxyByTypeContext failed: %v", err)
					}
					if (deliveries.Load() > 0) != partial {
						t.Fatalf("wrong fixture delivery count: %d", deliveries.Load())
					}
					if hosts := activeIntegrationHosts(ownershipStore); !reflect.DeepEqual(hosts, []model.HostType{hostType}) {
						t.Fatalf("failed broadcast removed recovery evidence: %v", hosts)
					}
					if hostType == model.HostTypeIDE {
						receipt, err := ownershipStore.ReadIdeReceipt()
						if err != nil || receipt == nil || receipt.OriginalContent != `{"user":"keep"}` {
							t.Fatalf("original IDE recovery evidence lost: %+v %v", receipt, err)
						}
					}
				})
			}
		}
	}
}

func TestLSPlatformBroadcastAndCacheIsolation(t *testing.T) {
	h := NewConnectRPCHandler()
	snapshots := []ProcessSnapshot{
		{PID: 11, CommandLine: `C:\Programs\Antigravity\resources\bin\language_server.exe --csrf_token=app`},
		{PID: 22, CommandLine: `/opt/custom/extensions/antigravity/bin/language_server --csrf_token=ide`},
		{PID: 33, CommandLine: `/home/test/.vscode/extensions/google.google-antigravity-1/bin/language_server --csrf_token=extension`},
		{PID: 44, CommandLine: `/home/test/.gemini/bin/agy --app_data_dir=antigravity --csrf_token=cli`},
		{PID: 55, CommandLine: `/tmp/unrelated --csrf_token=unknown`},
	}
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
	var resolutions atomic.Int32
	h.findListeningPorts = func(_ context.Context, pid int) ([]int, error) { resolutions.Add(1); return []int{10000 + pid}, nil }
	var mu sync.Mutex
	var deliveries []string
	h.httpClient = &http.Client{Transport: hostTestTransport(func(r *http.Request) (*http.Response, error) {
		if err := r.Context().Err(); err != nil {
			return nil, err
		}
		if strings.HasSuffix(r.URL.Path, "/SetCloudCodeURL") {
			mu.Lock()
			deliveries = append(deliveries, r.Header.Get("X-Codeium-Csrf-Token"))
			mu.Unlock()
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	for _, host := range []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeCLI} {
		n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, host)
		if err != nil || n != 1 {
			t.Fatalf("broadcast %s: n=%d err=%v", host, n, err)
		}
	}
	if !reflect.DeepEqual(deliveries, []string{"app", "ide", "extension", "cli"}) {
		t.Fatalf("cross-host deliveries=%v", deliveries)
	}
	if n, err := h.BroadcastProxyURL(context.Background(), 8321); n != 0 || err != nil {
		t.Fatalf("same identity not throttled: %d %v", n, err)
	}
	if n, err := h.BroadcastProxyURL(context.Background(), 8322); n != 4 || err != nil || resolutions.Load() != 12 {
		t.Fatalf("warm cache broadcast=%d err=%v resolutions=%d", n, err, resolutions.Load())
	}
	candidates, err := h.DiscoverLanguageServers(context.Background())
	if err != nil || len(candidates) != 4 {
		t.Fatalf("discovery=%v %v", candidates, err)
	}
	for _, cand := range candidates {
		ep := h.resolveSessionEndpoint(context.Background(), cand, time.Now())
		if ep == nil || ep.HostType != cand.HostType {
			t.Fatalf("cached session lost ownership for %d", cand.PID)
		}
	}
	// PID 被另一宿主复用，必须同时绕过旧端点缓存和注入节流。
	snapshots = []ProcessSnapshot{{PID: 11, CommandLine: `/custom/extensions/antigravity/bin/language_server --csrf_token=new-ide`}}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8322, model.HostTypeIDE); n != 1 || err != nil || resolutions.Load() != 17 {
		t.Fatalf("reused PID: %d %v resolutions=%d", n, err, resolutions.Load())
	}
	if deliveries[len(deliveries)-1] != "new-ide" || h.endpointCache[11].HostType != model.HostTypeIDE {
		t.Fatal("reused PID borrowed App endpoint")
	}
	snapshots = []ProcessSnapshot{{PID: 11, CommandLine: `/tmp/language_server --csrf_token=unknown`}}
	if n, err := h.BroadcastProxyURL(context.Background(), 8323); n != 0 || err != nil || resolutions.Load() != 17 {
		t.Fatal("unknown process received cached broadcast")
	}
}

func TestLSPlatformPortDiscoveryAndEmailCandidates(t *testing.T) {
	clearLanguageServerPortCache()
	t.Cleanup(clearLanguageServerPortCache)
	fake := func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "netstat.exe" || !reflect.DeepEqual(args, []string{"-ano", "-p", "tcp"}) {
			t.Fatalf("unexpected command %s %v", name, args)
		}
		return []byte("TCP 127.0.0.1:50200 0.0.0.0:0 LISTENING 42\r\nTCP [::1]:50200 [::]:0 LISTENING 42\r\nTCP 0.0.0.0:50201 0.0.0.0:0 LISTENING 142\r\nTCP 0.0.0.0:50202 0.0.0.0:0 ESTABLISHED 42\r\nTCP 0.0.0.0:70000 0.0.0.0:0 LISTENING 42\r\nTCP [::1]:50203 [::]:0 LISTENING 42\r\n"), nil
	}
	find := func(ctx context.Context, pid int) ([]int, error) {
		return discoverListeningPorts(ctx, "windows", pid, fake)
	}
	snapshot := ProcessSnapshot{PID: 42, CommandLine: `"C:\Programs\Antigravity\resources\bin\language_server.exe" --csrf_token=app --https_server_port=0`}
	cs, err := languageServerCandidates(context.Background(), "app", []ProcessSnapshot{snapshot}, find)
	if err != nil || len(cs) != 1 || !reflect.DeepEqual(cs[0].Ports, []int{50200}) {
		t.Fatalf("Windows dynamic ports=%v err=%v", cs, err)
	}
	lsPortCache.Store(cs[0].identity, lsCachedPort{Port: 60000, Timestamp: time.Now()})
	snapshot.CommandLine = `/custom/extensions/antigravity/bin/language_server --csrf_token=ide`
	cs, err = languageServerCandidates(context.Background(), "ide", []ProcessSnapshot{snapshot}, find)
	if err != nil || len(cs) != 1 || !reflect.DeepEqual(cs[0].Ports, []int{50200}) {
		t.Fatal("email cache crossed host identity")
	}
	missing := &exec.Error{Name: "lsof", Err: exec.ErrNotFound}
	findMissing := func(ctx context.Context, pid int) ([]int, error) {
		return discoverListeningPorts(ctx, "linux", pid, func(context.Context, string, ...string) ([]byte, error) { return nil, missing })
	}
	cs, err = languageServerCandidates(context.Background(), "ide", []ProcessSnapshot{snapshot}, findMissing)
	if len(cs) != 0 || !errors.Is(err, exec.ErrNotFound) || !strings.Contains(err.Error(), "lsof") {
		t.Fatalf("missing lsof concealed: %v %v", cs, err)
	}
	h := NewConnectRPCHandler()
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{snapshot}, nil }
	h.findListeningPorts = findMissing
	if n, err := h.BroadcastProxyURL(context.Background(), 8321); n != 0 || !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("broadcast concealed probe error: %d %v", n, err)
	}
	// 无法校验监听进程时，命令行端口也不能用于发送令牌。
	snapshot.CommandLine += " --https_server_port=50400"
	cs, err = languageServerCandidates(context.Background(), "ide", []ProcessSnapshot{snapshot}, findMissing)
	if len(cs) != 0 || !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("unverified explicit port accepted=%v %v", cs, err)
	}
}

func TestLSPlatformAccountFailureKeepsManagedState(t *testing.T) {
	t.Cleanup(SetLocalGeminiAPIKeyCredentialHooksForTest(func(context.Context) (bool, error) { return true, nil }, nil))
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(home, "receipts"))
	previous := ownership.GetDefaultOwnershipStore()
	ownership.SetDefaultOwnershipStoreForTest(ownershipStore)
	t.Cleanup(func() { ownership.SetDefaultOwnershipStoreForTest(previous) })
	fakeOwnershipEnvironment(t, "", false)
	if err := ownershipStore.EnableLaunchIntegration(model.HostTypeApp, 8321); err != nil {
		t.Fatal(err)
	}
	before := readOwnershipTestFile(t, ownershipStore.LaunchFile())
	gui := filepath.Join(home, "antigravity")
	if runtime.GOOS == "darwin" {
		gui = filepath.Join(home, "Antigravity.app", "Contents", "MacOS", "Antigravity")
	} else if runtime.GOOS == "windows" {
		gui = filepath.Join(home, "Antigravity.exe")
	}
	pathFixture(t, gui, []byte("fixture, never executed"), 0700)
	manager := NewHostManager()
	manager.SetCustomPaths(map[string]string{model.HostTypeApp: gui})
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) {
		// 缺少 CSRF token 在任何端口查询或 HTTP 请求前失败，不接触真实服务。
		return []ProcessSnapshot{{PID: 42, CommandLine: "/opt/antigravity/resources/bin/language_server"}}, nil
	}
	status, err := manager.DetectHostContext(context.Background(), model.HostTypeApp, 8321)
	var accountErr *hostAccountProbeError
	if !status.LocalGeminiApiKeyActive || status.LocalGeminiApiKeySource != "credential" {
		t.Fatalf("account failure hid credential conflict: %+v", status)
	}
	if !errors.As(err, &accountErr) {
		t.Fatalf("account error lost instead of reaching sync: %v", err)
	}
	if status.IntegrationState != model.IntegrationManaged || status.ConfigurationState != model.ConfigStateMatched || !status.CanDisable || !status.CanLaunch || status.ActiveEmail != nil {
		t.Fatalf("account failure destroyed confirmed ownership/recovery: %+v", status)
	}
	if !strings.Contains(status.Name, "账号状态读取失败") || status.ConfiguredEndpoint == nil || *status.ConfiguredEndpoint != "http://127.0.0.1:8321" {
		t.Fatalf("missing diagnostic or configured endpoint: %+v", status)
	}
	legacy := manager.DetectHost(model.HostTypeApp, 8321)
	if legacy.IntegrationState != model.IntegrationManaged || !legacy.CanDisable {
		t.Fatalf("compatibility API lost managed state: %+v", legacy)
	}
	if readOwnershipTestFile(t, ownershipStore.LaunchFile()) != before {
		t.Fatal("account probe changed recovery evidence")
	}
}

type lsFailingReader struct{}

func (lsFailingReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestLSPlatformEmailFailurePropagation(t *testing.T) {
	clearLanguageServerPortCache()
	t.Cleanup(clearLanguageServerPortCache)
	for _, scenario := range []string{"transport", "status", "read", "oversize", "json", "shape", "email", "empty", "success", "fallback", "canceled"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if scenario == "canceled" {
				cancel()
			}
			var requests int
			client := &http.Client{Transport: hostTestTransport(func(r *http.Request) (*http.Response, error) {
				requests++
				if scenario == "transport" || scenario == "fallback" && r.URL.Port() == "10011" {
					return nil, io.ErrUnexpectedEOF
				}
				status := 200
				var body io.Reader = strings.NewReader(`{"userStatus":{"email":"live@example.com"}}`)
				switch scenario {
				case "status":
					status = 500
				case "read":
					body = lsFailingReader{}
				case "oversize":
					body = strings.NewReader(strings.Repeat("x", lsMaxResponse+1))
				case "json":
					body = strings.NewReader(`{"userStatus":`)
				case "shape":
					body = strings.NewReader(`{"userStatus":[]}`)
				case "email":
					body = strings.NewReader(`{"userStatus":{"email":42}}`)
				case "empty":
					body = strings.NewReader(`{"userStatus":{}}`)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(body)}, nil
			})}
			candidates := []lsCandidate{{PID: 11, Ports: []int{10011}}}
			if scenario == "fallback" {
				candidates = append(candidates, lsCandidate{PID: 22, Ports: []int{10022}})
			}
			info, err := probeLanguageServerCandidateUserStatus(ctx, candidates, nil, func(ctx context.Context, c lsCandidate, port int) (lsUserStatusInfo, error) {
				return requestLanguageServerUserStatusInfoWithClient(ctx, c, port, client)
			})
			switch scenario {
			case "success", "fallback":
				if err != nil || info == nil || info.Email != "live@example.com" {
					t.Fatalf("successful candidate lost: %v %v", info, err)
				}
			case "empty":
				if info != nil || err != nil {
					t.Fatalf("confirmed signed-out account became failure: %v %v", info, err)
				}
			case "canceled":
				if !errors.Is(err, context.Canceled) || requests != 0 {
					t.Fatalf("cancellation lost: %d %v", requests, err)
				}
			default:
				if info != nil || err == nil {
					t.Fatalf("unknown account became successful empty evidence: %v %v", info, err)
				}
			}
		})
	}
	for _, token := range []string{"", " --csrf_token=fixture"} {
		snapshots := []ProcessSnapshot{{PID: 11, CommandLine: `/opt/antigravity/resources/bin/language_server` + token}}
		if _, err := languageServerCandidates(context.Background(), "app", snapshots, func(context.Context, int) ([]int, error) { return nil, nil }); err == nil {
			t.Fatal("known LS with unavailable token/port became an empty successful scan")
		}
	}
}

func TestLSPlatformProcessScanFixtures(t *testing.T) {
	p := &ProcessProbe{runCommand: func(_ context.Context, name string, _ ...string) ([]byte, error) {
		if name == "powershell.exe" {
			return []byte("42\t1\tlanguage_server.exe\t2026-10-26T10:00:01Z\tC:\\Program Files\\Antigravity\\resources\\bin\\language_server.exe\t\"C:\\Program Files\\Antigravity\\resources\\bin\\language_server.exe\" --csrf_token=x\r\n"), nil
		}
		return []byte("42 1 /Applications/Antigravity IDE.app/Contents/Resources/bin/language_server --csrf_token=x\n"), nil
	}}
	p.darwinTable = func() (map[int]processIdentity, error) {
		return map[int]processIdentity{42: {ppid: 1, start: 100}}, nil
	}
	p.darwinIdentity = func(int) (processIdentity, error) {
		return processIdentity{ppid: 1, start: 100, path: "/Applications/Antigravity IDE.app/Contents/Resources/bin/language_server"}, nil
	}
	windows, err := p.scanProcessesWindows(context.Background())
	if err != nil || len(windows) != 1 {
		t.Fatalf("Windows scan=%v %v", windows, err)
	}
	if owner, _ := ClassifyHost(windows[0]); owner != model.HostTypeApp {
		t.Fatalf("Windows owner=%s", owner)
	}
	darwin, err := p.scanProcessesDarwin(context.Background())
	if err != nil || len(darwin) != 1 {
		t.Fatalf("Darwin scan=%v %v", darwin, err)
	}
	if owner, _ := ClassifyHost(darwin[0]); owner != model.HostTypeIDE {
		t.Fatalf("Darwin owner=%s", owner)
	}
	p.runCommand = func(_ context.Context, name string, _ ...string) ([]byte, error) {
		if name != "powershell.exe" {
			t.Fatal("unsafe tasklist fallback")
		}
		return nil, os.ErrPermission
	}
	if _, err := p.scanProcessesWindows(context.Background()); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("scan failure lost: %v", err)
	}
	for _, name := range []string{"Code.exe", "Code - Insiders.exe"} {
		p.runCommand = func(context.Context, string, ...string) ([]byte, error) {
			return []byte("42\t1\t" + name + "\t\r\n"), nil
		}
		if _, err := p.scanProcessesWindows(context.Background()); err == nil {
			t.Fatalf("missing %s command line treated as a complete process scan", name)
		}
	}
	p.runCommand = func(context.Context, string, ...string) ([]byte, error) {
		return []byte("42\t1\tCode.exe\t2026-10-26T10:00:01Z\tC:\\Other\\Code.exe\t\r\n"), nil
	}
	if nonVSCode, err := p.scanProcessesWindows(context.Background()); err != nil || len(nonVSCode) != 1 {
		t.Fatalf("non-VSCode Code.exe without command line should not fail scan: %v %v", nonVSCode, err)
	} else if owner, ok := ClassifyHost(nonVSCode[0]); ok {
		t.Fatalf("non-VSCode Code.exe misclassified as %s", owner)
	}
	for _, name := range []string{"language_server.exe", "language_server_backup.exe", "notepad.exe", "VSCodium.exe", "Cursor.exe", "Windsurf.exe", "Trae.exe"} {
		p.runCommand = func(context.Context, string, ...string) ([]byte, error) {
			return []byte("42\t1\t" + name + "\t\r\n"), nil
		}
		snapshots, err := p.scanProcessesWindows(context.Background())
		if err != nil || len(snapshots) != 1 || snapshots[0].Executable != name || !snapshots[0].executableUnverified {
			t.Fatalf("inaccessible process %s lost from snapshot: %v %v", name, snapshots, err)
		}
		if owner, ok := ClassifyHost(snapshots[0]); ok {
			t.Fatalf("inaccessible process %s classified as %s", name, owner)
		}
	}
	p.runCommand = func(context.Context, string, ...string) ([]byte, error) {
		return []byte("42\t1\tlanguage_server.exe\t2026-10-26T10:00:01Z\tC:\\Antigravity\\resources\\bin\\language_server.exe\t\r\n" +
			"43\t1\tlanguage_server.exe\t2026-10-26T10:00:01Z\tC:\\Other\\language_server.exe\t\r\n"), nil
	}
	snapshots, err := p.scanProcessesWindows(context.Background())
	if err != nil || len(snapshots) != 2 {
		t.Fatalf("language servers without command lines lost: %v %v", snapshots, err)
	}
	if owner, ok := languageServerHost(snapshots[0]); !ok || owner != model.HostTypeApp {
		t.Fatalf("known executable owner=%q %v", owner, ok)
	}
	if owner, ok := languageServerHost(snapshots[1]); ok || uncertainLanguageServerTarget(snapshots[1], model.HostTypeApp) {
		t.Fatalf("generic executable treated as product: %q %v", owner, ok)
	}
}

func TestHostProbeCommandChild(t *testing.T) {
	if len(os.Args) > 1 && os.Args[len(os.Args)-1] == "host-probe-child" {
		time.Sleep(time.Minute)
	}
}

func TestLSPlatformProbeCommandCancellation(t *testing.T) {
	for _, timeout := range []time.Duration{100 * time.Millisecond, 5 * time.Second} {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		start := time.Now()
		_, err := runProbeCommand(ctx, os.Args[0], "-test.run=^TestHostProbeCommandChild$", "--", "host-probe-child")
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("command cancellation=%v", err)
		}
		if elapsed := time.Since(start); elapsed > hostProbeCommandTimeout+time.Second {
			t.Fatalf("command not reaped within bound: %v", elapsed)
		}
	}
}

func TestLSPlatformWatcherCancelsInFlightSample(t *testing.T) {
	entered := make(chan struct{})
	var calls, broadcasts atomic.Int32
	watcher := NewHostWatcherWithContext(func(ctx context.Context) []model.HostDetailedStatus {
		if calls.Add(1) > 1 {
			close(entered)
			<-ctx.Done()
		}
		return []model.HostDetailedStatus{{Type: model.HostTypeApp, IsRunning: calls.Load() > 1}}
	}, time.Millisecond, func(context.Context, []model.HostDetailedStatus) { broadcasts.Add(1) })
	watcher.Start()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("sample not entered")
	}
	done := make(chan struct{})
	go func() { watcher.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Stop did not cancel in-flight detection")
	}
	if broadcasts.Load() != 0 {
		t.Fatal("cancelled sample broadcast a stale update")
	}
}
