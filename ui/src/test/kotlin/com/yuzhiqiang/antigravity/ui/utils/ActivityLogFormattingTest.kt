package com.yuzhiqiang.antigravity.ui.utils

import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.i18n.StringsZh
import kotlinx.serialization.json.Json
import kotlin.test.*

class ActivityLogFormattingTest {
    @Test
    fun totalIncludesCacheWriteAndUnattributedAndPreservesZeroAndMissing() {
        val log = ActivityLog("id", method = "POST", path = "/test", inputTokens = 10,
            outputTokens = 20, cacheReadTokens = 30, cacheWriteTokens = 40, reasoningTokens = 50, unattributedTokens = 60)
        assertEquals(210L, log.displayTotalTokens)
        assertEquals(250L, log.copy(totalTokens = 250).displayTotalTokens)
        assertEquals(0L, ActivityLog("zero", method = "POST", path = "/test", totalTokens = 0).displayTotalTokens)
        assertNull(ActivityLog("empty", method = "POST", path = "/test").displayTotalTokens)
        assertTrue(activityTokenDetails(log, StringsZh).contains("缓存写入: 40"))
    }

    @Test
    fun oldJsonKeepsNewTimingMissingAndZeroIsValid() {
        val old = Json.decodeFromString<ActivityLog>("""{"id":"id","method":"POST","path":"/test","first_token_ms":0}""")
        assertNull(old.firstTextMs)
        assertEquals(0L, old.firstTokenMs)
        val json = Json.encodeToString(ActivityLog.serializer(), old.copy(firstTextMs = 0))
        assertEquals(0L, Json.decodeFromString<ActivityLog>(json).firstTextMs)
    }

    @Test
    fun costLabelsKeepUnknownFreeTinyAndLowerBoundDistinct() {
        assertEquals("未定价", formatActivityCost(ActivityCostEstimate(null), StringsZh))
        assertEquals("≈$0.000", formatActivityCost(ActivityCostEstimate(0.0), StringsZh))
        assertEquals("<$0.001", formatActivityCost(ActivityCostEstimate(0.00001), StringsZh))
        assertEquals("<$0.001", formatActivityCost(ActivityCostEstimate(0.00000001), StringsZh))
        assertEquals("≥$0.123", formatActivityCost(ActivityCostEstimate(0.1239, lowerBound = true), StringsZh))
    }
}
