package desktop

import (
	"context"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// CPU 累计时间只对相邻有效读数求差。系统内核时间已包含空闲时间。
type cpuCounters struct {
	at      time.Time
	process time.Duration
	total   uint64
	idle    uint64
}

func (now cpuCounters) since(prev cpuCounters) (process, system *float64) {
	if elapsed := now.at.Sub(prev.at); !prev.at.IsZero() && elapsed > 0 && now.process >= prev.process {
		value := 100 * float64(now.process-prev.process) / float64(elapsed)
		process = &value
	}
	if prev.total > 0 && now.total > prev.total && now.idle >= prev.idle {
		total, idle := now.total-prev.total, now.idle-prev.idle
		if idle <= total {
			value := 100 * float64(total-idle) / float64(total)
			system = &value
		}
	}
	return process, system
}

// 注入采样 I/O，测试无需运行真实命令或读取宿主的 /proc。
func sampleRuntimePerformance(goos string, processors int, output func(string, ...string) ([]byte, error), readFile func(string) ([]byte, error)) model.RuntimePerformanceSnapshot {
	processCPU, rssBytes := readProcessCPUAndRSS(goos, output, readFile)
	return performanceSnapshot(processors, processCPU, readSystemCPUPercent(goos, processors, output), rssBytes)
}

func performanceSnapshot(processors int, processCPU, systemCPU *float64, rssBytes *int64) model.RuntimePerformanceSnapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	processors = max(processors, 1)
	var normalizedCPU *float64
	if processCPU != nil {
		value := *processCPU / float64(processors)
		normalizedCPU = &value
	}
	return model.RuntimePerformanceSnapshot{
		ProcessCPUPercent:    processCPU,
		NormalizedCPUPercent: normalizedCPU,
		SystemCPUPercent:     systemCPU,
		AvailableProcessors:  processors,
		PhysicalRSSBytes:     rssBytes,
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

func performanceCommandOutput(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	cmd.WaitDelay = time.Second
	return cmd.Output()
}

func readProcessCPUAndRSS(goos string, output func(string, ...string) ([]byte, error), readFile func(string) ([]byte, error)) (*float64, *int64) {
	switch goos {
	case "darwin":
		// 合并为单次 ps 调用读取当前进程 %cpu 与 rss，减少每轮采样一半的子进程派生。
		out, err := output("ps", "-o", "%cpu=,rss=", "-p", strconv.Itoa(os.Getpid()))
		if err != nil {
			return nil, nil
		}
		fields := strings.Fields(string(out))
		if len(fields) < 2 {
			return nil, nil
		}
		return parseCPUPercent(fields[0]), parseRSSBytes(fields[1], 1024)
	case "linux":
		var cpu *float64
		if out, err := output("ps", "-o", "%cpu=", "-p", strconv.Itoa(os.Getpid())); err == nil {
			cpu = parseCPUPercent(strings.TrimSpace(string(out)))
		}
		var rss *int64
		if data, err := readFile("/proc/self/statm"); err == nil {
			if fields := strings.Fields(string(data)); len(fields) >= 2 {
				rss = parseRSSBytes(fields[1], int64(os.Getpagesize()))
			}
		}
		return cpu, rss
	default:
		return nil, nil
	}
}

func parseRSSBytes(raw string, unit int64) *int64 {
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 || unit <= 0 || value > math.MaxInt64/unit {
		return nil
	}
	bytes := value * unit
	return &bytes
}

func readSystemCPUPercent(goos string, processors int, output func(string, ...string) ([]byte, error)) *float64 {
	if goos != "darwin" || processors < 1 {
		return nil
	}
	out, err := output("ps", "-A", "-o", "%cpu=")
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return nil
	}
	total := 0.0
	for _, field := range fields {
		value := parseCPUPercent(field)
		if value == nil {
			return nil
		}
		total += *value
	}
	if math.IsInf(total, 0) {
		return nil
	}
	value := total / float64(processors)
	return &value
}

func parseCPUPercent(raw string) *float64 {
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return nil
	}
	return &value
}
