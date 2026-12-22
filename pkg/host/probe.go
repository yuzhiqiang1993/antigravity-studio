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
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ProcessSnapshot 进程快照数据结构
type ProcessSnapshot struct {
	PID         int
	PPID        int
	Executable  string
	CommandLine string
	// Exact /proc executable or argv[0], before command-line boundaries are flattened.
	executablePath       string
	ancestryOwner        model.HostType
	ancestryPossible     uint8
	ancestryKey          string
	ancestryConflict     bool
	startTime            uint64
	startTimeCoarse      bool
	startTimeUnverified  bool
	executableUnverified bool
}

// NewTestProcessSnapshot 构造供跨包单元测试使用的 ProcessSnapshot。
func NewTestProcessSnapshot(pid int, executablePath, commandLine string) ProcessSnapshot {
	return ProcessSnapshot{
		PID:            pid,
		Executable:     executablePath,
		CommandLine:    commandLine,
		executablePath: executablePath,
	}
}

// DiscoverListeningPorts 查询指定 PID 监听的本地 TCP 端口列表。
func DiscoverListeningPorts(ctx context.Context, pid int) ([]int, error) {
	if runtime.GOOS == "linux" {
		if ports, err := discoverListeningPortsProc(ctx, "/proc", pid); err == nil {
			return ports, nil
		}
	}
	return discoverListeningPorts(ctx, runtime.GOOS, pid, runProbeCommand)
}

// IsTrustedComposerOwner 判断进程快照是否属于受信任的宿主语言服务或 App 主进程。
func IsTrustedComposerOwner(hostType model.HostType, p ProcessSnapshot) bool {
	if p.executablePath == "" || p.executableUnverified {
		return false
	}
	return matchesLanguageServerHost(hostType, p) || (hostType == model.HostTypeApp && trustedAppMain(p))
}

// ProcessProbe 跨平台进程探针实现
type processIdentity struct {
	ppid  int
	start uint64
	path  string
}

type ProcessProbe struct {
	runCommand       probeCommandRunner
	darwinTable      func() (map[int]processIdentity, error)
	darwinIdentity   func(int) (processIdentity, error)
	darwinCandidates []string
}

const windowsPowerShellScanTimeout = 8 * time.Second

func (p *ProcessProbe) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if p.runCommand != nil {
		return p.runCommand(ctx, name, args...)
	}
	return runProbeCommand(ctx, name, args...)
}

func (p *ProcessProbe) runWithTimeout(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	if p.runCommand != nil {
		return p.runCommand(ctx, name, args...)
	}
	return runProbeCommandWithTimeout(ctx, timeout, name, args...)
}

func NewProcessProbe() *ProcessProbe {
	return &ProcessProbe{}
}

// ScanProcesses 跨平台枚举操作系统所有运行中的进程
func (p *ProcessProbe) ScanProcesses(ctx context.Context) ([]ProcessSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if runtime.GOOS == "windows" {
		return p.scanProcessesWindows(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, hostProbeCommandTimeout)
	defer cancel()
	switch runtime.GOOS {
	case "darwin":
		return p.scanProcessesDarwin(ctx)
	case "linux":
		return p.scanProcessesLinux(ctx)
	default:
		return p.scanProcessesGeneric(ctx)
	}
}

func cutLeadingIntField(raw []byte) (val int, rest []byte, ok bool) {
	i := 0
	for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t') {
		i++
	}
	if i >= len(raw) {
		return 0, nil, false
	}
	start := i
	neg := false
	if raw[i] == '-' {
		neg = true
		i++
	}
	if i >= len(raw) || raw[i] < '0' || raw[i] > '9' {
		return 0, nil, false
	}
	n := 0
	for i < len(raw) && raw[i] >= '0' && raw[i] <= '9' {
		n = n*10 + int(raw[i]-'0')
		i++
	}
	if i < len(raw) && raw[i] != ' ' && raw[i] != '\t' {
		return 0, nil, false
	}
	if neg {
		n = -n
	}
	return n, raw[i:], start < i
}

func parseDarwinPSLine(rawLine []byte) (pid, ppid int, args string, ok bool) {
	line := bytes.TrimSpace(rawLine)
	if len(line) == 0 {
		return 0, 0, "", false
	}
	pid, rest, ok := cutLeadingIntField(line)
	if !ok || pid <= 0 {
		return 0, 0, "", false
	}
	ppid, rest, ok = cutLeadingIntField(rest)
	if !ok {
		return 0, 0, "", false
	}
	rest = bytes.TrimSpace(rest)
	if len(rest) == 0 {
		return 0, 0, "", false
	}
	return pid, ppid, string(rest), true
}

