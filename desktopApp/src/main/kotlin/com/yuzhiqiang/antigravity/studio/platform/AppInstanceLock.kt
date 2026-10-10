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
    private const val LOCK_FILE_NAME = "app.lock"

    private var lockChannel: FileChannel? = null
    private var fileLock: FileLock? = null

    /** 当前进程是否成功持有单实例排他锁（即作为主实例运行）。 */
    val isLockHeld: Boolean
        @Synchronized get() = fileLock != null && fileLock?.isValid == true

    /**
     * 尝试获取当前数据目录下的单实例文件排他锁。
     *
     * @param customLockFile 可选的自定义锁文件（供单元测试安全隔离）。
     * @return 若成功获得排他锁返回 true；若已被同目录下的其它实例持有返回 false。
     */
    @Synchronized
    fun tryAcquire(customLockFile: java.io.File? = null): Boolean {
        return try {
            val file = customLockFile ?: AppDataPaths.resolve(LOCK_FILE_NAME)
            file.parentFile?.mkdirs()
            val channel = RandomAccessFile(file, "rw").channel
            val lock = channel.tryLock()
            if (lock != null) {
                lockChannel = channel
                fileLock = lock
                AppLog.d(TAG) { "单实例排他锁获取成功: ${file.absolutePath}" }
                true
            } else {
                channel.close()
                AppLog.w(TAG) { "已有相同数据目录的 Studio 实例正在运行，获取锁失败" }
                false
            }
        } catch (e: Exception) {
            AppLog.w(TAG, e) { "尝试获取单实例锁异常，安全放行" }
            true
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
