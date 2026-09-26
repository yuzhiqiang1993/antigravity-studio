package com.yuzhiqiang.antigravity.network

import kotlin.test.Test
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
}
