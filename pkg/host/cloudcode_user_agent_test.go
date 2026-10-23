package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func writeCloudCodeApp(t *testing.T, root, version string, plist bool) {
	t.Helper()
	path := filepath.Join(root, "resources/app/package.json")
	body := `{"version":"` + version + `"}`
	if plist {
		path = filepath.Join(root, "Contents/Info.plist")
		body = `<?xml version="1.0"?><plist><dict><key>CFBundleShortVersionString</key><string>` + version + `</string></dict></plist>`
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCloudCodeUserAgentUsesRunningInstallation(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "External Disk", "Antigravity.app")
	ide := filepath.Join(dir, "Antigravity IDE.app")
	installed := filepath.Join(dir, "Other Antigravity.app")
	writeCloudCodeApp(t, app, "2.25.0", true)
	writeCloudCodeApp(t, app, "9.99.0", false) // plist takes precedence
	writeCloudCodeApp(t, ide, "1.107.0", false)
	writeCloudCodeApp(t, installed, "2.24.0", false)
	appProcess := ProcessSnapshot{PID: 1, Executable: filepath.Join(app, "Contents/MacOS/Antigravity")}
	ideProcess := ProcessSnapshot{PID: 2, Executable: filepath.Join(ide, "Contents/MacOS/Antigravity IDE")}
	paths := []cloudCodeHostPath{{model.HostTypeApp, installed}}

	for _, tt := range []struct {
		name      string
		processes []ProcessSnapshot
		want      string
	}{
		{"running app before running ide", []ProcessSnapshot{ideProcess, appProcess}, network.CloudCodeUserAgent("2.25.0", "hub")},
		{"running ide before installed app", []ProcessSnapshot{ideProcess}, network.CloudCodeUserAgent("1.107.0", "")},
		{"mac ps truncated executable", []ProcessSnapshot{{PID: 3, Executable: filepath.Join(dir, "External"), CommandLine: appProcess.Executable + " --type=renderer"}}, network.CloudCodeUserAgent("2.25.0", "hub")},
		{"unreadable running version falls back", []ProcessSnapshot{{PID: 4, Executable: filepath.Join(dir, "Missing", "Antigravity.app/Contents/MacOS/Antigravity")}}, network.CloudCodeUserAgent("2.24.0", "hub")},
		{"unrelated editor ignored", []ProcessSnapshot{{PID: 5, Executable: "/Applications/Cursor.app/Contents/MacOS/Cursor"}}, network.CloudCodeUserAgent("2.24.0", "hub")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := cloudCodeUserAgentForHosts(tt.processes, paths); got != tt.want {
				t.Fatalf("UA = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCloudCodeUserAgentCustomPathsAndCache(t *testing.T) {
	app := filepath.Join(t.TempDir(), "Custom App.app")
	nextApp := filepath.Join(t.TempDir(), "New App.app")
	writeCloudCodeApp(t, app, "2.25.0", true)
	writeCloudCodeApp(t, nextApp, "2.26.1", false)
	manager := NewHostManager()
	var scans atomic.Int32
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) {
		scans.Add(1)
		return nil, errors.New("process scan unavailable")
	}
	paths := map[string]string{"app": app}
	manager.SetCustomPaths(paths)
	paths["app"] = "caller mutation must not affect the manager"
	want := network.CloudCodeUserAgent("2.25.0", "hub")
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := manager.CloudCodeUserAgent(); got != want {
				t.Errorf("UA = %q, want %q", got, want)
			}
		}()
	}
	wg.Wait()
	manager.SetCustomPaths(map[string]string{"app": app})
	manager.CloudCodeUserAgent()
	if scans.Load() != 1 {
		t.Fatalf("cached/concurrent requests scanned %d times", scans.Load())
	}

	manager.SetCustomPaths(map[string]string{"app": nextApp})
	if got := manager.CloudCodeUserAgent(); got != network.CloudCodeUserAgent("2.26.1", "hub") || scans.Load() != 2 {
		t.Fatalf("custom path change not observed: UA=%q scans=%d", got, scans.Load())
	}
	writeCloudCodeApp(t, nextApp, "2.27.0", false)
	if got := manager.CloudCodeUserAgent(); got != network.CloudCodeUserAgent("2.26.1", "hub") {
		t.Fatalf("installation read bypassed cache: %q", got)
	}
	manager.cloudCodeUAMu.Lock()
	manager.cloudCodeUACache.at = time.Now().Add(-2 * cloudCodeUserAgentTTL)
	manager.cloudCodeUAMu.Unlock()
	if got := manager.CloudCodeUserAgent(); got != network.CloudCodeUserAgent("2.27.0", "hub") || scans.Load() != 3 {
		t.Fatalf("expired cache not refreshed: UA=%q scans=%d", got, scans.Load())
	}
}

func TestCloudCodeUserAgentInstalledFallbacks(t *testing.T) {
	dir := t.TempDir()
	ide := filepath.Join(dir, "portable IDE")
	writeCloudCodeApp(t, ide, "1.109.2", false)
	executable := filepath.Join(ide, "Antigravity IDE.exe")
	if err := os.WriteFile(executable, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing")
	if got := cloudCodeUserAgentForHosts(nil, []cloudCodeHostPath{{model.HostTypeApp, missing}, {model.HostTypeIDE, executable}}); got != network.CloudCodeUserAgent("1.109.2", "") {
		t.Fatalf("installed executable-path fallback UA = %q", got)
	}
	if got := cloudCodeUserAgentForHosts(nil, []cloudCodeHostPath{{model.HostTypeApp, missing}, {model.HostTypeCLI, missing}}); got != network.CloudCodeUserAgent("", "") {
		t.Fatalf("failed detection invented a version: %q", got)
	}
	if got := cloudCodeUserAgentForHosts(nil, nil); got != network.CloudCodeUserAgent("", "") {
		t.Fatalf("empty discovery UA = %q", got)
	}

	paths := cloudCodeInstalledHostPaths(map[string]string{"app": " /custom/app ", "ide": "/custom/ide", "cli": "/custom/agy"})
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeCLI} {
		for _, path := range paths {
			if path.hostType == hostType {
				if !strings.HasPrefix(path.path, "/custom/") {
					t.Errorf("first %s path is not custom: %q", hostType, path.path)
				}
				break
			}
		}
	}
}

func TestCloudCodeUserAgentCLIVersionIsRealAndCached(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture requires POSIX")
	}
	dir := t.TempDir()
	cli := filepath.Join(dir, "agy")
	marker := filepath.Join(dir, "calls")
	script := "#!/bin/sh\nprintf 'call\\n' >> '" + marker + "'\nprintf 'agy version 2.25.7\\n'\n"
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	paths := []cloudCodeHostPath{{model.HostTypeCLI, cli}}
	for range 3 {
		if got := cloudCodeUserAgentForHosts(nil, paths); got != network.CloudCodeUserAgent("2.25.7", "") {
			t.Fatalf("CLI UA = %q", got)
		}
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "call\n" {
		t.Fatalf("CLI was not cached: calls=%q err=%v", data, err)
	}

	failedCLI := filepath.Join(dir, "failed-agy")
	if err := os.WriteFile(failedCLI, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := cloudCodeUserAgentForHosts(nil, []cloudCodeHostPath{{model.HostTypeCLI, failedCLI}}); got != network.CloudCodeUserAgent("", "") {
		t.Fatalf("failed CLI invented a version: %q", got)
	}
}
