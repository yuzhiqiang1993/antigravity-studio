package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostService
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.aggregateByAccountAndModel
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.milliseconds

@OptIn(ExperimentalCoroutinesApi::class)
class RouteTopologyCoordinatorTest {

    private class TestActivityRepository : ActivityRepository {
        val liveLogsFlow = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val liveLogs: StateFlow<List<ActivityLog>> = liveLogsFlow
        override val requestLogs: StateFlow<List<ActivityLog>> = liveLogs
        val executionStatesFlow = MutableStateFlow<Map<String, ActivityExecutionState>>(emptyMap())
        override val executionStates: StateFlow<Map<String, ActivityExecutionState>> = executionStatesFlow
        override val activeServingAccountIds: StateFlow<Set<String>> = MutableStateFlow(emptySet())
        override val activeSessionIds: StateFlow<Set<String>> = MutableStateFlow(emptySet())
        override val uncertainSessionAccounts: StateFlow<Map<String, Set<String>>> = MutableStateFlow(emptyMap())
        override val accountLastActiveTime: StateFlow<Map<String, Long>> = MutableStateFlow(emptyMap())
        override val activeAccountStartTimes: StateFlow<Map<String, Long>> = MutableStateFlow(emptyMap())
        override val totalCount: Flow<Int> = emptyFlow()
        override val proxySummaryMetrics: StateFlow<ProxySummaryMetrics> = MutableStateFlow(ProxySummaryMetrics(totalRequests = 42, avgLatencyText = "120 ms"))
        val privacyFlow = MutableStateFlow(false)
        override val isPrivacyMode: StateFlow<Boolean> = privacyFlow

        override fun togglePrivacyMode() {
            privacyFlow.value = !privacyFlow.value
        }
        override fun setPrivacyMode(enabled: Boolean) {
            privacyFlow.value = enabled
        }
        override suspend fun getLogsPage(page: Int, pageSize: Int): List<ActivityLog> = emptyList()
        override suspend fun clearAll() {}
        override suspend fun flush() {}
        override suspend fun getDatabaseFileSizeFormatted(): String = "1 MB"
        override suspend fun configurePersistence(enabled: Boolean, retentionDays: Int) {}
        override suspend fun preloadInitialLogs(pageSize: Int) {}
    }

    private fun TestScope.coordinator(repo: TestActivityRepository, quotaService: FakeTestQuotaService? = null) =
        RouteTopologyCoordinator(repo, FakeHostService(), quotaService = quotaService, externalScope = backgroundScope)

    private fun log(id: String) = ActivityLog(
        id = id, timestamp = System.currentTimeMillis(), method = "POST", path = "/v1/chat/completions",
        clientSource = "Antigravity IDE", isOfficialPassthrough = true, routedAccountEmail = "demo045@lab.test",
        modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"), isPending = true
    )

    @Test
    fun testHostsOnlyIncludeActiveProxyClients() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        runCurrent()

        val stateInitial = coordinator.topologyState.value
        assertTrue(stateInitial.hosts.isEmpty())

        coordinator.updateHostProxyActiveStates(
            mapOf(
                HostType.IDE to true,
                HostType.EXTENSION to true,
                HostType.APP to false,
                HostType.CLI to false
            )
        )
        runCurrent()

        val stateFiltered = coordinator.topologyState.value
        assertEquals(2, stateFiltered.hosts.size)
        assertEquals(HostType.EXTENSION, stateFiltered.hosts[0].hostType)
        assertEquals(HostType.IDE, stateFiltered.hosts[1].hostType)

