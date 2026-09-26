package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.*
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository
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
    private lateinit var activityRepository: DefaultActivityRepository
    private val persistenceChanges = mutableListOf<Pair<Boolean, Int>>()
    private var clearFailure = false
    private lateinit var previousLanguage: AppLanguage

    private val testScope = CoroutineScope(Dispatchers.Default + SupervisorJob())

    @Before
    fun setUp() {
        tempDir = File.createTempFile("settings_vm_test_", "")
        tempDir.delete()
        tempDir.mkdirs()

        configStore = ConfigStore(customRootDir = tempDir)
        proxyServer = LocalProxyServer(configStore)
        notificationCenter = UiNotificationCenter()
        previousLanguage = I18nManager.currentLanguage
        activityRepository = DefaultActivityRepository(scope = testScope)
        viewModel = SettingsViewModel(
            configStore = configStore,
            proxyServer = proxyServer,
            usageRepository = null,
            notificationCenter = notificationCenter,
            activityRepository = object : ActivityRepository by activityRepository {
                override suspend fun configurePersistence(enabled: Boolean, retentionDays: Int) {
                    persistenceChanges += enabled to retentionDays
                }
                override suspend fun clearAll() {
                    if (clearFailure) error("clear failed")
                }
            }
        )
    }

    @After
    fun tearDown() {
        viewModel.viewModelScope.cancel()
        runBlocking { activityRepository.close() }
        testScope.cancel()
        I18nManager.currentLanguage = previousLanguage
        com.yuzhiqiang.antigravity.network.PlatformNetworkConfig.applyOutboundProxy(OutboundProxyConfig())
        notificationCenter.reset()
        tempDir.deleteRecursively()
    }

    @Test
    fun testUpdateLanguage() = runBlocking {
        viewModel.updateLanguage(AppLanguage.EN_US).join()
        assertEquals(AppLanguage.EN_US, I18nManager.currentLanguage)
        assertEquals("en-US", configStore.currentConfig.language)

        viewModel.updateLanguage(AppLanguage.ZH_CN).join()
        assertEquals(AppLanguage.ZH_CN, I18nManager.currentLanguage)
        assertEquals("zh-CN", configStore.currentConfig.language)
    }

    @Test
    fun testUpdateThemeAndPalette() = runBlocking {
        viewModel.updateThemeMode("dark").join()
        assertEquals("dark", configStore.currentConfig.themeMode)

        viewModel.updateThemePalette("monochrome").join()
        assertEquals("monochrome", configStore.currentConfig.themePalette)
    }

    @Test
    fun testDeveloperModeToggle() = runBlocking {
        assertFalse(configStore.currentConfig.developerMode)
        viewModel.toggleDeveloperMode().join()
        assertTrue(configStore.currentConfig.developerMode)
        assertEquals(NoticeKind.INFO, notificationCenter.notice.value?.kind)

        viewModel.toggleDeveloperMode().join()
        assertFalse(configStore.currentConfig.developerMode)
    }

    @Test
    fun testProxyPortValidation() = runBlocking {
        val initialPort = configStore.currentConfig.proxyPort

        // 端口超出合法范围 (1024..65535) 应被拒绝并弹出错误 Notice
        viewModel.updateProxyPort(80)
        assertEquals(initialPort, configStore.currentConfig.proxyPort)
        assertEquals(NoticeKind.ERROR, notificationCenter.notice.value?.kind)

        viewModel.updateProxyPort(70000)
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
        viewModel.saveOutboundProxy(proxyConfig).join()
        assertEquals(proxyConfig, configStore.currentConfig.outboundProxy)
        assertEquals(NoticeKind.SUCCESS, notificationCenter.notice.value?.kind)
    }

    @Test
    fun testActivityPersistenceAndRetentionSettings() = runBlocking {
        viewModel.updateCollectNonChatLogs(true).join()
        assertTrue(configStore.currentConfig.collectNonChatLogs)

        viewModel.updateActivityPersistenceEnabled(false).join()
        assertFalse(configStore.currentConfig.activityPersistenceEnabled)

        viewModel.updateActivityRetentionDays(15).join()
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

    @Test
    fun failedSaveDoesNotChangeLanguageAndReportsError() = runBlocking {
        val original = I18nManager.currentLanguage
        val target = if (original == AppLanguage.EN_US) AppLanguage.ZH_CN else AppLanguage.EN_US
        assertTrue(configStore.configFile.delete())
        assertTrue(configStore.configFile.mkdir())
        viewModel.updateLanguage(target).join()
        assertEquals(original, I18nManager.currentLanguage)
        assertEquals(NoticeKind.ERROR, notificationCenter.notice.value?.kind)
    }

    @Test
    fun rapidTogglesAndPersistenceChangesAreAppliedInOrder() = runBlocking {
        joinAll(viewModel.toggleDeveloperMode(), viewModel.toggleDeveloperMode())
        assertFalse(configStore.currentConfig.developerMode)
        joinAll(viewModel.updateActivityPersistenceEnabled(false), viewModel.updateActivityRetentionDays(2))
        assertEquals(listOf(false to 7, false to 2), persistenceChanges)
    }

    @Test
    fun clearFailureDoesNotShowSuccess() = runBlocking {
        clearFailure = true
        viewModel.clearActivityHistoryDatabase().join()
        assertEquals(NoticeKind.ERROR, notificationCenter.notice.value?.kind)
    }
}
