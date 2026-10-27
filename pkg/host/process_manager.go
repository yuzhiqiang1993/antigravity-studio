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

// ProcessManager 提供跨平台的宿主进程启动、终止与重启控制
type ProcessManager struct {
	probe               *ProcessProbe
	controller          HostProcessController
	customPathsMu       sync.RWMutex
	customPaths         map[string]string
	scanProcesses       func(context.Context) ([]ProcessSnapshot, error)
	verifyProcess       func(int) (processIdentity, error)
	resolveInstallation func(context.Context, model.HostType, string) (hostInstallation, error)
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
		if err := p.terminateHostContext(ctx, hostType); err != nil {
			result.Message = err.Error()
			return result, err
		}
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

func (p *ProcessManager) launchHost(hostType model.HostType) error {
	return p.launchHostContext(context.Background(), hostType)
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

func (p *ProcessManager) launchHostContext(ctx context.Context, hostType model.HostType) error {
	if hostType == model.HostTypeCLI {
		return fmt.Errorf("CLI must be launched from a terminal using agy-studio or agy")
	}
	customPath := p.customHostPath(hostType)
	installation, err := resolveHostInstallation(ctx, hostType, customPath)
	if err != nil {
		return fmt.Errorf("resolve %s installation: %w", hostType, err)
	}
	store := GetDefaultOwnershipStore()
	receipt, err := store.ReadLaunchReceipt()
	if err != nil {
		return err
	}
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
		ext, err := store.ReadExtensionReceipt()
		if err != nil {
			return err
		}
		if ext != nil {
			endpoint = ext.ManagedEndpoint
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(installation.Root), ".app") {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return exec.CommandContext(ctx, "open", "-n", "--env", "CLOUD_CODE_URL="+endpoint, installation.Root).Run()
	}
	cmd := hostLaunchCommand(installation.Executable, endpoint, os.Environ())
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", hostType, err)
	}
	// The GUI outlives this RPC; reap it without tying its lifetime to the RPC context.
	go func() { _ = cmd.Wait() }()
	return nil
}

func (p *ProcessManager) terminateHost(hostType model.HostType) error {
	return p.terminateHostContext(context.Background(), hostType)
}

func (p *ProcessManager) terminateHostContext(parent context.Context, hostType model.HostType) error {
	_, err := p.terminateHostWithResultContext(parent, hostType)
	return err
}

func (p *ProcessManager) terminateHostWithResultContext(parent context.Context, hostType model.HostType) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	processes, err := p.findHostProcessesContext(ctx, hostType)
	if err != nil {
		return false, err
	}
	if len(processes) == 0 {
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
			failures = append(failures, err)
			continue
		}
		pids = append(pids, pid)
		if err := controller.GracefulTerminate(ctx, pid); err != nil {
			if ctx.Err() != nil {
				failures = append(failures, errors.Join(err, ctx.Err()))
				continue
			}
			if verifyErr := p.verifyControlProcess(process); verifyErr != nil {
				failures = append(failures, errors.Join(err, verifyErr))
				continue
			}
			if killErr := controller.ForceKillTree(ctx, pid); killErr != nil {
				failures = append(failures, errors.Join(err, killErr))
			}
		}
	}
	if err := errors.Join(failures...); err != nil {
		return false, err
	}
	if err := waitHostProcessesExited(ctx, pids); err != nil {
		return false, err
	}
	remaining, err := p.findHostProcessesContext(ctx, hostType)
	if err != nil {
		return false, err
	}
	if len(remaining) > 0 {
		return false, fmt.Errorf("%s 进程 PID %d 仍在运行，无法确认已关闭", hostTypeLabel(hostType), remaining[0].PID)
	}
	return true, nil
}

func (p *ProcessManager) findHostPids(hostType model.HostType) []int {
	pids, err := p.findHostPidsContext(context.Background(), hostType)
	logProbeError("find host processes", err)
	return pids
}

