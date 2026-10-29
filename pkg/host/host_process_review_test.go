package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestHostControlResolvedSharedHub(t *testing.T) {
	for _, tt := range []struct {
		name, main, target string
		host               model.HostType
	}{
		{"ide", `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, "ide", model.HostTypeIDE},
		{"vscode", `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, "extension", model.HostTypeExtension},
	} {
		t.Run(tt.name, func(t *testing.T) {
			processes := []ProcessSnapshot{{PID: 30, PPID: 10, CommandLine: `/home/test/.gemini/bin/agy --hub`, executablePath: `/home/test/.gemini/bin/agy`, startTime: 200}, {PID: 10, PPID: 1, CommandLine: tt.main, executablePath: tt.main, startTime: 100}}
			manager := &ProcessManager{scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return processes, nil }}
			pids, err := manager.findHostPidsContext(context.Background(), tt.host)
			if err != nil || !reflect.DeepEqual(pids, []int{10}) {
				t.Fatalf("%s control=%v %v", tt.target, pids, err)
			}
		})
	}
}

func TestCLIControlDoesNotTerminateSharedHub(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "PATH"} {
		t.Setenv(key, home)
	}
	name := "agy"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable := filepath.Join(home, name)
	pathFixture(t, executable, []byte("fixture, never executed"), 0700)
	hub := ProcessSnapshot{PID: 30, PPID: 10, CommandLine: `"` + executable + `" --hub`, executablePath: executable, startTime: 200}
	for _, tt := range []struct {
		name    string
		main    string
		unknown bool
	}{
		{"IDE", `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, false},
		{"VS Code", `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, false},
		{"unknown", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			snapshots := []ProcessSnapshot{hub}
			if tt.main != "" {
				snapshots = append(snapshots, ProcessSnapshot{PID: 10, PPID: 1, CommandLine: tt.main, executablePath: tt.main, startTime: 100})
			}
			controller := &launcherFailController{}
			manager := &ProcessManager{
				controller:    controller,
				scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil },
				verifyProcess: func(int) (processIdentity, error) { return processIdentity{path: executable, start: 200}, nil },
			}
			manager.SetCustomPaths(map[string]string{model.HostTypeCLI: executable})
			result, err := manager.ControlHostProcess(model.HostTypeCLI, "stop")
			if (err != nil) != tt.unknown || result.Success == tt.unknown || controller.calls != 0 {
				t.Fatalf("shared hub control: result=%+v err=%v calls=%d", result, err, controller.calls)
			}
			if !tt.unknown {
				snapshots = append(snapshots, ProcessSnapshot{PID: 31, PPID: 1, CommandLine: `"` + executable + `" --app_data_dir=antigravity`, executablePath: executable, startTime: 300})
				if pids, err := manager.findHostPidsContext(context.Background(), model.HostTypeCLI); err != nil || !reflect.DeepEqual(pids, []int{31}) {
					t.Fatalf("CLI and editor hub not isolated: %v %v", pids, err)
				}
			}
		})
	}
}

