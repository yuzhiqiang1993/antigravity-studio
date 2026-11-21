package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// errSwitchProcessUncertain 只标记切号扫描跳过的候选；扫描失败仍是硬控制错误。
var errSwitchProcessUncertain = errors.New("切号扫描跳过无法安全控制的进程")

// ProcessManager 提供跨平台的宿主进程启动、终止与重启控制
type ProcessManager struct {
	probe               *ProcessProbe
	controller          HostProcessController
	customPathsMu       sync.RWMutex
	customPaths         map[string]string
	remoteDebugLaunchMu sync.RWMutex
	remoteDebugLaunch   map[model.HostType]bool
	scanProcesses       func(context.Context) ([]ProcessSnapshot, error)
	verifyProcess       func(int) (processIdentity, error)
	resolveInstallation func(context.Context, model.HostType, string) (hostInstallation, error)
	launchHostHook      func(context.Context, model.HostType) error
}

var DefaultProcessManager = &ProcessManager{
	probe:       NewProcessProbe(),
	controller:  NewProcessController(),
	customPaths: make(map[string]string),
}

// SetCustomPaths 注入自定义宿主路径映射
func (p *ProcessManager) SetCustomPaths(paths map[string]string) {
	p.customPathsMu.Lock()
	defer p.customPathsMu.Unlock()
	p.customPaths = make(map[string]string, len(paths))
	for key, value := range paths {
		p.customPaths[key] = value
	}
}

func (p *ProcessManager) ControlHostProcess(hostType model.HostType, action string) (*model.HostControlResult, error) {
	return p.ControlHostProcessContext(context.Background(), hostType, action)
}

func (p *ProcessManager) ControlHostProcessContext(ctx context.Context, hostType model.HostType, action string) (*model.HostControlResult, error) {
	if hostType == model.HostTypeVSCode {
		hostType = model.HostTypeExtension
	}
	if len(hostEntryNames(runtime.GOOS, hostType)) == 0 {
		return nil, fmt.Errorf("unsupported host %q", hostType)
	}
	result := &model.HostControlResult{
		HostType: hostType,
		Action:   action,
		Success:  false,
	}

	switch action {
	case "start", "launch":
		err := p.launchHostContext(ctx, hostType)
		if err != nil {
			result.Message = err.Error()
			return result, err
		}
		result.Success = true
		result.Message = fmt.Sprintf("%s 已启动", hostTypeLabel(hostType))

	case "stop", "terminate":
		err := p.terminateHostContext(ctx, hostType)
		if err != nil {
			result.Message = err.Error()
			return result, err
		}
		result.Success = true
		result.Message = fmt.Sprintf("%s 已关闭", hostTypeLabel(hostType))

	case "restart":
		_, _ = p.terminateSwitchHostContext(ctx, hostType)
		err := p.launchHostContext(ctx, hostType)
		if err != nil {
			result.Message = err.Error()
			return result, err
		}

		result.Success = true
		result.Message = fmt.Sprintf("%s 已重启", hostTypeLabel(hostType))

	default:
		return nil, fmt.Errorf("不支持的操作动作: %s", action)
	}

	return result, nil
}

// hostTypeLabel 返回提示文案中的宿主名称，不把 app / ide 这类内部标识直接抛给用户。
func hostTypeLabel(hostType model.HostType) string {
	switch hostType {
	case model.HostTypeApp:
		return "Antigravity App"
	case model.HostTypeIDE:
		return "Antigravity IDE"
	case model.HostTypeCLI:
		return "Antigravity CLI"
	case model.HostTypeExtension, model.HostTypeVSCode:
		return "VS Code"
	default:
		return string(hostType)
	}
}

func (p *ProcessManager) customHostPath(hostType model.HostType) string {
	p.customPathsMu.RLock()
	defer p.customPathsMu.RUnlock()
	if hostType == model.HostTypeVSCode {
		hostType = model.HostTypeExtension
	}
	custom := strings.TrimSpace(p.customPaths[string(hostType)])
	if custom == "" && hostType == model.HostTypeExtension {
		custom = strings.TrimSpace(p.customPaths[string(model.HostTypeVSCode)])
	}
	return custom
}

