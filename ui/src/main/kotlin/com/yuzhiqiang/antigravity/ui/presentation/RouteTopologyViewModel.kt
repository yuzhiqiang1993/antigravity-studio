package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.DecisionTraceItem
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.contracts.app.routing.RouteTopologyService
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn
import androidx.lifecycle.viewModelScope

/**
 * 路由全景与链路动效 ViewModel
 */
class RouteTopologyViewModel(
    val coordinator: RouteTopologyService,
    val activityRepository: ActivityRepository
) : ViewModel() {

    val topologyState: StateFlow<RouteTopologyState> = coordinator.topologyState
    val isDemoMode: StateFlow<Boolean> = coordinator.isDemoMode
    val isPrivacyMode: StateFlow<Boolean> = activityRepository.isPrivacyMode

    // 筛选状态
    private val _selectedHostFilter = MutableStateFlow<HostType?>(null)
    val selectedHostFilter: StateFlow<HostType?> = _selectedHostFilter.asStateFlow()

    private val _selectedStatusFilter = MutableStateFlow("ALL") // "ALL", "SUCCESS", "ERROR", "PENDING"
    val selectedStatusFilter: StateFlow<String> = _selectedStatusFilter.asStateFlow()

    private val _hoveredTraceLogId = MutableStateFlow<String?>(null)
    val hoveredTraceLogId: StateFlow<String?> = _hoveredTraceLogId.asStateFlow()

    private val _isAutoScrollEnabled = MutableStateFlow(true)
    val isAutoScrollEnabled: StateFlow<Boolean> = _isAutoScrollEnabled.asStateFlow()

    // 过滤后的决策流水日志流
    val filteredTraceLogs: StateFlow<List<DecisionTraceItem>> = combine(
        coordinator.traceLogs,
        _selectedHostFilter,
        _selectedStatusFilter
    ) { logs, hostFilter, statusFilter ->
        logs.filter { item ->
            val matchHost = hostFilter == null || item.sourceHost == hostFilter
            val matchStatus = when (statusFilter) {
                "SUCCESS" -> item.statusCode in 200..299 && !item.isPending
                "ERROR" -> item.statusCode >= 400
                "PENDING" -> item.isPending
                else -> true
            }
            matchHost && matchStatus
        }
    }.stateIn(viewModelScope, SharingStarted.Lazily, emptyList())

    fun toggleDemoMode() {
        coordinator.setDemoMode(!isDemoMode.value)
    }

    fun setDemoMode(enabled: Boolean) {
        coordinator.setDemoMode(enabled)
    }

    fun updateHostProxyActiveStates(activeStates: Map<HostType, Boolean>) {
        coordinator.updateHostProxyActiveStates(activeStates)
    }

    fun togglePrivacyMode() {
        activityRepository.togglePrivacyMode()
    }

    fun setHostFilter(host: HostType?) {
        _selectedHostFilter.value = host
    }

    fun setStatusFilter(status: String) {
        _selectedStatusFilter.value = status
    }

    fun setHoveredTraceLog(logId: String?) {
        _hoveredTraceLogId.value = logId
    }

    fun toggleAutoScroll() {
        _isAutoScrollEnabled.value = !_isAutoScrollEnabled.value
    }

    override fun onCleared() {
        super.onCleared()
        coordinator.close()
    }
}