func (p *ProcessProbe) scanProcessesDarwin(ctx context.Context) ([]ProcessSnapshot, error) {
	table := p.darwinTable
	if table == nil {
		table = darwinProcessTable
	}
	before, _ := table()
	out, err := p.run(ctx, "ps", "-A", "-ww", "-o", "pid=,ppid=,args=")
	if err != nil {
		return nil, fmt.Errorf("ps command failed: %w", err)
	}

	snapshots := make([]ProcessSnapshot, 0, bytes.Count(out, []byte{'\n'}))
	for rem := out; len(rem) > 0; {
		var rawLine []byte
		if idx := bytes.IndexByte(rem, '\n'); idx >= 0 {
			rawLine = rem[:idx]
			rem = rem[idx+1:]
		} else {
			rawLine = rem
			rem = nil
		}
		pid, ppid, args, ok := parseDarwinPSLine(rawLine)
		if !ok {
			continue
		}
		comm := commandExecutable(args)
		snapshots = append(snapshots, ProcessSnapshot{
			PID: pid, PPID: ppid, Executable: comm, CommandLine: args,
			startTimeUnverified: true, executableUnverified: true,
		})
	}
	identity := p.darwinIdentity
	if identity == nil {
		identity = darwinProcessIdentity
	}
	enrichDarwinProcesses(snapshots, before, identity, p.darwinCandidates)
	return snapshots, nil
}

func commandMatchesExecutable(command, executable string) bool {
	if executable == "" {
		return false
	}
	command = strings.TrimSpace(command)
	return commandExecutable(command) == executable || command == executable ||
		strings.HasPrefix(command, executable+" ") || strings.HasPrefix(command, executable+"\t")
}

