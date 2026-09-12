package com.yuzhiqiang.antigravity.core.lifecycle

import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.events.HostFileWatcher
import com.yuzhiqiang.antigravity.services.events.HostProcessWatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull
import org.koin.core.context.GlobalContext
import java.util.concurrent.atomic.AtomicBoolean

/**
 * 桌面应用全局资源生命周期协调器：
 * 负责退出时的幂等安全清理（单项失败不阻断其余清理，带合理超时防挂起）。
 */
object AppLifecycle {
    private const val TAG = "AppLifecycle"
    private val isShuttingDown = AtomicBoolean(false)

    fun shutdown() {
        if (!isShuttingDown.compareAndSet(false, true)) return
        AppLog.i(TAG) { "开始执行全局资源清理..." }

        // 1. 停止跨进程事件监听
        safeRun("HostFileWatcher") { HostFileWatcher.stop() }
        safeRun("HostProcessWatcher") { HostProcessWatcher.stop() }

        // 2. 停止本地代理服务
        val koin = GlobalContext.getOrNull()
        val proxyServer = koin?.getOrNull<LocalProxyServer>()
        if (proxyServer != null) {
            safeRun("LocalProxyServer", timeoutMs = 2000L) {
                runBlocking(Dispatchers.IO) {
                    withTimeoutOrNull(1800L) {
                        proxyServer.stop()
                    }
                }
            }
        }

        // 3. 刷盘未入库的活动日志
        safeRun("ActivityDatabaseManager.flush", timeoutMs = 1500L) {
            runBlocking(Dispatchers.IO) {
                withTimeoutOrNull(1200L) {
                    ActivityDatabaseManager.flush()
                }
            }
        }

        // 4. 关闭 Google 认证服务
        val authService = koin?.getOrNull<GoogleAuthService>()
        if (authService != null) {
            safeRun("GoogleAuthService") { authService.close() }
        }

        // 5. 关闭所有共享 HTTP 客户端
        safeRun("StudioHttpClientFactory") { StudioHttpClientFactory.closeAll() }

        AppLog.i(TAG) { "全局资源清理完成" }
    }

    private fun safeRun(stepName: String, timeoutMs: Long = 0L, action: () -> Unit) {
        try {
            if (timeoutMs > 0) {
                val thread = Thread({
                    try {
                        action()
                    } catch (t: Throwable) {
                        AppLog.w(TAG, t) { "[$stepName] 清理发生异常" }
                    }
                }, "lifecycle-cleanup-$stepName")
                thread.start()
                thread.join(timeoutMs)
                if (thread.isAlive) {
                    AppLog.w(TAG) { "[$stepName] 清理超时 (${timeoutMs}ms)，强制跳过" }
                }
            } else {
                action()
            }
        } catch (t: Throwable) {
            AppLog.w(TAG, t) { "[$stepName] 清理失败" }
        }
    }
}
