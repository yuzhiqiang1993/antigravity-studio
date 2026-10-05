package com.yuzhiqiang.antigravity.services.session

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.session.SearchMatch
import com.yuzhiqiang.antigravity.domain.model.session.SessionDetail
import com.yuzhiqiang.antigravity.domain.model.session.SessionMessage
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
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
        override suspend fun suggestAiTitle(sessionId: String, languageCode: String, rejectedTitles: List<String>): Result<List<String>> {
            val isZh = languageCode.startsWith("zh", ignoreCase = true)
            return Result.success(listOf(if (isZh) "分析会话标题生成" else "Analyze session title generation"))
        }
        override suspend fun togglePin(sessionId: String): Result<Unit> = Result.success(Unit)
        override suspend fun deleteSessions(sessionIds: List<String>): Result<List<String>> = Result.success(sessionIds)
        override suspend fun fixBrokenSessions(): Result<Int> = Result.success(0)
    }

    @Test
    fun explicitLanguageControlsCandidatesWithoutRenamingOrReadingGlobalLanguage() = runBlocking {
        val repository: SessionRepository = FakeSessionRepository(listOf(summary))
        assertEquals(listOf("Analyze session title generation"), repository.suggestAiTitle(summary.id, "en-US").getOrThrow())
        assertEquals(listOf("分析会话标题生成"), repository.suggestAiTitle(summary.id, "zh-CN").getOrThrow())
        assertEquals(listOf("Analyze session title generation"), repository.suggestAiTitle(summary.id, "EN-us").getOrThrow())
        assertEquals(summary, repository.sessionsFlow.first().single())
    }

    @Test
    fun adapterSharesStreamsAndOnlyPublishesPersistedModelSettings() = runBlocking {
        val config = FakeConfigRepository()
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
            assertEquals("test-model", config.currentConfig.aiTitleModel)
        } finally {
            runtime.closeAndJoin()
        }
    }
}
