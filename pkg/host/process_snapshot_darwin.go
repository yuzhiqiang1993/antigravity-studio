//go:build darwin

package host

import (
	"fmt"
	"sync"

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
