package com.yuzhiqiang.antigravity.core.lifecycle

import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.network.AccountHttpClientRegistry
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.events.HostFileWatcher
import com.yuzhiqiang.antigravity.services.events.HostProcessWatcher
import com.yuzhiqiang.antigravity.ui.presentation.AppRuntime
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

    private var runtime: AppRuntime? = null

    @Synchronized
    fun registerRuntime(value: AppRuntime) {
        if (isShuttingDown.get()) value.close() else runtime = value
    }

    private fun closeRuntime() {
        val existing = synchronized(this) {
            runtime.also { runtime = null }
        }
        // 不设置会截断凭据回滚的硬超时；托盘退出在 IO 线程执行，UI 仍可调度清理。
        runBlocking(Dispatchers.IO) { existing?.closeAndJoin() }
    }

    @Synchronized
    fun resetForTesting() {
        isShuttingDown.set(false)
        runtime = null
    }

    fun shutdown() {
        if (!isShuttingDown.compareAndSet(false, true)) return
        AppLog.i(TAG) { "开始执行全局资源清理..." }

        // 先停止已经创建的后台生产者；退出时禁止从 DI 新建 ViewModel。
        safeRun("AppRuntime") { closeRuntime() }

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

        // 4. 刷盘并关闭活动日志数据库
        safeRun("ActivityDatabaseManager.close", timeoutMs = 2000L) {
            runBlocking(Dispatchers.IO) {
                withTimeoutOrNull(1800L) {
                    ActivityDatabaseManager.close()
                }
            }
        }

        // 5. 关闭 Google 认证服务
        val authService = koin?.getOrNull<GoogleAuthService>()
        if (authService != null) {
            safeRun("GoogleAuthService") { authService.close() }
        }

        // 6. 关闭所有 HTTP 客户端连接池（共享与多账号专属代理池）
        safeRun("StudioHttpClientFactory") { StudioHttpClientFactory.closeAll() }
        safeRun("AccountHttpClientRegistry") { AccountHttpClientRegistry.closeAll() }

        // 7. 关闭跨宿主会话同步广播作用域
        safeRun("SessionHostSyncService") {
            com.yuzhiqiang.antigravity.session.data.sync.SessionHostSyncService.close()
        }

        AppLog.i(TAG) { "全局资源清理完成" }
    }

    private fun safeRun(stepName: String, timeoutMs: Long = 0L, action: () -> Unit) {
        try {
            if (timeoutMs > 0) {
                val thread = Thread({
                    try {
                        action()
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
                action()
            }
        } catch (t: Throwable) {
            AppLog.w(TAG, t) { "[$stepName] 清理失败" }
        }
    }
}
