package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type controlProcessMatcher struct {
	hostType             model.HostType
	switchOnly           bool
	selfPid              int
	custom               string
	resolvedExecutable   string
	configuredCandidates []string
	cliCandidates        []string
}

type controlCandidateVerdict struct {
	matched           bool
	languageServerPID int
	warning           error
}

func (m controlProcessMatcher) matchesConfigured(candidatePath, argvExecutable string) bool {
	if sameControlPath(candidatePath, m.resolvedExecutable) || sameControlPath(argvExecutable, m.resolvedExecutable) {
		return true
	}
	if m.resolvedExecutable == "" {
		return false
	}
	for _, p := range []string{candidatePath, argvExecutable} {
		if p == "" {
			continue
		}
		if real, err := filepath.EvalSymlinks(p); err == nil && sameControlPath(real, m.resolvedExecutable) {
			return true
		}
	}
	return false
}

func (m controlProcessMatcher) isCLICandidatePath(s ProcessSnapshot, cliArgv string) bool {
	if sameControlPath(cliArgv, m.resolvedExecutable) || sameControlPath(cliArgv, m.custom) {
		return true
	}
	for _, executable := range m.cliCandidates {
		if sameControlPath(s.executablePath, executable) || sameControlPath(cliArgv, executable) {
			return true
		}
	}
	return false
}

// classifyCandidate 对单个进程快照执行确定性宿主控制准入分类，确保不误杀 Studio 或归属不明的语言服务。
func (m controlProcessMatcher) classifyCandidate(s ProcessSnapshot) controlCandidateVerdict {
	// An argv-only path can identify a possible target, but cannot authorize
	// a signal without the independently verified executable and start time.
	candidate := s
	var argvExecutable string
	if s.executablePath == "" || s.executableUnverified {
		argvExecutable = commandExecutable(s.CommandLine)
	}
	if candidate.executablePath == "" {
		candidate.executablePath = argvExecutable
	}
	candidate.executableUnverified = false
	configured := m.matchesConfigured(candidate.executablePath, argvExecutable)

	if m.resolvedExecutable != "" && s.executableUnverified && s.executablePath == "" && strings.TrimSpace(s.CommandLine) == "" &&
		sameControlPath(s.Executable, filepath.Base(m.resolvedExecutable)) {
		return controlCandidateVerdict{warning: fmt.Errorf("无法确认 %s 候选进程 PID %d 的可执行文件，拒绝终止", HostTypeLabel(m.hostType), s.PID)}
	}
	// Do not infer the process from paths in workspace arguments.
	if s.PID == m.selfPid || isStudioProcess(processExecutable(s)) {
		if configured {
			return controlCandidateVerdict{warning: fmt.Errorf("配置的 %s 进程 PID %d 与 Studio 身份冲突，拒绝终止", HostTypeLabel(m.hostType), s.PID)}
		}
		return controlCandidateVerdict{}
	}
	if isLanguageServerProcess(s) {
		if verdict, handled := m.classifyLanguageServer(s, configured); handled {
			return verdict
		}
	}
	if m.hostType != model.HostTypeCLI && hasCommandFlag(s.CommandLine, "--type") {
		return controlCandidateVerdict{}
	}

	matches := configured
	switch m.hostType {
	case model.HostTypeIDE, model.HostTypeExtension:
		matches = matches || trustedEditorMain(candidate) == m.hostType
	case model.HostTypeApp, model.HostTypeCLI:
		matches = matches || trustedDefaultControlPath(candidate, m.hostType)
	}
	if !matches && argvExecutable != "" {
		candidate.executablePath = argvExecutable
		matches = trustedEditorMain(candidate) == m.hostType || trustedDefaultControlPath(candidate, m.hostType)
	}

	return m.verifyControlTarget(s, matches)
}

