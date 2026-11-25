package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestSharedAgyAncestry(t *testing.T) {
	const hub = `/home/test/.gemini/bin/agy --hub --app_data_dir=antigravity --csrf_token=fixture`
	ide := ProcessSnapshot{PID: 10, PPID: 1, CommandLine: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, executablePath: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, startTime: 10}
	code := ProcessSnapshot{PID: 20, PPID: 1, CommandLine: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, executablePath: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, startTime: 10}
	child := ProcessSnapshot{PID: 30, PPID: 40, CommandLine: hub, startTime: 30}
	middle := ProcessSnapshot{PID: 40, PPID: 10, CommandLine: `/usr/bin/node`, startTime: 20}
	for _, tt := range []struct {
		name      string
		processes []ProcessSnapshot
		want      model.HostType
	}{
		{"IDE through helper", []ProcessSnapshot{child, middle, ide}, model.HostTypeIDE},
		{"VS Code through helper", []ProcessSnapshot{child, {PID: 40, PPID: 20, CommandLine: `/usr/bin/node`}, code}, model.HostTypeExtension},
		{"missing chain", []ProcessSnapshot{child, ide}, ""},
		{"missing above editor", []ProcessSnapshot{child, middle, {PID: 10, PPID: 99, CommandLine: ide.CommandLine, executablePath: ide.executablePath, startTime: 10}}, model.HostTypeIDE},
		{"IDE and VS Code conflict", []ProcessSnapshot{child, middle, {PID: 10, PPID: 20, CommandLine: ide.CommandLine, executablePath: ide.executablePath}, code}, ""},

		{"reused newer parent", []ProcessSnapshot{child, {PID: 40, PPID: 10, CommandLine: `/usr/bin/node`, startTime: 40}, ide}, ""},

		{"Linux same clock tick", []ProcessSnapshot{{PID: 30, PPID: 10, CommandLine: hub, executablePath: `/home/test/.gemini/bin/agy`, startTime: 30, startTimeCoarse: true}, {PID: 10, PPID: 1, CommandLine: `/opt/antigravity-ide/antigravity-ide`, executablePath: `/opt/antigravity-ide/antigravity-ide`, startTime: 30, startTimeCoarse: true}}, model.HostTypeIDE},
		{"unreadable Linux start time", []ProcessSnapshot{child, {PID: 40, PPID: 10, CommandLine: `/usr/bin/node`, startTimeUnverified: true}, ide}, ""},
		{"bare Code is not trusted", []ProcessSnapshot{child, middle, {PID: 10, PPID: 1, CommandLine: `Code`}}, ""},
		{"unreadable executable is not trusted", []ProcessSnapshot{child, middle, {PID: 10, PPID: 1, CommandLine: ide.CommandLine, executableUnverified: true}}, ""},
		{"workspace argument is not editor", []ProcessSnapshot{child, middle, {PID: 10, PPID: 1, CommandLine: `/usr/bin/node --workspace=/Applications/Antigravity IDE.app`}}, ""},
		{"data flag is not IDE", []ProcessSnapshot{{PID: 30, PPID: 1, CommandLine: hub + ` --app_data_dir=antigravity-ide`}}, ""},
		{"explicit extension conflicts with IDE", []ProcessSnapshot{{PID: 30, PPID: 10, CommandLine: `/home/test/.vscode/extensions/google.google-antigravity-1/bin/agy --hub`}, ide}, ""},
		{"explicit extension", []ProcessSnapshot{{PID: 30, PPID: 1, CommandLine: `/home/test/.vscode/extensions/google.google-antigravity-1/bin/agy --hub`}}, model.HostTypeExtension},
		{"CLI without hub", []ProcessSnapshot{{PID: 30, PPID: 1, CommandLine: `/home/test/.gemini/bin/agy --app_data_dir=antigravity`}}, model.HostTypeCLI},
		{"Windows IDE", []ProcessSnapshot{{PID: 30, PPID: 10, CommandLine: `"C:\Users\test\.gemini\bin\agy.exe" --hub`}, {PID: 10, PPID: 1, CommandLine: `"C:\Program Files\Antigravity-IDE\Antigravity-IDE.exe"`, executablePath: `C:\Program Files\Antigravity-IDE\Antigravity-IDE.exe`}}, model.HostTypeIDE},
		{"Linux VS Code", []ProcessSnapshot{{PID: 30, PPID: 10, CommandLine: hub}, {PID: 10, PPID: 1, CommandLine: `/usr/share/code/code`, executablePath: `/usr/share/code/code`}}, model.HostTypeExtension},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := languageServerHost(resolveProcessAncestry(tt.processes)[0])
			if got != tt.want || ok != (tt.want != "") {
				t.Fatalf("owner=%q known=%v, want %q", got, ok, tt.want)
			}
		})
	}
}

