package browser

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type rawExecutableProcess struct {
	PID            int
	ExecutablePath string
	Command        string
}

// NonManagedProcessSnapshot 保存单次进程扫描结果，供多个浏览器/系统 Profile 复用判定运行状态。
type NonManagedProcessSnapshot struct {
	raws            []rawExecutableProcess
	caseInsensitive bool
}

// ScanNonManagedBrowserProcesses 执行一次轻量进程扫描，返回用于判定非托管浏览器运行态的只读快照。
func ScanNonManagedBrowserProcesses() NonManagedProcessSnapshot {
	raws, err := scanAllProcessesForExecutable()
	if err != nil {
		return NonManagedProcessSnapshot{caseInsensitive: runtime.GOOS == "windows"}
	}
	return NonManagedProcessSnapshot{raws: raws, caseInsensitive: runtime.GOOS == "windows"}
}

// IsExecutableRunning 判断指定可执行路径对应的常规（非隔离）浏览器主进程是否在运行。
func (s NonManagedProcessSnapshot) IsExecutableRunning(exePath string) bool {
	if len(s.raws) == 0 || strings.TrimSpace(exePath) == "" {
		return false
	}
	candidates := buildExecutableCandidates(exePath)
	if len(candidates) == 0 {
		return false
	}
	return hasMainBrowserProcess(matchExecutableProcessEntries(s.raws, candidates, s.caseInsensitive))
}

// ResolveTargetExecutable 解析任意非托管目标对应的浏览器精确可执行路径。
// 若目标本身是托管独立环境，返回空串（交由托管目录逻辑处理）。
func ResolveTargetExecutable(cfg model.ExternalBrowserConfig, target model.BrowserLaunchTarget) string {
	norm, err := model.NormalizeBrowserLaunchTarget(target)
	if err != nil {
		return ""
	}
	switch norm.Mode {
	case model.BrowserTargetManagedProfile:
		return ""
	case model.BrowserTargetSystemProfile, model.BrowserTargetCustomBrowser:
		cand, ok := findBrowserCandidate(norm.BrowserID, cfg.CustomBrowsers)
		if !ok || !cand.Available {
			return ""
		}
		return resolveLaunchExecutable(cand.ExecutablePath)
	default:
		return detectSystemDefaultBrowserExecutable()
	}
}

// ResolveDefaultBrowserExecutable 解析当前全局默认目标对应的非托管浏览器精确可执行路径。
func ResolveDefaultBrowserExecutable(cfg model.ExternalBrowserConfig) string {
	return ResolveTargetExecutable(cfg, cfg.EffectiveDefaultTarget())
}

// ResolveBrowserExecutable 解析已检测或自定义浏览器 ID 对应的精确可执行路径。
func ResolveBrowserExecutable(rawPath string) string {
	return resolveLaunchExecutable(rawPath)
}

// CollectNonManagedExecutables 收集全局默认目标及账号已绑定非托管目标的去重可执行路径。
func CollectNonManagedExecutables(cfg model.ExternalBrowserConfig) []string {
	seen := make(map[string]bool)
	var out []string
	addTarget := func(target model.BrowserLaunchTarget) {
		if target.NeedsConfirmation {
			return
		}
		exe := ResolveTargetExecutable(cfg, target)
		if exe == "" {
			return
		}
		key := executableDedupKey(exe)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, exe)
	}
	addTarget(cfg.EffectiveDefaultTarget())
	for _, target := range cfg.AccountBindings {
		if target.Mode == model.BrowserTargetSystemProfile || target.Mode == model.BrowserTargetCustomBrowser {
			addTarget(target)
		}
	}
	return out
}

func executableDedupKey(exePath string) string {
	candidates := buildExecutableCandidates(exePath)
	if len(candidates) == 0 {
		return ""
	}
	return candidates[len(candidates)-1]
}

// CloseDefaultBrowserTarget 优雅退出当前全局默认目标对应的非托管浏览器应用（含系统默认浏览器）。
func CloseDefaultBrowserTarget(cfg model.ExternalBrowserConfig) (bool, error) {
	return CloseBrowserTarget(cfg, cfg.EffectiveDefaultTarget())
}

// CloseBrowserTarget 优雅退出指定非托管目标对应的浏览器应用；托管目标或未在运行时返回 (false, nil)。
func CloseBrowserTarget(cfg model.ExternalBrowserConfig, target model.BrowserLaunchTarget) (bool, error) {
	exePath := ResolveTargetExecutable(cfg, target)
	if strings.TrimSpace(exePath) == "" {
		return false, nil
	}
	return CloseBrowserExecutable(exePath)
}

