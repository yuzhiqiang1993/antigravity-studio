package com.yuzhiqiang.antigravity.ui.presentation

import java.io.File
import java.lang.management.ManagementFactory
import java.util.concurrent.TimeUnit

/**
 * 运行时内存兼容数据快照。
 */
data class RuntimeMemorySnapshot(
    val usedBytes: Long,
    val totalBytes: Long,
    val maxBytes: Long,
    val usedMb: Long = (usedBytes / (1024L * 1024L)).coerceAtLeast(1L),
    val totalMb: Long = (totalBytes / (1024L * 1024L)).coerceAtLeast(1L),
    val maxMb: Long = (maxBytes / (1024L * 1024L)).coerceAtLeast(1L),
    val usageRatio: Float = if (maxBytes > 0) (usedBytes.toFloat() / maxBytes).coerceIn(0f, 1f) else 0f
)

/**
 * 运行时全维度性能与资源快照。
 * 覆盖 CPU（进程负载/系统总体/核心数）、系统级常驻物理内存（RSS）以及 JVM 业务堆/元空间。
 */
data class RuntimePerformanceSnapshot(
    val processCpuPercent: Double = 0.0,
    val systemCpuPercent: Double = 0.0,
    val availableProcessors: Int = 1,
    val physicalMemoryRssBytes: Long = 0L,
    val jvmHeapUsedBytes: Long = 0L,
    val jvmHeapCommittedBytes: Long = 0L,
    val jvmHeapMaxBytes: Long = 0L,
    val jvmNonHeapUsedBytes: Long = 0L,
    val jvmNonHeapCommittedBytes: Long = 0L
) {
    val physicalMemoryRssMb: Long = (physicalMemoryRssBytes / (1024L * 1024L)).coerceAtLeast(0L)
    val heapUsedMb: Long = (jvmHeapUsedBytes / (1024L * 1024L)).coerceAtLeast(1L)
    val heapCommittedMb: Long = (jvmHeapCommittedBytes / (1024L * 1024L)).coerceAtLeast(1L)
    val heapMaxMb: Long = (jvmHeapMaxBytes / (1024L * 1024L)).coerceAtLeast(1L)
    val nonHeapUsedMb: Long = (jvmNonHeapUsedBytes / (1024L * 1024L)).coerceAtLeast(0L)
    val nonHeapCommittedMb: Long = (jvmNonHeapCommittedBytes / (1024L * 1024L)).coerceAtLeast(0L)
    val totalCommittedMb: Long = ((jvmHeapCommittedBytes + jvmNonHeapCommittedBytes) / (1024L * 1024L)).coerceAtLeast(1L)
    val heapUsageRatio: Float = if (jvmHeapMaxBytes > 0) (jvmHeapUsedBytes.toFloat() / jvmHeapMaxBytes).coerceIn(0f, 1f) else 0f

    /**
     * 界面显示的系统物理内存占用（MB）：
     * 优先采用操作系统底层统计的实际常驻集（RSS），若受沙箱限制无法直读则展示 JVM 实际提交的物理内存总额。
     */
    val displayRssMb: Long = if (physicalMemoryRssMb > 0) physicalMemoryRssMb else totalCommittedMb

    val formattedProcessCpu: String = String.format(java.util.Locale.US, "%.1f%%", processCpuPercent.coerceAtLeast(0.0))
    val formattedSystemCpu: String = String.format(java.util.Locale.US, "%.1f%%", systemCpuPercent.coerceAtLeast(0.0))

    fun toMemorySnapshot(): RuntimeMemorySnapshot = RuntimeMemorySnapshot(
        usedBytes = jvmHeapUsedBytes,
        totalBytes = jvmHeapCommittedBytes,
        maxBytes = jvmHeapMaxBytes
    )
}

object RuntimePerformanceTracker {
    private val osBean: com.sun.management.OperatingSystemMXBean? by lazy {
        try {
            ManagementFactory.getPlatformMXBean(com.sun.management.OperatingSystemMXBean::class.java)
        } catch (_: Throwable) {
            null
        }
    }

