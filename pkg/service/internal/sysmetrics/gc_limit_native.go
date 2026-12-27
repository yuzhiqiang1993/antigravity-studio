//go:build !studio_webview || mygo_nowebview

package sysmetrics

// MemoryLimitNormal 为同进程的原生视图、字体和绘制缓存留出空间，避免存活数据接近软上限时逐帧回收。
const MemoryLimitNormal int64 = 144 << 20
