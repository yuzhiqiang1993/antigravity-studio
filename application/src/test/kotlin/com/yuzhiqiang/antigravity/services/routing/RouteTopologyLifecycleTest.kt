package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostService
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.test.*
import kotlin.test.*

@OptIn(ExperimentalCoroutinesApi::class)
class RouteTopologyLifecycleTest {
    private class Repository : ActivityRepository {
        override val liveLogs = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val requestLogs = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val executionStates = MutableStateFlow<Map<String, ActivityExecutionState>>(emptyMap())
        override val activeServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
        override val activeSessionIds = MutableStateFlow<Set<String>>(emptySet())
        override val uncertainSessionAccounts = MutableStateFlow<Map<String, Set<String>>>(emptyMap())
        override val accountLastActiveTime = MutableStateFlow<Map<String, Long>>(emptyMap())
        override val activeAccountStartTimes = MutableStateFlow<Map<String, Long>>(emptyMap())
        override val totalCount: Flow<Int> = emptyFlow()
        override val proxySummaryMetrics = MutableStateFlow(ProxySummaryMetrics())
        override val isPrivacyMode = MutableStateFlow(false)
        override fun togglePrivacyMode() { isPrivacyMode.value = !isPrivacyMode.value }
        override fun setPrivacyMode(enabled: Boolean) { isPrivacyMode.value = enabled }
        override suspend fun getLogsPage(page: Int, pageSize: Int) = emptyList<ActivityLog>()
        override suspend fun clearAll() {}
        override suspend fun flush() {}
        override suspend fun getDatabaseFileSizeFormatted() = ""
        override suspend fun configurePersistence(enabled: Boolean, retentionDays: Int) {}
        override suspend fun preloadInitialLogs(pageSize: Int) {}
    }
    private fun log(id: String, session: String? = "shared") = ActivityLog(
        id = id, sessionId = session, timestamp = System.currentTimeMillis(), method = "POST",
        path = "/v1/chat/completions", clientSource = "Antigravity App", isPending = true,
        requestPhase = ActivityRequestPhase.WAITING_UPSTREAM, routedAccountEmail = "first@example.com")

    @Test fun sourceCorrectionAndRelayUpdateMoveHostWithoutStaleMarkers() = runTest {
        val repo = Repository()
        val coordinator = RouteTopologyCoordinator(repo, FakeHostService(), externalScope = backgroundScope)
        try {
            coordinator.updateHostProxyActiveStates(mapOf(HostType.APP to true))
            val initial = log("request")
            repo.requestLogs.value = listOf(initial)
            runCurrent()
            assertEquals(SessionFlowPhase.THINKING, coordinator.activeSessions.value.single().phase)
            assertFalse(coordinator.topologyState.value.hosts.single().isStreaming)
            val corrected = initial.copy(clientSource = "VS Code", routedAccountEmail = "relay@example.com",
                modelIdentity = ActivityModelIdentity(displayName = "new-model"), firstTokenMs = 0L)
            repo.requestLogs.value = listOf(corrected)
            repo.liveLogs.value = listOf(corrected)
            runCurrent()
            val state = coordinator.topologyState.value
            assertEquals(HostType.EXTENSION, state.activeSessions.single().sourceHost)
            assertEquals("relay@example.com", state.activeSessions.single().accountEmailOrProvider)
            assertEquals("new-model", state.activeSessions.single().modelName)
            assertEquals(state.activeSessions.single().clientSourceName, coordinator.traceLogs.value.single().clientSourceName)
            assertNull(state.hosts.first { it.hostType == HostType.APP }.phase)
            assertTrue(state.hosts.first { it.hostType == HostType.EXTENSION }.isStreaming)
        } finally { coordinator.close() }
    }