func TestCredentialPortOwner(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	ext := ""
	installRoot, mainEntry, serverDir := "/opt", "antigravity/antigravity", "antigravity/resources/bin"
	ideEntry := "antigravity-ide/antigravity-ide"
	switch runtime.GOOS {
	case "darwin":
		installRoot = "/Applications"
		mainEntry, serverDir = "Antigravity.app/Contents/MacOS/Antigravity", "Antigravity.app/Contents/Resources/bin"
		ideEntry = "Antigravity IDE.app/Contents/MacOS/Electron"
	case "windows":
		ext = ".exe"
		t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
		installRoot = filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")
		mainEntry, serverDir = "Antigravity/_/Antigravity.exe", "Antigravity/_/resources/bin"
		ideEntry = "Antigravity IDE/_/Antigravity IDE.exe"
	}
	appPath := filepath.Join(installRoot, mainEntry)
	pid := os.Getpid() + 100
	proc := func(id, parent int, start uint64, path, args string) ProcessSnapshot {
		return ProcessSnapshot{PID: id, PPID: parent, startTime: start, executablePath: path, CommandLine: path + args}
	}
	cli := proc(pid, 1, 20, filepath.Join(home, ".gemini", "bin", "agy"+ext), "")
	hub := cli
	hub.CommandLine += " --hub"
	hub.PPID = pid + 1
	editor := proc(hub.PPID, 1, 10, filepath.Join(home, "portable-editor"+ext), "")
	pathFixture(t, editor.executablePath, []byte("fixture"), 0700)
	ide := map[string]string{"ide": editor.executablePath}
	vscode := map[string]string{"vscode": editor.executablePath}
	conflict := map[string]string{"ide": editor.executablePath, "vscode": editor.executablePath}
	loose := proc(pid, 1, 20, filepath.Join(home, "other", "agy"+ext), "")
	unverified := cli
	unverified.executableUnverified = true
	withParent := func(s ProcessSnapshot, ppid int) ProcessSnapshot { s.PPID = ppid; return s }
	launcher := proc(pid+2, pid+3, 5, filepath.Join(home, "launcher"+ext), "")
	unreadable := launcher
	unreadable.startTimeUnverified, unreadable.executableUnverified = true, true
	launchedEditor := withParent(editor, launcher.PID)
	outerApp := proc(launcher.PPID, 1, 1, appPath, "")
	middle := proc(pid+4, editor.PID, 15, launcher.executablePath, "")
	relayHub := withParent(hub, middle.PID)
	unknownParent := editor
	unknownParent.CommandLine = ""
	portable := proc(pid, 1, 20, editor.executablePath, "")
	otherRoot := filepath.Join(home, "other")
	server := func(root string) ProcessSnapshot {
		return proc(pid, 1, 20, filepath.Join(root, serverDir, "language_server"+ext), "")
	}
	editorAt := func(root string) ProcessSnapshot {
		return proc(editor.PID, 1, 10, filepath.Join(root, ideEntry), "")
	}
	embeddedServer := func(root string) ProcessSnapshot {
		return proc(pid, 1, 20, filepath.Join(root, filepath.Dir(serverDir), "app", "extensions", "antigravity", "bin", "language_server"+ext), "")
	}
	shadowEditor := editorAt(otherRoot)
	shadowEditor.PID = pid
	configuredApp := map[string]string{"app": filepath.Join(otherRoot, mainEntry)}
	pathFixture(t, configuredApp["app"], []byte("fixture"), 0700)
	for _, tc := range []struct {
		name  string
		table []ProcessSnapshot
		paths map[string]string
		want  string
	}{
		{"installed app", []ProcessSnapshot{proc(pid, 1, 20, appPath, "")}, nil, "Antigravity App"},
		{"app layout outside installation", []ProcessSnapshot{proc(pid, 1, 20, filepath.Join(otherRoot, mainEntry), "")}, nil, ""},
		{"installed server", []ProcessSnapshot{server(installRoot)}, nil, "Antigravity App"},
		{"server layout outside installation", []ProcessSnapshot{server(otherRoot)}, nil, ""},
		{"configured installation server", []ProcessSnapshot{server(otherRoot)}, configuredApp, "Antigravity App"},
		{"configured installation does not trust sibling", []ProcessSnapshot{server(otherRoot + "-copy")}, configuredApp, ""},
		{"extension layout outside home", []ProcessSnapshot{proc(pid, 1, 20, filepath.Join(otherRoot, ".vscode", "extensions", "google.google-antigravity-1.0", "bin", "agy"+ext), " --hub")}, nil, ""},
		{"installed editor owns shared hub", []ProcessSnapshot{hub, editorAt(installRoot)}, nil, "Antigravity IDE"},
		{"editor layout outside installation cannot own hub", []ProcessSnapshot{hub, editorAt(otherRoot)}, nil, ""},
		{"embedded IDE suffix in App installation", []ProcessSnapshot{embeddedServer(installRoot)}, nil, ""},
		{"matching IDE layout only for display", []ProcessSnapshot{shadowEditor}, nil, ""},
		{"installed cli", []ProcessSnapshot{cli}, nil, "Antigravity CLI"},
		{"configured main", []ProcessSnapshot{portable}, ide, "Antigravity IDE"},
		{"configured cli", []ProcessSnapshot{portable}, map[string]string{"cli": editor.executablePath}, "Antigravity CLI"},
		{"configured app", []ProcessSnapshot{portable}, map[string]string{"app": editor.executablePath}, "Antigravity App"},
		{"extension install", []ProcessSnapshot{proc(pid, 1, 20, filepath.Join(home, ".vscode", "extensions", "google.google-antigravity-1.0", "bin", "agy"+ext), " --hub")}, nil, "VS Code"},
		{"main after launcher exit", []ProcessSnapshot{withParent(portable, launcher.PID)}, ide, "Antigravity IDE"},
		{"installed server with unreadable launcher", []ProcessSnapshot{withParent(server(installRoot), unreadable.PID), unreadable}, nil, "Antigravity App"},
		{"hub after launcher exit", []ProcessSnapshot{relayHub, middle, launchedEditor}, ide, "Antigravity IDE"},
		{"hub with unreadable launcher", []ProcessSnapshot{relayHub, middle, launchedEditor, unreadable}, ide, "Antigravity IDE"},
		{"reused launcher parent PID above proof", []ProcessSnapshot{relayHub, middle, launchedEditor, launcher, proc(launcher.PPID, 1, 50, appPath, "")}, ide, "Antigravity IDE"},
		{"missing link below editor", []ProcessSnapshot{relayHub, editor}, ide, ""},
		{"unreadable link below editor", []ProcessSnapshot{withParent(hub, unreadable.PID), withParent(unreadable, editor.PID), editor}, ide, ""},
		{"newer intermediate parent", []ProcessSnapshot{relayHub, proc(middle.PID, editor.PID, 21, middle.executablePath, ""), editor}, ide, ""},
		{"cycle into proof", []ProcessSnapshot{relayHub, middle, withParent(editor, middle.PID)}, ide, ""},
		{"main conflicts beyond unreadable launcher", []ProcessSnapshot{withParent(portable, unreadable.PID), unreadable, outerApp}, ide, ""},
		{"conflicting mappings above hub proof", []ProcessSnapshot{hub, withParent(editorAt(installRoot), launcher.PID), proc(launcher.PID, 1, 5, editor.executablePath, "")}, conflict, ""},
		{"configured hub", []ProcessSnapshot{hub, editor}, vscode, "VS Code"},
		{"conflicting paths", []ProcessSnapshot{hub, editor}, conflict, ""},
		{"missing parent", []ProcessSnapshot{hub}, ide, ""},
		{"incomplete parent identity", []ProcessSnapshot{hub, unknownParent}, ide, ""},
		{"duplicate PID", []ProcessSnapshot{hub, editor, editor}, ide, ""},
		{"unverified executable", []ProcessSnapshot{unverified}, nil, ""},
		{"name only", []ProcessSnapshot{loose}, nil, ""},
		{"app name only", []ProcessSnapshot{proc(pid, 1, 20, filepath.Join(home, "other", filepath.Base(appPath)), "")}, nil, ""},
		{"untrusted hub binary", []ProcessSnapshot{proc(pid, editor.PID, 20, loose.executablePath, " --hub"), editor}, ide, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tracker := &PortHostTracker{
				runCommand: func(_ context.Context, name string, _ ...string) ([]byte, error) {
					if name == "netstat.exe" {
						return fmt.Appendf(nil, "TCP 127.0.0.1:45678 127.0.0.1:8456 ESTABLISHED %d", pid), nil
					}
					return fmt.Appendf(nil, "fixture %d user TCP 127.0.0.1:45678->127.0.0.1:8456 (ESTABLISHED)", pid), nil
				},
				scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return tc.table, nil },
				verifyProcess: func(id int) (processIdentity, error) {
					for _, s := range tc.table {
						if s.PID == id {
							return processIdentity{ppid: s.PPID, start: s.startTime, path: s.executablePath}, nil
						}
					}
					return processIdentity{}, os.ErrNotExist
				},
			}
			if tc.name == "name only" && tracker.ResolveClient(45678, 8456) != "Antigravity CLI" {
				t.Fatal("expected name-only evidence to remain usable for display")
			}
			if tc.name == "matching IDE layout only for display" && tracker.ResolveClient(45678, 8456) != "Antigravity IDE" {
				t.Fatal("display classification no longer recognizes the editor layout")
			}
			resolve := func(paths map[string]string) string {
				return tracker.ResolveConnClientWithPaths("127.0.0.1:45678", "127.0.0.1:8456", paths)
			}
			if got := resolve(tc.paths); got != tc.want {
				t.Fatalf("credential owner=%q, want %q", got, tc.want)
			}
			if tc.name == "hub after launcher exit" {
				tc.table = append(tc.table, unreadable, outerApp)
				if resolve(ide) != "" {
					t.Fatal("previous proof hid a newly visible conflicting host")
				}
			}
			if tc.name == "configured hub" {
				tc.table[1].CommandLine += " --type=renderer"
				if resolve(vscode) != "" {
					t.Fatal("unchanged native identity hid a changed helper flag")
				}
				tc.table[1] = editor
				if got := tracker.ResolveConnClientWithPaths("127.0.0.2:45678", "127.0.0.1:8456", vscode); got != "" {
					t.Fatal("cached identity accepted for a different connection")
				}
				if resolve(ide) != "Antigravity IDE" || resolve(conflict) != "" || resolve(nil) != "" {
					t.Fatal("credential owner survived a changed or removed installation mapping")
				}
				tracker.verifyProcess = func(int) (processIdentity, error) { return processIdentity{}, os.ErrPermission }
				if resolve(ide) != "" {
					t.Fatal("credential owner survived failed live process verification")
				}
			}
		})
	}
}

