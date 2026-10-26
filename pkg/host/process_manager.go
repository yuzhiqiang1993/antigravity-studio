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
	probe         *ProcessProbe
	controller    HostProcessController
	customPathsMu sync.RWMutex
	customPaths   map[string]string
	scanProcesses func(context.Context) ([]ProcessSnapshot, error)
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

func (p *ProcessManager) launchHostContext(ctx context.Context, hostType model.HostType) error {
	if hostType == model.HostTypeCLI {
		return fmt.Errorf("CLI must be launched from a terminal using agy-studio or agy")
	}
	p.customPathsMu.RLock()
	customPath := strings.TrimSpace(p.customPaths[string(hostType)])
	p.customPathsMu.RUnlock()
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
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	pids, err := p.findHostPidsContext(ctx, hostType)
	if err != nil {
		return err
	}
	if len(pids) == 0 {
		return nil
	}

	controller := p.controller
	if controller == nil {
		controller = NewProcessController()
	}

	var failures []error
	for _, pid := range pids {
		if err := controller.GracefulTerminate(ctx, pid); err != nil {
			if killErr := controller.ForceKillTree(ctx, pid); killErr != nil {
				failures = append(failures, errors.Join(err, killErr))
			}
		}
	}
	if err := errors.Join(failures...); err != nil {
		return err
	}
	return waitHostProcessesExited(ctx, pids)
}

func (p *ProcessManager) findHostPids(hostType model.HostType) []int {
	pids, err := p.findHostPidsContext(context.Background(), hostType)
	logProbeError("find host processes", err)
	return pids
}

func (p *ProcessManager) findHostPidsContext(parent context.Context, hostType model.HostType) ([]int, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()

	probe := p.probe
	if probe == nil {
		probe = NewProcessProbe()
	}
	scan := p.scanProcesses
	if scan == nil {
		scan = probe.ScanProcesses
	}
	snapshots, err := scan(ctx)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	selfPid := os.Getpid()
	var pids []int
	for _, s := range snapshots {
		if s.PID == selfPid {
			continue
		}
		// 严格排除自身 Studio 进程（防止杀掉 Studio 自身）
		cmdLower := strings.ToLower(s.CommandLine)
		if strings.Contains(cmdLower, "antigravity-studio") || strings.Contains(cmdLower, "antigravity studio") {
			continue
		}

		// Extension 的“关闭/重启”目标是 VS Code 主进程，而不是 agy/language_server。
		// VS Code Helper 会带 --type=，crashpad 是崩溃上报子进程，均不应作为控制目标。
		if hostType == model.HostTypeExtension || hostType == model.HostTypeVSCode {
			if isVsCodeMainProcess(s) {
				pids = append(pids, s.PID)
			}
			continue
		}

		classified, ok := ClassifyHost(s)
		if ok && classified == hostType {
			pids = append(pids, s.PID)
		}
	}
	return pids, nil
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
	cmdLower := strings.ToLower(s.CommandLine)
	if strings.Contains(cmdLower, "--type=") || strings.Contains(cmdLower, "crashpad") {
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
