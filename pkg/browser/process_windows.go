//go:build windows

package browser

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func scanBrowserProcessesRaw() ([]rawBrowserProcess, error) {
	const script = `Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -and ($_.CommandLine -like '*--user-data-dir=*' -or $_.CommandLine -like '*--profile*') } | ForEach-Object { "$($_.ProcessId)|$($_.CommandLine)" }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	network.HideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("scan browser processes: %w", err)
	}
	var entries []rawBrowserProcess
	for _, rawLine := range strings.Split(string(out), "\n") {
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
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	network.HideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("scan browser processes: %w", err)
	}
	var entries []rawExecutableProcess
	for _, rawLine := range strings.Split(string(out), "\n") {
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
	var lastErr error
	succeeded := false
	for _, pid := range pids {
		cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T")
		network.HideCommandWindow(cmd)
		err := cmd.Run()
		if err == nil {
			succeeded = true
			continue
		}
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 128 {
			succeeded = true
			continue
		}
		lastErr = err
	}
	if !succeeded && lastErr != nil {
		return fmt.Errorf("stop managed browser process: %w", lastErr)
	}
	return nil
}
