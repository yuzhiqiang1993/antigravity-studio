package com.yuzhiqiang.antigravity.network

import com.yuzhiqiang.antigravity.domain.model.NetworkProxyEndpoint
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyInspection
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.ProxySelector
import java.net.SocketAddress
import java.net.URI
import java.util.concurrent.atomic.AtomicReference

/** 合并 Mac 和 Windows 两个平台检测器的结果，各自内部有平台守卫，非本平台返回空列表。 */
private fun nativeSystemProxies(uri: URI): List<Proxy> =
    (MacSystemProxyDetector.select(uri) + WindowsSystemProxyDetector.select(uri)).distinct()

object PlatformNetworkConfig {
    private val activeOutboundProxy = AtomicReference(OutboundProxyConfig())
    private val inspectionUri = URI("https://example.com")

    init {
        applySystemProperties()
        MacSystemProxyDetector.prewarm()
        WindowsSystemProxyDetector.prewarm()
    }

    fun applySystemProperties() {
        try {
            System.setProperty("java.net.useSystemProxies", "true")
        } catch (_: Exception) {
        }
    }

    fun applyOutboundProxy(config: OutboundProxyConfig) {
        activeOutboundProxy.set(config)
    }

    fun currentOutboundProxy(): OutboundProxyConfig = activeOutboundProxy.get()

    fun awaitSystemProxyPrewarm(timeoutMs: Long = 2_000L): Boolean {
        val macReady = MacSystemProxyDetector.awaitInitialSnapshot(timeoutMs)
        val winReady = WindowsSystemProxyDetector.awaitInitialSnapshot(timeoutMs)
        return macReady && winReady
    }

    private val localProxyPort = java.util.concurrent.atomic.AtomicInteger(0)

    fun setLocalProxyPort(port: Int?) {
        localProxyPort.set(port ?: 0)
    }

    fun currentLocalProxyPort(): Int? =
        localProxyPort.get().takeIf { it > 0 }

    /**
     * 为长期存活的 HTTP Client 创建动态代理选择器。每次请求都会读取最新的 Studio 配置和系统代理，
     * 因此保存网络设置后无需重建 Client，也不会继续持有已经关闭的旧系统代理路由。
     */
    fun createSmartProxySelector(
        defaultSelectorProvider: () -> ProxySelector? = { ProxySelector.getDefault() },
        environment: Map<String, String> = System.getenv(),
        outboundConfigProvider: () -> OutboundProxyConfig = { activeOutboundProxy.get() },
        nativeSystemProxyProvider: (URI) -> List<Proxy> = ::nativeSystemProxies,
        actualProxyPortProvider: () -> Int? = { currentLocalProxyPort() }
    ): ProxySelector {
        return object : ProxySelector() {
            override fun select(uri: URI?): List<Proxy> {
                val target = uri ?: inspectionUri
                return selectProxies(
                    config = outboundConfigProvider(),
                    uri = target,
                    defaultSelector = defaultSelectorProvider()?.takeUnless { it === this },
                    environment = environment,
                    nativeSystemProxyProvider = nativeSystemProxyProvider,
                    actualProxyPort = actualProxyPortProvider()
                )
            }

            override fun connectFailed(uri: URI?, sa: SocketAddress?, ioe: IOException?) {
                val defaultSelector = defaultSelectorProvider()
                if (defaultSelector != null && defaultSelector !== this) {
                    try {
                        defaultSelector.connectFailed(uri, sa, ioe)
                    } catch (_: Exception) {
                    }
                }
            }
        }
    }

    fun inspectOutboundProxy(
        config: OutboundProxyConfig = activeOutboundProxy.get(),
        uri: URI = inspectionUri,
        defaultSelector: ProxySelector? = ProxySelector.getDefault(),
        environment: Map<String, String> = System.getenv(),
        nativeSystemProxyProvider: (URI) -> List<Proxy> = ::nativeSystemProxies,
        actualProxyPort: Int? = currentLocalProxyPort()
    ): OutboundProxyInspection {
        val systemProxies = systemProxies(defaultSelector, uri, nativeSystemProxyProvider)
            .filterNot { isSelfProxy(it, actualProxyPort) }
            .mapNotNull(::toEndpoint)
        val environmentProxy = resolveEnvProxy(environment)
            ?.takeUnless { isSelfProxy(it, actualProxyPort) }
            ?.let(::toEndpoint)
        val effectiveRoutes = selectProxies(
            config,
            uri,
            defaultSelector,
            environment,
            nativeSystemProxyProvider,
            actualProxyPort
        )
        return OutboundProxyInspection(
            systemProxies = systemProxies,
            environmentProxy = environmentProxy,
            effectiveProxies = effectiveRoutes.mapNotNull(::toEndpoint),
            directEnabled = effectiveRoutes.any { it.type() == Proxy.Type.DIRECT }
        )
    }

