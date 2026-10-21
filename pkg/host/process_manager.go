package host

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ProcessManager 提供跨平台的宿主进程启动、终止与重启控制
type ProcessManager struct {
	probe         *ProcessProbe
	controller    *ProcessController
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
	if paths == nil {
		p.customPaths = make(map[string]string)
		return
	}
	p.customPaths = paths
}

func (p *ProcessManager) ControlHostProcess(hostType model.HostType, action string) (*model.HostControlResult, error) {
	result := &model.HostControlResult{
		HostType: hostType,
		Action:   action,
		Success:  false,
	}

	switch action {
	case "start", "launch":
		err := p.launchHost(hostType)
		if err != nil {
			result.Message = err.Error()
			return result, err
		}
		result.Success = true
		result.Message = fmt.Sprintf("已成功拉起宿主: %s", hostType)

	case "stop", "terminate":
		err := p.terminateHost(hostType)
		if err != nil {
			result.Message = err.Error()
			return result, err
		}
		result.Success = true
		result.Message = fmt.Sprintf("已成功终止宿主: %s", hostType)

	case "restart":
		_ = p.terminateHost(hostType)
		time.Sleep(400 * time.Millisecond)
		err := p.launchHost(hostType)
		if err != nil {
			result.Message = err.Error()
			return result, err
		}
		p.broadcastManagedEndpointAfterLaunch(hostType)
		result.Success = true
		result.Message = fmt.Sprintf("已成功重启宿主: %s", hostType)

	default:
		return nil, fmt.Errorf("不支持的操作动作: %s", action)
	}

	return result, nil
}

func (p *ProcessManager) launchHost(hostType model.HostType) error {
	var customPath string
	if p.customPaths != nil {
		customPath = p.customPaths[string(hostType)]
	}

	var envArgs []string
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
		if ext, _ := store.ReadExtensionReceipt(); ext != nil && ext.ManagedEndpoint != "" {
			endpoint = ext.ManagedEndpoint
		}
	}
	if endpoint != "" {
		envArgs = []string{"--env", fmt.Sprintf("CLOUD_CODE_URL=%s", endpoint)}
	} else if runtime.GOOS == "darwin" && (hostType == model.HostTypeExtension || hostType == model.HostTypeIDE) {
		// 官方直连模式：显式将 CLOUD_CODE_URL 设为空值覆盖历史残留（1:1 对齐 CMP launchVsCode）
		envArgs = []string{"--env", "CLOUD_CODE_URL="}
	}

	if runtime.GOOS == "darwin" {
		if customPath != "" {
			args := append([]string{"-n"}, envArgs...)
			args = append(args, customPath)
			if err := exec.Command("open", args...).Run(); err == nil {
				return nil
			}
			time.Sleep(300 * time.Millisecond)
			return exec.Command("open", args...).Run()
		}
		var appName string
		switch hostType {
		case model.HostTypeApp:
			appName = "Antigravity"
		case model.HostTypeExtension:
			appName = "Visual Studio Code"
		case model.HostTypeIDE:
			appName = "Antigravity IDE"
		case model.HostTypeCLI:
			return nil // CLI 为命令行工具无需单独 GUI 拉起
		}
		if appName != "" {
			args := append([]string{"-n"}, envArgs...)
			args = append(args, "-a", appName)
			if err := exec.Command("open", args...).Run(); err == nil {
				return nil
			}
			time.Sleep(300 * time.Millisecond)
			return exec.Command("open", args...).Run()
		}
	} else if runtime.GOOS == "windows" {
		if customPath != "" {
			return exec.Command("cmd", "/c", "start", "", customPath).Run()
		}
		// Windows 平台适配
		var exeName string
		switch hostType {
		case model.HostTypeApp:
			exeName = "Antigravity.exe"
		case model.HostTypeExtension:
			exeName = "Code.exe"
		case model.HostTypeIDE:
			exeName = "Antigravity IDE.exe"
		}
		if exeName != "" {
			return exec.Command("cmd", "/c", "start", "", exeName).Run()
		}
	}
	return nil
}

