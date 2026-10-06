package com.yuzhiqiang.antigravity.network

import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.plugins.plugin
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNotSame
import kotlin.test.assertSame

class StudioHttpClientFactoryTest {
    @Test
    fun clientsAreReusedUntilClosedAndRecreatedAfterwards() {
        try {
            val api = StudioHttpClientFactory.apiClient
            val probe = StudioHttpClientFactory.fastProbeClient
            val gateway = StudioHttpClientFactory.gatewayClient
            assertSame(api, StudioHttpClientFactory.apiClient)
            assertSame(probe, StudioHttpClientFactory.fastProbeClient)
            assertSame(gateway, StudioHttpClientFactory.gatewayClient)
            StudioHttpClientFactory.closeAll()
            StudioHttpClientFactory.closeAll()
            assertNotSame(api, StudioHttpClientFactory.apiClient)
            assertNotSame(probe, StudioHttpClientFactory.fastProbeClient)
            assertNotSame(gateway, StudioHttpClientFactory.gatewayClient)
        } finally {
            StudioHttpClientFactory.closeAll()
        }
    }

    @Test
    fun connectionPoolAndDispatcherUseOptimizedKeepAliveAndConcurrencySettings() {
        try {
            assertEquals(64, StudioHttpClientFactory.SHARED_POOL_MAX_IDLE_CONNECTIONS)
            assertEquals(10L, StudioHttpClientFactory.SHARED_POOL_KEEP_ALIVE_MINUTES)
            assertEquals(30L, StudioHttpClientFactory.GATEWAY_HTTP2_PING_INTERVAL_SECONDS)
            assertEquals(128, StudioHttpClientFactory.SHARED_DISPATCHER_MAX_REQUESTS)
            assertEquals(64, StudioHttpClientFactory.SHARED_DISPATCHER_MAX_REQUESTS_PER_HOST)

            val pool = StudioHttpClientFactory.currentConnectionPoolForTesting
            val dispatcher = StudioHttpClientFactory.currentDispatcherForTesting
            assertNotNull(pool)
            assertEquals(128, dispatcher.maxRequests)
            assertEquals(64, dispatcher.maxRequestsPerHost)
        } finally {
            StudioHttpClientFactory.closeAll()
        }
    }

    @Test
    fun clientsHaveHttpTimeoutPluginInstalled() {
        try {
            val api = StudioHttpClientFactory.apiClient
            val probe = StudioHttpClientFactory.fastProbeClient
            val gateway = StudioHttpClientFactory.gatewayClient

            assertNotNull(api.plugin(HttpTimeout))
            assertNotNull(probe.plugin(HttpTimeout))
            assertNotNull(gateway.plugin(HttpTimeout))
        } finally {
            StudioHttpClientFactory.closeAll()
        }
    }
}
