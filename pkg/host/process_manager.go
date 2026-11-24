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

// HostProcessController 进程生命周期控制契约
type HostProcessController interface {
	GracefulTerminate(ctx context.Context, pid int) error
	ForceKillTree(ctx context.Context, pid int) error
}

type ProcessController struct{}

func NewProcessController() *ProcessController {
	return &ProcessController{}
}

// GracefulTerminate 第一阶段：尝试优雅退出目标进程，并在 3 秒内轮询检测
func (p *ProcessController) GracefulTerminate(ctx context.Context, pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}
	if err := sendGracefulSignal(ctx, pid); err != nil {
		return fmt.Errorf("graceful terminate signal failed: %w", err)
	}

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.After(3 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout:
			if checkPidAlive(pid) {
				return fmt.Errorf("pid %d did not terminate gracefully within 3 seconds", pid)
			}
			return nil
		case <-ticker.C:
			if !checkPidAlive(pid) {
				return nil
			}
		}
	}
}

// ForceKillTree 第二阶段：超时未退出的情况下强制杀死整棵进程树
func (p *ProcessController) ForceKillTree(ctx context.Context, pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}
	return forceKillProcessTree(ctx, pid)
}

// ProcessState 表示目标 PID 的跨平台存活探测状态。
type ProcessState uint8

const (
	ProcessStateUnknown ProcessState = iota
	ProcessStateAlive
	ProcessStateExited
)

func checkPidAlive(pid int) bool {
	// Unknown (including access denied) must never be interpreted as confirmed exit.
	return pid > 0 && InspectProcessStatus(int64(pid)) != ProcessStateExited
}

// ProcessManager 提供跨平台的宿主进程启动、终止与重启控制
type ProcessManager struct {
	probe               *ProcessProbe
	controller          HostProcessController
	ownershipStore      *HostOwnershipStore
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
	store := p.ownership()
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
		openCmd := exec.CommandContext(ctx, "open", openArgs...)
		openCmd.Env = sanitizedHostLaunchEnv(os.Environ(), "")
		return openCmd.Run()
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
	if switchOnly && len(pids) > 0 && scanErr == nil && len(remaining) == 0 && errors.Is(err, errSwitchProcessUncertain) {
		remaining, err = p.waitHostLanguageServerSettled(ctx, hostType)
	}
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

func (p *ProcessManager) waitHostLanguageServerSettled(parent context.Context, hostType model.HostType) ([]ProcessSnapshot, error) {
	ctx, cancel := context.WithTimeout(parent, 1500*time.Millisecond)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return p.findControlHostProcessesContext(parent, hostType, true)
		case <-time.After(50 * time.Millisecond):
		}
		remaining, err := p.findControlHostProcessesContext(ctx, hostType, true)
		if len(remaining) > 0 || !errors.Is(err, errSwitchProcessUncertain) {
			return remaining, err
		}
	}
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

func sanitizedHostLaunchEnv(inherited []string, endpoint string) []string {
	env := make([]string, 0, len(inherited)+1)
	for _, value := range inherited {
		key, _, _ := strings.Cut(value, "=")
		if launchEnvBlocked(key) {
			continue
		}
		env = append(env, value)
	}
	if endpoint != "" {
		env = append(env, "CLOUD_CODE_URL="+endpoint)
	}
	return env
}

func hostLaunchCommandWithArgs(executable, endpoint string, inherited []string, extraArgs ...string) *exec.Cmd {
	cmd := exec.Command(executable, extraArgs...)
	cmd.Dir = filepath.Dir(executable)
	cmd.Env = sanitizedHostLaunchEnv(inherited, endpoint)
	return cmd
}

func waitHostProcessesExited(ctx context.Context, pids []int) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for {
		allExited := true
		for _, pid := range pids {
			switch InspectProcessStatus(int64(pid)) {
			case ProcessStateUnknown:
				return fmt.Errorf("cannot confirm exit of PID %d", pid)
			case ProcessStateAlive:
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