// broadcastManagedEndpointAfterLaunch 在宿主拉起后异步轮询其 language_server 并补发 SetCloudCodeURL（对齐 CMP AppHostManager.restart）。
func (p *ProcessManager) broadcastManagedEndpointAfterLaunch(hostType model.HostType) {
	store := GetDefaultOwnershipStore()
	receipt, _ := store.ReadLaunchReceipt()
	if receipt == nil {
		return
	}
	var endpoint string
	switch hostType {
	case model.HostTypeApp:
		endpoint = receipt.AppEndpoint
	case model.HostTypeIDE:
		endpoint = receipt.IdeEndpoint
	case model.HostTypeExtension:
		if ext, _ := store.ReadExtensionReceipt(); ext != nil {
			endpoint = ext.ManagedEndpoint
		}
	}
	if endpoint == "" {
		return
	}
	idx := strings.LastIndex(endpoint, ":")
	if idx < 0 {
		return
	}
	port, err := strconv.Atoi(strings.TrimRight(endpoint[idx+1:], "/"))
	if err != nil || port <= 0 {
		return
	}
	go func() {
		rpc := NewConnectRPCHandler()
		for i := 0; i < 15; i++ {
			time.Sleep(300 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			count, _ := rpc.BroadcastProxyURLForHost(ctx, port, hostType)
			cancel()
			if count > 0 {
				return
			}
		}
	}()
}

func (p *ProcessManager) terminateHost(hostType model.HostType) error {
	pids := p.findHostPids(hostType)
	if len(pids) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	controller := p.controller
	if controller == nil {
		controller = NewProcessController()
	}

	var lastErr error
	for _, pid := range pids {
		if err := controller.GracefulTerminate(ctx, pid); err != nil {
			if killErr := controller.ForceKillTree(ctx, pid); killErr != nil {
				lastErr = killErr
			}
		}
	}
	return lastErr
}

func (p *ProcessManager) findHostPids(hostType model.HostType) []int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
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
		return nil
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
			continue
		}
		// 同步匹配归属于对应宿主的 language_server 子进程，确保重启时旧 LS 也被彻底回收
		if strings.Contains(cmdLower, "language_server") && matchesCandidateHost(hostType, s.CommandLine) {
			if hostType == model.HostTypeApp && (strings.Contains(cmdLower, "antigravity.app") || strings.Contains(cmdLower, "--app_data_dir antigravity")) {
				pids = append(pids, s.PID)
			} else if hostType == model.HostTypeIDE && (strings.Contains(cmdLower, "antigravity ide") || strings.Contains(cmdLower, "antigravity-ide") || strings.Contains(cmdLower, "antigravity_ide")) {
				pids = append(pids, s.PID)
			}
		}
	}
	return pids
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

	// macOS：主进程可执行文件固定在 Contents/MacOS/Code（或 Insiders / OSS / VSCodium）。
	macMarkers := []string{
		"/contents/macos/code",
		"/contents/macos/code - insiders",
		"/contents/macos/code - oss",
		"/contents/macos/vscodium",
	}
	for _, marker := range macMarkers {
		if strings.HasSuffix(cmdLower, marker) || strings.Contains(cmdLower, marker+" -") {
			return true
		}
	}

	// Windows：主进程为 Code.exe；Helper 是 Code Helper.exe，不会命中。
	if strings.HasSuffix(cmdLower, `\code.exe`) || strings.Contains(cmdLower, `\code.exe `) || strings.Contains(cmdLower, `\code.exe"`) {
		return true
	}

	// Linux：主进程通常是 /usr/share/code/code 或 /usr/bin/code。
	for _, marker := range []string{"/code", "/code-insiders", "/codium"} {
		if strings.HasSuffix(cmdLower, marker) || strings.Contains(cmdLower, marker+" ") {
			return true
		}
	}
	return false
}
