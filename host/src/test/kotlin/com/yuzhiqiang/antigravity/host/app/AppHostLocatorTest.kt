package com.yuzhiqiang.antigravity.host.app

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class AppHostLocatorTest {

    @Test
    fun testParseRegistryAppPathRegSz() {
        val output = """
            HKEY_LOCAL_MACHINE\Software\Microsoft\Windows\CurrentVersion\App Paths\antigravity.exe
                (Default)    REG_SZ    C:\Program Files\Antigravity\antigravity.exe
        """.trimIndent()
        assertEquals(
            "C:\\Program Files\\Antigravity\\antigravity.exe",
            AppHostLocator.parseRegistryAppPath(output)
        )
    }

    @Test
    fun testParseRegistryAppPathRegExpandSzWithQuotes() {
        val output = """
            HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\App Paths\antigravity.exe
                (Default)    REG_EXPAND_SZ    "C:\Users\test\AppData\Local\Programs\Antigravity\antigravity.exe"
        """.trimIndent()
        assertEquals(
            "C:\\Users\\test\\AppData\\Local\\Programs\\Antigravity\\antigravity.exe",
            AppHostLocator.parseRegistryAppPath(output)
        )
    }

    @Test
    fun testParseRegistryAppPathEmptyOrMissing() {
        assertNull(AppHostLocator.parseRegistryAppPath(""))
        assertNull(AppHostLocator.parseRegistryAppPath("ERROR: The system was unable to find the specified registry key."))
    }
}
