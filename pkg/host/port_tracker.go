package host

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	portCacheTTL = 120 * time.Second
	pidCacheTTL  = 300 * time.Second
)

type hostPortInfo struct {
	clientName string
	pid        string
	timestamp  time.Time
}

// PortHostTracker 本地 TCP 端口与发起端真实进程反查追踪器（1:1 对齐 CMP PortHostTracker.kt）
type PortHostTracker struct {
	mu           sync.RWMutex
	portCache    map[int]hostPortInfo
	pidInfoCache map[string]struct {
		clientName string
		timestamp  time.Time
	}
}

var defaultPortHostTracker = &PortHostTracker{
	portCache: make(map[int]hostPortInfo),
	pidInfoCache: make(map[string]struct {
		clientName string
		timestamp  time.Time
	}),
}

func GetDefaultPortHostTracker() *PortHostTracker {
	return defaultPortHostTracker
}

// ResolveClient 根据客户端发起连接的 Socket 临时端口反查所属真实宿主
func (t *PortHostTracker) ResolveClient(remotePort int, proxyPort int) string {
	if remotePort <= 0 {
		return ""
	}

	now := time.Now()

	// 1. 优先内存快查询（0ms）
	t.mu.RLock()
	if info, ok := t.portCache[remotePort]; ok && now.Sub(info.timestamp) < portCacheTTL {
		t.mu.RUnlock()
		return info.clientName
	}
	t.mu.RUnlock()

	// 2. 查操作系统连接表反查发起进程
	clientName, pid := t.scanPortOwner(remotePort, proxyPort)
	if clientName != "" {
		t.mu.Lock()
		t.portCache[remotePort] = hostPortInfo{
			clientName: clientName,
			pid:        pid,
			timestamp:  now,
		}
		t.mu.Unlock()
		return clientName
	}

	return ""
}

func (t *PortHostTracker) scanPortOwner(remotePort, proxyPort int) (string, string) {
	selfPID := strconv.Itoa(os.Getpid())

	switch runtime.GOOS {
	case "darwin", "linux":
		// lsof -iTCP:<proxyPort> -sTCP:ESTABLISHED -n -P
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, "lsof", fmt.Sprintf("-iTCP:%d", proxyPort), "-sTCP:ESTABLISHED", "-n", "-P")
		out, err := cmd.Output()
		if err != nil {
			return "", ""
		}

		return parseLsofPortOwner(string(out), remotePort, selfPID, t.classifyPID)

	case "windows":
		// Windows 通过 netstat -ano
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, "netstat", "-ano", "-p", "tcp")
		out, err := cmd.Output()
		if err != nil {
			return "", ""
		}

		return parseNetstatPortOwner(string(out), remotePort, selfPID, t.classifyPID)
	}

	return "", ""
}

// parseLsofPortOwner 从 lsof 输出中提取发起端（localPort == remotePort）的真实客户端进程。
// lsof -iTCP:<proxyPort> 会同时列出网关自身（:<proxyPort>-><peer>:<remotePort>）与客户端（:<remotePort>-><peer>:<proxyPort>），
// 必须只匹配客户端侧并跳过网关自身进程，避免首行命中有网关自身 PID 而提前返回空。
func parseLsofPortOwner(out string, remotePort int, selfPID string, classify func(string) string) (string, string) {
	if remotePort <= 0 || out == "" {
		return "", ""
	}
	clientPortToken := fmt.Sprintf(":%d->", remotePort)
	fallbackPortToken := fmt.Sprintf(":%d", remotePort)

	for _, matchToken := range []string{clientPortToken, fallbackPortToken} {
		for _, line := range strings.Split(out, "\n") {
			if !strings.Contains(line, matchToken) {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			pid := fields[1]
			if pid == "" || pid == "PID" || pid == selfPID {
				continue
			}
			if client := classify(pid); client != "" {
				return client, pid
			}
		}
	}
	return "", ""
}

// parseNetstatPortOwner 从 Windows netstat -ano 输出中提取 Local Address 端口为 remotePort 的发起端进程。
func parseNetstatPortOwner(out string, remotePort int, selfPID string, classify func(string) string) (string, string) {
	if remotePort <= 0 || out == "" {
		return "", ""
	}
	portSuffix := fmt.Sprintf(":%d", remotePort)
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, portSuffix) || !strings.Contains(line, "ESTABLISHED") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		// fields[1] 为 Local Address，fields[2] 为 Foreign Address；客户端行的 Local Address 以 :<remotePort> 结尾
		if !strings.HasSuffix(fields[1], portSuffix) {
			continue
		}
		pid := fields[len(fields)-1]
		if pid == "" || pid == "0" || pid == selfPID {
			continue
		}
		if client := classify(pid); client != "" {
			return client, pid
		}
	}
	return "", ""
}

