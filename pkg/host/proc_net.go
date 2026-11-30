package host

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type procTCPEntry struct {
	localIP    netip.Addr
	localPort  int
	remoteIP   netip.Addr
	remotePort int
	inode      string
	isV6       bool
}

func parseProcHexAddr(raw string, isV6 bool) (netip.Addr, int, bool) {
	ipHex, portHex, ok := strings.Cut(raw, ":")
	if !ok {
		return netip.Addr{}, 0, false
	}
	portVal, err := strconv.ParseUint(portHex, 16, 16)
	if err != nil || portVal == 0 {
		return netip.Addr{}, 0, false
	}
	if !isV6 {
		if len(ipHex) != 8 {
			return netip.Addr{}, 0, false
		}
		rawBytes, err := hex.DecodeString(ipHex)
		if err != nil || len(rawBytes) != 4 {
			return netip.Addr{}, 0, false
		}
		// /proc/net/tcp stores IPv4 address as a host-order 32-bit integer (little-endian on x86_64/arm64).
		var ip [4]byte
		binary.BigEndian.PutUint32(ip[:], binary.LittleEndian.Uint32(rawBytes))
		return netip.AddrFrom4(ip), int(portVal), true
	}
	if len(ipHex) != 32 {
		return netip.Addr{}, 0, false
	}
	rawBytes, err := hex.DecodeString(ipHex)
	if err != nil || len(rawBytes) != 16 {
		return netip.Addr{}, 0, false
	}
	// /proc/net/tcp6 stores IPv6 address as four host-order 32-bit words.
	var ip [16]byte
	for i := 0; i < 16; i += 4 {
		binary.BigEndian.PutUint32(ip[i:i+4], binary.LittleEndian.Uint32(rawBytes[i:i+4]))
	}
	return netip.AddrFrom16(ip), int(portVal), true
}

func parseProcNetEntries(data []byte, isV6 bool, wantState string) []procTCPEntry {
	var out []procTCPEntry
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		fields := strings.Fields(string(line))
		if len(fields) < 10 || !strings.EqualFold(fields[3], wantState) {
			continue
		}
		inode := fields[9]
		if inode == "" || inode == "0" {
			continue
		}
		localIP, localPort, ok := parseProcHexAddr(fields[1], isV6)
		if !ok {
			continue
		}
		remoteIP, remotePort, ok := parseProcHexAddr(fields[2], isV6)
		if !ok && wantState != "0A" {
			continue
		}
		out = append(out, procTCPEntry{
			localIP:    localIP,
			localPort:  localPort,
			remoteIP:   remoteIP,
			remotePort: remotePort,
			inode:      inode,
			isV6:       isV6,
		})
	}
	return out
}

func readProcNetTCP(procRoot, wantState string) ([]procTCPEntry, error) {
	var entries []procTCPEntry
	var firstErr error
	loaded := 0
	for _, spec := range []struct {
		name string
		isV6 bool
	}{
		{name: "tcp", isV6: false},
		{name: "tcp6", isV6: true},
	} {
		data, err := os.ReadFile(filepath.Join(procRoot, "net", spec.name))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		loaded++
		entries = append(entries, parseProcNetEntries(data, spec.isV6, wantState)...)
	}
	if loaded == 0 {
		return nil, fmt.Errorf("read %s/net/tcp: %w", procRoot, firstErr)
	}
	return entries, nil
}

func readProcPIDSocketInodes(procRoot string, pid int) (map[string]struct{}, error) {
	fdDir := filepath.Join(procRoot, strconv.Itoa(pid), "fd")
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return nil, err
	}
	inodes := make(map[string]struct{})
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join(fdDir, entry.Name()))
		if err != nil {
			continue
		}
		if strings.HasPrefix(target, "socket:[") && strings.HasSuffix(target, "]") {
			inode := target[len("socket:[") : len(target)-1]
			if inode != "" && inode != "0" {
				inodes[inode] = struct{}{}
			}
		}
	}
	return inodes, nil
}

func procListenScope(entry procTCPEntry) (ipv4Positive, conflictCandidate bool) {
	if !entry.isV6 {
		if entry.localIP == netip.AddrFrom4([4]byte{127, 0, 0, 1}) || entry.localIP == netip.AddrFrom4([4]byte{0, 0, 0, 0}) {
			return true, true
		}
		return false, false
	}
	if entry.localIP == netip.IPv6Unspecified() {
		return false, true
	}
	if entry.localIP.Is4In6() {
		unmapped := entry.localIP.Unmap()
		if unmapped == netip.AddrFrom4([4]byte{127, 0, 0, 1}) || unmapped == netip.AddrFrom4([4]byte{0, 0, 0, 0}) {
			return false, true
		}
	}
	return false, false
}

