package com.yuzhiqiang.antigravity.proxy.doctor

import com.yuzhiqiang.antigravity.contracts.port.DoctorProxyPort
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import kotlinx.coroutines.flow.StateFlow
import java.net.InetSocketAddress
import java.net.Socket

class DefaultDoctorProxyPort(
    private val proxyServer: LocalProxyServer
) : DoctorProxyPort {
    override val isRunning: StateFlow<Boolean> = proxyServer.isRunning
    override val actualPort: StateFlow<Int> = proxyServer.actualPort

    override suspend fun start(port: Int): Result<Unit> {
        return proxyServer.start(port).map { }
    }

    override fun isTcpConnectable(port: Int): Boolean {
        return try {
            Socket().use { socket ->
                socket.connect(InetSocketAddress("127.0.0.1", port), 1500)
                true
            }
        } catch (_: Exception) {
            false
        }
    }
}

