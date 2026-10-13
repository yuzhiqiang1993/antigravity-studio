package com.yuzhiqiang.antigravity.host.process

import com.sun.jna.platform.win32.Kernel32
import com.sun.jna.platform.win32.Tlhelp32
import com.sun.jna.platform.win32.WinBase
import com.sun.jna.platform.win32.WinDef
import com.yuzhiqiang.antigravity.logging.AppLog

/**
 * Windows 平台进程树关系工具。
 *
 * 核心设计目标：
 * 1. 规避 OpenJDK Windows 平台 [ProcessHandle.parent] 每次调用均全量触发 CreateToolhelp32Snapshot
 *    导致的系统级 O(N^2) 快照风暴（在 500 进程系统下单次宿主扫描引发 250,000 次枚举）；
 * 2. 严禁使用硬编码内存偏移量的裸指针 Hack，使用 JNA Platform 标准类型安全的 [Tlhelp32.PROCESSENTRY32]；
 * 3. 单次全量快照一次性提取 (PID -> ParentPID) 索引，辅以 3 秒 TTL 缓存与并发保护；
 * 4. 非 Windows 平台安全空转或优雅回退，所有异常在内部隔离，杜绝 Native Crash。
 */
object WindowsProcessUtils {

    private const val TAG = "Host/WindowsProcessUtils"
    private const val CACHE_TTL_MILLIS = 3_000L

    private val isWindows = System.getProperty("os.name", "").lowercase().contains("win")

    @Volatile
    private var cachedParentMap: Pair<Long, Map<Long, Long>>? = null
    private val lock = Any()

    /**
     * 主动清空父进程映射缓存（如宿主进程退出或主动刷新时联动失效）。
     */
    fun invalidate() {
        synchronized(lock) {
            cachedParentMap = null
        }
    }

    /**
     * 获取指定进程的父进程 PID。
     */
    fun getParentPid(pid: Long): Long? {
        if (!isWindows) {
            return ProcessHandle.of(pid).flatMap { it.parent() }.map(ProcessHandle::pid).orElse(null)
        }
        return getAllParentPids()[pid]?.takeIf { it > 0L && it != pid }
    }

    /**
     * 获取当前系统全量 (PID -> ParentPID) 映射表。
     *
     * 在 Windows 下通过单次 Toolhelp 快照构建并缓存 3 秒；非 Windows 平台返回空 Map。
     */
    fun getAllParentPids(forceRefresh: Boolean = false): Map<Long, Long> {
        if (!isWindows) return emptyMap()

        val now = System.currentTimeMillis()
        val current = cachedParentMap
        if (!forceRefresh && current != null && (now - current.first) < CACHE_TTL_MILLIS) {
            return current.second
        }

        return synchronized(lock) {
            val lockedNow = System.currentTimeMillis()
            val existing = cachedParentMap
            if (!forceRefresh && existing != null && (lockedNow - existing.first) < CACHE_TTL_MILLIS) {
                existing.second
            } else {
                val fresh = readParentPidsFromSnapshot()
                val completeNow = System.currentTimeMillis()
                cachedParentMap = completeNow to fresh
                fresh
            }
        }
    }

    private fun readParentPidsFromSnapshot(): Map<Long, Long> {
        return runCatching {
            val kernel32 = Kernel32.INSTANCE
            val snapshot = kernel32.CreateToolhelp32Snapshot(
                Tlhelp32.TH32CS_SNAPPROCESS,
                WinDef.DWORD(0L)
            )
            if (snapshot == null || snapshot == WinBase.INVALID_HANDLE_VALUE) {
                AppLog.d(TAG) { "创建 Toolhelp32Snapshot 失败" }
                return emptyMap()
            }

            val map = HashMap<Long, Long>()
            try {
                val entry = Tlhelp32.PROCESSENTRY32.ByReference()
                if (kernel32.Process32First(snapshot, entry)) {
                    do {
                        val pid = entry.th32ProcessID.toLong()
                        val parentPid = entry.th32ParentProcessID.toLong()
                        if (pid > 0L) {
                            map[pid] = parentPid
                        }
                    } while (kernel32.Process32Next(snapshot, entry))
                }
            } finally {
                kernel32.CloseHandle(snapshot)
            }
            map
        }.getOrElse { error ->
            AppLog.d(TAG) { "Toolhelp 快照解析异常: ${error.message}" }
            emptyMap()
        }
    }
}
