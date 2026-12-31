package browser

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type rawBrowserProcess struct {
	PID     int
	Command string
}

type managedProfileProcess struct {
	PID        int
	ProfileKey string // 规范化后的目录绝对路径键
	ProfileID  string // 目录名（位于 rootDir 内时）
	IsHelper   bool
}

// NormalizeProfilePathKey 生成跨平台一致的目录路径匹配键（Windows 下统一小写）。
func NormalizeProfilePathKey(dir string) string {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return ""
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		abs = filepath.Clean(trimmed)
	}
	if runtime.GOOS == "windows" {
		return strings.ToLower(abs)
	}
	return abs
}

// IsProfileDirRunning 判断指定绝对目录是否在运行态集合中。
func IsProfileDirRunning(running map[string]bool, dirPath string) bool {
	if len(running) == 0 {
		return false
	}
	return running[NormalizeProfilePathKey(dirPath)]
}

// RunningManagedProfileDirs 返回当前正在运行的托管目录路径键集合（同时覆盖共享根目录与外部挂载目录）。
func RunningManagedProfileDirs(rootDir string, extraDirs []string) map[string]bool {
	entries, err := scanManagedProfileEntries(rootDir, extraDirs)
	if err != nil || len(entries) == 0 {
		return map[string]bool{}
	}
	running := make(map[string]bool, len(entries))
	for _, entry := range entries {
		running[entry.ProfileKey] = true
	}
	return running
}

// RunningManagedProfileIDs 返回当前正在运行的托管 Profile ID（单级目录名）集合。
func RunningManagedProfileIDs(rootDir string) map[string]bool {
	entries, err := scanManagedProfileEntries(rootDir, nil)
	if err != nil || len(entries) == 0 {
		return map[string]bool{}
	}
	running := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.ProfileID != "" {
			running[entry.ProfileID] = true
		}
	}
	return running
}

// CloseManagedProfileInstance 优雅关闭位于 rootDir 内的指定托管 Profile 主进程，绝不误伤日常浏览器。
func CloseManagedProfileInstance(rootDir, profileID string) error {
	dir, err := SafeManagedProfileDir(rootDir, profileID)
	if err != nil {
		return err
	}
	return CloseManagedProfileDir(dir)
}

// CloseManagedProfileDir 优雅关闭指定 Profile 目录对应的浏览器主进程，绝不误伤其他窗口或日常浏览器。
func CloseManagedProfileDir(profileDir string) error {
	targetKey := NormalizeProfilePathKey(profileDir)
	if targetKey == "" {
		return fmt.Errorf("managed browser profile directory is empty")
	}
	entries, err := filterProcessesForDir(profileDir, targetKey)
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
	return waitProfileDirExit(pids, profileDir, targetKey)
}

// CloseAllManagedProfileDirs 一键优雅关闭共享根目录及外部挂载目录中所有运行中的托管浏览器实例。
func CloseAllManagedProfileDirs(rootDir string, extraDirs []string) (int, error) {
	entries, err := scanManagedProfileEntries(rootDir, extraDirs)
	if err != nil {
		return 0, err
	}
	if len(entries) == 0 {
		return 0, nil
	}
	grouped := groupProcessesByProfileKey(entries)
	pids := selectGracefulStopPIDsByGroup(grouped)
	if err := terminateProcessIDs(pids); err != nil {
		return 0, err
	}
	if err := waitAllManagedProfilesExit(pids, rootDir, extraDirs); err != nil {
		return len(grouped), err
	}
	return len(grouped), nil
}

func scanManagedProfileEntries(rootDir string, extraDirs []string) ([]managedProfileProcess, error) {
	raws, err := scanBrowserProcessesRaw()
	if err != nil || len(raws) == 0 {
		return nil, err
	}
	return matchRawProcessesToProfiles(raws, rootDir, extraDirs), nil
}

func matchRawProcessesToProfiles(raws []rawBrowserProcess, rootDir string, extraDirs []string) []managedProfileProcess {
	absRoot := ""
	if strings.TrimSpace(rootDir) != "" {
		if resolved, err := filepath.Abs(strings.TrimSpace(rootDir)); err == nil {
			absRoot = resolved
		}
	}
	normalizedExtras := normalizeExtraDirs(extraDirs)
	var entries []managedProfileProcess
	for _, proc := range raws {
		matchedDir, dirName := matchCommandToManagedDir(proc.Command, absRoot, normalizedExtras)
		if matchedDir == "" {
			continue
		}
		entries = append(entries, managedProfileProcess{
			PID:        proc.PID,
			ProfileKey: NormalizeProfilePathKey(matchedDir),
			ProfileID:  dirName,
			IsHelper:   isBrowserHelperCommand(proc.Command),
		})
	}
	return entries
}