func TestSharedAgyPlatformStartTimes(t *testing.T) {
	p := &ProcessProbe{runCommand: func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name == "powershell.exe" {
			return []byte("30\t10\tagy.exe\t2026-10-26T10:00:01.0000010Z\tC:\\Users\\test\\agy.exe\tC:\\Users\\test\\agy.exe --hub\r\n10\t1\tAntigravity-IDE.exe\t2026-10-26T10:00:01.0000000Z\tC:\\Antigravity-IDE\\Antigravity-IDE.exe\tC:\\Antigravity-IDE\\Antigravity-IDE.exe\r\n"), nil
		}
		if strings.Contains(strings.Join(args, " "), "lstart") {
			t.Fatal("localized ps lstart must not be parsed")
		}
		return []byte("30 10 /tmp/agy --hub --locale=中文\n10 1 /Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE\n"), nil
	}}
	identities := map[int]processIdentity{30: {ppid: 10, start: 1000002, path: "/tmp/agy"}, 10: {ppid: 1, start: 1000001, path: "/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE"}}
	p.darwinTable = func() (map[int]processIdentity, error) { return identities, nil }
	p.darwinIdentity = func(pid int) (processIdentity, error) { return identities[pid], nil }
	for _, scan := range []func(context.Context) ([]ProcessSnapshot, error){p.scanProcessesDarwin, p.scanProcessesWindows} {
		processes, err := scan(context.Background())
		if err != nil || len(processes) != 2 {
			t.Fatalf("platform scan=%v %v", processes, err)
		}
		if !strings.HasPrefix(processes[0].CommandLine, "/tmp/agy") && !strings.HasPrefix(processes[0].CommandLine, `C:\Users\test\agy.exe`) {
			t.Fatal("process arguments contaminated by timestamp")
		}
		if owner, ok := languageServerHost(resolveProcessAncestry(processes)[0]); !ok || owner != model.HostTypeIDE {
			t.Fatalf("platform ancestry=%q %v", owner, ok)
		}
		processes[1].startTime = processes[0].startTime
		if owner, ok := languageServerHost(resolveProcessAncestry(processes)[0]); ok {
			t.Fatalf("ambiguous platform timestamps accepted: %q", owner)
		}
	}
}