func TestCLIControlUsesResolvedInstallation(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "PATH"} {
		t.Setenv(key, home)
	}
	executable := filepath.Join(home, ".local", "bin", "agy")
	if runtime.GOOS == "windows" {
		executable = filepath.Join(home, "bin", "agy.exe")
	}
	actual := executable
	if runtime.GOOS != "windows" {
		actual = filepath.Join(home, "installation", "agy")
		pathFixture(t, actual, []byte("fixture, never executed"), 0700)
		if err := os.MkdirAll(filepath.Dir(executable), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(actual, executable); err != nil {
			t.Fatal(err)
		}
	} else {
		pathFixture(t, executable, []byte("fixture, never executed"), 0700)
	}
	snapshot := ProcessSnapshot{PID: 12345, CommandLine: `"` + executable + `" chat`, executablePath: actual, startTime: 100}
	manager := &ProcessManager{
		controller:    &launcherFailController{},
		scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{snapshot}, nil },
		resolveInstallation: func(ctx context.Context, host model.HostType, custom string) (hostInstallation, error) {
			if host != model.HostTypeCLI || custom != "" {
				t.Fatalf("unexpected resolver input: %s %q", host, custom)
			}
			return resolveHostCandidates(ctx, runtime.GOOS, host, []string{executable}, func(context.Context, []string) ([]string, error) {
				t.Fatal("fixture must not read the registry")
				return nil, nil
			})
		},
	}
	if pids, err := manager.findHostPidsContext(context.Background(), model.HostTypeCLI); err != nil || !reflect.DeepEqual(pids, []int{snapshot.PID}) {
		t.Fatalf("resolved CLI skipped: %v %v", pids, err)
	}
	snapshot.startTimeUnverified = true
	if _, err := manager.findHostPidsContext(context.Background(), model.HostTypeCLI); err == nil {
		t.Fatal("unverified CLI start time accepted")
	}
	snapshot.startTimeUnverified = false
	snapshot.CommandLine = ""
	if _, err := manager.findHostPidsContext(context.Background(), model.HostTypeCLI); err == nil {
		t.Fatal("CLI with unknown hub arguments accepted")
	}
	snapshot.CommandLine = `"` + executable + `" chat`
	snapshot.executablePath = filepath.Join(home, "unrelated")
	if _, err := manager.findHostPidsContext(context.Background(), model.HostTypeCLI); err == nil {
		t.Fatal("argv-only resolved installation was silently skipped")
	}
	snapshot.executablePath = actual
	manager.resolveInstallation = func(context.Context, model.HostType, string) (hostInstallation, error) {
		return hostInstallation{}, os.ErrNotExist
	}
	if _, err := manager.findHostPidsContext(context.Background(), model.HostTypeCLI); err == nil {
		t.Fatal("unresolved default installation candidate skipped")
	}
	manager.resolveInstallation = func(context.Context, model.HostType, string) (hostInstallation, error) {
		return hostInstallation{}, os.ErrPermission
	}
	if _, err := manager.findHostPidsContext(context.Background(), model.HostTypeCLI); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("installation permission failure lost: %v", err)
	}
	renamed := filepath.Join(home, "custom-agy")
	if runtime.GOOS == "windows" {
		renamed += ".exe"
	}
	pathFixture(t, renamed, []byte("fixture, never executed"), 0700)
	manager.SetCustomPaths(map[string]string{model.HostTypeCLI: renamed})
	manager.resolveInstallation = func(_ context.Context, host model.HostType, custom string) (hostInstallation, error) {
		return normalizeHostInstallation(custom, runtime.GOOS, host)
	}
	snapshot = ProcessSnapshot{PID: 12345, CommandLine: `"` + renamed + `" --hub`, executablePath: renamed, startTime: 100}
	if _, err := manager.findHostPidsContext(context.Background(), model.HostTypeCLI); err == nil {
		t.Fatal("renamed unconfirmed hub accepted")
	}
}

