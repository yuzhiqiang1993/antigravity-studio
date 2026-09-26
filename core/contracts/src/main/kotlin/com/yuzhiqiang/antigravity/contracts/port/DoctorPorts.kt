package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.*
import kotlinx.coroutines.flow.StateFlow

interface DoctorProxyPort {
    val isRunning: StateFlow<Boolean>
    val actualPort: StateFlow<Int>
    suspend fun start(port: Int): Result<Unit>
    fun isTcpConnectable(port: Int): Boolean
}

interface DoctorNetworkPort {
    suspend fun testOutboundProxy(config: OutboundProxyConfig): OutboundProxyTestResult
    fun inspectOutboundProxy(config: OutboundProxyConfig): OutboundProxyInspection
    suspend fun testProvider(provider: Provider): ProviderConnectionTestResult
    suspend fun fetchProviderModels(provider: Provider): List<String>
    suspend fun testOfficialService(): Boolean
}

