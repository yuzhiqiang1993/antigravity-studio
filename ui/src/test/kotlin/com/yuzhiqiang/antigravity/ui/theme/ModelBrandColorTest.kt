package com.yuzhiqiang.antigravity.ui.theme

import androidx.compose.ui.graphics.Color
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue

class ModelBrandColorTest {

    @Test
    fun testModelBrandColorsForKnownFamilies() {
        // Gemini family
        val geminiDark = StudioThemeColors.modelBrandColor("gemini-2.5-flash", isDark = true)
        val geminiLight = StudioThemeColors.modelBrandColor("gemini-1.5-pro", isDark = false)
        assertEquals(Color(0xFF60A5FA), geminiDark)
        assertEquals(Color(0xFF2563EB), geminiLight)

        // Claude family
        val claudeDark = StudioThemeColors.modelBrandColor("claude-3-7-sonnet", isDark = true)
        val claudeLight = StudioThemeColors.modelBrandColor("claude-3-5-haiku", isDark = false)
        assertEquals(Color(0xFFFBBF24), claudeDark)
        assertEquals(Color(0xFFD97706), claudeLight)

        // GPT family
        val gptDark = StudioThemeColors.modelBrandColor("gpt-4o", isDark = true)
        val gptLight = StudioThemeColors.modelBrandColor("chatgpt-4o-latest", isDark = false)
        assertEquals(Color(0xFF34D399), gptDark)
        assertEquals(Color(0xFF059669), gptLight)

        // DeepSeek family
        val dsDark = StudioThemeColors.modelBrandColor("deepseek-r1", isDark = true)
        assertEquals(Color(0xFF818CF8), dsDark)

        // Qwen family
        val qwenDark = StudioThemeColors.modelBrandColor("qwen-max", isDark = true)
        assertEquals(Color(0xFFC084FC), qwenDark)

        // Fallback family
        val unknown = StudioThemeColors.modelBrandColor("custom-finetuned", isDark = true)
        assertEquals(Color(0xFF94A3B8), unknown)

        // Different families have distinct colors
        assertNotEquals(geminiDark, claudeDark)
        assertNotEquals(geminiDark, gptDark)
        assertNotEquals(claudeDark, gptDark)
    }

    @Test
    fun testServingGlowColorsFollowsThemeAndDeeperStreamer() {
        val defaultPrimary = Color(0xFF123456)
        val defaultTertiary = Color(0xFF654321)

        val servingDark = StudioThemeColors.servingGlowColors(isDark = true, defaultPrimary, defaultTertiary)
        val servingLight = StudioThemeColors.servingGlowColors(isDark = false, defaultPrimary, defaultTertiary)

        // 边框直接跟随主题色
        assertEquals(defaultPrimary, servingDark.baseBorder)
        assertEquals(defaultPrimary, servingLight.baseBorder)
        assertEquals(defaultPrimary, servingDark.breathingGlow)
        assertEquals(defaultPrimary, servingLight.breathingGlow)

        // 跑马线是比主题色更深一个层次的颜色
        val deeperDark = StudioThemeColors.deeperServingStreamerColor(defaultPrimary, isDark = true)
        val deeperLight = StudioThemeColors.deeperServingStreamerColor(defaultPrimary, isDark = false)
        assertEquals(deeperDark, servingDark.headBeam)
        assertEquals(deeperLight, servingLight.headBeam)

        // 浅色模式下压暗加深
        assertTrue(servingLight.headBeam.red < defaultPrimary.red)
        assertTrue(servingLight.headBeam.green < defaultPrimary.green)
        assertTrue(servingLight.headBeam.blue < defaultPrimary.blue)

        // 6. 静态边框解析函数独立校验（支持简写及全名变体）
        assertEquals(Color(0xFF60A5FA), StudioThemeColors.servingModelBorderColor("gemini", isDark = true, defaultPrimary))
        assertEquals(Color(0xFF60A5FA), StudioThemeColors.servingModelBorderColor("gemini-2.5-flash", isDark = true, defaultPrimary))
        assertEquals(Color(0xFFFBBF24), StudioThemeColors.servingModelBorderColor("claude", isDark = true, defaultPrimary))
        assertEquals(Color(0xFFFBBF24), StudioThemeColors.servingModelBorderColor("claude-3-7-sonnet", isDark = true, defaultPrimary))
        assertEquals(defaultPrimary, StudioThemeColors.servingModelBorderColor(null, isDark = true, defaultPrimary))

        // 7. 概览模块拓扑卡片与账号模块卡片的 Gemini / Claude 静态边框色保持严格跨模块一致
        assertEquals(StudioThemeColors.modelBrandColor("gemini", isDark = true), StudioThemeColors.servingModelBorderColor("gemini", isDark = true, defaultPrimary))
        assertEquals(StudioThemeColors.modelBrandColor("gemini", isDark = false), StudioThemeColors.servingModelBorderColor("gemini", isDark = false, defaultPrimary))
        assertEquals(StudioThemeColors.modelBrandColor("claude", isDark = true), StudioThemeColors.servingModelBorderColor("claude", isDark = true, defaultPrimary))
        assertEquals(StudioThemeColors.modelBrandColor("claude", isDark = false), StudioThemeColors.servingModelBorderColor("claude", isDark = false, defaultPrimary))

        // 8. 专属模型辅助颜色 geminiModelColor 与 claudeModelColor 与品牌规范色完全一致
        assertEquals(Color(0xFF60A5FA), StudioThemeColors.geminiModelColor(isDark = true))
        assertEquals(Color(0xFF2563EB), StudioThemeColors.geminiModelColor(isDark = false))
        assertEquals(Color(0xFFFBBF24), StudioThemeColors.claudeModelColor(isDark = true))
        assertEquals(Color(0xFFD97706), StudioThemeColors.claudeModelColor(isDark = false))
    }
}
