package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.HostAccountProbe

/**
 * 宿主账号探测端口，抽象对运行态 API、状态数据库及凭据文件的物理探测。
 */
interface HostAccountProbePort {
    suspend fun detectAppCliProbes(customPath: String?): List<HostAccountProbe>
    suspend fun detectIdeProbes(customPath: String?): List<HostAccountProbe>
    fun findAvailableRefreshToken(email: String): String?
    fun clearPortCache()
}

