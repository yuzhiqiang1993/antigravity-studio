package com.yuzhiqiang.antigravity.domain.model

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class ModelCompressionPolicyTest {

    @Test
    fun defaultForCustomModelProduces256kPresetWhenUnconstrained() {
        val policy = ModelCompressionPolicy.defaultForCustomModel()
        assertEquals(256_000L, policy.maxTokenLimit)
        assertEquals(138_240L, policy.tokenThreshold)
        assertEquals(16_384L, policy.maxOutputTokens)
        policy.validate()
    }

    @Test
    fun defaultForCustomModelAdaptsToSmallerContextWindow() {
        val policy = ModelCompressionPolicy.defaultForCustomModel(
            contextWindow = 64_000L,
            outputTokenLimit = 8_192L
        )
        assertEquals(32_000L, policy.maxTokenLimit)
        assertEquals(17_280L, policy.tokenThreshold)
        assertEquals(8_192L, policy.maxOutputTokens)
        policy.validate()
    }

    @Test
    fun defaultForCustomModelRespectsExplicitOutputTokenLimit() {
        val policy = ModelCompressionPolicy.defaultForCustomModel(
            contextWindow = 1_000_000L,
            outputTokenLimit = 4_096L
        )
        assertEquals(500_000L, policy.maxTokenLimit)
        assertEquals(270_000L, policy.tokenThreshold)
        assertEquals(4_096L, policy.maxOutputTokens)
        policy.validate()
    }
}