    @Test fun oldRetirementCannotRemoveNewOrConcurrentRequestOfSameSession() = runTest {
        val repo = Repository()
        val coordinator = RouteTopologyCoordinator(repo, FakeHostService(), externalScope = backgroundScope)
        try {
            val old = log("old")
            repo.requestLogs.value = listOf(old)
            runCurrent()
            val done = old.copy(isPending = false, firstTextMs = 1L)
            repo.requestLogs.value = listOf(done)
            runCurrent()
            advanceTimeBy(120)
            val next = log("next")
            val concurrent = log("parallel").copy(firstTokenMs = 1L)
            repo.requestLogs.value = listOf(next, concurrent, done)
            runCurrent()
            assertEquals(1, coordinator.activeSessions.value.size)
            assertEquals(SessionFlowPhase.STREAMING_BACK, coordinator.activeSessions.value.single().phase)
            advanceTimeBy(400)
            runCurrent()
            assertTrue(coordinator.activeSessions.value.single().isStreaming)
            repo.requestLogs.value = listOf(next, concurrent.copy(isPending = false), done)
            runCurrent()
            assertEquals(SessionFlowPhase.THINKING, coordinator.activeSessions.value.single().phase)
            advanceTimeBy(400)
            runCurrent()
            assertEquals("next", coordinator.activeSessions.value.single().requestId)
        } finally { coordinator.close() }
    }

    @Test fun latencyAndTokenCountsNeverManufactureReplyAndErrorsStayDistinct() = runTest {
        val repo = Repository()
        val coordinator = RouteTopologyCoordinator(repo, FakeHostService(), externalScope = backgroundScope)
        try {
            val waiting = log("wait").copy(timestamp = System.currentTimeMillis() - 60_000L, outputTokens = 500L)
            repo.requestLogs.value = listOf(waiting)
            runCurrent()
            advanceTimeBy(2000)
            runCurrent()
            assertEquals(SessionFlowPhase.THINKING, coordinator.activeSessions.value.single().phase)
            repo.requestLogs.value = listOf(waiting.copy(firstTokenMs = 0L))
            runCurrent()
            assertEquals(SessionFlowPhase.STREAMING_BACK, coordinator.activeSessions.value.single().phase)
            val failures = listOf(
                log("failed", "failed").copy(isPending = false, statusCode = 502),
                log("cancelled", "cancelled").copy(isPending = false, statusCode = 499),
                log("partial", "partial").copy(isPending = false, statusCode = 499, firstTokenMs = 1L),
                log("empty", "empty").copy(isPending = false, statusCode = 200),
                log("business", "business").copy(isPending = false, statusCode = 200, errorSource = "UPSTREAM_RESPONSE"))
            repo.requestLogs.value = failures
            runCurrent()
            val phases = coordinator.activeSessions.value.associate { it.sessionId to it.phase }
            assertEquals(SessionFlowPhase.FAILED, phases["failed"])
            assertEquals(SessionFlowPhase.CANCELLED, phases["cancelled"])
            assertEquals(SessionFlowPhase.INTERRUPTED, phases["partial"])
            assertEquals(SessionFlowPhase.FINISHED, phases["empty"])
            assertEquals(SessionFlowPhase.FAILED, phases["business"])
            assertFalse(coordinator.topologyState.value.hosts.any { it.isDelivered })
        } finally { coordinator.close() }
    }

    @Test fun allRequestsSurviveDisplayEvictionAndResetDoesNotResurrectStaleLogs() = runTest {
        val repo = Repository()
        val coordinator = RouteTopologyCoordinator(repo, FakeHostService(), externalScope = backgroundScope)
        try {
            val pending = (0 until 80).map { log("req-$it", "session-$it") }
            repo.requestLogs.value = pending
            repo.liveLogs.value = pending.take(50)
            runCurrent()
            assertEquals(80, coordinator.activeSessions.value.size)
            // 工具 Working 或父会话集合不能使已停止的网络请求重新成为传输。
            repo.activeSessionIds.value = pending.mapNotNull { it.sessionId }.toSet()
            repo.executionStates.value = pending.associate { it.id to ActivityExecutionState(null, SessionTurnStatus.WORKING, false) }
            repo.requestLogs.value = emptyList()
            runCurrent()
            assertTrue(coordinator.activeSessions.value.none { it.isStreaming })
            advanceTimeBy(400)
            runCurrent()
            assertTrue(coordinator.activeSessions.value.isEmpty())
            assertTrue(repo.liveLogs.value.all { it.isPending })
        } finally { coordinator.close() }
    }

