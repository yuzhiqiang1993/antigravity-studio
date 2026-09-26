package com.yuzhiqiang.antigravity.domain.model

import kotlin.test.Test
import kotlin.test.assertEquals

class OutboundProxyStatusTest {
    @Test
    fun addressesPreserveHostnamesAndBracketIpv6Once() {
        for ((host, expected) in listOf(
            "127.0.0.1" to "127.0.0.1:7890",
            "localhost" to "localhost:7890",
            "::1" to "[::1]:7890",
            "[::1]" to "[::1]:7890"
        )) {
            assertEquals(expected, NetworkProxyEndpoint(OutboundProxyProtocol.HTTP, host, 7890).address)
        }
    }
}
