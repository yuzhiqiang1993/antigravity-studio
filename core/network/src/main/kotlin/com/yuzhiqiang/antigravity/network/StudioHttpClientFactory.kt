package com.yuzhiqiang.antigravity.network

import io.ktor.client.HttpClient
import io.ktor.client.engine.okhttp.OkHttp
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.serialization.kotlinx.json.json
import kotlinx.serialization.json.Json
import io.ktor.client.request.prepareRequest
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import okhttp3.ConnectionPool
import okhttp3.Dispatcher
import java.util.concurrent.ExecutorService
import java.util.concurrent.SynchronousQueue
import java.util.concurrent.ThreadFactory
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

/**
 * 全局统一的 HTTP 客户端工厂单例。
 *
 * 核心目标与收益：
 * 1. 共享底层 OkHttp ConnectionPool（最大 64 个空闲连接，10 分钟保活），确保多模块请求在工具执行/构思间隙后仍能复用 TCP 与 TLS 握手，杜绝连接池碎片与冷启动延迟；
 * 2. 统一绑定 PlatformNetworkConfig.createSmartProxySelector()，使整个应用程序在用户切换代理或网络环境时实时感知，无需重建客户端；
 * 3. 按不同网络特征提供分级客户端（业务 API、局域网快速探测、开启 HTTP/2 Ping 心跳的长连接网关），并支持生命周期统一管理与单测替换；
 * 4. 统一全局共享有界线程池，限制空闲工作线程超时快速退场（15秒），杜绝上百个无界 Dispatcher 悬挂线程消耗内存。
 */
object StudioHttpClientFactory {

    const val SHARED_POOL_MAX_IDLE_CONNECTIONS = 64
    const val SHARED_POOL_KEEP_ALIVE_MINUTES = 10L
    const val GATEWAY_HTTP2_PING_INTERVAL_SECONDS = 30L
    const val SHARED_DISPATCHER_MAX_REQUESTS = 128
    const val SHARED_DISPATCHER_MAX_REQUESTS_PER_HOST = 64

    private val lock = Any()

    @Volatile
    private var _sharedConnectionPool: ConnectionPool? = null
    private val sharedConnectionPool: ConnectionPool
        get() = _sharedConnectionPool ?: synchronized(lock) {
            _sharedConnectionPool ?: ConnectionPool(
                SHARED_POOL_MAX_IDLE_CONNECTIONS,
                SHARED_POOL_KEEP_ALIVE_MINUTES,
                TimeUnit.MINUTES
            ).also { _sharedConnectionPool = it }
        }

    @Volatile
    private var _sharedExecutorService: ExecutorService? = null
    val sharedExecutorService: ExecutorService
        get() = _sharedExecutorService ?: synchronized(lock) {
            _sharedExecutorService ?: ThreadPoolExecutor(
                0,
                SHARED_DISPATCHER_MAX_REQUESTS,
                15L,
                TimeUnit.SECONDS,
                SynchronousQueue(),
                ThreadFactory { runnable ->
                    Thread(runnable, "studio-okhttp-worker").apply {
                        isDaemon = true
                    }
                }
            ).also { _sharedExecutorService = it }
        }

    @Volatile
    private var _sharedDispatcher: Dispatcher? = null
    private val sharedDispatcher: Dispatcher
        get() = _sharedDispatcher ?: synchronized(lock) {
            _sharedDispatcher ?: Dispatcher(sharedExecutorService).apply {
                maxRequests = SHARED_DISPATCHER_MAX_REQUESTS
                maxRequestsPerHost = SHARED_DISPATCHER_MAX_REQUESTS_PER_HOST
            }.also { _sharedDispatcher = it }
        }

    internal val currentConnectionPoolForTesting: ConnectionPool
        get() = sharedConnectionPool

    internal val currentDispatcherForTesting: Dispatcher
        get() = sharedDispatcher

    @Volatile
    private var _apiClient: HttpClient? = null
    val apiClient: HttpClient
        get() = _apiClient ?: synchronized(lock) {
            _apiClient ?: buildApiClient().also { _apiClient = it }
        }

    @Volatile
    private var _fastProbeClient: HttpClient? = null
    val fastProbeClient: HttpClient
        get() = _fastProbeClient ?: synchronized(lock) {
            _fastProbeClient ?: buildFastProbeClient().also { _fastProbeClient = it }
        }

    @Volatile
    private var _gatewayClient: HttpClient? = null
    val gatewayClient: HttpClient
        get() = _gatewayClient ?: synchronized(lock) {
            _gatewayClient ?: buildGatewayClient().also { _gatewayClient = it }
        }

