//go:build !windows

package desktop

import (
	"os"
	"runtime"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// CurrentRuntimePerformanceSnapshot 返回当前进程、系统和 Go 运行时的性能指标。
func CurrentRuntimePerformanceSnapshot() model.RuntimePerformanceSnapshot {
	return sampleRuntimePerformance(runtime.GOOS, runtime.NumCPU(), performanceCommandOutput, os.ReadFile)
}
