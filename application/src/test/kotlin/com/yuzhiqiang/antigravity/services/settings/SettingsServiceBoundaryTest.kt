package com.yuzhiqiang.antigravity.services.settings

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyInspection
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Test
import java.nio.file.Files
import kotlin.test.*

class SettingsServiceBoundaryTest {
    private val root = Files.createTempDirectory("settings-service-").toFile()
    private val store = ConfigStore(root)
    private val effects = mutableListOf<String>()
    private var stopFailure: Exception? = null
    private var startResult = Result.success(9001)
    private var clearFailure: Exception? = null
    private val repository = object : ActivityRepository {
        override val liveLogs = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val totalCount = MutableStateFlow(0)
        override val proxySummaryMetrics = MutableStateFlow(ProxySummaryMetrics())
        override val isPrivacyMode = MutableStateFlow(false)
        override val activeServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
        override val activeSessionIds = MutableStateFlow<Set<String>>(emptySet())
        override val accountLastActiveTime = MutableStateFlow<Map<String, Long>>(emptyMap())
        override val activeAccountStartTimes = MutableStateFlow<Map<String, Long>>(emptyMap())
        override fun togglePrivacyMode() = error("Unused")
        override fun setPrivacyMode(enabled: Boolean) = error("Unused")
        override suspend fun getLogsPage(page: Int, pageSize: Int): List<ActivityLog> = error("Unused")
        override suspend fun clearAll() {
            clearFailure?.let { throw it }
            effects += "clear"
        }
        override suspend fun flush() = error("Unused")
        override suspend fun getDatabaseFileSizeFormatted() = "12 KB"
        override suspend fun configurePersistence(enabled: Boolean, retentionDays: Int) {
            val persisted = ConfigStore(root).currentConfig
            assertEquals(enabled, persisted.activityPersistenceEnabled)
            assertEquals(retentionDays, persisted.activityRetentionDays)
            effects += "persistence:$enabled:$retentionDays"
        }
        override suspend fun preloadInitialLogs(pageSize: Int) = error("Unused")
    }
    private val inspection = OutboundProxyInspection(emptyList(), null, emptyList(), true)
    private val probeResult = OutboundProxyTestResult(success = true, latencyMs = 12, direct = true)
    private var inspected: OutboundProxyConfig? = null
    private var tested: OutboundProxyConfig? = null
    private var probeFailure: Exception? = null
    private val service = DefaultSettingsService(
        configStore = store,
        configLoadError = store.loadError,
        configDirectoryPath = store.configFile.parentFile.absolutePath,
        activityRepository = repository,
        stopProxy = {
            assertEquals(9000, ConfigStore(root).currentConfig.proxyPort)
            effects += "stop"
            stopFailure?.let { throw it }
        },
        startProxy = { port ->
            assertEquals(9000, port)
            effects += "start"
            startResult
        },
        applyOutboundProxy = {
            assertEquals(it, ConfigStore(root).currentConfig.outboundProxy)
            effects += "outbound"
        },
        testProxy = {
            tested = it
            probeFailure?.let { failure -> throw failure }
            probeResult
        },
        inspectProxy = { inspected = it; inspection },
        applyPricingSource = {
            assertEquals(it, ConfigStore(root).currentConfig.customPricingPath)
            effects += "pricing:$it"
        }
    )

    @After
    fun tearDown() {
        root.deleteRecursively()
    }

    @Test
    fun constructionSharesStoreStateWithoutApplyingAnything() {
        assertSame(store.configState, service.config)
        assertSame(store.loadError, service.configLoadError)
        assertEquals(store.configFile.parentFile.absolutePath, service.configDirectoryPath)
        assertTrue(effects.isEmpty())
        assertNull(inspected)
        assertNull(tested)
    }

    @Test
    fun simpleSettingsPersistWithoutRuntimeEffects() = runBlocking<Unit> {
        service.updateLanguage("en-US")
        service.updateThemeMode("dark")
        service.updateThemePalette("monochrome")
        service.updateAutoCheckUpdate(false)
        service.updateDefaultSwitchTarget("test-target")
        service.updateAiTitleModel("test-model")
        service.updateDeveloperMode(true)
        service.toggleDeveloperMode()
        service.updateCollectNonChatLogs(true)
        val saved = ConfigStore(root).currentConfig
        assertEquals(service.config.value, saved)
        assertEquals("en-US", saved.language)
        assertEquals("dark", saved.themeMode)
        assertEquals("monochrome", saved.themePalette)
        assertFalse(saved.autoCheckUpdate)
        assertEquals("test-target", saved.defaultSwitchTarget)
        assertEquals("test-model", saved.aiTitleModel)
        assertFalse(saved.developerMode)
        assertTrue(saved.collectNonChatLogs)
        assertTrue(effects.isEmpty())
    }

