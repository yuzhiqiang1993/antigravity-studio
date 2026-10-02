package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import io.ktor.server.application.*
import io.ktor.server.cio.*
import io.ktor.server.engine.*
import io.ktor.server.routing.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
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
    gatewayClientProvider: (com.yuzhiqiang.antigravity.domain.model.account.AccountInfo?) -> io.ktor.client.HttpClient = { StudioHttpClientFactory.gatewayClient }
) {
    private var serverEngine: EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration>? = null
    private val lifecycleMutex = Mutex()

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

    suspend fun start(desiredPort: Int = configRepository.currentConfig.proxyPort): Result<Int> = lifecycleMutex.withLock {
        if (_isRunning.value) return Result.success(_actualPort.value)

        if (desiredPort !in 1024..65535) {
            return Result.failure(IllegalArgumentException("代理端口必须位于 1024 - 65535 之间"))
        }

        // 在开始监听前完成有界预热，避免首个生成请求等待或错过 macOS 系统代理。
        withContext(Dispatchers.IO) {
            PlatformNetworkConfig.awaitSystemProxyPrewarm()
        }

        val maxPort = (desiredPort + 20).coerceAtMost(65535)
        var lastError: Exception? = null

        for (candidatePort in desiredPort..maxPort) {
            try {
                val server = buildServer(candidatePort)
                server.startSuspend(wait = false)
                persistActualPort(server, candidatePort)
                serverEngine = server
                _isRunning.value = true
                _actualPort.value = candidatePort
                PortHostTracker.currentProxyPort = candidatePort
                if (candidatePort != desiredPort) {
                    com.yuzhiqiang.antigravity.logging.AppLog.w(TAG) {
                        "⚠️ 默认代理端口 $desiredPort 已被外部占用，本地代理已自动顺延绑定至端口 $candidatePort"
                    }
                } else {
                    com.yuzhiqiang.antigravity.logging.AppLog.i(TAG) {
                        "本地代理服务启动成功，监听端口 $candidatePort"
                    }
                }
                // 启动成功后异步预热底层官方网关 HTTP/2 连接池，消除首包冷启动 TLS 延迟
                StudioHttpClientFactory.prewarmGatewayConnection("https://daily-cloudcode-pa.googleapis.com")
                return Result.success(candidatePort)
            } catch (error: Exception) {
                lastError = error
                val isBindError = error is BindException ||
                        error.cause is BindException ||
                        error.message?.contains("Address already in use", ignoreCase = true) == true
                if (!isBindError) {
                    return Result.failure(error)
                }
            }
        }
        return Result.failure(lastError ?: IllegalStateException("No available port found near $desiredPort"))
    }

    private fun buildServer(port: Int): EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration> {
        return embeddedServer(CIO, host = "127.0.0.1", port = port) {
            intercept(ApplicationCallPipeline.Plugins) {
                if (!ProxySecurityInterceptor.interceptCall(call)) {
                    finish()
                }
            }
            routing {
                routeRegistry.registerRoutes(this, port)
            }
        }
    }

    private suspend fun persistActualPort(
        server: EmbeddedServer<CIOApplicationEngine, CIOApplicationEngine.Configuration>,
        actualPort: Int
    ) {
        if (configRepository.currentConfig.proxyPort == actualPort) {
            return
        }
        try {
            configRepository.updateConfig { it.copy(proxyPort = actualPort) }
        } catch (error: Exception) {
            server.stopSuspend(1000, 2000)
            throw IllegalStateException("代理实际端口回写配置失败：${error.message ?: "未知错误"}", error)
        }
    }

    suspend fun stop() = lifecycleMutex.withLock {
        try {
            serverEngine?.stopSuspend(1000, 2000)
            serverEngine = null
            _isRunning.value = false
        } catch (_: Exception) {
            _isRunning.value = false
        } finally {
            com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.resetActiveTracking()
        }
    }

    companion object {
        private const val TAG = "Proxy/Server"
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

class PayloadTooLargeException(message: String) : IllegalArgumentException(message)
