//go:build windows

package host

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

func trackerProcessIdentity(pid int) (processIdentity, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return processIdentity{}, err
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return processIdentity{}, err
	}
	var info windows.PROCESS_BASIC_INFORMATION
	if err := windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil); err != nil {
		return processIdentity{}, err
	}
	var buf [32768]uint16
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return processIdentity{}, err
	}
	if created.Nanoseconds() <= 0 || size == 0 || info.UniqueProcessId != uintptr(pid) {
		return processIdentity{}, fmt.Errorf("invalid process identity")
	}
	return processIdentity{ppid: int(info.InheritedFromUniqueProcessId), start: windowsProcessStartTime(created.Nanoseconds()), path: windows.UTF16ToString(buf[:size])}, nil
}
