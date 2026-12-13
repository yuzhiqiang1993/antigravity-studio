//go:build windows

package host

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestScanWindowsProcessesNativeCoversSelf 锁定原生枚举的关键语义：
// 路径、启动时间、命令行必须与 PowerShell + WMI 那条路径逐字段等价，
// 否则下游的宿主归属、进程链校验与缓存键都会漂移。
func TestScanWindowsProcessesNativeCoversSelf(t *testing.T) {
	snapshots, err := scanWindowsProcessesNative(context.Background())
	if err != nil {
		t.Fatalf("native scan: %v", err)
	}
	if len(snapshots) == 0 {
		t.Fatal("native scan returned no processes")
	}

	self := os.Getpid()
	var found *ProcessSnapshot
	for i := range snapshots {
		if snapshots[i].PID == self {
			found = &snapshots[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("own PID %d missing from %d snapshots", self, len(snapshots))
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	if !sameWindowsPath(found.executablePath, executable) {
		t.Fatalf("executablePath = %q, want %q", found.executablePath, executable)
	}
	if found.executableUnverified {
		t.Fatal("own executable path marked unverified")
	}
	if found.startTime == 0 || found.startTimeUnverified {
		t.Fatalf("startTime = %d unverified=%v", found.startTime, found.startTimeUnverified)
	}
	if found.PPID <= 0 {
		t.Fatalf("PPID = %d", found.PPID)
	}
	// 命令行必须包含测试参数，证明 ProcessCommandLineInformation 真的读到了内容。
	if !strings.Contains(found.CommandLine, "-test.run") && !strings.Contains(found.CommandLine, "-test.") {
		t.Fatalf("command line = %q", found.CommandLine)
	}
	if strings.TrimSpace(found.CommandLine) != found.CommandLine {
		t.Fatalf("command line not trimmed: %q", found.CommandLine)
	}
}

// TestWindowsProcessCommandLineRejectsBadHandle 保证异常句柄只返回空串、不 panic，
// 且能正确识别正在终止的状态码。
func TestWindowsProcessCommandLineRejectsBadHandle(t *testing.T) {
	if got, _ := windowsProcessCommandLineWithStatus(0); got != "" {
		t.Fatalf("invalid handle produced %q", got)
	}
	if !windowsProcessExited(0, statusProcessIsTerminating) {
		t.Fatal("statusProcessIsTerminating was not treated as exited")
	}
	if windowsProcessExited(0, 0) {
		t.Fatal("zero handle with zero status falsely treated as exited")
	}
}

// TestScanWindowsProcessesNativeKeepsPowerShellEvidence 断言原生枚举不会比
// PowerShell 少信息：只要 CIM 拿到了某项，原生实现也必须拿到。
// 反向不成立——原生能读到的受保护进程，CIM 常返回空，那是原生实现更强的地方。
func TestScanWindowsProcessesNativeKeepsPowerShellEvidence(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns powershell.exe")
	}
	ctx := context.Background()
	native, err := scanWindowsProcessesNative(ctx)
	if err != nil {
		t.Fatalf("native scan: %v", err)
	}
	legacy, err := (&ProcessProbe{runCommand: runProbeCommand}).scanProcessesWindowsPowerShell(ctx)
	if err != nil {
		t.Fatalf("powershell scan: %v", err)
	}

	byPID := make(map[int]ProcessSnapshot, len(native))
	for _, s := range native {
		byPID[s.PID] = s
	}
	for _, want := range legacy {
		got, ok := byPID[want.PID]
		if !ok {
			// 两次扫描之间进程退出属于正常竞态。
			continue
		}
		if want.executablePath != "" && got.executablePath == "" {
			t.Errorf("PID %d %q: native lost executable path %q", want.PID, want.Executable, want.executablePath)
		}
		if want.CommandLine != "" && got.CommandLine == "" {
			t.Errorf("PID %d %q: native lost command line %q", want.PID, want.Executable, want.CommandLine)
		}
		if want.startTime != 0 && got.startTime != want.startTime {
			t.Errorf("PID %d %q: startTime = %d, want %d", want.PID, want.Executable, got.startTime, want.startTime)
		}
	}
}

func sameWindowsPath(a, b string) bool {
	return strings.EqualFold(strings.ReplaceAll(a, `\`, "/"), strings.ReplaceAll(b, `\`, "/"))
}