    @Volatile
    private var _backgroundScope: kotlinx.coroutines.CoroutineScope? = null
    private val backgroundScope: kotlinx.coroutines.CoroutineScope
        get() = _backgroundScope ?: synchronized(lock) {
            _backgroundScope ?: kotlinx.coroutines.CoroutineScope(
                kotlinx.coroutines.Dispatchers.IO + kotlinx.coroutines.SupervisorJob()
            ).also { _backgroundScope = it }
        }

    private fun buildApiClient(): HttpClient = HttpClient(OkHttp) {
        engine {
            config {
                dispatcher(sharedDispatcher)
                connectionPool(sharedConnectionPool)
                proxySelector(PlatformNetworkConfig.createSmartProxySelector())
                retryOnConnectionFailure(true)
                connectTimeout(10, TimeUnit.SECONDS)
                readTimeout(15, TimeUnit.SECONDS)
            }
        }
        install(HttpTimeout) {
            connectTimeoutMillis = 10_000L
            requestTimeoutMillis = 15_000L
            socketTimeoutMillis = 15_000L
        }
    }

    private fun buildFastProbeClient(): HttpClient = HttpClient(OkHttp) {
        engine {
            config {
                dispatcher(sharedDispatcher)
                connectionPool(sharedConnectionPool)
                proxySelector(PlatformNetworkConfig.createSmartProxySelector())
                connectTimeout(2, TimeUnit.SECONDS)
                readTimeout(3, TimeUnit.SECONDS)
            }
        }
        install(HttpTimeout) {
            connectTimeoutMillis = 2_000L
            requestTimeoutMillis = 3_000L
            socketTimeoutMillis = 3_000L
        }
    }

    private fun buildGatewayClient(): HttpClient = HttpClient(OkHttp) {
        engine {
            config {
                dispatcher(sharedDispatcher)
                connectionPool(sharedConnectionPool)
                proxySelector(PlatformNetworkConfig.createSmartProxySelector())
                protocols(listOf(okhttp3.Protocol.HTTP_2, okhttp3.Protocol.HTTP_1_1))
                pingInterval(GATEWAY_HTTP2_PING_INTERVAL_SECONDS, TimeUnit.SECONDS)
                retryOnConnectionFailure(true)
                connectTimeout(15, TimeUnit.SECONDS)
                readTimeout(900, TimeUnit.SECONDS)
                writeTimeout(900, TimeUnit.SECONDS)
            }
        }
        install(HttpTimeout) {
            connectTimeoutMillis = 15_000L
            requestTimeoutMillis = 900_000L
            socketTimeoutMillis = 900_000L
        }
        install(io.ktor.client.plugins.HttpRequestRetry) {
            noRetry()
        }
        install(ContentNegotiation) {
            json(Json {
                ignoreUnknownKeys = true
                isLenient = true
                encodeDefaults = true
            })
        }
    }

    /**
     * 网关连接快速预热。在后台协程中轻量发起 TLS 握手，使底层 OkHttp 连接池中
     * 提前保活优质的 HTTP/2 活跃长连接，消除首个会话请求冷启动的 DNS/TLS 握手延迟。
     */
    fun prewarmGatewayConnection(url: String) {
        backgroundScope.launch {
            runCatching {
                gatewayClient.prepareRequest(url) {
                    method = io.ktor.http.HttpMethod.Head
                }.execute { /* 仅完成 TLS 协商即返回，长连接自动留存于 sharedConnectionPool 中复用 */ }
            }.onFailure { error ->
                if (error !is kotlinx.coroutines.CancellationException) {
                    // 弱网或无网络环境下预热失败属正常预期，安静降级
                }
            }
        }
    }

    /**
     * 安全关闭所有客户端连接，释放底层线程池与连接资源。
     */
    fun closeAll() = synchronized(lock) {
        val scope = _backgroundScope
        val api = _apiClient
        val fast = _fastProbeClient
        val gw = _gatewayClient
        val dispatcher = _sharedDispatcher
        val pool = _sharedConnectionPool
        val executor = _sharedExecutorService

        _backgroundScope = null
        _apiClient = null
        _fastProbeClient = null
        _gatewayClient = null
        _sharedDispatcher = null
        _sharedConnectionPool = null
        _sharedExecutorService = null

        runCatching { scope?.cancel() }
        runCatching { api?.close() }
        runCatching { fast?.close() }
        runCatching { gw?.close() }
        runCatching { dispatcher?.executorService?.shutdown() }
        runCatching { executor?.shutdown() }
        runCatching { pool?.evictAll() }
    }
}