func normalizeExtraDirs(extraDirs []string) []string {
	if len(extraDirs) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(extraDirs))
	out := make([]string, 0, len(extraDirs))
	for _, dir := range extraDirs {
		trimmed := strings.TrimSpace(dir)
		if trimmed == "" {
			continue
		}
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			continue
		}
		key := NormalizeProfilePathKey(abs)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, abs)
	}
	return out
}

func filterProcessesForDir(profileDir, targetKey string) ([]managedProfileProcess, error) {
	entries, err := scanManagedProfileEntries("", []string{profileDir})
	if err != nil {
		return nil, err
	}
	var matched []managedProfileProcess
	for _, entry := range entries {
		if entry.ProfileKey == targetKey {
			matched = append(matched, entry)
		}
	}
	return matched, nil
}

const (
	browserGracefulExitTimeout = 5 * time.Second
	browserExitPollInterval    = 250 * time.Millisecond
)

func waitProfileDirExit(pids []int, profileDir, targetKey string) error {
	return waitBrowserProcessesExit(
		pids,
		func() ([]managedProfileProcess, error) { return filterProcessesForDir(profileDir, targetKey) },
		fmt.Errorf("managed browser profile %q did not exit in time", filepath.Base(profileDir)),
	)
}

func waitAllManagedProfilesExit(pids []int, rootDir string, extraDirs []string) error {
	return waitBrowserProcessesExit(
		pids,
		func() ([]managedProfileProcess, error) { return scanManagedProfileEntries(rootDir, extraDirs) },
		fmt.Errorf("some managed browser profiles did not exit in time"),
	)
}

func waitBrowserProcessesExit(
	pids []int,
	scan func() ([]managedProfileProcess, error),
	timeoutErr error,
) error {
	return waitBrowserProcessesExitWith(
		pids,
		browserGracefulExitTimeout,
		waitProcessIDsExit,
		scan,
		forceTerminateHelperPIDs,
		time.Sleep,
		timeoutErr,
	)
}

func waitBrowserProcessesExitWith(
	pids []int,
	timeout time.Duration,
	waitPIDs func([]int, time.Duration) (waited bool, exited bool),
	scan func() ([]managedProfileProcess, error),
	stop func([]int) error,
	sleep func(time.Duration),
	timeoutErr error,
) error {
	if waitPIDs != nil {
		if waited, exited := waitPIDs(pids, timeout); waited {
			if !exited {
				return timeoutErr
			}
			return verifyRemainingProcessesCleared(scan, stop, sleep, timeoutErr)
		}
	}
	return pollProcessesUntilExit(scan, stop, sleep, timeout, timeoutErr)
}

func verifyRemainingProcessesCleared(
	scan func() ([]managedProfileProcess, error),
	stop func([]int) error,
	sleep func(time.Duration),
	timeoutErr error,
) error {
	cleanedHelpers := false
	for attempt := 0; attempt < 3; attempt++ {
		remaining, err := scan()
		if err != nil {
			return err
		}
		if len(remaining) == 0 {
			return nil
		}
		if attempt >= 1 && !cleanedHelpers && allHelperProcesses(remaining) {
			_ = stop(collectPIDs(remaining))
			cleanedHelpers = true
		}
		if attempt < 2 {
			sleep(browserExitPollInterval)
		}
	}
	return timeoutErr
}

func pollProcessesUntilExit(
	scan func() ([]managedProfileProcess, error),
	stop func([]int) error,
	sleep func(time.Duration),
	timeout time.Duration,
	timeoutErr error,
) error {
	deadline := time.Now().Add(timeout)
	cleanedHelpers := false
	for attempt := 0; attempt < 20; attempt++ {
		remaining, err := scan()
		if err != nil {
			return err
		}
		if len(remaining) == 0 {
			return nil
		}
		if attempt >= 10 && !cleanedHelpers && allHelperProcesses(remaining) {
			_ = stop(collectPIDs(remaining))
			cleanedHelpers = true
		}
		if time.Now().After(deadline) {
			break
		}
		sleep(browserExitPollInterval)
	}
	return timeoutErr
}

