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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// PortHostTracker 本地 TCP 端口与发起端真实进程反查追踪器。
type PortHostTracker struct {
	scanProcesses func(context.Context) ([]ProcessSnapshot, error)
	verifyProcess func(int) (processIdentity, error)
	mu            sync.Mutex
	pidCache      map[int]portProcessCache
}

type portProcessCache struct {
	client  string
	chain   []ProcessSnapshot
	expires time.Time
}

var defaultPortHostTracker = NewPortHostTracker()

// NewPortHostTracker 创建独立的本地 TCP 端口反查追踪器。
func NewPortHostTracker() *PortHostTracker {
	return &PortHostTracker{}
}

func GetDefaultPortHostTracker() *PortHostTracker {
	return defaultPortHostTracker
}

// ResolveClient 根据客户端发起连接的 Socket 临时端口反查所属真实宿主
func (t *PortHostTracker) ResolveClient(remotePort int, proxyPort int) string {
	if remotePort <= 0 {
		return ""
	}

	// 临时端口和 PID 都会复用，不能仅按数字缓存宿主归属。
	clientName, _ := t.scanPortOwner(remotePort, proxyPort)
	return clientName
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
		network.HideCommandWindow(cmd)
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
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, clientPortToken) {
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
	id, err := strconv.Atoi(pid)
	if err != nil || id <= 0 {
		return ""
	}
	now := time.Now()
	t.mu.Lock()
	entry, cached := t.pidCache[id]
	t.mu.Unlock()
	if cached && now.Before(entry.expires) && t.validateProcessChain(entry.chain) {
		return entry.client
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	scan := t.scanProcesses
	if scan == nil {
		scan = NewProcessProbe().ScanProcesses
	}
	snapshots, err := scan(ctx)
	if err != nil {
		return ""
	}
	resolved := resolveProcessAncestry(snapshots)
	for _, snapshot := range resolved {
		if snapshot.PID != id {
			continue
		}
		client := classifyProcessSnapshot(snapshot)
		chain := cacheableProcessChain(id, snapshots)
		if client != "" && len(chain) > 0 {
			if !t.validateProcessChain(chain) {
				return ""
			}
			t.mu.Lock()
			if t.pidCache == nil {
				t.pidCache = make(map[int]portProcessCache)
			}
			if len(t.pidCache) >= 256 {
				for key, value := range t.pidCache {
					if !now.Before(value.expires) {
						delete(t.pidCache, key)
					}
				}
			}
			if len(t.pidCache) < 256 {
				t.pidCache[id] = portProcessCache{client: client, chain: chain, expires: now.Add(30 * time.Second)}
			}
			t.mu.Unlock()
		}
		return client
	}
	return ""
}

func cacheableProcessChain(pid int, snapshots []ProcessSnapshot) []ProcessSnapshot {
	byPID := make(map[int]ProcessSnapshot, len(snapshots))
	duplicates := make(map[int]bool)
	for _, s := range snapshots {
		if _, ok := byPID[s.PID]; ok {
			duplicates[s.PID] = true
		}
		byPID[s.PID] = s
	}
	seen := make(map[int]bool)
	var chain []ProcessSnapshot
	ownerFound := false
	for pid > 1 {
		s, ok := byPID[pid]
		if !ok {
			if ownerFound {
				return append(chain, ProcessSnapshot{PID: pid})
			}
			return nil
		}
		if duplicates[pid] || seen[pid] || s.startTime == 0 || s.startTimeUnverified || s.executableUnverified || s.executablePath == "" {
			return nil
		}
		seen[pid] = true
		ownerFound = ownerFound || trustedEditorMain(s) != ""
		chain = append(chain, ProcessSnapshot{PID: s.PID, PPID: s.PPID, startTime: s.startTime, executablePath: s.executablePath})
		if len(chain) > 64 {
			return nil
		}
		if s.PPID <= 0 {
			if ownerFound {
				return chain
			}
			return nil
		}
		pid = s.PPID
	}
	return chain
}

func (t *PortHostTracker) validateProcessChain(chain []ProcessSnapshot) bool {
	verify := t.verifyProcess
	if verify == nil {
		verify = trackerProcessIdentity
	}
	for _, s := range chain {
		identity, err := verify(s.PID)
		if s.startTime == 0 && s.executablePath == "" {
			// If the previously absent ancestor becomes visible, rescan it for conflicts.
			if err == nil {
				return false
			}
			continue
		}
		if err != nil || identity.ppid != s.PPID || identity.start != s.startTime {
			return false
		}
		if runtime.GOOS == "windows" {
			if !strings.EqualFold(identity.path, s.executablePath) {
				return false
			}
		} else if identity.path != s.executablePath {
			return false
		}
	}
	return len(chain) > 0
}

// ClassifyProcessCommand cannot infer ownership from a command without its parent chain.
func ClassifyProcessCommand(commandLine string) string {
	return classifyProcessSnapshot(ProcessSnapshot{CommandLine: strings.TrimSpace(commandLine)})
}

func classifyProcessSnapshot(snapshot ProcessSnapshot) string {
	if hostType, ok := ClassifyHost(snapshot); ok {
		switch hostType {
		case model.HostTypeExtension:
			return "VS Code"
		case model.HostTypeVSCode:
			if trustedEditorMain(snapshot) == model.HostTypeExtension {
				return "VS Code"
			}
		case model.HostTypeIDE:
			if isLanguageServerProcess(snapshot) || trustedEditorMain(snapshot) == model.HostTypeIDE {
				return "Antigravity IDE"
			}
		case model.HostTypeApp:
			return "Antigravity App"
		case model.HostTypeCLI:
			return "Antigravity CLI"
		}
	}
	return ""
}
