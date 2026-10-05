package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostService
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.aggregateByAccountAndModel
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.runCurrent
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class RouteTopologyCoordinatorTest {

    private class TestActivityRepository : ActivityRepository {
        val liveLogsFlow = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val liveLogs: StateFlow<List<ActivityLog>> = liveLogsFlow
        override val requestLogs: StateFlow<List<ActivityLog>> = liveLogs
        override val executionStates: StateFlow<Map<String, ActivityExecutionState>> = MutableStateFlow(emptyMap())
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

    @Test
    fun testHostsOnlyIncludeActiveProxyClients() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )
        kotlinx.coroutines.delay(50L)

        // 初始未配置开启代理的宿主时，hosts 为空（未开启代理不走中枢，不在拓扑展示）
        val stateInitial = coordinator.topologyState.value
        assertTrue(stateInitial.hosts.isEmpty())

        // 仅开启 IDE 和 VS Code 插件
        coordinator.updateHostProxyActiveStates(
            mapOf(
                HostType.IDE to true,
                HostType.EXTENSION to true,
                HostType.APP to false,
                HostType.CLI to false
            )
        )
        kotlinx.coroutines.delay(50L)

        val stateFiltered = coordinator.topologyState.value
        assertEquals(2, stateFiltered.hosts.size)
        assertEquals(HostType.EXTENSION, stateFiltered.hosts[0].hostType)
        assertEquals(HostType.IDE, stateFiltered.hosts[1].hostType)

        coordinator.close()
    }

    @Test
    fun testRealPendingLogMapsToActiveSessionAndTraces() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val mockLog = ActivityLog(
            id = "req-1",
            timestamp = 1000L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = true,
            durationMs = 1500L
        )

        repo.liveLogsFlow.value = listOf(mockLog)
        kotlinx.coroutines.delay(100L)

        // 验证 traceLogs 转换
        val traces = coordinator.traceLogs.value
        assertEquals(1, traces.size)
        assertEquals("demo045@lab.test", traces.first().accountOrProvider)
        assertEquals("gemini-3.8-flash", traces.first().modelName)
        assertEquals(HostType.IDE, traces.first().sourceHost)

        // 验证活跃会话与宿主发流标记
        val state = coordinator.topologyState.value
        assertEquals(1, state.activeSessions.size)
        assertEquals("demo045@lab.test", state.activeSessions.first().accountEmailOrProvider)
        assertFalse(state.hosts.first { it.hostType == HostType.IDE }.isStreaming)

        coordinator.close()
    }

    @Test
    fun testPrivacyModeMasksAccountEmail() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )

        repo.privacyFlow.value = true

        val mockLog = ActivityLog(
            id = "req-privacy",
            timestamp = 1000L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "VS Code",
            isOfficialPassthrough = true,
            routedAccountEmail = "antigravity-core@google.com",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-4"),
            isPending = true
        )

        repo.liveLogsFlow.value = listOf(mockLog)
        kotlinx.coroutines.delay(100L)

        val traces = coordinator.traceLogs.value
        assertEquals(1, traces.size)
        assertTrue(traces.first().accountOrProvider.startsWith("ant***@"))

        val state = coordinator.topologyState.value
        assertTrue(state.activeSessions.first().accountEmailOrProvider.startsWith("ant***@"))

        coordinator.close()
    }

    @Test
    fun testRealLogCompletionTransitionsToCompletedWithDeliveryFlow() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val pendingLog = ActivityLog(
            id = "req-stream-1",
            timestamp = 1000L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = true,
            durationMs = 500L
        )

        repo.liveLogsFlow.value = listOf(pendingLog)
        kotlinx.coroutines.delay(100L)

        // 验证发流阶段
        val stateStreaming = coordinator.topologyState.value
        assertEquals(1, stateStreaming.activeSessions.size)
        assertTrue(stateStreaming.activeSessions.first().isStreaming)
        assertFalse(stateStreaming.activeSessions.first().isCompleted)
        assertFalse(stateStreaming.hosts.first { it.hostType == HostType.IDE }.isStreaming)

        // 请求返回：完成交付
        val completedLog = pendingLog.copy(
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 1200L,
            outputTokens = 450L
        )
        repo.liveLogsFlow.value = listOf(completedLog)
        kotlinx.coroutines.delay(100L)

        // 验证转入反向交付阶段（isCompleted = true, isStreaming = false, 宿主 isDelivered = true）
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
    fun testParseHostTypeMatrix() {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(repo, hostService)

        // VS Code 与扩展系列变体
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("VS Code"))
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("vs code"))
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("vscode"))
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("Visual Studio Code"))
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("visual_studio_code"))
        assertEquals(HostType.IDE, coordinator.parseHostType("Cockpit Plugin"))
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("Antigravity Extension"))
        assertEquals(null, coordinator.parseHostType("intellij"))
        assertEquals(null, coordinator.parseHostType("Zed"))

        // CLI 系列
        assertEquals(HostType.CLI, coordinator.parseHostType("Antigravity CLI"))
        assertEquals(HostType.CLI, coordinator.parseHostType("agy"))
        assertEquals(HostType.CLI, coordinator.parseHostType("terminal"))

        // APP 系列
        assertEquals(HostType.APP, coordinator.parseHostType("Antigravity 2.0"))
        assertEquals(HostType.APP, coordinator.parseHostType("Antigravity App"))
        assertEquals(HostType.APP, coordinator.parseHostType("antigravity-hub"))

        // IDE 系列
        assertEquals(HostType.IDE, coordinator.parseHostType("Antigravity IDE"))

        coordinator.close()
    }

    @Test
    fun testVsCodeLogAccuratelyMappedToExtensionAndDynamicallyIncludedInHosts() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )

        // 初始仅开启了 APP (Antigravity 2.0)
        coordinator.updateHostProxyActiveStates(
            mapOf(
                HostType.APP to true,
                HostType.EXTENSION to false,
                HostType.IDE to false,
                HostType.CLI to false
            )
        )
        kotlinx.coroutines.delay(50L)

        // 此时左侧仅有 APP
        val initialState = coordinator.topologyState.value
        assertEquals(1, initialState.hosts.size)
        assertEquals(HostType.APP, initialState.hosts[0].hostType)

        // VS Code 发起请求到达代理
        val vsCodeLog = ActivityLog(
            id = "req-vscode-1",
            timestamp = 2000L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "VS Code",
            isOfficialPassthrough = true,
            routedAccountEmail = "user@example.com",
            modelIdentity = ActivityModelIdentity(displayName = "claude-3-5-sonnet"),
            isPending = true,
            durationMs = 800L
        )

        repo.liveLogsFlow.value = listOf(vsCodeLog)
        kotlinx.coroutines.delay(100L)

        // 1. 验证日志发起端为 EXTENSION（绝非 APP 或 IDE）
        val traces = coordinator.traceLogs.value
        assertEquals(1, traces.size)
        assertEquals(HostType.EXTENSION, traces.first().sourceHost)

        // 2. 验证活跃会话来源宿主为 EXTENSION
        val stateWithSession = coordinator.topologyState.value
        assertEquals(1, stateWithSession.activeSessions.size)
        val activeSession = stateWithSession.activeSessions.first()
        assertEquals(HostType.EXTENSION, activeSession.sourceHost)

        // 3. 验证左侧宿主列表动态包含了 EXTENSION 宿主，且 VS Code 宿主正处于发流中
        assertTrue(stateWithSession.hosts.any { it.hostType == HostType.EXTENSION })
        val extHost = stateWithSession.hosts.first { it.hostType == HostType.EXTENSION }
        assertFalse(extHost.isStreaming)

        // 4. 验证 APP 宿主绝未被误判为发流
        val appHost = stateWithSession.hosts.first { it.hostType == HostType.APP }
        assertFalse(appHost.isStreaming)

        coordinator.close()
    }

    @Test
    fun testSameSessionIdProducesExactlyOneActiveSessionAndUpdatesInPlace() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val sharedSessionId = "chat-session-uuid-12345"

        val logTurn1 = ActivityLog(
            id = "req-1",
            sessionId = sharedSessionId,
            timestamp = 1000L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = true,
            durationMs = 500L
        )

        repo.liveLogsFlow.value = listOf(logTurn1)
        kotlinx.coroutines.delay(100L)

        val stateTurn1 = coordinator.topologyState.value
        assertEquals(1, stateTurn1.activeSessions.size)
        val session1 = stateTurn1.activeSessions.first()
        assertEquals(sharedSessionId, session1.sessionId)
        assertTrue(session1.isStreaming)
        assertFalse(session1.isCompleted)

        // 第一轮完成
        val logTurn1Completed = logTurn1.copy(
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 1200L,
            outputTokens = 300L
        )
        repo.liveLogsFlow.value = listOf(logTurn1Completed)
        kotlinx.coroutines.delay(100L)

        val stateTurn1Done = coordinator.topologyState.value
        assertEquals(1, stateTurn1Done.activeSessions.size)
        val session1Done = stateTurn1Done.activeSessions.first()
        assertEquals(sharedSessionId, session1Done.sessionId)
        assertTrue(session1Done.isCompleted)

        // 同一会话发起第二轮请求（新的 request id，但相同的 sessionId）
        val logTurn2 = ActivityLog(
            id = "req-2",
            sessionId = sharedSessionId,
            timestamp = 2500L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = true,
            durationMs = 200L
        )
        repo.liveLogsFlow.value = listOf(logTurn2, logTurn1Completed)
        kotlinx.coroutines.delay(200L)

        val stateTurn2 = coordinator.topologyState.value
        // 关键断言：绝对不能生成两条线或两个 activeSessions，必须原位更新
        assertEquals(1, stateTurn2.activeSessions.size)
        val session2 = stateTurn2.activeSessions.first()
        assertEquals(sharedSessionId, session2.sessionId)
        assertTrue(session2.isStreaming)
        assertFalse(session2.isCompleted)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING, session2.phase)

        coordinator.close()
    }

    @Test
    fun testFastCompletedLogRefreshesInPlaceWithoutDuplicateSession() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val sharedSessionId = "fast-session-uuid-999"

        // 初始完成态日志（例如请求极快直接完成，从未进入 pending）
        val logCompleted1 = ActivityLog(
            id = "req-fast-1",
            sessionId = sharedSessionId,
            timestamp = System.currentTimeMillis() - 200L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 150L,
            outputTokens = 100L
        )

        repo.liveLogsFlow.value = listOf(logCompleted1)
        kotlinx.coroutines.delay(100L)

        val state1 = coordinator.topologyState.value
        assertEquals(1, state1.activeSessions.size)
        val session1 = state1.activeSessions.first()
        assertEquals(sharedSessionId, session1.sessionId)
        assertTrue(session1.isCompleted)
        assertEquals(100L, session1.tokenCount)

        // 同一会话又来一个极快请求（也未进入 pending，直接完成）
        val logCompleted2 = ActivityLog(
            id = "req-fast-2",
            sessionId = sharedSessionId,
            timestamp = System.currentTimeMillis() - 50L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 200L,
            outputTokens = 250L
        )

        repo.liveLogsFlow.value = listOf(logCompleted2, logCompleted1)
        kotlinx.coroutines.delay(100L)

        val state2 = coordinator.topologyState.value
        // 关键断言：绝对不能生成第二个 session 导致画出两条线，必须原位更新 token 和交付耗时
        assertEquals(1, state2.activeSessions.size)
        val session2 = state2.activeSessions.first()
        assertEquals(sharedSessionId, session2.sessionId)
        assertTrue(session2.isCompleted)
        assertEquals(250L, session2.tokenCount)

        coordinator.close()
    }

    @Test
    fun testUnlimitedConcurrentSessionsTrackedWithoutFourSessionCap() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true, HostType.CLI to true))

        val count = 8
        val pendingLogs = (1..count).map { i ->
            ActivityLog(
                id = "req-multi-$i",
                sessionId = "session-multi-$i",
                timestamp = 1000L + i * 10L,
                method = "POST",
                path = "/v1/chat/completions",
                clientSource = if (i % 2 == 0) "Antigravity IDE" else "Antigravity CLI",
                isOfficialPassthrough = true,
                routedAccountEmail = "user$demo047@lab.test",
                modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
                isPending = true,
                durationMs = 100L
            )
        }

        repo.liveLogsFlow.value = pendingLogs
        kotlinx.coroutines.delay(100L)

        val state = coordinator.topologyState.value
        // 关键断言：不再受 4 个上限截断，8 个并发全部展示
        assertEquals(count, state.activeSessions.size)
        assertTrue(state.activeSessions.all { it.isStreaming })
        assertEquals(count, state.activeSessions.distinctBy { it.sessionId }.size)

        coordinator.close()
    }

    @Test
    fun testSessionRetiresPromptlyWithout3200msDelay() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val pendingLog = ActivityLog(
            id = "req-retire-1",
            sessionId = "session-retire-1",
            timestamp = 1000L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = true,
            durationMs = 500L
        )

        repo.liveLogsFlow.value = listOf(pendingLog)
        kotlinx.coroutines.delay(100L)
        assertEquals(1, coordinator.topologyState.value.activeSessions.size)

        // 请求交付完成
        val completedLog = pendingLog.copy(
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 1200L,
            outputTokens = 200L
        )
        repo.liveLogsFlow.value = listOf(completedLog)
        kotlinx.coroutines.delay(100L)

        // 100ms 时处于完成态退场过渡中
        val midState = coordinator.topologyState.value
        assertEquals(1, midState.activeSessions.size)
        assertTrue(midState.activeSessions.first().isCompleted)

        // 额外等待 350ms（总计交付后 450ms，远小于原先的 3200ms 滞留）
        kotlinx.coroutines.delay(350L)

        // 关键断言：会话已被彻底清理出 activeSessions，无需滞留 3200ms
        val finalState = coordinator.topologyState.value
        assertTrue(finalState.activeSessions.isEmpty())
        assertFalse(finalState.hosts.first { it.hostType == HostType.IDE }.isDelivered)

        coordinator.close()
    }

    @Test
    fun testCompletedSessionDoesNotResurrectOnNextLog() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val now = System.currentTimeMillis()
        val pendingLog = ActivityLog(
            id = "req-zombie-1",
            sessionId = "session-zombie-1",
            timestamp = now - 100L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = true,
            durationMs = 500L
        )

        repo.liveLogsFlow.value = listOf(pendingLog)
        kotlinx.coroutines.delay(50L)
        assertEquals(1, coordinator.topologyState.value.activeSessions.size)

        // 请求交付完成
        val completedLog = pendingLog.copy(
            isPending = false,
            firstTokenMs = 50L,
            statusCode = 200,
            durationMs = 600L,
            outputTokens = 200L
        )
        repo.liveLogsFlow.value = listOf(completedLog)
        // 等待会话完成退场 (300ms 退场期，总计等待 400ms)
        kotlinx.coroutines.delay(400L)
        assertTrue(coordinator.topologyState.value.activeSessions.isEmpty())

        // 此时另外来了一个日志更新，但列表中仍然包含 completedLog（由于日志仓储尚未清理最近日志）
        val anotherPendingLog = ActivityLog(
            id = "req-zombie-2",
            sessionId = "session-zombie-2",
            timestamp = System.currentTimeMillis(),
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = true,
            durationMs = 50L
        )
        repo.liveLogsFlow.value = listOf(anotherPendingLog, completedLog)
        kotlinx.coroutines.delay(50L)

        // 关键断言：此时活跃会话中应该只有 session-zombie-2，已退场的 session-zombie-1 绝对不能被 Step 3 僵尸复活！
        val currentSessions = coordinator.topologyState.value.activeSessions
        assertEquals(1, currentSessions.size)
        assertEquals("session-zombie-2", currentSessions.first().sessionId)

        coordinator.close()
    }

    @Test
    fun testConcurrentAuxiliaryTaskDoesNotKillMainStreamingSession() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            externalScope = this
        )
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val now = System.currentTimeMillis()
        val mainSessionLog = ActivityLog(
            id = "req-main-1",
            sessionId = "sess-shared-123",
            timestamp = now - 200L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = true,
            durationMs = 200L
        )

        repo.liveLogsFlow.value = listOf(mainSessionLog)
        kotlinx.coroutines.delay(50L)

        val sessionsBefore = coordinator.topologyState.value.activeSessions
        assertEquals(1, sessionsBefore.size)
        assertTrue(sessionsBefore.first().isStreaming)
        assertFalse(sessionsBefore.first().isCompleted)

        // 并发触发辅助任务（标题生成），具有相同的 sessionId，但已完成 (isPending = false)
        val auxTaskLog = ActivityLog(
            id = "req-aux-title-1",
            sessionId = "sess-shared-123",
            timestamp = now - 50L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = false,
            compressionState = com.yuzhiqiang.antigravity.domain.model.ContextCompressionState.TITLE_GENERATION,
            durationMs = 150L,
            statusCode = 200
        )

        // 辅助任务排在日志最前部，但主请求仍在 pending
        repo.liveLogsFlow.value = listOf(auxTaskLog, mainSessionLog)
        kotlinx.coroutines.delay(80L)

        // 关键断言：主会话必须继续保持 isStreaming=true，绝不可被并发辅助任务的完成状态提前误杀为 COMPLETED！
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

    @OptIn(ExperimentalCoroutinesApi::class)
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

    @OptIn(ExperimentalCoroutinesApi::class)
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
    fun testOfficialSessionResolvesAndDisplaysFiveHourQuota() = runBlocking {
        val repo = TestActivityRepository()
        val hostService = FakeHostService()
        val quotaService = FakeTestQuotaService(
            mapOf(
                "dev-acc-1" to com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
                    accountId = "dev-acc-1",
                    email = "demo045@lab.test",
                    models = listOf(
                        com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                            id = "gemini-2.5-flash",
                            displayName = "Gemini Flash",
                            family = "gemini",
                            window = com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow.FIVE_HOUR,
                            remainingFraction = 0.92,
                            percentage = 92
                        )
                    )
                )
            )
        )
        val coordinator = RouteTopologyCoordinator(
            activityRepository = repo,
            hostService = hostService,
            quotaService = quotaService,
            externalScope = this
        )
        coordinator.updateHostProxyActiveStates(mapOf(HostType.IDE to true))

        val now = System.currentTimeMillis()
        val officialLog = ActivityLog(
            id = "req-quota-1",
            sessionId = "sess-quota-1",
            timestamp = now - 100L,
            method = "POST",
            path = "/v1/chat/completions",
            clientSource = "Antigravity IDE",
            isOfficialPassthrough = true,
            routedAccountEmail = "demo045@lab.test",
            modelIdentity = ActivityModelIdentity(displayName = "gemini-3.8-flash"),
            isPending = true,
            durationMs = 100L
        )

        repo.liveLogsFlow.value = listOf(officialLog)
        kotlinx.coroutines.delay(50L)

        val sessions = coordinator.topologyState.value.activeSessions
        assertEquals(1, sessions.size)
        val session = sessions.first()
        assertTrue(session.isOfficial)
        assertEquals(92, session.fiveHourQuotaPercent, "官方模型应精确匹配并解析出对应账号的 5 小时额度百分比")
        assertEquals("5h 92%", session.quotaBadgeText)

        // 验证聚合为 TargetAccountModelNodeState 时保留 5 小时配额
        val aggregatedCards = sessions.aggregateByAccountAndModel()
        assertEquals(1, aggregatedCards.size)
        val targetCard = aggregatedCards.first()
        assertEquals(92, targetCard.fiveHourQuotaPercent)
        assertEquals("5h 92%", targetCard.quotaBadgeText)

        coordinator.close()
    }
}

