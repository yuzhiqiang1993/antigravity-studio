//go:build windows

package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// processesCommandLineInformation 是 NtQueryInformationProcess 的命令行信息类（Windows 8.1+）。
//
// 相比读 PEB，这条路不需要 PROCESS_VM_READ，也不受 32/64 位 WOW64 布局差异影响，
// 并且可以先探测所需长度，是取得命令行的最短路径。
const processesCommandLineInformation = 60

// statusInfoLengthMismatch / statusBufferTooSmall 是 NtQueryInformationProcess 在缓冲区不足时可能返回的状态码。
const (
	statusInfoLengthMismatch   = 0xC0000004
	statusBufferTooSmall       = 0xC0000023
	statusProcessIsTerminating = 0xC000010A
	windowsProcessStillActive  = 259
)

// windowsCommandLineMaxBytes 限制单条命令行的上限，避免异常进程触发大块分配。
const windowsCommandLineMaxBytes = 1 << 20

// unicodeStringSize 是 64 位下 UNICODE_STRING 的字节数：
// Length/MaximumLength 各 2 字节，4 字节对齐填充，Buffer 指针 8 字节。
const unicodeStringSize = 16

var procNtQueryInformationProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQueryInformationProcess")

// scanWindowsProcessesNative 用 Win32 API 枚举全部进程。
//
// 原实现起一个 powershell.exe 跑 Get-CimInstance Win32_Process：进程启动约 0.38s、
// WMI 查询约 0.5s，实测 0.85~2.2s。而单次完整宿主探测总共才 1.3s 左右，
// 进程表扫描就是其中最大的一处固定开销；2s 的扫描超时又贴着实测上界，
// 冷启动时经常超时，超时结果还不进缓存，于是每次轮询都要重新付这笔钱。
//
// 这里改成 Toolhelp 快照 + 每个进程三个轻量查询，实测 30~70ms。
// 命令行、可执行文件路径、启动时间与 CIM 结果逐字段对齐（启动时间仍是微秒精度），
// 因此下游的归属判定、进程链校验与缓存键都不受影响。
func scanWindowsProcessesNative(ctx context.Context) ([]ProcessSnapshot, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("CreateToolhelp32Snapshot: %w", err)
	}
	defer windows.CloseHandle(snapshot)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snapshot, &entry); err != nil {
		return nil, fmt.Errorf("Process32First: %w", err)
	}

	snapshots := make([]ProcessSnapshot, 0, 512)
	imagePath := make([]uint16, windows.MAX_LONG_PATH)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if pid := int(entry.ProcessID); pid > 0 {
			s := ProcessSnapshot{
				PID:                  pid,
				PPID:                 int(entry.ParentProcessID),
				Executable:           windows.UTF16ToString(entry.ExeFile[:]),
				startTimeUnverified:  true,
				executableUnverified: true,
			}
			if fillWindowsProcessDetails(entry.ProcessID, imagePath, &s) {
				continue
			}

			// 命令行与路径同源才能定论：只有路径已经指向某个产品时，命令行才
			// 决定它是主进程还是 --type 子进程。这里沿用 PowerShell 实现的保守
			// 口径——仅对仍存活但读不到命令行的产品进程让整次扫描失败并回退，
			// 已退出的短命进程已在上面跳过，避免频繁误回退到 PowerShell。
			if s.CommandLine == "" {
				probe := ProcessSnapshot{Executable: s.Executable, executablePath: s.executablePath}
				if !isLanguageServerProcess(probe) {
					if host, ok := ClassifyHost(probe); ok && host != model.HostTypeExtension {
						return nil, fmt.Errorf("Windows process command line unavailable for PID %d", pid)
					}
				}
			}
			snapshots = append(snapshots, s)
		}
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				break
			}
			return nil, fmt.Errorf("Process32Next: %w", err)
		}
	}
	return snapshots, nil
}

// fillWindowsProcessDetails 补齐可执行文件全路径、启动时间与命令行，
// 并返回进程是否已退出（仅凭明确退出信号判定；权限受限等存活进程返回 false）。
//
// 打不开句柄（权限不足或进程已退出）时保持快照的未验证状态：
// 此时只留下 Executable 名字，不足以作为产品归属的证据。
func fillWindowsProcessDetails(pid uint32, imagePath []uint16, s *ProcessSnapshot) (exited bool) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return true
		}
		// 旧系统没有 QUERY_LIMITED，退一步尝试 QUERY_INFORMATION。
		handle, err = windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION, false, pid)
		if err != nil {
			return errors.Is(err, windows.ERROR_INVALID_PARAMETER)
		}
	}
	defer windows.CloseHandle(handle)

	if size := uint32(len(imagePath)); windows.QueryFullProcessImageName(handle, 0, &imagePath[0], &size) == nil && size > 0 {
		s.executablePath = strings.TrimSpace(windows.UTF16ToString(imagePath[:size]))
	}
	s.executableUnverified = s.executablePath == ""

	var creation, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user) == nil {
		s.startTime = windowsProcessStartTime(creation.Nanoseconds())
		s.startTimeUnverified = s.startTime == 0
	}

	var cmdStatus uintptr
	s.CommandLine, cmdStatus = windowsProcessCommandLineWithStatus(handle)
	if s.CommandLine == "" && windowsProcessExited(handle, cmdStatus) {
		return true
	}
	return false
}

func windowsProcessExited(handle windows.Handle, cmdStatus uintptr) bool {
	if cmdStatus == statusProcessIsTerminating {
		return true
	}
	if handle == 0 {
		return false
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(handle, &exitCode); err == nil && exitCode != windowsProcessStillActive {
		return true
	}
	return false
}

func windowsProcessCommandLine(handle windows.Handle) string {
	cmdLine, _ := windowsProcessCommandLineWithStatus(handle)
	return cmdLine
}

// windowsProcessCommandLineWithStatus 通过 NtQueryInformationProcess 读取命令行及 NTSTATUS。
//
// 返回缓冲区头部是 UNICODE_STRING，其 Buffer 指向同一块缓冲区内部，
// 因此按 Length 直接取 buf[16:] 的 UTF-16 字符即可。
// 结果按 PowerShell 实现的口径去掉首尾空白，保证两条路径产出的值可直接比较。
func windowsProcessCommandLineWithStatus(handle windows.Handle) (string, uintptr) {
	var needed uint32
	status, _, _ := procNtQueryInformationProcess.Call(
		uintptr(handle), processesCommandLineInformation, 0, 0, uintptr(unsafe.Pointer(&needed)))
	if (status != statusInfoLengthMismatch && status != statusBufferTooSmall) || needed == 0 || needed > windowsCommandLineMaxBytes {
		return "", status
	}
	buf := make([]byte, needed)
	status, _, _ = procNtQueryInformationProcess.Call(
		uintptr(handle), processesCommandLineInformation,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(needed), uintptr(unsafe.Pointer(&needed)))
	if status != 0 {
		return "", status
	}
	length := *(*uint16)(unsafe.Pointer(&buf[0]))
	if length == 0 || length%2 != 0 || int(length)+unicodeStringSize > len(buf) {
		return "", 0
	}
	chars := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[unicodeStringSize])), int(length)/2)
	return strings.TrimSpace(windows.UTF16ToString(chars)), 0
}
