package com.yuzhiqiang.antigravity.network

import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class HostUserAgentProviderTest {

    @BeforeTest
    fun setUp() {
        HostUserAgentProvider.refresh()
        HostUserAgentProvider.versionResolver = null
    }

    @AfterTest
    fun tearDown() {
        HostUserAgentProvider.refresh()
        HostUserAgentProvider.versionResolver = null
    }

    @Test
    fun formatFollowsStandardUserAgentContract() {
        val ua = HostUserAgentProvider.getUserAgent()
        assertTrue(ua.startsWith("Antigravity/"), "User-Agent 必须以 Antigravity/ 开头: $ua")
        assertTrue(ua.contains(" Chrome/"), "User-Agent 必须包含 Chrome 标识: $ua")
        assertTrue(ua.contains(" Electron/"), "User-Agent 必须包含 Electron 标识: $ua")
    }

    @Test
    fun versionResolverOverridesDefaultOrSniffedVersion() {
        HostUserAgentProvider.versionResolver = { "9.99.0-canary" }
        HostUserAgentProvider.refresh()

        val version = HostUserAgentProvider.getInstalledHostVersion()
        assertEquals("9.99.0-canary", version)

        val ua = HostUserAgentProvider.getUserAgent()
        assertEquals("Antigravity/9.99.0-canary Chrome/132.0.6834.160 Electron/39.2.3", ua)
    }

    @Test
    fun cachingReusesValueUntilRefreshed() {
        var callCount = 0
        HostUserAgentProvider.versionResolver = {
            callCount++
            "2.25.$callCount"
        }
        HostUserAgentProvider.refresh()

        val first = HostUserAgentProvider.getInstalledHostVersion()
        assertEquals("2.25.1", first)
        assertEquals(1, callCount)

        // 重复调用命中缓存，计数器不增加
        val second = HostUserAgentProvider.getInstalledHostVersion()
        assertEquals("2.25.1", second)
        assertEquals(1, callCount)

        // 显式刷新后重新触发探测
        HostUserAgentProvider.refresh()
        val third = HostUserAgentProvider.getInstalledHostVersion()
        assertEquals("2.25.2", third)
        assertEquals(2, callCount)
    }

    @Test
    fun blankOrFailingResolverFallsBackGracefully() {
        HostUserAgentProvider.versionResolver = { "   " }
        HostUserAgentProvider.refresh()

        val version = HostUserAgentProvider.getInstalledHostVersion()
        assertTrue(version.isNotBlank(), "空白版本必须优雅兜底")

        HostUserAgentProvider.versionResolver = { throw IllegalStateException("Boom") }
        HostUserAgentProvider.refresh()

        val fallbackVersion = HostUserAgentProvider.getInstalledHostVersion()
        assertTrue(fallbackVersion.isNotBlank(), "异常解析器必须优雅兜底")
    }
}
