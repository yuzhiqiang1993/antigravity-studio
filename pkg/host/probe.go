package host

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 常量定义：扩展宿主类型别名
const (
	HostTypeWindsurf = model.HostTypeWindsurf
	HostTypeTrae     = model.HostTypeTrae
)

// ProcessSnapshot 进程快照数据结构
type ProcessSnapshot struct {
	PID         int
	PPID        int
	Executable  string
	CommandLine string
}

// HostInspector 宿主探测核心接口（对齐 Backend Spec 6.1.4 契约）
type HostInspector interface {
	DetectHosts(ctx context.Context) ([]model.HostInfo, error)
	IsHostAlive(ctx context.Context, hostType model.HostType) bool
}

// ProcessProbe 跨平台进程探针实现
type ProcessProbe struct{}

func NewProcessProbe() *ProcessProbe {
	return &ProcessProbe{}
}

// ScanProcesses 跨平台枚举操作系统所有运行中的进程
func (p *ProcessProbe) ScanProcesses(ctx context.Context) ([]ProcessSnapshot, error) {
	switch runtime.GOOS {
	case "darwin":
		return p.scanProcessesDarwin(ctx)
	case "linux":
		return p.scanProcessesLinux(ctx)
	case "windows":
		return p.scanProcessesWindows(ctx)
	default:
		return p.scanProcessesGeneric(ctx)
	}
}

func (p *ProcessProbe) scanProcessesDarwin(ctx context.Context) ([]ProcessSnapshot, error) {
	cmd := exec.CommandContext(ctx, "ps", "-A", "-ww", "-o", "pid=,ppid=,comm=,args=")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ps command failed: %w", err)
	}

	var snapshots []ProcessSnapshot
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil || pid <= 0 {
			continue
		}
		comm := fields[2]
		args := line
		// 截取 args 起始位置
		if idx := strings.Index(line, comm); idx != -1 {
			args = strings.TrimSpace(line[idx:])
		}
		snapshots = append(snapshots, ProcessSnapshot{
			PID:         pid,
			PPID:        ppid,
			Executable:  comm,
			CommandLine: args,
		})
	}
	return snapshots, nil
}

func (p *ProcessProbe) scanProcessesLinux(ctx context.Context) ([]ProcessSnapshot, error) {
	// 优先读取 /proc 伪文件系统，极低开销纯 Go 实现
	procDir, err := os.Open("/proc")
	if err == nil {
		defer procDir.Close()
		entries, err := procDir.Readdirnames(-1)
		if err == nil {
			var snapshots []ProcessSnapshot
			for _, name := range entries {
				pid, err := strconv.Atoi(name)
				if err != nil || pid <= 0 {
					continue
				}
				cmdlineBytes, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
				cmdline := strings.ReplaceAll(string(cmdlineBytes), "\x00", " ")
				cmdline = strings.TrimSpace(cmdline)

				statBytes, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
				statStr := string(statBytes)
				comm := ""
				ppid := 0
				if lIdx := strings.Index(statStr, "("); lIdx != -1 {
					if rIdx := strings.LastIndex(statStr, ")"); rIdx != -1 && rIdx > lIdx {
						comm = statStr[lIdx+1 : rIdx]
						rest := strings.Fields(statStr[rIdx+1:])
						if len(rest) >= 2 {
							ppid, _ = strconv.Atoi(rest[1])
						}
					}
				}
				if comm == "" && cmdline != "" {
					comm = strings.Fields(cmdline)[0]
				}

				if comm != "" || cmdline != "" {
					snapshots = append(snapshots, ProcessSnapshot{
						PID:         pid,
						PPID:        ppid,
						Executable:  comm,
						CommandLine: cmdline,
					})
				}
			}
			if len(snapshots) > 0 {
				return snapshots, nil
			}
		}
	}

	// 回退机制：ps
	return p.scanProcessesGeneric(ctx)
}

