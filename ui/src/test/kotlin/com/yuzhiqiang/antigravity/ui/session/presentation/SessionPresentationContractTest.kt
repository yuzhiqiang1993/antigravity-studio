package com.yuzhiqiang.antigravity.ui.session.presentation

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRefreshState
import com.yuzhiqiang.antigravity.contracts.app.session.SessionService
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.domain.model.session.*
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlin.test.*

class SessionPresentationContractTest {
    private suspend fun withPage(
        platform: FakeDesktopPlatform = FakeDesktopPlatform(),
        test: suspend (FakeSessionService, SessionViewModel, CoroutineScope) -> Unit
    ) {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val dispatchers = DefaultAppDispatchers(Dispatchers.Unconfined, Dispatchers.Unconfined, Dispatchers.Unconfined)
        val service = FakeSessionService()
        val originalLanguage = I18nManager.currentLanguage
        try {
            test(service, SessionViewModel(service, dispatchers, platform, scope = scope), scope)
        } finally {
            scope.coroutineContext[Job]!!.cancelAndJoin()
            I18nManager.currentLanguage = originalLanguage
            UiEventBus.dismissNotice()
        }
    }

    @Test
    fun copyingSessionIdUsesInjectedPlatformAndOnlyReportsSuccessAfterCopying() = runBlocking {
        val platform = FakeDesktopPlatform()
        withPage(platform) { service, page, _ ->
            service.sessionsFlow.value = service.sessionsFlow.value.map { it.copy(brainPath = "/brain/session") }
            platform.clipboardSucceeds = false
            page.onIntent(SessionIntent.CopySessionId("session"))
            assertEquals(listOf("session (路径: /brain/session)"), platform.copiedTexts)
            assertNull(UiEventBus.notice.value)

            platform.clipboardSucceeds = true
            page.onIntent(SessionIntent.CopySessionId("session"))
            assertEquals("session (路径: /brain/session)", platform.clipboardText)
            assertEquals(com.yuzhiqiang.antigravity.ui.components.NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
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
            withTimeout(3.seconds) { page.config.first { it.aiTitleModel == "chosen-model" } }
            page.onIntent(SessionIntent.Refresh(force = true))
            assertEquals(true, service.lastForce)
        }
    }

    @Test
    fun titleRequestsUseCurrentLanguageAndWaitForUserConfirmationBeforeRenaming() = runBlocking {
        withPage { service, page, _ ->
            for (language in listOf(AppLanguage.EN_US, AppLanguage.ZH_CN)) {
                I18nManager.currentLanguage = language
                page.onIntent(SessionIntent.SuggestAiTitle("session", language.code))
                val state = withTimeout(3.seconds) {
                    page.uiState.first { it.suggestedTitles["session"] == listOf("title-${language.code}") }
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
            withTimeout(3.seconds) { page.uiState.first { it.sessions.single().title == "Original" } }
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

    @Test
    fun regenerationExcludesOriginalAndSeenTitlesAndKeepsCandidatesOnFailure() = runBlocking {
        withPage { service, page, _ ->
            val candidates = listOf("One", "Two", "Three", "Four")
            service.title = { Result.success(candidates) }
            page.onIntent(SessionIntent.SuggestAiTitle("session"))
            assertEquals(listOf("Original"), service.titleExclusions.last())
            service.title = { Result.failure(IllegalStateException("unavailable")) }
            page.onIntent(SessionIntent.SuggestAiTitle("session"))
            assertEquals(listOf("Original") + candidates, service.titleExclusions.last())
            assertEquals(candidates, page.uiState.value.suggestedTitles["session"])
            assertTrue(page.uiState.value.titleSuggestionErrors["session"].orEmpty().contains("unavailable"))
            assertTrue(page.uiState.value.generatingTitleSessionIds.isEmpty())
            service.title = { error("thrown failure") }
            page.onIntent(SessionIntent.SuggestAiTitle("session"))
            assertEquals(candidates, page.uiState.value.suggestedTitles["session"])
            assertTrue(page.uiState.value.titleSuggestionErrors["session"].orEmpty().contains("thrown failure"))
            assertTrue(page.uiState.value.generatingTitleSessionIds.isEmpty())
            assertEquals(0, service.renameCalls)
        }
    }

    @Test
    fun lateCancelledRequestCannotReplaceCandidatesOrClearNewBusyState() = runBlocking {
        withPage { service, page, _ ->
            val oldRelease = CompletableDeferred<Unit>()
            val newRelease = CompletableDeferred<Unit>()
            service.title = {
                withContext(NonCancellable) { oldRelease.await() }
                Result.success(listOf("Late"))
            }
            page.onIntent(SessionIntent.SuggestAiTitle("session"))
            page.onIntent(SessionIntent.CancelAiTitle("session"))
            assertTrue(page.uiState.value.generatingTitleSessionIds.isEmpty())
            service.title = { newRelease.await(); Result.success(listOf("Current")) }
            page.onIntent(SessionIntent.SuggestAiTitle("session"))
            oldRelease.complete(Unit)
            yield()
            assertEquals(setOf("session"), page.uiState.value.generatingTitleSessionIds)
            assertTrue(page.uiState.value.suggestedTitles.isEmpty())
            newRelease.complete(Unit)
            withTimeout(3.seconds) { page.uiState.first { it.generatingTitleSessionIds.isEmpty() } }
            assertEquals(listOf("Current"), page.uiState.value.suggestedTitles["session"])
            page.onIntent(SessionIntent.CancelAiTitle("session"))
            assertTrue(page.uiState.value.suggestedTitles.isEmpty())
        }
    }

    @Test
    fun candidateHistoryIsBoundedAndIsolatedPerSession() = runBlocking {
        withPage { service, page, _ ->
            repeat(8) { batch ->
                service.title = { Result.success(List(4) { "Batch-$batch-$it" }) }
                page.onIntent(SessionIntent.SuggestAiTitle("session"))
            }
            assertEquals(21, service.titleExclusions.last().size)
            assertEquals("Original", service.titleExclusions.last().first())
            page.onIntent(SessionIntent.SuggestAiTitle("other"))
            assertTrue(service.titleExclusions.last().isEmpty())
            assertEquals(2, page.uiState.value.suggestedTitles.size)
            page.onIntent(SessionIntent.CancelAiTitle("session"))
            assertEquals(setOf("other"), page.uiState.value.suggestedTitles.keys)
        }
    }

    @Test
    fun constructionDoesNotScanAndIntervalIsApplicationState() = runBlocking {
        withPage { service, page, _ ->
            assertNull(service.lastForce)
            page.onIntent(SessionIntent.SetAutoRefreshInterval(30))
            assertEquals(30, service.autoRefreshInterval.value)
            assertEquals(30, page.uiState.value.autoRefreshIntervalSeconds)
            service.setAutoRefreshInterval(-1)
            assertEquals(0, page.uiState.value.autoRefreshIntervalSeconds)
            assertNull(service.lastForce)
        }
    }

    @Test
    fun backgroundCompletionUpdatesWorkspaceAndActiveDetailWithoutAnotherScan() = runBlocking {
        withPage { service, page, _ ->
            page.onIntent(SessionIntent.SelectSession("session"))
            assertEquals(1, page.uiState.value.activeSessionDetail?.summary?.stepCount)
            service.sessionsFlow.value = service.sessionsFlow.value.map {
                it.copy(stepCount = 2, updatedAtEpochMillis = 2, workspacePath = "/new")
            }
            service.movedPath = "/new"
            service.backgroundRefresh.value = SessionRefreshState(1)
            val state = withTimeout(3.seconds) {
                page.uiState.first { it.activeSessionDetail?.summary?.stepCount == 2 && it.availableWorkspaces == listOf("/new") }
            }
            assertFalse(state.isScanning)
            assertNull(service.lastForce)
        }
    }

    @Test
    fun backgroundCompletionDoesNotCancelOrOverwriteManualRefresh() = runBlocking {
        withPage { service, page, _ ->
            val release = CompletableDeferred<Unit>()
            service.sync = { release.await(); Result.failure(IllegalStateException("manual failed")) }
            page.onIntent(SessionIntent.Refresh(true))
            assertTrue(page.uiState.value.isScanning)
            service.backgroundRefresh.value = SessionRefreshState(1, "background failed")
            assertTrue(page.uiState.value.isScanning)
            assertNull(page.uiState.value.errorMessage)
            release.complete(Unit)
            val failed = withTimeout(3.seconds) { page.uiState.first { !it.isScanning } }
            assertEquals("manual failed", failed.errorMessage)
            service.backgroundRefresh.value = SessionRefreshState(2)
            withTimeout(3.seconds) { page.uiState.first { it.errorMessage == null } }
        }
    }

    @Test
    fun delayedBackgroundPresentationCannotOverwriteNewerManualResult() = runBlocking {
        withPage { service, page, _ ->
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            service.workspaces = { entered.complete(Unit); release.await(); listOf("/old") }
            service.backgroundRefresh.value = SessionRefreshState(1, "old failure")
            withTimeout(3.seconds) { entered.await() }
            service.workspaces = { listOf("/new") }
            page.onIntent(SessionIntent.Refresh())
            withTimeout(3.seconds) { page.uiState.first { it.availableWorkspaces == listOf("/new") } }
            release.complete(Unit)
            yield()
            assertEquals(listOf("/new"), page.uiState.value.availableWorkspaces)
            assertNull(page.uiState.value.errorMessage)
            assertFalse(page.uiState.value.isScanning)
        }
    }

    @Test
    fun backgroundPresentationFailureDoesNotStopFollowingCompletions() = runBlocking {
        withPage { service, page, _ ->
            service.workspaces = { error("read failed") }
            service.backgroundRefresh.value = SessionRefreshState(1)
            withTimeout(3.seconds) { page.uiState.first { it.errorMessage == "read failed" } }
            service.workspaces = { listOf("/recovered") }
            service.backgroundRefresh.value = SessionRefreshState(2)
            val state = withTimeout(3.seconds) { page.uiState.first { it.availableWorkspaces == listOf("/recovered") } }
            assertNull(state.errorMessage)
            assertNull(service.lastForce)
        }
    }

    @Test
    fun manualExceptionAndCancellationAlwaysClearScanning() = runBlocking {
        withPage { service, page, _ ->
            service.sync = { error("scan failed") }
            page.onIntent(SessionIntent.Refresh())
            assertFalse(page.uiState.value.isScanning)
            assertEquals("scan failed", page.uiState.value.errorMessage)
            service.sync = { Result.failure(CancellationException("cancelled")) }
            page.onIntent(SessionIntent.Refresh())
            assertFalse(page.uiState.value.isScanning)
            assertNull(page.uiState.value.errorMessage)
        }
    }

    private class FakeSessionService : SessionService {
        override val autoRefreshInterval = MutableStateFlow(60)
        override val backgroundRefresh = MutableStateFlow(SessionRefreshState())
        override fun setAutoRefreshInterval(seconds: Int) { autoRefreshInterval.value = seconds.coerceAtLeast(0) }
        override val config = MutableStateFlow(AppConfig())
        override val accounts = MutableStateFlow<List<AccountInfo>>(emptyList())
        override val officialModels = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
        override val sessionsFlow = MutableStateFlow(listOf(SessionSummary(
            id = "session", title = "Original", sourceType = SessionSourceType.IDE,
            workspacePath = "/work", workspaceName = "work", stepCount = 1,
            updatedAtEpochMillis = 1, createdAtEpochMillis = 1
        )))
        var sync: suspend () -> Result<Int> = { Result.success(sessionsFlow.value.size) }
        var workspaces: suspend () -> List<String> = { listOfNotNull(movedPath ?: "/work") }
        var lastForce: Boolean? = null
        var movedPath: String? = null
        var renameCalls = 0
        val titleLanguages = mutableListOf<String>()
        val titleExclusions = mutableListOf<List<String>>()
        var title: suspend (String) -> Result<List<String>> = { Result.success(listOf("title-$it")) }
        var rename: suspend (String, String) -> Result<Unit> = { _, _ -> Result.success(Unit) }

        override suspend fun updateAiTitleModel(model: String) { config.value = config.value.copy(aiTitleModel = model) }
        override suspend fun syncSessions(force: Boolean): Result<Int> {
            lastForce = force
            return sync()
        }
        override suspend fun getAvailableWorkspaces() = workspaces()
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
        override suspend fun suggestAiTitle(sessionId: String, languageCode: String, rejectedTitles: List<String>): Result<List<String>> {
            titleExclusions += rejectedTitles
            titleLanguages += languageCode
            return title(languageCode)
        }
        override suspend fun togglePin(sessionId: String) = Result.success(Unit)
        override suspend fun deleteSessions(sessionIds: List<String>) = Result.success(sessionIds)
        override suspend fun fixBrokenSessions() = Result.success(0)
    }
}
