package desktop

import (
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"golang.org/x/sys/windows"
)

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	getSystemTimes       = kernel32.NewProc("GetSystemTimes")
	getProcessMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")

	cpuMu       sync.Mutex
	previousCPU cpuCounters
	latestCPU   = readCPUCounters()
)

// CurrentRuntimePerformanceSnapshot 以启动时的读数为基线。界面和控制面同时查询时
// 共用最近的采样区间，避免两次调用落在同一个系统时钟刻度内。
func CurrentRuntimePerformanceSnapshot() model.RuntimePerformanceSnapshot {
	cpuMu.Lock()
	if previousCPU.at.IsZero() || time.Since(latestCPU.at) >= 100*time.Millisecond {
		previousCPU, latestCPU = latestCPU, readCPUCounters()
	}
	process, system := latestCPU.since(previousCPU)
	cpuMu.Unlock()
	return performanceSnapshot(runtime.NumCPU(), process, system, workingSetBytes())
}

func filetimeTicks(t windows.Filetime) uint64 {
	return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime)
}

func readCPUCounters() cpuCounters {
	var c cpuCounters
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user) == nil {
		c.at = time.Now()
		c.process = time.Duration(filetimeTicks(kernel)+filetimeTicks(user)) * 100 * time.Nanosecond
	}
	var idle windows.Filetime
	ok, _, _ := getSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok != 0 {
		c.total = filetimeTicks(kernel) + filetimeTicks(user)
		c.idle = filetimeTicks(idle)
	}
	return c
}

func workingSetBytes() *int64 {
	// PROCESS_MEMORY_COUNTERS 的 SIZE_T 随进程位宽变化。
	var counters struct {
		size, pageFaults           uint32
		peakWorkingSet, workingSet uintptr
		quotaAndPagefile           [6]uintptr
	}
	counters.size = uint32(unsafe.Sizeof(counters))
	ok, _, _ := getProcessMemoryInfo.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size))
	if ok == 0 {
		return nil
	}
	return new(int64(counters.workingSet))
}
