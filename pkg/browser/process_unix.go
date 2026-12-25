//go:build !windows

package browser

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func scanManagedProfileProcesses(rootDir string) ([]managedProfileProcess, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, nil
	}
	out, err := exec.Command("ps", "-A", "-o", "pid=,command=").Output()
	if err != nil {
		return nil, fmt.Errorf("scan browser processes: %w", err)
	}
	var entries []managedProfileProcess
	for _, rawLine := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, " ", 2)
		if len(fields) != 2 {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(fields[0]))
		if err != nil || pid <= 0 {
			continue
		}
		cmdLine := strings.TrimSpace(fields[1])
		profileID := extractManagedProfileIDFromCommand(cmdLine, rootDir)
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
	if len(pids) == 0 {
		return nil
	}
	args := make([]string, 0, len(pids)+1)
	args = append(args, "-TERM")
	for _, pid := range pids {
		args = append(args, strconv.Itoa(pid))
	}
	if err := exec.Command("kill", args...).Run(); err != nil {
		return fmt.Errorf("stop managed browser process: %w", err)
	}
	return nil
}
