package service

import "github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/sysmetrics"

const (
	MemoryLimitNormal      = sysmetrics.MemoryLimitNormal
	MemoryLimitLightweight = sysmetrics.MemoryLimitLightweight
	GCPercentForeground    = sysmetrics.GCPercentForeground
	GCPercentBackground    = sysmetrics.GCPercentBackground
	GCPercentLightweight   = sysmetrics.GCPercentLightweight
)

// ApplyGCProfile 按窗口可见性统一切换 GC 口径。
func ApplyGCProfile(hidden bool) {
	sysmetrics.ApplyGCProfile(hidden)
}

// ApplyLightweightGCProfile 应用轻量模式 GC 与内存软上限配置。
func ApplyLightweightGCProfile() {
	sysmetrics.ApplyLightweightGCProfile()
}