// 语言服务可证明宿主仍在运行。只有 CLI 还需继续检查主程序安装路径和进程身份。
func (m controlProcessMatcher) classifyLanguageServer(s ProcessSnapshot, configured bool) (controlCandidateVerdict, bool) {
	owner, known := languageServerHost(s)
	if m.switchOnly && m.hostType == model.HostTypeCLI && !known {
		return controlCandidateVerdict{warning: fmt.Errorf("语言服务进程 PID %d 的 CLI 归属未知，未终止，请在终端手动重新启动 CLI", s.PID)}, true
	}
	if !known && uncertainLanguageServerTarget(s, m.hostType) {
		if m.switchOnly {
			return controlCandidateVerdict{warning: fmt.Errorf("无法确认语言服务进程 PID %d 的宿主归属，未终止 %s", s.PID, HostTypeLabel(m.hostType))}, true
		}
		return controlCandidateVerdict{}, true
	}
	if m.hostType == model.HostTypeCLI {
		return controlCandidateVerdict{}, false
	}
	if known && owner == m.hostType {
		return controlCandidateVerdict{languageServerPID: s.PID}, true
	}
	if configured {
		return controlCandidateVerdict{warning: fmt.Errorf("配置的 %s 进程 PID %d 是无法安全控制的语言服务", HostTypeLabel(m.hostType), s.PID)}, true
	}
	return controlCandidateVerdict{}, true
}

// 最后只使用原始快照核验 PID、可执行路径和启动时间。命令行推断不得补足缺失证据。
func (m controlProcessMatcher) verifyControlTarget(s ProcessSnapshot, matches bool) controlCandidateVerdict {
	cliArgv := ""
	if m.hostType == model.HostTypeCLI {
		cliArgv = commandExecutable(s.CommandLine)
	}
	candidatePath := m.isCLICandidatePath(s, cliArgv)
	if m.hostType == model.HostTypeCLI && (isLanguageServerProcess(s) || hasCommandFlag(s.CommandLine, "--hub") || hasCommandFlag(s.CommandLine, "--hub-port")) {
		owner, known := languageServerHost(s)
		if known && owner != model.HostTypeCLI {
			return controlCandidateVerdict{}
		}
		if !known {
			if matches || candidatePath {
				return controlCandidateVerdict{warning: fmt.Errorf("无法确认语言服务进程 PID %d 是否属于 CLI，拒绝终止", s.PID)}
			}
			return controlCandidateVerdict{}
		}
	}
	if m.hostType == model.HostTypeCLI && (matches || candidatePath) && strings.TrimSpace(s.CommandLine) == "" {
		return controlCandidateVerdict{warning: fmt.Errorf("无法确认 CLI 进程 PID %d 的命令行，拒绝终止", s.PID)}
	}
	if !matches {
		if candidatePath {
			return controlCandidateVerdict{warning: fmt.Errorf("无法确认 CLI 候选进程 PID %d 的安装身份，拒绝终止", s.PID)}
		}
		if s.executableUnverified {
			for _, executable := range m.configuredCandidates {
				if commandMatchesExecutable(s.CommandLine, executable) {
					return controlCandidateVerdict{warning: fmt.Errorf("无法确认 %s 候选进程 PID %d 的可执行文件，拒绝终止", HostTypeLabel(m.hostType), s.PID)}
				}
			}
		}
		return controlCandidateVerdict{}
	}
	if s.PID <= 0 || s.executableUnverified || s.executablePath == "" || s.startTimeUnverified || s.startTime == 0 {
		return controlCandidateVerdict{warning: fmt.Errorf("无法确认 %s 进程 PID %d 的可执行文件或启动时间，拒绝终止", HostTypeLabel(m.hostType), s.PID)}
	}
	return controlCandidateVerdict{matched: true}
}

