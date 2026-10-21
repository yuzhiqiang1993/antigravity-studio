package service

import "runtime/debug"

const (
	// GCPercentForeground 前台 GOGC。
	// 配合启动时设置的 GOMEMLIMIT，避免流式补全场景下过度 GC 拖慢首字与吞吐。
	GCPercentForeground = 80
	// GCPercentBackground 托盘驻留 GOGC：窗口不可见时尽快回收，压低常驻 RSS。
	GCPercentBackground = 20
)

// ApplyGCProfile 按窗口可见性统一切换 GC 口径。
//
// 历史上前台写 50、后台写 20、init 写 80 三处并存，
// 导致 GOMEMLIMIT + GOGC=80 的组合在首次显示/隐藏之后失效。
func ApplyGCProfile(hidden bool) {
	if hidden {
		debug.SetGCPercent(GCPercentBackground)
		return
	}
	debug.SetGCPercent(GCPercentForeground)
}
