package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.HostAccountProbe

class FakeHostAccountProbePort(
    var appCliProbes: List<HostAccountProbe> = emptyList(),
    var ideProbes: List<HostAccountProbe> = emptyList(),
    var refreshToken: String? = null
) : HostAccountProbePort {
    var clearedCacheCount = 0

    override suspend fun detectAppCliProbes(customPath: String?): List<HostAccountProbe> = appCliProbes

    override suspend fun detectIdeProbes(customPath: String?): List<HostAccountProbe> = ideProbes

    override fun findAvailableRefreshToken(email: String): String? = refreshToken

    override fun clearPortCache() {
        clearedCacheCount++
    }
}