        coordinator.close()
    }

    @Test
    fun testHostsObserveHostObservationServiceDirectly() = runTest {
        val repo = TestActivityRepository()
        val fakeObs = com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostObservationService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = FakeHostService(),
            hostObservationService = fakeObs,
            externalScope = backgroundScope
        )
        runCurrent()
        assertTrue(coordinator.topologyState.value.hosts.isEmpty())

        fakeObs.updateHostStatus(
            FakeHostService.status("ide", active = true, running = true)
        )
        runCurrent()

        val state = coordinator.topologyState.value
        assertEquals(1, state.hosts.size)
        assertEquals(HostType.IDE, state.hosts.first().hostType)

        coordinator.close()
    }

    @Test
    fun testRealPendingLogMapsToActiveSessionAndTraces() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val mockLog = log("req-1").copy(
            timestamp = 1000L,
            durationMs = 1500L
        )

        repo.liveLogsFlow.value = listOf(mockLog)
        runCurrent()

        val state = coordinator.topologyState.value
        assertEquals(1, state.activeSessions.size)
        assertEquals("demo045@lab.test", state.activeSessions.first().accountEmailOrProvider)
        assertEquals("gemini-3.8-flash", state.activeSessions.first().modelName)
        assertEquals(HostType.IDE, state.activeSessions.first().sourceHost)
        assertFalse(state.hosts.first { it.hostType == HostType.IDE }.isStreaming)

        coordinator.close()
    }

    @Test
    fun testPrivacyModeMasksAccountEmail() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)

        repo.privacyFlow.value = true

        val mockLog = log("req-privacy").copy(
            timestamp = 1000L,
            clientSource = "VS Code",
            routedAccountEmail = "antigravity-core@google.com",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-4"),
            isPending = true
        )

        repo.liveLogsFlow.value = listOf(mockLog)
        runCurrent()

        val state = coordinator.topologyState.value
        assertTrue(state.activeSessions.first().accountEmailOrProvider.startsWith("ant***@"))

        coordinator.close()
    }

    @Test
    fun testRealLogCompletionTransitionsToCompletedWithDeliveryFlow() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val pendingLog = log("req-stream-1").copy(
            timestamp = 1000L,
            durationMs = 500L
        )

        repo.liveLogsFlow.value = listOf(pendingLog)
        runCurrent()

        val stateStreaming = coordinator.topologyState.value
        assertEquals(1, stateStreaming.activeSessions.size)
        assertTrue(stateStreaming.activeSessions.first().isStreaming)
        assertFalse(stateStreaming.activeSessions.first().isCompleted)
        assertFalse(stateStreaming.hosts.first { it.hostType == HostType.IDE }.isStreaming)

        val completedLog = pendingLog.copy(
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 1200L,
            outputTokens = 450L
        )
        repo.liveLogsFlow.value = listOf(completedLog)
        runCurrent()

        val stateCompleted = coordinator.topologyState.value
        assertEquals(1, stateCompleted.activeSessions.size)
        assertFalse(stateCompleted.activeSessions.first().isStreaming)
        assertTrue(stateCompleted.activeSessions.first().isCompleted)
        assertTrue(stateCompleted.activeSessions.first().completedAtMs != null)
        assertEquals(450L, stateCompleted.activeSessions.first().tokenCount)
        assertTrue(stateCompleted.hosts.first { it.hostType == HostType.IDE }.isDelivered)

        coordinator.close()
    }

    @Test
    fun testVsCodeLogAccuratelyMappedToExtensionAndDynamicallyIncludedInHosts() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)

        coordinator.updateHostProxyActiveStates(
            mapOf(
                HostType.APP to true,
                HostType.EXTENSION to false,
                HostType.IDE to false,
                HostType.CLI to false
            )
        )
        runCurrent()

        val initialState = coordinator.topologyState.value
        assertEquals(1, initialState.hosts.size)
        assertEquals(HostType.APP, initialState.hosts[0].hostType)

        val vsCodeLog = log("req-vscode-1").copy(
            timestamp = 2000L,
            clientSource = "VS Code",
            routedAccountEmail = "user@example.com",
            modelIdentity = ActivityModelIdentity(displayName = "claude-3-5-sonnet"),
            durationMs = 800L
        )

        repo.liveLogsFlow.value = listOf(vsCodeLog)
        runCurrent()

        val stateWithSession = coordinator.topologyState.value
        assertEquals(1, stateWithSession.activeSessions.size)
        val activeSession = stateWithSession.activeSessions.first()
        assertEquals(HostType.EXTENSION, activeSession.sourceHost)

        assertTrue(stateWithSession.hosts.any { it.hostType == HostType.EXTENSION })
        val extHost = stateWithSession.hosts.first { it.hostType == HostType.EXTENSION }
        assertFalse(extHost.isStreaming)

        val appHost = stateWithSession.hosts.first { it.hostType == HostType.APP }
        assertFalse(appHost.isStreaming)

        coordinator.close()
    }

    @Test
    fun testSameSessionIdProducesExactlyOneActiveSessionAndUpdatesInPlace() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val sharedSessionId = "chat-session-uuid-12345"

        val logTurn1 = log("req-1").copy(
            sessionId = sharedSessionId,
            timestamp = 1000L,
            durationMs = 500L
        )

        repo.liveLogsFlow.value = listOf(logTurn1)
        runCurrent()

        val stateTurn1 = coordinator.topologyState.value
        assertEquals(1, stateTurn1.activeSessions.size)
        val session1 = stateTurn1.activeSessions.first()
        assertEquals(sharedSessionId, session1.sessionId)
        assertTrue(session1.isStreaming)
        assertFalse(session1.isCompleted)

        val logTurn1Completed = logTurn1.copy(
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 1200L,
            outputTokens = 300L
        )
        repo.liveLogsFlow.value = listOf(logTurn1Completed)
        runCurrent()

        val stateTurn1Done = coordinator.topologyState.value
        assertEquals(1, stateTurn1Done.activeSessions.size)
        val session1Done = stateTurn1Done.activeSessions.first()
        assertEquals(sharedSessionId, session1Done.sessionId)
        assertTrue(session1Done.isCompleted)

        val logTurn2 = log("req-2").copy(
            sessionId = sharedSessionId,
            timestamp = 2500L,
            durationMs = 200L
        )
        repo.liveLogsFlow.value = listOf(logTurn2, logTurn1Completed)
        runCurrent()
        advanceTimeBy(300L)
        runCurrent()

        val stateTurn2 = coordinator.topologyState.value
        assertEquals(1, stateTurn2.activeSessions.size)
        val session2 = stateTurn2.activeSessions.first()
        assertEquals(sharedSessionId, session2.sessionId)
        assertTrue(session2.isStreaming)
        assertFalse(session2.isCompleted)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING, session2.phase)

        coordinator.close()
    }

    @Test
    fun testFastCompletedLogRefreshesInPlaceWithoutDuplicateSession() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val sharedSessionId = "fast-session-uuid-999"

        val logCompleted1 = log("req-fast-1").copy(
            sessionId = sharedSessionId,
            timestamp = System.currentTimeMillis() - 200L,
            isPending = false,
            firstTokenMs = 50L,
            durationMs = 150L,
            outputTokens = 100L
        )

        repo.liveLogsFlow.value = listOf(logCompleted1)
        runCurrent()

        val state1 = coordinator.topologyState.value
        assertEquals(1, state1.activeSessions.size)
        val session1 = state1.activeSessions.first()
        assertEquals(sharedSessionId, session1.sessionId)
        assertTrue(session1.isCompleted)
        assertEquals(100L, session1.tokenCount)

        val logCompleted2 = log("req-fast-2").copy(
            sessionId = sharedSessionId,
            timestamp = System.currentTimeMillis() - 50L,
            isPending = false,
            firstTokenMs = 50L,
            durationMs = 200L,
            outputTokens = 250L
        )

        repo.liveLogsFlow.value = listOf(logCompleted2, logCompleted1)
        runCurrent()

        val state2 = coordinator.topologyState.value
        assertEquals(1, state2.activeSessions.size)
        val session2 = state2.activeSessions.first()
        assertEquals(sharedSessionId, session2.sessionId)
        assertTrue(session2.isCompleted)
        assertEquals(250L, session2.tokenCount)

        coordinator.close()
    }

    @Test
    fun testUnlimitedConcurrentSessionsTrackedWithoutFourSessionCap() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true, HostType.CLI to true))

        val count = 8
        val pendingLogs = (1..count).map { i ->
            log("req-multi-$i").copy(
                sessionId = "session-multi-$i",
                timestamp = 1000L + i * 10L,
                clientSource = if (i % 2 == 0) "Antigravity IDE" else "Antigravity CLI",
                routedAccountEmail = "user$demo047@lab.test",
                durationMs = 100L
            )
        }

        repo.liveLogsFlow.value = pendingLogs
        runCurrent()

        val state = coordinator.topologyState.value
        assertEquals(count, state.activeSessions.size)
        assertTrue(state.activeSessions.all { it.isStreaming })
        assertEquals(count, state.activeSessions.distinctBy { it.sessionId }.size)

        coordinator.close()
    }

    @Test
    fun testSessionRetiresPromptlyWithout3200msDelay() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val pendingLog = log("req-retire-1").copy(
            sessionId = "session-retire-1",
            timestamp = 1000L,
            durationMs = 500L
        )

        repo.liveLogsFlow.value = listOf(pendingLog)
        runCurrent()
        assertEquals(1, coordinator.topologyState.value.activeSessions.size)

        val completedLog = pendingLog.copy(
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 1200L,
            outputTokens = 200L
        )
        repo.liveLogsFlow.value = listOf(completedLog)
        runCurrent()

        val midState = coordinator.topologyState.value
        assertEquals(1, midState.activeSessions.size)
        assertTrue(midState.activeSessions.first().isCompleted)

        runCurrent()
        advanceTimeBy(350L)
        runCurrent()

        val finalState = coordinator.topologyState.value
        assertTrue(finalState.activeSessions.isEmpty())
        assertFalse(finalState.hosts.first { it.hostType == HostType.IDE }.isDelivered)

        coordinator.close()
    }

    @Test
    fun testCompletedSessionDoesNotResurrectOnNextLog() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val now = System.currentTimeMillis()
        val pendingLog = log("req-zombie-1").copy(
            sessionId = "session-zombie-1",
            timestamp = now - 100L,
            durationMs = 500L
        )

        repo.liveLogsFlow.value = listOf(pendingLog)
        runCurrent()
        assertEquals(1, coordinator.topologyState.value.activeSessions.size)

        val completedLog = pendingLog.copy(
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 600L,
            outputTokens = 200L
        )
        repo.liveLogsFlow.value = listOf(completedLog)
        runCurrent()
        advanceTimeBy(400L)
        runCurrent()
        assertTrue(coordinator.topologyState.value.activeSessions.isEmpty())

        val anotherPendingLog = log("req-zombie-2").copy(
            sessionId = "session-zombie-2",
            timestamp = System.currentTimeMillis(),
            durationMs = 50L
        )
        repo.liveLogsFlow.value = listOf(anotherPendingLog, completedLog)
        runCurrent()

        val currentSessions = coordinator.topologyState.value.activeSessions
        assertEquals(1, currentSessions.size)
        assertEquals("session-zombie-2", currentSessions.first().sessionId)

        coordinator.close()
    }

    @Test
    fun testConcurrentAuxiliaryTaskDoesNotKillMainStreamingSession() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val now = System.currentTimeMillis()
        val mainSessionLog = log("req-main-1").copy(
            sessionId = "sess-shared-123",
            timestamp = now - 200L,
            durationMs = 200L
        )

        repo.liveLogsFlow.value = listOf(mainSessionLog)
        runCurrent()

        val sessionsBefore = coordinator.topologyState.value.activeSessions
        assertEquals(1, sessionsBefore.size)
        assertTrue(sessionsBefore.first().isStreaming)
        assertFalse(sessionsBefore.first().isCompleted)

        val auxTaskLog = log("req-aux-title-1").copy(
            sessionId = "sess-shared-123",
            timestamp = now - 50L,
            isPending = false,
            compressionState = com.yuzhiqiang.antigravity.domain.model.ContextCompressionState.TITLE_GENERATION,
            durationMs = 150L,
            statusCode = 200
        )

        repo.liveLogsFlow.value = listOf(auxTaskLog, mainSessionLog)
        runCurrent()

        val sessionsAfter = coordinator.topologyState.value.activeSessions
        assertEquals(1, sessionsAfter.size)
        val activeSession = sessionsAfter.first()
        assertEquals("sess-shared-123", activeSession.sessionId)
        assertTrue(activeSession.isStreaming, "正在流式输出的主会话绝不可被并发标题提炼任务误杀")
        assertFalse(activeSession.isCompleted)

        coordinator.close()
    }

    private class FakeTestQuotaService(
        snapshotsMap: Map<String, com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> = emptyMap()
    ) : com.yuzhiqiang.antigravity.contracts.app.account.QuotaService {
        val snapshotsFlow = MutableStateFlow(snapshotsMap)
        override val quotaSnapshots: StateFlow<Map<String, com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot>> = snapshotsFlow
        override val isRefreshing: StateFlow<Boolean> = MutableStateFlow(false)
        override val refreshingAccountIds: StateFlow<Set<String>> = MutableStateFlow(emptySet())
        override fun refreshActiveAccountsNow() {}
        override suspend fun refreshAllNow(
            accounts: List<com.yuzhiqiang.antigravity.domain.model.account.AccountInfo>,
            activeAccounts: List<com.yuzhiqiang.antigravity.domain.model.account.AccountInfo>
        ): Result<Unit> = Result.success(Unit)
        override suspend fun refreshSingle(
            account: com.yuzhiqiang.antigravity.domain.model.account.AccountInfo,
            isActive: Boolean
        ): Result<com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> = Result.failure(NotImplementedError())
        override fun restart() {}
    }

    @Test
    fun quotaAttributionUsesExactAccountAndStableModelIdentity() = runTest {
        val repo = TestActivityRepository()
        val snapshot = AccountQuotaSnapshot("account-id", "test@example.com", models = listOf(
            ModelQuotaInfo("gemini-2.5-pro", "Gemini Pro", "gemini", remainingFraction = 0.10),
            ModelQuotaInfo("gemini-2.5-flash", "Gemini Flash", "gemini", remainingFraction = 0.60),
            ModelQuotaInfo("claude-sonnet-4", "Claude Sonnet", "claude", remainingFraction = 0.80)
        ))
        val quotas = FakeTestQuotaService(mapOf(snapshot.accountId to snapshot))
        val coordinator = RouteTopologyCoordinator(repo, FakeHostService(), quotaService = quotas, externalScope = backgroundScope)
        try {
            val base = ActivityLog("quota", timestamp = System.currentTimeMillis(), method = "POST",
                path = "/v1/chat/completions", isPending = true, isOfficialPassthrough = true,
                routedAccountEmail = "test@example.com",
                modelIdentity = ActivityModelIdentity(catalogModelId = "claude-sonnet-4"))
            fun checkQuota(log: ActivityLog, expected: Int?) {
                repo.liveLogsFlow.value = listOf(log)
                runCurrent()
                val node = coordinator.activeSessions.value.single()
                assertEquals(expected, node.fiveHourQuotaPercent)
                assertEquals(if (node.isOfficial) expected?.let { "5h $it%" } ?: "官方池" else "BYOK", node.quotaBadgeText)
            }
            checkQuota(base.copy(routedAccountEmail = "contest@example.com"), null)
            checkQuota(base.copy(routedAccountEmail = " TEST@EXAMPLE.COM "), 80)
            checkQuota(base.copy(routedAccountId = "account-id", routedAccountEmail = null), 80)
            checkQuota(base.copy(routedAccountId = "other-account"), null)
            checkQuota(base.copy(modelIdentity = base.modelIdentity!!.copy(displayName = "Gemini Pro")), 80)
            checkQuota(base.copy(modelIdentity = ActivityModelIdentity(catalogModelId = "gemini-2.5-flash")), 60)
            checkQuota(base.copy(modelIdentity = ActivityModelIdentity(catalogModelId = "unknown", displayName = "Gemini Pro")), null)
            checkQuota(base.copy(modelIdentity = null), null)
            checkQuota(base.copy(providerName = "BYOK", isOfficialPassthrough = false), null)
            quotas.snapshotsFlow.value = mapOf(snapshot.accountId to snapshot.copy(models = snapshot.models.filter { it.family == "gemini" }))
            checkQuota(base, null)
            quotas.snapshotsFlow.value = mapOf(snapshot.accountId to snapshot.copy(models = snapshot.models.filter { it.id.contains("pro") }))
            checkQuota(base.copy(modelIdentity = ActivityModelIdentity(catalogModelId = "gemini-2.5-flash")), null)
        } finally { coordinator.close() }
    }

    @Test
    fun sharedClaudeQuotaUpdatesWithoutUsingWeeklyOrGeminiBuckets() = runTest {
        val repo = TestActivityRepository()
        val bucket = ModelQuotaInfo("claude-shared", "Claude", "claude", remainingFraction = 0.72)
        val group = QuotaGroup("claude", "Claude", "Claude", listOf(bucket))
        val snapshot = AccountQuotaSnapshot("id", "account@example.com", groups = listOf(group))
        val quotas = FakeTestQuotaService(mapOf("id" to snapshot))
        val coordinator = RouteTopologyCoordinator(repo, FakeHostService(), quotaService = quotas, externalScope = backgroundScope)
        try {
            repo.liveLogsFlow.value = listOf(ActivityLog("quota", timestamp = System.currentTimeMillis(),
                method = "POST", path = "/v1/responses", isPending = true, isOfficialPassthrough = true,
                routedAccountEmail = snapshot.email, modelIdentity = ActivityModelIdentity(catalogModelId = "claude-opus-4")))
            runCurrent()
            assertEquals(72, coordinator.activeSessions.value.single().fiveHourQuotaPercent)
            quotas.snapshotsFlow.value = mapOf("id" to snapshot.copy(groups = listOf(group.copy(buckets = listOf(bucket.copy(percentage = 31))))))
            runCurrent()
            assertEquals(31, coordinator.activeSessions.value.single().fiveHourQuotaPercent)
            quotas.snapshotsFlow.value = mapOf("id" to snapshot.copy(groups = listOf(group.copy(buckets = listOf(bucket.copy(window = QuotaWindow.WEEKLY))))))
            runCurrent()
            assertEquals(null, coordinator.activeSessions.value.single().fiveHourQuotaPercent)
        } finally { coordinator.close() }
    }

    @Test
    fun testOfficialSessionResolvesAndDisplaysFiveHourQuota() = runTest {
        val repo = TestActivityRepository()
        val quotaService = FakeTestQuotaService(mapOf("dev-acc-1" to AccountQuotaSnapshot(
            accountId = "dev-acc-1", email = "demo045@lab.test",
            models = listOf(ModelQuotaInfo("gemini-2.5-flash", "Gemini Flash", "gemini", remainingFraction = 0.92))
        )))
        val coordinator = coordinator(repo, quotaService)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val now = System.currentTimeMillis()
        val officialLog = log("req-quota-1").copy(
            sessionId = "sess-quota-1",
            timestamp = now - 100L,
            durationMs = 100L
        )

        repo.liveLogsFlow.value = listOf(officialLog)
        runCurrent()

        val sessions = coordinator.topologyState.value.activeSessions
        assertEquals(1, sessions.size)
        val session = sessions.first()
        assertTrue(session.isOfficial)
        assertEquals(92, session.fiveHourQuotaPercent, "官方模型应精确匹配并解析出对应账号的 5 小时额度百分比")
        assertEquals("5h 92%", session.quotaBadgeText)

        val aggregatedCards = sessions.aggregateByAccountAndModel()
        assertEquals(1, aggregatedCards.size)
        val targetCard = aggregatedCards.first()
        assertEquals(92, targetCard.fiveHourQuotaPercent)
        assertEquals("5h 92%", targetCard.quotaBadgeText)

        coordinator.close()
    }

    @Test
    fun testOfficialGeminiSessionPrefersGroupFiveHourQuotaOverModelWeeklyQuota() = runTest {
        val repo = TestActivityRepository()
        // 模拟真实生产场景：Gemini 5h 额度健康(86%)，周额度见底(5%)，且 models 列表中 gemini-3.8-flash-high 包含了周额度(5%)
        val gemini5hBucket = ModelQuotaInfo(id = "gemini-five_hour", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 0.86)
        val geminiWeeklyBucket = ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.05)
        val group = QuotaGroup(family = "gemini", label = "Gemini", displayName = "Gemini Models", buckets = listOf(gemini5hBucket, geminiWeeklyBucket))
        val modelFromCatalog = ModelQuotaInfo(id = "gemini-3.8-flash-high", displayName = "Gemini 3.8 Flash (High)", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.05)

        val snapshot = AccountQuotaSnapshot(
            accountId = "acc_0bfa682c8d6e88fc",
            email = "demo057@lab.test",
            groups = listOf(group),
            models = listOf(modelFromCatalog)
        )
        val quotaService = FakeTestQuotaService(mapOf(snapshot.accountId to snapshot))
        val coordinator = coordinator(repo, quotaService)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val officialLog = log("req-gemini-38").copy(
            sessionId = "sess-gemini-38",
            routedAccountId = snapshot.accountId,
            routedAccountEmail = snapshot.email,
            isOfficialPassthrough = true,
            modelIdentity = ActivityModelIdentity(
                catalogModelId = "gemini-3.8-flash-high",
                displayName = "Gemini 3.8 Flash (High)"
            )
        )

        repo.liveLogsFlow.value = listOf(officialLog)
        runCurrent()

        val sessions = coordinator.topologyState.value.activeSessions
        assertEquals(1, sessions.size)
        val session = sessions.first()
        assertTrue(session.isOfficial)
        assertEquals(86, session.fiveHourQuotaPercent, "Gemini 应提取 groups 权威真实 5 小时配额(86%)，绝不能被 models 中的周配额(5%)覆盖")
        assertEquals("5h 86%", session.quotaBadgeText)

        val targetCard = sessions.aggregateByAccountAndModel().single()
        assertEquals(86, targetCard.fiveHourQuotaPercent)
        assertEquals("5h 86%", targetCard.quotaBadgeText)

        coordinator.close()
    }

    @Test
    fun testSameSessionConcurrentMultiModelRequestsKeepDistinctModelNodesWithoutCrossModelTokenSum() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val sharedSessionId = "sess-concurrent-models"
        val flashLog = log("req-flash").copy(
            sessionId = sharedSessionId,
            timestamp = 1000L,
            isPending = true,
            routedAccountEmail = "demo058@lab.test",
            outputTokens = 120L,
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash")
        )
        val proLog = log("req-pro").copy(
            sessionId = sharedSessionId,
            timestamp = 1050L,
            isPending = true,
            routedAccountEmail = "demo058@lab.test",
            outputTokens = 340L,
            modelIdentity = ActivityModelIdentity(displayName = "gemini-2.5-pro")
        )

        repo.liveLogsFlow.value = listOf(proLog, flashLog)
        runCurrent()

        val state = coordinator.topologyState.value
        assertEquals(2, state.activeSessions.size)
        assertEquals(1, state.activeSessions.map { it.sessionId }.distinct().size)
        assertEquals(2, state.activeAttributions.size)
        assertEquals("req-pro", state.latestAttribution?.id)

        val byModel = state.activeSessions.associateBy { it.modelName }
        assertEquals(120L, byModel["gemini-3.8-flash"]?.tokenCount)
        assertEquals(340L, byModel["gemini-2.5-pro"]?.tokenCount)

        val targetCards = state.activeSessions.aggregateByAccountAndModel()
        assertEquals(2, targetCards.size)
        assertTrue(targetCards.all { it.activeSessionCount == 1 })

        coordinator.close()
    }

    @Test
    fun testAggregateByAccountAndModelDistinguishesByHost() {
        val appSession = com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState(
            sessionId = "sess-1",
            sourceHost = com.yuzhiqiang.antigravity.domain.model.host.HostType.APP,
            isOfficial = true,
            accountEmailOrProvider = "test@example.com",
            quotaBadgeText = "5h 90%",
            modelName = "gemini-3.8-flash",
            inferenceTier = "Fast",
            isStreaming = true,
            isCompleted = false,
            elapsedSeconds = 1.0f,
            clientSourceName = "Antigravity 2.0"
        )
        val appSession2 = appSession.copy(sessionId = "sess-2")
        val extensionSession = appSession.copy(
            sessionId = "sess-3",
            sourceHost = com.yuzhiqiang.antigravity.domain.model.host.HostType.EXTENSION,
            clientSourceName = "VS Code"
        )

        val cards = listOf(appSession, appSession2, extensionSession).aggregateByAccountAndModel()
        // 同账号同模型，但来自 2 个不同宿主，应区分出 2 张独立卡片
        assertEquals(2, cards.size)
        val appCard = requireNotNull(cards.find { it.sourceHost == com.yuzhiqiang.antigravity.domain.model.host.HostType.APP })
        val extCard = requireNotNull(cards.find { it.sourceHost == com.yuzhiqiang.antigravity.domain.model.host.HostType.EXTENSION })
        // APP 宿主有 2 个并发会话聚合
        assertEquals(2, appCard.activeSessionCount)
        // EXTENSION 宿主有 1 个会话
        assertEquals(1, extCard.activeSessionCount)
    }

    @Test
    fun testHighFrequencyLogsThrottledBySample() = runTest {
        val repo = TestActivityRepository()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = FakeHostService(),
            sampleIntervalMs = 100L,
            externalScope = backgroundScope
        )

        // 模拟 100 次极高频数据流变更（每 1ms 变更一次，共持续 100ms）
        for (i in 1..100) {
            val pendingLog = log("req-rapid-$i").copy(timestamp = i.toLong())
            repo.liveLogsFlow.value = listOf(pendingLog)
            advanceTimeBy(1.milliseconds)
        }

        // 验证在高频 100 次变更中，refresh 执行次数被 conflate 节流汇聚，调用次数减少 90% 以上 (<= 10 次)
        assertTrue(coordinator.refreshCount <= 10, "100次高频变更下 refresh 调用次数应 <= 10，实际: ${coordinator.refreshCount}")
        coordinator.close()
    }

    @Test
    fun testConditionalTickerAdvancesWhileActiveAndSuspendsWhenIdle() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)

        // 1. 初始完全空闲：推进 1000ms，不应产生任何轮询刷新
        runCurrent()
        val idleRefreshCount = coordinator.refreshCount
        advanceTimeBy(1000L)
        runCurrent()
        assertEquals(idleRefreshCount, coordinator.refreshCount, "空闲待机时必须 0 轮询，refreshCount 不得增长")

        // 2. 发起在途请求：即使无后续新日志，条件秒表也应每 120ms 自动推进一次刷新
        val pendingLog = log("req-ticker-1").copy(timestamp = System.currentTimeMillis() - 100L)
        repo.liveLogsFlow.value = listOf(pendingLog)
        runCurrent()
        val activeStartCount = coordinator.refreshCount
        advanceTimeBy(360L)
        runCurrent()
        assertTrue(coordinator.refreshCount >= activeStartCount + 2, "在途会话期间秒表应按 120ms 周期推进刷新")

        // 3. 请求完成并退场：退场结束后必须自动停止秒表，回归 0 轮询
        val completedLog = pendingLog.copy(isPending = false, statusCode = 200, firstTokenMs = 50L, durationMs = 500L)
        repo.liveLogsFlow.value = listOf(completedLog)
        runCurrent()
        advanceTimeBy(500L)
        runCurrent()
        assertTrue(coordinator.activeSessions.value.isEmpty())

        val countAfterRetire = coordinator.refreshCount
        advanceTimeBy(1000L)
        runCurrent()
        assertEquals(countAfterRetire, coordinator.refreshCount, "会话退场后秒表必须挂起，恢复 0 轮询")

        coordinator.close()
    }

    @Test
    fun testSessionActivelyWorkingDirectlyTiedToExecutionStates() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        try {
            val pending = log("req-1").copy(sessionId = "sess-1")
            repo.liveLogsFlow.value = listOf(pending)
            repo.executionStatesFlow.value = mapOf(
                "req-1" to ActivityExecutionState(
                    accountId = "acc-1",
                    status = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING,
                    requestPending = true,
                    sessionId = "sess-1"
                )
            )
            runCurrent()

            // 1. 在途且 executionStates 为 WORKING 时，活跃会话与卡片必须为 WORKING
            val activeNode = coordinator.activeSessions.value.single()
            assertTrue(activeNode.isActivelyWorking, "在途且 executionStates 为 WORKING 时应为活跃工作态")
            val targetCards = coordinator.activeSessions.value.aggregateByAccountAndModel()
            assertTrue(targetCards.single().isActivelyWorking, "聚合目标卡片也必须为活跃工作态")

            // 2. 网络传输结束，但由于工具调用处于 Hold 保护（executionStates 仍为 WORKING），跑马灯依然点亮
            val completedReq = pending.copy(isPending = false, statusCode = 200, firstTokenMs = 100L)
            repo.liveLogsFlow.value = listOf(completedReq)
            repo.executionStatesFlow.value = mapOf(
                "hold-1" to ActivityExecutionState(
                    accountId = "acc-1",
                    status = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING,
                    requestPending = false,
                    sessionId = "sess-1"
                )
            )
            runCurrent()
            advanceTimeBy(100L)
            runCurrent()

            val heldNode = coordinator.activeSessions.value.single()
            assertTrue(heldNode.isActivelyWorking, "Hold 保护期间 executionStates 为 WORKING，微卡仍应点亮")

            // 3. 会话停止（executionStates 移除或非 WORKING），isActivelyWorking 必须同帧（0ms）即刻为 false
            repo.executionStatesFlow.value = emptyMap()
            runCurrent()

            val stoppedNode = coordinator.activeSessions.value.single()
            assertFalse(stoppedNode.isActivelyWorking, "executionStates 消失瞬间，isActivelyWorking 必须即刻为 false")
            val stoppedCards = coordinator.activeSessions.value.aggregateByAccountAndModel()
            assertFalse(stoppedCards.single().isActivelyWorking, "目标卡片跑马灯工作态必须同帧熄灭")
            // 此时节点尚在 300ms 退场淡出期中，exitAlpha 仍 > 0f
            assertTrue(stoppedNode.exitAlpha > 0f, "退场过渡期内节点平滑淡出")

            // 4. 彻底退场后，活跃会话列表归零
            advanceTimeBy(400L)
            runCurrent()
            assertTrue(coordinator.activeSessions.value.isEmpty(), "退场完成后活跃会话归零")
        } finally {
            coordinator.close()
        }
    }

    @Test
    fun testRetirementDoesNotEarlyAbortWhenStreamingOrHeld() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        try {
            val pending = log("req-1").copy(sessionId = "sess-1")
            repo.liveLogsFlow.value = listOf(pending)
            repo.executionStatesFlow.value = mapOf(
                "req-1" to ActivityExecutionState(
                    accountId = "acc-1",
                    status = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING,
                    requestPending = true,
                    sessionId = "sess-1"
                )
            )
            runCurrent()

            // 网络请求完成，触发 scheduleRequestRetirement
            val done = pending.copy(isPending = false, firstTokenMs = 10L)
            repo.liveLogsFlow.value = listOf(done)
            // 但是保持 Hold 中（WORKING）
            repo.executionStatesFlow.value = mapOf(
                "hold-1" to ActivityExecutionState(
                    accountId = "acc-1",
                    status = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING,
                    requestPending = false,
                    sessionId = "sess-1"
                )
            )
            runCurrent()

            // 推进 200ms：退场协程因 Hold 保护不推进 step，且绝不提前自杀
            advanceTimeBy(200L)
            runCurrent()
            val heldSession = coordinator.activeSessions.value.single()
            assertEquals(1f, heldSession.exitAlpha, "Hold 中退场步数不推进，alpha 保持 1f")

            // 解除 Hold
            repo.executionStatesFlow.value = emptyMap()
            runCurrent()

            // 解除后平滑推进退场
            advanceTimeBy(180L)
            runCurrent()
            val fadingSession = coordinator.activeSessions.value.singleOrNull()
            assertNotNull(fadingSession)
            assertTrue(fadingSession.exitAlpha < 1f, "Hold 解除后顺利进入淡出阶段")

            advanceTimeBy(200L)
            runCurrent()
            assertTrue(coordinator.activeSessions.value.isEmpty(), "退场完成后节点正常移出，无死锁孤儿")
        } finally {
            coordinator.close()
        }
    }

    @Test
    fun testOrphanSessionSafetyCleanupRemovesInactiveZombies() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        try {
            // 构造已完成且不在当前有效请求中的日志
            val finished = log("req-orphan").copy(isPending = false, firstTokenMs = 50L)
            repo.liveLogsFlow.value = listOf(finished)
            runCurrent()

            // 清空活跃日志与执行状态，让节点成为孤儿
            repo.liveLogsFlow.value = emptyList()
            repo.executionStatesFlow.value = emptyMap()
            runCurrent()

            // 超出安全期后 refresh 应安全清除孤儿节点
            advanceTimeBy(2000L)
            runCurrent()
            assertTrue(coordinator.activeSessions.value.isEmpty(), "孤儿节点应在安全超时后被自动清理")
        } finally {
            coordinator.close()
        }
    }

    @Test
    fun testRapidResurrectionDuringRetirementFadeOut() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        try {
            // 轮次 1: 请求 req-1 启动
            val req1 = log("req-1").copy(sessionId = "sess-1", isPending = true)
            repo.liveLogsFlow.value = listOf(req1)
            repo.executionStatesFlow.value = mapOf(
                "req-1" to ActivityExecutionState(
                    accountId = "acc-1",
                    status = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING,
                    requestPending = true,
                    sessionId = "sess-1"
                )
            )
            runCurrent()
            assertTrue(coordinator.activeSessions.value.single().isActivelyWorking)

            // req-1 结束，进入退场阶段（Hold 释放）
            val done1 = req1.copy(isPending = false, firstTokenMs = 10L)
            repo.liveLogsFlow.value = listOf(done1)
            repo.executionStatesFlow.value = emptyMap()
            runCurrent()

            // 推进 70ms，退场步数 step=1，exitAlpha 降到 0.8f
            advanceTimeBy(70L)
            runCurrent()
            val fadingSession = coordinator.activeSessions.value.single()
            assertEquals(0.8f, fadingSession.exitAlpha, 0.05f)
            assertFalse(fadingSession.isActivelyWorking, "退场中且非 WORKING，不可点亮跑马灯")

            // 突然发起轮次 2：同一个 session 快速发起 req-2（反向复苏）
            val req2 = log("req-2").copy(sessionId = "sess-1", isPending = true, timestamp = req1.timestamp + 100L)
            repo.liveLogsFlow.value = listOf(done1, req2)
            repo.executionStatesFlow.value = mapOf(
                "req-2" to ActivityExecutionState(
                    accountId = "acc-1",
                    status = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING,
                    requestPending = true,
                    sessionId = "sess-1"
                )
            )
            runCurrent()

            // 检查：复苏后 exitAlpha 必须恢复为 1f，isActivelyWorking 必须恢复为 true
            val revivedSession = coordinator.activeSessions.value.single()
            assertEquals(1f, revivedSession.exitAlpha, "新网络请求到来时，会话节点必须满血复苏为 1f")
            assertTrue(revivedSession.isActivelyWorking, "新网络请求到来时，必须重新为 WORKING")
            val targetCards = coordinator.activeSessions.value.aggregateByAccountAndModel()
            assertTrue(targetCards.single().isActivelyWorking, "微卡目标卡片必须即刻重新点亮跑马灯")

            // req-2 再次完成并结束
            val done2 = req2.copy(isPending = false, firstTokenMs = 15L)
            repo.liveLogsFlow.value = listOf(done1, done2)
            repo.executionStatesFlow.value = emptyMap()
            runCurrent()

            assertFalse(coordinator.activeSessions.value.single().isActivelyWorking, "会话结束瞬间即刻熄灭")

            // 推进 400ms，完全退场
            advanceTimeBy(400L)
            runCurrent()
            assertTrue(coordinator.activeSessions.value.isEmpty(), "完全退场后活跃会话归零")
        } finally {
            coordinator.close()
        }
    }

    @Test
    fun testMultiSessionIsolationAndIndependentExtinction() = runTest {
        val repo = TestActivityRepository()
        val coordinator = coordinator(repo)
        try {
            // 构造两个并发会话：sess-1（gemini）与 sess-2（claude）
            val req1 = log("req-1").copy(sessionId = "sess-1", isPending = true, routedAccountEmail = "acc1@google.com")
            val req2 = log("req-2").copy(
                sessionId = "sess-2",
                isPending = true,
                routedAccountEmail = "acc2@anthropic.com",
                modelIdentity = ActivityModelIdentity(displayName = "claude-3-5-sonnet")
            )
            repo.liveLogsFlow.value = listOf(req1, req2)
            repo.executionStatesFlow.value = mapOf(
                "req-1" to ActivityExecutionState(
                    accountId = "acc-1",
                    status = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING,
                    requestPending = true,
                    sessionId = "sess-1"
                ),
                "req-2" to ActivityExecutionState(
                    accountId = "acc-2",
                    status = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING,
                    requestPending = true,
                    sessionId = "sess-2"
                )
            )
            runCurrent()

            val initialCards = coordinator.activeSessions.value.aggregateByAccountAndModel()
            assertEquals(2, initialCards.size)
            assertTrue(initialCards.all { it.isActivelyWorking }, "两张卡片均处于 WORKING 状态")

            // sess-1 率先结束，sess-2 继续保持 WORKING
            val done1 = req1.copy(isPending = false, firstTokenMs = 20L)
            repo.liveLogsFlow.value = listOf(done1, req2)
            repo.executionStatesFlow.value = mapOf(
                "req-2" to ActivityExecutionState(
                    accountId = "acc-2",
                    status = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING,
                    requestPending = true,
                    sessionId = "sess-2"
                )
            )
            runCurrent()

            val intermediateCards = coordinator.activeSessions.value.aggregateByAccountAndModel()
            val card1 = intermediateCards.first { it.sessionIds.contains("sess-1") }
            val card2 = intermediateCards.first { it.sessionIds.contains("sess-2") }

            assertFalse(card1.isActivelyWorking, "已完成会话 card1 必须同帧熄灭跑马灯")
            assertTrue(card2.isActivelyWorking, "进行中会话 card2 必须保持跑马灯点亮")

            // sess-2 也结束
            val done2 = req2.copy(isPending = false, firstTokenMs = 25L)
            repo.liveLogsFlow.value = listOf(done1, done2)
            repo.executionStatesFlow.value = emptyMap()
            runCurrent()

            val stoppedCards = coordinator.activeSessions.value.aggregateByAccountAndModel()
            assertTrue(stoppedCards.none { it.isActivelyWorking }, "所有会话结束后跑马灯全部熄灭")

            // 经过退场时间后全部移出
            advanceTimeBy(400L)
            runCurrent()
            assertTrue(coordinator.activeSessions.value.isEmpty(), "所有会话正常退场")
        } finally {
            coordinator.close()
        }
    }
}

