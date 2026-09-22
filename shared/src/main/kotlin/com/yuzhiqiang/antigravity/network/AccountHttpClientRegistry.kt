package com.yuzhiqiang.antigravity.network

import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import io.ktor.client.HttpClient
import io.ktor.client.engine.okhttp.OkHttp
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.serialization.kotlinx.json.json
import kotlinx.serialization.json.Json
import okhttp3.Authenticator
import okhttp3.ConnectionPool
import okhttp3.Credentials
import okhttp3.Dispatcher
import okhttp3.Route
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.ProxySelector
import java.net.SocketAddress
import java.net.URI
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

/**
 * 账号专属网络客户端注册表。
 *
 * 核心设计：
 * 1. 账号级隔离：为配置了专属独立 SOCKS5/HTTP 代理的 Google 账号提供物理隔离的连接池与套接字，实现出口网络通道独立；
 * 2. 资源复用：相同代理配置的不同账号共享专有连接池，未配置独立代理的账号 100% 复用 StudioHttpClientFactory 全局单例；
 * 3. 动态派发：Token 刷新、配额获取与对话透传统一路由派发，保障全链路流量归属。
 */
object AccountHttpClientRegistry {

    private val apiClientCache = ConcurrentHashMap<String, HttpClient>()
    private val gatewayClientCache = ConcurrentHashMap<String, HttpClient>()
    private val connectionPools = java.util.concurrent.CopyOnWriteArrayList<ConnectionPool>()
    private val dispatchers = java.util.concurrent.CopyOnWriteArrayList<Dispatcher>()

    fun getApiClient(account: AccountInfo?): HttpClient {
        val proxyConfig = account?.proxyConfig
        if (proxyConfig == null || !proxyConfig.isValid()) {
            return StudioHttpClientFactory.apiClient
        }
        val key = cacheKey(proxyConfig)
        return apiClientCache.computeIfAbsent(key) {
            createScopedClient(proxyConfig, isStreaming = false)
        }
    }

    fun getGatewayClient(account: AccountInfo?): HttpClient {
        val proxyConfig = account?.proxyConfig
        if (proxyConfig == null || !proxyConfig.isValid()) {
            return StudioHttpClientFactory.gatewayClient
        }
        val key = cacheKey(proxyConfig)
        return gatewayClientCache.computeIfAbsent(key) {
            createScopedClient(proxyConfig, isStreaming = true)
        }
    }

    private fun cacheKey(config: AccountProxyConfig): String {
        return "${config.protocol.name}://${config.host.trim().lowercase()}:${config.port}"
    }

    /**
     * 当账号的代理配置发生变更时调用，清理对应旧配置的缓存 HttpClient。
     * 避免旧 cacheKey 对应的 ConnectionPool 与 Dispatcher 永久累积。
     */
    fun invalidate(oldConfig: AccountProxyConfig?) {
        if (oldConfig == null || !oldConfig.isValid()) return
        val key = cacheKey(oldConfig)
        apiClientCache.remove(key)?.let { runCatching { it.close() } }
        gatewayClientCache.remove(key)?.let { runCatching { it.close() } }
    }

    private fun createScopedClient(config: AccountProxyConfig, isStreaming: Boolean): HttpClient {
        val host = config.host.trim().trim('[', ']')
        val type = when (config.protocol) {
            OutboundProxyProtocol.HTTP -> Proxy.Type.HTTP
            OutboundProxyProtocol.SOCKS5 -> Proxy.Type.SOCKS
        }
        val proxyInstance = Proxy(type, InetSocketAddress.createUnresolved(host, config.port))
        val customSelector = object : ProxySelector() {
            override fun select(uri: URI?): List<Proxy> = listOf(proxyInstance)
            override fun connectFailed(uri: URI?, sa: SocketAddress?, ioe: IOException?) {}
        }

        val auth = if (!config.username.isNullOrBlank() && !config.password.isNullOrBlank()) {
            Authenticator { _: Route?, response ->
                val credential = Credentials.basic(config.username, config.password)
                response.request.newBuilder()
                    .header("Proxy-Authorization", credential)
                    .build()
            }
        } else null

        val connectionPool = ConnectionPool(4, 2, TimeUnit.MINUTES)
        val dispatcher = Dispatcher().apply {
            maxRequests = 32
            maxRequestsPerHost = 16
        }
        connectionPools.add(connectionPool)
        dispatchers.add(dispatcher)

        return HttpClient(OkHttp) {
            engine {
                config {
                    dispatcher(dispatcher)
                    connectionPool(connectionPool)
                    proxySelector(customSelector)
                    retryOnConnectionFailure(true)
                    auth?.let { proxyAuthenticator(it) }
                    if (isStreaming) {
                        connectTimeout(15, TimeUnit.SECONDS)
                        readTimeout(900, TimeUnit.SECONDS)
                        writeTimeout(900, TimeUnit.SECONDS)
                    } else {
                        connectTimeout(15, TimeUnit.SECONDS)
                        readTimeout(20, TimeUnit.SECONDS)
                    }
                }
            }
            install(HttpTimeout) {
                if (isStreaming) {
                    connectTimeoutMillis = 15_000L
                    requestTimeoutMillis = 900_000L
                    socketTimeoutMillis = 900_000L
                } else {
                    connectTimeoutMillis = 15_000L
                    requestTimeoutMillis = 20_000L
                }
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

    fun closeAll() {
        apiClientCache.values.forEach { runCatching { it.close() } }
        gatewayClientCache.values.forEach { runCatching { it.close() } }
        apiClientCache.clear()
        gatewayClientCache.clear()
        dispatchers.forEach { runCatching { it.executorService.shutdown() } }
        dispatchers.clear()
        connectionPools.forEach { runCatching { it.evictAll() } }
        connectionPools.clear()
    }
}
