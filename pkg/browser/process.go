package browser

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type managedProfileProcess struct {
	PID       int
	ProfileID string
	IsHelper  bool
}

// RunningManagedProfileIDs 返回当前正在运行的托管 Profile ID 集合。
func RunningManagedProfileIDs(rootDir string) map[string]bool {
	entries, err := scanManagedProfileProcesses(rootDir)
	if err != nil || len(entries) == 0 {
		return map[string]bool{}
	}
	running := make(map[string]bool, len(entries))
	for _, entry := range entries {
		running[entry.ProfileID] = true
	}
	return running
}

// CloseManagedProfileInstance 优雅关闭指定托管 Profile 的浏览器主进程，绝不误伤日常浏览器。
func CloseManagedProfileInstance(rootDir, profileID string) error {
	if !IsValidManagedProfileID(profileID) {
		return fmt.Errorf("invalid managed browser profile id: %q", profileID)
	}
	entries, err := filterProcessesForProfile(rootDir, profileID)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	pids := selectGracefulStopPIDs(entries)
	if err := terminateProcessIDs(pids); err != nil {
		return err
	}
	return waitManagedProfileExit(rootDir, profileID)
}

func filterProcessesForProfile(rootDir, profileID string) ([]managedProfileProcess, error) {
	entries, err := scanManagedProfileProcesses(rootDir)
	if err != nil {
		return nil, err
	}
	var matched []managedProfileProcess
	for _, entry := range entries {
		if entry.ProfileID == profileID {
			matched = append(matched, entry)
		}
	}
	return matched, nil
}

func waitManagedProfileExit(rootDir, profileID string) error {
	cleanedHelpers := false
	for attempt := 0; attempt < 20; attempt++ {
		remaining, err := filterProcessesForProfile(rootDir, profileID)
		if err != nil {
			return err
		}
		if len(remaining) == 0 {
			return nil
		}
		if attempt >= 10 && !cleanedHelpers && allHelperProcesses(remaining) {
			helperPIDs := make([]int, 0, len(remaining))
			for _, item := range remaining {
				helperPIDs = append(helperPIDs, item.PID)
			}
			_ = terminateProcessIDs(helperPIDs)
			cleanedHelpers = true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("managed browser profile %q did not exit in time", profileID)
}

func allHelperProcesses(entries []managedProfileProcess) bool {
	for _, entry := range entries {
		if !entry.IsHelper {
			return false
		}
	}
	return true
}

func selectGracefulStopPIDs(entries []managedProfileProcess) []int {
	var mainPIDs, helperPIDs []int
	for _, entry := range entries {
		if entry.IsHelper {
			helperPIDs = append(helperPIDs, entry.PID)
		} else {
			mainPIDs = append(mainPIDs, entry.PID)
		}
	}
	if len(mainPIDs) > 0 {
		return mainPIDs
	}
	return helperPIDs
}

func isBrowserHelperCommand(command string) bool {
	for _, token := range strings.Fields(command) {
		trimmed := strings.Trim(token, `"'`)
		if strings.HasPrefix(trimmed, "--type=") || trimmed == "-contentproc" {
			return true
		}
	}
	return false
}

// extractManagedProfileIDFromCommand 从命令行中精准提取托管目录前缀后的 profile ID。
func extractManagedProfileIDFromCommand(command, rootDir string) string {
	absRoot, err := filepath.Abs(strings.TrimSpace(rootDir))
	if err != nil || absRoot == "" {
		return ""
	}
	for _, needle := range []string{
		"--user-data-dir=" + absRoot,
		"--profile " + absRoot,
		"--profile=" + absRoot,
	} {
		if id := extractIDAfterNeedle(command, needle); id != "" {
			return id
		}
	}
	return ""
}

func extractIDAfterNeedle(command, needle string) string {
	idx := strings.Index(command, needle)
	if idx < 0 {
		return ""
	}
	rest := command[idx+len(needle):]
	rest = strings.TrimLeft(rest, `/\`)
	if rest == "" {
		return ""
	}
	end := 0
	for end < len(rest) {
		ch := rest[end]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
		if !isAlphaNum && ch != '_' && ch != '-' {
			break
		}
		end++
	}
	candidate := rest[:end]
	if !IsValidManagedProfileID(candidate) {
		return ""
	}
	return candidate
}
