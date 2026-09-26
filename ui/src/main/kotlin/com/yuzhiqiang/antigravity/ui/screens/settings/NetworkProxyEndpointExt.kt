package com.yuzhiqiang.antigravity.ui.screens.settings

import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.domain.model.NetworkProxyEndpoint

fun NetworkProxyEndpoint.format(): String {
    val label = if (protocol == OutboundProxyProtocol.HTTP) "HTTP" else "SOCKS5"
    return "$label $address"
}

fun List<NetworkProxyEndpoint>.formatEndpoints(emptyLabel: String): String {
    return map(NetworkProxyEndpoint::format).distinct().ifEmpty { listOf(emptyLabel) }.joinToString("、")
}
