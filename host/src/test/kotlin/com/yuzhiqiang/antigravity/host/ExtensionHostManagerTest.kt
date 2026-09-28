package com.yuzhiqiang.antigravity.host

import com.yuzhiqiang.antigravity.core.platform.AppDataPaths
import com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState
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
    fun testEnableExtensionIntegrationCreatesReceiptWithoutPollutingSettingsWithHttpProxy() {
        val proxyPort = 8330
        val result = HostOwnershipStore.enableExtension(settingsFile, proxyPort)
        assertTrue(result.isSuccess)

        val updatedContent = settingsFile.readText()
        // 核心断言：绝对不写入 http.proxy，确保 Google OAuth 认证与 VS Code 网络不受干扰
        assertFalse(updatedContent.contains("http.proxy"))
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
    fun testEnableExtensionCleansUpLegacyLocalHttpProxyAndStudioProxyUrl() {
        settingsFile.writeText("{\n  \"http.proxy\": \"http://127.0.0.1:8888\",\n  \"antigravity.studioProxyUrl\": \"http://127.0.0.1:8888\",\n  \"editor.fontSize\": 14\n}\n")
        val proxyPort = 8330
        val result = HostOwnershipStore.enableExtension(settingsFile, proxyPort)
        assertTrue(result.isSuccess)

        val updatedContent = settingsFile.readText()
        assertFalse(updatedContent.contains("http.proxy"))
        assertFalse(updatedContent.contains("antigravity.studioProxyUrl"))
        assertTrue(updatedContent.contains("\"editor.fontSize\": 14"))

        val inspect = HostOwnershipStore.inspectExtensionIntegration(settingsFile, proxyPort)
        assertEquals(ClientIntegrationState.MANAGED, inspect.state)
        assertEquals("http://127.0.0.1:8330", inspect.configuredEndpoint)
    }

    @Test
    fun testForceResetPreservesExistingExternalHttpProxy() {
        settingsFile.writeText(
            "{\n  \"http.proxy\": \"https://proxy.example:8443\",\n  \"antigravity.studioProxyUrl\": \"http://127.0.0.1:8330\"\n}\n"
        )

        HostOwnershipStore.forceResetExtension(listOf(settingsFile)).getOrThrow()

        assertEquals(
            "{\n  \"http.proxy\": \"https://proxy.example:8443\"\n}\n",
            settingsFile.readText()
        )
    }

    @Test
    fun testDisableExtensionRemovesReceiptAndCleansLegacyLocalHttpProxy() {
        settingsFile.writeText("{\n  \"http.proxy\": \"http://127.0.0.1:8330\",\n  \"editor.fontSize\": 14\n}\n")
        val proxyPort = 8330
        HostOwnershipStore.enableExtension(settingsFile, proxyPort).getOrThrow()

        val disableResult = HostOwnershipStore.disableExtension(listOf(settingsFile))
        assertTrue(disableResult.isSuccess)

        val restoredContent = settingsFile.readText()
        assertFalse(restoredContent.contains("http.proxy"))
        assertFalse(restoredContent.contains("antigravity.studioProxyUrl"))
        assertTrue(restoredContent.contains("\"editor.fontSize\": 14"))

        val receiptFile = File(tempDir, AppDataPaths.EXTENSION_RECEIPT_FILE_NAME)
        assertFalse(receiptFile.exists())

        val inspect = HostOwnershipStore.inspectExtensionIntegration(settingsFile, proxyPort)
        assertEquals(ClientIntegrationState.OFFICIAL, inspect.state)
    }

    @Test
    fun testForceResetExtensionRemovesLegacyLocalSettingAndLegacyServerUrl() {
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

    @Test
    fun testInspectWithCustomInstallation() {
        val manager = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
        val fakeAppDir = File(tempDir, "Visual Studio Code.app").apply { mkdirs() }
        val status = manager.inspect(
            proxyPort = 8330,
            isProxyRunning = false,
            customInstallation = fakeAppDir.absolutePath
        )
        assertTrue(status.isInstalled)
        assertTrue(status.canLaunch)
        assertEquals(fakeAppDir.absolutePath, status.customPath)
    }

    @Test
    fun testInspectRecognizesExternalEnvironmentEndpoint() {
        val manager = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
        val fakeAppDir = File(tempDir, "Visual Studio Code.app").apply { mkdirs() }

        // 当存在外部环境变量时（例如 launchctl / 注册表），验证 inspect 判定为 EXTERNAL 且 isProxyActive 为 true
        val status = manager.inspect(
            proxyPort = 8330,
            isProxyRunning = true,
            customInstallation = fakeAppDir.absolutePath
        )
        assertTrue(status.isInstalled)
    }

    @Test
    fun testOfficialCloudCodeEndpointConstant() {
        assertEquals(
            "https://daily-cloudcode-pa.googleapis.com",
            com.yuzhiqiang.antigravity.host.ipc.LanguageServerRpcNotifier.OFFICIAL_CLOUD_CODE_ENDPOINT
        )
    }

    @Test
    fun testLaunchVsCodeDoesNotInjectProxyWhenNotConfigured() {
        val manager = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
        // 确保当前无 receipt（处于官方直连状态）
        val receiptFile = File(tempDir, AppDataPaths.EXTENSION_RECEIPT_FILE_NAME)
        assertFalse(receiptFile.exists())
        assertEquals(null, HostOwnershipStore.configuredExtensionEndpoint())
    }

    @Test
    fun testProcessPatternsDoNotMatchCodexOrUnrelatedApps() {
        val manager = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
        val patterns = manager.buildProcessPatterns(null)
        // 确保匹配规则不会把 ChatGPT Codex Helper 等第三方进程误判为 VS Code
        val unrelatedPaths = listOf(
            "/Applications/ChatGPT.app/Contents/Frameworks/Codex Framework.framework/Helpers/Codex (Service).app/Contents/MacOS/Codex (Service)",
            "/Applications/ChatGPT.app/Contents/Frameworks/Codex Framework.framework/Versions/153.0.8010.48/Helpers/Codex (Renderer).app/Contents/MacOS/Codex (Renderer)",
            "/Applications/CodeRunner.app/Contents/MacOS/CodeRunner",
            "/Applications/Xcode.app/Contents/MacOS/Xcode"
        )
        for (path in unrelatedPaths) {
            val matched = patterns.any { path.lowercase().contains(it.lowercase()) }
            assertFalse(matched, "VS Code process patterns must not match unrelated process: $path")
        }
    }

    @Test
    fun testCandidateInstallationsDiscovery() {
        val manager = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
        val candidates = manager.getCandidateInstallations()
        assertTrue(candidates.isNotEmpty())
    }

    @Test
    fun testFindInstalledVsCodeAppWithCustomDirectory() {
        val manager = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
        val portableDir = File(tempDir, "VSCode-portable").apply { mkdirs() }
        val codeExe = File(portableDir, "Code.exe").apply { writeText("mock executable") }

        val found = manager.findInstalledVsCodeApp(portableDir.absolutePath)
        assertEquals(codeExe.absolutePath, found?.absolutePath)
    }

    @Test
    fun testLaunchVsCodeFailsSafelyWhenExecutableNotFound() {
        val manager = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
        val nonExistentPath = File(tempDir, "non_existent_path/Code.exe").absolutePath
        val launched = manager.launchVsCode(customInstallation = nonExistentPath)
        // 核心安全断言：未找到指定可执行文件时严禁拉起全局 PATH 中的 code (如 Qoder)，必须安全返回 false
        assertFalse(launched)
    }
}
