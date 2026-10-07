package com.yuzhiqiang.antigravity.domain.model.account

import kotlinx.serialization.json.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class AccountPoolRelayStrategySerializationTest {

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    @Test
    fun testValidStrategiesDeserializeCorrectly() {
        val failoverJson = """{"strategy": "FAILOVER_RELAY"}"""
        val resetJson = """{"strategy": "RESET_FIRST"}"""
        val stickyJson = """{"strategy": "STICKY_SESSION"}"""
        val rrJson = """{"strategy": "ROUND_ROBIN"}"""

        assertEquals(AccountPoolRelayStrategy.FAILOVER_RELAY, json.decodeFromString<AccountPoolRelayConfig>(failoverJson).strategy)
        assertEquals(AccountPoolRelayStrategy.RESET_FIRST, json.decodeFromString<AccountPoolRelayConfig>(resetJson).strategy)
        assertEquals(AccountPoolRelayStrategy.STICKY_SESSION, json.decodeFromString<AccountPoolRelayConfig>(stickyJson).strategy)
        assertEquals(AccountPoolRelayStrategy.ROUND_ROBIN, json.decodeFromString<AccountPoolRelayConfig>(rrJson).strategy)
    }

    @Test
    fun testLegacyAndUnknownStrategiesFallbackToDefaultFailoverRelay() {
        // 历史旧配置不再特殊映射兼容，对应不上时直接使用默认策略 FAILOVER_RELAY
        val legacyExpiringJson = """{"strategy": "EXPIRING_FIRST"}"""
        val legacyPrimaryJson = """{"strategy": "PRIMARY_FIRST"}"""
        val unknownRandomJson = """{"strategy": "UNKNOWN_CUSTOM_STRATEGY"}"""
        val emptyStringJson = """{"strategy": ""}"""

        assertEquals(AccountPoolRelayStrategy.FAILOVER_RELAY, json.decodeFromString<AccountPoolRelayConfig>(legacyExpiringJson).strategy)
        assertEquals(AccountPoolRelayStrategy.FAILOVER_RELAY, json.decodeFromString<AccountPoolRelayConfig>(legacyPrimaryJson).strategy)
        assertEquals(AccountPoolRelayStrategy.FAILOVER_RELAY, json.decodeFromString<AccountPoolRelayConfig>(unknownRandomJson).strategy)
        assertEquals(AccountPoolRelayStrategy.FAILOVER_RELAY, json.decodeFromString<AccountPoolRelayConfig>(emptyStringJson).strategy)

        // fromString 确认历史代码直接移除，不再有任何特殊映射
        assertNull(AccountPoolRelayStrategy.fromString("EXPIRING_FIRST"))
        assertNull(AccountPoolRelayStrategy.fromString("PRIMARY_FIRST"))
        assertNull(AccountPoolRelayStrategy.fromString("UNKNOWN"))
    }
}