func TestUnknownLanguageServerAncestorAndConflict(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(NewHostOwnershipStore(filepath.Join(home, "receipts")))
	t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
	fakeOwnershipEnvironment(t, "", false)
	ide := ProcessSnapshot{PID: 10, PPID: 1, CommandLine: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, executablePath: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, startTime: 100}
	ls := ProcessSnapshot{PID: 30, PPID: 10, CommandLine: `/opt/custom/extensions/antigravity/bin/language_server --csrf_token=fixture`, executablePath: `/opt/custom/extensions/antigravity/bin/language_server`, executableUnverified: true, startTime: 200}
	generic := ProcessSnapshot{PID: 30, PPID: 10, CommandLine: `/tmp/language_server --subclient_type=ide --csrf_token=fixture`, executablePath: `/tmp/language_server`, startTime: 200}
	for _, tt := range []struct {
		name             string
		processes        []ProcessSnapshot
		blocked, allowed []model.HostType
	}{
		{"product path with IDE ancestor", []ProcessSnapshot{ls, ide}, []model.HostType{model.HostTypeIDE}, []model.HostType{model.HostTypeApp, model.HostTypeExtension}},
		{"product path without ancestor", []ProcessSnapshot{ls}, nil, []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension}},
		{"generic with IDE ancestor", []ProcessSnapshot{generic, ide}, []model.HostType{model.HostTypeIDE}, []model.HostType{model.HostTypeApp, model.HostTypeExtension}},
		{"generic with VS Code ancestor", []ProcessSnapshot{generic, {PID: 10, PPID: 1, CommandLine: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, executablePath: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, startTime: 100}}, []model.HostType{model.HostTypeExtension, model.HostTypeVSCode}, []model.HostType{model.HostTypeApp, model.HostTypeIDE}},
		{"generic without ancestor", []ProcessSnapshot{generic}, nil, []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension}},
		{"unverified generic flag is not proof", []ProcessSnapshot{{PID: 30, PPID: 99, CommandLine: `/tmp/language_server --subclient_type=ide`, executableUnverified: true, startTime: 200}}, nil, []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension}},
		{"unverified generic with IDE ancestor", []ProcessSnapshot{{PID: 30, PPID: 10, CommandLine: `/tmp/language_server`, executableUnverified: true, startTime: 200}, ide}, []model.HostType{model.HostTypeIDE}, []model.HostType{model.HostTypeApp, model.HostTypeExtension}},
		{"conflicting ancestors", []ProcessSnapshot{ls, {PID: 10, PPID: 20, CommandLine: ide.CommandLine, executablePath: ide.executablePath, startTime: 100}, {PID: 20, PPID: 1, CommandLine: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, executablePath: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, startTime: 50}}, []model.HostType{model.HostTypeIDE, model.HostTypeExtension}, []model.HostType{model.HostTypeApp}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, process := range resolveProcessAncestry(tt.processes) {
				if owner, known := languageServerHost(process); known || owner != "" {
					t.Fatalf("PID %d unexpectedly confirmed as %q", process.PID, owner)
				}
			}
			manager := NewHostManager()
			manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return tt.processes, nil }
			assertDelivery := fakeTargetProxyDelivery(t, manager, 0)
			for _, host := range []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeVSCode} {
				if n, err := manager.connectRPCHandler.BroadcastProxyURLForHost(context.Background(), 8321, host); err != nil || n != 0 {
					t.Fatalf("%s unknown-only broadcast: %d %v", host, n, err)
				}
			}
			for _, host := range tt.blocked {
				if _, err := manager.hasDeliveryTargetContext(context.Background(), host); err == nil {
					t.Fatalf("%s target accepted unknown", host)
				}
				// The public VS Code alias uses the same main-process key as extension.
				if host == model.HostTypeVSCode {
					continue
				}
				if err := manager.injectProxyByTypeContext(context.Background(), host, 8321); err == nil {
					t.Fatalf("%s takeover accepted unknown", host)
				}
				if err := manager.restoreProxyByTypeContext(context.Background(), host, 8321); err == nil {
					t.Fatalf("%s restore accepted unknown", host)
				}
			}
			for _, host := range tt.allowed {
				if found, err := manager.hasDeliveryTargetContext(context.Background(), host); err != nil || found {
					t.Fatalf("unrelated %s blocked: %v %v", host, found, err)
				}
				// App restore also migrates installation shims; do not touch real installations.
				if host == model.HostTypeApp {
					continue
				}
				if err := manager.injectProxyByTypeContext(context.Background(), host, 8321); err != nil {
					t.Fatalf("offline %s takeover: %v", host, err)
				}
				if err := manager.restoreProxyByTypeContext(context.Background(), host, 8321); err != nil {
					t.Fatalf("offline %s restore: %v", host, err)
				}
			}
			assertDelivery()
		})
	}
}

func TestLinuxPATHControlResolvedExecutable(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux PATH control")
	}
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension} {
		t.Run(string(hostType), func(t *testing.T) {
			dir := t.TempDir()
			exe := filepath.Join(dir, "real-editor")
			link := filepath.Join(dir, hostEntryNames("linux", hostType)[0])
			pathFixture(t, exe, []byte("fixture"), 0700)
			if err := os.Symlink(exe, link); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			manager := &ProcessManager{scanProcesses: func(context.Context) ([]ProcessSnapshot, error) {
				return []ProcessSnapshot{{PID: 30, PPID: 1, CommandLine: link, executablePath: exe, startTime: 100}}, nil
			}}
			got, err := manager.findHostProcessesContext(context.Background(), hostType)
			if err != nil || len(got) != 1 {
				t.Fatalf("processes=%v err=%v", got, err)
			}
			manager.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) {
				return []ProcessSnapshot{{PID: 30, PPID: 1, CommandLine: link, executableUnverified: true, startTime: 100}}, nil
			}
			if _, err := manager.findHostProcessesContext(context.Background(), hostType); err == nil {
				t.Fatal("unverified candidate accepted")
			}
		})
	}
}

