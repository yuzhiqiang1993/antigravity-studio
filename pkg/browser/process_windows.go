//go:build windows

package browser

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"golang.org/x/sys/windows"
)

const windowsProcessCmdTimeout = 5 * time.Second

func runHiddenPowerShell(script string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), windowsProcessCmdTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	network.HideCommandWindow(cmd)
	return cmd.Output()
}

func scanBrowserProcessesRaw() ([]rawBrowserProcess, error) {
	const script = `Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -and ($_.CommandLine -like '*--user-data-dir=*' -or $_.CommandLine -like '*--profile*') } | ForEach-Object { "$($_.ProcessId)|$($_.CommandLine)" }`
	out, err := runHiddenPowerShell(script)
	if err != nil {
		return nil, fmt.Errorf("scan browser processes: %w", err)
	}
	var entries []rawBrowserProcess
	for rawLine := range strings.SplitSeq(string(out), "\n") {
		line := strings.TrimSpace(rawLine)
		pidText, cmdLine, ok := strings.Cut(line, "|")
		if !ok {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(pidText))
		if err != nil || pid <= 0 {
			continue
		}
		entries = append(entries, rawBrowserProcess{
			PID:     pid,
			Command: strings.TrimSpace(cmdLine),
		})
	}
	return entries, nil
}

func scanAllProcessesForExecutable() ([]rawExecutableProcess, error) {
	const script = `Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath } | ForEach-Object { "$($_.ProcessId)|$($_.ExecutablePath)|$($_.CommandLine)" }`
	out, err := runHiddenPowerShell(script)
	if err != nil {
		return nil, fmt.Errorf("scan browser processes: %w", err)
	}
	var entries []rawExecutableProcess
	for rawLine := range strings.SplitSeq(string(out), "\n") {
		line := strings.TrimSpace(rawLine)
		pidText, rest, ok := strings.Cut(line, "|")
		if !ok {
			continue
		}
		exePath, cmdLine, ok := strings.Cut(rest, "|")
		if !ok {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(pidText))
		if err != nil || pid <= 0 {
			continue
		}
		entries = append(entries, rawExecutableProcess{
			PID:            pid,
			ExecutablePath: strings.TrimSpace(exePath),
			Command:        strings.TrimSpace(cmdLine),
		})
	}
	return entries, nil
}

func terminateProcessIDs(pids []int) error {
	return terminateProcessIDsWith(pids, (*exec.Cmd).Run)
}

func forceTerminateHelperPIDs(pids []int) error {
	return forceTerminateHelperPIDsWith(pids, (*exec.Cmd).Run)
}

func forceTerminateHelperPIDsWith(pids []int, run func(*exec.Cmd) error) error {
	var failed []error
	for _, pid := range pids {
		ctx, cancel := context.WithTimeout(context.Background(), windowsProcessCmdTimeout)
		cmd := exec.CommandContext(ctx, "taskkill", "/F", "/PID", strconv.Itoa(pid))
		network.HideCommandWindow(cmd)
		err := run(cmd)
		cancel()
		if err != nil {
			failed = append(failed, fmt.Errorf("force stop browser helper process %d: %w", pid, err))
		}
	}
	return errors.Join(failed...)
}

func terminateProcessIDsWith(pids []int, run func(*exec.Cmd) error) error {
	var failed []error
	for _, pid := range pids {
		ctx, cancel := context.WithTimeout(context.Background(), windowsProcessCmdTimeout)
		cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(pid))
		network.HideCommandWindow(cmd)
		err := run(cmd)
		cancel()
		if err != nil {
			failed = append(failed, fmt.Errorf("stop browser process %d: %w", pid, err))
		}
	}
	return errors.Join(failed...)
}

// waitProcessIDsExit 使用原生 Win32 进程同步句柄等待目标主进程退出，避免每轮冷启动 PowerShell 轮询。
func waitProcessIDsExit(pids []int, timeout time.Duration) (waited bool, exited bool) {
	return waitProcessIDsExitWith(pids, timeout, windows.OpenProcess, windows.WaitForSingleObject, windows.CloseHandle)
}

func waitProcessIDsExitWith(
	pids []int,
	timeout time.Duration,
	open func(uint32, bool, uint32) (windows.Handle, error),
	wait func(windows.Handle, uint32) (uint32, error),
	closeHandle func(windows.Handle) error,
) (waited bool, exited bool) {
	if len(pids) == 0 {
		return true, true
	}
	handles := make([]windows.Handle, 0, len(pids))
	defer func() {
		for _, h := range handles {
			_ = closeHandle(h)
		}
	}()
	for _, pid := range pids {
		if pid <= 0 || pid > math.MaxUint32 {
			continue
		}
		handle, err := open(windows.SYNCHRONIZE, false, uint32(pid))
		if err != nil {
			if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
				continue
			}
			return false, false
		}
		handles = append(handles, handle)
	}
	if len(handles) == 0 {
		return true, true
	}
	deadline := time.Now().Add(timeout)
	for _, h := range handles {
		waitMs := uint32(0)
		if rem := time.Until(deadline); rem > 0 {
			ms := max(rem.Milliseconds(), 1)
			waitMs = uint32(min(ms, int64(math.MaxUint32-1)))
		}
		res, err := wait(h, waitMs)
		if err != nil {
			return false, false
		}
		if res == uint32(windows.WAIT_TIMEOUT) {
			return true, false
		}
		if res != windows.WAIT_OBJECT_0 {
			return false, false
		}
	}
	return true, true
}
