package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const hostProbeCommandTimeout = 3 * time.Second

type probeCommandRunner func(context.Context, string, ...string) ([]byte, error)

func runProbeCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	return runProbeCommandWithTimeout(ctx, hostProbeCommandTimeout, name, args...)
}

func runProbeCommandWithTimeout(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	network.HideCommandWindow(cmd)
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return out, err
}

// discoverListeningPorts 复用 netstat 的精确 PID 校验，不经 cmd 管道。
// 缺少 lsof/权限不足是探测错误，不是“进程未运行”。
func discoverListeningPorts(ctx context.Context, goos string, pid int, run probeCommandRunner) ([]int, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if pid <= 0 {
		return nil, fmt.Errorf("invalid process ID %d", pid)
	}
	pidStr := strconv.Itoa(pid)
	var out []byte
	var err error
	switch goos {
	case "darwin", "linux":
		// Inspect all listeners so a shared/reused IPv4 endpoint is not
		// mistaken for an exclusive listener of the requested process.
		out, err = run(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN")
		// lsof 用 exit 1 + 空输出表示无匹配；带 stderr 的失败仍须报告。
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && len(exitErr.Stderr) == 0 && len(out) == 0 {
			return nil, nil
		}
	case "windows":
		out, err = run(ctx, windowsNetstat, "-ano", "-p", "tcp")
	default:
		return nil, fmt.Errorf("TCP port discovery unsupported on %s", goos)
	}
	if err != nil {
		return nil, fmt.Errorf("discover TCP listeners for PID %d on %s (requires %s): %w", pid, goos, portDiscoveryTool(goos), err)
	}
	type ownership struct{ target, other bool }
	owners := make(map[int]ownership)
	var order []int
	for line := range strings.Lines(string(out)) {
		listener, ok := parseListeningSocket(goos, line)
		if !ok {
			continue
		}
		entry := owners[listener.port]
		if listener.owner != pidStr {
			entry.other = true
		} else if listener.ipv4 && !entry.target {
			order = append(order, listener.port)
			entry.target = true
		}
		owners[listener.port] = entry
	}
	var ports []int
	for _, port := range order {
		if !owners[port].other {
			ports = append(ports, port)
		}
	}
	return ports, nil
}

type listeningSocket struct {
	port  int
	owner string
	ipv4  bool
}

// 仅接纳能覆盖 IPv4 回环的监听或可能与其冲突的 IPv6 监听。
func parseListeningSocket(goos, line string) (listeningSocket, bool) {
	fields := strings.Fields(line)
	windows := goos == "windows"
	var address, owner, family string
	if windows {
		if len(fields) != 5 || !strings.EqualFold(fields[0], "TCP") || !strings.EqualFold(fields[3], "LISTENING") {
			return listeningSocket{}, false
		}
		address, owner = fields[1], fields[4]
	} else {
		if len(fields) < 9 || fields[len(fields)-3] != "TCP" || fields[len(fields)-1] != "(LISTEN)" {
			return listeningSocket{}, false
		}
		address, owner, family = fields[len(fields)-2], fields[1], fields[4]
	}
	if _, err := strconv.Atoi(owner); err != nil || owner == "0" {
		return listeningSocket{}, false
	}
	host, portString, err := net.SplitHostPort(address)
	if err != nil {
		return listeningSocket{}, false
	}
	port, err := strconv.Atoi(portString)
	if err != nil || !model.ValidTCPPort(port) {
		return listeningSocket{}, false
	}
	wildcard := !windows && host == "*"
	if (windows || family == "IPv4") && (host == model.LoopbackIPv4 || host == "0.0.0.0" || wildcard) {
		return listeningSocket{port: port, owner: owner, ipv4: true}, true
	}

	// 无法从输出确认 v6-only，通配或映射地址只作冲突证据。
	if !windows && family != "IPv6" {
		return listeningSocket{}, false
	}
	ip := net.ParseIP(host)
	mappedIPv4 := strings.Contains(host, ":") && ip != nil && (ip.Equal(net.IPv4(127, 0, 0, 1)) || ip.Equal(net.IPv4zero))
	return listeningSocket{port: port, owner: owner}, host == "::" || wildcard || mappedIPv4
}

func portDiscoveryTool(goos string) string {
	if goos == "windows" {
		return windowsNetstat
	}
	return "lsof"
}

func LogProbeError(operation string, err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.Warn(operation, "error", err)
	}
}
