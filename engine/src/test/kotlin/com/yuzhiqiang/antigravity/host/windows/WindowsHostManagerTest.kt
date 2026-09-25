package com.yuzhiqiang.antigravity.host.windows

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class WindowsHostManagerTest {

    @Test
    fun testParseCloudCodeUrlRegSz() {
        val output = """
            HKEY_CURRENT_USER\Environment
                CLOUD_CODE_URL    REG_SZ    http://127.0.0.1:51123/v1
        """.trimIndent()
        assertEquals("http://127.0.0.1:51123/v1", WindowsHostManager.parseCloudCodeUrl(output))
    }

    @Test
    fun testParseCloudCodeUrlRegExpandSz() {
        val output = """
            HKEY_CURRENT_USER\Environment
                CLOUD_CODE_URL    REG_EXPAND_SZ    https://api.example.com
        """.trimIndent()
        assertEquals("https://api.example.com", WindowsHostManager.parseCloudCodeUrl(output))
    }

    @Test
    fun testParseCloudCodeUrlMissingKey() {
        val output = "ERROR: The system was unable to find the specified registry key or value."
        assertNull(WindowsHostManager.parseCloudCodeUrl(output))
    }

    @Test
    fun testParseCloudCodeUrlEmpty() {
        assertNull(WindowsHostManager.parseCloudCodeUrl(""))
        assertNull(WindowsHostManager.parseCloudCodeUrl("   \n\n  "))
    }

    @Test
    fun testWindowsUser32InstanceSafeAccess() {
        // 在非 Windows 环境下应安全返回 null 而不抛出异常
        val instance = WindowsHostManager.WindowsUser32.INSTANCE
        if (!System.getProperty("os.name", "").lowercase().contains("win")) {
            assertNull(instance)
        }
    }

    @Test
    fun testBroadcastEnvironmentChangeSafeOnNonWindows() {
        // 在非 Windows 平台调用广播应直接早退，不抛出任何异常，更不得尝试拉起 powershell.exe
        WindowsHostManager.broadcastEnvironmentChangeAsync()
    }

    @Test
    fun testParseCloudCodeUrlTabsAndCaseInsensitivity() {
        val output = "\tcloud_code_url\tREG_SZ\thttp://localhost:11434/v1\t\r\n"
        assertEquals("http://localhost:11434/v1", WindowsHostManager.parseCloudCodeUrl(output))
    }

    @Test
    fun testParseCloudCodeUrlWithMultipleRegistryEntries() {
        val output = """
            HKEY_CURRENT_USER\Environment
                Path    REG_EXPAND_SZ    C:\Users\test\bin
                CLOUD_CODE_URL    REG_SZ    http://127.0.0.1:8080/v1
                TEMP    REG_EXPAND_SZ    C:\Users\test\AppData\Local\Temp
        """.trimIndent()
        assertEquals("http://127.0.0.1:8080/v1", WindowsHostManager.parseCloudCodeUrl(output))
    }
}

