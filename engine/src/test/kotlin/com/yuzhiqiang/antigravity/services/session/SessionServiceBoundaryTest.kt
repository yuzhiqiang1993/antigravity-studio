package com.yuzhiqiang.antigravity.services.session

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.session.data.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import java.io.File
import java.nio.file.Files
import kotlin.test.*

class SessionServiceBoundaryTest {
    private val summary = SessionSummary(
        id = "session-123", title = "Session initial", sourceType = SessionSourceType.STANDALONE_APP,
        workspacePath = "", workspaceName = "", stepCount = 0, updatedAtEpochMillis = 1, createdAtEpochMillis = 1
    )

    @Test
    fun explicitLanguageControlsLocalFallbackWithoutRenamingOrReadingGlobalLanguage() = runBlocking {
        val root = Files.createTempDirectory("session-language-").toFile()
        val originalLanguage = I18nManager.currentLanguage
        File(root, ".gemini/antigravity").mkdirs()
        val repository: SessionRepository = SessionRepositoryImpl(
            DefaultAppDispatchers(), customUserHome = root, scanSource = { listOf(summary) }
        )
        try {
            repository.syncSessions().getOrThrow()
            // No account, transcript or database: only the local title fallback is reachable.
            I18nManager.currentLanguage = AppLanguage.ZH_CN
            assertEquals("Dev Task session-", repository.suggestAiTitle(summary.id, "en-US").getOrThrow())
            I18nManager.currentLanguage = AppLanguage.EN_US
            assertEquals("研发任务 session-", repository.suggestAiTitle(summary.id, "zh-CN").getOrThrow())
            assertEquals("Dev Task session-", repository.suggestAiTitle(summary.id, "EN-us").getOrThrow())
            assertEquals(summary, repository.sessionsFlow.first().single())
            assertFalse(File(root, ".gemini/antigravity/brain/${summary.id}/custom-meta.json").exists())
        } finally {
            I18nManager.currentLanguage = originalLanguage
            root.deleteRecursively()
        }
    }

    @Test
    fun adapterSharesStreamsAndOnlyPublishesPersistedModelSettings() = runBlocking {
        val root = Files.createTempDirectory("session-service-").toFile()
        val config = ConfigStore(root)
        val repository = SessionRepositoryImpl(DefaultAppDispatchers(), customUserHome = root)
        val accounts = MutableStateFlow<List<AccountInfo>>(emptyList())
        val models = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
        val runtime = SessionRefreshRuntime(syncSessions = { fail("Wiring must not scan") })
        val service = DefaultSessionService(repository, config, runtime, accounts, models)
        try {
            assertSame(repository.sessionsFlow, service.sessionsFlow)
            assertSame(runtime.autoRefreshInterval, service.autoRefreshInterval)
            assertSame(runtime.backgroundRefresh, service.backgroundRefresh)
            service.setAutoRefreshInterval(0)
            assertEquals(0, runtime.autoRefreshInterval.value)
            assertSame(config.configState, service.config)
            assertSame(accounts, service.accounts)
            assertSame(models, service.officialModels)
            service.updateAiTitleModel("test-model")
            assertEquals("test-model", service.config.value.aiTitleModel)
            assertEquals("test-model", ConfigStore(root).currentConfig.aiTitleModel)
            config.configFile.delete()
            config.configFile.mkdir()
            assertFailsWith<Exception> { service.updateAiTitleModel("not-persisted") }
            assertEquals("test-model", service.config.value.aiTitleModel)
        } finally {
            runtime.closeAndJoin()
            root.deleteRecursively()
        }
    }
}