func TestCustomEditorHubOwnership(t *testing.T) {
	for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeExtension} {
		t.Run(string(hostType), func(t *testing.T) {
			exe := filepath.Join(t.TempDir(), "custom-editor")
			if runtime.GOOS == "windows" {
				exe += ".exe"
			}
			pathFixture(t, exe, []byte("fixture"), 0700)
			exe, err := filepath.EvalSymlinks(exe)
			if err != nil {
				t.Fatal(err)
			}
			snapshots := []ProcessSnapshot{
				{PID: 30, PPID: 10, CommandLine: `/tmp/agy --hub`, executablePath: `/tmp/agy`, startTime: 200},
				{PID: 10, PPID: 1, CommandLine: exe, executablePath: exe, startTime: 100},
			}
			manager := NewHostManager()
			manager.SetCustomPaths(map[string]string{string(hostType): exe})
			manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
			manager.connectRPCHandler.scanProcesses = manager.scanProcessesHook
			if found, err := manager.hasDeliveryTargetContext(context.Background(), hostType); err != nil || !found {
				t.Fatalf("target=%v err=%v", found, err)
			}
			candidates, err := manager.connectRPCHandler.discoverLanguageServers(context.Background(), hostType)
			if err != nil || len(candidates) != 1 || candidates[0].HostType != hostType {
				t.Fatalf("candidates=%v err=%v", candidates, err)
			}
			other := model.HostTypeIDE
			if hostType == model.HostTypeIDE {
				other = model.HostTypeExtension
			}
			manager.SetCustomPaths(map[string]string{string(hostType): exe, string(other): exe})
			if found, err := manager.hasDeliveryTargetContext(context.Background(), hostType); err == nil || found {
				t.Fatalf("conflicting custom paths accepted: found=%v err=%v", found, err)
			}
		})
	}
}