    private val isMacOs by lazy {
        System.getProperty("os.name", "").lowercase().contains("mac")
    }

    private val isLinux by lazy {
        System.getProperty("os.name", "").lowercase().contains("linux")
    }

    @Volatile
    private var cachedRssBytes: Long = 0L
    @Volatile
    private var lastRssSampleTime: Long = 0L

    fun currentSnapshot(): RuntimePerformanceSnapshot {
        val runtime = Runtime.getRuntime()
        val memBean = ManagementFactory.getMemoryMXBean()
        val heap = memBean.heapMemoryUsage
        val nonHeap = memBean.nonHeapMemoryUsage

        val rawProcessCpu = osBean?.processCpuLoad ?: -1.0
        val processors = runtime.availableProcessors()
        // 平台对齐：macOS 活动监视器采用单核累进制（Per-Core，最大 processors * 100%）；
        // Windows 任务管理器 / Linux 默认采用整机归一化（最大 100%）
        val processCpuPercent = if (rawProcessCpu >= 0.0) {
            if (isMacOs) (rawProcessCpu * processors * 100.0) else (rawProcessCpu * 100.0)
        } else 0.0
        val rawSystemCpu = osBean?.cpuLoad ?: -1.0
        val systemCpuPercent = if (rawSystemCpu >= 0.0) (rawSystemCpu * 100.0) else 0.0

        val now = System.currentTimeMillis()
        if (now - lastRssSampleTime > 1000L || cachedRssBytes <= 0L) {
            cachedRssBytes = readSystemRssBytes()
            lastRssSampleTime = now
        }

        return RuntimePerformanceSnapshot(
            processCpuPercent = processCpuPercent,
            systemCpuPercent = systemCpuPercent,
            availableProcessors = processors,
            physicalMemoryRssBytes = cachedRssBytes,
            jvmHeapUsedBytes = heap.used.coerceAtLeast(0L),
            jvmHeapCommittedBytes = heap.committed.coerceAtLeast(0L),
            jvmHeapMaxBytes = heap.max.coerceAtLeast(0L),
            jvmNonHeapUsedBytes = nonHeap.used.coerceAtLeast(0L),
            jvmNonHeapCommittedBytes = nonHeap.committed.coerceAtLeast(0L)
        )
    }

    private fun readSystemRssBytes(): Long {
        return try {
            val pid = ProcessHandle.current().pid()
            when {
                isMacOs -> {
                    val process = ProcessBuilder("ps", "-o", "rss=", "-p", pid.toString()).start()
                    val output = process.inputStream.bufferedReader().use { it.readText().trim() }
                    process.waitFor(500, TimeUnit.MILLISECONDS)
                    val kb = output.toLongOrNull() ?: 0L
                    kb * 1024L
                }
                isLinux -> {
                    val statusFile = File("/proc/self/status")
                    if (statusFile.exists()) {
                        statusFile.useLines { lines ->
                            val line = lines.firstOrNull { it.startsWith("VmRSS:") }
                            val kb = line?.substringAfter("VmRSS:")?.trim()?.substringBefore(" ")?.toLongOrNull() ?: 0L
                            kb * 1024L
                        }
                    } else 0L
                }
                else -> 0L
            }
        } catch (_: Throwable) {
            0L
        }
    }

    fun trimMemory(): Pair<RuntimePerformanceSnapshot, Long> {
        val before = currentSnapshot()
        System.gc()
        cachedRssBytes = 0L
        val after = currentSnapshot()
        val freedMb = (before.heapUsedMb - after.heapUsedMb).coerceAtLeast(0L)
        return after to freedMb
    }
}

object RuntimeMemoryTracker {
    fun currentSnapshot(): RuntimeMemorySnapshot = RuntimePerformanceTracker.currentSnapshot().toMemorySnapshot()
    fun trimMemory(): Pair<RuntimeMemorySnapshot, Long> {
        val (perfSnapshot, freedMb) = RuntimePerformanceTracker.trimMemory()
        return perfSnapshot.toMemorySnapshot() to freedMb
    }
}
