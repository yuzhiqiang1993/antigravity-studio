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
}