// discoverListeningPortsProc 通过纯 Go 读取 /proc/net/tcp* 与 /proc/<pid>/fd 发现指定 PID 独占监听的 IPv4 本地端口。
// 与 lsof 路径保持同等严格冲突语义：若同端口存在其他监听 socket 或被其他进程共享同一 fd，则排除该端口。
func discoverListeningPortsProc(ctx context.Context, procRoot string, pid int) ([]int, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if pid <= 0 {
		return nil, fmt.Errorf("invalid process ID %d", pid)
	}
	entries, err := readProcNetTCP(procRoot, "0A")
	if err != nil {
		return nil, err
	}
	targetInodes, err := readProcPIDSocketInodes(procRoot, pid)
	if err != nil {
		return nil, err
	}
	if len(targetInodes) == 0 {
		return nil, nil
	}
	type portState struct {
		target   bool
		conflict bool
		inodes   map[string]struct{}
	}
	ports := make(map[int]*portState)
	var order []int
	for _, entry := range entries {
		ipv4Positive, relevant := procListenScope(entry)
		if !relevant {
			continue
		}
		state := ports[entry.localPort]
		if state == nil {
			state = &portState{inodes: make(map[string]struct{})}
			ports[entry.localPort] = state
		}
		_, ownedByTarget := targetInodes[entry.inode]
		if ownedByTarget && ipv4Positive {
			if !state.target {
				order = append(order, entry.localPort)
			}
			state.target = true
			state.inodes[entry.inode] = struct{}{}
		} else if !ownedByTarget {
			state.conflict = true
		}
	}
	watchedInodes := make(map[string]int)
	for _, port := range order {
		state := ports[port]
		if state.conflict {
			continue
		}
		for inode := range state.inodes {
			watchedInodes[inode] = port
		}
	}
	if len(watchedInodes) == 0 {
		return nil, nil
	}
	if err := markSharedProcInodes(ctx, procRoot, pid, watchedInodes, func(port int) {
		if state := ports[port]; state != nil {
			state.conflict = true
		}
	}); err != nil {
		return nil, err
	}
	var out []int
	for _, port := range order {
		if !ports[port].conflict {
			out = append(out, port)
		}
	}
	return out, nil
}

func markSharedProcInodes(ctx context.Context, procRoot string, skipPID int, watched map[string]int, onConflict func(int)) error {
	procEntries, err := os.ReadDir(procRoot)
	if err != nil {
		return err
	}
	for _, entry := range procEntries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.IsDir() {
			continue
		}
		otherPID, err := strconv.Atoi(entry.Name())
		if err != nil || otherPID <= 0 || otherPID == skipPID {
			continue
		}
		inodes, err := readProcPIDSocketInodes(procRoot, otherPID)
		if err != nil {
			continue
		}
		for inode := range inodes {
			if port, ok := watched[inode]; ok {
				onConflict(port)
			}
		}
	}
	return nil
}

func matchProcLoopbackAddr(srcIP netip.Addr, srcPort int, dstIP netip.Addr, dstPort int, expectedSrcIP netip.Addr, expectedSrcPort int, expectedDstIP netip.Addr, expectedDstPort int) bool {
	src := srcIP.Unmap()
	dst := dstIP.Unmap()
	if srcPort != expectedSrcPort || dstPort != expectedDstPort || !src.IsLoopback() || !dst.IsLoopback() {
		return false
	}
	if src.Is4() != dst.Is4() {
		return false
	}
	if expectedSrcIP.IsValid() && src != expectedSrcIP.Unmap() {
		return false
	}
	if expectedDstIP.IsValid() && dst != expectedDstIP.Unmap() {
		return false
	}
	return true
}

// scanPortOwnerProc 通过 /proc/net/tcp* 与 /proc/<pid>/fd 定位发起到本地代理环回连接的唯一客户端进程。
func scanPortOwnerProc(
	ctx context.Context,
	procRoot string,
	remoteIP netip.Addr,
	remotePort int,
	localIP netip.Addr,
	proxyPort int,
	selfPID string,
	classify func(string) string,
) (string, string, error) {
	if remotePort <= 0 || proxyPort <= 0 {
		return "", "", nil
	}
	entries, err := readProcNetTCP(procRoot, "01")
	if err != nil {
		return "", "", err
	}
	matchedInodes := make(map[string]struct{})
	for _, entry := range entries {
		if matchProcLoopbackAddr(entry.localIP, entry.localPort, entry.remoteIP, entry.remotePort, remoteIP, remotePort, localIP, proxyPort) {
			matchedInodes[entry.inode] = struct{}{}
		}
	}
	if len(matchedInodes) == 0 {
		return "", "", nil
	}
	procEntries, err := os.ReadDir(procRoot)
	if err != nil {
		return "", "", err
	}
	matchedPID := ""
	for _, entry := range procEntries {
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		if !entry.IsDir() {
			continue
		}
		pidStr := entry.Name()
		pid, err := strconv.Atoi(pidStr)
		if err != nil || pid <= 0 || pidStr == selfPID {
			continue
		}
		inodes, err := readProcPIDSocketInodes(procRoot, pid)
		if err != nil {
			continue
		}
		for inode := range matchedInodes {
			if _, ok := inodes[inode]; ok {
				if matchedPID != "" && matchedPID != pidStr {
					return "", "", nil
				}
				matchedPID = pidStr
				break
			}
		}
	}
	if matchedPID == "" {
		return "", "", nil
	}
	if client := classify(matchedPID); client != "" {
		return client, matchedPID, nil
	}
	return "", "", nil
}
