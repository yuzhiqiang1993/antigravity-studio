package com.yuzhiqiang.antigravity.proxy.doctor

import com.yuzhiqiang.antigravity.contracts.port.DoctorNetworkPort
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.proxy.network.ConnectionTester
import com.yuzhiqiang.antigravity.network.PlatformNetworkConfig
import com.yuzhiqiang.antigravity.proxy.adapters.AdapterFactory
import java.net.URI

class DefaultDoctorNetworkPort : DoctorNetworkPort {
    override suspend fun testOutboundProxy(config: OutboundProxyConfig): OutboundProxyTestResult {
        return ConnectionTester.testOutboundProxy(config)
    }

    override fun inspectOutboundProxy(config: OutboundProxyConfig): OutboundProxyInspection {
        return PlatformNetworkConfig.inspectOutboundProxy(config, uri = URI("https://daily-cloudcode-pa.googleapis.com"))
    }

    override suspend fun testProvider(provider: Provider): ProviderConnectionTestResult {
        val result = ConnectionTester.testProvider(provider)
        return ProviderConnectionTestResult(
            success = result.success,
            latencyMs = result.latencyMs,
            statusCode = result.statusCode,
            error = result.error
        )
    }

    override suspend fun fetchProviderModels(provider: Provider): List<String> {
        val adapter = AdapterFactory.getAdapter(provider.protocol)
        return adapter.fetchModels(provider)
    }

    override suspend fun testOfficialService(): Boolean {
        return ConnectionTester.testOfficialService().success
    }
}

