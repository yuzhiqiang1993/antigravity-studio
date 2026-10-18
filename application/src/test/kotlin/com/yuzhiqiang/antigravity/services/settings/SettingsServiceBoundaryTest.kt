package com.yuzhiqiang.antigravity.services.settings

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyInspection
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Test
import kotlin.test.*

class SettingsServiceBoundaryTest {
    private class TestConfigRepository : FakeConfigRepository() {
        var fail = false
        val loadError = MutableStateFlow<String?>(null)
        val configDirPath = "/test/config/dir"

        override fun updateConfig(transform: (AppConfig) -> AppConfig) {
            if (fail) throw IllegalStateException("Write failed")
            super.updateConfig(transform)
        }
    }

    private val store = TestConfigRepository()
    private val effects = mutableListOf<String>()
    private var restartFailure: Exception? = null
    private var restartResult = Result.success(9001)
    private var restartAction: (suspend (Int) -> Result<Int>)? = null
    private var clearFailure: Exception? = null
    private val repository = object : ActivityRepository {
        override val liveLogs = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val requestLogs = liveLogs
        override val executionStates =
            MutableStateFlow<Map<String, com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState>>(emptyMap())
        override val totalCount = MutableStateFlow(0)
        override val proxySummaryMetrics = MutableStateFlow(ProxySummaryMetrics())
        override val isPrivacyMode = MutableStateFlow(false)
        override val activeServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
        override val activeSessionIds = MutableStateFlow<Set<String>>(emptySet())
        override val uncertainSessionAccounts = MutableStateFlow<Map<String, Set<String>>>(emptyMap())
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
            val persisted = store.currentConfig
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
        configDirectoryPath = store.configDirPath,
        activityRepository = repository,
        restartProxy = { port ->
            assertEquals(port, store.currentConfig.proxyPort)
            effects += "restart:$port"
            restartFailure?.let { throw it }
            restartAction?.invoke(port) ?: restartResult
        },
        applyOutboundProxy = {
            assertEquals(it, store.currentConfig.outboundProxy)
            effects += "outbound"
        },
        testProxy = {
            tested = it
            probeFailure?.let { failure -> throw failure }
            probeResult
        },
        inspectProxy = { inspected = it; inspection },
        applyPricingSource = {
            assertEquals(it, store.currentConfig.customPricingPath)
            effects += "pricing:$it"
        }
    )


    @Test
    fun constructionSharesStoreStateWithoutApplyingAnything() {
        assertSame(store.configState, service.config)
        assertSame(store.loadError, service.configLoadError)
        assertEquals(store.configDirPath, service.configDirectoryPath)
        assertTrue(effects.isEmpty())
        assertNull(inspected)
        assertNull(tested)
    }

    @Test
    fun simpleSettingsPersistWithoutRuntimeEffects() = runBlocking {
        service.updateLanguage("en-US")
        service.updateThemeMode("dark")
        service.updateThemePalette("monochrome")
        service.updateReduceMotion(true)
        service.updateAutoCheckUpdate(false)
        service.updateDefaultSwitchTarget("test-target")
        service.updateAiTitleModel("test-model")
        service.updateDeveloperMode(true)
        service.toggleDeveloperMode()
        service.updateCollectNonChatLogs(true)
        val saved = store.currentConfig
        assertEquals(service.config.value, saved)
        assertEquals("en-US", saved.language)
        assertEquals("dark", saved.themeMode)
        assertTrue(saved.reduceMotion)
        assertEquals("monochrome", saved.themePalette)
        assertFalse(saved.autoCheckUpdate)
        assertEquals("test-target", saved.defaultSwitchTarget)
        assertEquals("test-model", saved.aiTitleModel)
        assertFalse(saved.developerMode)
        assertTrue(saved.collectNonChatLogs)
        assertTrue(effects.isEmpty())
    }

    @Test
    fun proxyPortPersistsThenDelegatesAtomicRestartAndReturnsActualPort() = runBlocking {
        assertEquals(9001, service.updateProxyPort(9000).getOrThrow())
        assertEquals(listOf("restart:9000"), effects)
        assertEquals(9000, service.config.value.proxyPort)
    }

