package com.yuzhiqiang.antigravity.ui.presentation

import java.lang.management.ManagementFactory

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

    /**
     * 进程整机归一化 CPU 占用百分比（0.0% ~ 100.0%）。
     * 真实反映本进程占整台计算机全部多核心总算力的实际比例。
     */
    val processNormalizedCpuPercent: Double = (processCpuPercent / availableProcessors.coerceAtLeast(1)).coerceAtLeast(0.0)

    val formattedProcessCpu: String = String.format("%.1f%%", processCpuPercent.coerceAtLeast(0.0))
    val formattedNormalizedCpu: String = String.format("%.1f%%", processNormalizedCpuPercent)
    val formattedSystemCpu: String = String.format("%.1f%%", systemCpuPercent.coerceAtLeast(0.0))
}

@com.sun.jna.Structure.FieldOrder(
    "virtual_size",
    "resident_size",
    "resident_size_max",
    "user_time",
    "system_time",
    "policy",
    "suspend_count"
)
open class MachTaskBasicInfo : com.sun.jna.Structure() {
    @JvmField var virtual_size: Long = 0L
    @JvmField var resident_size: Long = 0L
    @JvmField var resident_size_max: Long = 0L
    @JvmField var user_time: Long = 0L
    @JvmField var system_time: Long = 0L
    @JvmField var policy: Int = 0
    @JvmField var suspend_count: Int = 0

    override fun getFieldOrder(): List<String> = listOf(
        "virtual_size",
        "resident_size",
        "resident_size_max",
        "user_time",
        "system_time",
        "policy",
        "suspend_count"
    )
}

internal interface MacNativeLib : com.sun.jna.Library {
    fun mach_task_self(): Int
    fun task_info(
        targetTask: Int,
        flavor: Int,
        taskInfoOut: com.sun.jna.Pointer,
        taskInfoCount: com.sun.jna.ptr.IntByReference
    ): Int

    companion object {
        val INSTANCE: MacNativeLib? by lazy {
            try {
                com.sun.jna.Native.load("c", MacNativeLib::class.java)
            } catch (_: Throwable) {
                null
            }
        }
    }
}

internal interface LinuxNativeLib : com.sun.jna.Library {
    fun open(pathname: String, flags: Int): Int
    fun read(fd: Int, buf: ByteArray, count: Long): Long
    fun close(fd: Int): Int
    fun getpagesize(): Int

    companion object {
        val INSTANCE: LinuxNativeLib? by lazy {
            try {
                com.sun.jna.Native.load("c", LinuxNativeLib::class.java)
            } catch (_: Throwable) {
                null
            }
        }
    }
}

/**
 * 隔离 JDK 专有的 com.sun.management.OperatingSystemMXBean。
 * 避免 RuntimePerformanceTracker 在类加载与字节码验证期间因缺少 jdk.management 模块而触发致命 NoClassDefFoundError。
 */
private object SunManagementBridge {
    private val sunOsBean: com.sun.management.OperatingSystemMXBean? by lazy {
        try {
            ManagementFactory.getPlatformMXBean(com.sun.management.OperatingSystemMXBean::class.java)
        } catch (_: Throwable) {
            null
        }
    }

    fun getProcessCpuLoad(): Double {
        return try {
            sunOsBean?.processCpuLoad ?: -1.0
        } catch (_: Throwable) {
            -1.0
        }
    }

    fun getSystemCpuLoad(): Double {
        return try {
            sunOsBean?.cpuLoad ?: -1.0
        } catch (_: Throwable) {
            -1.0
        }
    }
}

object RuntimePerformanceTracker {
    private val osNameLower: String by lazy {
        System.getProperty("os.name", "").lowercase()
    }

    private val isMacOs: Boolean by lazy {
        osNameLower.contains("mac") || osNameLower.contains("darwin")
    }

    private val isLinux: Boolean by lazy {
        osNameLower.contains("linux")
    }

    @Volatile
    private var cachedRssBytes: Long = 0L
    @Volatile
    private var lastRssSampleTime: Long = 0L

    fun currentSnapshot(): RuntimePerformanceSnapshot {
        return try {
            collectSnapshot()
        } catch (_: Throwable) {
            fallbackSnapshot()
        }
    }

