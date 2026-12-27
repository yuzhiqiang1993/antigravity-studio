//go:build !windows

package browser

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func scanBrowserProcessesRaw() ([]rawBrowserProcess, error) {
	out, err := exec.Command("ps", "-A", "-o", "pid=,command=").Output()
	if err != nil {
		return nil, fmt.Errorf("scan browser processes: %w", err)
	}
	var entries []rawBrowserProcess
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
		if !strings.Contains(cmdLine, "--user-data-dir=") && !strings.Contains(cmdLine, "--profile") {
			continue
		}
		entries = append(entries, rawBrowserProcess{
			PID:     pid,
			Command: cmdLine,
		})
	}
	return entries, nil
}

func scanAllProcessesForExecutable() ([]rawExecutableProcess, error) {
	out, err := exec.Command("ps", "-A", "-o", "pid=,command=").Output()
	if err != nil {
		return nil, fmt.Errorf("scan browser processes: %w", err)
	}
	var entries []rawExecutableProcess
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
		entries = append(entries, rawExecutableProcess{
			PID:     pid,
			Command: strings.TrimSpace(fields[1]),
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
