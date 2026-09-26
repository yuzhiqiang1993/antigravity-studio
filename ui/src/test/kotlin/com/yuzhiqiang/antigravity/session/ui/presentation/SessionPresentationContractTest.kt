package com.yuzhiqiang.antigravity.session.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.session.domain.model.*
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlin.test.*

class SessionPresentationContractTest {
    private suspend fun withPage(test: suspend (FakeSessionService, SessionViewModel, CoroutineScope) -> Unit) {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val dispatchers = DefaultAppDispatchers(Dispatchers.Unconfined, Dispatchers.Unconfined, Dispatchers.Unconfined)
        val service = FakeSessionService()
        val originalLanguage = I18nManager.currentLanguage
        try {
            test(service, SessionViewModel(service, dispatchers, scope = scope), scope)
        } finally {
            scope.coroutineContext[Job]!!.cancelAndJoin()
            I18nManager.currentLanguage = originalLanguage
            UiEventBus.dismissNotice()
        }
    }

    @Test
    fun pageUsesInjectedStreamsAndConfigurationCommand() = runBlocking {
        withPage { service, page, _ ->
            assertSame(service.config, page.config)
            assertSame(service.accounts, page.accounts)
            assertSame(service.officialModels, page.officialModels)
            assertEquals(service.sessionsFlow.value, page.uiState.value.sessions)
            page.updateAiTitleModel("chosen-model")
            withTimeout(3000) { page.config.first { it.aiTitleModel == "chosen-model" } }
            page.onIntent(SessionIntent.Refresh(force = true))
            assertEquals(true, service.lastForce)
        }
    }

    @Test
    fun titleRequestsUseCurrentLanguageAndWaitForUserConfirmationBeforeRenaming() = runBlocking {
        withPage { service, page, _ ->
            for (language in listOf(AppLanguage.EN_US, AppLanguage.ZH_CN)) {
                I18nManager.currentLanguage = language
                page.onIntent(SessionIntent.SuggestAiTitle("session"))
                val state = withTimeout(3000) {
                    page.uiState.first { it.suggestedTitles["session"] == "title-${language.code}" }
                }
                assertEquals(language.code, service.titleLanguages.last())
                assertEquals("Original", state.sessions.single().title)
                assertTrue(state.generatingTitleSessionIds.isEmpty())
            }
            assertEquals(0, service.renameCalls)
            page.onIntent(SessionIntent.RenameSession("session", "Confirmed"))
            assertEquals(1, service.renameCalls)
            assertEquals("Confirmed", page.uiState.value.sessions.single().title)
        }
    }

    @Test
    fun failedRenameRollsBackOptimisticTitle() = runBlocking {
        withPage { service, page, _ ->
            val release = CompletableDeferred<Unit>()
            service.rename = { _, _ -> release.await(); Result.failure(IllegalStateException("write failed")) }
            page.onIntent(SessionIntent.RenameSession("session", "Pending"))
            assertEquals("Pending", page.uiState.value.sessions.single().title)
            release.complete(Unit)
            withTimeout(3000) { page.uiState.first { it.sessions.single().title == "Original" } }
        }
    }

    @Test
    fun titleCancellationClearsBusyStateWithoutPublishingSuggestion() = runBlocking {
        withPage { service, page, scope ->
            service.title = { awaitCancellation() }
            page.onIntent(SessionIntent.SuggestAiTitle("session"))
            assertEquals(setOf("session"), page.uiState.value.generatingTitleSessionIds)
            scope.coroutineContext[Job]!!.cancelAndJoin()
            assertTrue(page.uiState.value.generatingTitleSessionIds.isEmpty())
            assertNull(page.uiState.value.isGeneratingTitleId)
            assertTrue(page.uiState.value.suggestedTitles.isEmpty())
            assertNull(UiEventBus.notice.value)
        }
    }

    @Test
    fun workspaceMovesPassNormalizedPathsThroughContract() = runBlocking {
        withPage { service, page, _ ->
            page.onIntent(SessionIntent.MoveWorkspace("session", "file:///C:/Code/C++/"))
            assertEquals("C:/Code/C++", service.movedPath)
            assertEquals("C:/Code/C++", page.uiState.value.sessions.single().workspacePath)
        }
    }

    @Test
    fun failedTitleSuggestionClearsBusyStateAndDoesNotRename() = runBlocking {
        withPage { service, page, _ ->
            service.title = { Result.failure(IllegalStateException("title failed")) }
            page.onIntent(SessionIntent.SuggestAiTitle("session"))
            assertTrue(page.uiState.value.generatingTitleSessionIds.isEmpty())
            assertTrue(page.uiState.value.suggestedTitles.isEmpty())
            assertEquals(0, service.renameCalls)
            assertEquals(com.yuzhiqiang.antigravity.ui.components.NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        }
    }

    private class FakeSessionService : SessionService {
        override val config = MutableStateFlow(AppConfig())
        override val accounts = MutableStateFlow<List<AccountInfo>>(emptyList())
        override val officialModels = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
        override val sessionsFlow = MutableStateFlow(listOf(SessionSummary(
            id = "session", title = "Original", sourceType = SessionSourceType.IDE,
            workspacePath = "/work", workspaceName = "work", stepCount = 1,
            updatedAtEpochMillis = 1, createdAtEpochMillis = 1
        )))
        var lastForce: Boolean? = null
        var movedPath: String? = null
        var renameCalls = 0
        val titleLanguages = mutableListOf<String>()
        var title: suspend (String) -> Result<String> = { Result.success("title-$it") }
        var rename: suspend (String, String) -> Result<Unit> = { _, _ -> Result.success(Unit) }

        override suspend fun updateAiTitleModel(model: String) { config.value = config.value.copy(aiTitleModel = model) }
        override suspend fun syncSessions(force: Boolean): Result<Int> {
            lastForce = force
            return Result.success(sessionsFlow.value.size)
        }
        override suspend fun getAvailableWorkspaces() = listOfNotNull(movedPath ?: "/work")
        override suspend fun getSessionDetail(sessionId: String) = Result.success(
            SessionDetail(sessionsFlow.value.single { it.id == sessionId }, emptyList())
        )
        override suspend fun loadMessagesPaged(sessionId: String, offset: Int, limit: Int) = Result.success(emptyList<SessionMessage>())
        override suspend fun searchContent(query: String, limit: Int) = Result.success(emptyList<SearchMatch>())
        override suspend fun renameSession(sessionId: String, newTitle: String): Result<Unit> {
            renameCalls++
            return rename(sessionId, newTitle)
        }
        override suspend fun moveSessionWorkspace(sessionId: String, newWorkspacePath: String): Result<Unit> {
            movedPath = newWorkspacePath
            return Result.success(Unit)
        }
        override suspend fun suggestAiTitle(sessionId: String, languageCode: String): Result<String> {
            titleLanguages += languageCode
            return title(languageCode)
        }
        override suspend fun togglePin(sessionId: String) = Result.success(Unit)
        override suspend fun deleteSessions(sessionIds: List<String>) = Result.success(sessionIds)
        override suspend fun fixBrokenSessions() = Result.success(0)
    }
}