func TestCustomInstallationUnidentifiedProcessesFailSafely(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(NewHostOwnershipStore(filepath.Join(home, "receipts")))
	t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
	fakeOwnershipEnvironment(t, "", false)
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeIDE} {
		t.Run(string(hostType), func(t *testing.T) {
			root := filepath.Join(home, string(hostType), "portable")
			name, lsName := "Renamed", "language_server"
			if runtime.GOOS == "darwin" {
				root += ".app"
			} else if runtime.GOOS == "windows" {
				name += ".exe"
				lsName += ".exe"
			}
			executable := filepath.Join(root, name)
			ls := filepath.Join(root, "resources", "bin", lsName)
			if runtime.GOOS == "darwin" {
				executable = filepath.Join(root, "Contents", "MacOS", name)
				ls = filepath.Join(root, "Contents", "Resources", "bin", lsName)
			}
			pathFixture(t, executable, []byte("fixture, never executed"), 0700)
			processes := []ProcessSnapshot{{PID: 42, CommandLine: `"` + ls + `" --csrf_token=fixture`, executablePath: ls, startTime: 100}}
			manager := NewHostManager()
			manager.SetCustomPaths(map[string]string{string(hostType): executable})
			manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return processes, nil }
			manager.connectRPCHandler.scanProcesses = manager.scanProcessesHook
			manager.connectRPCHandler.findListeningPorts = func(context.Context, int) ([]int, error) { return nil, nil }
			if found, err := manager.hasDeliveryTargetContext(context.Background(), hostType); err == nil || found {
				t.Fatalf("unidentified custom language server skipped: %v %v", found, err)
			}
			if err := manager.injectProxyByTypeContext(context.Background(), hostType, 8321); err == nil {
				t.Fatal("takeover falsely reported success")
			}
			if err := manager.restoreProxyByTypeContext(context.Background(), hostType, 8321); err == nil {
				t.Fatal("restore falsely reported success")
			}
			if _, err := manager.applyEndpointContext(context.Background(), hostType, 8321, 1); err == nil {
				t.Fatal("background delivery falsely reported success")
			}
			knownPath := `/opt/antigravity/resources/bin/language_server`
			if hostType == model.HostTypeIDE {
				knownPath = `/opt/custom/extensions/antigravity/bin/language_server`
			}
			confirmed := ProcessSnapshot{PID: 80, CommandLine: knownPath + " --csrf_token=fixture", executablePath: knownPath, startTime: 200}
			inaccessible := ProcessSnapshot{PID: 43, Executable: name, executableUnverified: true, startTimeUnverified: true}
			for _, unknown := range []ProcessSnapshot{processes[0], inaccessible} {
				for _, unknownFirst := range []bool{false, true} {
					t.Run(fmt.Sprintf("PID=%d/unknownFirst=%v", unknown.PID, unknownFirst), func(t *testing.T) {
						mixed := []ProcessSnapshot{confirmed, unknown}
						if unknownFirst {
							mixed[0], mixed[1] = mixed[1], mixed[0]
						}
						coexisting := NewHostManager()
						coexisting.SetCustomPaths(map[string]string{string(hostType): executable})
						coexisting.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return mixed, nil }
						assertDelivery := fakeTargetProxyDelivery(t, coexisting, confirmed.PID)
						if found, err := coexisting.hasDeliveryTargetContext(context.Background(), hostType); err != nil || !found {
							t.Fatalf("custom diagnostic vetoed confirmed LS: %v %v", found, err)
						}
						if n, err := coexisting.connectRPCHandler.BroadcastProxyURLForHost(context.Background(), 8321, hostType); err != nil || n != 1 {
							t.Fatalf("confirmed LS broadcast=%d %v", n, err)
						}
						assertDelivery("http://127.0.0.1:8321")
					})
				}
			}
			processes = []ProcessSnapshot{inaccessible}
			if _, err := manager.hasDeliveryTargetContext(context.Background(), hostType); err == nil {
				t.Fatal("inaccessible configured process ignored")
			}
			control := &ProcessManager{scanProcesses: manager.scanProcessesHook, controller: &launcherFailController{}}
			control.SetCustomPaths(map[string]string{string(hostType): executable})
			if _, err := control.findHostPidsContext(context.Background(), hostType); err == nil {
				t.Fatal("inaccessible configured process treated as stopped")
			}
			unrelated := filepath.Join(home, "other", "language_server")
			processes = []ProcessSnapshot{{PID: 44, CommandLine: unrelated, executablePath: unrelated, startTime: 100}}
			if found, err := manager.hasDeliveryTargetContext(context.Background(), hostType); err != nil || found {
				t.Fatalf("unrelated language server blocked: %v %v", found, err)
			}
			manager.SetCustomPaths(map[string]string{string(hostType): filepath.Join(home, "missing", name)})
			processes = []ProcessSnapshot{confirmed}
			if found, err := manager.hasDeliveryTargetContext(context.Background(), hostType); err == nil || found {
				t.Fatalf("invalid custom path ignored despite confirmed LS: %v %v", found, err)
			}
		})
	}
}

