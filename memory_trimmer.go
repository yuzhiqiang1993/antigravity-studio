package main

import (
	"context"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

// trimMemory 主动触发一次全量 GC 并把空闲内存归还操作系统。
// 仅用于窗口隐藏到托盘、用户手动修剪等场景；窗口可见时不得调用。
func trimMemory() {
	debug.FreeOSMemory()
}

// memoryTrimmer 管理桌面端后台空闲期的周期性内存修剪，确保窗口或浮窗可见时绝不执行全量修剪。
type memoryTrimmer struct {
	mu           sync.Mutex
	lastTrimHeap uint64
	isQuitting   func() bool
	isVisible    func() bool
}

func newMemoryTrimmer(isQuitting, isVisible func() bool) *memoryTrimmer {
	return &memoryTrimmer{
		isQuitting: isQuitting,
		isVisible:  isVisible,
	}
}

func (m *memoryTrimmer) quitting() bool {
	return m.isQuitting != nil && m.isQuitting()
}

func (m *memoryTrimmer) visible() bool {
	return m.isVisible != nil && m.isVisible()
}

// Trim 尝试执行一次内存修剪；force=false 时会校验堆增量基线（4MB）以避免空转 GC。
func (m *memoryTrimmer) Trim(force bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.quitting() {
		return
	}
	if m.visible() || m.quitting() {
		if force {
			// 缓存清理后的 GC 被推迟时，让下次空闲检查重新尝试。
			m.lastTrimHeap = 0
		}
		return
	}
	if !force && m.lastTrimHeap > 0 {
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		if stats.HeapAlloc <= m.lastTrimHeap+4*1024*1024 {
			return
		}
	}
	if m.visible() || m.quitting() {
		if force {
			m.lastTrimHeap = 0
		}
		return
	}
	trimMemory()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	m.lastTrimHeap = stats.HeapAlloc
}

// StartPeriodic 在后台协程中每 interval 检查一次是否需要修剪，直至 ctx 取消。
func (m *memoryTrimmer) StartPeriodic(ctx context.Context, interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.Trim(false)
			}
		}
	}()
}