    fun selectProxies(
        config: OutboundProxyConfig,
        uri: URI,
        defaultSelector: ProxySelector? = ProxySelector.getDefault(),
        environment: Map<String, String> = System.getenv(),
        nativeSystemProxyProvider: (URI) -> List<Proxy> = ::nativeSystemProxies,
        actualProxyPort: Int? = currentLocalProxyPort()
    ): List<Proxy> {
        if (isLocalAddress(uri.host)) return listOf(Proxy.NO_PROXY)

        val proxies = mutableListOf<Proxy>()
        when (config.mode) {
            OutboundProxyMode.AUTO -> {
                proxies += systemProxies(defaultSelector, uri, nativeSystemProxyProvider)
                resolveEnvProxy(environment)?.let { proxies += it }
                proxies += Proxy.NO_PROXY
            }

            OutboundProxyMode.DIRECT -> proxies += Proxy.NO_PROXY

            OutboundProxyMode.SYSTEM -> {
                proxies += systemProxies(defaultSelector, uri, nativeSystemProxyProvider)
                if (config.fallbackToDirect) proxies += Proxy.NO_PROXY
            }

            OutboundProxyMode.MANUAL -> {
                manualProxy(config)?.let { proxies += it }
                if (config.fallbackToDirect) proxies += Proxy.NO_PROXY
            }
        }
        val filtered = proxies
            .filterNot { isSelfProxy(it, actualProxyPort) }
            .distinct()
        return if (filtered.isEmpty()) listOf(Proxy.NO_PROXY) else filtered
    }

    private fun isSelfProxy(proxy: Proxy, actualProxyPort: Int?): Boolean {
        if (actualProxyPort == null || actualProxyPort <= 0) return false
        if (proxy.type() == Proxy.Type.DIRECT) return false
        val address = proxy.address() as? InetSocketAddress ?: return false
        if (address.port != actualProxyPort) return false
        val host = address.hostString?.trim('[', ']')?.lowercase().orEmpty()
        if (host == "127.0.0.1" || host.startsWith("127.") || host == "localhost" || host == "::1" || host == "0.0.0.0" || host == "::") return true
        val inetAddress = address.address
        return inetAddress?.isLoopbackAddress == true || inetAddress?.isAnyLocalAddress == true
    }

    private fun manualProxy(config: OutboundProxyConfig): Proxy? {
        val host = config.host.trim().trim('[', ']')
        if (host.isEmpty() || config.port !in 1..65535) return null
        val type = when (config.protocol) {
            OutboundProxyProtocol.HTTP -> Proxy.Type.HTTP
            OutboundProxyProtocol.SOCKS5 -> Proxy.Type.SOCKS
        }
        return Proxy(type, InetSocketAddress.createUnresolved(host, config.port))
    }

    private fun systemProxies(
        selector: ProxySelector?,
        uri: URI,
        nativeSystemProxyProvider: (URI) -> List<Proxy>
    ): List<Proxy> {
        val jvmProxies = if (selector == null) {
            emptyList()
        } else {
            try {
                selector.select(uri).orEmpty().filter { it.type() != Proxy.Type.DIRECT }
            } catch (_: Exception) {
                emptyList()
            }
        }
        val nativeProxies = runCatching { nativeSystemProxyProvider(uri) }.getOrDefault(emptyList())
        return (jvmProxies + nativeProxies)
            .filter { it.type() != Proxy.Type.DIRECT }
            .distinct()
    }

    private fun isLocalAddress(host: String?): Boolean {
        val normalized = host?.trim('[', ']')?.lowercase().orEmpty()
        val isPrivate172 = normalized.startsWith("172.") &&
                normalized.substringAfter("172.").substringBefore('.').toIntOrNull() in 16..31
        return normalized == "127.0.0.1" ||
                normalized == "localhost" ||
                normalized == "::1" ||
                normalized.startsWith("10.") ||
                normalized.startsWith("192.168.") ||
                isPrivate172
    }

    private val envProxyCache = java.util.concurrent.ConcurrentHashMap<String, Proxy>()

    private fun resolveEnvProxy(environment: Map<String, String>): Proxy? {
        val raw = environment["https_proxy"]
            ?: environment["http_proxy"]
            ?: environment["all_proxy"]
            ?: environment["HTTPS_PROXY"]
            ?: environment["HTTP_PROXY"]
            ?: environment["ALL_PROXY"]
            ?: return null

        return envProxyCache.computeIfAbsent(raw) { parseProxy(it) ?: Proxy.NO_PROXY }
            .takeUnless { it == Proxy.NO_PROXY }
    }

    private fun parseProxy(raw: String): Proxy? {
        return try {
            val value = raw.trim()
            val parsed = URI(if (value.contains("://")) value else "http://$value")
            val host = parsed.host?.takeIf { it.isNotBlank() } ?: return null
            val protocol = parsed.scheme?.lowercase().orEmpty()
            val type = if (protocol.startsWith("socks")) Proxy.Type.SOCKS else Proxy.Type.HTTP
            val port = parsed.port.takeIf { it in 1..65535 }
                ?: if (type == Proxy.Type.SOCKS) 1080 else 8080
            Proxy(type, InetSocketAddress.createUnresolved(host, port))
        } catch (_: Exception) {
            null
        }
    }

    private fun toEndpoint(proxy: Proxy): NetworkProxyEndpoint? {
        val address = proxy.address() as? InetSocketAddress ?: return null
        val protocol = when (proxy.type()) {
            Proxy.Type.HTTP -> OutboundProxyProtocol.HTTP
            Proxy.Type.SOCKS -> OutboundProxyProtocol.SOCKS5
            Proxy.Type.DIRECT -> return null
        }
        return NetworkProxyEndpoint(protocol, address.hostString, address.port)
    }
}
