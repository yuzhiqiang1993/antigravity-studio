package com.yuzhiqiang.antigravity.host.credentials

import com.yuzhiqiang.antigravity.contracts.port.HostAccountProbePort
import com.yuzhiqiang.antigravity.domain.model.account.HostAccountProbe
import com.yuzhiqiang.antigravity.domain.model.account.HostAccountProbeSource
import com.yuzhiqiang.antigravity.domain.model.account.HostAccountProfile

class DefaultHostAccountProbePort(
    private val officialCredentialsStore: OfficialCredentialsStore
) : HostAccountProbePort {
    override suspend fun detectAppCliProbes(customPath: String?): List<HostAccountProbe> {
        return HostAccountDetector.detectAppCliAccountProbes(
            credentialsFile = officialCredentialsStore.primaryFile(),
            installationPath = customPath
        ).map { it.toDomain() }
    }

    override suspend fun detectIdeProbes(customPath: String?): List<HostAccountProbe> {
        return HostAccountDetector.detectIdeAccountProbes(customPath).map { it.toDomain() }
    }

    override fun findAvailableRefreshToken(email: String): String? {
        return HostAccountDetector.findAvailableRefreshToken(email)
    }

    override fun clearPortCache() {
        HostAccountDetector.clearPortCache()
    }

    private fun HostAccountDetector.AccountProbeResult.toDomain(): HostAccountProbe {
        return HostAccountProbe(
            profile = HostAccountProfile(
                email = profile.email,
                name = profile.name,
                avatarUrl = profile.avatarUrl,
                tierText = profile.tierText
            ),
            source = when (source) {
                HostAccountDetector.AccountProbeSource.RUNTIME_API -> HostAccountProbeSource.RUNTIME_API
                HostAccountDetector.AccountProbeSource.STATE_DB -> HostAccountProbeSource.STATE_DB
                HostAccountDetector.AccountProbeSource.SHARED_CREDENTIALS -> HostAccountProbeSource.SHARED_CREDENTIALS
            }
        )
    }
}

