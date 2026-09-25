package com.yuzhiqiang.antigravity.core.lifecycle

import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.atomic.AtomicBoolean

/**
 * 桌面应用全局资源生命周期协调器：
 * 负责退出时的幂等安全清理（单项失败不阻断其余清理，带合理超时防挂起）。
 * 遵循生命周期反转原则，各子模块通过 [AppCloseable] 注册自身清理逻辑。
 */
object AppLifecycle {
    private const val TAG = "AppLifecycle"
    private val isShuttingDown = AtomicBoolean(false)
    private val closeables = CopyOnWriteArrayList<AppCloseable>()

    fun register(closeable: AppCloseable) {
        val shouldCloseImmediately: Boolean
        synchronized(this) {
            if (isShuttingDown.get()) {
                shouldCloseImmediately = true
            } else {
                closeables.removeIf { it.name == closeable.name }
                closeables.add(closeable)
                shouldCloseImmediately = false
            }
        }
        if (shouldCloseImmediately) {
            safeClose(closeable)
        }
    }

    fun registerRuntime(closeable: AppCloseable) {
        register(closeable)
    }

    @Synchronized
    fun unregister(name: String) {
        closeables.removeIf { it.name == name }
    }

    @Synchronized
    fun unregister(closeable: AppCloseable) {
        closeables.remove(closeable)
    }

    @Synchronized
    fun resetForTesting() {
        isShuttingDown.set(false)
        closeables.clear()
    }

    fun shutdown() {
        if (!isShuttingDown.compareAndSet(false, true)) return
        AppLog.i(TAG) { "开始执行全局资源清理..." }

        val sorted = synchronized(this) {
            closeables.toList().sortedByDescending { it.priority }
        }

        for (closeable in sorted) {
            safeClose(closeable)
        }

        AppLog.i(TAG) { "全局资源清理完成" }
    }

    private fun safeClose(closeable: AppCloseable) {
        val stepName = closeable.name
        val timeoutMs = closeable.timeoutMs
        try {
            if (timeoutMs > 0) {
                val thread = Thread({
                    try {
                        runBlocking(Dispatchers.IO) {
                            withTimeoutOrNull(timeoutMs) {
                                closeable.close()
                            }
                        }
                    } catch (_: InterruptedException) {
                        AppLog.d(TAG) { "[$stepName] 清理线程被中断" }
                    } catch (t: Throwable) {
                        AppLog.w(TAG, t) { "[$stepName] 清理发生异常" }
                    }
                }, "lifecycle-cleanup-$stepName").apply {
                    isDaemon = true
                }
                thread.start()
                thread.join(timeoutMs)
                if (thread.isAlive) {
                    thread.interrupt()
                    AppLog.w(TAG) { "[$stepName] 清理超时 (${timeoutMs}ms)，已尝试中断并强制跳过" }
                }
            } else {
                runBlocking(Dispatchers.IO) {
                    closeable.close()
                }
            }
        } catch (e: InterruptedException) {
            Thread.currentThread().interrupt()
            AppLog.w(TAG, e) { "[$stepName] 清理等待被中断" }
        } catch (t: Throwable) {
            AppLog.w(TAG, t) { "[$stepName] 清理失败" }
        }
    }
}
