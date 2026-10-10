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

    @Test
    fun normalizeBaseUrlAutomaticallyPrependsScheme() {
        assertEquals("https://api.openai.com/v1", normalizeBaseUrl("api.openai.com/v1"))
        assertEquals("https://api.deepseek.com", normalizeBaseUrl("api.deepseek.com"))
        assertEquals("http://localhost:8000/v1", normalizeBaseUrl("localhost:8000/v1"))
        assertEquals("http://127.0.0.1:11434/v1", normalizeBaseUrl("127.0.0.1:11434/v1"))
        assertEquals("http://192.168.1.100:8000/v1", normalizeBaseUrl("http://192.168.1.100:8000/v1"))
        assertEquals("https://api.example.com", normalizeBaseUrl("https://api.example.com"))
        assertEquals("", normalizeBaseUrl("   "))
    }

    @Test
    fun detectPresetIdRecognizesMagpie() {
        assertEquals("magpie", detectPresetId("http://127.0.0.1:3425/v1"))
        assertEquals("cpa", detectPresetId("http://127.0.0.1:8317/v1"))
    }

    @Test
    fun magpiePresetIsPlacedBeforeCpa() {
        val allPresets = com.yuzhiqiang.antigravity.ui.presets.ProviderPresets.allPresets
        val magpieIndex = allPresets.indexOfFirst { it.id == "magpie" }
        val cpaIndex = allPresets.indexOfFirst { it.id == "cpa" }

        kotlin.test.assertTrue(magpieIndex >= 0, "Magpie preset should exist")
        kotlin.test.assertTrue(cpaIndex >= 0, "CPA preset should exist")
        kotlin.test.assertTrue(magpieIndex < cpaIndex, "Magpie preset should be placed before CPA")

        val magpie = allPresets[magpieIndex]
        assertEquals("Magpie", magpie.name)
        assertEquals("http://127.0.0.1:3425/v1", magpie.defaultBaseUrl)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_CHAT_COMPLETIONS, magpie.protocol)
    }
}