// SetRemoteDebugLaunch 设置拉起桌面宿主时是否显式附加 --remote-debugging-port=0 参数。
func (p *ProcessManager) SetRemoteDebugLaunch(hostType model.HostType, enabled bool) {
	if hostType == model.HostTypeVSCode {
		hostType = model.HostTypeExtension
	}
	p.remoteDebugLaunchMu.Lock()
	defer p.remoteDebugLaunchMu.Unlock()
	if p.remoteDebugLaunch == nil {
		p.remoteDebugLaunch = make(map[model.HostType]bool)
	}
	p.remoteDebugLaunch[hostType] = enabled
}

func (p *ProcessManager) shouldLaunchWithRemoteDebug(hostType model.HostType) bool {
	if hostType != model.HostTypeApp && hostType != model.HostTypeIDE && hostType != model.HostTypeExtension && hostType != model.HostTypeVSCode {
		return false
	}
	norm := hostType
	if norm == model.HostTypeVSCode {
		norm = model.HostTypeExtension
	}
	p.remoteDebugLaunchMu.RLock()
	enabled, exists := p.remoteDebugLaunch[norm]
	p.remoteDebugLaunchMu.RUnlock()
	if exists || norm == model.HostTypeApp { // App 不读取 IDE 的 argv.json。
		return enabled
	}
	// 若未显式覆盖且对应宿主 argv.json 已开启远程调试，则在由 Studio 拉起时同步附带参数兜底
	if st, err := InspectHostArgvDebug(norm); err == nil && st.Configured {
		return true
	}
	return false
}

func (p *ProcessManager) launchHostContext(ctx context.Context, hostType model.HostType) error {
	return p.launchHostWithArgsContext(ctx, hostType)
}