func (p *ProcessProbe) scanProcessesWindows(ctx context.Context) ([]ProcessSnapshot, error) {
	// 执行 PowerShell 获取完整命令行与父进程 PID
	psScript := "$ProgressPreference = 'SilentlyContinue'; Get-CimInstance Win32_Process | ForEach-Object { \"$($_.ProcessId)`t$($_.ParentProcessId)`t$($_.Name)`t$($_.CommandLine)\" }"
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psScript)
	out, err := cmd.Output()
	if err != nil {
		// 回退到 tasklist
		return p.scanProcessesWindowsTasklist(ctx)
	}

	var snapshots []ProcessSnapshot
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		ppid, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err1 != nil || pid <= 0 {
			continue
		}
		name := strings.TrimSpace(parts[2])
		cmdLine := ""
		if len(parts) >= 4 {
			cmdLine = strings.TrimSpace(parts[3])
		}
		if cmdLine == "" {
			cmdLine = name
		}
		snapshots = append(snapshots, ProcessSnapshot{
			PID:         pid,
			PPID:        ppid,
			Executable:  name,
			CommandLine: cmdLine,
		})
	}
	return snapshots, nil
}

func (p *ProcessProbe) scanProcessesWindowsTasklist(ctx context.Context) ([]ProcessSnapshot, error) {
	cmd := exec.CommandContext(ctx, "tasklist", "/FO", "CSV", "/NH")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("tasklist failed: %w", err)
	}
	var snapshots []ProcessSnapshot
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\",\"")
		if len(cols) >= 2 {
			imageName := strings.Trim(cols[0], "\"")
			pidStr := strings.Trim(cols[1], "\"")
			pid, err := strconv.Atoi(pidStr)
			if err == nil && pid > 0 {
				snapshots = append(snapshots, ProcessSnapshot{
					PID:         pid,
					Executable:  imageName,
					CommandLine: imageName,
				})
			}
		}
	}
	return snapshots, nil
}

func (p *ProcessProbe) scanProcessesGeneric(ctx context.Context) ([]ProcessSnapshot, error) {
	cmd := exec.CommandContext(ctx, "ps", "-ef")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ps -ef failed: %w", err)
	}
	var snapshots []ProcessSnapshot
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		fields := strings.Fields(line)
		if len(fields) >= 8 {
			pid, err1 := strconv.Atoi(fields[1])
			ppid, err2 := strconv.Atoi(fields[2])
			if err1 == nil && err2 == nil && pid > 0 {
				args := strings.Join(fields[7:], " ")
				snapshots = append(snapshots, ProcessSnapshot{
					PID:         pid,
					PPID:        ppid,
					Executable:  fields[7],
					CommandLine: args,
				})
			}
		}
	}
	return snapshots, nil
}

