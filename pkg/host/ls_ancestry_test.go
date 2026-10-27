package host

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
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
	if got, _ := parseLsofPortOwner("agy 30 user TCP 127.0.0.1:8321->127.0.0.1:12345 (ESTABLISHED)", 12345, "99", func(string) string { return "VS Code" }); got != "" {
		t.Fatalf("server-side socket matched as client: %q", got)
	}
}
