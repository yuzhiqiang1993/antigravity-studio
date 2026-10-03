package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.fixtures.FakeHostService
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.*
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class RouteTopologyCoordinatorTest {

    private class TestActivityRepository : ActivityRepository {
        val liveLogsFlow = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val liveLogs: StateFlow<List<ActivityLog>> = liveLogsFlow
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
        assertEquals(HostType.IDE, stateFiltered.hosts[0].hostType)
        assertEquals(HostType.EXTENSION, stateFiltered.hosts[1].hostType)

        // 开启演练模式时，展示演练宿主
        coordinator.setDemoMode(true)
        kotlinx.coroutines.delay(50L)
        val stateDemo = coordinator.topologyState.value
        assertEquals(4, stateDemo.hosts.size)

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
        assertTrue(state.hosts.first { it.hostType == HostType.IDE }.isStreaming)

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
        assertTrue(stateStreaming.hosts.first { it.hostType == HostType.IDE }.isStreaming)

        // 请求返回：完成交付
        val completedLog = pendingLog.copy(
            isPending = false,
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
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("Cockpit Plugin"))
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("Antigravity Extension"))
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("intellij"))
        assertEquals(HostType.EXTENSION, coordinator.parseHostType("Zed"))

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
        assertTrue(extHost.isStreaming)

        // 4. 验证 APP 宿主绝未被误判为发流
        val appHost = stateWithSession.hosts.first { it.hostType == HostType.APP }
        assertFalse(appHost.isStreaming)

        coordinator.close()
    }
}