    @Test fun newerFastCompletionKeepsItsMetadataWhenOlderRequestFinishesLate() = runTest {
        val repo = Repository()
        val coordinator = RouteTopologyCoordinator(repo, FakeHostService(), externalScope = backgroundScope)
        try {
            val old = log("old").copy(timestamp = System.currentTimeMillis() - 500L)
            repo.requestLogs.value = listOf(old)
            runCurrent()
            val newer = log("new").copy(isPending = false, firstTokenMs = 1L, outputTokens = 250L,
                clientSource = "VS Code", routedAccountEmail = "new@example.com", modelIdentity = ActivityModelIdentity(displayName = "new-model"))
            val oldDone = old.copy(isPending = false, firstTokenMs = 1L, outputTokens = 100L)
            repo.requestLogs.value = listOf(newer, oldDone)
            runCurrent()
            val node = coordinator.activeSessions.value.single()
            assertEquals("new", node.requestId)
            assertEquals(250L, node.tokenCount)
            assertEquals("new@example.com", node.accountEmailOrProvider)
            assertEquals("new-model", node.modelName)
            assertEquals(HostType.EXTENSION, node.sourceHost)
            repo.requestLogs.value = listOf(newer, oldDone.copy(durationMs = 800L))
            runCurrent()
            assertEquals("new", coordinator.activeSessions.value.single().requestId)
        } finally { coordinator.close() }
    }

    @Test fun batchCompletionBeyondTerminalWindowNeverLeavesStaleHosts() = runTest {
        val repo = Repository()
        val coordinator = RouteTopologyCoordinator(repo, FakeHostService(), externalScope = backgroundScope)
        try {
            val pending = (0 until 80).map { log("req-$it", "session-$it") }
            repo.requestLogs.value = pending
            runCurrent()
            assertEquals(80, coordinator.activeSessions.value.size)
            repo.requestLogs.value = pending.take(50).map { it.copy(isPending = false, firstTokenMs = 1L) }
            repo.executionStates.value = emptyMap()
            runCurrent()
            assertTrue(coordinator.activeSessions.value.none { it.isStreaming })
            assertEquals(30, coordinator.activeSessions.value.count { it.phase == SessionFlowPhase.UNKNOWN })
            advanceTimeBy(400)
            runCurrent()
            assertTrue(coordinator.activeSessions.value.isEmpty())
            assertTrue(coordinator.topologyState.value.hosts.isEmpty())
        } finally { coordinator.close() }
    }

    @Test fun auxiliaryAndCatalogFastResultsAreExcludedButUnownedGenerationIsTracked() = runTest {
        val repo = Repository()
        val coordinator = RouteTopologyCoordinator(repo, FakeHostService(), externalScope = backgroundScope)
        try {
            val generation = log("real", null).copy(clientSource = "Zed", firstTextMs = 0L)
            val auxiliary = listOf(ContextCompressionState.TITLE_GENERATION, ContextCompressionState.WEB_SEARCH,
                ContextCompressionState.COMPRESSION_TASK, ContextCompressionState.TERMINAL_CLASSIFIER)
                .map { log(it.name).copy(isPending = false, compressionState = it) }
            repo.requestLogs.value = auxiliary + listOf(generation, log("models").copy(path = "/v1/models", isPending = false),
                log("probe").copy(path = "/health", method = "GET", isPending = false))
            runCurrent()
            val node = coordinator.activeSessions.value.single()
            assertEquals("real", node.sessionId)
            assertNull(node.sourceHost)
            assertEquals("Zed", node.clientSourceName)
            assertTrue(coordinator.topologyState.value.hosts.isEmpty())
        } finally { coordinator.close() }
    }
}
