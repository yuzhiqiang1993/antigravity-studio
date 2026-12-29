//go:build windows

package browser

import (
	"errors"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"golang.org/x/sys/windows"
)

func TestBrowserCommandKeepsGUIVisible(t *testing.T) {
	cmd := browserCommand(launchPlan{exePath: "chrome.exe", args: []string{"--user-data-dir=C:\\profiles\\one", "https://example.invalid/"}})
	if cmd.SysProcAttr != nil && cmd.SysProcAttr.HideWindow {
		t.Fatal("browser command hides its GUI window")
	}
}

func TestWindowsNativeProfileTimezone(t *testing.T) {
	t.Setenv("ANTIGRAVITY_STUDIO_FP_OFF", "")
	reg := NewFingerprintDaemonRegistry()
	defer reg.Close()
	running := false
	opts := OpenOptions{
		FingerprintDaemons:  reg,
		checkProfileRunning: func(string) bool { return running },
		pickCDPPort:         func(uint32) int { return 18400 },
	}
	profile := model.ManagedBrowserProfile{FingerprintMode: model.BrowserFingerprintModeOff,
		TimezoneMode: model.BrowserTimezoneModeCustom, Timezone: "Asia/Taipei"}
	dir := t.TempDir()
	launch := func(extra ...string) managedLaunchAssembly {
		return assembleChromiumManagedLaunch(dir, profile, EffectiveProxyResolution{}, extra, opts)
	}
	out := launch()
	if !slices.Contains(out.args, "--remote-debugging-port=18400") || out.daemonCfg == nil ||
		out.daemonCfg.Timezone != profile.Timezone || out.daemonCfg.ShieldJS != "" ||
		out.daemonCfg.Geolocation != nil || out.fingerprintID != "" {
		t.Fatal("native profile must only apply the configured timezone")
	}
	if got := launch("--remote-debugging-port=18800"); got.daemonCfg != nil || got.timezoneApplied != "" {
		t.Fatal("must not use a user-supplied CDP port")
	}
	running = true
	if got := launch(); got.daemonCfg != nil || got.timezoneApplied != "" {
		t.Fatal("must not claim a new timezone for an already running profile")
	}
	running = false
	profile.TimezoneMode = model.BrowserTimezoneModeAuto
	opts.LocalProxyHints = []model.LocalProxyHint{{Host: "127.0.0.1", Port: 7890, Timezone: "Asia/Taipei"}}
	proxy := EffectiveProxyResolution{Host: "127.0.0.1", Port: 7890}
	auto := assembleChromiumManagedLaunch(dir, profile, proxy, nil, opts)
	if auto.daemonCfg != nil || auto.timezoneApplied != "" || hasCLIFlagPrefix(auto.args, "--remote-debugging-port") {
		t.Fatal("an automatic proxy hint must not enable browser debugging in native mode")
	}
}

func TestStopBrowserMainProcess(t *testing.T) {
	denied := errors.New("access denied")
	var calls int
	err := terminateProcessIDsWith([]int{41, 42}, func(cmd *exec.Cmd) error {
		calls++
		if !slices.Equal(cmd.Args, []string{"taskkill", "/PID", []string{"41", "42"}[calls-1]}) {
			t.Errorf("unexpected graceful close command %q", cmd.Args)
		}
		if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow {
			t.Error("auxiliary command must not open a console window")
		}
		if calls == 1 {
			return denied
		}
		return nil
	})
	if !errors.Is(err, denied) || calls != 2 {
		t.Fatalf("failed close was swallowed: calls=%d err=%v", calls, err)
	}
}

func TestStopBrowserDoesNotIgnoreExit128(t *testing.T) {
	failure := exec.Command("cmd", "/C", "exit 128").Run()
	if exit, ok := errors.AsType[*exec.ExitError](failure); !ok || exit.ExitCode() != 128 {
		t.Fatalf("create exit 128 fixture: %v", failure)
	}
	if err := terminateProcessIDsWith([]int{41}, func(*exec.Cmd) error { return failure }); !errors.Is(err, failure) {
		t.Fatalf("exit 128 was swallowed: %v", err)
	}
}

func TestWaitProcessIDsExitWith(t *testing.T) {
	t.Run("waits until all handles signal and closes them", func(t *testing.T) {
		var closed []windows.Handle
		open := func(_ uint32, _ bool, pid uint32) (windows.Handle, error) {
			if pid == 10 {
				return 0, windows.ERROR_INVALID_PARAMETER
			}
			return windows.Handle(pid), nil
		}
		wait := func(_ windows.Handle, _ uint32) (uint32, error) {
			return windows.WAIT_OBJECT_0, nil
		}
		closeHandle := func(h windows.Handle) error {
			closed = append(closed, h)
			return nil
		}
		waited, exited := waitProcessIDsExitWith([]int{10, 20, 30}, time.Second, open, wait, closeHandle)
		if !waited || !exited {
			t.Fatalf("got waited=%v exited=%v, want true/true", waited, exited)
		}
		if !slices.Equal(closed, []windows.Handle{20, 30}) {
			t.Fatalf("unclosed or unexpected handles: %v", closed)
		}
	})

	t.Run("timeout reports still running without fallback scan", func(t *testing.T) {
		var closed []windows.Handle
		open := func(_ uint32, _ bool, pid uint32) (windows.Handle, error) { return windows.Handle(pid), nil }
		wait := func(h windows.Handle, _ uint32) (uint32, error) {
			if h == 20 {
				return uint32(windows.WAIT_TIMEOUT), nil
			}
			return windows.WAIT_OBJECT_0, nil
		}
		closeHandle := func(h windows.Handle) error {
			closed = append(closed, h)
			return nil
		}
		waited, exited := waitProcessIDsExitWith([]int{10, 20}, time.Second, open, wait, closeHandle)
		if !waited || exited {
			t.Fatalf("got waited=%v exited=%v, want true/false", waited, exited)
		}
		if !slices.Equal(closed, []windows.Handle{10, 20}) {
			t.Fatalf("handles leaked on timeout: %v", closed)
		}
	})

	t.Run("open error falls back to process scan and closes opened handles", func(t *testing.T) {
		var closed []windows.Handle
		open := func(_ uint32, _ bool, pid uint32) (windows.Handle, error) {
			if pid == 20 {
				return 0, windows.ERROR_ACCESS_DENIED
			}
			return windows.Handle(pid), nil
		}
		closeHandle := func(h windows.Handle) error {
			closed = append(closed, h)
			return nil
		}
		waited, exited := waitProcessIDsExitWith([]int{10, 20}, time.Second, open, nil, closeHandle)
		if waited || exited {
			t.Fatalf("got waited=%v exited=%v, want false/false", waited, exited)
		}
		if !slices.Equal(closed, []windows.Handle{10}) {
			t.Fatalf("opened handle leaked on open error: %v", closed)
		}
	})
}
