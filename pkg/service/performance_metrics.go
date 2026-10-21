package service

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// currentRuntimePerformanceSnapshot 返回前端性能页所需的真实 CPU/RSS/Go 运行时指标。
func currentRuntimePerformanceSnapshot() model.RuntimePerformanceSnapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	processCPU := readProcessCPUPercent()
	systemCPU := readSystemCPUPercent()
	processors := runtime.NumCPU()
	if processors < 1 {
		processors = 1
	}
	return model.RuntimePerformanceSnapshot{
		ProcessCPUPercent:    processCPU,
		NormalizedCPUPercent: processCPU / float64(processors),
		SystemCPUPercent:     systemCPU,
		AvailableProcessors:  processors,
		PhysicalRSSBytes:     readProcessRSSBytes(),
		HeapAllocBytes:       int64(mem.HeapAlloc),
		HeapInuseBytes:       int64(mem.HeapInuse),
		HeapSysBytes:         int64(mem.HeapSys),
		HeapReleasedBytes:    int64(mem.HeapReleased),
		StackInuseBytes:      int64(mem.StackInuse),
		StackSysBytes:        int64(mem.StackSys),
		MSpanInuseBytes:      int64(mem.MSpanInuse),
		MSpanSysBytes:        int64(mem.MSpanSys),
		MCacheInuseBytes:     int64(mem.MCacheInuse),
		MCacheSysBytes:       int64(mem.MCacheSys),
		OtherSysBytes:        int64(mem.OtherSys),
		SysBytes:             int64(mem.Sys),
		NumGoroutine:         runtime.NumGoroutine(),
		NumGC:                mem.NumGC,
	}
}

func readProcessRSSBytes() int64 {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output()
		if err != nil {
			return 0
		}
		kb, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
		return kb * 1024
	case "linux":
		data, err := os.ReadFile("/proc/self/statm")
		if err != nil {
			return 0
		}
		fields := strings.Fields(string(data))
		if len(fields) < 2 {
			return 0
		}
		pages, _ := strconv.ParseInt(fields[1], 10, 64)
		return pages * int64(os.Getpagesize())
	default:
		return 0
	}
}

func readSystemCPUPercent() float64 {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "%cpu=").Output()
		if err != nil {
			return 0
		}
		total := 0.0
		for _, line := range strings.Split(string(out), "\n") {
			value, _ := strconv.ParseFloat(strings.TrimSpace(line), 64)
			total += value
		}
		processors := float64(runtime.NumCPU())
		if processors > 0 {
			return total / processors
		}
	}
	return 0
}

func readProcessCPUPercent() float64 {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "%cpu=", "-p", strconv.Itoa(os.Getpid())).Output()
	if err != nil {
		return 0
	}
	value, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	return value
}