func (p *ProcessManager) findHostPidsContext(parent context.Context, hostType model.HostType) ([]int, error) {
	processes, err := p.findHostProcessesContext(parent, hostType)
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, process := range processes {
		pids = append(pids, process.PID)
	}
	return pids, nil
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
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()

	if hostType == model.HostTypeVSCode {
		hostType = model.HostTypeExtension
	}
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
	selfPid := os.Getpid()
	var processes []ProcessSnapshot
	var languageServerPID int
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
	for _, s := range resolveProcessAncestry(snapshots, configuredEditors) {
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
		configured := sameControlPath(candidate.executablePath, resolvedExecutable) || sameControlPath(argvExecutable, resolvedExecutable)
		if !configured && argvExecutable != "" && resolvedExecutable != "" {
			if real, err := filepath.EvalSymlinks(argvExecutable); err == nil {
				configured = sameControlPath(real, resolvedExecutable)
			}
		}
		if resolvedExecutable != "" && s.executableUnverified && s.executablePath == "" && strings.TrimSpace(s.CommandLine) == "" &&
			sameControlPath(s.Executable, filepath.Base(resolvedExecutable)) {
			return nil, fmt.Errorf("无法确认 %s 候选进程 PID %d 的可执行文件，拒绝终止", hostTypeLabel(hostType), s.PID)
		}
		// Do not infer the process from paths in workspace arguments.
		if s.PID == selfPid || isStudioProcess(processExecutable(s)) {
			if configured {
				return nil, fmt.Errorf("配置的 %s 进程 PID %d 与 Studio 身份冲突，拒绝终止", hostTypeLabel(hostType), s.PID)
			}
			continue
		}

		if uncertainLanguageServerTarget(s, hostType) {
			return nil, fmt.Errorf("无法确认语言服务进程 PID %d 的宿主归属，拒绝终止 %s", s.PID, hostTypeLabel(hostType))
		}
		// A language server is not an independent termination target, but it
		// must not be mistaken for an already stopped host.
		if hostType != model.HostTypeCLI && isLanguageServerProcess(s) {
			if owner, known := languageServerHost(s); known && owner == hostType {
				languageServerPID = s.PID
			} else if configured {
				return nil, fmt.Errorf("配置的 %s 进程 PID %d 是无法安全控制的语言服务", hostTypeLabel(hostType), s.PID)
			}
			continue
		}
		if hostType != model.HostTypeCLI && hasCommandFlag(s.CommandLine, "--type") {
			continue
		}
		matches := configured
		switch hostType {
		case model.HostTypeIDE, model.HostTypeExtension:
			matches = matches || trustedEditorMain(candidate) == hostType
		case model.HostTypeApp, model.HostTypeCLI:
			matches = matches || trustedDefaultControlPath(candidate, hostType)
		}
		if !matches && argvExecutable != "" {
			candidate.executablePath = argvExecutable
			matches = trustedEditorMain(candidate) == hostType || trustedDefaultControlPath(candidate, hostType)
		}
		// argv[0] is a candidate hint only, including when the verified image
		// differs (for example, a launcher or a spoofed process name).
		cliArgv := ""
		if hostType == model.HostTypeCLI {
			cliArgv = commandExecutable(s.CommandLine)
		}
		candidatePath := sameControlPath(cliArgv, resolvedExecutable) || sameControlPath(cliArgv, custom)
		for _, executable := range cliCandidates {
			if sameControlPath(s.executablePath, executable) || sameControlPath(cliArgv, executable) {
				candidatePath = true
				break
			}
		}
		if hostType == model.HostTypeCLI && (isLanguageServerProcess(s) || hasCommandFlag(s.CommandLine, "--hub") || hasCommandFlag(s.CommandLine, "--hub-port")) {
			owner, known := languageServerHost(s)
			if known && owner != model.HostTypeCLI {
				continue
			}
			if !known {
				if matches || candidatePath {
					return nil, fmt.Errorf("无法确认语言服务进程 PID %d 是否属于 CLI，拒绝终止", s.PID)
				}
				continue
			}
		}
		if hostType == model.HostTypeCLI && (matches || candidatePath) && strings.TrimSpace(s.CommandLine) == "" {
			return nil, fmt.Errorf("无法确认 CLI 进程 PID %d 的命令行，拒绝终止", s.PID)
		}
		if !matches {
			if candidatePath {
				return nil, fmt.Errorf("无法确认 CLI 候选进程 PID %d 的安装身份，拒绝终止", s.PID)
			}
			if s.executableUnverified {
				for _, executable := range configuredCandidates {
					if commandMatchesExecutable(s.CommandLine, executable) {
						return nil, fmt.Errorf("无法确认 %s 候选进程 PID %d 的可执行文件，拒绝终止", hostTypeLabel(hostType), s.PID)
					}
				}
			}
			continue
		}
		if s.PID <= 0 || s.executableUnverified || s.executablePath == "" || s.startTimeUnverified || s.startTime == 0 {
			return nil, fmt.Errorf("无法确认 %s 进程 PID %d 的可执行文件或启动时间，拒绝终止", hostTypeLabel(hostType), s.PID)
		}
		processes = append(processes, s)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(processes) == 0 && languageServerPID > 0 {
		return nil, fmt.Errorf("%s 的语言服务进程 PID %d 仍在运行，无法确认已关闭", hostTypeLabel(hostType), languageServerPID)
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

func hostLaunchCommand(executable, endpoint string, inherited []string) *exec.Cmd {
	cmd := exec.Command(executable)
	cmd.Dir = filepath.Dir(executable)
	cmd.Env = make([]string, 0, len(inherited)+1)
	for _, value := range inherited {
		key, _, _ := strings.Cut(value, "=")
		if !strings.EqualFold(key, "CLOUD_CODE_URL") {
			cmd.Env = append(cmd.Env, value)
		}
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