// Only inspect candidate processes and their ancestors; verify they did not change
// between the kernel table captured before ps and the subsequent path lookup.
func enrichDarwinProcesses(snapshots []ProcessSnapshot, before map[int]processIdentity, lookup func(int) (processIdentity, error), candidates []string) {
	byPID := make(map[int]int, len(snapshots))
	for i, s := range snapshots {
		byPID[s.PID] = i
	}
	selected := make(map[int]bool)
	for _, s := range snapshots {
		if !isLanguageServerProcess(s) && !isAppBundleOrphanHelper(s) {
			if _, ok := ClassifyHost(s); !ok {
				matched := false
				for _, executable := range candidates {
					if commandMatchesExecutable(s.CommandLine, executable) {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
		}
		for pid := s.PID; pid > 1 && !selected[pid]; {
			index, ok := byPID[pid]
			if !ok {
				break
			}
			selected[pid] = true
			pid = snapshots[index].PPID
		}
	}
	for pid := range selected {
		index := byPID[pid]
		s := &snapshots[index]
		previous, ok := before[pid]
		if !ok || previous.start == 0 || previous.ppid != s.PPID {
			continue
		}
		current, err := lookup(pid)
		if err != nil || current.start != previous.start || current.ppid != previous.ppid || current.path == "" {
			continue
		}
		s.startTime, s.startTimeUnverified = current.start, false
		s.executablePath, s.executableUnverified = current.path, false
	}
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
				beforeStat, _ := os.ReadFile(filepath.Join(processDir, "stat"))
				beforePPID, beforeStart := linuxStatIdentity(beforeStat)
				cmdlineBytes, _ := os.ReadFile(filepath.Join(processDir, "cmdline"))
				executable, err := os.Readlink(filepath.Join(processDir, "exe"))
				executableUnverified := err != nil
				if err != nil {
					executable, _, _ = strings.Cut(string(cmdlineBytes), "\x00")
				}
				cmdline := strings.ReplaceAll(string(cmdlineBytes), "\x00", " ")
				cmdline = strings.TrimSpace(cmdline)

				statBytes, _ := os.ReadFile(filepath.Join(processDir, "stat"))
				statStr := string(statBytes)
				comm := ""
				ppid := 0
				var startTime uint64
				if lIdx := strings.Index(statStr, "("); lIdx != -1 {
					if rIdx := strings.LastIndex(statStr, ")"); rIdx != -1 && rIdx > lIdx {
						comm = statStr[lIdx+1 : rIdx]
						rest := strings.Fields(statStr[rIdx+1:])
						if len(rest) >= 2 {
							ppid, _ = strconv.Atoi(rest[1])
						}
						if len(rest) > 19 {
							startTime, _ = strconv.ParseUint(rest[19], 10, 64)
						}
					}
				}
				stable := startTime != 0 && beforeStart == startTime && beforePPID == ppid
				if !stable {
					executableUnverified = true
				}
				if comm == "" && cmdline != "" {
					comm = strings.Fields(cmdline)[0]
				}

				if comm != "" || cmdline != "" {
					snapshots = append(snapshots, ProcessSnapshot{
						PID:                  pid,
						PPID:                 ppid,
						Executable:           comm,
						CommandLine:          cmdline,
						executablePath:       executable,
						startTime:            startTime,
						startTimeCoarse:      true,
						startTimeUnverified:  !stable,
						executableUnverified: executableUnverified,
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

func linuxStatIdentity(data []byte) (int, uint64) {
	end := strings.LastIndexByte(string(data), ')')
	if end < 0 {
		return 0, 0
	}
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) <= 19 {
		return 0, 0
	}
	ppid, _ := strconv.Atoi(fields[1])
	start, _ := strconv.ParseUint(fields[19], 10, 64)
	return ppid, start
}

// CIM exposes creation times at microsecond precision; native FILETIME has 100 ns precision.
func windowsProcessStartTime(nanoseconds int64) uint64 {
	if nanoseconds <= 0 {
		return 0
	}
	return uint64(nanoseconds / int64(time.Microsecond) * int64(time.Microsecond))
}

// scanProcessesWindows 在 Windows 上枚举进程表。
//
// 生产路径走 Win32 API 原生枚举（约 20~40ms）；只有注入 runCommand 的测试、
// 以及原生枚举失败时（旧系统没有命令行信息类、关键产品进程命令行为空等）
// 才回落到 PowerShell + WMI（约 0.85~2.2s）。
func (p *ProcessProbe) scanProcessesWindows(ctx context.Context) ([]ProcessSnapshot, error) {
	if p.runCommand == nil {
		nativeCtx, cancel := context.WithTimeout(ctx, hostProbeCommandTimeout)
		snapshots, err := scanWindowsProcessesNative(nativeCtx)
		cancel()
		if err == nil {
			return snapshots, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	psCtx, psCancel := context.WithTimeout(ctx, windowsPowerShellScanTimeout)
	defer psCancel()
	return p.scanProcessesWindowsPowerShell(psCtx)
}

// scanProcessesWindowsPowerShell 用 Get-CimInstance 拉取全量进程信息。
// 保留它是因为原生枚举并非处处可用，且现有测试都通过 runCommand 注入这份输出。
func (p *ProcessProbe) scanProcessesWindowsPowerShell(ctx context.Context) ([]ProcessSnapshot, error) {
	// 执行 PowerShell 获取完整命令行与父进程 PID（隐式窗口避免前台闪烁）
	psScript := "$ErrorActionPreference = 'Stop'; $ProgressPreference = 'SilentlyContinue'; [Console]::OutputEncoding = [System.Text.UTF8Encoding]::new(); Get-CimInstance Win32_Process | ForEach-Object { $started = if ($_.CreationDate) { $_.CreationDate.ToUniversalTime().ToString('o') } else { '' }; \"$($_.ProcessId)`t$($_.ParentProcessId)`t$($_.Name)`t$started`t$($_.ExecutablePath)`t$($_.CommandLine)\" }"
	out, err := p.runWithTimeout(ctx, windowsPowerShellScanTimeout, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", psScript)
	if err != nil {
		// tasklist 没有路径和命令行，不能据此确认宿主归属或安全终止进程。
		return nil, fmt.Errorf("Windows process command-line discovery failed: %w", err)
	}

	var snapshots []ProcessSnapshot
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 6)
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
		var startTime uint64
		var executablePath string
		if len(parts) >= 4 {
			if started, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(parts[3])); err == nil {
				startTime = windowsProcessStartTime(started.UnixNano())
			}
		}
		if len(parts) >= 5 {
			executablePath = strings.TrimSpace(parts[4])
		}
		if len(parts) >= 6 {
			cmdLine = strings.TrimSpace(parts[5])
		}
		if cmdLine == "" {
			if windowsMissingCommandLineFailsScan(name, executablePath) {
				return nil, fmt.Errorf("Windows process command line unavailable for PID %d", pid)
			}
			// Keep unknown processes as ancestry evidence, not as product identity.
		}
		snapshots = append(snapshots, ProcessSnapshot{
			PID:                  pid,
			PPID:                 ppid,
			Executable:           name,
			CommandLine:          cmdLine,
			startTime:            startTime,
			startTimeUnverified:  startTime == 0,
			executablePath:       executablePath,
			executableUnverified: executablePath == "",
		})
	}
	return snapshots, scanner.Err()
}

// windowsMissingCommandLineFailsScan 判断 Windows 上缺失命令行的存活进程是否使扫描不完整。
//
// 权限受限（如提权运行）时 VS Code 主进程会同时缺失 ExecutablePath 与 CommandLine；
// ClassifyHost 按严格路径规则不认归属，但扫描已丢失关键证据，不能按完整进程表放行。
// 若已明确读到非 VS Code 安装目录路径（executablePath != ""），则不因同名进程阻塞扫描。
func windowsMissingCommandLineFailsScan(name, executablePath string) bool {
	s := ProcessSnapshot{Executable: name, executablePath: executablePath}
	if isLanguageServerProcess(s) {
		return false
	}
	if host, ok := ClassifyHost(s); ok && host != model.HostTypeExtension {
		return true
	}
	return executablePath == "" && isWindowsVSCodeExecutableName(strings.ToLower(strings.TrimSpace(name)))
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
					PID:                 pid,
					PPID:                ppid,
					Executable:          fields[7],
					CommandLine:         args,
					startTimeUnverified: true,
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
		if isThirdPartyAntigravityACP(exec, s.CommandLine) {
			return "", false
		}
		return model.HostTypeApp, true

	}

	// 运行态与进程控制共用主进程判定，不能将 Codex、CodeSigningHelper
	// 或安装在含 code 路径下的无关程序算作 VS Code。
	if isVsCodeMainProcess(s) {
		return model.HostTypeVSCode, true
	}

	return "", false
}
