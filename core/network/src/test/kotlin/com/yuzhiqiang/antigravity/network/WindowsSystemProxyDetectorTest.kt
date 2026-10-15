package com.yuzhiqiang.antigravity.network

import java.net.InetSocketAddress
import java.net.Proxy
import java.net.URI
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class WindowsSystemProxyDetectorTest {

    @Test
    fun parsesUnifiedProxyFormat() {
        val output = """
            HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Internet Settings
                ProxyEnable    REG_DWORD    0x1
                ProxyServer    REG_SZ    127.0.0.1:7897
                ProxyOverride    REG_SZ    localhost;127.0.0.1;*.local;<local>
        """.trimIndent()

        val snapshot = WindowsSystemProxyDetector.parse(output)

        assertEquals("127.0.0.1:7897", snapshot.http?.address)
        assertEquals("127.0.0.1:7897", snapshot.https?.address)
        assertNull(snapshot.socks, "统一格式不设置 SOCKS 代理")
        assertEquals(listOf("localhost", "127.0.0.1", "*.local", "<local>"), snapshot.exceptions)
    }

    @Test
    fun parsesPerProtocolProxyFormat() {
        val output = """
            HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Internet Settings
                ProxyEnable    REG_DWORD    0x1
                ProxyServer    REG_SZ    http=127.0.0.1:7890;https=127.0.0.1:7897;socks=127.0.0.1:1080
        """.trimIndent()

        val snapshot = WindowsSystemProxyDetector.parse(output)

        assertEquals("127.0.0.1:7890", snapshot.http?.address)
        assertEquals("127.0.0.1:7897", snapshot.https?.address)
        assertEquals("127.0.0.1:1080", snapshot.socks?.address)
    }

    @Test
    fun disabledProxyReturnsEmptySnapshot() {
        val output = """
            HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Internet Settings
                ProxyEnable    REG_DWORD    0x0
                ProxyServer    REG_SZ    127.0.0.1:7890
        """.trimIndent()

        val snapshot = WindowsSystemProxyDetector.parse(output)

        assertNull(snapshot.http, "ProxyEnable=0 时不应返回任何代理")
        assertNull(snapshot.https)
    }

    @Test
    fun selectsHttpsAndSocksRoutesForRemoteTarget() {
        val snapshot = WindowsSystemProxyDetector.parseProxyServer(
            "http=127.0.0.1:7890;https=127.0.0.1:7897;socks=127.0.0.1:1080"
        )
        val routes = snapshot.select(URI("https://api.example.com"))

        assertEquals(listOf(Proxy.Type.HTTP, Proxy.Type.SOCKS), routes.map(Proxy::type))
        assertEquals(7897, (routes[0].address() as InetSocketAddress).port)
        assertEquals(1080, (routes[1].address() as InetSocketAddress).port)
    }

    @Test
    fun respectsBypassExceptions() {
        val snapshot = WindowsSystemProxyDetector.parseProxyServer(
            "127.0.0.1:7890",
            exceptions = listOf("localhost", "*.local", "<local>")
        )

        assertEquals(emptyList(), snapshot.select(URI("https://localhost")))
        assertEquals(emptyList(), snapshot.select(URI("https://printer.local")))
        assertEquals(emptyList(), snapshot.select(URI("https://intranet")))
        assertTrue(snapshot.select(URI("https://api.example.com")).isNotEmpty())
    }

    @Test
    fun parsesNonDefaultClashVergePort() {
        // Clash Verge 默认是 7897，与 Clash for Windows 的 7890 不同
        val output = """
            HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Internet Settings
                ProxyEnable    REG_DWORD    0x1
                ProxyServer    REG_SZ    127.0.0.1:9999
        """.trimIndent()

        val snapshot = WindowsSystemProxyDetector.parse(output)

        assertEquals(9999, snapshot.http?.port)
        assertEquals(9999, snapshot.https?.port)
    }
}
