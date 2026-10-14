package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.contracts.app.routing.RouteTopologyService
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * 概览页路由全景状态 ViewModel：向概览拓扑区块暴露宿主活跃状态与拓扑快照。
 */
class RouteTopologyViewModel(
    private val coordinator: RouteTopologyService,
    private val activityRepository: ActivityRepository
) : ViewModel() {

    val topologyState: StateFlow<RouteTopologyState> = coordinator.topologyState
    val isPrivacyMode: StateFlow<Boolean> = activityRepository.isPrivacyMode

    private val _isTickerCollapsed = MutableStateFlow(false)
    val isTickerCollapsed: StateFlow<Boolean> = _isTickerCollapsed.asStateFlow()

    fun setTickerCollapsed(collapsed: Boolean) {
        _isTickerCollapsed.value = collapsed
    }

    fun updateHostProxyActiveStates(activeStates: Map<HostType, Boolean>) {
        coordinator.updateHostProxyActiveStates(activeStates)
    }

    override fun onCleared() {
        super.onCleared()
        coordinator.close()
    }
}