func (p *ProcessManager) launchHostWithArgsContext(ctx context.Context, hostType model.HostType, extraArgs ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.launchHostHook != nil {
		return p.launchHostHook(ctx, hostType)
	}
	if hostType == model.HostTypeCLI {
		return fmt.Errorf("CLI must be launched from a terminal using agy-studio or agy")
	}
	customPath := p.customHostPath(hostType)
	installation, err := resolveHostInstallation(ctx, hostType, customPath)
	if err != nil {
		return fmt.Errorf("resolve %s installation: %w", hostType, err)
	}
	store := GetDefaultOwnershipStore()
	receipt, _ := store.ReadLaunchReceipt()
	endpoint := ""
	if receipt != nil {
		switch hostType {
		case model.HostTypeApp:
			endpoint = receipt.AppEndpoint
		case model.HostTypeIDE:
			endpoint = receipt.IdeEndpoint
		case model.HostTypeCLI:
			endpoint = receipt.CliEndpoint
		}
	}
	if hostType == model.HostTypeExtension {
		if ext, _ := store.ReadExtensionReceipt(); ext != nil {
			endpoint = ext.ManagedEndpoint
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	args := append([]string(nil), extraArgs...)
	if p.shouldLaunchWithRemoteDebug(hostType) && !containsArgPrefix(args, "--remote-debugging-port") {
		args = append(args, "--remote-debugging-port=0")
	}

	if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(installation.Root), ".app") {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		openArgs := []string{"-n"}
		if endpoint != "" {
			openArgs = append(openArgs, "--env", "CLOUD_CODE_URL="+endpoint)
		}
		openArgs = append(openArgs, installation.Root)
		if len(args) > 0 {
			openArgs = append(openArgs, "--args")
			openArgs = append(openArgs, args...)
		}
		return exec.CommandContext(ctx, "open", openArgs...).Run()
	}
	cmd := hostLaunchCommandWithArgs(installation.Executable, endpoint, os.Environ(), args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", hostType, err)
	}
	// The GUI outlives this RPC; reap it without tying its lifetime to the RPC context.
	go func() { _ = cmd.Wait() }()
	return nil
}

func containsArgPrefix(args []string, prefix string) bool {
	for _, arg := range args {
		if arg == prefix || strings.HasPrefix(arg, prefix+"=") {
			return true
		}
	}
	return false
}

func (p *ProcessManager) terminateHostContext(parent context.Context, hostType model.HostType) error {
	_, err := p.terminateHostWithResultContext(parent, hostType)
	return err
}

func (p *ProcessManager) terminateHostWithResultContext(parent context.Context, hostType model.HostType) (bool, error) {
	return p.terminateHostProcessesContext(parent, hostType, false)
}

// 切号专用：只控制已核验的主进程，未知进程和孤立语言服务只提示手动处理。
// 手动控制仍使用严格扫描，不跳过归属不明的相关进程。
func (p *ProcessManager) terminateSwitchHostContext(parent context.Context, hostType model.HostType) (bool, error) {
	return p.terminateHostProcessesContext(parent, hostType, true)
}

func (p *ProcessManager) terminateHostProcessesContext(parent context.Context, hostType model.HostType, switchOnly bool) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	processes, scanErr := p.findControlHostProcessesContext(ctx, hostType, switchOnly)
	if scanErr != nil && !errors.Is(scanErr, errSwitchProcessUncertain) && len(processes) == 0 {
		return false, scanErr
	}
	if len(processes) == 0 {
		if switchOnly {
			return false, scanErr
		}
		return false, nil
	}

	controller := p.controller
	if controller == nil {
		controller = NewProcessController()
	}

	var failures []error
	var pids []int
	for _, process := range processes {
		pid := process.PID
		if err := p.verifyControlProcess(process); err != nil {
			if !checkPidAlive(pid) {
				continue
			}
			if switchOnly {
				failures = append(failures, err)
			}
			continue
		}
		pids = append(pids, pid)
		if err := controller.GracefulTerminate(ctx, pid); err != nil {
			if ctx.Err() != nil {
				failures = append(failures, errors.Join(err, ctx.Err()))
				continue
			}
			if verifyErr := p.verifyControlProcess(process); verifyErr != nil {
				if !checkPidAlive(pid) {
					continue
				}
				if switchOnly {
					failures = append(failures, errors.Join(err, verifyErr))
				}
				continue
			}
			if killErr := controller.ForceKillTree(ctx, pid); killErr != nil && checkPidAlive(pid) {
				failures = append(failures, errors.Join(err, killErr))
			}
		}
	}
	if err := errors.Join(failures...); err != nil {
		return false, err
	}
	if len(pids) > 0 {
		if err := waitHostProcessesExited(ctx, pids); err != nil && switchOnly {
			return false, err
		}
	}
	remaining, err := p.findControlHostProcessesContext(ctx, hostType, switchOnly)
	if switchOnly {
		if err != nil && !errors.Is(err, errSwitchProcessUncertain) {
			return false, errors.Join(scanErr, err)
		}
		if len(remaining) > 0 {
			return false, fmt.Errorf("%s 进程 PID %d 仍在运行，无法确认已关闭", hostTypeLabel(hostType), remaining[0].PID)
		}
		return true, errors.Join(scanErr, err)
	}
	return true, nil
}