func TestWindowsProcessStartPrecision(t *testing.T) {
	const executable = `C:\Program Files\Antigravity-IDE\Antigravity-IDE.exe`
	probe := &ProcessProbe{runCommand: func(context.Context, string, ...string) ([]byte, error) {
		return []byte("42\t1\tAntigravity-IDE.exe\t2026-10-26T10:00:01.1234560Z\t" + executable + "\t\"" + executable + "\"\r\n"), nil
	}}
	snapshots, err := probe.scanProcessesWindows(context.Background())
	if err != nil || len(snapshots) != 1 {
		t.Fatalf("Windows snapshot: %v %v", snapshots, err)
	}
	native := time.Date(2026, 10, 26, 10, 0, 1, 123456700, time.UTC).UnixNano()
	identity := processIdentity{ppid: 1, start: windowsProcessStartTime(native), path: executable}
	if snapshots[0].startTime != identity.start {
		t.Fatalf("CIM and FILETIME differ: %d != %d", snapshots[0].startTime, identity.start)
	}
	verify := func(int) (processIdentity, error) { return identity, nil }
	manager := &ProcessManager{verifyProcess: verify}
	tracker := &PortHostTracker{verifyProcess: verify}
	if err := manager.verifyControlProcess(snapshots[0]); err != nil || !tracker.validateProcessChain(snapshots) {
		t.Fatalf("matching Windows identity rejected: %v", err)
	}
	identity.start = windowsProcessStartTime(native + 1000)
	if err := manager.verifyControlProcess(snapshots[0]); err == nil || tracker.validateProcessChain(snapshots) {
		t.Fatal("different microsecond accepted as the same process")
	}
}

