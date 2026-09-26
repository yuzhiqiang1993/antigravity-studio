package com.yuzhiqiang.antigravity.core.platform

import org.junit.Assume.assumeTrue
import kotlin.test.Test
import kotlin.test.assertEquals

class DesktopPlatformServiceTest {
    @Test
    fun clipboardRoundTrip() {
        // Clipboard access changes the user's desktop; opt in explicitly for this integration test.
        assumeTrue(System.getProperty("studio.test.desktopIntegration") == "true")
        val previous = DesktopPlatformService.readFromClipboard()
        try {
            val text = "Antigravity-Studio-Test-${System.currentTimeMillis()}"
            if (DesktopPlatformService.copyToClipboard(text)) {
                assertEquals(text, DesktopPlatformService.readFromClipboard())
            }
        } finally {
            previous?.let { DesktopPlatformService.copyToClipboard(it) }
        }
    }
}
