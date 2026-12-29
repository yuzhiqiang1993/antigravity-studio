//go:build windows

package browser

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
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
