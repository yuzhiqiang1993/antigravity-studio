package host

import (
	"context"
	"fmt"

	"net"
	"net/netip"
	"os"

	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// PortHostTracker 本地 TCP 端口与发起端真实进程反查追踪器。
type PortHostTracker struct {
	runCommand    probeCommandRunner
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

// ResolveClient 按端口推断展示来源；其进程分类不能用于选择凭据。
func (t *PortHostTracker) ResolveClient(remotePort int, proxyPort int) string {
	if remotePort <= 0 || proxyPort <= 0 {
		return ""
	}
	// 临时端口和 PID 都会复用，不能仅按数字缓存宿主归属。
	clientName, _ := t.scanPortOwner(netip.Addr{}, remotePort, netip.Addr{}, proxyPort, t.classifyPID)
	return clientName
}

// ResolveConnClient 按完整连接和经系统核实的安装身份反查凭据宿主。
func (t *PortHostTracker) ResolveConnClient(remoteAddr, localAddr string) string {
	return t.ResolveConnClientWithPaths(remoteAddr, localAddr, nil)
}

// ResolveConnClientWithPaths 额外接受本次请求的宿主安装配置，不沿用旧配置的授权结果。
func (t *PortHostTracker) ResolveConnClientWithPaths(remoteAddr, localAddr string, customPaths map[string]string) string {
	remoteIP, remotePort, ok := parseHostPortAddr(remoteAddr)
	if !ok || !remoteIP.IsLoopback() || remotePort <= 0 {
		return ""
	}
	localIP, localPort, ok := parseHostPortAddr(localAddr)
	if !ok || !localIP.IsLoopback() || localPort <= 0 {
		return ""
	}
	clientName, _ := t.scanPortOwner(remoteIP, remotePort, localIP, localPort, func(pid string) string {
		configured, candidates := configuredHostExecutables(customPaths)
		return t.resolvePID(pid, true, configured, candidates)
	})
	return clientName
}

func (t *PortHostTracker) scanPortOwner(remoteIP netip.Addr, remotePort int, localIP netip.Addr, proxyPort int, classify func(string) string) (string, string) {
	if remotePort <= 0 || proxyPort <= 0 {
		return "", ""
	}
	selfPID := strconv.Itoa(os.Getpid())
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	run := t.runCommand
	if run == nil {
		run = runProbeCommand
	}
	switch runtime.GOOS {
	case "linux":
		if t.runCommand == nil {
			if client, pid, err := scanPortOwnerProc(ctx, "/proc", remoteIP, remotePort, localIP, proxyPort, selfPID, classify); err == nil {
				return client, pid
			}
		}
		out, err := run(ctx, "lsof", fmt.Sprintf("-iTCP:%d", proxyPort), "-sTCP:ESTABLISHED", "-n", "-P")
		if err != nil {
			return "", ""
		}

		return parseLsofConnOwner(string(out), remoteIP, remotePort, localIP, proxyPort, selfPID, classify)

	case "darwin":
		out, err := run(ctx, "lsof", fmt.Sprintf("-iTCP:%d", proxyPort), "-sTCP:ESTABLISHED", "-n", "-P")
		if err != nil {
			return "", ""
		}

		return parseLsofConnOwner(string(out), remoteIP, remotePort, localIP, proxyPort, selfPID, classify)

	case "windows":
		out, err := run(ctx, "netstat.exe", "-ano", "-p", "tcp")
		if err != nil {
			return "", ""
		}

		return parseNetstatConnOwner(string(out), remoteIP, remotePort, localIP, proxyPort, selfPID, classify)
	}

	return "", ""
}

func parseHostPortAddr(raw string) (netip.Addr, int, bool) {
	host, portStr, err := net.SplitHostPort(strings.TrimSpace(raw))
	if err != nil {
		return netip.Addr{}, 0, false
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return netip.Addr{}, 0, false
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, 0, false
	}
	return ip.Unmap(), port, true
}

func matchLoopbackEndpoints(srcRaw, dstRaw string, expectedSrcIP netip.Addr, expectedSrcPort int, expectedDstIP netip.Addr, expectedDstPort int) bool {
	srcIP, srcPort, ok := parseHostPortAddr(srcRaw)
	if !ok || srcPort != expectedSrcPort || !srcIP.IsLoopback() {
		return false
	}
	dstIP, dstPort, ok := parseHostPortAddr(dstRaw)
	if !ok || dstPort != expectedDstPort || !dstIP.IsLoopback() {
		return false
	}
	if srcIP.Is4() != dstIP.Is4() {
		return false
	}
	if expectedSrcIP.IsValid() && srcIP != expectedSrcIP.Unmap() {
		return false
	}
	if expectedDstIP.IsValid() && dstIP != expectedDstIP.Unmap() {
		return false
	}
	return true
}

// parseLsofPortOwner 从 lsof 输出中提取发起端（localPort == remotePort -> proxyPort）的唯一真实客户端进程。
func parseLsofPortOwner(out string, remotePort, proxyPort int, selfPID string, classify func(string) string) (string, string) {
	return parseLsofConnOwner(out, netip.Addr{}, remotePort, netip.Addr{}, proxyPort, selfPID, classify)
}

func parseLsofConnOwner(out string, remoteIP netip.Addr, remotePort int, localIP netip.Addr, proxyPort int, selfPID string, classify func(string) string) (string, string) {
	return uniqueClassifiedPID(out, remotePort, proxyPort, classify, func(line string) string {
		if !strings.Contains(line, "->") {
			return ""
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			return ""
		}
		pid := fields[1]
		if pid == "" || pid == "PID" || pid == selfPID {
			return ""
		}
		connField := ""
		for i := len(fields) - 1; i >= 2; i-- {
			if strings.Contains(fields[i], "->") {
				connField = fields[i]
				break
			}
		}
		srcRaw, dstRaw, hasArrow := strings.Cut(connField, "->")
		if !hasArrow || !matchLoopbackEndpoints(srcRaw, dstRaw, remoteIP, remotePort, localIP, proxyPort) {
			return ""
		}
		return pid
	})
}

// parseNetstatPortOwner 从 Windows netstat -ano 输出中按两端地址与端口提取唯一发起端进程。
func parseNetstatPortOwner(out string, remotePort, proxyPort int, selfPID string, classify func(string) string) (string, string) {
	return parseNetstatConnOwner(out, netip.Addr{}, remotePort, netip.Addr{}, proxyPort, selfPID, classify)
}

func parseNetstatConnOwner(out string, remoteIP netip.Addr, remotePort int, localIP netip.Addr, proxyPort int, selfPID string, classify func(string) string) (string, string) {
	return uniqueClassifiedPID(out, remotePort, proxyPort, classify, func(line string) string {
		if !strings.Contains(line, "ESTABLISHED") {
			return ""
		}
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[3], "ESTABLISHED") {
			return ""
		}
		// fields[1] 为客户端本地地址，fields[2] 为对端网关地址；必须两端环回与端口同时匹配。
		if !matchLoopbackEndpoints(fields[1], fields[2], remoteIP, remotePort, localIP, proxyPort) {
			return ""
		}
		pid := fields[len(fields)-1]
		if pid == "" || pid == "0" || pid == selfPID {
			return ""
		}
		return pid
	})
}

// uniqueClassifiedPID 只接受唯一进程。同一端口对出现多个 PID 时返回空，避免把连接归属到错误宿主。
func uniqueClassifiedPID(out string, remotePort, proxyPort int, classify func(string) string, pidOfLine func(string) string) (string, string) {
	if remotePort <= 0 || proxyPort <= 0 || out == "" || pidOfLine == nil {
		return "", ""
	}
	matchedPID := ""
	for _, line := range strings.Split(out, "\n") {
		pid := pidOfLine(line)
		if pid == "" {
			continue
		}
		if matchedPID != "" && matchedPID != pid {
			return "", ""
		}
		matchedPID = pid
	}
	if matchedPID == "" {
		return "", ""
	}
	if client := classify(matchedPID); client != "" {
		return client, matchedPID
	}
	return "", ""
}

func (t *PortHostTracker) classifyPID(pid string) string {
	return t.resolvePID(pid, false, nil, nil)
}

func (t *PortHostTracker) resolvePID(pid string, credential bool, configured map[model.HostType]string, candidates []string) string {
	id, err := strconv.Atoi(pid)
	if err != nil || id <= 0 {
		return ""
	}
	now := time.Now()
	// PID identity does not cover command-line changes or newly visible ancestors.
	// Only display lookups may reuse a previous classification.
	if !credential {
		t.mu.Lock()
		entry, cached := t.pidCache[id]
		t.mu.Unlock()
		if cached && now.Before(entry.expires) && t.validateProcessChain(entry.chain) {
			return entry.client
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	scan := t.scanProcesses
	if scan == nil {
		probe := NewProcessProbe()
		probe.darwinCandidates = candidates
		scan = probe.ScanProcesses
	}
	snapshots, err := scan(ctx)
	if err != nil {
		return ""
	}
	if credential {
		return t.credentialPortClient(id, snapshots, configured)
	}
	for _, snapshot := range resolveProcessAncestry(snapshots) {
		if snapshot.PID != id {
			continue
		}
		chain := portProcessChain(id, snapshots)
		client := classifyProcessSnapshot(snapshot)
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

func portProcessIndex(snapshots []ProcessSnapshot) (map[int]ProcessSnapshot, map[int]bool) {
	byPID := make(map[int]ProcessSnapshot, len(snapshots))
	duplicates := make(map[int]bool)
	for _, s := range snapshots {
		if _, ok := byPID[s.PID]; ok {
			duplicates[s.PID] = true
		}
		byPID[s.PID] = s
	}
	return byPID, duplicates
}

// 展示缓存记录已知宿主之上不可见的祖先，以便重新可见时失效。
func portProcessChain(pid int, snapshots []ProcessSnapshot) []ProcessSnapshot {
	byPID, duplicates := portProcessIndex(snapshots)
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
		if parent, ok := byPID[s.PPID]; ok && invalidParentStart(s, parent) {
			return nil
		}
		seen[pid] = true
		ownerFound = ownerFound || trustedEditorMain(s) != ""
		chain = append(chain, ProcessSnapshot{PID: s.PID, PPID: s.PPID, startTime: s.startTime, executablePath: s.executablePath})
		if len(chain) > 64 {
			return nil
		}
		if s.PPID <= 0 {
			if s.PPID == 0 && ownerFound {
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
			return model.HostDisplayName(hostType)
		case model.HostTypeVSCode:
			if trustedEditorMain(snapshot) == model.HostTypeExtension {
				return model.HostDisplayName(hostType)
			}
		case model.HostTypeIDE:
			if isLanguageServerProcess(snapshot) || trustedEditorMain(snapshot) == model.HostTypeIDE {
				return model.HostDisplayName(hostType)
			}
		case model.HostTypeApp, model.HostTypeCLI:
			return model.HostDisplayName(hostType)
		}
	}
	return ""
}
