package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.routing.RouteTopologyService
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.flowOf
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class RouteTopologyViewModelTest {

    private class FakeRouteTopologyService : RouteTopologyService {
        override val topologyState = MutableStateFlow(RouteTopologyState())
        override val activeSessions = MutableStateFlow<List<ActiveSessionNodeState>>(emptyList())
        val updatedStates = mutableMapOf<HostType, Boolean>()
        var isClosed = false

        override fun updateHostProxyActiveStates(activeStates: Map<HostType, Boolean>) {
            updatedStates.putAll(activeStates)
        }

        override fun close() {
            isClosed = true
        }
    }

    private class FakeActivityRepository : ActivityRepository {
        override val liveLogs = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val requestLogs = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val executionStates = MutableStateFlow<Map<String, ActivityExecutionState>>(emptyMap())
        override val activeServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
        override val activeSessionIds = MutableStateFlow<Set<String>>(emptySet())
        override val uncertainSessionAccounts = MutableStateFlow<Map<String, Set<String>>>(emptyMap())
        override val accountLastActiveTime = MutableStateFlow<Map<String, Long>>(emptyMap())
        override val activeAccountStartTimes = MutableStateFlow<Map<String, Long>>(emptyMap())
        override val totalCount: Flow<Int> = flowOf(0)
        override val proxySummaryMetrics = MutableStateFlow(ProxySummaryMetrics())
        override val isPrivacyMode = MutableStateFlow(false)

        override fun togglePrivacyMode() {
            isPrivacyMode.value = !isPrivacyMode.value
        }

        override fun setPrivacyMode(enabled: Boolean) {
            isPrivacyMode.value = enabled
        }

        override suspend fun getLogsPage(page: Int, pageSize: Int): List<ActivityLog> = emptyList()
        override suspend fun clearAll() {}
        override suspend fun flush() {}
        override suspend fun getDatabaseFileSizeFormatted(): String = "0 B"
        override suspend fun configurePersistence(enabled: Boolean, retentionDays: Int) {}
        override suspend fun preloadInitialLogs(pageSize: Int) {}
    }

    @Test
    fun testTickerCollapsedInitialStateAndMutation() {
        val service = FakeRouteTopologyService()
        val repo = FakeActivityRepository()
        val viewModel = RouteTopologyViewModel(service, repo)

        // 初始状态默认为展开态 (isTickerCollapsed = false)
        assertFalse(viewModel.isTickerCollapsed.value)

        // 用户点击收起调度信息
        viewModel.setTickerCollapsed(true)
        assertTrue(viewModel.isTickerCollapsed.value)

        // 模拟切换 Tab 后再切回（ViewModel 存活），折叠状态保持 true
        val sameViewModel = viewModel
        assertTrue(sameViewModel.isTickerCollapsed.value)

        // 用户点击展开把手
        viewModel.setTickerCollapsed(false)
        assertFalse(viewModel.isTickerCollapsed.value)
    }

    @Test
    fun testHostProxyActiveStatesDelegation() {
        val service = FakeRouteTopologyService()
        val repo = FakeActivityRepository()
        val viewModel = RouteTopologyViewModel(service, repo)

        viewModel.updateHostProxyActiveStates(mapOf(HostType.IDE to true, HostType.CLI to false))
        assertEquals(true, service.updatedStates[HostType.IDE])
        assertEquals(false, service.updatedStates[HostType.CLI])
    }
}
