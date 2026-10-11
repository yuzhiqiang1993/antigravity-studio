package com.yuzhiqiang.antigravity.ui.components

import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.SubagentModelMode
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class StudioPillGroupTest {

    @Test
    fun `test StudioPillOption construction with and without badge`() {
        val optionWithBadge = StudioPillOption(
            value = OutboundProxyMode.AUTO,
            label = "智能选择",
            badge = "推荐"
        )
        assertEquals(OutboundProxyMode.AUTO, optionWithBadge.value)
        assertEquals("智能选择", optionWithBadge.label)
        assertEquals("推荐", optionWithBadge.badge)

        val optionWithoutBadge = StudioPillOption(
            value = SubagentModelMode.INHERIT,
            label = "跟随主模型"
        )
        assertEquals(SubagentModelMode.INHERIT, optionWithoutBadge.value)
        assertEquals("跟随主模型", optionWithoutBadge.label)
        assertNull(optionWithoutBadge.badge)
    }

    @Test
    fun `test SubagentModelMode options consistency`() {
        val options = listOf(
            StudioPillOption(SubagentModelMode.OFFICIAL_DEFAULT, "官方默认 (兜底)"),
            StudioPillOption(SubagentModelMode.INHERIT, "跟随主模型"),
            StudioPillOption(SubagentModelMode.CUSTOM, "全局指定模型")
        )

        assertEquals(3, options.size)
        assertEquals(SubagentModelMode.OFFICIAL_DEFAULT, options[0].value)
        assertEquals(SubagentModelMode.INHERIT, options[1].value)
        assertEquals(SubagentModelMode.CUSTOM, options[2].value)
    }
}
