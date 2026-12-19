package sysmetrics

import (
	"runtime"
	"runtime/debug"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// TriggerGC 手动触发垃圾回收与 OS 内存释放，返回详细前后释放数据
func TriggerGC() model.MemoryTrimStats {
	var mBefore, mAfter runtime.MemStats
	runtime.ReadMemStats(&mBefore)

	debug.FreeOSMemory()

	runtime.ReadMemStats(&mAfter)

	freed := uint64(0)
	if mBefore.Alloc > mAfter.Alloc {
		freed = mBefore.Alloc - mAfter.Alloc
	}

	return model.MemoryTrimStats{
		BeforeAllocBytes:  mBefore.Alloc,
		AfterAllocBytes:   mAfter.Alloc,
		FreedAllocBytes:   freed,
		SysBytes:          mAfter.Sys,
		HeapAllocBytes:    mAfter.HeapAlloc,
		HeapSysBytes:      mAfter.HeapSys,
		HeapReleasedBytes: mAfter.HeapReleased,
		NumGC:             mAfter.NumGC,
	}
}
