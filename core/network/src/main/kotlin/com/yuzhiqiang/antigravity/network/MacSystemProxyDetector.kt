package com.yuzhiqiang.antigravity.network

import com.yuzhiqiang.antigravity.domain.model.NetworkProxyEndpoint
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.URI
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

internal data class MacSystemProxySnapshot(
    val http: NetworkProxyEndpoint? = null,
    val https: NetworkProxyEndpoint? = null,
    val socks: NetworkProxyEndpoint? = null,
    val autoConfigEnabled: Boolean = false,
    val exceptions: List<String> = emptyList()
) {
    fun select(uri: URI): List<Proxy> {
        val host = uri.host?.trim('[', ']')?.lowercase().orEmpty()
        if (host.isEmpty() || shouldBypass(host)) return emptyList()

        val endpoints = buildList {
            when (uri.scheme?.lowercase()) {
                "http" -> http?.let(::add)
                "https" -> https?.let(::add)
            }
            socks?.let(::add)
        }
        return endpoints.distinct().map { endpoint ->
            val type = if (endpoint.protocol == OutboundProxyProtocol.SOCKS5) {
                Proxy.Type.SOCKS
            } else {
                Proxy.Type.HTTP
            }
            Proxy(type, InetSocketAddress.createUnresolved(endpoint.host, endpoint.port))
        }
    }

    private fun shouldBypass(host: String): Boolean {
        return exceptions.any { rawRule ->
            val rule = rawRule.trim().lowercase()
            when {
                rule.isEmpty() -> false
                rule == "<local>" -> '.' !in host
                rule.startsWith("*.") -> host == rule.removePrefix("*.") || host.endsWith(rule.removePrefix("*"))
                '/' in rule -> matchesIpv4Cidr(host, rule)
                else -> host == rule
            }
        }
    }

    private fun matchesIpv4Cidr(host: String, cidr: String): Boolean {
        val address = host.toIpv4Long() ?: return false
        val network = cidr.substringBefore('/').toIpv4Long() ?: return false
        val prefix = cidr.substringAfter('/', "").toIntOrNull()?.takeIf { it in 0..32 } ?: return false
        val mask = if (prefix == 0) 0L else (0xFFFF_FFFFL shl (32 - prefix)) and 0xFFFF_FFFFL
        return (address and mask) == (network and mask)
    }

    private fun String.toIpv4Long(): Long? {
        val parts = split('.')
        if (parts.size != 4) return null
        return parts.fold(0L) { acc, part ->
            val value = part.toIntOrNull()?.takeIf { it in 0..255 } ?: return null
            (acc shl 8) or value.toLong()
        }
    }
}

internal object MacSystemProxyDetector {
    private const val CACHE_TTL_MS = 30_000L
    /** 缓存过期后同步等待刷新的最大时长，超时后退化返回旧数据 */
    private const val STALE_WAIT_MS = 200L
    private val EXCEPTION_ITEM_REGEX = Regex("""\d+\s*:.*""")
    private val KEY_VALUE_LINE_REGEX = Regex("""[A-Za-z]+\s*:.*""")

    private data class CachedSnapshot(
        val timestamp: Long,
        val snapshot: MacSystemProxySnapshot
    )

    private val cache = AtomicReference(CachedSnapshot(0L, MacSystemProxySnapshot()))
    private val refreshInFlight = AtomicBoolean(false)
    private val initialRefreshCompleted = CountDownLatch(1)
    private val refreshScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    fun prewarm() {
        if (isMacOs()) refreshAsync()
    }

    fun awaitInitialSnapshot(timeoutMs: Long): Boolean {
        if (!isMacOs()) return true
        prewarm()
        return initialRefreshCompleted.await(timeoutMs, TimeUnit.MILLISECONDS)
    }

    fun select(uri: URI): List<Proxy> {
        if (!isMacOs()) return emptyList()
        return currentSnapshot().select(uri)
    }

    internal fun parse(output: String): MacSystemProxySnapshot {
        val values = mutableMapOf<String, String>()
        val exceptions = mutableListOf<String>()
        var readingExceptions = false

        output.lineSequence().forEach { rawLine ->
            val line = rawLine.trim()
            when {
                line.startsWith("ExceptionsList") -> readingExceptions = true
                readingExceptions && line == "}" -> readingExceptions = false
                readingExceptions && line.matches(EXCEPTION_ITEM_REGEX) -> {
                    line.substringAfter(':').trim().takeIf { it.isNotEmpty() }?.let(exceptions::add)
                }

                line.matches(KEY_VALUE_LINE_REGEX) -> {
                    val key = line.substringBefore(':').trim()
                    values[key] = line.substringAfter(':').trim()
                }
            }
        }

        fun endpoint(
            enableKey: String,
            hostKey: String,
            portKey: String,
            protocol: OutboundProxyProtocol
        ): NetworkProxyEndpoint? {
            if (values[enableKey] != "1") return null
            val host = values[hostKey]?.takeIf { it.isNotBlank() } ?: return null
            val port = values[portKey]?.toIntOrNull()?.takeIf { it in 1..65535 } ?: return null
            return NetworkProxyEndpoint(protocol, host, port)
        }

        return MacSystemProxySnapshot(
            http = endpoint("HTTPEnable", "HTTPProxy", "HTTPPort", OutboundProxyProtocol.HTTP),
            https = endpoint("HTTPSEnable", "HTTPSProxy", "HTTPSPort", OutboundProxyProtocol.HTTP),
            socks = endpoint("SOCKSEnable", "SOCKSProxy", "SOCKSPort", OutboundProxyProtocol.SOCKS5),
            autoConfigEnabled = values["ProxyAutoConfigEnable"] == "1",
            exceptions = exceptions.distinct()
        )
    }

    private fun currentSnapshot(): MacSystemProxySnapshot {
        val cached = cache.get()
        if (System.currentTimeMillis() - cached.timestamp >= CACHE_TTL_MS) {
            val latch = refreshAsync()
            // 短暂等待刷新完成，避免返回已过期的旧数据；超时则退化为旧数据（不阻塞请求）
            if (latch != null) {
                latch.await(STALE_WAIT_MS, TimeUnit.MILLISECONDS)
            }
            return cache.get().snapshot
        }
        return cached.snapshot
    }

    /**
     * 发起异步刷新。如果本次调用确实触发了刷新任务，返回对应的 [CountDownLatch]；
     * 如果已有刷新在飞行中（被其他线程触发），返回 null。
     */
    private fun refreshAsync(): CountDownLatch? {
        if (!refreshInFlight.compareAndSet(false, true)) return null
        val latch = CountDownLatch(1)
        refreshScope.launch {
            try {
                val detected = detectSnapshot()
                cache.set(CachedSnapshot(System.currentTimeMillis(), detected))
            } finally {
                refreshInFlight.set(false)
                initialRefreshCompleted.countDown()
                latch.countDown()
            }
        }
        return latch
    }

    private fun detectSnapshot(): MacSystemProxySnapshot = runCatching {
        if (!isMacOs()) return@runCatching MacSystemProxySnapshot()
        val result = com.yuzhiqiang.antigravity.core.platform.ProcessCommand.runCommand(
            "/usr/sbin/scutil", "--proxy",
            timeoutSeconds = 2,
            mergeStderr = true
        )
        check(!result.timedOut) { "scutil --proxy timed out" }
        parse(result.output)
    }.getOrDefault(MacSystemProxySnapshot())

    private fun isMacOs(): Boolean =
        System.getProperty("os.name", "").contains("mac", ignoreCase = true)
}
