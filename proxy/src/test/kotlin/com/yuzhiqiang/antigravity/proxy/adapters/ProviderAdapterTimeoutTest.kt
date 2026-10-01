package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import io.ktor.client.plugins.HttpTimeoutConfig
import io.ktor.client.request.HttpRequestBuilder
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull

class ProviderAdapterTimeoutTest {

    private fun HttpRequestBuilder.findTimeoutConfig(): HttpTimeoutConfig? {
        val engineCapsKey = attributes.allKeys.find { it.name == "EngineCapabilities" } ?: return null
        val caps = attributes[engineCapsKey] as? Map<*, *> ?: return null
        return caps.values.filterIsInstance<HttpTimeoutConfig>().firstOrNull()
    }

    @Test
    fun testStreamingTimeoutsSetInfiniteRequestTimeout() {
        val provider = Provider(
            id = "test-provider",
            name = "Test Provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://api.example.com",
            apiKey = "key",
            requestTimeoutMs = 60_000L,
            connectTimeoutMs = 15_000L,
            streamIdleTimeoutMs = 45_000L
        )

        val builder = HttpRequestBuilder()
        ProviderAdapter.applyTimeouts(builder, provider, streaming = true, minimumRequestTimeoutMs = 10_000L)

        val timeoutConfig = builder.findTimeoutConfig()
        assertNotNull(timeoutConfig, "HttpTimeoutConfig should be attached to builder")
        assertEquals(HttpTimeoutConfig.INFINITE_TIMEOUT_MS, timeoutConfig.requestTimeoutMillis)
        assertEquals(Long.MAX_VALUE, timeoutConfig.requestTimeoutMillis)
        assertEquals(45_000L, timeoutConfig.socketTimeoutMillis)
        assertEquals(30_000L, timeoutConfig.connectTimeoutMillis) // minimum 30s
    }

    @Test
    fun testNonStreamingTimeoutsSetExplicitRequestTimeout() {
        val provider = Provider(
            id = "test-provider",
            name = "Test Provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://api.example.com",
            apiKey = "key",
            requestTimeoutMs = 60_000L,
            connectTimeoutMs = 35_000L
        )

        val builder = HttpRequestBuilder()
        ProviderAdapter.applyTimeouts(builder, provider, streaming = false, minimumRequestTimeoutMs = 10_000L)

        val timeoutConfig = builder.findTimeoutConfig()
        assertNotNull(timeoutConfig, "HttpTimeoutConfig should be attached to builder")
        assertEquals(60_000L, timeoutConfig.requestTimeoutMillis)
        assertEquals(null, timeoutConfig.socketTimeoutMillis)
        assertEquals(35_000L, timeoutConfig.connectTimeoutMillis)
    }
}
