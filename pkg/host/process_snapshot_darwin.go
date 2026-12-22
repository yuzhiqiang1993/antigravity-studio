//go:build darwin

package host

import (
	"context"
	"fmt"
	"os"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

func darwinKinfoIdentity(info *unix.KinfoProc) processIdentity {
	start := info.Proc.P_starttime
	return processIdentity{ppid: int(info.Eproc.Ppid), start: uint64(start.Sec)*1000000 + uint64(start.Usec)}
}

func darwinProcessTable() (map[int]processIdentity, error) {
	infos, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	result := make(map[int]processIdentity, len(infos))
	for i := range infos {
		result[int(infos[i].Proc.P_pid)] = darwinKinfoIdentity(&infos[i])
	}
	return result, nil
}

func darwinProcessStartTime(pid int) (uint64, bool) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, false
	}
	start := darwinKinfoIdentity(info).start
	return start, start != 0
}

func snapshotDescendantTreePlatform(ctx context.Context, rootPID int) ([]trackedDescendant, bool) {
	if err := ctx.Err(); err != nil || rootPID <= 0 {
		return nil, true
	}
	table, err := darwinProcessTable()
	if err != nil {
		return nil, false
	}
	excluded := selfAncestorPIDSet(table, os.Getpid())
	children := make(map[int][]int, 16)
	for pid, info := range table {
		if pid <= 0 || excluded[pid] || info.ppid <= 0 {
			continue
		}
		children[info.ppid] = append(children[info.ppid], pid)
	}
	var descendants []trackedDescendant
	queue := []int{rootPID}
	seen := map[int]bool{rootPID: true}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		parentStart := table[curr].start
		for _, child := range children[curr] {
			if seen[child] || excluded[child] {
				continue
			}
			childInfo := table[child]
			if parentStart != 0 && childInfo.start != 0 && childInfo.start < parentStart {
				continue
			}
			seen[child] = true
			pgid, _ := syscall.Getpgid(child)
			descendants = append(descendants, trackedDescendant{pid: child, start: childInfo.start, pgid: pgid})
			queue = append(queue, child)
		}
	}
	return descendants, true
}

func selfAncestorPIDSet(table map[int]processIdentity, selfPID int) map[int]bool {
	excluded := make(map[int]bool, 8)
	for pid := selfPID; pid > 1 && !excluded[pid]; {
		excluded[pid] = true
		info, ok := table[pid]
		if !ok || info.ppid <= 1 {
			break
		}
		pid = info.ppid
	}
	return excluded
}

func verifyDescendantIdentityPlatform(d trackedDescendant) bool {
	if d.pid <= 0 || !checkPidAlive(d.pid) {
		return false
	}
	if d.start == 0 {
		return true
	}
	start, ok := darwinProcessStartTime(d.pid)
	return ok && start == d.start
}

var darwinProcPath struct {
	sync.Once
	fn func(int32, *byte, uint32) int32
}

func darwinProcessIdentity(pid int) (processIdentity, error) {
	before, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return processIdentity{}, err
	}
	darwinProcPath.Do(func() {
		symbol, err := purego.Dlsym(purego.RTLD_DEFAULT, "proc_pidpath")
		if err == nil {
			purego.RegisterFunc(&darwinProcPath.fn, symbol)
		}
	})
	if darwinProcPath.fn == nil {
		return processIdentity{}, fmt.Errorf("proc_pidpath unavailable")
	}
	var buf [4096]byte
	n := darwinProcPath.fn(int32(pid), &buf[0], uint32(len(buf)))
	if n <= 0 || int(n) >= len(buf) {
		return processIdentity{}, fmt.Errorf("process executable unavailable")
	}
	after, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return processIdentity{}, err
	}
	first, last := darwinKinfoIdentity(before), darwinKinfoIdentity(after)
	if first != last || first.start == 0 {
		return processIdentity{}, fmt.Errorf("process identity changed")
	}
	first.path = string(buf[:n])
	return first, nil
}
