package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.*
import io.ktor.server.cio.*
import io.ktor.server.engine.*
import io.ktor.server.routing.*
import io.ktor.server.response.respond
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.net.BindException

/**
 * 本地反向代理服务器：
 * 专职负责端口探测绑定、CIO 引擎生命周期、预热与对外状态暴露。
 */
class LocalProxyServer(
    private val configRepository: ConfigRepository,
    accountPoolManager: AccountPoolManager? = null,
    messageFormatter: com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter = com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter.Default,
    externalFallbackEmailProvider: () -> String? = { null },
    modelRegistryPort: com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort,
    gatewayClientProvider: (com.yuzhiqiang.antigravity.domain.model.account.AccountInfo?) -> io.ktor.client.HttpClient = { StudioHttpClientFactory.gatewayClient },
    private val systemProxyPrewarm: suspend () -> Unit = {
        withContext(Dispatchers.IO) { PlatformNetworkConfig.awaitSystemProxyPrewarm(); Unit }
    },
    private val gatewayPrewarm: () -> Unit = {
        StudioHttpClientFactory.prewarmGatewayConnection("https://daily-cloudcode-pa.googleapis.com")
    },
    private val allowPortFallback: Boolean = false
) {
    private var serverEngine: EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration>? = null
    private val lifecycleMutex = Mutex()
    internal var requestLifecycle: ProxyRequestLifecycle? = null
        private set

    // Replace only engine actions in unit tests, without binding host sockets.
    internal var startEngine: suspend (EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration>) -> Unit =
        {
            it.startSuspend(wait = false)
        }
    internal var stopEngine: suspend (EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration>) -> Unit =
        {
            // EmbeddedServer swallows engine-stop exceptions; call CIO directly before disposing the application.
            // CIO silently returns on its own timeout; let our shorter cleanup deadline report failure.
            it.engine.stopSuspend(0, 2_000)
            it.stopSuspend(0, 0)
        }

    /** 附着前探测端口上是否已有同产品代理；测试可替换以脱离真实网络。 */
    internal var isStudioProxyServingProbe: (Int) -> Boolean = { port -> isStudioProxyServing(port) }

    private val _isRunning = MutableStateFlow(false)
    val isRunning: StateFlow<Boolean> = _isRunning.asStateFlow()

    private val _actualPort = MutableStateFlow(8321)
    val actualPort: StateFlow<Int> = _actualPort.asStateFlow()

    private val routeRegistry = ProxyRouteRegistry(
        configRepository = configRepository,
        actualPortProvider = { _actualPort.value },
        accountPoolManager = accountPoolManager,
        messageFormatter = messageFormatter,
        externalFallbackEmailProvider = externalFallbackEmailProvider,
        modelRegistryPort = modelRegistryPort,
        gatewayClientProvider = gatewayClientProvider
    )

    suspend fun start(desiredPort: Int = configRepository.currentConfig.proxyPort): Result<Int> =
        lifecycleMutex.withLock {
            startLocked(desiredPort)
        }

    suspend fun restart(desiredPort: Int = configRepository.currentConfig.proxyPort): Result<Int> =
        lifecycleMutex.withLock {
            currentCoroutineContext().ensureActive()
            if (desiredPort !in 1024..65535) return Result.failure(invalidPort())
            if (_isRunning.value && _actualPort.value == desiredPort && requestLifecycle?.isAccepting == true) {
                return Result.success(_actualPort.value)
            }
            stopLocked()
            startLocked(desiredPort)
        }

    private suspend fun startLocked(desiredPort: Int): Result<Int> {
        currentCoroutineContext().ensureActive()
        if (serverEngine != null) {
            return if (_isRunning.value && requestLifecycle?.isAccepting == true) {
                Result.success(_actualPort.value)
            } else {
                Result.failure(IllegalStateException("代理停止未完成，请重试停止或重启"))
            }
        }
        if (desiredPort !in 1024..65535) return Result.failure(invalidPort())

        // 在开始监听前完成有界预热，避免首个生成请求等待或错过 macOS 系统代理。
        systemProxyPrewarm()
        currentCoroutineContext().ensureActive()
        val maxPort = if (allowPortFallback) (desiredPort + 20).coerceAtMost(65535) else desiredPort
        var lastError: Exception? = null

        for (candidatePort in desiredPort..maxPort) {
            val requests = ProxyRequestLifecycle()
            var server: EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration>? = null
            try {
                server = buildServer(candidatePort, requests)
                startEngine(server)
                gatewayPrewarm()
                currentCoroutineContext().ensureActive()
            } catch (error: Exception) {
                val isBindError = isBindConflictError(error)
                if (server != null) {
                    try {
                        cleanupEngine(server, requests)
                    } catch (cleanupError: Exception) {
                        if (!isBindError) {
                            // Keep an unconfirmed engine reachable for a later stop; never retry another bind over it.
                            serverEngine = server
                            requestLifecycle = requests
                            if (cleanupError !== error) error.addSuppressed(cleanupError)
                            if (error is CancellationException) throw error
                            currentCoroutineContext().ensureActive()
                            return Result.failure(error)
                        }
                    }
                }
                if (error is CancellationException && !isBindError) throw error
                currentCoroutineContext().ensureActive()
                lastError = error
                if (!isBindError) return Result.failure(error)

                if (!allowPortFallback) {
                    com.yuzhiqiang.antigravity.logging.AppLog.i(TAG) {
                        "代理端口 $desiredPort 已被先前启动的实例监听，当前实例保持端口 $desiredPort 一致，不重复启动代理服务"
                    }
                    // 绑定失败不等于「已有 Studio 代理在服务」：端口可能被无关程序占用。
                    // 只有探测到同产品的健康响应才允许附着，否则必须如实报告失败。
                    if (withContext(Dispatchers.IO) { isStudioProxyServingProbe(desiredPort) }) {
                        serverEngine = null
                        requestLifecycle = null
                        _actualPort.value = desiredPort
                        PortHostTracker.currentProxyPort = desiredPort
                        com.yuzhiqiang.antigravity.network.PlatformNetworkConfig.setLocalProxyPort(desiredPort)
                        _isRunning.value = true
                        return Result.success(desiredPort)
                    }
                    com.yuzhiqiang.antigravity.logging.AppLog.w(TAG) {
                        "端口 $desiredPort 被占用，但未探测到 Studio 代理服务，判定为端口冲突"
                    }
                    _isRunning.value = false
                    return Result.failure(IllegalStateException("端口 $desiredPort 已被其它程序占用"))
                }

                continue
            }
            serverEngine = server
            requestLifecycle = requests
            _actualPort.value = candidatePort
            PortHostTracker.currentProxyPort = candidatePort
            com.yuzhiqiang.antigravity.network.PlatformNetworkConfig.setLocalProxyPort(candidatePort)
            _isRunning.value = true
            if (candidatePort != desiredPort) {
                com.yuzhiqiang.antigravity.logging.AppLog.w(TAG) {
                    "⚠️ 默认代理端口 $desiredPort 已被外部占用，本地代理已自动顺延绑定至端口 $candidatePort"
                }
            } else {
                com.yuzhiqiang.antigravity.logging.AppLog.i(TAG) {
                    "本地代理服务启动成功，监听端口 $candidatePort"
                }
            }
            return Result.success(candidatePort)
        }
        return Result.failure(lastError ?: IllegalStateException("No available port found near $desiredPort"))
    }

    private fun buildServer(
        port: Int,
        requests: ProxyRequestLifecycle
    ): EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration> {
        return embeddedServer(CIO, host = "127.0.0.1", port = port) {
            intercept(ApplicationCallPipeline.Plugins) {
                requests.track(
                    reject = {
                        call.respond(HttpStatusCode.ServiceUnavailable, "代理服务停止或重启中，请稍后重试")
                        finish()
                    },
                    handle = {
                        if (!ProxySecurityInterceptor.interceptCall(call)) finish() else proceed()
                    }
                )
            }
            routing {
                routeRegistry.registerRoutes(this, port)
            }
        }
    }

    suspend fun stop() = lifecycleMutex.withLock { stopLocked() }

    private suspend fun stopLocked() {
        val server = serverEngine ?: run {
            _isRunning.value = false
            currentCoroutineContext().ensureActive()
            return
        }
        val requests = requireNotNull(requestLifecycle)
        requests.stopAccepting()
        var drainFailure: Exception? = null
        try {
            requests.drain()
        } catch (error: Exception) {
            drainFailure = error
        }
        try {
            cleanupEngine(server, requests)
        } catch (error: Exception) {
            drainFailure?.let {
                if (error !== it) it.addSuppressed(error)
                throw it
            }
            currentCoroutineContext().ensureActive()
            throw error
        }
        // Only a confirmed engine stop may clear runtime state and session observations.
        serverEngine = null
        requestLifecycle = null
        _isRunning.value = false
        com.yuzhiqiang.antigravity.network.PlatformNetworkConfig.setLocalProxyPort(null)
        com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.resetActiveTracking()
        drainFailure?.let { throw it }
        currentCoroutineContext().ensureActive()
    }

    private suspend fun cleanupEngine(
        server: EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration>,
        requests: ProxyRequestLifecycle
    ) = withContext(NonCancellable) {
        withTimeoutOrNull(3.seconds) {
            requests.stopAccepting()
            requests.cancelRemaining()
            stopEngine(server)
            true
        } ?: throw IllegalStateException("代理停止超时，请稍后重试停止或重启")
    }

    private fun isBindConflictError(error: Throwable): Boolean {
        var curr: Throwable? = error
        while (curr != null) {
            if (curr is java.net.BindException) return true
            val msg = curr.message
            if (msg != null && (
                msg.contains("Address already in use", ignoreCase = true) ||
                msg.contains("bind failed", ignoreCase = true) ||
                msg.contains("already in use", ignoreCase = true)
            )) {
                return true
            }
            curr = curr.cause
        }
        return false
    }

    private fun invalidPort() = IllegalArgumentException("代理端口必须位于 1024 - 65535 之间")

    /**
     * 探测指定端口上是否已有同产品的 Studio 代理在服务。
     *
     * 仅用于「绑定失败后判断能否附着」：绑定失败既可能是已有 Studio 实例在监听，
     * 也可能是无关程序占用了端口。两者的后续行为完全不同，必须区分。
     * 因此这里要求响应体明确声明 product 标识，仅凭端口可达不足以判定为可附着。
     */
    private fun isStudioProxyServing(port: Int): Boolean {
        var connection: java.net.HttpURLConnection? = null
        return try {
            val url = java.net.URI("http://127.0.0.1:$port/health").toURL()
            connection = url.openConnection(java.net.Proxy.NO_PROXY) as java.net.HttpURLConnection
            connection.useCaches = false
            connection.requestMethod = "GET"
            connection.connectTimeout = ATTACH_PROBE_TIMEOUT_MILLIS
            connection.readTimeout = ATTACH_PROBE_TIMEOUT_MILLIS
            val body = if (connection.responseCode == 200) {
                connection.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
            } else {
                null
            }
            body?.contains("\"product\":\"$STUDIO_PRODUCT_ID\"") == true
        } catch (_: Exception) {
            false
        } finally {
            connection?.disconnect()
        }
    }

    companion object {
        private const val TAG = "Proxy/Server"
        private const val STUDIO_PRODUCT_ID = "antigravity-studio"
        private const val ATTACH_PROBE_TIMEOUT_MILLIS = 1_000
        const val MAX_REQUEST_BODY_BYTES = ProxyRouteRegistry.MAX_REQUEST_BODY_BYTES
        const val MAX_PREALLOCATE_BYTES = ProxyRouteRegistry.MAX_PREALLOCATE_BYTES
        const val FAST_SNIFF_WINDOW_BYTES = ProxyRouteRegistry.FAST_SNIFF_WINDOW_BYTES

        fun fastSniffModelId(rawBody: String): String? = ProxyRouteRegistry.fastSniffModelId(rawBody)

        fun fastSniffModelId(rawBytes: ByteArray): String? = ProxyRouteRegistry.fastSniffModelId(rawBytes)

        fun isAllowedHost(hostHeader: String?): Boolean = ProxySecurityInterceptor.isAllowedHost(hostHeader)

        fun isTrustedOrigin(origin: String?): Boolean = ProxySecurityInterceptor.isTrustedOrigin(origin)

        fun applyCorsHeaders(call: ApplicationCall) = ProxySecurityInterceptor.applyCorsHeaders(call)
    }
}
