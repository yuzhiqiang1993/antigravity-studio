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

/**
 * Windows 注册表中 `Internet Settings` 的代理快照。
 *
 * `ProxyServer` 支持两种格式：
 * - 统一代理：`127.0.0.1:7890`
 * - 分协议代理：`http=127.0.0.1:7890;https=127.0.0.1:7897;socks=127.0.0.1:1080`
 */
internal data class WindowsSystemProxySnapshot(
    val http: NetworkProxyEndpoint? = null,
    val https: NetworkProxyEndpoint? = null,
    val socks: NetworkProxyEndpoint? = null,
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
                else -> host == rule
            }
        }
    }
}

internal object WindowsSystemProxyDetector {
    private const val CACHE_TTL_MS = 30_000L
    /** 缓存过期后同步等待刷新的最大时长，超时后退化返回旧数据 */
    private const val STALE_WAIT_MS = 200L

    private const val REG_KEY = "HKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings"

    private data class CachedSnapshot(
        val timestamp: Long,
        val snapshot: WindowsSystemProxySnapshot
    )

    private val cache = AtomicReference(CachedSnapshot(0L, WindowsSystemProxySnapshot()))
    private val refreshInFlight = AtomicBoolean(false)
    private val initialRefreshCompleted = CountDownLatch(1)
    private val refreshScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    fun prewarm() {
        if (isWindows()) refreshAsync()
    }

    fun awaitInitialSnapshot(timeoutMs: Long): Boolean {
        if (!isWindows()) return true
        prewarm()
        return initialRefreshCompleted.await(timeoutMs, TimeUnit.MILLISECONDS)
    }

    fun select(uri: URI): List<Proxy> {
        if (!isWindows()) return emptyList()
        return currentSnapshot().select(uri)
    }

    /**
     * 解析 `reg query` 的输出文本。每行格式形如：
     * ```
     *     ProxyEnable    REG_DWORD    0x1
     *     ProxyServer    REG_SZ       127.0.0.1:7890
     *     ProxyOverride  REG_SZ       localhost;127.0.0.1;*.local;<local>
     * ```
     */
    internal fun parse(output: String): WindowsSystemProxySnapshot {
        val values = mutableMapOf<String, String>()
        output.lineSequence().forEach { rawLine ->
            val line = rawLine.trim()
            // reg query 输出：名称 + 类型 + 值，由多个空格分隔
            val parts = line.split(Regex("\\s{2,}"), limit = 3)
            if (parts.size == 3) {
                values[parts[0].trim()] = parts[2].trim()
            }
        }

        val enabled = values["ProxyEnable"]?.let {
            it == "0x1" || it == "1"
        } ?: false
        if (!enabled) return WindowsSystemProxySnapshot()

        val proxyServer = values["ProxyServer"]?.trim().orEmpty()
        if (proxyServer.isEmpty()) return WindowsSystemProxySnapshot()

        val exceptions = values["ProxyOverride"]
            ?.split(';')
            ?.map { it.trim() }
            ?.filter { it.isNotEmpty() }
            ?: emptyList()

        return parseProxyServer(proxyServer, exceptions)
    }

    /**
     * 解析 `ProxyServer` 值。
     * - 统一格式: `host:port` —— 同时用于 HTTP 和 HTTPS
     * - 分协议格式: `http=host:port;https=host:port;socks=host:port`
     */
    internal fun parseProxyServer(raw: String, exceptions: List<String> = emptyList()): WindowsSystemProxySnapshot {
        if ('=' !in raw) {
            // 统一代理格式
            val endpoint = parseHostPort(raw, OutboundProxyProtocol.HTTP)
            return WindowsSystemProxySnapshot(
                http = endpoint,
                https = endpoint,
                socks = null,
                exceptions = exceptions
            )
        }

        // 分协议格式
        val map = mutableMapOf<String, String>()
        raw.split(';').forEach { segment ->
            val eqIndex = segment.indexOf('=')
            if (eqIndex > 0) {
                val key = segment.substring(0, eqIndex).trim().lowercase()
                val value = segment.substring(eqIndex + 1).trim()
                map[key] = value
            }
        }

        return WindowsSystemProxySnapshot(
            http = map["http"]?.let { parseHostPort(it, OutboundProxyProtocol.HTTP) },
            https = map["https"]?.let { parseHostPort(it, OutboundProxyProtocol.HTTP) },
            socks = map["socks"]?.let { parseHostPort(it, OutboundProxyProtocol.SOCKS5) },
            exceptions = exceptions
        )
    }

    private fun parseHostPort(raw: String, protocol: OutboundProxyProtocol): NetworkProxyEndpoint? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        val lastColon = trimmed.lastIndexOf(':')
        if (lastColon <= 0) return null
        val host = trimmed.substring(0, lastColon).trim().takeIf { it.isNotBlank() } ?: return null
        val port = trimmed.substring(lastColon + 1).toIntOrNull()?.takeIf { it in 1..65535 } ?: return null
        return NetworkProxyEndpoint(protocol, host, port)
    }

    private fun currentSnapshot(): WindowsSystemProxySnapshot {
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

    private fun detectSnapshot(): WindowsSystemProxySnapshot = runCatching {
        if (!isWindows()) return@runCatching WindowsSystemProxySnapshot()
        val result = com.yuzhiqiang.antigravity.core.platform.ProcessCommand.runCommand(
            "reg", "query", REG_KEY,
            "/v", "ProxyEnable",
            timeoutSeconds = 2,
            mergeStderr = true
        )
        if (result.timedOut || result.exitCode != 0) return@runCatching WindowsSystemProxySnapshot()

        // 查询所有代理相关值（ProxyEnable + ProxyServer + ProxyOverride）
        val fullResult = com.yuzhiqiang.antigravity.core.platform.ProcessCommand.runCommand(
            "reg", "query", REG_KEY,
            timeoutSeconds = 2,
            mergeStderr = true
        )
        if (fullResult.timedOut) return@runCatching WindowsSystemProxySnapshot()
        parse(fullResult.output)
    }.getOrDefault(WindowsSystemProxySnapshot())

    private fun isWindows(): Boolean =
        System.getProperty("os.name", "").contains("windows", ignoreCase = true)
}
