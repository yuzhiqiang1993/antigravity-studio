package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.ui.unit.dp
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class StudioTooltipTest {

    @Test
    fun testStudioTooltipDefaults() {
        assertEquals(380.dp, StudioTooltipDefaults.DefaultMaxWidth)
        assertEquals(480.dp, StudioTooltipDefaults.WideMaxWidth)
        assertEquals(240.dp, StudioTooltipDefaults.CompactMaxWidth)
        assertEquals(32.dp, StudioTooltipDefaults.MinWidth)
        assertEquals(4.dp, StudioTooltipDefaults.ShadowElevation)
        assertTrue(StudioTooltipDefaults.DefaultMaxWidth > 200.dp, "DefaultMaxWidth must exceed M3 PlainTooltip 200dp constraint")
    }
}
