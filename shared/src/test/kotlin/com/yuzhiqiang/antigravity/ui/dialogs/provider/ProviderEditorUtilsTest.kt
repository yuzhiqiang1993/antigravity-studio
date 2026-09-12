package com.yuzhiqiang.antigravity.ui.dialogs.provider

import kotlin.test.Test
import kotlin.test.assertEquals

class ProviderEditorUtilsTest {

    @Test
    fun formatTokenDisplayDecimalThousandsFormatsCorrectly() {
        assertEquals("640K", formatTokenDisplay(640_000L))
        assertEquals("256K", formatTokenDisplay(256_000L))
        assertEquals("384K", formatTokenDisplay(384_000L))
        assertEquals("512K", formatTokenDisplay(512_000L))
        assertEquals("768K", formatTokenDisplay(768_000L))
        assertEquals("896K", formatTokenDisplay(896_000L))
        assertEquals("350K", formatTokenDisplay(350_000L))
        assertEquals("140K", formatTokenDisplay(140_000L))
        assertEquals("1M", formatTokenDisplay(1_000_000L))
    }

    @Test
    fun formatTokenDisplayBinaryThousandsFormatsCorrectly() {
        assertEquals("16K", formatTokenDisplay(16_384L))
        assertEquals("32K", formatTokenDisplay(32_768L))
        assertEquals("64K", formatTokenDisplay(65_536L))
        assertEquals("128K", formatTokenDisplay(131_072L))
        assertEquals("256K", formatTokenDisplay(262_144L))
        assertEquals("512K", formatTokenDisplay(524_288L))
        assertEquals("1M", formatTokenDisplay(1_048_576L))
    }
}