func TestEditorControlInstallationEvidence(t *testing.T) {
	for _, tt := range []struct {
		host model.HostType
		key  string
	}{
		{model.HostTypeIDE, "ide"},
		{model.HostTypeExtension, "extension"},
		{model.HostTypeVSCode, "vscode"},
	} {
		t.Run(tt.key, func(t *testing.T) {
			name := "custom-editor"
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			executable := filepath.Join(t.TempDir(), name)
			pathFixture(t, executable, []byte("fixture, never executed"), 0700)
			snapshot := ProcessSnapshot{PID: 12345, CommandLine: `"` + executable + `" --workspace=/tmp/antigravity-studio`, executablePath: executable, startTime: 100}
			manager := &ProcessManager{
				controller:    &stoppedHostFixtureController{},
				scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{snapshot}, nil },
				verifyProcess: func(int) (processIdentity, error) { return processIdentity{path: executable, start: 100}, nil },
			}
			manager.SetCustomPaths(map[string]string{tt.key: executable})
			if pids, err := manager.findHostPidsContext(context.Background(), tt.host); err != nil || !reflect.DeepEqual(pids, []int{snapshot.PID}) {
				t.Fatalf("configured editor not found: %v %v", pids, err)
			}
			snapshot.executableUnverified = true
			for _, unverifiedPath := range []string{"", filepath.Join(filepath.Dir(executable), "unverified-other")} {
				snapshot.executablePath = unverifiedPath
				result, err := manager.ControlHostProcess(tt.host, "stop")
				if err == nil || result.Success {
					t.Fatalf("unverified configured editor reported stopped: %+v %v", result, err)
				}
			}
			studioPath := filepath.Join(filepath.Dir(executable), "antigravity-studio", name)
			pathFixture(t, studioPath, []byte("fixture, never executed"), 0700)
			snapshot = ProcessSnapshot{PID: 12345, CommandLine: `"` + studioPath + `"`, executablePath: studioPath, startTime: 100}
			manager.SetCustomPaths(map[string]string{tt.key: studioPath})
			if result, err := manager.ControlHostProcess(tt.host, "stop"); err == nil || result.Success {
				t.Fatalf("ambiguous Studio path reported stopped: %+v %v", result, err)
			}
		})
	}
	for _, tt := range []struct {
		host model.HostType
		path string
	}{
		{model.HostTypeIDE, `C:\Program Files\Antigravity-IDE\_\Antigravity-IDE.exe`},
		{model.HostTypeExtension, `C:\Program Files\Microsoft VS Code\_\Code.exe`},
	} {
		snapshot := ProcessSnapshot{PID: 12345, CommandLine: `"` + tt.path + `" --workspace=/tmp/crashpad`, executablePath: tt.path, startTime: 100}
		manager := &ProcessManager{scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{snapshot}, nil }}
		if pids, err := manager.findHostPidsContext(context.Background(), tt.host); err != nil || !reflect.DeepEqual(pids, []int{snapshot.PID}) {
			t.Fatalf("known staged editor skipped: %v %v", pids, err)
		}
		snapshot.startTimeUnverified = true
		if _, err := manager.findHostPidsContext(context.Background(), tt.host); err == nil {
			t.Fatal("known editor with unverified start time was skipped")
		}
	}
}

type stoppedHostFixtureController struct{ calls int }

func (c *stoppedHostFixtureController) GracefulTerminate(context.Context, int) error {
	c.calls++
	return nil
}
func (c *stoppedHostFixtureController) ForceKillTree(context.Context, int) error {
	c.calls++
	return nil
}

// removingHostFixtureController 模拟进程真实退出：收到信号后从快照中移除该 PID。
type removingHostFixtureController struct {
	processes *[]ProcessSnapshot
	signaled  []int
}

func (c *removingHostFixtureController) GracefulTerminate(_ context.Context, pid int) error {
	c.signaled = append(c.signaled, pid)
	for i, process := range *c.processes {
		if process.PID == pid {
			*c.processes = append((*c.processes)[:i], (*c.processes)[i+1:]...)
			break
		}
	}
	return nil
}

func (c *removingHostFixtureController) ForceKillTree(context.Context, int) error { return nil }

func snapshotIdentity(processes *[]ProcessSnapshot) func(int) (processIdentity, error) {
	return func(pid int) (processIdentity, error) {
		for _, process := range *processes {
			if process.PID == pid {
				return processIdentity{path: process.executablePath, start: process.startTime}, nil
			}
		}
		return processIdentity{}, fmt.Errorf("PID %d is gone", pid)
	}
}

