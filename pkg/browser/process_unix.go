//go:build !windows

package browser

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const unixProcessCmdTimeout = 3 * time.Second

func scanUnixProcessTable(filterBrowserFlags bool) ([]rawExecutableProcess, error) {
	ctx, cancel := context.WithTimeout(context.Background(), unixProcessCmdTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "pid=,command=").Output()
	if err != nil {
		return nil, fmt.Errorf("scan browser processes: %w", err)
	}
	var entries []rawExecutableProcess
	for rawLine := range strings.SplitSeq(string(out), "\n") {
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
		if filterBrowserFlags && !strings.Contains(cmdLine, "--user-data-dir=") && !strings.Contains(cmdLine, "--profile") {
			continue
		}
		entries = append(entries, rawExecutableProcess{
			PID:     pid,
			Command: cmdLine,
		})
	}
	return entries, nil
}

func scanBrowserProcessesRaw() ([]rawBrowserProcess, error) {
	rows, err := scanUnixProcessTable(true)
	if err != nil {
		return nil, err
	}
	entries := make([]rawBrowserProcess, len(rows))
	for i, row := range rows {
		entries[i] = rawBrowserProcess{
			PID:     row.PID,
			Command: row.Command,
		}
	}
	return entries, nil
}

func scanAllProcessesForExecutable() ([]rawExecutableProcess, error) {
	return scanUnixProcessTable(false)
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
	ctx, cancel := context.WithTimeout(context.Background(), unixProcessCmdTimeout)
	defer cancel()

	if err := exec.CommandContext(ctx, "kill", args...).Run(); err != nil {
		return fmt.Errorf("stop managed browser process: %w", err)
	}
	return nil
}

func forceTerminateHelperPIDs(pids []int) error {
	return terminateProcessIDs(pids)
}

func waitProcessIDsExit([]int, time.Duration) (bool, bool) {
	return false, false
}
