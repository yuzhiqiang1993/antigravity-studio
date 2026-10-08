package com.yuzhiqiang.antigravity.ui.theme

import androidx.compose.ui.graphics.Color
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals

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
    fun testServingGlowColorsDistinguishesGeminiAndClaude() {
        val defaultPrimary = Color(0xFF123456)
        val defaultTertiary = Color(0xFF654321)

        // 1. Gemini: 跑马灯流光统一跟随主题色，静态边框与底色为 Gemini 科技蓝
        val geminiDark = StudioThemeColors.servingGlowColors("gemini", isDark = true, defaultPrimary, defaultTertiary)
        val geminiLight = StudioThemeColors.servingGlowColors("gemini", isDark = false, defaultPrimary, defaultTertiary)
        assertEquals(defaultPrimary, geminiDark.headBeam)
        assertEquals(defaultTertiary, geminiDark.tailBeam)
        assertEquals(Color(0xFF60A5FA), geminiDark.baseBorder)
        assertEquals(Color(0xFF60A5FA), geminiDark.breathingGlow)
        assertEquals(defaultPrimary, geminiLight.headBeam)
        assertEquals(defaultTertiary, geminiLight.tailBeam)
        assertEquals(Color(0xFF2563EB), geminiLight.baseBorder)
        assertEquals(Color(0xFF2563EB), geminiLight.breathingGlow)

        // 2. Claude: 跑马灯流光统一跟随主题色，静态边框与底色为 Claude 琥珀暖金
        val claudeDark = StudioThemeColors.servingGlowColors("claude", isDark = true, defaultPrimary, defaultTertiary)
        val claudeLight = StudioThemeColors.servingGlowColors("claude", isDark = false, defaultPrimary, defaultTertiary)
        assertEquals(defaultPrimary, claudeDark.headBeam)
        assertEquals(defaultTertiary, claudeDark.tailBeam)
        assertEquals(Color(0xFFFBBF24), claudeDark.baseBorder)
        assertEquals(Color(0xFFFBBF24), claudeDark.breathingGlow)
        assertEquals(defaultPrimary, claudeLight.headBeam)
        assertEquals(defaultTertiary, claudeLight.tailBeam)
        assertEquals(Color(0xFFD97706), claudeLight.baseBorder)
        assertEquals(Color(0xFFD97706), claudeLight.breathingGlow)

        // 3. 静态边框在不同模型下具备绝对明显的色彩区分度，流光色彩则保持一致遵循主题色
        assertNotEquals(geminiDark.baseBorder, claudeDark.baseBorder)
        assertNotEquals(geminiLight.baseBorder, claudeLight.baseBorder)
        assertEquals(geminiDark.headBeam, claudeDark.headBeam)
        assertEquals(geminiDark.tailBeam, claudeDark.tailBeam)

        // 4. 双模型并发 (Mixed)
        val mixedDark = StudioThemeColors.servingGlowColors("mixed", isDark = true, defaultPrimary, defaultTertiary)
        assertEquals(defaultPrimary, mixedDark.headBeam)
        assertEquals(Color(0xFFFBBF24), mixedDark.baseBorder)

        // 5. 默认兜底
        val fallback = StudioThemeColors.servingGlowColors(null, isDark = true, defaultPrimary, defaultTertiary)
        assertEquals(defaultPrimary, fallback.headBeam)
        assertEquals(defaultTertiary, fallback.tailBeam)
        assertEquals(defaultPrimary, fallback.baseBorder)
        assertEquals(defaultPrimary, fallback.breathingGlow)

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
    }
}