func (p *ProcessManager) findControlHostProcessesContext(parent context.Context, hostType model.HostType, switchOnly bool) ([]ProcessSnapshot, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()

	hostType = canonicalHostType(hostType)
	custom := p.customHostPath(hostType)
	snapshots, resolvedExecutable, configuredCandidates, err := p.scanControlHostSnapshots(ctx, hostType, custom)
	if err != nil {
		return nil, err
	}
	var cliCandidates []string
	if hostType == model.HostTypeCLI {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		cliCandidates = hostInstallationCandidates(runtime.GOOS, home, hostType, os.Getenv, exec.LookPath)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	configuredEditors := make(map[model.HostType]string)
	for _, editor := range []model.HostType{model.HostTypeIDE, model.HostTypeExtension} {
		if editorCustom := p.customHostPath(editor); editorCustom != "" {
			if installation, err := normalizeHostInstallation(editorCustom, runtime.GOOS, editor); err == nil {
				if executable, err := filepath.EvalSymlinks(installation.Executable); err == nil {
					configuredEditors[editor] = executable
				}
			}
		}
	}

	matcher := controlProcessMatcher{
		hostType:             hostType,
		switchOnly:           switchOnly,
		selfPid:              os.Getpid(),
		custom:               custom,
		resolvedExecutable:   resolvedExecutable,
		configuredCandidates: configuredCandidates,
		cliCandidates:        cliCandidates,
	}
	var processes []ProcessSnapshot
	var languageServerPID int
	var warnings []error
	for _, s := range ResolveProcessAncestry(snapshots, configuredEditors) {
		verdict := matcher.classifyCandidate(s)
		if verdict.warning != nil {
			warnings = append(warnings, verdict.warning)
			continue
		}
		if verdict.languageServerPID > 0 {
			languageServerPID = verdict.languageServerPID
			continue
		}
		if verdict.matched {
			processes = append(processes, s)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if switchOnly && len(processes) == 0 && languageServerPID > 0 {
		warnings = append(warnings, fmt.Errorf("%s 的语言服务进程 PID %d 仍在运行，无法确认已关闭", HostTypeLabel(hostType), languageServerPID))
	}
	if switchOnly && len(warnings) > 0 {
		return processes, fmt.Errorf("%w: %w", errSwitchProcessUncertain, errors.Join(warnings...))
	}
	return processes, nil
}

func (p *ProcessManager) scanControlHostSnapshots(ctx context.Context, hostType model.HostType, custom string) ([]ProcessSnapshot, string, []string, error) {
	var resolvedExecutable string
	var configuredCandidates []string
	if custom != "" || hostType == model.HostTypeCLI || runtime.GOOS == "linux" {
		resolve := p.resolveInstallation
		if resolve == nil {
			resolve = ResolveHostInstallation
		}
		installation, err := resolve(ctx, hostType, custom)
		if err != nil {
			if custom != "" || !errors.Is(err, os.ErrNotExist) {
				return nil, "", nil, fmt.Errorf("resolve %s control installation: %w", hostType, err)
			}
		} else {
			resolvedExecutable, err = filepath.EvalSymlinks(installation.Executable)
			if err != nil {
				return nil, "", nil, fmt.Errorf("resolve %s control executable: %w", hostType, err)
			}
			configuredCandidates = []string{custom, installation.Executable, resolvedExecutable}
		}
	}
	probe := p.probe
	if probe == nil {
		probe = NewProcessProbe()
	}
	scan := p.scanProcesses
	if scan == nil {
		if runtime.GOOS == "darwin" && len(configuredCandidates) > 0 {
			copy := *probe
			copy.darwinCandidates = configuredCandidates
			probe = &copy
		}
		scan = probe.ScanProcesses
	}
	snapshots, err := scan(ctx)
	if err != nil {
		return nil, "", nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", nil, err
	}
	return snapshots, resolvedExecutable, configuredCandidates, nil
}

func sameControlPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func trustedDefaultControlPath(s ProcessSnapshot, hostType model.HostType) bool {
	if hostType == model.HostTypeApp {
		return trustedAppMain(s)
	}
	if hostType != model.HostTypeCLI {
		return false
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	name := "agy"
	if runtime.GOOS == "windows" {
		name = "agy.exe"
	}
	// Generic PATH/bin directories do not prove that a same-named binary is
	// the configured CLI installation. Only product-specific layouts qualify.
	candidates := []string{
		filepath.Join(home, model.GeminiDirName, "bin", name),
		filepath.Join(home, model.GeminiDirName, model.AppDataDirName, "bin", name),
		filepath.Join(home, ".antigravity", "bin", name),
	}
	if runtime.GOOS == "windows" {
		local := os.Getenv("LOCALAPPDATA")
		if local == "" {
			local = filepath.Join(home, "AppData", "Local")
		}
		candidates = append(candidates, filepath.Join(local, "agy", "bin", name))
	}
	for _, candidate := range candidates {
		if sameControlPath(s.executablePath, candidate) {
			return true
		}
	}
	return false
}