func TestSharedAgyNativeEvidenceAndCache(t *testing.T) {
	child := ProcessSnapshot{PID: 30, PPID: 10, CommandLine: `/tmp/agy --hub --csrf_token=fixture`, executablePath: `/tmp/agy`, startTime: 200}
	ide := ProcessSnapshot{PID: 10, PPID: 1, CommandLine: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, executablePath: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, startTime: 100}
	snapshots := []ProcessSnapshot{child, ide}
	live := map[int]processIdentity{30: {ppid: 10, start: 200, path: child.executablePath}, 10: {ppid: 1, start: 100, path: ide.executablePath}}
	scans := 0
	tracker := &PortHostTracker{
		scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { scans++; return snapshots, nil },
		verifyProcess: func(pid int) (processIdentity, error) {
			identity, ok := live[pid]
			if !ok {
				return processIdentity{}, os.ErrPermission
			}
			return identity, nil
		},
	}
	if got := tracker.classifyPID("30"); got != "Antigravity IDE" {
		t.Fatalf("owner=%q", got)
	}
	if got := tracker.classifyPID("30"); got != "Antigravity IDE" || scans != 1 {
		t.Fatalf("cache owner=%q scans=%d", got, scans)
	}
	h := NewConnectRPCHandler()
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
	finds := 0
	h.findListeningPorts = func(context.Context, int) ([]int, error) { finds++; return []int{12345}, nil }
	h.httpClient = &http.Client{Transport: lsTestTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeIDE); n != 1 || err != nil {
		t.Fatalf("first delivery=%d %v", n, err)
	}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeIDE); n != 0 || err != nil || finds != 2 {
		t.Fatalf("warm cache=%d %v finds=%d", n, err, finds)
	}
	clearLanguageServerPortCache()
	t.Cleanup(clearLanguageServerPortCache)
	candidates, err := languageServerCandidates(context.Background(), "ide", snapshots, h.findListeningPorts)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("email candidates=%v %v", candidates, err)
	}
	lsPortCache.Store(candidates[0].identity, lsCachedPort{Port: 55555, Timestamp: time.Now()})
	candidates, err = languageServerCandidates(context.Background(), "ide", snapshots, h.findListeningPorts)
	if err != nil || len(candidates) != 1 || len(candidates[0].Ports) != 1 || candidates[0].Ports[0] != 12345 {
		t.Fatalf("email cache=%v %v", candidates, err)
	}
	snapshots[1].startTime = 150
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeIDE); n != 1 || err != nil || finds != 5 {
		t.Fatalf("changed ancestry=%d %v finds=%d", n, err, finds)
	}
	candidates, err = languageServerCandidates(context.Background(), "ide", snapshots, h.findListeningPorts)
	if err != nil || len(candidates) != 1 || candidates[0].Ports[0] != 12345 {
		t.Fatalf("changed ancestry email cache=%v %v", candidates, err)
	}
	live[10] = processIdentity{ppid: 1, start: 300, path: ide.executablePath}
	snapshots[1].startTime = 300
	if got := tracker.classifyPID("30"); got != "" || scans != 2 {
		t.Fatalf("reused parent owner=%q scans=%d", got, scans)
	}
	// A command line naming the editor is not a kernel-verified executable path.
	snapshots[1] = ide
	snapshots[1].executablePath = ""
	snapshots[1].executableUnverified = true
	if got, ok := languageServerHost(resolveProcessAncestry(snapshots)[0]); ok {
		t.Fatalf("spoofed editor accepted as %q", got)
	}
	child.executableUnverified = true
	if got, ok := languageServerHost(child); ok {
		t.Fatalf("unverified language server accepted as %q", got)
	}
}

