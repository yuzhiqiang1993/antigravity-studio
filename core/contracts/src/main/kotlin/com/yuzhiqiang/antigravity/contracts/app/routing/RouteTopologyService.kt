package com.yuzhiqiang.antigravity.contracts.app.routing

import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.DecisionTraceItem
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import kotlinx.coroutines.flow.StateFlow

/**
 * 路由状态全景与链路流转服务契约
 */
interface RouteTopologyService {
    val topologyState: StateFlow<RouteTopologyState>
    val isDemoMode: StateFlow<Boolean>
    val activeSessions: StateFlow<List<ActiveSessionNodeState>>
    val traceLogs: StateFlow<List<DecisionTraceItem>>
    fun setDemoMode(enabled: Boolean)
    fun updateHostProxyActiveStates(activeStates: Map<HostType, Boolean>)
    fun close()
}