    @Test
    fun savingUnchangedPortStillDelegatesToRuntimeSoStoppedProxyCanStart() = runBlocking {
        val port = store.currentConfig.proxyPort
        restartResult = Result.success(port)
        assertEquals(port, service.updateProxyPort(port).getOrThrow())
        assertEquals(listOf("restart:$port"), effects)
    }

    @Test
    fun concurrentPortSavesKeepPersistenceAndRuntimeChangesInOrder() = runBlocking {
        withTimeout(5.seconds) {
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            restartAction = { port ->
                if (port == 9000) {
                    entered.complete(Unit)
                    release.await()
                    assertEquals(9000, store.currentConfig.proxyPort)
                }
                Result.success(port)
            }
            val first = async { service.updateProxyPort(9000) }
            entered.await()
            val second = async { service.updateProxyPort(9002) }
            assertEquals(9000, store.currentConfig.proxyPort)
            release.complete(Unit)
            assertEquals(9000, first.await().getOrThrow())
            assertEquals(9002, second.await().getOrThrow())
            assertEquals(listOf("restart:9000", "restart:9002"), effects)
            assertEquals(9002, store.currentConfig.proxyPort)
        }
    }

    @Test
    fun invalidProxyPortNeitherPersistsNorRestarts() = runBlocking {
        val initial = store.currentConfig
        for (port in listOf(80, 65536)) {
            assertFailsWith<IllegalArgumentException> { service.updateProxyPort(port) }
        }
        assertEquals(initial, store.currentConfig)
        assertTrue(effects.isEmpty())
    }

    @Test
    fun restartFailureRemainsAResultAndKeepsDesiredPort() = runBlocking {
        val failure = IllegalStateException("start failed")
        restartResult = Result.failure(failure)
        assertSame(failure, service.updateProxyPort(9000).exceptionOrNull())
        assertEquals(listOf("restart:9000"), effects)
        assertEquals(9000, store.currentConfig.proxyPort)
    }

    @Test
    fun runtimeStopFailurePropagates() = runBlocking {
        val failure = IllegalStateException("stop failed")
        restartFailure = failure
        assertEquals(failure.message, assertFailsWith<IllegalStateException> { service.updateProxyPort(9000) }.message)
        assertEquals(listOf("restart:9000"), effects)
    }

    @Test
    fun cancellationIsNotConvertedIntoRestartFailure() = runBlocking<Unit> {
        val cancellation = CancellationException("cancel restart")
        restartFailure = cancellation
        assertEquals(
            cancellation.message,
            assertFailsWith<CancellationException> { service.updateProxyPort(9000) }.message
        )
        assertEquals(listOf("restart:9000"), effects)
        probeFailure = CancellationException("cancel probe")
        assertFailsWith<CancellationException> { service.testOutboundProxy(OutboundProxyConfig()) }
    }

    @Test
    fun failedWritesDoNotPublishOrApplyAnySideEffects() = runBlocking {
        val initial = store.currentConfig
        store.fail = true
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
    fun persistenceAppliesSavedSettingsAndClampsRetention() = runBlocking {
        service.updateActivityPersistenceEnabled(false)
        service.updateActivityRetentionDays(0)
        service.updateActivityRetentionDays(31)
        service.updateActivityPersistenceEnabled(true)
        assertEquals(
            listOf(
                "persistence:false:7",
                "persistence:false:1",
                "persistence:false:30",
                "persistence:true:30"
            ), effects
        )
    }

    @Test
    fun outboundAndPricingApplyOnlyAfterNormalizedValuesAreSaved() = runBlocking {
        service.saveOutboundProxy(OutboundProxyConfig(mode = OutboundProxyMode.DIRECT))
        service.updateCustomPricingPath("  test.json  ")
        service.updateCustomPricingPath("  ")
        assertEquals(listOf("outbound", "pricing:test.json", "pricing:null"), effects)
        assertNull(service.config.value.customPricingPath)
    }

    @Test
    fun inspectionAndProbeUseDraftWithoutSavingIt() = runBlocking {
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
    fun databaseOperationsDelegateAndPropagateFailures() = runBlocking {
        assertEquals("12 KB", service.getDatabaseFileSizeFormatted())
        service.clearActivityHistoryDatabase()
        assertEquals(listOf("clear"), effects)
        clearFailure = IllegalStateException("clear failed")
        assertFailsWith<IllegalStateException> { service.clearActivityHistoryDatabase() }
        assertEquals(listOf("clear"), effects)
    }
}