func TestSharedAgyDeliveryAndPortIsolation(t *testing.T) {
	clearLanguageServerPortCache()
	t.Cleanup(clearLanguageServerPortCache)
	child := ProcessSnapshot{PID: 30, PPID: 10, CommandLine: `/home/test/.gemini/bin/agy --hub --csrf_token=fixture`}
	ide := ProcessSnapshot{PID: 10, PPID: 1, CommandLine: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`, executablePath: `/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE`}
	code := ProcessSnapshot{PID: 10, PPID: 1, CommandLine: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`, executablePath: `/Applications/Visual Studio Code.app/Contents/MacOS/Electron`}
	snapshots := []ProcessSnapshot{child, ide}
	h := NewConnectRPCHandler()
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) { return snapshots, nil }
	finds, deliveries := 0, 0
	h.findListeningPorts = func(context.Context, int) ([]int, error) { finds++; return []int{12345}, nil }
	h.httpClient = &http.Client{Transport: lsTestTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/SetCloudCodeURL") {
			deliveries++
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	tracker := &PortHostTracker{scanProcesses: h.scanProcesses}
	manager := NewHostManager()
	manager.scanProcessesHook = h.scanProcesses
	if found, err := manager.hasDeliveryTargetContext(context.Background(), model.HostTypeIDE); !found || err != nil {
		t.Fatalf("IDE delivery target=%v %v", found, err)
	}
	if found, err := manager.hasDeliveryTargetContext(context.Background(), model.HostTypeExtension); found || err != nil {
		t.Fatalf("VS Code delivery target=%v %v", found, err)
	}
	if got := tracker.classifyPID("30"); got != "Antigravity IDE" {
		t.Fatalf("IDE port owner=%q", got)
	}
	if got := ClassifyProcessCommand(child.CommandLine); got != "" {
		t.Fatalf("hub without parent=%q", got)
	}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeIDE); n != 1 || err != nil {
		t.Fatalf("IDE broadcast=%d %v", n, err)
	}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeExtension); n != 0 || err != nil {
		t.Fatalf("cross-host broadcast=%d %v", n, err)
	}
	if n, err := h.BroadcastConversationAnnotations(context.Background(), "fixture", "fixture"); n != 1 || err != nil {
		t.Fatalf("annotation broadcast=%d %v", n, err)
	}
	if n, err := h.BroadcastDeleteCascade(context.Background(), "fixture"); n != 1 || err != nil {
		t.Fatalf("delete broadcast=%d %v", n, err)
	}
	candidates, err := languageServerCandidates(context.Background(), "ide", snapshots, h.findListeningPorts)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("IDE email candidates=%v %v", candidates, err)
	}
	lsPortCache.Store(candidates[0].identity, lsCachedPort{Port: 55555, Timestamp: time.Now()})
	// Same PID and command under a different parent must not reuse prior identity or throttling.
	snapshots = []ProcessSnapshot{child, code}
	if got := tracker.classifyPID("30"); got != "VS Code" {
		t.Fatalf("reused PID owner=%q", got)
	}
	if n, err := h.BroadcastProxyURLForHost(context.Background(), 8321, model.HostTypeExtension); n != 1 || err != nil {
		t.Fatalf("VS Code broadcast=%d %v", n, err)
	}
	candidates, err = languageServerCandidates(context.Background(), "vscode", snapshots, h.findListeningPorts)
	if err != nil || len(candidates) != 1 || len(candidates[0].Ports) != 1 || candidates[0].Ports[0] != 12345 {
		t.Fatalf("VS Code email candidates=%v %v", candidates, err)
	}
	if finds < 4 || deliveries != 2 {
		t.Fatalf("unexpected reuse: finds=%d deliveries=%d", finds, deliveries)
	}
	snapshots = []ProcessSnapshot{child}
	if got := tracker.classifyPID("30"); got != "" {
		t.Fatalf("missing parent=%q", got)
	}
	if n, err := h.BroadcastProxyURL(context.Background(), 8321); n != 0 || err != nil {
		t.Fatalf("unknown broadcast=%d %v", n, err)
	}
	h.scanProcesses = func(context.Context) ([]ProcessSnapshot, error) { return nil, os.ErrPermission }
	if _, err := h.DiscoverLanguageServers(context.Background()); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("permission lost: %v", err)
	}
	tracker.scanProcesses = h.scanProcesses
	if got := tracker.classifyPID("30"); got != "" {
		t.Fatalf("permission fallback=%q", got)
	}
	if got, _ := parseLsofPortOwner("agy 30 user TCP 127.0.0.1:8321->127.0.0.1:12345 (ESTABLISHED)", 12345, 8321, "99", func(string) string { return "VS Code" }); got != "" {
		t.Fatalf("server-side socket matched as client: %q", got)
	}
}