func groupProcessesByProfileKey(entries []managedProfileProcess) map[string][]managedProfileProcess {
	grouped := make(map[string][]managedProfileProcess)
	for _, entry := range entries {
		grouped[entry.ProfileKey] = append(grouped[entry.ProfileKey], entry)
	}
	return grouped
}

func selectGracefulStopPIDsByGroup(grouped map[string][]managedProfileProcess) []int {
	var pids []int
	for _, list := range grouped {
		pids = append(pids, selectGracefulStopPIDs(list)...)
	}
	return pids
}

func collectPIDs(entries []managedProfileProcess) []int {
	pids := make([]int, 0, len(entries))
	for _, item := range entries {
		pids = append(pids, item.PID)
	}
	return pids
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
	for token := range strings.FieldsSeq(command) {
		trimmed := strings.Trim(token, `"'`)
		if strings.HasPrefix(trimmed, "--type=") || trimmed == "-contentproc" {
			return true
		}
	}
	return false
}

// extractManagedProfileIDFromCommand 从命令行中精准提取共享根目录前缀后的单级目录名（兼容空格、引号及邮箱目录名）。
func extractManagedProfileIDFromCommand(command, rootDir string) string {
	absRoot, err := filepath.Abs(strings.TrimSpace(rootDir))
	if err != nil || strings.TrimSpace(rootDir) == "" {
		return ""
	}
	_, dirName := matchCommandToManagedDir(command, absRoot, nil)
	return dirName
}

var profileFlagPrefixes = []string{"--user-data-dir=", "--profile=", "--profile "}

func matchCommandToManagedDir(command, absRoot string, extraDirs []string) (matchedDir string, dirName string) {
	caseInsensitive := runtime.GOOS == "windows"
	for _, extra := range extraDirs {
		if matchesExactDirArg(command, extra, caseInsensitive) {
			return extra, ""
		}
	}
	if absRoot != "" {
		if name := extractChildDirArg(command, absRoot, caseInsensitive); name != "" {
			return filepath.Join(absRoot, name), name
		}
	}
	return "", ""
}

func matchesExactDirArg(command, targetDir string, caseInsensitive bool) bool {
	haystack := command
	needleBase := targetDir
	if caseInsensitive {
		haystack = strings.ToLower(command)
		needleBase = strings.ToLower(targetDir)
	}
	for _, prefix := range profileFlagPrefixes {
		for _, quote := range []string{"", `"`, `'`} {
			needle := prefix + quote + needleBase
			pos := 0
			for pos < len(haystack) {
				idx := strings.Index(haystack[pos:], needle)
				if idx < 0 {
					break
				}
				after := pos + idx + len(needle)
				rest := haystack[after:]
				rest = strings.TrimLeft(rest, `/\`)
				if isExactArgBoundary(rest, quote) {
					return true
				}
				pos += idx + len(needle)
			}
		}
	}
	return false
}

func isExactArgBoundary(rest, openingQuote string) bool {
	if rest == "" {
		return true
	}
	ch := rest[0]
	if openingQuote != "" {
		return ch == openingQuote[0]
	}
	return ch == ' ' || ch == '\t' || ch == '"' || ch == '\''
}

func extractChildDirArg(command, absRoot string, caseInsensitive bool) string {
	haystack := command
	needleBase := absRoot
	if caseInsensitive {
		haystack = strings.ToLower(command)
		needleBase = strings.ToLower(absRoot)
	}
	for _, prefix := range profileFlagPrefixes {
		for _, quote := range []string{"", `"`, `'`} {
			needle := prefix + quote + needleBase
			idx := strings.Index(haystack, needle)
			if idx < 0 {
				continue
			}
			// 用原始 command 截取目录名，保留 Unix 大小写。
			rest := command[idx+len(needle):]
			if len(rest) == 0 || (rest[0] != '/' && rest[0] != '\\') {
				continue
			}
			rest = strings.TrimLeft(rest, `/\`)
			candidate := readSingleDirNameToken(rest)
			if IsValidManagedProfileDirName(candidate) {
				return candidate
			}
		}
	}
	return ""
}

func readSingleDirNameToken(rest string) string {
	end := 0
	for end < len(rest) {
		ch := rest[end]
		if ch == ' ' || ch == '\t' || ch == '"' || ch == '\'' || ch == '/' || ch == '\\' {
			break
		}
		end++
	}
	return rest[:end]
}