// 关闭只针对指定宿主主进程：归属不明或残留的语言服务既不是目标，也不阻断关闭。
func TestHostControlClosesOnlySelectedHost(t *testing.T) {
	for _, host := range []struct {
		typeName string
		main     string
		ls       string
	}{
		{string(model.HostTypeIDE), `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, `/Applications/Antigravity IDE.app/Contents/Resources/bin/language_server --csrf_token=x`},
		{string(model.HostTypeExtension), `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, `/home/test/.vscode/extensions/google.google-antigravity-1/bin/language_server --csrf_token=x`},
	} {
		for _, tt := range []struct {
			name  string
			extra ProcessSnapshot
		}{
			{"unowned hub", ProcessSnapshot{PID: 2147483621, PPID: 1, CommandLine: `/tmp/agy --hub --hub-port=58085`, executablePath: `/tmp/agy`, startTime: 300}},
			{"owned language server", ProcessSnapshot{PID: 2147483621, PPID: 2147483620, CommandLine: host.ls, executablePath: strings.Split(host.ls, " ")[0], startTime: 300}},
		} {
			t.Run(host.typeName+"/"+tt.name, func(t *testing.T) {
				main := ProcessSnapshot{PID: 2147483620, PPID: 1, CommandLine: host.main, executablePath: host.main, startTime: 100}
				processes := []ProcessSnapshot{main, tt.extra}
				controller := &removingHostFixtureController{processes: &processes}
				manager := &ProcessManager{
					controller:    controller,
					scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return processes, nil },
					verifyProcess: snapshotIdentity(&processes),
				}
				result, err := manager.ControlHostProcess(model.HostType(host.typeName), "stop")
				if err != nil || !result.Success {
					t.Fatalf("%s blocked host close: %+v %v", tt.name, result, err)
				}
				if !reflect.DeepEqual(controller.signaled, []int{main.PID}) {
					t.Fatalf("signalled %v, want only PID %d", controller.signaled, main.PID)
				}
			})
		}
	}
}

