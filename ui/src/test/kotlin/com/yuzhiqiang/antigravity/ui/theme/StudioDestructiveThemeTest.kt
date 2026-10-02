package com.yuzhiqiang.antigravity.ui.theme

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue

class StudioDestructiveThemeTest {

    @Test
    fun `darkStatusColors has white text on error and destructive to prevent dark text on red`() {
        val dark = AppTokens.darkStatusColors
        assertEquals(Color.White, dark.onError, "Dark theme onError must be white to prevent dark-on-red low contrast")
        assertEquals(Color.White, dark.onDestructive, "Dark theme onDestructive must be white")
        assertNotEquals(Color(0xFF450A0A), dark.onError, "Dark theme onError must NOT be dark brown/black-red")
    }

    @Test
    fun `darkStatusColors destructive background is dark-toned and high contrast with white`() {
        val dark = AppTokens.darkStatusColors
        assertEquals(Color(0xFF991B1B), dark.destructive, "Destructive background should be deep crimson (#991B1B)")
        // White luminance is 1.0, dark red luminance should be <= 0.2 to ensure >= 7:1 contrast
        assertTrue(dark.destructive.luminance() < 0.25f, "Destructive background should be dark-toned")
        assertTrue(dark.destructiveBorder.alpha > 0f, "Destructive border should have subtle glow alpha")
    }

    @Test
    fun `darkColorScheme in ThemePalettes has high contrast onError`() {
        val darkScheme = ThemePalettes.getColorScheme(ThemePalette.WHITE, isDark = true)
        assertEquals(Color(0xFFFFFFFF), darkScheme.onError, "ThemePalettes dark onError must be white")
        assertEquals(Color(0xFFF87171), darkScheme.error, "ThemePalettes dark error should be gentle dark red")
    }

    @Test
    fun `lightStatusColors has complete destructive tokens`() {
        val light = AppTokens.lightStatusColors
        assertEquals(Color.White, light.onDestructive)
        assertEquals(Color(0xFFB91C1C), light.destructive)
        assertTrue(light.destructiveBorder.alpha > 0f)
    }
}
