package com.yuzhiqiang.antigravity.domain.model

data class NetworkProxyEndpoint(
    val protocol: OutboundProxyProtocol,
    val host: String,
    val port: Int
) {
    val address: String
        get() = if (':' in host && !host.startsWith("[")) "[$host]:$port" else "$host:$port"
}

data class OutboundProxyInspection(
    val systemProxies: List<NetworkProxyEndpoint>,
    val environmentProxy: NetworkProxyEndpoint?,
    val effectiveProxies: List<NetworkProxyEndpoint>,
    val directEnabled: Boolean
)

data class OutboundProxyTestResult(
    val success: Boolean,
    val latencyMs: Long,
    val statusCode: Int = 0,
    val endpoint: NetworkProxyEndpoint? = null,
    val direct: Boolean = false,
    val fellBackToDirect: Boolean = false,
    val error: String? = null
)

data class ProviderConnectionTestResult(
    val success: Boolean,
    val latencyMs: Long = 0,
    val statusCode: Int = 0,
    val error: String? = null
)
