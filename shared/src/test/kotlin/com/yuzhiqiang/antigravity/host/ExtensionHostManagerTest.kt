package com.yuzhiqiang.antigravity.host

import com.yuzhiqiang.antigravity.core.platform.AppDataPaths
import com.yuzhiqiang.antigravity.host.model.ClientIntegrationState
import com.yuzhiqiang.antigravity.host.ownership.HostOwnershipStore
import java.io.File
import java.nio.file.Files
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ExtensionHostManagerTest {
    private lateinit var tempDir: File
    private lateinit var settingsFile: File
    private var previousReceiptRoot: File? = null

    @BeforeTest
    fun setUp() {
        tempDir = Files.createTempDirectory("extension-host-test").toFile()
        settingsFile = File(tempDir, "settings.json")
        settingsFile.writeText("{\n  \"editor.fontSize\": 14\n}\n")
        previousReceiptRoot = HostOwnershipStore.receiptRootOverride
        HostOwnershipStore.receiptRootOverride = tempDir
    }

    @AfterTest
    fun tearDown() {
        HostOwnershipStore.receiptRootOverride = previousReceiptRoot
        tempDir.deleteRecursively()
    }

    @Test
    fun testEnableExtensionIntegrationInjectsSettingAndCreatesReceipt() {
        val proxyPort = 8330
        val result = HostOwnershipStore.enableExtension(settingsFile, proxyPort)
        assertTrue(result.isSuccess)

        val updatedContent = settingsFile.readText()
        assertTrue(updatedContent.contains("\"antigravity.studioProxyUrl\": \"http://127.0.0.1:8330\""))
        assertTrue(updatedContent.contains("\"editor.fontSize\": 14"))

        val receiptFile = File(tempDir, AppDataPaths.EXTENSION_RECEIPT_FILE_NAME)
        assertTrue(receiptFile.exists())

        val inspect = HostOwnershipStore.inspectExtensionIntegration(settingsFile, proxyPort)
        assertEquals(ClientIntegrationState.MANAGED, inspect.state)
        assertEquals("http://127.0.0.1:8330", inspect.configuredEndpoint)
        assertTrue(inspect.endpointMatches)
        assertTrue(inspect.canDisable)
    }

    @Test
    fun testEnableExtensionCleansUpLegacyHttpProxy() {
        settingsFile.writeText("{\n  \"http.proxy\": \"http://127.0.0.1:8888\",\n  \"editor.fontSize\": 14\n}\n")
        val proxyPort = 8330
        val result = HostOwnershipStore.enableExtension(settingsFile, proxyPort)
        assertTrue(result.isSuccess)

        val updatedContent = settingsFile.readText()
        assertTrue(updatedContent.contains("\"antigravity.studioProxyUrl\": \"http://127.0.0.1:8330\""))
        assertFalse(updatedContent.contains("http.proxy"))
        assertTrue(updatedContent.contains("\"editor.fontSize\": 14"))
    }

    @Test
    fun testDisableExtensionRestoresOriginalContentAndDeletesReceipt() {
        val proxyPort = 8330
        HostOwnershipStore.enableExtension(settingsFile, proxyPort).getOrThrow()

        val disableResult = HostOwnershipStore.disableExtension(listOf(settingsFile))
        assertTrue(disableResult.isSuccess)

        val restoredContent = settingsFile.readText()
        assertFalse(restoredContent.contains("antigravity.studioProxyUrl"))
        assertTrue(restoredContent.contains("\"editor.fontSize\": 14"))

        val receiptFile = File(tempDir, AppDataPaths.EXTENSION_RECEIPT_FILE_NAME)
        assertFalse(receiptFile.exists())

        val inspect = HostOwnershipStore.inspectExtensionIntegration(settingsFile, proxyPort)
        assertEquals(ClientIntegrationState.OFFICIAL, inspect.state)
    }

    @Test
    fun testForceResetExtensionRemovesSettingAndLegacyServerUrl() {
        settingsFile.writeText("{\n  \"http.proxy\": \"http://127.0.0.1:9999\",\n  \"antigravity.studioProxyUrl\": \"http://127.0.0.1:9999\",\n  \"antigravity.serverUrl\": \"http://127.0.0.1:9999\"\n}\n")
        val resetResult = HostOwnershipStore.forceResetExtension(listOf(settingsFile))
        assertTrue(resetResult.isSuccess)

        val content = settingsFile.readText()
        assertFalse(content.contains("http.proxy"))
        assertFalse(content.contains("antigravity.studioProxyUrl"))
        assertFalse(content.contains("antigravity.serverUrl"))
    }

    @Test
    fun testEnvironmentOwnerExtensionIntegration() {
        var writtenEnv: String? = null
        HostOwnershipStore.environmentReader = { Result.success(writtenEnv) }
        HostOwnershipStore.environmentWriter = { writtenEnv = it; true }
        HostOwnershipStore.environmentClearer = { writtenEnv = null; true }

        val enableResult = HostOwnershipStore.enableEnvironment(HostOwnershipStore.EnvironmentOwner.EXTENSION, 8330)
        assertTrue(enableResult.isSuccess)
        assertEquals("http://127.0.0.1:8330", writtenEnv)
        assertTrue(HostOwnershipStore.isEnvironmentConfigured(HostOwnershipStore.EnvironmentOwner.EXTENSION, 8330))

        val disableResult = HostOwnershipStore.disableEnvironment(HostOwnershipStore.EnvironmentOwner.EXTENSION)
        assertTrue(disableResult.isSuccess)
        assertEquals(null, writtenEnv)
    }

    @Test
    fun testVsCodeDetection() {
        val manager = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
        // 检测方法应平稳执行，不抛出任何异常
        val isInstalled = manager.isVsCodeInstalled()
        val app = manager.findInstalledVsCodeApp()
        if (isInstalled) {
            assertTrue(app != null)
            assertTrue(app.exists())
        }
    }
}