// CloseAllNonManagedTargets 优雅退出当前全局默认浏览器及账号已绑定的所有运行中非托管浏览器，返回实际关闭数。
func CloseAllNonManagedTargets(cfg model.ExternalBrowserConfig) (int, error) {
	exes := CollectNonManagedExecutables(cfg)
	closed := 0
	var firstErr error
	for _, exe := range exes {
		ok, err := CloseBrowserExecutable(exe)
		if ok {
			closed++
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return closed, firstErr
}

// CloseBrowserExecutable 精确匹配指定可执行路径的非托管浏览器主进程并优雅退出。
func CloseBrowserExecutable(exePath string) (bool, error) {
	candidates := buildExecutableCandidates(exePath)
	if len(candidates) == 0 {
		return false, nil
	}
	entries, err := scanExecutableMatches(candidates)
	if err != nil {
		return false, err
	}
	if !hasMainBrowserProcess(entries) {
		return false, nil
	}
	pids := selectGracefulStopPIDs(entries)
	if len(pids) == 0 {
		return false, nil
	}
	if err := terminateProcessIDs(pids); err != nil {
		return false, err
	}
	if err := waitExecutableExit(pids, candidates, filepath.Base(candidates[0])); err != nil {
		return true, err
	}
	return true, nil
}

func buildExecutableCandidates(exePath string) []string {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return nil
	}
	add := func(list []string, raw string) []string {
		cleaned := filepath.Clean(strings.TrimSpace(raw))
		if cleaned == "" {
			return list
		}
		if runtime.GOOS == "windows" {
			cleaned = strings.ToLower(cleaned)
		}
		for _, existing := range list {
			if existing == cleaned {
				return list
			}
		}
		return append(list, cleaned)
	}
	var out []string
	if abs, err := filepath.Abs(trimmed); err == nil {
		out = add(out, abs)
	} else {
		out = add(out, trimmed)
	}
	if resolved, err := filepath.EvalSymlinks(trimmed); err == nil {
		out = add(out, resolved)
	}
	return out
}

func scanExecutableMatches(candidates []string) ([]managedProfileProcess, error) {
	raws, err := scanAllProcessesForExecutable()
	if err != nil || len(raws) == 0 {
		return nil, err
	}
	return matchExecutableProcessEntries(raws, candidates, runtime.GOOS == "windows"), nil
}

func matchExecutableProcessEntries(raws []rawExecutableProcess, candidates []string, caseInsensitive bool) []managedProfileProcess {
	var matched []managedProfileProcess
	for _, proc := range raws {
		if !matchesAnyExecutable(proc, candidates, caseInsensitive) {
			continue
		}
		if hasManagedIsolationFlag(proc.Command) || isBackgroundPreloadCommand(proc.Command) {
			continue
		}
		matched = append(matched, managedProfileProcess{
			PID:      proc.PID,
			IsHelper: isBrowserHelperCommand(proc.Command),
		})
	}
	return matched
}

func matchesAnyExecutable(proc rawExecutableProcess, candidates []string, caseInsensitive bool) bool {
	if proc.ExecutablePath != "" {
		procPath := filepath.Clean(strings.TrimSpace(proc.ExecutablePath))
		if caseInsensitive {
			procPath = strings.ToLower(procPath)
		}
		for _, cand := range candidates {
			if procPath == cand {
				return true
			}
		}
		return false
	}
	cmd := strings.TrimSpace(proc.Command)
	if cmd == "" {
		return false
	}
	if caseInsensitive {
		cmd = strings.ToLower(cmd)
	}
	for _, cand := range candidates {
		if matchesCommandExecutablePrefix(cmd, cand) {
			return true
		}
	}
	return false
}

func matchesCommandExecutablePrefix(cmd, exePath string) bool {
	if exePath == "" {
		return false
	}
	if cmd == exePath {
		return true
	}
	if strings.HasPrefix(cmd, exePath) && len(cmd) > len(exePath) {
		ch := cmd[len(exePath)]
		if ch == ' ' || ch == '\t' {
			return true
		}
	}
	for _, quote := range []string{`"`, `'`} {
		quoted := quote + exePath + quote
		if cmd == quoted {
			return true
		}
		if strings.HasPrefix(cmd, quoted) && len(cmd) > len(quoted) {
			ch := cmd[len(quoted)]
			if ch == ' ' || ch == '\t' {
				return true
			}
		}
	}
	return false
}

// hasManagedIsolationFlag 跳过显式隔离目录启动的托管/调试浏览器进程，避免重复统计或误伤其他隔离实例。
func hasManagedIsolationFlag(command string) bool {
	for _, prefix := range profileFlagPrefixes {
		if strings.Contains(command, prefix) {
			return true
		}
	}
	return false
}

// isBackgroundPreloadCommand 过滤 Windows Edge Startup Boost 等零窗口后台预热主进程，
// 避免未打开任何浏览器窗口时误报为「运行中」或计入关闭全部。
func isBackgroundPreloadCommand(command string) bool {
	for token := range strings.FieldsSeq(command) {
		if strings.EqualFold(strings.Trim(token, `"'`), "--no-startup-window") {
			return true
		}
	}
	return false
}

func hasMainBrowserProcess(entries []managedProfileProcess) bool {
	for _, entry := range entries {
		if !entry.IsHelper {
			return true
		}
	}
	return false
}

func waitExecutableExit(pids []int, candidates []string, name string) error {
	return waitBrowserProcessesExit(
		pids,
		func() ([]managedProfileProcess, error) { return scanExecutableMatches(candidates) },
		fmt.Errorf("default browser %q did not exit in time", name),
	)
}
