package com.yuzhiqiang.antigravity.network

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.ProxySelector
import java.net.SocketAddress
import java.net.URI
import kotlinx.serialization.json.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse

class PlatformNetworkConfigTest {

    private val remoteUri = URI("https://daily-cloudcode-pa.googleapis.com/v1internal:listExperiments")
    private val noNativeSystemProxy: (URI) -> List<Proxy> = { emptyList() }

    @Test
    fun noSystemOrEnvironmentProxyUsesDirectConnection() {
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { null },
            environment = emptyMap(),
            nativeSystemProxyProvider = noNativeSystemProxy
        )

        assertEquals(listOf(Proxy.NO_PROXY), selector.select(remoteUri))
    }

    @Test
    fun systemProxyCandidateIsFollowedByDirectFallback() {
        val systemProxy = httpProxy("127.0.0.1", 65_535)
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { FixedProxySelector(listOf(systemProxy)) },
            environment = emptyMap(),
            nativeSystemProxyProvider = noNativeSystemProxy
        )

        assertEquals(listOf(systemProxy, Proxy.NO_PROXY), selector.select(remoteUri))
    }

    @Test
    fun commonLocalProxyPortsAreNotGuessed() {
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { null },
            environment = emptyMap(),
            nativeSystemProxyProvider = noNativeSystemProxy
        )

        val selectedPorts = selector.select(remoteUri)
            .mapNotNull { it.address() as? InetSocketAddress }
            .filter { it.hostString == "127.0.0.1" }
            .map { it.port }

        assertFalse(selectedPorts.any { it in setOf(7_890, 7_897, 1_087, 10_808) })
    }

    @Test
    fun selectorReadsCurrentSystemProxyForEachRequest() {
        var currentSelector: ProxySelector? = null
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { currentSelector },
            environment = emptyMap(),
            nativeSystemProxyProvider = noNativeSystemProxy
        )
        assertEquals(listOf(Proxy.NO_PROXY), selector.select(remoteUri))

        val systemProxy = httpProxy("127.0.0.1", 7_890)
        currentSelector = FixedProxySelector(listOf(systemProxy))

        assertEquals(listOf(systemProxy, Proxy.NO_PROXY), selector.select(remoteUri))
    }

    @Test
    fun legacyConfigWithoutOutboundProxyUsesSmartSelection() {
        val config = Json.decodeFromString<AppConfig>("{}")

        assertEquals(OutboundProxyMode.AUTO, config.outboundProxy.mode)
        assertEquals(true, config.outboundProxy.fallbackToDirect)
    }

    @Test
    fun directModeIgnoresSystemAndEnvironmentProxies() {
        val systemProxy = httpProxy("127.0.0.1", 7_890)
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { FixedProxySelector(listOf(systemProxy)) },
            environment = mapOf("HTTPS_PROXY" to "http://127.0.0.1:7897"),
            outboundConfigProvider = { OutboundProxyConfig(mode = OutboundProxyMode.DIRECT) },
            nativeSystemProxyProvider = noNativeSystemProxy
        )

        assertEquals(listOf(Proxy.NO_PROXY), selector.select(remoteUri))
    }

    @Test
    fun strictSystemModeDoesNotAddDirectFallback() {
        val systemProxy = httpProxy("127.0.0.1", 7_890)
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { FixedProxySelector(listOf(systemProxy)) },
            environment = emptyMap(),
            outboundConfigProvider = {
                OutboundProxyConfig(
                    mode = OutboundProxyMode.SYSTEM,
                    fallbackToDirect = false
                )
            },
            nativeSystemProxyProvider = noNativeSystemProxy
        )

        assertEquals(listOf(systemProxy), selector.select(remoteUri))
    }

    @Test
    fun manualSocksProxyIsFollowedByDirectFallback() {
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { null },
            environment = emptyMap(),
            outboundConfigProvider = {
                OutboundProxyConfig(
                    mode = OutboundProxyMode.MANUAL,
                    protocol = OutboundProxyProtocol.SOCKS5,
                    host = "127.0.0.1",
                    port = 10_808,
                    fallbackToDirect = true
                )
            },
            nativeSystemProxyProvider = noNativeSystemProxy
        )

        val routes = selector.select(remoteUri)
        assertEquals(Proxy.Type.SOCKS, routes.first().type())
        assertEquals(10_808, (routes.first().address() as InetSocketAddress).port)
        assertEquals(Proxy.NO_PROXY, routes.last())
    }

    @Test
    fun localAddressAlwaysConnectsDirectly() {
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { null },
            environment = emptyMap(),
            outboundConfigProvider = {
                OutboundProxyConfig(
                    mode = OutboundProxyMode.MANUAL,
                    host = "127.0.0.1",
                    port = 7_890,
                    fallbackToDirect = false
                )
            },
            nativeSystemProxyProvider = noNativeSystemProxy
        )

        assertEquals(listOf(Proxy.NO_PROXY), selector.select(URI("http://127.0.0.1:8317/v1/models")))
    }

    @Test
    fun selfLoopbackProxyIsExcludedAndFallsBackToDirect() {
        val selfProxy = httpProxy("127.0.0.1", 8321)
        val otherProxy = httpProxy("127.0.0.1", 7890)
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { FixedProxySelector(listOf(selfProxy, otherProxy)) },
            environment = emptyMap(),
            nativeSystemProxyProvider = noNativeSystemProxy,
            actualProxyPortProvider = { 8321 }
        )

        val selected = selector.select(remoteUri)
        assertFalse(selected.contains(selfProxy), "自身代理端口必须被强制剔除以防死锁")
        assertEquals(listOf(otherProxy, Proxy.NO_PROXY), selected)
    }

    @Test
    fun selfEnvironmentProxyIsExcludedWhenMatchingActivePort() {
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { null },
            environment = mapOf("http_proxy" to "http://127.0.0.1:8321"),
            nativeSystemProxyProvider = noNativeSystemProxy,
            actualProxyPortProvider = { 8321 }
        )

        val selected = selector.select(remoteUri)
        assertEquals(listOf(Proxy.NO_PROXY), selected, "环境变量指向自身端口时必须自动直连")
    }

    @Test
    fun selfLoopbackSubnetAndAnyLocalAreExcluded() {
        val subnetProxy = Proxy(Proxy.Type.HTTP, InetSocketAddress.createUnresolved("127.0.0.2", 8321))
        val anyLocalProxy = Proxy(Proxy.Type.HTTP, InetSocketAddress.createUnresolved("0.0.0.0", 8321))
        val validProxy = httpProxy("127.0.0.1", 7890)
        val selector = PlatformNetworkConfig.createSmartProxySelector(
            defaultSelectorProvider = { FixedProxySelector(listOf(subnetProxy, anyLocalProxy, validProxy)) },
            environment = emptyMap(),
            nativeSystemProxyProvider = noNativeSystemProxy,
            actualProxyPortProvider = { 8321 }
        )

        val selected = selector.select(remoteUri)
        assertFalse(selected.contains(subnetProxy), "127.0.0.2 自环必须被剔除")
        assertFalse(selected.contains(anyLocalProxy), "0.0.0.0 自环必须被剔除")
        assertEquals(listOf(validProxy, Proxy.NO_PROXY), selected)
    }

    @Test
    fun inspectAutoModeReportsNonDefaultSystemProxyPort() {
        // MANUAL 预填依赖 inspectOutboundProxy 返回的 systemProxies：验证非 7890 端口能正确传递
        val systemProxy = httpProxy("127.0.0.1", 7_897)
        val inspection = PlatformNetworkConfig.inspectOutboundProxy(
            config = OutboundProxyConfig(), // AUTO + 默认 7890
            defaultSelector = FixedProxySelector(listOf(systemProxy)),
            environment = emptyMap(),
            nativeSystemProxyProvider = noNativeSystemProxy,
            actualProxyPort = null
        )

        assertEquals(1, inspection.systemProxies.size)
        assertEquals(7_897, inspection.systemProxies.first().port, "系统代理端口必须如实报告，供 MANUAL 预填使用")
        assertEquals("127.0.0.1", inspection.systemProxies.first().host)
    }

    @Test
    fun inspectAutoModeReportsEnvironmentProxyWhenNoSystemProxy() {
        val inspection = PlatformNetworkConfig.inspectOutboundProxy(
            config = OutboundProxyConfig(),
            defaultSelector = null,
            environment = mapOf("https_proxy" to "http://127.0.0.1:9999"),
            nativeSystemProxyProvider = noNativeSystemProxy,
            actualProxyPort = null
        )

        assertEquals(emptyList(), inspection.systemProxies, "无系统代理时 systemProxies 应为空")
        assertEquals(9_999, inspection.environmentProxy?.port, "环境变量代理端口必须如实报告")
    }

    private fun httpProxy(host: String, port: Int): Proxy {
        return Proxy(Proxy.Type.HTTP, InetSocketAddress(host, port))
    }

    private class FixedProxySelector(
        private val proxies: List<Proxy>
    ) : ProxySelector() {
        override fun select(uri: URI?): List<Proxy> = proxies

        override fun connectFailed(uri: URI?, sa: SocketAddress?, ioe: IOException?) = Unit
    }
}
