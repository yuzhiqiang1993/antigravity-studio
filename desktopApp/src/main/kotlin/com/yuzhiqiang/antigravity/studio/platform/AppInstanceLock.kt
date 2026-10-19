package com.yuzhiqiang.antigravity.studio.platform

import com.yuzhiqiang.antigravity.core.platform.AppDataPaths
import com.yuzhiqiang.antigravity.logging.AppLog
import java.io.RandomAccessFile
import java.nio.channels.FileChannel
import java.nio.channels.FileLock

/**
 * 桌面端应用单实例文件锁（内核级自动释放，杜绝多进程冲突与端口/配置踩踏）。
 */
object AppInstanceLock {
    private const val TAG = "AppInstanceLock"
    private const val LOCK_FILE_NAME = "app-cmp.lock"
    private const val RETRY_INTERVAL_MS = 120L

    private var lockChannel: FileChannel? = null
    private var fileLock: FileLock? = null

    /** 当前进程是否成功持有单实例排他锁（即作为主实例运行）。 */
    val isLockHeld: Boolean
        @Synchronized get() = fileLock != null && fileLock?.isValid == true

    /**
     * 尝试获取当前数据目录下的单实例文件排他锁。
     *
     * 前实例退出时清理链路可能耗时数秒，期间锁仍被持有。若此处立即失败，
     * 用户快速点击图标会误判为"已有实例"并退出，因此保留短暂重试窗口。
     *
     * @param customLockFile 可选的自定义锁文件（供单元测试安全隔离）。
     * @param waitMs 首次获取失败后的等待时长；等待期间前实例释放锁则直接接管。
     * @return 若成功获得排他锁返回 true；若已被同目录下的其它实例持有返回 false。
     */
    @Synchronized
    fun tryAcquire(customLockFile: java.io.File? = null, waitMs: Long = 0L): Boolean {
        if (acquireOnce(customLockFile)) return true
        if (waitMs <= 0L) return false

        val deadline = System.currentTimeMillis() + waitMs
        while (System.currentTimeMillis() < deadline) {
            try {
                Thread.sleep(RETRY_INTERVAL_MS)
            } catch (_: InterruptedException) {
                Thread.currentThread().interrupt()
                return false
            }
            if (acquireOnce(customLockFile)) return true
        }
        return false
    }

    private fun acquireOnce(customLockFile: java.io.File?): Boolean {
        var channel: FileChannel? = null
        var acquired = false
        return try {
            val file = customLockFile ?: AppDataPaths.resolve(LOCK_FILE_NAME)
            file.parentFile?.mkdirs()
            channel = RandomAccessFile(file, "rw").channel
            val lock = channel.tryLock()
            if (lock != null) {
                lockChannel = channel
                fileLock = lock
                acquired = true
                AppLog.d(TAG) { "单实例排他锁获取成功: ${file.absolutePath}" }
                true
            } else {
                AppLog.w(TAG) { "已有相同数据目录的 Studio 实例正在运行，获取锁失败" }
                false
            }
        } catch (e: Exception) {
            // 锁机制失效时必须拒绝启动：放行会让多实例并存，进而争抢同一代理端口与配置文件。
            // 多实例导致的后果（代理静默失效、配置互相覆盖）比启动失败更难排查，因此这里选择保守拒绝。
            AppLog.w(TAG, e) { "尝试获取单实例锁异常，拒绝启动以避免多实例冲突" }
            false
        } finally {
            // 未接管的 channel 必须关闭：重试循环会反复进入此方法，泄漏会累积文件描述符。
            if (!acquired) {
                try {
                    channel?.close()
                } catch (_: Exception) {
                }
            }
        }
    }

    /**
     * 显式释放锁并关闭通道（进程退出时内核也会自动释放）。
     */
    @Synchronized
    fun release() {
        try {
            fileLock?.release()
            lockChannel?.close()
        } catch (_: Exception) {
        } finally {
            fileLock = null
            lockChannel = null
        }
    }
}
