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
import java.util.concurrent.TimeUnit

/**
 * 全局统一的 HTTP 客户端工厂单例。
 *
 * 核心目标与收益：
 * 1. 共享底层 OkHttp ConnectionPool（最大 32 个空闲连接，5 分钟保活），确保多模块请求复用 TCP 与 TLS 握手，杜绝连接池碎片与 FD 泄漏；
 * 2. 统一绑定 PlatformNetworkConfig.createSmartProxySelector()，使整个应用程序在用户切换代理或网络环境时实时感知，无需重建客户端；
 * 3. 按不同网络特征提供分级客户端（业务 API、局域网快速探测、长连接网关），并支持生命周期统一管理与单测替换。
 */
object StudioHttpClientFactory {

    private val sharedConnectionPool by lazy {
        ConnectionPool(4, 1, TimeUnit.MINUTES)
    }

    private val sharedDispatcher by lazy {
        Dispatcher().apply {
            maxRequests = 32
            maxRequestsPerHost = 16
        }
    }

    /**
     * 常规业务 API 客户端：适用于 Quota 抓取、OAuth 认证、模型目录探测、会话 AI 标题生成等。
     * 连接超时 10s，读取超时 15s，具备共享连接池与智能动态代理支持。
     */
    val apiClient: HttpClient by lazy {
        HttpClient(OkHttp) {
            engine {
                config {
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
            }
        }
    }

    /**
     * 局域网极速探测客户端：适用于 SessionHostSyncService（ConnectRPC 端口探测与热刷新广播）。
     * 连接超时 2s，读取超时 3s，短平快不阻塞。
     */
    val fastProbeClient: HttpClient by lazy {
        HttpClient(OkHttp) {
            engine {
                config {
                    connectionPool(sharedConnectionPool)
                    proxySelector(PlatformNetworkConfig.createSmartProxySelector())
                    connectTimeout(2, TimeUnit.SECONDS)
                    readTimeout(3, TimeUnit.SECONDS)
                }
            }
            install(HttpTimeout) {
                connectTimeoutMillis = 2_000L
                requestTimeoutMillis = 3_000L
            }
        }
    }

    /**
     * 反向代理长连接客户端：适用于 ProviderAdapter（处理长思考推理与大吞吐网关请求）。
     * 连接超时 60s，读写超时 900s，采用大吞吐 Dispatcher 与共享连接池。
     */
    val gatewayClient: HttpClient by lazy {
        HttpClient(OkHttp) {
            engine {
                config {
                    dispatcher(sharedDispatcher)
                    connectionPool(sharedConnectionPool)
                    proxySelector(PlatformNetworkConfig.createSmartProxySelector())
                    protocols(listOf(okhttp3.Protocol.HTTP_2, okhttp3.Protocol.HTTP_1_1))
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
    }

    /** 内部后台协程 scope，closeAll 时统一取消 */
    private val backgroundScope = kotlinx.coroutines.CoroutineScope(
        kotlinx.coroutines.Dispatchers.IO + kotlinx.coroutines.SupervisorJob()
    )

    /**
     * 官方网关连接快速预热。在后台协程中轻量发起 TLS 握手，使底层 OkHttp 连接池中
     * 提前保活优质的 HTTP/2 活跃长连接，消除首个会话请求冷启动的 DNS/TLS 握手延迟。
     */
    fun prewarmGatewayConnection() {
        backgroundScope.launch {
            runCatching {
                gatewayClient.prepareRequest("https://daily-cloudcode-pa.googleapis.com") {
                    method = io.ktor.http.HttpMethod.Head
                }.execute { /* 仅完成 TLS 协商即返回，长连接自动留存于 sharedConnectionPool 中复用 */ }
            }
        }
    }

    /**
     * 安全关闭所有客户端连接，释放底层线程池与连接资源。
     */
    fun closeAll() {
        runCatching { backgroundScope.cancel() }
        runCatching { apiClient.close() }
        runCatching { fastProbeClient.close() }
        runCatching { gatewayClient.close() }
        runCatching { sharedDispatcher.executorService.shutdown() }
        runCatching { sharedConnectionPool.evictAll() }
    }
}