    private fun collectSnapshot(): RuntimePerformanceSnapshot {
        val processors = Runtime.getRuntime().availableProcessors().coerceAtLeast(1)

        val rawProcessCpu = try {
            SunManagementBridge.getProcessCpuLoad()
        } catch (_: Throwable) {
            -1.0
        }

        // 平台对齐：macOS 活动监视器采用单核累进制（Per-Core，最大 processors * 100%）；
        // Windows 任务管理器 / Linux 默认采用整机归一化（最大 100%）
        val processCpuPercent = if (rawProcessCpu >= 0.0) {
            if (isMacOs) (rawProcessCpu * processors * 100.0) else (rawProcessCpu * 100.0)
        } else 0.0

        val rawSystemCpu = try {
            SunManagementBridge.getSystemCpuLoad()
        } catch (_: Throwable) {
            -1.0
        }
        val systemCpuPercent = if (rawSystemCpu >= 0.0) (rawSystemCpu * 100.0) else 0.0

        val memoryMetrics = readMemoryMetrics()

        val now = System.currentTimeMillis()
        if (now - lastRssSampleTime > 1500L || cachedRssBytes <= 0L) {
            cachedRssBytes = readSystemRssBytes()
            lastRssSampleTime = now
        }

        return RuntimePerformanceSnapshot(
            processCpuPercent = processCpuPercent,
            systemCpuPercent = systemCpuPercent,
            availableProcessors = processors,
            physicalMemoryRssBytes = cachedRssBytes,
            jvmHeapUsedBytes = memoryMetrics.heapUsedBytes,
            jvmHeapCommittedBytes = memoryMetrics.heapCommittedBytes,
            jvmHeapMaxBytes = memoryMetrics.heapMaxBytes,
            jvmNonHeapUsedBytes = memoryMetrics.nonHeapUsedBytes,
            jvmNonHeapCommittedBytes = memoryMetrics.nonHeapCommittedBytes
        )
    }

    private class JvmMemoryMetrics(
        val heapUsedBytes: Long,
        val heapCommittedBytes: Long,
        val heapMaxBytes: Long,
        val nonHeapUsedBytes: Long,
        val nonHeapCommittedBytes: Long
    )

    private fun readMemoryMetrics(): JvmMemoryMetrics {
        return try {
            val memBean = ManagementFactory.getMemoryMXBean()
            val heap = memBean.heapMemoryUsage
            val nonHeap = memBean.nonHeapMemoryUsage
            JvmMemoryMetrics(
                heapUsedBytes = heap.used.coerceAtLeast(0L),
                heapCommittedBytes = heap.committed.coerceAtLeast(0L),
                heapMaxBytes = heap.max.coerceAtLeast(0L),
                nonHeapUsedBytes = nonHeap.used.coerceAtLeast(0L),
                nonHeapCommittedBytes = nonHeap.committed.coerceAtLeast(0L)
            )
        } catch (_: Throwable) {
            // 降级使用 Runtime 基础堆内存
            val runtime = Runtime.getRuntime()
            val total = runtime.totalMemory()
            val free = runtime.freeMemory()
            val max = runtime.maxMemory()
            val used = (total - free).coerceAtLeast(0L)
            JvmMemoryMetrics(
                heapUsedBytes = used,
                heapCommittedBytes = total,
                heapMaxBytes = max.coerceAtLeast(total),
                nonHeapUsedBytes = 0L,
                nonHeapCommittedBytes = 0L
            )
        }
    }

    private fun fallbackSnapshot(): RuntimePerformanceSnapshot {
        val runtime = Runtime.getRuntime()
        val total = runtime.totalMemory()
        val free = runtime.freeMemory()
        val max = runtime.maxMemory()
        val used = (total - free).coerceAtLeast(0L)
        return RuntimePerformanceSnapshot(
            availableProcessors = runtime.availableProcessors().coerceAtLeast(1),
            jvmHeapUsedBytes = used,
            jvmHeapCommittedBytes = total,
            jvmHeapMaxBytes = max.coerceAtLeast(total)
        )
    }

    private fun readSystemRssBytes(): Long {
        return when {
            isMacOs -> readMacRssBytes()
            isLinux -> readLinuxRssBytes()
            else -> 0L
        }
    }

    private fun readMacRssBytes(): Long {
        return runCatching {
            val lib = MacNativeLib.INSTANCE ?: return 0L
            val info = MachTaskBasicInfo()
            val count = com.sun.jna.ptr.IntByReference(info.size() / 4)
            val machTaskBasicInfoFlavor = 20
            val ret = lib.task_info(lib.mach_task_self(), machTaskBasicInfoFlavor, info.pointer, count)
            if (ret == 0) {
                info.read()
                info.resident_size
            } else 0L
        }.getOrDefault(0L)
    }

    private fun readLinuxRssBytes(): Long {
        return runCatching {
            val lib = LinuxNativeLib.INSTANCE ?: return 0L
            val fd = lib.open("/proc/self/statm", 0)
            if (fd < 0) return 0L
            try {
                val buf = ByteArray(128)
                val n = lib.read(fd, buf, buf.size.toLong()).toInt()
                if (n <= 0) return 0L
                val parts = buf.decodeToString(0, n).trim().split(' ')
                val residentPages = parts.getOrNull(1)?.toLongOrNull() ?: return 0L
                val pageSize = lib.getpagesize().toLong().coerceAtLeast(4096L)
                residentPages * pageSize
            } finally {
                lib.close(fd)
            }
        }.getOrDefault(0L)
    }

    fun trimMemory(): Pair<RuntimePerformanceSnapshot, Long> {
        return try {
            val before = currentSnapshot()
            System.gc()
            cachedRssBytes = 0L
            val after = currentSnapshot()
            val freedRssMb = (before.displayRssMb - after.displayRssMb).coerceAtLeast(0L)
            val freedHeapMb = (before.heapUsedMb - after.heapUsedMb).coerceAtLeast(0L)
            val freedMb = maxOf(freedRssMb, freedHeapMb)
            after to freedMb
        } catch (_: Throwable) {
            currentSnapshot() to 0L
        }
    }
}
