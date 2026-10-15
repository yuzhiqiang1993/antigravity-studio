package com.yuzhiqiang.antigravity.data.network

import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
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
import java.security.MessageDigest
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

    const val SCOPED_POOL_MAX_IDLE_CONNECTIONS = StudioHttpClientFactory.SHARED_POOL_MAX_IDLE_CONNECTIONS
    const val SCOPED_POOL_KEEP_ALIVE_MINUTES = StudioHttpClientFactory.SHARED_POOL_KEEP_ALIVE_MINUTES
    const val SCOPED_GATEWAY_PING_INTERVAL_SECONDS = StudioHttpClientFactory.GATEWAY_HTTP2_PING_INTERVAL_SECONDS

    private val apiClientCache = ConcurrentHashMap<String, HttpClient>()
    private val gatewayClientCache = ConcurrentHashMap<String, HttpClient>()
    private val connectionPools = ConcurrentHashMap<String, ConnectionPool>()
    private val dispatchers = ConcurrentHashMap<String, Dispatcher>()

    fun getApiClient(account: AccountInfo?): HttpClient {
        val proxyConfig = account?.proxyConfig
        if (proxyConfig == null || !proxyConfig.isValid()) {
            return StudioHttpClientFactory.apiClient
        }
        val key = cacheKey(proxyConfig)
        return apiClientCache.computeIfAbsent(key) {
            createScopedClient(key, proxyConfig, isStreaming = false)
        }
    }

    fun getGatewayClient(account: AccountInfo?): HttpClient {
        val proxyConfig = account?.proxyConfig
        if (proxyConfig == null || !proxyConfig.isValid()) {
            return StudioHttpClientFactory.gatewayClient
        }
        val key = cacheKey(proxyConfig)
        return gatewayClientCache.computeIfAbsent(key) {
            createScopedClient(key, proxyConfig, isStreaming = true)
        }
    }

    fun activeScopedPoolCount(): Int = connectionPools.size

    fun activeScopedDispatcherCount(): Int = dispatchers.size

    private fun cacheKey(config: AccountProxyConfig): String {
        val user = config.username
        val pass = config.password
        val authPart = if (!user.isNullOrBlank() && !pass.isNullOrBlank()) {
            val credential = Credentials.basic(user, pass)
            MessageDigest.getInstance("SHA-256").digest(credential.toByteArray(Charsets.UTF_8))
                .joinToString("") { "%02x".format(it) } + "@"
        } else {
            ""
        }
        return "${config.protocol.name}://$authPart${config.host.trim().lowercase()}:${config.port}"
    }

    private fun createScopedClient(key: String, config: AccountProxyConfig, isStreaming: Boolean): HttpClient {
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

        val username = config.username
        val password = config.password
        val auth = if (!username.isNullOrBlank() && !password.isNullOrBlank()) {
            Authenticator { _: Route?, response ->
                val credential = Credentials.basic(username, password)
                response.request.newBuilder()
                    .header("Proxy-Authorization", credential)
                    .build()
            }
        } else null

        val connectionPool = connectionPools.computeIfAbsent(key) {
            ConnectionPool(SCOPED_POOL_MAX_IDLE_CONNECTIONS, SCOPED_POOL_KEEP_ALIVE_MINUTES, TimeUnit.MINUTES)
        }
        val dispatcher = dispatchers.computeIfAbsent(key) {
            Dispatcher(StudioHttpClientFactory.sharedExecutorService).apply {
                maxRequests = StudioHttpClientFactory.SHARED_DISPATCHER_MAX_REQUESTS
                maxRequestsPerHost = StudioHttpClientFactory.SHARED_DISPATCHER_MAX_REQUESTS_PER_HOST
            }
        }

        return HttpClient(OkHttp) {
            engine {
                config {
                    dispatcher(dispatcher)
                    connectionPool(connectionPool)
                    proxySelector(customSelector)
                    retryOnConnectionFailure(true)
                    auth?.let { proxyAuthenticator(it) }
                    if (isStreaming) {
                        protocols(listOf(okhttp3.Protocol.HTTP_2, okhttp3.Protocol.HTTP_1_1))
                        pingInterval(SCOPED_GATEWAY_PING_INTERVAL_SECONDS, TimeUnit.SECONDS)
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
                    socketTimeoutMillis = 20_000L
                }
            }
            if (isStreaming) {
                install(io.ktor.client.plugins.HttpRequestRetry) {
                    noRetry()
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

    /**
     * 注销并释放指定代理配置对应的客户端与底层线程池、连接池资源。
     */
    fun unregisterProxyClient(config: AccountProxyConfig) {
        val key = cacheKey(config)
        removeKey(key)
    }

    /**
     * 批量清理当前已不被任何活跃账号引用的孤儿代理网络客户端。
     */
    fun evictUnusedClients(activeConfigs: Collection<AccountProxyConfig>) {
        val validKeys = activeConfigs.filter { it.isValid() }.map { cacheKey(it) }.toSet()
        val existingKeys = (apiClientCache.keys + gatewayClientCache.keys + connectionPools.keys + dispatchers.keys).toSet()
        for (key in existingKeys) {
            if (key !in validKeys) {
                removeKey(key)
            }
        }
    }

    private fun removeKey(key: String) {
        apiClientCache.remove(key)?.let { runCatching { it.close() } }
        gatewayClientCache.remove(key)?.let { runCatching { it.close() } }
        dispatchers.remove(key)?.let { dispatcher ->
            if (dispatcher.executorService !== StudioHttpClientFactory.sharedExecutorService) {
                runCatching { dispatcher.executorService.shutdown() }
            }
        }
        connectionPools.remove(key)?.let { runCatching { it.evictAll() } }
    }

    fun closeAll() {
        apiClientCache.values.forEach { runCatching { it.close() } }
        gatewayClientCache.values.forEach { runCatching { it.close() } }
        apiClientCache.clear()
        gatewayClientCache.clear()
        dispatchers.values.forEach { dispatcher ->
            if (dispatcher.executorService !== StudioHttpClientFactory.sharedExecutorService) {
                runCatching { dispatcher.executorService.shutdown() }
            }
        }
        dispatchers.clear()
        connectionPools.values.forEach { runCatching { it.evictAll() } }
        connectionPools.clear()
    }
}
