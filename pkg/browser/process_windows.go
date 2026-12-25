//go:build windows

package browser

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func scanManagedProfileProcesses(rootDir string) ([]managedProfileProcess, error) {
	absRoot, err := filepath.Abs(strings.TrimSpace(rootDir))
	if err != nil || absRoot == "" {
		return nil, nil
	}
	escaped := strings.ReplaceAll(absRoot, "'", "''")
	script := fmt.Sprintf(
		"Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -and $_.CommandLine.Contains('%s') } | ForEach-Object { \"$($_.ProcessId)|$($_.CommandLine)\" }",
		escaped,
	)
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	network.HideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("scan browser processes: %w", err)
	}
	var entries []managedProfileProcess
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
		profileID := extractManagedProfileIDFromCommand(cmdLine, absRoot)
		if profileID == "" {
			continue
		}
		entries = append(entries, managedProfileProcess{
			PID:       pid,
			ProfileID: profileID,
			IsHelper:  isBrowserHelperCommand(cmdLine),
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
