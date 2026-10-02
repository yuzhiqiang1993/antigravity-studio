package com.yuzhiqiang.antigravity.domain.model

import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlin.test.*

class ReduceMotionConfigTest {
    @Test
    fun oldConfigDefaultsToNormalMotionAndPreferenceRoundTrips() {
        assertFalse(Json.decodeFromString<AppConfig>("{}").reduceMotion)
        val config = AppConfig(reduceMotion = true)
        assertTrue(Json.decodeFromString<AppConfig>(Json.encodeToString(config)).reduceMotion)
    }
}
