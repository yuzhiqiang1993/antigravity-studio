package desktop

import "runtime/debug"

const (
	// MemoryLimitNormal 为同进程的原生视图、字体和绘制缓存留出空间，避免存活数据接近软上限时逐帧回收。
	MemoryLimitNormal int64 = 144 << 20

	// MemoryLimitLightweight 轻量模式堆内存软上限（96 MiB）。
	// 后台网关在多账号、活跃会话与 SQLite 读写下存活堆及运行时开销可达 45–55 MiB，
	// 过低会贴着软上限触发高频 GC 抖动；闲置页释放由定时 trimmer 负责。
	MemoryLimitLightweight int64 = 96 << 20

	// GCPercentForeground 前台可见 GOGC。
	GCPercentForeground = 80
	// GCPercentBackground 常规隐藏到托盘 GOGC。
	GCPercentBackground = 50
	// GCPercentLightweight 轻量模式 GOGC。
	GCPercentLightweight = 50
)

// ApplyGCProfile 按窗口可见性统一切换 GC 口径。
//
// 历史上前台写 50、后台写 20、init 写 80 三处并存，
// 导致 GOMEMLIMIT + GOGC=80 的组合在首次显示/隐藏之后失效。
func ApplyGCProfile(hidden bool) {
	if hidden {
		debug.SetMemoryLimit(MemoryLimitNormal)
		debug.SetGCPercent(GCPercentBackground)
		return
	}
	debug.SetMemoryLimit(MemoryLimitNormal)
	debug.SetGCPercent(GCPercentForeground)
}

// ApplyLightweightGCProfile 应用轻量模式 GC 与内存软上限配置。
func ApplyLightweightGCProfile() {
	debug.SetMemoryLimit(MemoryLimitLightweight)
	debug.SetGCPercent(GCPercentLightweight)
}