// ClassifyHost 根据进程信息判定宿主类型
func ClassifyHost(s ProcessSnapshot) (model.HostType, bool) {
	cmd := strings.ToLower(s.CommandLine)
	exec := strings.ToLower(s.Executable)

	// 1. Extension LSP (language_server 或 agy 后台)
	isLs := (strings.Contains(cmd, "language_server") && strings.Contains(cmd, "--csrf_token")) ||
		(strings.Contains(cmd, "agy") && (strings.Contains(cmd, "--hub") || strings.Contains(cmd, "--app_data_dir")))
	if isLs {
		return model.HostTypeExtension, true
	}

	// 2. Windsurf (Codeium AI IDE)
	if strings.Contains(cmd, "windsurf") || strings.Contains(exec, "windsurf") {
		return HostTypeWindsurf, true
	}

	// 3. Trae (ByteDance AI IDE)
	if strings.Contains(cmd, "trae") || strings.Contains(exec, "trae") {
		return HostTypeTrae, true
	}

	// 4. Cursor
	if strings.Contains(cmd, "cursor") || strings.Contains(exec, "cursor") {
		return model.HostTypeCursor, true
	}

	// 5. Antigravity IDE (排除 Studio)
	if (strings.Contains(cmd, "antigravity ide") || strings.Contains(cmd, "antigravity-ide") || strings.Contains(exec, "antigravity ide") || strings.Contains(exec, "antigravity-ide")) &&
		!strings.Contains(cmd, "studio") {
		return model.HostTypeIDE, true
	}

	// 6. VS Code
	if strings.Contains(exec, "code") || strings.Contains(cmd, "visual studio code") || strings.Contains(cmd, "vscode") || strings.Contains(exec, "vscodium") {
		return model.HostTypeVSCode, true
	}

	// 7. CLI (agy)
	if (exec == "agy" || exec == "agy.exe" || strings.HasSuffix(exec, "/agy") || strings.HasSuffix(exec, "\\agy.exe")) &&
		!strings.Contains(cmd, "antigravity ide") && !strings.Contains(cmd, "studio") {
		return model.HostTypeCLI, true
	}

	// 8. Antigravity App (桌面配套应用)
	if (strings.Contains(cmd, "antigravity.app") || strings.Contains(exec, "antigravity") || strings.Contains(cmd, "antigravity app")) &&
		!strings.Contains(cmd, "antigravity ide") && !strings.Contains(cmd, "studio") && !strings.Contains(cmd, "cockpit") {
		return model.HostTypeApp, true
	}

	return "", false
}

// DetectHosts 实现 HostInspector 契约
func (p *ProcessProbe) DetectHosts(ctx context.Context) ([]model.HostInfo, error) {
	snapshots, err := p.ScanProcesses(ctx)
	if err != nil {
		return nil, err
	}

	var results []model.HostInfo
	myPid := os.Getpid()

	for _, s := range snapshots {
		if s.PID == myPid {
			continue
		}
		if hostType, ok := ClassifyHost(s); ok {
			results = append(results, model.HostInfo{
				Type:        hostType,
				PID:         s.PID,
				Executable:  s.Executable,
				CommandLine: s.CommandLine,
				IsAlive:     true,
			})
		}
	}
	return results, nil
}

// IsHostAlive 实现 HostInspector 契约
func (p *ProcessProbe) IsHostAlive(ctx context.Context, hostType model.HostType) bool {
	hosts, err := p.DetectHosts(ctx)
	if err != nil {
		return false
	}
	for _, h := range hosts {
		if h.Type == hostType {
			return true
		}
	}
	return false
}

// CheckHostInstallPath 检查宿主安装路径与版本
func CheckHostInstallPath(hostType model.HostType) (bool, string, string) {
	home, _ := os.UserHomeDir()
	var candidates []string

	switch hostType {
	case HostTypeWindsurf:
		if runtime.GOOS == "darwin" {
			candidates = []string{
				"/Applications/Windsurf.app",
				filepath.Join(home, "Applications/Windsurf.app"),
			}
		} else if runtime.GOOS == "windows" {
			localApp := os.Getenv("LOCALAPPDATA")
			candidates = []string{
				filepath.Join(localApp, "Programs/windsurf/Windsurf.exe"),
			}
		} else {
			candidates = []string{"/usr/bin/windsurf", "/usr/local/bin/windsurf"}
		}
	case HostTypeTrae:
		if runtime.GOOS == "darwin" {
			candidates = []string{
				"/Applications/Trae.app",
				filepath.Join(home, "Applications/Trae.app"),
			}
		} else if runtime.GOOS == "windows" {
			localApp := os.Getenv("LOCALAPPDATA")
			candidates = []string{
				filepath.Join(localApp, "Programs/Trae/Trae.exe"),
			}
		} else {
			candidates = []string{"/usr/bin/trae", "/usr/local/bin/trae"}
		}
	}

	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil {
			if fi.IsDir() || !fi.IsDir() {
				ver := readMacAppVersion(c)
				return true, c, ver
			}
		}
	}
	return false, "", ""
}
