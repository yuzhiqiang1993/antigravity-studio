package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import com.yuzhiqiang.antigravity.ui.utils.readFromClipboard
import kotlinx.serialization.json.Json
import kotlin.test.*

class WindowStateConfigTest {

    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
    }

    @Test
    fun testWindowStateConfigSerialization() {
        val original = WindowStateConfig(
            width = 1440,
            height = 900,
            x = 100,
            y = 80,
            isMaximized = true
        )
        val encoded = json.encodeToString(WindowStateConfig.serializer(), original)
        assertTrue(encoded.contains("\"width\":1440"))
        assertTrue(encoded.contains("\"height\":900"))
        assertTrue(encoded.contains("\"x\":100"))
        assertTrue(encoded.contains("\"y\":80"))
        assertTrue(encoded.contains("\"is_maximized\":true"))

        val decoded = json.decodeFromString(WindowStateConfig.serializer(), encoded)
        assertEquals(original, decoded)
    }

    @Test
    fun testWindowStateConfigDefaults() {
        val defaultState = WindowStateConfig()
        assertEquals(1280, defaultState.width)
        assertEquals(820, defaultState.height)
        assertNull(defaultState.x)
        assertNull(defaultState.y)
        assertFalse(defaultState.isMaximized)
    }

    @Test
    fun testAppConfigWithWindowStateIntegration() {
        val config = AppConfig(
            windowState = WindowStateConfig(width = 1600, height = 1000, isMaximized = false),
            desktopNotificationsEnabled = true
        )
        val encoded = json.encodeToString(AppConfig.serializer(), config)
        assertTrue(encoded.contains("\"window_state\""))
        assertTrue(encoded.contains("\"desktop_notifications_enabled\":true"))

        val decoded = json.decodeFromString(AppConfig.serializer(), encoded)
        assertEquals(1600, decoded.windowState.width)
        assertEquals(1000, decoded.windowState.height)
        assertTrue(decoded.desktopNotificationsEnabled)
    }

    @Test
    fun testClipboardUtilsFacade() {
        val testText = "Antigravity-Studio-Test-${System.currentTimeMillis()}"
        val copyResult = copyToClipboard(testText)
        if (copyResult) {
            val readResult = readFromClipboard()
            assertEquals(testText, readResult)
        }
    }
}