func (p *ProcessManager) verifyControlProcess(s ProcessSnapshot) error {
	verify := p.verifyProcess
	if verify == nil {
		verify = trackerProcessIdentity
	}
	identity, err := verify(s.PID)
	if err != nil {
		return fmt.Errorf("无法确认进程 PID %d 的身份: %w", s.PID, err)
	}
	pathsMatch := identity.path == s.executablePath
	if runtime.GOOS == "windows" {
		pathsMatch = strings.EqualFold(strings.ReplaceAll(identity.path, `\`, "/"), strings.ReplaceAll(s.executablePath, `\`, "/"))
	}
	if identity.start != s.startTime || !pathsMatch {
		return fmt.Errorf("进程 PID %d 身份已改变，拒绝终止", s.PID)
	}
	return nil
}

func (p *ProcessManager) findHostProcessesContext(parent context.Context, hostType model.HostType) ([]ProcessSnapshot, error) {
	return p.findControlHostProcessesContext(parent, hostType, false)
}

func (p *ProcessManager) findHostPidsContext(parent context.Context, hostType model.HostType) ([]int, error) {
	processes, err := p.findHostProcessesContext(parent, hostType)
	if err != nil {
		return nil, err
	}
	pids := make([]int, 0, len(processes))
	for _, process := range processes {
		pids = append(pids, process.PID)
	}
	return pids, nil
}

func (p *ProcessManager) findSwitchHostProcessesContext(parent context.Context, hostType model.HostType) ([]ProcessSnapshot, error) {
	return p.findControlHostProcessesContext(parent, hostType, true)
}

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
		return controlCandidateVerdict{warning: fmt.Errorf("无法确认 %s 候选进程 PID %d 的可执行文件，拒绝终止", hostTypeLabel(m.hostType), s.PID)}
	}
	// Do not infer the process from paths in workspace arguments.
	if s.PID == m.selfPid || isStudioProcess(processExecutable(s)) {
		if configured {
			return controlCandidateVerdict{warning: fmt.Errorf("配置的 %s 进程 PID %d 与 Studio 身份冲突，拒绝终止", hostTypeLabel(m.hostType), s.PID)}
		}
		return controlCandidateVerdict{}
	}
	if m.switchOnly && m.hostType == model.HostTypeCLI && isLanguageServerProcess(s) {
		if _, known := languageServerHost(s); !known {
			return controlCandidateVerdict{warning: fmt.Errorf("语言服务进程 PID %d 的 CLI 归属未知，未终止，请在终端手动重新启动 CLI", s.PID)}
		}
	}
	if uncertainLanguageServerTarget(s, m.hostType) {
		if m.switchOnly {
			return controlCandidateVerdict{warning: fmt.Errorf("无法确认语言服务进程 PID %d 的宿主归属，未终止 %s", s.PID, hostTypeLabel(m.hostType))}
		}
		return controlCandidateVerdict{}
	}
	// A language server is not an independent termination target, but it
	// must not be mistaken for an already stopped host.
	if m.hostType != model.HostTypeCLI && isLanguageServerProcess(s) {
		if owner, known := languageServerHost(s); known && owner == m.hostType {
			return controlCandidateVerdict{languageServerPID: s.PID}
		}
		if configured {
			return controlCandidateVerdict{warning: fmt.Errorf("配置的 %s 进程 PID %d 是无法安全控制的语言服务", hostTypeLabel(m.hostType), s.PID)}
		}
		return controlCandidateVerdict{}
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
					return controlCandidateVerdict{warning: fmt.Errorf("无法确认 %s 候选进程 PID %d 的可执行文件，拒绝终止", hostTypeLabel(m.hostType), s.PID)}
				}
			}
		}
		return controlCandidateVerdict{}
	}
	if s.PID <= 0 || s.executableUnverified || s.executablePath == "" || s.startTimeUnverified || s.startTime == 0 {
		return controlCandidateVerdict{warning: fmt.Errorf("无法确认 %s 进程 PID %d 的可执行文件或启动时间，拒绝终止", hostTypeLabel(m.hostType), s.PID)}
	}
	return controlCandidateVerdict{matched: true}
}

func (p *ProcessManager) findControlHostProcessesContext(parent context.Context, hostType model.HostType, switchOnly bool) ([]ProcessSnapshot, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()

	hostType = canonicalHostType(hostType)
	custom := p.customHostPath(hostType)
	var resolvedExecutable string
	var configuredCandidates []string
	if custom != "" || hostType == model.HostTypeCLI || runtime.GOOS == "linux" {
		resolve := p.resolveInstallation
		if resolve == nil {
			resolve = resolveHostInstallation
		}
		installation, err := resolve(ctx, hostType, custom)
		if err != nil {
			if custom != "" || !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("resolve %s control installation: %w", hostType, err)
			}
		} else {
			resolvedExecutable, err = filepath.EvalSymlinks(installation.Executable)
			if err != nil {
				return nil, fmt.Errorf("resolve %s control executable: %w", hostType, err)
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
		return nil, err
	}
	if err := ctx.Err(); err != nil {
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
	for _, s := range resolveProcessAncestry(snapshots, configuredEditors) {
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
		warnings = append(warnings, fmt.Errorf("%s 的语言服务进程 PID %d 仍在运行，无法确认已关闭", hostTypeLabel(hostType), languageServerPID))
	}
	if switchOnly && len(warnings) > 0 {
		return processes, fmt.Errorf("%w: %w", errSwitchProcessUncertain, errors.Join(warnings...))
	}
	return processes, nil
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
		filepath.Join(home, ".gemini", "bin", name),
		filepath.Join(home, ".gemini", "antigravity", "bin", name),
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

// launchEnvBlockedKeys 列出不能转发给宿主的父进程环境变量（精确匹配，忽略大小写）。
//
// 宿主 App / IDE / VSCode 都是 Electron 应用，父进程里控制 Electron 行为的变量会
// 直接改变它们的行为：ELECTRON_RUN_AS_NODE=1 会让 Electron 以 Node 模式运行，
// 进程启动后立刻退出（rc=0）、不创建任何 renderer / gpu 子进程，表现为
// 「点了打开没有反应」；NODE_OPTIONS 会把 Studio 自己注入的 --require 中间层带进
// 宿主的 Node 运行时。这两类只属于 Studio 自己的运行环境，一律不向下转发。
var launchEnvBlockedKeys = []string{
	"CLOUD_CODE_URL", // 由 endpoint 参数按需重新写入
	"ELECTRON_RUN_AS_NODE",
	"NODE_OPTIONS",
	"NODE_EXTRA_CA_CERTS", // Studio 的抓包/代理根证书不该带进宿主
}

// launchEnvBlockedPrefixes 按前缀拦截整族变量：同一个宿主环境被 Node 工具链
// 拉起时，通常是成组注入的（ELECTRON_*、NODE_*、npm_config_*），逐个列举会漏。
// 只拦控制宿主自身运行时行为的变量，PATH / SystemRoot / TEMP / 代理设置等照常转发。
var launchEnvBlockedPrefixes = []string{
	"ELECTRON_",
	"NODE_",
	"npm_config_",
}

func launchEnvBlocked(key string) bool {
	for _, blocked := range launchEnvBlockedKeys {
		if strings.EqualFold(key, blocked) {
			return true
		}
	}
	upper := strings.ToUpper(key)
	for _, prefix := range launchEnvBlockedPrefixes {
		if strings.HasPrefix(upper, strings.ToUpper(prefix)) {
			return true
		}
	}
	return false
}

func hostLaunchCommandWithArgs(executable, endpoint string, inherited []string, extraArgs ...string) *exec.Cmd {
	cmd := exec.Command(executable, extraArgs...)
	cmd.Dir = filepath.Dir(executable)
	cmd.Env = make([]string, 0, len(inherited)+1)
	for _, value := range inherited {
		key, _, _ := strings.Cut(value, "=")
		if launchEnvBlocked(key) {
			continue
		}
		cmd.Env = append(cmd.Env, value)
	}
	if endpoint != "" {
		cmd.Env = append(cmd.Env, "CLOUD_CODE_URL="+endpoint)
	}
	return cmd
}

func waitHostProcessesExited(ctx context.Context, pids []int) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for {
		allExited := true
		for _, pid := range pids {
			switch accountSwitchProcessStatus(int64(pid)) {
			case accountSwitchProcessUnknown:
				return fmt.Errorf("cannot confirm exit of PID %d", pid)
			case accountSwitchProcessAlive:
				allExited = false
			}
		}
		if allExited {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for host exit: %w", ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// isVsCodeMainProcess 判断进程是否为 VS Code 主进程。
//
// VS Code 的 Helper（--type=gpu-process/renderer/utility/extensionHost 等）
// 和 chrome_crashpad_handler 共享同一 .app 路径，但不应单独作为关闭/重启目标。
func isVsCodeMainProcess(s ProcessSnapshot) bool {
	if hasCommandFlag(s.CommandLine, "--type") {
		return false
	}

	// Inspect the executable, never a workspace/argument containing an editor path.
	executable := processExecutable(s)
	name := strings.TrimSuffix(path.Base(executable), ".exe")
	switch name {
	case "code", "code-insiders", "code - insiders":
		return true
	}
	// macOS 的编辑器主程序可命名为 Electron，此时必须同时验证应用包归属。
	for _, suffix := range []string{
		"/visual studio code.app/contents/macos/electron",
		"/visual studio code - insiders.app/contents/macos/electron",
	} {
		if strings.HasSuffix(executable, suffix) {
			return true
		}
	}
	return false
}