func TestListenerDiscoveryRequiresIPv4LoopbackCoverage(t *testing.T) {
	lsof := "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
		"ls 42 user 3u IPv6 0x1 0t0 TCP [::1]:41000 (LISTEN)\n" +
		"other 99 user 3u IPv4 0x2 0t0 TCP 127.0.0.1:41000 (LISTEN)\n" +
		"ls 42 user 3u IPv6 0x3 0t0 TCP *:41001 (LISTEN)\n" +
		"ls 42 user 3u IPv4 0x4 0t0 TCP 127.0.0.1:41002 (LISTEN)\n" +
		"ls 42 user 3u IPv4 0x5 0t0 TCP *:41003 (LISTEN)\n" +
		"ls 42 user 3u IPv4 0x6 0t0 TCP 127.0.0.2:41004 (LISTEN)\n" +
		"ls 42 user 3u IPv4 0x7 0t0 TCP *:41005 (LISTEN)\n" +
		"other 99 user 3u IPv4 0x8 0t0 TCP 127.0.0.1:41005 (LISTEN)\n" +
		"ls 42 user 3u IPv4 0x9 0t0 TCP 127.0.0.1:41006 (LISTEN)\n" +
		"other 99 user 3u IPv6 0xa 0t0 TCP *:41006 (LISTEN)\n" +
		"ls 42 user 3u IPv4 0xb 0t0 TCP 127.0.0.1:41007 (LISTEN)\n" +
		"other 99 user 3u IPv6 0xc 0t0 TCP [::ffff:127.0.0.1]:41007 (LISTEN)\n"
	netstat := "TCP [::1]:41000 [::]:0 LISTENING 42\r\nTCP 127.0.0.1:41000 0.0.0.0:0 LISTENING 99\r\nTCP [::]:41001 [::]:0 LISTENING 42\r\nTCP 127.0.0.1:41002 0.0.0.0:0 LISTENING 42\r\nTCP 0.0.0.0:41003 0.0.0.0:0 LISTENING 42\r\nTCP 127.0.0.2:41004 0.0.0.0:0 LISTENING 42\r\nTCP 0.0.0.0:41005 0.0.0.0:0 LISTENING 42\r\nTCP 127.0.0.1:41005 0.0.0.0:0 LISTENING 99\r\nTCP 127.0.0.1:41006 0.0.0.0:0 LISTENING 42\r\nTCP [::]:41006 [::]:0 LISTENING 99\r\nTCP 127.0.0.1:41007 0.0.0.0:0 LISTENING 42\r\nTCP [::ffff:127.0.0.1]:41007 [::]:0 LISTENING 99\r\n"
	for _, platform := range []string{"darwin", "linux", "windows"} {
		t.Run(platform, func(t *testing.T) {
			run := func(context.Context, string, ...string) ([]byte, error) {
				if platform == "windows" {
					return []byte(netstat), nil
				}
				return []byte(lsof), nil
			}
			ports, err := discoverListeningPorts(context.Background(), platform, 42, run)
			if err != nil || !reflect.DeepEqual(ports, []int{41002, 41003}) {
				t.Fatalf("ports=%v err=%v", ports, err)
			}
		})
	}
	// An IPv6-only LS cannot justify sending a token to an IPv4 listener owned by another PID.
	onlyIPv6 := func(context.Context, string, ...string) ([]byte, error) {
		return []byte("ls 42 user 3u IPv6 0x1 0t0 TCP [::1]:41000 (LISTEN)\nother 99 user 3u IPv4 0x2 0t0 TCP 127.0.0.1:41000 (LISTEN)\n"), nil
	}
	h := NewConnectRPCHandler()
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) {
		return []ProcessSnapshot{{PID: 42, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=fixture`}}, nil
	}
	h.findListeningPorts = func(ctx context.Context, pid int) ([]int, error) {
		return discoverListeningPorts(ctx, "darwin", pid, onlyIPv6)
	}
	requests := 0
	h.httpClient = &http.Client{Transport: lsTestTransport(func(*http.Request) (*http.Response, error) {
		requests++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeApp); n != 0 || err == nil || requests != 0 {
		t.Fatalf("IPv6-only request n=%d err=%v requests=%d", n, err, requests)
	}
}

func TestAppCLIControlRequiresInstallationPath(t *testing.T) {
	for _, host := range []model.HostType{model.HostTypeApp, model.HostTypeCLI} {
		t.Run(string(host), func(t *testing.T) {
			name := "antigravity"
			if host == model.HostTypeCLI {
				name = "agy"
			}
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			root := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "PATH"} {
				t.Setenv(key, root)
			}
			configured := filepath.Join(root, "configured", name)
			other := filepath.Join(root, "unrelated", name)
			pathFixture(t, configured, []byte("fixture, never executed"), 0700)
			pathFixture(t, other, []byte("fixture, never executed"), 0700)
			processes := []ProcessSnapshot{{PID: 21, CommandLine: other, executablePath: other, startTime: 100}, {PID: 22, CommandLine: configured, executablePath: configured, startTime: 100}}
			if host == model.HostTypeCLI {
				generic := filepath.Join(root, ".local", "bin", name)
				processes = append(processes, ProcessSnapshot{PID: 23, CommandLine: generic, executablePath: generic, startTime: 100})
			}
			manager := &ProcessManager{
				scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return processes, nil },
				resolveInstallation: func(_ context.Context, host model.HostType, custom string) (hostInstallation, error) {
					if custom == "" {
						return hostInstallation{}, os.ErrNotExist
					}
					return normalizeHostInstallation(custom, runtime.GOOS, host)
				},
			}
			if host == model.HostTypeCLI {
				if _, err := manager.findHostPidsContext(context.Background(), host); err == nil {
					t.Fatal("unverified default CLI candidate skipped")
				}
				processes = processes[:2]
			}
			pids, err := manager.findHostPidsContext(context.Background(), host)
			if err != nil || len(pids) != 0 {
				t.Fatalf("arbitrary same-name path accepted: %v %v", pids, err)
			}
			manager.SetCustomPaths(map[string]string{string(host): configured})
			pids, err = manager.findHostPidsContext(context.Background(), host)
			if err != nil || !reflect.DeepEqual(pids, []int{22}) {
				t.Fatalf("configured path not isolated: %v %v", pids, err)
			}
			known := `/Applications/Antigravity.app/Contents/MacOS/Antigravity`
			if host == model.HostTypeCLI {
				known = filepath.Join(root, ".gemini", "bin", name)
			}
			processes = append(processes, ProcessSnapshot{PID: 24, CommandLine: known, executablePath: known, startTime: 100})
			pids, err = manager.findHostPidsContext(context.Background(), host)
			if err != nil || !reflect.DeepEqual(pids, []int{22, 24}) {
				t.Fatalf("known installation skipped with custom path: %v %v", pids, err)
			}
		})
	}

}
