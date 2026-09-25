package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SettingsViewModelTest {

    private lateinit var tempDir: File
    private lateinit var configStore: ConfigStore
    private lateinit var proxyServer: LocalProxyServer
    private lateinit var notificationCenter: UiNotificationCenter
    private lateinit var viewModel: SettingsViewModel

    @Before
    fun setUp() {
        tempDir = File.createTempFile("settings_vm_test_", "")
        tempDir.delete()
        tempDir.mkdirs()

        configStore = ConfigStore(customRootDir = tempDir)
        proxyServer = LocalProxyServer(configStore)
        notificationCenter = UiNotificationCenter()
        viewModel = SettingsViewModel(
            configStore = configStore,
            proxyServer = proxyServer,
            usageRepository = null,
            notificationCenter = notificationCenter
        )
    }

    @After
    fun tearDown() {
        notificationCenter.reset()
        tempDir.deleteRecursively()
    }

    @Test
    fun testUpdateLanguage() = runBlocking {
        viewModel.updateLanguage(AppLanguage.EN_US)
        delay(50)
        assertEquals(AppLanguage.EN_US, I18nManager.currentLanguage)
        assertEquals("en-US", configStore.currentConfig.language)

        viewModel.updateLanguage(AppLanguage.ZH_CN)
        delay(50)
        assertEquals(AppLanguage.ZH_CN, I18nManager.currentLanguage)
        assertEquals("zh-CN", configStore.currentConfig.language)
    }

    @Test
    fun testUpdateThemeAndPalette() = runBlocking {
        viewModel.updateThemeMode("dark")
        delay(50)
        assertEquals("dark", configStore.currentConfig.themeMode)

        viewModel.updateThemePalette("monochrome")
        delay(50)
        assertEquals("monochrome", configStore.currentConfig.themePalette)
    }

    @Test
    fun testDeveloperModeToggle() = runBlocking {
        assertFalse(configStore.currentConfig.developerMode)
        viewModel.toggleDeveloperMode()
        delay(50)
        assertTrue(configStore.currentConfig.developerMode)
        assertEquals(NoticeKind.INFO, notificationCenter.notice.value?.kind)

        viewModel.toggleDeveloperMode()
        delay(50)
        assertFalse(configStore.currentConfig.developerMode)
    }

    @Test
    fun testProxyPortValidation() = runBlocking {
        val initialPort = configStore.currentConfig.proxyPort

        // 端口超出合法范围 (1024..65535) 应被拒绝并弹出错误 Notice
        viewModel.updateProxyPort(80)
        delay(50)
        assertEquals(initialPort, configStore.currentConfig.proxyPort)
        assertEquals(NoticeKind.ERROR, notificationCenter.notice.value?.kind)

        viewModel.updateProxyPort(70000)
        delay(50)
        assertEquals(initialPort, configStore.currentConfig.proxyPort)
        assertEquals(NoticeKind.ERROR, notificationCenter.notice.value?.kind)
    }

    @Test
    fun testSaveOutboundProxy() = runBlocking {
        val proxyConfig = OutboundProxyConfig(
            mode = OutboundProxyMode.MANUAL,
            protocol = OutboundProxyProtocol.HTTP,
            host = "127.0.0.1",
            port = 7890
        )
        viewModel.saveOutboundProxy(proxyConfig)
        delay(50)
        assertEquals(proxyConfig, configStore.currentConfig.outboundProxy)
        assertEquals(NoticeKind.SUCCESS, notificationCenter.notice.value?.kind)
    }

    @Test
    fun testActivityPersistenceAndRetentionSettings() = runBlocking {
        viewModel.updateCollectNonChatLogs(true)
        delay(50)
        assertTrue(configStore.currentConfig.collectNonChatLogs)

        viewModel.updateActivityPersistenceEnabled(false)
        delay(50)
        assertFalse(configStore.currentConfig.activityPersistenceEnabled)

        viewModel.updateActivityRetentionDays(15)
        delay(50)
        assertEquals(15, configStore.currentConfig.activityRetentionDays)
    }

    @Test
    fun testNetworkSettingsRequestFlow() {
        assertEquals(0L, viewModel.networkSettingsRequest.value)
        viewModel.triggerNetworkSettingsRequest()
        assertEquals(1L, viewModel.networkSettingsRequest.value)
        viewModel.triggerNetworkSettingsRequest()
        assertEquals(2L, viewModel.networkSettingsRequest.value)
    }

    @Test
    fun testClearOutboundProxyTestResult() {
        viewModel.clearOutboundProxyTestResult()
        assertNull(viewModel.outboundProxyTestResult.value)
    }
}
