package host

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"

	"path"

	"runtime"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ProcessSnapshot 进程快照数据结构
type ProcessSnapshot struct {
	PID         int
	PPID        int
	Executable  string
	CommandLine string
	// Exact /proc executable or argv[0], before command-line boundaries are flattened.
	executablePath string
}

// ProcessProbe 跨平台进程探针实现
type ProcessProbe struct {
	runCommand probeCommandRunner
}

func (p *ProcessProbe) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if p.runCommand != nil {
		return p.runCommand(ctx, name, args...)
	}
	return runProbeCommand(ctx, name, args...)
}

func NewProcessProbe() *ProcessProbe {
	return &ProcessProbe{}
}

// ScanProcesses 跨平台枚举操作系统所有运行中的进程
func (p *ProcessProbe) ScanProcesses(ctx context.Context) ([]ProcessSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, hostProbeCommandTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
	out, err := p.run(ctx, "ps", "-A", "-ww", "-o", "pid=,ppid=,args=")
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
		args := strings.TrimSpace(line[len(fields[0]):])
		args = strings.TrimSpace(args[len(fields[1]):])
		comm := commandExecutable(args)
		snapshots = append(snapshots, ProcessSnapshot{
			PID:         pid,
			PPID:        ppid,
			Executable:  comm,
			CommandLine: args,
		})
	}
	return snapshots, scanner.Err()
}

func (p *ProcessProbe) scanProcessesLinux(ctx context.Context) ([]ProcessSnapshot, error) {
	return p.scanProcessesLinuxAt(ctx, "/proc")
}

func (p *ProcessProbe) scanProcessesLinuxAt(ctx context.Context, procRoot string) ([]ProcessSnapshot, error) {
	// 优先读取 /proc 伪文件系统，极低开销纯 Go 实现
	procDir, err := os.Open(procRoot)
	if err == nil {
		defer procDir.Close()
		entries, err := procDir.Readdirnames(-1)
		if err == nil {
			var snapshots []ProcessSnapshot
			for _, name := range entries {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				pid, err := strconv.Atoi(name)
				if err != nil || pid <= 0 {
					continue
				}
				processDir := filepath.Join(procRoot, name)
				cmdlineBytes, _ := os.ReadFile(filepath.Join(processDir, "cmdline"))
				executable, err := os.Readlink(filepath.Join(processDir, "exe"))
				if err != nil {
					executable, _, _ = strings.Cut(string(cmdlineBytes), "\x00")
				}
				cmdline := strings.ReplaceAll(string(cmdlineBytes), "\x00", " ")
				cmdline = strings.TrimSpace(cmdline)

				statBytes, _ := os.ReadFile(filepath.Join(processDir, "stat"))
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
						PID:            pid,
						PPID:           ppid,
						Executable:     comm,
						CommandLine:    cmdline,
						executablePath: executable,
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
	psScript := "$ErrorActionPreference = 'Stop'; $ProgressPreference = 'SilentlyContinue'; [Console]::OutputEncoding = [System.Text.UTF8Encoding]::new(); Get-CimInstance Win32_Process | ForEach-Object { \"$($_.ProcessId)`t$($_.ParentProcessId)`t$($_.Name)`t$($_.CommandLine)\" }"
	out, err := p.run(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psScript)
	if err != nil {
		// tasklist 没有路径和命令行，不能据此确认宿主归属或安全终止进程。
		return nil, fmt.Errorf("Windows process command-line discovery failed: %w", err)
	}

	var snapshots []ProcessSnapshot
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 4)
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
			// CIM 对其他用户/权限受限进程可能省略命令行，不能用裸名称冒充归属证据。
			lowerName := strings.ToLower(name)
			if strings.Contains(lowerName, "antigravity") || strings.HasPrefix(lowerName, "language_server") || lowerName == "agy.exe" || isVsCodeMainProcess(ProcessSnapshot{Executable: name}) {
				return nil, fmt.Errorf("Windows process command line unavailable for PID %d", pid)
			}
			continue
		}
		snapshots = append(snapshots, ProcessSnapshot{
			PID:         pid,
			PPID:        ppid,
			Executable:  name,
			CommandLine: cmdLine,
		})
	}
	return snapshots, scanner.Err()
}

func (p *ProcessProbe) scanProcessesWindowsTasklist(ctx context.Context) ([]ProcessSnapshot, error) {
	out, err := p.run(ctx, "tasklist", "/FO", "CSV", "/NH")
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
	return snapshots, scanner.Err()
}

func (p *ProcessProbe) scanProcessesGeneric(ctx context.Context) ([]ProcessSnapshot, error) {
	out, err := p.run(ctx, "ps", "-ef")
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
	return snapshots, scanner.Err()
}

// ClassifyHost 根据进程信息判定宿主类型
func ClassifyHost(s ProcessSnapshot) (model.HostType, bool) {
	exec := processExecutable(s)
	if isStudioProcess(exec) {
		return "", false
	}
	// LS 不再落入通用产品名兜底；所有使用方共享同一归属规则。
	if isLanguageServerProcess(s) {
		return languageServerHost(s)
	}
	name := path.Base(exec)
	if name == "agy" || name == "agy.exe" {
		return model.HostTypeCLI, true
	}

	product := strings.TrimSuffix(strings.TrimSuffix(name, ".exe"), ".app")
	// Electron 本身不标识产品，只有应用包的主程序位置才能提供归属。
	if product == "electron" && path.Base(path.Dir(exec)) == "macos" && path.Base(path.Dir(path.Dir(exec))) == "contents" {
		product = strings.TrimSuffix(path.Base(path.Dir(path.Dir(path.Dir(exec)))), ".app")
	}
	switch product {
	case "antigravity ide", "antigravity-ide", "antigravity_ide":
		return model.HostTypeIDE, true
	case "antigravity", "antigravity app":
		return model.HostTypeApp, true

	}

	// 运行态与进程控制共用主进程判定，不能将 Codex、CodeSigningHelper
	// 或安装在含 code 路径下的无关程序算作 VS Code。
	if isVsCodeMainProcess(s) {
		return model.HostTypeVSCode, true
	}

	return "", false
}

// DetectHosts 按进程特征归类出运行中的宿主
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
