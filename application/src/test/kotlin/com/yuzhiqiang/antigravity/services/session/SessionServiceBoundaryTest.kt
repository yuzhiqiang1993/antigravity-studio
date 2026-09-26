package com.yuzhiqiang.antigravity.services.session

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.session.domain.model.SearchMatch
import com.yuzhiqiang.antigravity.session.domain.model.SessionDetail
import com.yuzhiqiang.antigravity.session.domain.model.SessionMessage
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import java.nio.file.Files
import kotlin.test.*

class SessionServiceBoundaryTest {
    private val summary = SessionSummary(
        id = "session-123", title = "Session initial", sourceType = SessionSourceType.STANDALONE_APP,
        workspacePath = "", workspaceName = "", stepCount = 0, updatedAtEpochMillis = 1, createdAtEpochMillis = 1
    )

    private class FakeSessionRepository(
        val initialSessions: List<SessionSummary> = emptyList()
    ) : SessionRepository {
        val flow = MutableStateFlow(initialSessions)
        override val sessionsFlow = flow
        override suspend fun syncSessions(force: Boolean): Result<Int> = Result.success(flow.value.size)
        override suspend fun getAvailableWorkspaces(): List<String> = emptyList()
        override suspend fun getSessionDetail(sessionId: String): Result<SessionDetail> = Result.failure(NotImplementedError())
        override suspend fun loadMessagesPaged(sessionId: String, offset: Int, limit: Int): Result<List<SessionMessage>> = Result.success(emptyList())
        override suspend fun searchContent(query: String, limit: Int): Result<List<SearchMatch>> = Result.success(emptyList())
        override suspend fun renameSession(sessionId: String, newTitle: String): Result<Unit> = Result.success(Unit)
        override suspend fun moveSessionWorkspace(sessionId: String, newWorkspacePath: String): Result<Unit> = Result.success(Unit)
        override suspend fun suggestAiTitle(sessionId: String, languageCode: String): Result<String> {
            val isZh = languageCode.startsWith("zh", ignoreCase = true)
            return Result.success(if (isZh) "研发任务 session-" else "Dev Task session-")
        }
        override suspend fun togglePin(sessionId: String): Result<Unit> = Result.success(Unit)
        override suspend fun deleteSessions(sessionIds: List<String>): Result<List<String>> = Result.success(sessionIds)
        override suspend fun fixBrokenSessions(): Result<Int> = Result.success(0)
    }

    @Test
    fun explicitLanguageControlsLocalFallbackWithoutRenamingOrReadingGlobalLanguage() = runBlocking {
        val repository: SessionRepository = FakeSessionRepository(listOf(summary))
        assertEquals("Dev Task session-", repository.suggestAiTitle(summary.id, "en-US").getOrThrow())
        assertEquals("研发任务 session-", repository.suggestAiTitle(summary.id, "zh-CN").getOrThrow())
        assertEquals("Dev Task session-", repository.suggestAiTitle(summary.id, "EN-us").getOrThrow())
        assertEquals(summary, repository.sessionsFlow.first().single())
    }

    @Test
    fun adapterSharesStreamsAndOnlyPublishesPersistedModelSettings() = runBlocking {
        val root = Files.createTempDirectory("session-service-").toFile()
        val config = ConfigStore(root)
        val repository = FakeSessionRepository()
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