    @Test
    fun proxyPortPersistsThenStopsThenStartsAndReturnsActualPort() = runBlocking<Unit> {
        assertEquals(9001, service.updateProxyPort(9000).getOrThrow())
        assertEquals(listOf("stop", "start"), effects)
        assertEquals(9000, service.config.value.proxyPort)
    }

    @Test
    fun invalidProxyPortNeitherPersistsNorRestarts() = runBlocking<Unit> {
        val initial = store.currentConfig
        for (port in listOf(80, 65536)) {
            assertFailsWith<IllegalArgumentException> { service.updateProxyPort(port) }
        }
        assertEquals(initial, store.currentConfig)
        assertTrue(effects.isEmpty())
    }

    @Test
    fun restartFailureRemainsAResultAndKeepsDesiredPort() = runBlocking<Unit> {
        val failure = IllegalStateException("start failed")
        startResult = Result.failure(failure)
        assertSame(failure, service.updateProxyPort(9000).exceptionOrNull())
        assertEquals(listOf("stop", "start"), effects)
        assertEquals(9000, ConfigStore(root).currentConfig.proxyPort)
    }

    @Test
    fun stopFailurePropagatesWithoutStarting() = runBlocking<Unit> {
        val failure = IllegalStateException("stop failed")
        stopFailure = failure
        assertEquals(failure.message, assertFailsWith<IllegalStateException> { service.updateProxyPort(9000) }.message)
        assertEquals(listOf("stop"), effects)
    }

    @Test
    fun cancellationIsNotConvertedIntoRestartFailure() = runBlocking<Unit> {
        stopFailure = CancellationException("cancel stop")
        assertFailsWith<CancellationException> { service.updateProxyPort(9000) }
        assertEquals(listOf("stop"), effects)
        probeFailure = CancellationException("cancel probe")
        assertFailsWith<CancellationException> { service.testOutboundProxy(OutboundProxyConfig()) }
    }

    @Test
    fun failedWritesDoNotPublishOrApplyAnySideEffects() = runBlocking<Unit> {
        val initial = store.currentConfig
        assertTrue(store.configFile.delete())
        assertTrue(store.configFile.mkdir())
        val updates: List<suspend () -> Unit> = listOf(
            { service.updateLanguage("not-saved") },
            { service.updateProxyPort(9000); Unit },
            { service.saveOutboundProxy(OutboundProxyConfig(mode = OutboundProxyMode.DIRECT)) },
            { service.updateCustomPricingPath("new.json") },
            { service.updateActivityPersistenceEnabled(false) },
            { service.updateActivityRetentionDays(2) }
        )
        for (update in updates) {
            assertFailsWith<Exception> { update() }
            assertEquals(initial, service.config.value)
        }
        assertTrue(effects.isEmpty())
    }

    @Test
    fun persistenceAppliesSavedSettingsAndClampsRetention() = runBlocking<Unit> {
        service.updateActivityPersistenceEnabled(false)
        service.updateActivityRetentionDays(0)
        service.updateActivityRetentionDays(31)
        service.updateActivityPersistenceEnabled(true)
        assertEquals(listOf("persistence:false:7", "persistence:false:1", "persistence:false:30", "persistence:true:30"), effects)
    }

    @Test
    fun outboundAndPricingApplyOnlyAfterNormalizedValuesAreSaved() = runBlocking<Unit> {
        service.saveOutboundProxy(OutboundProxyConfig(mode = OutboundProxyMode.DIRECT))
        service.updateCustomPricingPath("  test.json  ")
        service.updateCustomPricingPath("  ")
        assertEquals(listOf("outbound", "pricing:test.json", "pricing:null"), effects)
        assertNull(service.config.value.customPricingPath)
    }

    @Test
    fun inspectionAndProbeUseDraftWithoutSavingIt() = runBlocking<Unit> {
        val initial = store.currentConfig
        val draft = OutboundProxyConfig(mode = OutboundProxyMode.DIRECT)
        assertSame(inspection, service.inspectOutboundProxy(draft))
        assertSame(probeResult, service.testOutboundProxy(draft))
        assertEquals(draft, inspected)
        assertEquals(draft, tested)
        assertEquals(initial, store.currentConfig)
        assertTrue(effects.isEmpty())
    }

    @Test
    fun databaseOperationsDelegateAndPropagateFailures() = runBlocking<Unit> {
        assertEquals("12 KB", service.getDatabaseFileSizeFormatted())
        service.clearActivityHistoryDatabase()
        assertEquals(listOf("clear"), effects)
        clearFailure = IllegalStateException("clear failed")
        assertFailsWith<IllegalStateException> { service.clearActivityHistoryDatabase() }
        assertEquals(listOf("clear"), effects)
    }
}
