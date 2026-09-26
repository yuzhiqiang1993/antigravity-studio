package com.yuzhiqiang.antigravity.host

import kotlin.test.Test
import kotlin.test.assertFailsWith

class HostStatusInspectorTest {
    @Test
    fun invalidHostCanBeRejectedWithoutStoresOrProxyServer() {
        assertFailsWith<IllegalArgumentException> {
            HostStatusInspector().inspectSingle("unknown", 8321, false, emptyMap())
        }
    }
}
