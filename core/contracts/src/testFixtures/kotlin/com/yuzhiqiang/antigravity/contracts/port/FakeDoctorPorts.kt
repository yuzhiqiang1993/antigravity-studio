package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

class FakeDoctorProxyPort(
    initialRunning: Boolean = true,
    initialPort: Int = 8080,
    var tcpConnectable: Boolean = true
) : DoctorProxyPort {
    val runningFlow = MutableStateFlow(initialRunning)
    val portFlow = MutableStateFlow(initialPort)
    override val isRunning: StateFlow<Boolean> = runningFlow
    override val actualPort: StateFlow<Int> = portFlow

    override suspend fun start(port: Int): Result<Unit> {
        runningFlow.value = true
        portFlow.value = port
        return Result.success(Unit)
    }

    override fun isTcpConnectable(port: Int): Boolean = tcpConnectable
}

class FakeDoctorNetworkPort(
    var outboundResult: OutboundProxyTestResult = OutboundProxyTestResult(success = true, latencyMs = 50L),
    var inspection: OutboundProxyInspection = OutboundProxyInspection(emptyList(), null, emptyList(), directEnabled = true),
    var providerResult: ProviderConnectionTestResult = ProviderConnectionTestResult(success = true),
    var providerModels: List<String> = emptyList(),
    var officialSuccess: Boolean = true
) : DoctorNetworkPort {
    override suspend fun testOutboundProxy(config: OutboundProxyConfig): OutboundProxyTestResult = outboundResult
    override fun inspectOutboundProxy(config: OutboundProxyConfig): OutboundProxyInspection = inspection
    override suspend fun testProvider(provider: Provider): ProviderConnectionTestResult = providerResult
    override suspend fun fetchProviderModels(provider: Provider): List<String> = providerModels
    override suspend fun testOfficialService(): Boolean = officialSuccess
}

