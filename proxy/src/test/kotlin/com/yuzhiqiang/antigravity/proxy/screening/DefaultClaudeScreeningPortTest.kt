package com.yuzhiqiang.antigravity.proxy.screening

import org.junit.Test
import kotlin.test.*

class DefaultClaudeScreeningPortTest {

    @Test
    fun testEndpointPriorityPrioritizesDaily() {
        val endpoints = DefaultClaudeScreeningPort.getEndpoints()
        assertTrue(endpoints.isNotEmpty())
        assertTrue(endpoints.first().contains("daily-cloudcode-pa.googleapis.com"))
    }
}