func (t *PortHostTracker) classifyPID(pid string) string {
	if pid == "" || pid == "0" {
		return ""
	}

	now := time.Now()
	t.mu.RLock()
	if info, ok := t.pidInfoCache[pid]; ok && now.Sub(info.timestamp) < pidCacheTTL {
		t.mu.RUnlock()
		return info.clientName
	}
	t.mu.RUnlock()

	// 查命令行
	fullCmd := ""
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
		defer cancel()
		out, _ := exec.CommandContext(ctx, "ps", "-p", pid, "-o", "command=").Output()
		fullCmd = strings.TrimSpace(string(out))
	} else if runtime.GOOS == "windows" {
		ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
		defer cancel()
		out, _ := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command",
			fmt.Sprintf("(Get-Process -Id %s).Path", pid)).Output()
		fullCmd = strings.TrimSpace(string(out))
	}

	client := ClassifyProcessCommand(fullCmd)
	if client != "" {
		t.mu.Lock()
		t.pidInfoCache[pid] = struct {
			clientName string
			timestamp  time.Time
		}{
			clientName: client,
			timestamp:  now,
		}
		t.mu.Unlock()
	}
	return client
}

// ClassifyProcessCommand 核心特征匹配器：基于进程启动命令行与路径判定宿主身份（1:1 对齐 CMP PortHostTracker.classifyProcess）
func ClassifyProcessCommand(commandLine string) string {
	trimmed := strings.TrimSpace(commandLine)
	if trimmed == "" {
		return ""
	}
	snapshot := ProcessSnapshot{CommandLine: trimmed}
	if isStudioProcess(processExecutable(snapshot)) {
		return ""
	}
	if hostType, ok := languageServerHost(snapshot); ok {
		switch hostType {
		case model.HostTypeExtension, model.HostTypeVSCode:
			return "VS Code"
		case model.HostTypeIDE:
			return "Antigravity IDE"
		case model.HostTypeApp:
			return "Antigravity App"
		case model.HostTypeCLI:
			return "Antigravity CLI"
		}
	}

	lowerCmd := strings.ToLower(trimmed)

	switch {
	// 1. VS Code 扩展 (带有 --hub / --hub-port、google.google-antigravity，或运行在 Code 进程树下)
	case hasCommandFlag(lowerCmd, "--hub") ||
		hasCommandFlag(lowerCmd, "--hub-port") ||
		strings.Contains(lowerCmd, "--hub-port") ||
		strings.Contains(lowerCmd, "google.google-antigravity") ||
		strings.Contains(lowerCmd, "code.exe") ||
		strings.Contains(lowerCmd, "code helper") ||
		strings.Contains(lowerCmd, "visual studio code"):
		return "VS Code"

	// 2. Antigravity IDE (魔改版独立 IDE)
	case strings.Contains(lowerCmd, "antigravity ide") ||
		strings.Contains(lowerCmd, "antigravity-ide") ||
		strings.Contains(lowerCmd, "--app_data_dir antigravity-ide") ||
		strings.Contains(lowerCmd, "--subclient_type ide"):
		return "Antigravity IDE"

	// 3. Antigravity App (独立桌面端)
	case strings.Contains(lowerCmd, "antigravity.app") ||
		strings.Contains(lowerCmd, "antigravity app") ||
		strings.HasSuffix(lowerCmd, "antigravity.exe"):
		return "Antigravity App"

	// 4. JetBrains
	case strings.Contains(lowerCmd, "intellij") ||
		strings.Contains(lowerCmd, "idea") ||
		strings.Contains(lowerCmd, "pycharm") ||
		strings.Contains(lowerCmd, "webstorm"):
		return "JetBrains"

	// 5. Zed
	case strings.Contains(lowerCmd, "zed"):
		return "Zed"

	// 6. Xcode
	case strings.Contains(lowerCmd, "xcode"):
		return "Xcode"

	// 7. CLI
	case strings.Contains(lowerCmd, "/bin/agy") || strings.HasSuffix(lowerCmd, "agy.exe") || strings.HasSuffix(lowerCmd, "agy"):
		return "Antigravity CLI"

	// 8. 官方 language_server 默认保底
	case strings.Contains(lowerCmd, "language_server"):
		return "Antigravity App"

	default:
		return ""
	}
}
