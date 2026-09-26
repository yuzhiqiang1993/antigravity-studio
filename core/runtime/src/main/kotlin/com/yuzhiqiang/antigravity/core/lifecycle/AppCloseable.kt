package com.yuzhiqiang.antigravity.core.lifecycle

/**
 * 桌面应用可清理/可关闭资源组件的标准生命周期接口。
 *
 * 各业务模块与表现层通过实现此接口或调用伴生工厂向 [AppLifecycle] 注册自身清理逻辑，
 * 阻断 [AppLifecycle] 向各高层模块（network, proxy, services, ui）的反向依赖。
 */
interface AppCloseable {
    /** 组件标识名称，用于日志记录与幂等去重 */
    val name: String get() = javaClass.simpleName

    /**
     * 退出清理执行优先级（数值越大越先执行）。
     * 典型分级：
     * - 100: UI 运行时 (AppRuntime)
     * - 90: 系统与宿主文件/进程监听器 (HostFileWatcher, HostProcessWatcher)
     * - 80: 本地代理网关服务 (LocalProxyServer)
     * - 70: 本地持久化数据库 (ActivityDatabaseManager)
     * - 50: 认证与鉴权服务 (GoogleAuthService)
     * - 40: 网络 HTTP 连接池 (StudioHttpClientFactory, AccountHttpClientRegistry)
     * - 30: 跨宿主同步广播 (SessionHostSyncService)
     */
    val priority: Int get() = 0

    /** 单项清理超时上限（毫秒）；<= 0 表示无额外线程超时包裹 */
    val timeoutMs: Long get() = 0L

    /** 执行资源释放与关闭 */
    suspend fun close()

    companion object {
        fun of(
            name: String,
            priority: Int = 0,
            timeoutMs: Long = 0L,
            action: suspend () -> Unit
        ): AppCloseable = object : AppCloseable {
            override val name: String = name
            override val priority: Int = priority
            override val timeoutMs: Long = timeoutMs
            override suspend fun close() = action()
        }
    }
}
